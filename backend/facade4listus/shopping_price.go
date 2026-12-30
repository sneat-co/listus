package facade4listus

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/listus/backend/dal4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
)

const shoppingListJSONBudget = 512 << 10

var ErrShoppingListCapacity = errors.New("shopping list is full; remove some items first")

func saveShoppingPrice(ctx facade.ContextWithUser, request dto4listus.CreateListItemsRequest) (
	dto4listus.CreateListItemResponse, dal4listus.ListEntry, error,
) {
	type result struct {
		response dto4listus.CreateListItemResponse
		list     dal4listus.ListEntry
	}
	edit := request.PriceEdit
	content := request
	content.RequestID = ""
	change := repeatableChange("list_items_price", request.RequestID, content)
	saved, err := dal4listus.RunRepeatableMemberListWorker(ctx, request.ListRequest, change,
		func(_ facade.ContextWithUser, _ dal.ReadwriteTransaction, params *dal4listus.ListWorkerParams) (result, []string, error) {
			item, err := applyShoppingPrice(params, edit)
			if err != nil {
				return result{}, nil, err
			}
			return result{list: params.List, response: dto4listus.CreateListItemResponse{CreatedItems: []*dbo4listus.ListItemBrief{item}}}, []string{item.ID}, nil
		},
		func(applied *receipts4spaceus.Applied, list dal4listus.ListEntry) result {
			return result{list: list, response: dto4listus.CreateListItemResponse{
				CreatedItems:   itemsByIDs(list.Data.Items, applied.ResultIDs),
				AlreadyApplied: applied,
			}}
		},
	)
	return saved.response, saved.list, repeatableError(request.RequestID, err)
}

func applyShoppingPrice(params *dal4listus.ListWorkerParams, edit *dto4listus.ShoppingPriceEdit) (*dbo4listus.ListItemBrief, error) {
	list := params.List.Data
	if !params.List.Record.Exists() || list.Type != dbo4listus.ListTypeToBuy {
		return nil, fmt.Errorf("%w: shopping list is unavailable", facade.ErrNotFound)
	}
	index := slices.IndexFunc(list.Items, func(item *dbo4listus.ListItemBrief) bool { return item != nil && item.ID == edit.ItemID })
	if index < 0 {
		return nil, fmt.Errorf("%w: shopping item is unavailable", facade.ErrNotFound)
	}
	item := list.Items[index]
	if err := refuseManagedItem(item); err != nil {
		return nil, fmt.Errorf("%w: %w", facade.ErrForbidden, err)
	}
	var createdAtMS int64
	if !item.CreatedAt.IsZero() {
		createdAtMS = item.CreatedAt.UnixMilli()
	}
	basis := edit.Expected
	if createdAtMS != basis.CreatedAtMS || item.Quantity != basis.Quantity || item.Unit != basis.Unit || !item.MatchesRegularUnitPrice(basis.ShoppingPrice) {
		return nil, fmt.Errorf("%w: shopping item changed while editing the price", facade.ErrConflict)
	}
	if item.MatchesRegularUnitPrice(*edit.Price) {
		return item, nil
	}
	updated := *item
	updated.ShoppingPrice = *edit.Price
	// An existing price always uses one Firestore integer and three currency
	// letters, even when the new integer has more JSON digits.
	if updated.RegularUnitPriceMinor != nil && (item.RegularUnitPriceMinor == nil || item.Currency == "") {
		before, err := shoppingListSize(list)
		if err != nil {
			return nil, err
		}
		list.Items[index] = &updated
		if err := checkShoppingListGrowth(before, list); err != nil {
			return nil, err
		}
	}
	list.Items[index] = &updated
	params.List.Record.MarkAsChanged()
	params.ListUpdates = []update.Update{update.ByFieldName("items", list.Items)}
	return &updated, nil
}

func shoppingListSize(list *dbo4listus.ListDbo) (int, error) {
	encoded, err := json.Marshal(list)
	if err != nil {
		return 0, fmt.Errorf("encode shopping list to check its size: %w", err)
	}
	return len(encoded), nil
}

func shoppingListHasPrices(list *dbo4listus.ListDbo) bool {
	return list.Type == dbo4listus.ListTypeToBuy && slices.ContainsFunc(list.Items, func(item *dbo4listus.ListItemBrief) bool {
		return item != nil && item.RegularUnitPriceMinor != nil
	})
}

func pricedShoppingListSize(list *dbo4listus.ListDbo) (int, error) {
	if !shoppingListHasPrices(list) {
		return 0, nil
	}
	return shoppingListSize(list)
}

// The JSON budget leaves headroom for Firestore's document overhead. Changes
// to an already large list may keep its size or make it smaller.
func checkShoppingListGrowth(before int, list *dbo4listus.ListDbo) error {
	after, err := pricedShoppingListSize(list)
	if after >= shoppingListJSONBudget && after > before {
		return ErrShoppingListCapacity
	}
	return err
}

// When a shopping list is close to its capacity, a deletion needs to release
// space for existing or first-time pricing. Keep existing recents and skip
// only the new recent-item copy.
func cacheRemovedListItems(list *dbo4listus.ListDbo) bool {
	const minimumHeadroom = 16 << 10
	if list.Type != dbo4listus.ListTypeToBuy {
		return true
	}
	size, err := shoppingListSize(list)
	return err == nil && size < shoppingListJSONBudget-minimumHeadroom
}

// Price belongs to the retained list item. Templates and recent-item records
// carry the original item fields without inferring a price for a new item.
func withoutShoppingPrice(item *dbo4listus.ListItemBrief) *dbo4listus.ListItemBrief {
	copy := *item
	copy.ShoppingPrice = dbo4listus.ShoppingPrice{}
	return &copy
}
