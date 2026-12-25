package api4listus

import (
	"net/http"
	"strconv"

	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/listus/backend/facade4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/apicore/verify"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/strongo/validation"
)

// httpGetLists returns the lists of a space without their items
func httpGetLists(w http.ResponseWriter, r *http.Request) {
	ctx, err := apicore.VerifyRequestAndCreateUserContext(w, r, verify.NoContentAuthRequired)
	if err != nil {
		return
	}
	request := dto4spaceus.SpaceRequest{SpaceID: coretypes.SpaceID(r.URL.Query().Get("spaceID"))}
	response, err := facade4listus.GetLists(ctx, request)
	apicore.ReturnJSON(ctx, w, r, http.StatusOK, err, &response)
}

// httpGetList returns one page of a list
func httpGetList(w http.ResponseWriter, r *http.Request) {
	ctx, err := apicore.VerifyRequestAndCreateUserContext(w, r, verify.NoContentAuthRequired)
	if err != nil {
		return
	}
	query := r.URL.Query()
	request := dto4listus.GetListPageRequest{
		ListRequest: getListRequestParamsFromURL(r),
		Limit:       dto4listus.MaxListPageSize,
		Cursor:      query.Get("cursor"),
	}
	if limit := query.Get("limit"); limit != "" {
		if request.Limit, err = strconv.Atoi(limit); err != nil {
			apicore.ReturnError(ctx, w, r, validation.NewErrBadRequestFieldValue("limit", "must be a number"))
			return
		}
	}
	response, err := facade4listus.GetListPage(ctx, request)
	apicore.ReturnJSON(ctx, w, r, http.StatusOK, err, &response)
}
