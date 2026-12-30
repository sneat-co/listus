package dbo4listus

import (
	_ "embed"
	"encoding/json"

	"github.com/strongo/validation"
)

// MaxShoppingMinor is the largest integer representable exactly by web clients.
const MaxShoppingMinor int64 = 1<<53 - 1

// Current ISO 4217 codes with numeric minor-unit exponents from SIX List One,
// published 2026-09-17. This table is also bundled by the web client.
// https://www.six-group.com/dam/download/financial-information/data-center/iso-currrency/lists/list-one.xml
// Keep the scale of previously accepted codes stable when updating this table.
//
//go:embed shopping_currency_exponents.json
var shoppingCurrencyData []byte

var shoppingCurrencyExponents = parseShoppingCurrencyData(shoppingCurrencyData)

func parseShoppingCurrencyData(data []byte) map[string]int {
	var exponents map[string]int
	if err := json.Unmarshal(data, &exponents); err != nil {
		panic(err)
	}
	return exponents
}

func ShoppingCurrencyExponent(code string) (int, bool) {
	exponent, ok := shoppingCurrencyExponents[code]
	return exponent, ok
}

// ShoppingPrice embeds the optional regular price for one existing shopping
// unit (or one item when there is no unit). Zero is a known price.
type ShoppingPrice struct {
	Currency              string `json:"currency,omitempty" firestore:"currency,omitempty"`
	RegularUnitPriceMinor *int64 `json:"regularUnitPriceMinor,omitempty" firestore:"regularUnitPriceMinor,omitempty"`
}

func (v ShoppingPrice) Validate() error {
	if v.Currency == "" && v.RegularUnitPriceMinor == nil {
		return nil
	}
	if _, ok := ShoppingCurrencyExponent(v.Currency); !ok {
		return validation.NewErrBadRecordFieldValue("currency", "use a three-letter ISO 4217 currency code")
	}
	if v.RegularUnitPriceMinor == nil || *v.RegularUnitPriceMinor < 0 || *v.RegularUnitPriceMinor > MaxShoppingMinor {
		return validation.NewErrBadRecordFieldValue("regularUnitPriceMinor", "must be a nonnegative safe integer")
	}
	return nil
}

func (v ShoppingPrice) MatchesRegularUnitPrice(other ShoppingPrice) bool {
	if v.Currency != other.Currency || (v.RegularUnitPriceMinor == nil) != (other.RegularUnitPriceMinor == nil) {
		return false
	}
	return v.RegularUnitPriceMinor == nil || *v.RegularUnitPriceMinor == *other.RegularUnitPriceMinor
}
