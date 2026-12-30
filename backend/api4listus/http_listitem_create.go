package api4listus

import (
	"errors"
	"net/http"

	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/listus/backend/facade4listus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/verify"
	"github.com/sneat-co/sneat-go-core/httpserver"
)

var createListItems = facade4listus.CreateListItems

// httpPostCreateListItems creates list items
func httpPostCreateListItems(w http.ResponseWriter, r *http.Request) {
	var request dto4listus.CreateListItemsRequest
	ctx, err := apicore.VerifyAuthenticatedRequestAndDecodeBody(w, r, verify.DefaultJsonWithAuthRequired, &request)
	if err != nil {
		return
	}
	var response dto4listus.CreateListItemResponse
	response, _, err = createListItems(ctx, request)
	if writeShoppingListCapacityError(w, r, err) {
		return
	}
	apicore.ReturnJSON(ctx, w, r, http.StatusCreated, err, &response)
}

func writeShoppingListCapacityError(w http.ResponseWriter, r *http.Request, err error) bool {
	if !errors.Is(err, facade4listus.ErrShoppingListCapacity) {
		return false
	}
	httpserver.AccessControlAllowOrigin(w, r)
	http.Error(w, facade4listus.ErrShoppingListCapacity.Error(), http.StatusRequestEntityTooLarge)
	return true
}
