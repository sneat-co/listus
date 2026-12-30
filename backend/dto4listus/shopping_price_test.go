package dto4listus

import (
	"testing"

	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
)

func TestShoppingPriceEditValidation(t *testing.T) {
	for name, change := range map[string]func(*CreateListItemsRequest){
		"invalid list ID":           func(r *CreateListItemsRequest) { r.ListID = "groceries" },
		"nonbuy list":               func(r *CreateListItemsRequest) { r.ListID = "do!tasks" },
		"ambiguous create and edit": func(r *CreateListItemsRequest) { r.Items = []CreateListItemRequest{{}} },
		"missing request ID":        func(r *CreateListItemsRequest) { r.RequestID = "" },
		"invalid request ID":        func(r *CreateListItemsRequest) { r.RequestID = "x" },
		"invalid item ID":           func(r *CreateListItemsRequest) { r.PriceEdit.ItemID = "bad id" },
		"missing expected basis":    func(r *CreateListItemsRequest) { r.PriceEdit.Expected = nil },
		"missing price object":      func(r *CreateListItemsRequest) { r.PriceEdit.Price = nil },
		"invalid price":             func(r *CreateListItemsRequest) { r.PriceEdit.Price.Currency = "EUR" },
		"valid clear":               nil,
	} {
		t.Run(name, func(t *testing.T) {
			request := CreateListItemsRequest{
				ListRequest:   validListRequest(),
				WithRequestID: receipts4spaceus.WithRequestID{RequestID: "123e4567-e89b-12d3-a456-426614174000"},
				PriceEdit:     &ShoppingPriceEdit{ItemID: "milk", Expected: &ShoppingPriceEditBasis{}, Price: &dbo4listus.ShoppingPrice{}},
			}
			request.ListID = dbo4listus.BuyGroceriesListID
			if change != nil {
				change(&request)
			}
			if err := request.Validate(); (err != nil) != (change != nil) {
				t.Fatalf("validate: %v", err)
			}
		})
	}
}

func TestOrdinaryCreateRejectsAnEmbeddedPrice(t *testing.T) {
	request := CreateListItemRequest{ListItemBase: dbo4listus.ListItemBase{
		Title: "Milk", ShoppingPrice: dbo4listus.ShoppingPrice{Currency: "EUR", RegularUnitPriceMinor: new(int64(0))},
	}}
	if err := request.Validate(); err == nil {
		t.Fatal("ordinary create must not silently overwrite a price")
	}
}
