package facade4listus

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/listus/backend/dal4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
)

// CreateListItems creates list items
func CreateListItems(ctx facade.ContextWithUser, request dto4listus.CreateListItemsRequest) (
	response dto4listus.CreateListItemResponse, list dal4listus.ListEntry, err error,
) {
	if err = request.Validate(); err != nil {
		return
	}
	if request.PriceEdit != nil {
		return saveShoppingPrice(ctx, request)
	}
	content := request
	content.RequestID = ""
	change := repeatableChange("list_items_add", request.RequestID, content)
	type created struct {
		response dto4listus.CreateListItemResponse
		list     dal4listus.ListEntry
	}
	result, err := dal4listus.RunRepeatableListWorker(ctx, request.ListRequest, change,
		func(ctx facade.ContextWithUser, tx dal.ReadwriteTransaction, params *dal4listus.ListWorkerParams) (result created, itemIDs []string, err error) {
			result.response, result.list, err = createListItemsTxWorker(ctx, tx, request, params)
			if err != nil {
				err = fmt.Errorf("failed in createListItemsTxWorker: %w", err)
				return
			}
			if request.RequestID == "" {
				result.response.AlreadyOpen = nil // older clients get the answer that they know
			}
			for _, item := range result.response.CreatedItems {
				itemIDs = append(itemIDs, item.ID)
			}
			return
		},
		func(applied *receipts4spaceus.Applied, list dal4listus.ListEntry) created {
			return created{list: list, response: dto4listus.CreateListItemResponse{
				CreatedItems:   itemsByIDs(list.Data.Items, applied.ResultIDs),
				AlreadyApplied: applied,
			}}
		})
	return result.response, result.list, repeatableError(request.RequestID, err)
}

var (
	getListWorkerRecords = func(params *dal4listus.ListWorkerParams, ctx facade.ContextWithUser, tx dal.ReadwriteTransaction) error {
		return params.GetRecords(ctx, tx)
	}
	validateListInCreateListItems = func(list *dbo4listus.ListDbo) error {
		return list.Validate()
	}
	txUpdateInCreateListItems = func(ctx context.Context, tx dal.ReadwriteTransaction, key *record.Key, updates []update.Update) error {
		return tx.Update(ctx, key, updates)
	}
	txInsertInCreateListItems = func(ctx context.Context, tx dal.ReadwriteTransaction, r record.Record) error {
		return tx.Insert(ctx, r)
	}
)

func createListItemsTxWorker(
	ctx facade.ContextWithUser,
	tx dal.ReadwriteTransaction,
	request dto4listus.CreateListItemsRequest,
	params *dal4listus.ListWorkerParams,
) (
	response dto4listus.CreateListItemResponse,
	list dal4listus.ListEntry,
	err error,
) {
	if err = getListWorkerRecords(params, ctx, tx); err != nil {
		return
	}
	//if slice.Index(params.Space.Data.UserIDs, uid) < 0 {
	//	// TODO: check if user is a member of the team at RunModuleSpaceWorker() level
	//	return fmt.Errorf("user have no access to this team")
	//}

	listType := request.ListID.ListType()
	list = params.List

	if !list.Record.Exists() {

		if !dbo4listus.IsStandardList(request.ListID) {
			err = fmt.Errorf("list not found by listID=%s: %w", request.ListID, err)
			return
		}

		list.Data.SpaceIDs = []coretypes.SpaceID{request.SpaceID}
		list.Data.UserIDs = []string{params.UserID()}
		list.Data.Type = listType
		if list.Data.Emoji == "" {
			switch request.ListID.ListType() {
			case dbo4listus.ListTypeToBuy:
				list.Data.Emoji = "🛒"
			case dbo4listus.ListTypeToWatch:
				list.Data.Emoji = "📽️"
			}
		}
	}
	before, err := shoppingListSize(list.Data)
	if err != nil {
		return response, list, err
	}

	listBrief, isExistingBrief := params.SpaceModuleEntry.Data.Lists[string(request.ListID)]
	if !isExistingBrief {
		params.SpaceModuleEntry.Data.Lists = make(dbo4listus.ListBriefs, 1)
		listBrief = &dbo4listus.ListBrief{
			ListBase: dbo4listus.ListBase{
				Type:  request.ListID.ListType(),
				Title: string(request.ListID),
			},
		}
		if listBrief.Type == dbo4listus.ListTypeToBuy && (request.ListID == "groceries" || request.ListID == dbo4listus.BuyGroceriesListID) {
			listBrief.Emoji = "🛒"
		}
		params.SpaceModuleEntry.Data.Lists[string(request.ListID)] = listBrief
	}

	openBefore := make(map[string]bool, len(list.Data.Items))
	for _, item := range list.Data.Items {
		openBefore[item.ID] = !item.IsDone()
	}
	for i, item := range request.Items {
		var id string
		if id, err = generateRandomListItemID(list.Data.Items, item.ID); err != nil {
			err = fmt.Errorf("failed to generate random id for item #%d: %w", i, err)
			return
		}
		listItem := &dbo4listus.ListItemBrief{
			ID:           id,
			ListItemBase: item.ListItemBase,
		}
		if listItem.Emoji == "" {
			listItem.Emoji = deductListItemEmoji(listItem.Title)
			if listItem.Emoji != "" && strings.HasPrefix(listItem.Title, listItem.Emoji) {
				listItem.Title = strings.TrimSpace(listItem.Title[len(listItem.Emoji):])
			}
		}
		listItem.CreatedAt = params.Started
		listItem.CreatedBy = params.UserID()
		listItem = list.Data.AddListItem(listItem)
		response.CreatedItems = append(response.CreatedItems, listItem)
		if openBefore[listItem.ID] && !slices.Contains(response.AlreadyOpen, listItem.ID) {
			response.AlreadyOpen = append(response.AlreadyOpen, listItem.ID)
		}
	}
	list.Data.Count = len(list.Data.Items)
	listBrief.ItemsCount = len(list.Data.Items)
	if err = validateListInCreateListItems(list.Data); err != nil {
		err = fmt.Errorf("list record is not valid: %w", err)
		return
	}
	if list.Record.Exists() {
		updates := []update.Update{
			update.ByFieldName("items", list.Data.Items),
			update.ByFieldName("count", list.Data.Count),
		}
		userID := params.UserID()
		if !list.Data.HasUserID(userID) {
			if params.Space.Data.HasUserID(params.UserID()) {
				updates = append(updates, list.Data.AddUserID(userID)...)
			} else {
				err = errors.New("current user does not have access to the list: userID=" + params.UserID())
				return
			}
		}
		if err = checkShoppingListGrowth(before, list.Data); err != nil {
			return
		}
		if err = txUpdateInCreateListItems(ctx, tx, list.Key, updates); err != nil {
			err = fmt.Errorf("failed to update list record: %w", err)
			return
		}
	} else {
		if err = checkShoppingListGrowth(before, list.Data); err != nil {
			return
		}
		if err = txInsertInCreateListItems(ctx, tx, list.Record); err != nil {
			err = fmt.Errorf("failed to insert list record: %w", err)
			return
		}
	}

	if params.SpaceModuleEntry.Record.Exists() {
		params.SpaceModuleUpdates = append(params.SpaceModuleUpdates,
			update.ByFieldPath([]string{"lists", string(request.ListID)}, listBrief))
		params.SpaceModuleEntry.Record.MarkAsChanged()
	} else {
		params.SpaceModuleEntry.Data.CreatedAt = params.Started
		params.SpaceModuleEntry.Data.CreatedBy = params.UserID()
		if err = txInsertInCreateListItems(ctx, tx, params.SpaceModuleEntry.Record); err != nil {
			err = fmt.Errorf("failed to insert team module entry record: %w", err)
			return
		}
	}
	return
}
