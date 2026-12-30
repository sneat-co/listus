package shopping4listus

import (
	"math"
	"reflect"
	"testing"

	"github.com/sneat-co/listus/backend/dbo4listus"
)

func shoppingItem(code string, price int64, quantity float64, status string) *dbo4listus.ListItemBrief {
	item := &dbo4listus.ListItemBrief{ListItemBase: dbo4listus.ListItemBase{
		ShoppingPrice: dbo4listus.ShoppingPrice{Currency: code, RegularUnitPriceMinor: &price},
		Quantity:      quantity,
	}}
	if status == "done" {
		item.Status = "done"
	}
	return item
}

func TestShoppingEstimate(t *testing.T) {
	list := &dbo4listus.ListDbo{ListBase: dbo4listus.ListBase{Type: "buy"}, Items: []*dbo4listus.ListItemBrief{
		shoppingItem("EUR", 225, 2, ""),         // 450 cents
		shoppingItem("EUR", 1, 0.5, ""),         // rounds half up to 1
		shoppingItem("EUR", 1, 0.49, ""),        // rounds to 0
		shoppingItem("EUR", 100, 1, "done"),     // completed, excluded
		shoppingItem("GBP", 100, 0, ""),         // unspecified, one each
		shoppingItem("USD", 0, 0, ""),           // explicitly free, not unknown
		shoppingItem("USD", 0, math.NaN(), ""),  // invalid quantity
		shoppingItem("USD", 0, math.Inf(1), ""), // invalid quantity
		shoppingItem("USD", 0, -0.5, ""),        // invalid quantity
		shoppingItem("ZZZ", 100, 1, ""),         // invalid currency
		{}, nil,                                 // unknown
	}}
	got := EstimateShoppingList("family", "buy!groceries", list)
	want := &ListEstimate{
		SpaceID: "family", ListID: "buy!groceries", UnpricedCount: 6,
		Totals: []CurrencyTotal{{"EUR", 451}, {"GBP", 100}, {"USD", 0}}, UnavailableCurrencies: []string{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("estimate: %+v, want %+v", got, want)
	}
	if got := EstimateShoppingList("family", "buy!groceries", &dbo4listus.ListDbo{ListBase: dbo4listus.ListBase{Type: "buy"}, Items: list.Items[:1]}); !reflect.DeepEqual(got.Totals, []CurrencyTotal{{"EUR", 450}}) {
		t.Fatalf("two at €2.25: %+v", got)
	}
	if EstimateShoppingList(" ", "buy!groceries", list) != nil || EstimateShoppingList("family", "groceries", list) != nil ||
		EstimateShoppingList("family", "do!tasks", list) != nil || EstimateShoppingList("family", "buy!groceries", nil) != nil ||
		EstimateShoppingList("family", "buy!groceries", &dbo4listus.ListDbo{ListBase: dbo4listus.ListBase{Type: "do"}}) != nil {
		t.Fatal("projection accepted a nonshopping or missing snapshot")
	}
}

func TestShoppingEstimateWithholdsOverflowPerCurrency(t *testing.T) {
	list := &dbo4listus.ListDbo{ListBase: dbo4listus.ListBase{Type: "buy"}, Items: []*dbo4listus.ListItemBrief{
		shoppingItem("EUR", dbo4listus.MaxShoppingMinor, 1, ""),
		shoppingItem("EUR", 1, 1, ""),
		shoppingItem("GBP", dbo4listus.MaxShoppingMinor, math.MaxFloat64, ""),
		shoppingItem("USD", dbo4listus.MaxShoppingMinor, 2, ""),
		shoppingItem("CAD", 225, 2, ""),
	}}
	got := EstimateShoppingList("family", "buy!to-buy", list)
	if got.UnpricedCount != 0 || !reflect.DeepEqual(got.Totals, []CurrencyTotal{{"CAD", 450}}) ||
		!reflect.DeepEqual(got.UnavailableCurrencies, []string{"EUR", "GBP", "USD"}) {
		t.Fatalf("overflow: %+v", got)
	}
}
