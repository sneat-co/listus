package dto4listus

import (
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/sneat-go-core/validate"
	"github.com/strongo/validation"
)

// ShoppingPriceEdit changes an existing item in the normal item-save request.
// An empty Price clears both fields. Expected is the state the editor opened.
type ShoppingPriceEdit struct {
	ItemID   string                    `json:"itemID"`
	Expected *ShoppingPriceEditBasis   `json:"expected"`
	Price    *dbo4listus.ShoppingPrice `json:"price"`
}

type ShoppingPriceEditBasis struct {
	CreatedAtMS int64   `json:"createdAtMS"`
	Quantity    float64 `json:"quantity"`
	Unit        string  `json:"unit"`
	dbo4listus.ShoppingPrice
}

func (v CreateListItemsRequest) validatePriceEdit() error {
	if err := v.ListRequest.Validate(); err != nil {
		return err
	}
	if v.ListID.ListType() != dbo4listus.ListTypeToBuy || len(v.Items) != 0 {
		return validation.NewErrBadRequestFieldValue("priceEdit", "requires one existing shopping item")
	}
	if v.RequestID == "" {
		return validation.NewErrRequestIsMissingRequiredField("requestID")
	}
	if err := v.ValidateRequestID(); err != nil {
		return err
	}
	if err := validate.RecordID(v.PriceEdit.ItemID); err != nil {
		return validation.NewErrBadRequestFieldValue("itemID", err.Error())
	}
	if v.PriceEdit.Expected == nil {
		return validation.NewErrRequestIsMissingRequiredField("expected")
	}
	if v.PriceEdit.Price == nil {
		return validation.NewErrRequestIsMissingRequiredField("price")
	}
	if err := v.PriceEdit.Price.Validate(); err != nil {
		return validation.NewErrBadRequestFieldValue("price", err.Error())
	}
	return nil
}
