package dto4listus

import (
	"fmt"

	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/validation"
)

// MaxListPageSize is the largest and the default number of items on a page.
const MaxListPageSize = 100

// GetListsResponse holds the lists of a space.
type GetListsResponse struct {
	Lists []ListSummary `json:"lists"`
}

// ListSummary describes a list without its items.
type ListSummary struct {
	ID         dbo4listus.ListKey  `json:"id"`
	Type       dbo4listus.ListType `json:"type"`
	Title      string              `json:"title"`
	Emoji      string              `json:"emoji"`
	ItemsCount int                 `json:"itemsCount"`
}

// GetListPageRequest asks for one page of a list.
type GetListPageRequest struct {
	ListRequest
	Limit int
	// Cursor is the NextCursor of the previous page, empty for the first page.
	Cursor string
}

// Validate returns an error if the request is not valid
func (v *GetListPageRequest) Validate() error {
	if err := v.ListRequest.Validate(); err != nil {
		return fmt.Errorf("%w: %w", facade.ErrBadRequest, err)
	}
	if v.Limit < 1 || v.Limit > MaxListPageSize {
		return validation.NewErrBadRequestFieldValue("limit", fmt.Sprintf("must be from 1 to %d", MaxListPageSize))
	}
	return nil
}

// GetListPageResponse is one page of a list, in list order.
type GetListPageResponse struct {
	ID    dbo4listus.ListKey  `json:"id"`
	Type  dbo4listus.ListType `json:"type"`
	Title string              `json:"title"`
	Items []ListItem          `json:"items"`
	// Total is the number of items on the list, not on the page.
	Total      int    `json:"total"`
	NextCursor string `json:"nextCursor,omitempty"`
}

// ListItem is what a reader of a list needs to know about an item.
type ListItem struct {
	ID       string  `json:"id"`
	Title    string  `json:"title"`
	Emoji    string  `json:"emoji,omitempty"`
	IsDone   bool    `json:"isDone"`
	Quantity float64 `json:"quantity,omitempty"`
	Unit     string  `json:"unit,omitempty"`
}

// NewListItems converts stored items.
func NewListItems(items []*dbo4listus.ListItemBrief) []ListItem {
	result := make([]ListItem, len(items))
	for i, item := range items {
		result[i] = ListItem{
			ID:       item.ID,
			Title:    item.Title,
			Emoji:    item.Emoji,
			IsDone:   item.IsDone(),
			Quantity: item.Quantity,
			Unit:     item.Unit,
		}
	}
	return result
}

// ListItemsSetIsDoneResponse answers a request that has a requestID.
type ListItemsSetIsDoneResponse struct {
	// Items are the requested items that are on the list, as they are now.
	Items          []ListItem                `json:"items"`
	AlreadyApplied *receipts4spaceus.Applied `json:"alreadyApplied,omitempty"`
}
