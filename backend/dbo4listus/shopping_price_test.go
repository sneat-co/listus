package dbo4listus

import (
	"encoding/json"
	"testing"

	"github.com/sneat-co/listus/backend/const4listus"
)

func TestShoppingPriceFields(t *testing.T) {
	var zero int64
	valid := ShoppingPrice{"EUR", &zero}
	for name, tc := range map[string]struct {
		price ShoppingPrice
		valid bool
	}{
		"absent": {ShoppingPrice{}, true}, "zero": {valid, true},
		"missing currency": {ShoppingPrice{"", &zero}, false},
		"fake code":        {ShoppingPrice{"ZZZ", &zero}, false},
		"unknown":          {ShoppingPrice{"XXX", &zero}, false},
		"test":             {ShoppingPrice{"XTS", &zero}, false},
		"lowercase":        {ShoppingPrice{"eur", &zero}, false},
		"missing price":    {ShoppingPrice{"EUR", nil}, false},
		"negative":         {ShoppingPrice{"EUR", new(int64(-1))}, false},
		"overflow":         {ShoppingPrice{"EUR", new(MaxShoppingMinor + 1)}, false},
	} {
		if got := tc.price.Validate() == nil; got != tc.valid {
			t.Errorf("%s: valid = %t", name, got)
		}
	}
	if !(ShoppingPrice{}).MatchesRegularUnitPrice(ShoppingPrice{}) || !valid.MatchesRegularUnitPrice(ShoppingPrice{"EUR", new(int64(0))}) ||
		valid.MatchesRegularUnitPrice(ShoppingPrice{"USD", &zero}) || valid.MatchesRegularUnitPrice(ShoppingPrice{"EUR", new(int64(1))}) || valid.MatchesRegularUnitPrice(ShoppingPrice{"EUR", nil}) {
		t.Fatal("price equality must distinguish missing, zero, amount, and currency")
	}
	encoded, err := json.Marshal(ListItemBase{Title: "Sample", ShoppingPrice: valid})
	if err != nil || string(encoded) != `{"title":"Sample","currency":"EUR","regularUnitPriceMinor":0}` {
		t.Fatalf("embedded fields: %s (%v)", encoded, err)
	}
}

func TestAddListItemKeepsPriceForCompatibleUnit(t *testing.T) {
	price := ShoppingPrice{"EUR", new(int64(225))}
	for name, tc := range map[string]struct {
		quantity float64
		unit     string
		want     ShoppingPrice
		wantQty  float64
	}{
		"no new quantity": {0, "", price, 2},
		"same unit":       {3, "L", price, 3},
		"different unit":  {4, "mL", ShoppingPrice{}, 4},
	} {
		t.Run(name, func(t *testing.T) {
			previous := &ListItemBrief{ID: "milk", ListItemBase: ListItemBase{Title: "Milk", Status: const4listus.ListItemStatusDone, Quantity: 2, Unit: "L", ShoppingPrice: price}}
			list := ListDbo{ListBase: ListBase{Type: ListTypeToBuy}, Items: []*ListItemBrief{previous}}
			got := list.AddListItem(&ListItemBrief{ID: "replacement", ListItemBase: ListItemBase{Title: "Milk", Quantity: tc.quantity, Unit: tc.unit}})
			if got.ID != "milk" || got.IsDone() || got.Quantity != tc.wantQty || !got.MatchesRegularUnitPrice(tc.want) {
				t.Fatalf("reopened: %+v", got)
			}
		})
	}
}
