package api4listus

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/sneat-co/listus/backend/dbo4listus"
)

func TestShoppingPriceUsesTheExistingAuthorizedSave(t *testing.T) {
	api := newTestAPI(t)
	milk := storedItem("milk", "Milk")
	milk.Quantity, milk.Unit = 2, "L"
	api.change(dbo4listus.BuyGroceriesListID, func(list *dbo4listus.ListDbo) {
		list.Items = []*dbo4listus.ListItemBrief{milk}
	})
	request := fmt.Sprintf(`{"spaceID":"family1","listID":"buy!groceries","requestID":%q,"priceEdit":{"itemID":"milk","expected":{"createdAtMS":%d,"quantity":2,"unit":"L"},"price":{"currency":"EUR","regularUnitPriceMinor":225}}}`, id1, milk.CreatedAt.UnixMilli())
	const endpoint = "/v0/listus/list_items_create"
	api.add("outsider", request, http.StatusUnauthorized)
	if len(api.writes.keys) != 0 {
		t.Fatalf("unauthorized save wrote %v", api.writes.keys)
	}
	response := api.call("bob", http.MethodPost, endpoint, request)
	if got := decode(t, response, http.StatusCreated); len(got.Items) != 1 || got.Items[0].ID != "milk" || !strings.Contains(response.Body.String(), `"regularUnitPriceMinor":225`) {
		t.Fatalf("successful price response: %s", response.Body)
	}
	if api.receipts() != 1 {
		t.Fatalf("first save wrote %v", api.writes.keys)
	}
	api.writes.reset()
	if replay := api.add("bob", request, http.StatusCreated); replay.AlreadyApplied == nil || len(api.writes.keys) != 0 {
		t.Fatalf("replay: %+v, wrote %v", replay, api.writes.keys)
	}
	api.add("bob", strings.Replace(request, "225", "250", 1), http.StatusConflict)
	api.add("bob", strings.Replace(request, id1, id2, 1), http.StatusConflict)
	api.setMembers("ann")
	api.add("bob", request, http.StatusUnauthorized)
	if len(api.writes.keys) != 0 {
		t.Fatalf("rejected save wrote %v", api.writes.keys)
	}
}

func TestFullShoppingListGetsDistinctHTTPStatus(t *testing.T) {
	api := newTestAPI(t)
	item := storedItem("item1", strings.Repeat("B", 512<<10))
	api.change(dbo4listus.BuyGroceriesListID, func(list *dbo4listus.ListDbo) {
		list.Items = []*dbo4listus.ListItemBrief{item}
	})
	price := fmt.Sprintf(`{"spaceID":"family1","listID":"buy!groceries","requestID":%q,"priceEdit":{"itemID":"item1","expected":{"createdAtMS":%d,"quantity":0,"unit":""},"price":{"currency":"SLE","regularUnitPriceMinor":225}}}`, id1, item.CreatedAt.UnixMilli())
	api.add("ann", price, http.StatusRequestEntityTooLarge)
	api.add("ann", strings.Replace(price, `"quantity":0`, `"quantity":2`, 1), http.StatusConflict)
	api.add("outsider", price, http.StatusUnauthorized)
	item.ShoppingPrice = dbo4listus.ShoppingPrice{Currency: "SLE", RegularUnitPriceMinor: new(int64(225))}
	api.change(dbo4listus.BuyGroceriesListID, func(list *dbo4listus.ListDbo) {
		list.Items = []*dbo4listus.ListItemBrief{item}
	})
	api.change("buy!template", func(list *dbo4listus.ListDbo) {
		list.Items = []*dbo4listus.ListItemBrief{storedItem("milk", "Milk")}
	})
	const template = `{"spaceID":"family1","sourceListID":"buy!template","destinationListID":"buy!groceries","requestID":"new-request"}`
	decode(t, api.call("ann", http.MethodPost, "/v0/listus/list_templates_apply", template), http.StatusRequestEntityTooLarge)
	if len(api.writes.keys) != 0 {
		t.Fatalf("failing requests wrote %v", api.writes.keys)
	}
}
