package facade4listus

import (
	"context"
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/listus/backend/dal4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/validation"
)

var updateListRecordInTx = func(ctx context.Context, tx dal.ReadwriteTransaction, key *record.Key, updates []update.Update) error {
	return tx.Update(ctx, key, updates)
}

// ReorderListItem moves the requested items, keeping their relative order in the
// list, to request.ToIndex among the remaining items (or to the end).
func ReorderListItem(ctx facade.ContextWithUser, request dto4listus.ReorderListItemsRequest) (err error) {
	if err = request.Validate(); err != nil {
		return
	}
	userCtx := ctx.User()
	uid := userCtx.GetUserID()
	if uid == "" {
		return validation.NewErrRequestIsMissingRequiredField("userCtx.ContactID()")
	}
	return dal4listus.RunListWorker(ctx, request.ListRequest,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4listus.ListWorkerParams) (err error) {
			// Checks Space membership inside the transaction.
			if err = getListWorkerRecords(params, ctx, tx); err != nil {
				return
			}
			list := params.List
			// The list worker tolerates a missing standard list; there is nothing to reorder.
			if !list.Record.Exists() {
				return fmt.Errorf("failed to get a list for reordering of list items: %w",
					dal.NewErrNotFoundByKey(list.Record.Key(), record.ErrRecordNotFound))
			}
			itemsToMove := make([]*dbo4listus.ListItemBrief, 0, len(list.Data.Items))
			otherItems := make([]*dbo4listus.ListItemBrief, 0, len(list.Data.Items))

			for _, item := range list.Data.Items {
				if slices.Contains(request.ItemIDs, item.ID) {
					itemsToMove = append(itemsToMove, item)
				} else {
					otherItems = append(otherItems, item)
				}
			}
			// toIndex is a position among the items that are not being moved.
			toIndex := min(request.ToIndex, len(otherItems))
			list.Data.Items = slices.Concat(otherItems[:toIndex], itemsToMove, otherItems[toIndex:])
			listUpdates := []update.Update{update.ByFieldName("items", list.Data.Items)}
			if err = updateListRecordInTx(ctx, tx, list.Record.Key(), listUpdates); err != nil {
				return fmt.Errorf("failed to update list record: %w", err)
			}
			return nil
		},
	)
}
