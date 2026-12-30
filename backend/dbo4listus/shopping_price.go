package dbo4listus

import (
	"strings"

	"github.com/strongo/validation"
	"golang.org/x/text/currency"
)

// MaxShoppingMinor is the largest integer representable exactly by web clients.
const MaxShoppingMinor int64 = 1<<53 - 1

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
	unit, err := currency.ParseISO(v.Currency)
	if err != nil || v.Currency != strings.ToUpper(v.Currency) || unit.String() == "XXX" || v.Currency == "XTS" {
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
