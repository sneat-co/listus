package dal4listus

import (
	"fmt"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
)

type ListWorkerParams struct {
	*dal4spaceus.ModuleSpaceWorkerParams[*dbo4listus.ListusSpaceDbo]
	List        ListEntry
	ListUpdates []update.Update
}

type ListWorker = func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, listWorkerParams *ListWorkerParams) (err error)

// RunListWorker runs worker in a transaction of a member of the space.
func RunListWorker(ctx facade.ContextWithUser, request dto4listus.ListRequest, worker ListWorker) error {
	_, err := RunRepeatableListWorker(ctx, request, receipts4spaceus.Change{},
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ListWorkerParams) (_ struct{}, _ []string, err error) {
			err = worker(ctx, tx, params)
			return
		}, nil)
	return err
}

// RepeatableListWorker makes a change. It returns the answer and the IDs of the
// items that it made or touched, in the order in which the answer has them.
type RepeatableListWorker[R any] = func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ListWorkerParams) (result R, itemIDs []string, err error)

// RunRepeatableListWorker is RunListWorker for a change that is safe to repeat.
//
// If the change was made before, it writes nothing and does not run worker. The
// result comes from repeated instead, which gets the receipt and the list as it
// is now. If the list is gone, its record does not exist and it has no items.
//
// The transaction may need several attempts. The result is that of the last one.
//
// Without change.RequestID there is no receipt, and repeated is never called.
func RunRepeatableListWorker[R any](
	ctx facade.ContextWithUser,
	request dto4listus.ListRequest,
	change receipts4spaceus.Change,
	worker RepeatableListWorker[R],
	repeated func(applied *receipts4spaceus.Applied, list ListEntry) R,
) (result R, err error) {
	return runRepeatableListWorker(ctx, request, change, false, worker, repeated)
}

// RunRepeatableMemberListWorker requires live space membership for mutations
// and for receipt replays, including in system spaces.
func RunRepeatableMemberListWorker[R any](
	ctx facade.ContextWithUser,
	request dto4listus.ListRequest,
	change receipts4spaceus.Change,
	worker RepeatableListWorker[R],
	repeated func(applied *receipts4spaceus.Applied, list ListEntry) R,
) (result R, err error) {
	return runRepeatableListWorker(ctx, request, change, true, worker, repeated)
}

func runRepeatableListWorker[R any](
	ctx facade.ContextWithUser,
	request dto4listus.ListRequest,
	change receipts4spaceus.Change,
	requireMember bool,
	worker RepeatableListWorker[R],
	repeated func(applied *receipts4spaceus.Applied, list ListEntry) R,
) (result R, err error) {
	err = dal4spaceus.RunModuleSpaceWorkerWithUserCtx(ctx, request.SpaceID, const4listus.ExtensionID, new(dbo4listus.ListusSpaceDbo),
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, spaceWorkerParams *dal4spaceus.ModuleSpaceWorkerParams[*dbo4listus.ListusSpaceDbo]) (err error) {
			result = *new(R)
			// The check before the transaction may be out of date.
			authorize := spaceWorkerParams.AuthorizeSpaceAccess
			if requireMember {
				authorize = spaceWorkerParams.RequireSpaceMember
			}
			if err = authorize(ctx, tx); err != nil {
				return err
			}
			// Before the list, because a repeat must not depend on what happened to it since.
			pending, applied, err := receipts4spaceus.Begin(ctx, tx, spaceWorkerParams.SpaceWorkerParams, change)
			if err != nil {
				return err
			}
			list := NewListEntry(request.SpaceID, request.ListID)
			err = GetListForUpdate(ctx, tx, list)
			if applied != nil {
				if err != nil && !record.IsNotFound(err) {
					return err
				}
				result = repeated(applied, list)
				return nil
			}
			// It's OK to miss a standard list record - should be created automatically
			if err != nil && (!record.IsNotFound(err) || !dbo4listus.IsStandardList(request.ListID)) {
				return err
			}
			params := ListWorkerParams{ModuleSpaceWorkerParams: spaceWorkerParams, List: list}
			var itemIDs []string
			if result, itemIDs, err = worker(ctx, tx, &params); err != nil {
				return err
			}
			if err = applyListUpdates(ctx, tx, &params); err != nil {
				return err
			}
			return pending.Save(ctx, tx, itemIDs...)
		})
	return result, err
}

func applyListUpdates(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *ListWorkerParams) error {
	if params.List.Data.Title == params.List.ID && params.List.Record.Exists() {
		params.List.Data.Title = ""
		params.ListUpdates = append(params.ListUpdates, update.ByFieldName("title", update.DeleteField))
		params.List.Record.MarkAsChanged()
	}
	updateCount := len(params.ListUpdates)
	if updateCount == 0 {
		return nil
	}
	if !params.List.Record.HasChanged() {
		return fmt.Errorf("got %d list updates but list record is not marked as changed", updateCount)
	}
	return tx.Update(ctx, params.List.Record.Key(), params.ListUpdates)
}
