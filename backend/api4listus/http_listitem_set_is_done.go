package api4listus

import (
	"net/http"

	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/listus/backend/facade4listus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/verify"
)

var (
	setListItemsIsDone     = facade4listus.SetListItemsIsDone
	setListItemsIsDoneOnce = facade4listus.SetListItemsIsDoneOnce
)

// httpPostSetListItemsIsDone marks list items as completed
func httpPostSetListItemsIsDone(w http.ResponseWriter, r *http.Request) {
	var request dto4listus.ListItemsSetIsDoneRequest
	request.ListRequest = getListRequestParamsFromURL(r)
	ctx, err := apicore.VerifyAuthenticatedRequestAndDecodeBody(w, r, verify.DefaultJsonWithAuthRequired, &request)
	if err != nil {
		return
	}
	if err = request.Validate(); err != nil {
		apicore.ReturnError(r.Context(), w, r, err)
		return
	}
	if request.RequestID != "" { // the answer to a repeat needs a body, which 204 cannot have
		var response dto4listus.ListItemsSetIsDoneResponse
		response, err = setListItemsIsDoneOnce(ctx, request)
		apicore.ReturnJSON(ctx, w, r, http.StatusOK, err, &response)
		return
	}
	_, _, err = setListItemsIsDone(ctx, request)
	apicore.ReturnJSON(ctx, w, r, http.StatusNoContent, err, nil)
}
