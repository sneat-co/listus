package api4listus

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/listus/backend/movius/tmdbclient"
	"github.com/sneat-co/sneat-ext-contracts/calendarius/calendariusmodels"
	calendarfacade "github.com/sneat-co/sneat-ext-contracts/calendarius/facade4calendarius"
)

type fakeCalendar struct{}

func (fakeCalendar) PlanSourceLinkedDateTask(_ context.Context, _ dal.ReadwriteTransaction, _ string, r calendariusmodels.MutateSourceLinkedDateTaskRequest) (calendarfacade.PreparedSourceLinkedDateTaskMutation, error) {
	return fakeCalendarChange{Task: calendariusmodels.SourceLinkedDateTask{
		HappeningID: "h1", Revision: 1, Source: r.Source, Title: r.Title, DueDate: r.DueDate, State: r.State,
		ActionID: r.ActionID, ActionDisposition: r.ActionDisposition,
	}, Disposition: "changed"}, nil
}

type fakeCalendarChange calendariusmodels.SourceLinkedDateTaskMutation

func (v fakeCalendarChange) Result() calendariusmodels.SourceLinkedDateTaskMutation {
	return calendariusmodels.SourceLinkedDateTaskMutation(v)
}
func (fakeCalendarChange) Apply(context.Context, dal.ReadwriteTransaction) error { return nil }

type accessCase struct {
	query, body string
	member      int  // the status that a member gets
	reads       bool // a read shows the content of the space and writes nothing
	noSpace     bool // for everybody who is signed in, whatever their spaces
}

// Every registered route has a case. In a query and a body, $S is the space.
var accessCases = map[string]accessCase{
	"GET /v0/listus/lists":        {query: "spaceID=$S", member: 200, reads: true},
	"GET /v0/listus/list":         {query: "spaceID=$S&listID=do!tasks", member: 200, reads: true},
	"POST /v0/listus/create_list": {body: `{"spaceID":"$S","type":"do","title":"Chores"}`, member: 201},
	// TODO: deleting a list is not implemented, so a member gets an error too.
	"DELETE /v0/listus/delete_list":             {query: "spaceID=$S&listID=do!secret", body: `{}`, member: 500, reads: true},
	"POST /v0/listus/list_items_create":         {body: `{"spaceID":"$S","listID":"do!tasks","items":[{"title":"Rest"}]}`, member: 201},
	"POST /v0/listus/list_items_set_is_done":    {body: `{"spaceID":"$S","listID":"do!tasks","itemIDs":["itm1"],"isDone":true}`, member: 204},
	"DELETE /v0/listus/list_items_delete":       {query: "spaceID=$S&listID=do!tasks", body: `{"spaceID":"$S","listID":"do!tasks","itemIDs":["itm1"]}`, member: 201},
	"POST /v0/listus/list_items_reorder":        {body: `{"spaceID":"$S","listID":"do!tasks","itemIDs":["itm1"],"toIndex":1}`, member: 204},
	"POST /v0/listus/list_items_set_watch_with": {body: `{"spaceID":"$S","listID":"watch!movies","item":"mov1","watchWith":{"mode":"alone"}}`, member: 204},
	"POST /v0/listus/list_templates_apply":      {body: `{"spaceID":"$S","sourceListID":"do!secret","destinationListID":"do!tasks","requestID":"r1"}`, member: 200},
	"POST /v0/listus/movies/search":             {body: `{"query":"sea"}`, member: 200, noSpace: true},
	"POST /v0/listus/movies/resolve":            {body: `{"tmdbID":1}`, member: 200, noSpace: true},
	"POST /v0/listus/movies/identify":           {body: `{"description":"sea"}`, member: 200, noSpace: true},
	"POST /v0/listus/movies/add_to_watchlist":   {body: `{"spaceID":"$S","tmdbID":27205}`, member: 201},
	"POST /v0/listus/item_date_task_save":       {body: `{"spaceID":"$S","listID":"do!tasks","itemID":"itm1","operationID":"o1","dueDate":"2027-01-10","state":"active"}`, member: 200},
}

// repeatCases are routes that also have a way with a requestID.
var repeatCases = map[string]accessCase{
	"POST /v0/listus/list_items_create":      {body: `{"spaceID":"$S","listID":"do!tasks","requestID":"` + id1 + `","items":[{"title":"Rest"}]}`, member: 201},
	"POST /v0/listus/list_items_set_is_done": {body: `{"spaceID":"$S","listID":"do!tasks","requestID":"` + id1 + `","itemIDs":["itm1"],"isDone":true}`, member: 200},
}

func newSecretAPI(t *testing.T) *testAPI {
	api := newTestAPI(t)
	api.change("do!tasks", func(list *dbo4listus.ListDbo) {
		list.Items = []*dbo4listus.ListItemBrief{storedItem("itm1", "Secret task"), storedItem("itm2", "Secret chore")}
	})
	api.change("do!secret", func(list *dbo4listus.ListDbo) {
		list.Title, list.Items = "Secret list", []*dbo4listus.ListItemBrief{storedItem("itm3", "Secret plan")}
	})
	api.change("watch!movies", func(list *dbo4listus.ListDbo) {
		list.Items = []*dbo4listus.ListItemBrief{storedItem("mov1", "Secret movie")}
	})
	// This adds the space record of Listus, as in every space that uses it.
	api.add("ann", `{"spaceID":"family1","listID":"buy!groceries","items":[{"title":"Secret sauce"}]}`, 201)
	space := api.call("ann", http.MethodPost, "/v0/listus/create_list", `{"spaceID":"family1","type":"do","title":"Secret errands"}`)
	decode(t, space, 201)
	api.writes.reset()
	return api
}

func TestAccessToEveryRoute(t *testing.T) {
	oldSearch, oldResolve, oldIdentify := searchMovies, resolveMovie, identifyMovies
	t.Cleanup(func() { searchMovies, resolveMovie, identifyMovies = oldSearch, oldResolve, oldIdentify })
	movies := []tmdbclient.MovieSummary{{TmdbID: 1, Title: "The Sea"}}
	searchMovies = func(context.Context, dto4listus.MovieSearchRequest) (dto4listus.MovieSearchResponse, error) {
		return dto4listus.MovieSearchResponse{Movies: movies}, nil
	}
	identifyMovies = func(context.Context, dto4listus.MovieIdentifyRequest) (dto4listus.MovieIdentifyResponse, error) {
		return dto4listus.MovieIdentifyResponse{Movies: movies}, nil
	}
	resolveMovie = func(context.Context, dto4listus.MovieResolveRequest) (dto4listus.MovieResolveResponse, error) {
		return dto4listus.MovieResolveResponse{}, nil
	}

	routes := newTestAPI(t).routes
	for route := range routes {
		if _, ok := accessCases[route]; !ok {
			t.Errorf("%s is registered, but has no access case", route)
		}
	}
	for route, c := range accessCases {
		if routes[route] == nil {
			t.Errorf("%s has an access case, but is not registered", route)
			continue
		}
		t.Run(route, func(t *testing.T) { testAccess(t, route, c) })
	}
	for route, c := range repeatCases {
		t.Run(route+" with a requestID", func(t *testing.T) { testAccess(t, route, c) })
	}
}

func testAccess(t *testing.T, route string, c accessCase) {
	method, path, _ := strings.Cut(route, " ")
	call := func(api *testAPI, userID, spaceID string) (status int, body string) {
		w := api.call(userID, method, path+"?"+strings.ReplaceAll(c.query, "$S", spaceID), strings.ReplaceAll(c.body, "$S", spaceID))
		return w.Code, w.Body.String()
	}

	t.Run("member", func(t *testing.T) {
		api := newSecretAPI(t)
		status, body := call(api, "bob", "family1")
		if status != c.member {
			t.Fatalf("status = %d, want %d; body: %s", status, c.member, body)
		}
		// Otherwise the refusals below would prove nothing.
		if wrote := len(api.writes.keys) > 0; wrote == (c.reads || c.noSpace) {
			t.Errorf("wrote %v", api.writes.keys)
		}
		if c.reads && status == 200 && !strings.Contains(body, "Secret") {
			t.Errorf("the answer shows nothing of the space: %s", body)
		}
	})

	refused := func(t *testing.T, api *testAPI, userID, spaceID string) string {
		t.Helper()
		status, body := call(api, userID, spaceID)
		if status != http.StatusUnauthorized {
			t.Errorf("status = %d, want 401; body: %s", status, body)
		}
		if len(api.writes.keys) > 0 {
			t.Errorf("a refused call wrote %v", api.writes.keys)
		}
		for _, secret := range []string{"ecret", "itm", "mov1", "ann", "bob", "items", "movies"} {
			if strings.Contains(body, secret) {
				t.Errorf("a refused call shows %q: %s", secret, body)
			}
		}
		return body
	}
	t.Run("signed out", func(t *testing.T) { refused(t, newSecretAPI(t), "", "family1") })
	if c.noSpace {
		t.Run("outsider", func(t *testing.T) {
			if status, body := call(newSecretAPI(t), "eve", ""); status != c.member {
				t.Errorf("status = %d, want %d; body: %s", status, c.member, body)
			}
		})
		return
	}
	var missing string
	t.Run("missing space", func(t *testing.T) { missing = refused(t, newSecretAPI(t), "eve", "family2") })
	t.Run("outsider", func(t *testing.T) {
		if body := refused(t, newSecretAPI(t), "eve", "family1"); body != missing {
			t.Errorf("the answer tells that the space exists: %q, for a missing one: %q", body, missing)
		}
	})
	t.Run("removed member", func(t *testing.T) {
		api := newSecretAPI(t)
		api.setMembers("bob")
		if body := refused(t, api, "ann", "family1"); body != missing {
			t.Errorf("the answer tells that the space exists: %q, for a missing one: %q", body, missing)
		}
	})
}
