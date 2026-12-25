package dto4listus

import (
	"errors"
	"testing"

	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/validation"
)

const requestID = "123e4567-e89b-12d3-a456-426614174000"

func listRequest(listID dbo4listus.ListKey) ListRequest {
	return ListRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: "space1"}, ListID: listID}
}

func TestGetListPageRequest_Validate(t *testing.T) {
	for _, tt := range []struct {
		listID dbo4listus.ListKey
		limit  int
		ok     bool
	}{
		{"do!tasks", 1, true},
		{"do!tasks", MaxListPageSize, true},
		{"do!tasks", 0, false},
		{"do!tasks", MaxListPageSize + 1, false},
		{"tasks", 1, false},
	} {
		err := (&GetListPageRequest{ListRequest: listRequest(tt.listID), Limit: tt.limit}).Validate()
		if (err == nil) != tt.ok || err != nil && !errors.Is(err, facade.ErrBadRequest) && !validation.IsBadRequestError(err) {
			t.Errorf("list %s, limit %d: %v", tt.listID, tt.limit, err)
		}
	}
}

func TestNewListItems(t *testing.T) {
	items := NewListItems([]*dbo4listus.ListItemBrief{
		{ID: "a", ListItemBase: dbo4listus.ListItemBase{Title: "Milk", Emoji: "🥛", Quantity: 2, Unit: "l"}},
		{ID: "b", ListItemBase: dbo4listus.ListItemBase{Title: "Tea", Status: const4listus.ListItemStatusDone}},
	})
	if len(items) != 2 || items[0] != (ListItem{ID: "a", Title: "Milk", Emoji: "🥛", Quantity: 2, Unit: "l"}) ||
		items[1] != (ListItem{ID: "b", Title: "Tea", IsDone: true}) {
		t.Errorf("got %+v", items)
	}
}

func TestARequestIDNeedsACompleteRequest(t *testing.T) {
	item := CreateListItemRequest{ListItemBase: dbo4listus.ListItemBase{Title: "Milk"}}
	for _, tt := range []struct {
		name, requestID string
		listID          dbo4listus.ListKey
		items           []CreateListItemRequest
		ok              bool
	}{
		{"complete", requestID, "do!tasks", []CreateListItemRequest{item}, true},
		{"not a UUID", "1", "do!tasks", []CreateListItemRequest{item}, false},
		{"malformed list ID", requestID, "tasks", []CreateListItemRequest{item}, false},
		{"no items", requestID, "do!tasks", nil, false},
		{"older client", "", "tasks", nil, true},
	} {
		err := CreateListItemsRequest{
			ListRequest: listRequest(tt.listID), Items: tt.items,
			WithRequestID: receipts4spaceus.WithRequestID{RequestID: tt.requestID},
		}.Validate()
		if (err == nil) != tt.ok {
			t.Errorf("%s: %v", tt.name, err)
		}
	}
}
