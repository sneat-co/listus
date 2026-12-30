package facade4listus

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/listus/backend/dal4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
)

func TestShoppingListCapacityRejectsUnencodableData(t *testing.T) {
	list := &dbo4listus.ListDbo{ListBase: dbo4listus.ListBase{Type: "buy"}, Items: []*dbo4listus.ListItemBrief{{ListItemBase: dbo4listus.ListItemBase{Title: "Milk", Quantity: math.NaN()}}}}
	if _, err := shoppingListSize(list); err == nil {
		t.Fatal("invalid data passed the capacity check")
	}
}

func TestShoppingMutationsDoNotGrowUnmeasurableList(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	user := userCtx(ctx, testUserID)
	const destination = dbo4listus.BuyGroceriesListID
	item := createItems(t, ctx, destination, "Milk").CreatedItems[0]
	template, err := CreateList(user, dto4listus.CreateListRequest{SpaceRequest: spaceRequest(testSpaceID), Type: "buy", Title: "Template"})
	if err != nil {
		t.Fatal(err)
	}
	list := dal4listus.NewListEntry(testSpaceID, destination)
	if err := db.Get(ctx, list.Record); err != nil {
		t.Fatal(err)
	}
	invalidRecent := []*dbo4listus.ListItemBrief{{ListItemBase: dbo4listus.ListItemBase{Quantity: math.NaN()}}}
	list.Data.RecentItems = invalidRecent
	oldCreateLoader, oldTemplateLoader := getListWorkerRecords, getApplyListRecords
	t.Cleanup(func() { getListWorkerRecords, getApplyListRecords = oldCreateLoader, oldTemplateLoader })
	invalidateLoadedList := func(params *dal4listus.ListWorkerParams, _ facade.ContextWithUser, _ dal.ReadwriteTransaction) error {
		params.List.Data.RecentItems = invalidRecent
		return nil
	}
	getListWorkerRecords, getApplyListRecords = invalidateLoadedList, invalidateLoadedList
	create := dto4listus.CreateListItemsRequest{
		ListRequest: listRequest(testSpaceID, destination),
		Items:       []dto4listus.CreateListItemRequest{{ID: "bread", ListItemBase: dbo4listus.ListItemBase{Title: "Bread"}}},
	}
	if _, _, err := CreateListItems(user, create); err == nil || !strings.Contains(err.Error(), "check its size") {
		t.Fatalf("add accepted an unmeasurable document: %v", err)
	}
	price := dto4listus.CreateListItemsRequest{
		ListRequest: create.ListRequest, WithRequestID: withRequestID,
		PriceEdit: &dto4listus.ShoppingPriceEdit{
			ItemID: item.ID, Expected: &dto4listus.ShoppingPriceEditBasis{CreatedAtMS: item.CreatedAt.UnixMilli()},
			Price: &dbo4listus.ShoppingPrice{Currency: "EUR", RegularUnitPriceMinor: new(int64(225))},
		},
	}
	if _, err := applyShoppingPrice(&dal4listus.ListWorkerParams{List: list}, price.PriceEdit); err == nil || !strings.Contains(err.Error(), "check its size") {
		t.Fatalf("price accepted an unmeasurable document: %v", err)
	}
	apply := dto4listus.ApplyListTemplateRequest{SpaceID: testSpaceID, SourceListID: dbo4listus.ListKey(template.ID), DestinationListID: destination, RequestID: "capacity-check"}
	if _, err := ApplyListTemplate(user, apply); err == nil || !strings.Contains(err.Error(), "check its size") {
		t.Fatalf("template accepted an unmeasurable document: %v", err)
	}
	if recent := boundRecentShoppingItems(invalidRecent); len(recent) != 0 {
		t.Fatalf("recent list retained an invalid item: %+v", recent)
	}
}

func TestNewShoppingListValidatesSizeBeforeInsert(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	request := dto4listus.CreateListItemsRequest{
		ListRequest: listRequest(testSpaceID, dbo4listus.BuyGroceriesListID),
		Items:       []dto4listus.CreateListItemRequest{{ID: "big", ListItemBase: dbo4listus.ListItemBase{Title: strings.Repeat("B", 512<<10)}}},
	}
	if _, _, err := CreateListItems(userCtx(ctx, testUserID), request); !errors.Is(err, ErrShoppingListCapacity) {
		t.Fatalf("oversized shopping list insert: %v", err)
	}
}

func TestSaveShoppingPrice(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	user := userCtx(ctx, testUserID)
	request := dto4listus.CreateListItemsRequest{
		ListRequest:   listRequest(testSpaceID, dbo4listus.BuyGroceriesListID),
		WithRequestID: withRequestID,
		PriceEdit: &dto4listus.ShoppingPriceEdit{
			ItemID: "id-a", Expected: &dto4listus.ShoppingPriceEditBasis{},
			Price: &dbo4listus.ShoppingPrice{Currency: "EUR", RegularUnitPriceMinor: new(int64(225))},
		},
	}
	save := func(want error) dto4listus.CreateListItemResponse {
		t.Helper()
		response, _, err := CreateListItems(user, request)
		if !errors.Is(err, want) {
			t.Fatalf("save price: %v, want %v", err, want)
		}
		return response
	}
	save(facade.ErrNotFound)
	added := createItems(t, ctx, dbo4listus.BuyGroceriesListID, "Milk").CreatedItems[0]
	request.PriceEdit.ItemID = "missing"
	save(facade.ErrNotFound)
	request.PriceEdit.ItemID = added.ID
	save(facade.ErrConflict)
	request.PriceEdit.Expected.CreatedAtMS = added.CreatedAt.UnixMilli()
	wrongUnit := *request.PriceEdit.Expected
	wrongUnit.Unit = "L"
	request.PriceEdit.Expected = &wrongUnit
	save(facade.ErrConflict)
	request.PriceEdit.Expected.Unit = ""
	request.PriceEdit.Expected.Quantity = 2
	save(facade.ErrConflict)
	request.PriceEdit.Expected.Quantity = 0
	if got := save(nil); len(got.CreatedItems) != 1 || got.CreatedItems[0].ID != added.ID || !got.CreatedItems[0].MatchesRegularUnitPrice(*request.PriceEdit.Price) {
		t.Fatalf("saved response: %+v", got)
	}
	if got := save(nil); got.AlreadyApplied == nil {
		t.Fatal("retry did not return the existing receipt")
	}
	firstRequestID := request.WithRequestID
	freshID := func(suffix string) receipts4spaceus.WithRequestID {
		return receipts4spaceus.WithRequestID{RequestID: strings.TrimSuffix(requestID, "00") + suffix}
	}
	request.WithRequestID = freshID("01")
	save(facade.ErrConflict)
	request.PriceEdit.Expected.ShoppingPrice = *request.PriceEdit.Price
	save(nil) // an explicit save of the unchanged price
	request.WithRequestID = freshID("02")
	request.PriceEdit.Price = &dbo4listus.ShoppingPrice{}
	if got := save(nil); got.CreatedItems[0].RegularUnitPriceMinor != nil {
		t.Fatal("regular price was not removed")
	}
	request.WithRequestID = firstRequestID
	request.PriceEdit.Expected.ShoppingPrice = dbo4listus.ShoppingPrice{}
	request.PriceEdit.Price = &dbo4listus.ShoppingPrice{Currency: "EUR", RegularUnitPriceMinor: new(int64(225))}
	if got := save(nil); got.AlreadyApplied == nil || got.CreatedItems[0].RegularUnitPriceMinor != nil {
		t.Fatal("replay restored an older price")
	}

	list := dal4listus.NewListEntry(testSpaceID, dbo4listus.BuyGroceriesListID)
	if err := db.Get(ctx, list.Record); err != nil {
		t.Fatal(err)
	}
	store := func() {
		t.Helper()
		if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, list.Record)
		}); err != nil {
			t.Fatal(err)
		}
	}
	list.Data.Items[0].SourceManagement = sourceManagedItem()
	store()
	request.WithRequestID = freshID("03")
	save(facade.ErrForbidden)
	list.Data.Items[0].SourceManagement = nil
	list.Data.Items[0].Title = strings.Repeat("B", 512<<10)
	store()
	save(ErrShoppingListCapacity)
	add := dto4listus.CreateListItemsRequest{
		ListRequest: request.ListRequest,
		Items:       []dto4listus.CreateListItemRequest{{ID: "bread", ListItemBase: dbo4listus.ListItemBase{Title: "Bread"}}},
	}
	if _, _, err := CreateListItems(user, add); !errors.Is(err, ErrShoppingListCapacity) {
		t.Fatalf("full list accepted an additional item: %v", err)
	}
	add.Items[0].Title = list.Data.Items[0].Title
	add.Items[0].Emoji = list.Data.Items[0].Emoji
	if _, _, err := CreateListItems(user, add); err != nil {
		t.Fatalf("full list rejected a duplicate: %v", err)
	}
	list.Data.Items[0].Status = "done"
	list.Data.Items[0].ShoppingPrice = *request.PriceEdit.Price
	store()
	if got, _, err := CreateListItems(user, add); err != nil || len(got.CreatedItems) != 1 || got.CreatedItems[0].IsDone() {
		t.Fatalf("full list reopen: %+v, %v", got, err)
	}
	request.PriceEdit.Expected.ShoppingPrice = *request.PriceEdit.Price
	request.PriceEdit.Price = &dbo4listus.ShoppingPrice{Currency: "IQD", RegularUnitPriceMinor: new(int64(25_000))}
	save(nil)
	request.WithRequestID = freshID("04")
	request.PriceEdit.Expected.ShoppingPrice = *request.PriceEdit.Price
	request.PriceEdit.Price = &dbo4listus.ShoppingPrice{}
	save(nil)
	_, deleted, err := DeleteListItems(user, dto4listus.ListItemIDsRequest{ListRequest: request.ListRequest, ItemIDs: []string{added.ID}})
	if err != nil || len(deleted.Data.RecentItems) != 0 {
		t.Fatalf("full list delete retained the large item: %+v, %v", deleted.Data.RecentItems, err)
	}
	add.Items[0].Title, add.Items[0].Emoji = "Bread", ""
	if _, _, err := CreateListItems(user, add); err != nil {
		t.Fatalf("add after freeing capacity: %v", err)
	}
}
