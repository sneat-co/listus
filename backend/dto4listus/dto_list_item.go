package dto4listus

import (
	"fmt"
	"strings"

	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/validate"
	"github.com/strongo/validation"
)

// CreateListItemsRequest DTO
type CreateListItemsRequest struct {
	ListRequest
	receipts4spaceus.WithRequestID
	Items     []CreateListItemRequest `json:"items"`
	PriceEdit *ShoppingPriceEdit      `json:"priceEdit,omitempty"`
}

// Validate returns error if not valid
func (v CreateListItemsRequest) Validate() error {
	if err := v.SpaceRequest.Validate(); err != nil {
		return err
	}
	if v.PriceEdit != nil {
		return v.validatePriceEdit()
	}
	for i, item := range v.Items {
		if err := item.Validate(); err != nil {
			return validation.NewErrBadRequestFieldValue(fmt.Sprintf("items[%d]", i), err.Error())
		}
	}
	return validateRepeatable(v.WithRequestID, v.ListRequest, "items", len(v.Items))
}

// validateRepeatable checks what is only required of a request with a requestID.
// Older clients may leave these out, and get the same answer as before.
func validateRepeatable(id receipts4spaceus.WithRequestID, list ListRequest, field string, count int) error {
	if id.RequestID == "" {
		return nil
	}
	if err := id.ValidateRequestID(); err != nil {
		return err
	}
	if err := list.ListID.Validate(); err != nil {
		return validation.NewErrBadRequestFieldValue("listID", err.Error())
	}
	if count == 0 {
		return validation.NewErrRequestIsMissingRequiredField(field)
	}
	return nil
}

type CreateListItemRequest struct {
	ID string `json:"id"`
	dbo4listus.ListItemBase
}

func (v CreateListItemRequest) Validate() error {
	if strings.TrimSpace(v.ID) != "" {
		if err := validate.RecordID(v.ID); err != nil {
			return validation.NewErrBadRequestFieldValue("id", err.Error())
		}
	}
	if err := v.ListItemBase.Validate(); err != nil {
		return validation.NewBadRequestError(err)
	}
	if v.Linkage != nil {
		return validation.NewErrBadRequestFieldValue("linkage", "is server managed")
	}
	if v.SourceManagement != nil {
		return validation.NewErrBadRequestFieldValue("sourceManagement", "is server managed")
	}
	if v.DateTask != nil {
		return validation.NewErrBadRequestFieldValue("dateTask", "is server managed")
	}
	if v.Currency != "" || v.RegularUnitPriceMinor != nil {
		return validation.NewErrBadRequestFieldValue("regularUnitPriceMinor", "use priceEdit for an existing shopping item")
	}
	return nil
}

// CreateListItemResponse DTO
type CreateListItemResponse struct {
	CreatedItems []*dbo4listus.ListItemBrief `json:"items"`
	// AlreadyOpen are the IDs of those items that were open on the list before.
	// Only a request with a requestID gets it.
	AlreadyOpen []string `json:"alreadyOpen,omitempty"`
	// AlreadyApplied is set if this request was applied before. The items are
	// then those of the first answer that are still on the list, as they are now.
	AlreadyApplied *receipts4spaceus.Applied `json:"alreadyApplied,omitempty"`
}

// ListItemIDsRequest DTO
type ListItemIDsRequest struct {
	ListRequest
	ItemIDs []string `json:"itemIDs"`
}

// Validate returns error if not valid
func (v ListItemIDsRequest) Validate() error {
	if err := v.ListRequest.Validate(); err != nil {
		return err
	}
	// Intentionally do not check for empty ItemIDs
	//if len(v.ItemIDs) == 0 {
	//	return validation.NewErrRequestIsMissingRequiredField("itemIDs")
	//}
	for i, id := range v.ItemIDs {
		if strings.TrimSpace(id) == "" {
			return validation.NewErrRecordIsMissingRequiredField(fmt.Sprintf("itemIDs[%d]", i))
		}
	}
	return nil
}

// ReorderListItemsRequest DTO
type ReorderListItemsRequest struct {
	ListItemIDsRequest
	ToIndex int `json:"toIndex"`
}

// Validate returns error if not valid
func (v ReorderListItemsRequest) Validate() error {
	if err := v.ListItemIDsRequest.Validate(); err != nil {
		return err
	}
	if v.ToIndex < 0 {
		return validation.NewErrBadRecordFieldValue("toIndex", "must be >= 0")
	}
	return nil
}

// ListItemsSetIsDoneRequest DTO
type ListItemsSetIsDoneRequest struct {
	ListItemIDsRequest
	receipts4spaceus.WithRequestID
	IsDone bool `json:"isDone"`
}

// Validate returns error if not valid
func (v ListItemsSetIsDoneRequest) Validate() error {
	if err := v.ListItemIDsRequest.Validate(); err != nil {
		return err
	}
	return validateRepeatable(v.WithRequestID, v.ListRequest, "itemIDs", len(v.ItemIDs))
}
