package facade4listus

import (
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/listus/backend/dal4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/logus"
)

// SetListItemsIsDone marks list item as completed
func SetListItemsIsDone(ctx facade.ContextWithUser, request dto4listus.ListItemsSetIsDoneRequest) (changedListItems []*dbo4listus.ListItemBrief, list dal4listus.ListEntry, err error) {
	result, err := setListItemsIsDone(ctx, request)
	return result.changed, result.list, err
}

// SetListItemsIsDoneOnce is SetListItemsIsDone for a request with a requestID.
// It fails with facade.ErrNotFound if none of the items is on the list.
func SetListItemsIsDoneOnce(ctx facade.ContextWithUser, request dto4listus.ListItemsSetIsDoneRequest) (response dto4listus.ListItemsSetIsDoneResponse, err error) {
	result, err := setListItemsIsDone(ctx, request)
	return dto4listus.ListItemsSetIsDoneResponse{
		Items:          dto4listus.NewListItems(result.requested),
		AlreadyApplied: result.applied,
	}, err
}

type setIsDoneResult struct {
	changed   []*dbo4listus.ListItemBrief
	requested []*dbo4listus.ListItemBrief // those that are on the list, changed or not
	list      dal4listus.ListEntry
	applied   *receipts4spaceus.Applied
}

func setListItemsIsDone(ctx facade.ContextWithUser, request dto4listus.ListItemsSetIsDoneRequest) (result setIsDoneResult, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	content := request
	content.RequestID = ""
	change := repeatableChange("list_items_set_done", request.RequestID, content)
	result, err = dal4listus.RunRepeatableListWorker(ctx, request.ListRequest, change,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4listus.ListWorkerParams) (result setIsDoneResult, itemIDs []string, err error) {
			if err = getListWorkerRecords(params, ctx, tx); err != nil {
				return
			}
			if result, err = setItemsIsDone(params.List, request); err != nil {
				return
			}
			logus.Debugf(ctx, "Number of changed items: %d", len(result.changed))
			if len(result.changed) > 0 {
				params.List.Record.MarkAsChanged()
				params.ListUpdates = []update.Update{update.ByFieldName("items", params.List.Data.Items)}
			}
			for _, item := range result.requested {
				itemIDs = append(itemIDs, item.ID)
			}
			return
		},
		func(applied *receipts4spaceus.Applied, list dal4listus.ListEntry) setIsDoneResult {
			return setIsDoneResult{list: list, applied: applied, requested: itemsByIDs(list.Data.Items, applied.ResultIDs)}
		},
	)
	return result, repeatableError(request.RequestID, err)
}

func setItemsIsDone(list dal4listus.ListEntry, request dto4listus.ListItemsSetIsDoneRequest) (result setIsDoneResult, err error) {
	for _, item := range list.Data.Items {
		if !slices.Contains(request.ItemIDs, item.ID) {
			continue
		}
		if err = refuseManagedItem(item); err != nil {
			if request.RequestID != "" { // sending the request again does not help
				err = fmt.Errorf("%w: %w", facade.ErrBadRequest, err)
			}
			return
		}
		result.requested = append(result.requested, item)
	}
	if request.RequestID != "" && len(result.requested) == 0 {
		return result, fmt.Errorf("%w: none of the items is on the list", facade.ErrNotFound)
	}
	result.list = list
	for _, item := range result.requested {
		if item.IsDone() == request.IsDone {
			continue
		}
		item.Status = const4listus.ListItemStatusActive
		if request.IsDone {
			item.Status = const4listus.ListItemStatusDone
		}
		result.changed = append(result.changed, item)
	}
	return
}

func refuseManagedItem(item *dbo4listus.ListItemBrief) error {
	if item.SourceManagement != nil {
		return fmt.Errorf("list item %q is source managed; use action %q", item.ID, item.SourceManagement.ActionID)
	}
	if item.DateTask != nil {
		return fmt.Errorf("list item %q has a linked date task; use the date-task endpoint", item.ID)
	}
	return nil
}
