package dbo4listus

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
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

func TestShoppingCurrencyExponents(t *testing.T) {
	for code, want := range map[string]int{
		"EUR": 2, "JPY": 0, "KWD": 3, "RSD": 2, "ALL": 2, "IQD": 3,
		"LBP": 2, "AFN": 2, "SLE": 2, "XCG": 2, "ZWG": 2, "CLF": 4,
	} {
		if got, ok := ShoppingCurrencyExponent(code); !ok || got != want {
			t.Errorf("%s exponent = %d, supported = %t, want %d", code, got, ok, want)
		}
		if err := (ShoppingPrice{code, new(int64(0))}).Validate(); err != nil {
			t.Errorf("%s rejected: %v", code, err)
		}
	}
	defer func() {
		if recover() == nil {
			t.Error("an invalid embedded currency table must fail at startup")
		}
	}()
	parseShoppingCurrencyData([]byte("invalid"))
}

func TestWebAndGoUseTheSameShoppingCurrencyExponents(t *testing.T) {
	data, err := os.ReadFile("../../frontend/libs/extensions/listus/runtime/src/lib/shopping-currency-exponents.ts")
	if os.IsNotExist(err) {
		if _, gitErr := os.Stat("../../.git"); os.IsNotExist(gitErr) {
			t.Skip("the published Go module omits the frontend; parity is checked in the repository")
		}
	}
	if err != nil {
		t.Fatal(err)
	}
	_, mapping, found := strings.Cut(string(data), "export const currencyExponents = ")
	mapping, foundEnd := strings.CutSuffix(strings.TrimSpace(mapping), " as const;")
	if !found || !foundEnd || !reflect.DeepEqual(parseShoppingCurrencyData([]byte(mapping)), shoppingCurrencyExponents) {
		t.Fatal("Go and frontend currency exponents differ; rerun frontend/scripts/generate-shopping-currency-data.mjs")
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
