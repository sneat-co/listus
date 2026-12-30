// Package shopping4listus projects shopping estimates from one loaded list.
package shopping4listus

import (
	"maps"
	"math"
	"math/big"
	"slices"
	"strconv"
	"strings"

	"github.com/sneat-co/listus/backend/dbo4listus"
)

type CurrencyTotal struct {
	Currency    string `json:"currency"`
	AmountMinor int64  `json:"amountMinor"`
}

type ListEstimate struct {
	SpaceID               string             `json:"spaceID"`
	ListID                dbo4listus.ListKey `json:"listID"`
	UnpricedCount         int                `json:"unpricedCount"`
	Totals                []CurrencyTotal    `json:"totals"`
	UnavailableCurrencies []string           `json:"unavailableCurrencies"`
}

// EstimateShoppingList takes an authorized, current, complete list snapshot
// and its key from the caller. It performs no reads or writes.
func EstimateShoppingList(spaceID string, listID dbo4listus.ListKey, list *dbo4listus.ListDbo) *ListEstimate {
	if strings.TrimSpace(spaceID) == "" || listID.Validate() != nil || listID.ListType() != dbo4listus.ListTypeToBuy || list == nil || list.Type != dbo4listus.ListTypeToBuy {
		return nil
	}
	result := &ListEstimate{SpaceID: spaceID, ListID: listID, Totals: []CurrencyTotal{}, UnavailableCurrencies: []string{}}
	totals := make(map[string]int64)
	unavailable := make(map[string]bool)
	for _, item := range list.Items {
		if item != nil && item.IsDone() {
			continue
		}
		if item == nil || item.RegularUnitPriceMinor == nil || item.ShoppingPrice.Validate() != nil || !validQuantity(item.Quantity) {
			result.UnpricedCount++
			continue
		}
		code := item.Currency
		amount, safe := lineMinor(*item.RegularUnitPriceMinor, item.Quantity)
		if !safe || totals[code] > dbo4listus.MaxShoppingMinor-amount {
			unavailable[code] = true
			continue
		}
		totals[code] += amount
	}
	for _, code := range slices.Sorted(maps.Keys(totals)) {
		if !unavailable[code] {
			result.Totals = append(result.Totals, CurrencyTotal{Currency: code, AmountMinor: totals[code]})
		}
	}
	result.UnavailableCurrencies = slices.Sorted(maps.Keys(unavailable))
	if result.UnavailableCurrencies == nil {
		result.UnavailableCurrencies = []string{}
	}
	return result
}

func validQuantity(quantity float64) bool {
	return quantity >= 0 && !math.IsInf(quantity, 0)
}

func lineMinor(priceMinor int64, quantity float64) (int64, bool) {
	if quantity == 0 {
		// A legacy unset quantity has always meant one item when priced per each.
		return priceMinor, true
	}
	// Use the shortest round-trip decimal of the stored amount and round half
	// up once per line. Binary floating-point multiplication would lose cents.
	amount, _ := new(big.Rat).SetString(strconv.FormatFloat(quantity, 'f', -1, 64))
	amount.Mul(amount, new(big.Rat).SetInt64(priceMinor))
	amount.Add(amount, big.NewRat(1, 2))
	rounded := new(big.Int).Quo(amount.Num(), amount.Denom())
	if !rounded.IsInt64() || rounded.Int64() > dbo4listus.MaxShoppingMinor {
		return 0, false
	}
	return rounded.Int64(), true
}
