package api4listus

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const (
	id1 = "123e4567-e89b-12d3-a456-426614174000"
	id2 = "123e4567-e89b-12d3-a456-426614174001"

	groceries = "/v0/listus/list?spaceID=family1&listID=buy!groceries"
)

func addBody(requestID string, titles ...string) string {
	items := make([]string, len(titles))
	for i, title := range titles {
		items[i] = `{"title":"` + title + `"}`
	}
	id := ""
	if requestID != "" {
		id = `"requestID":"` + requestID + `",`
	}
	return `{"spaceID":"family1","listID":"buy!groceries",` + id + `"items":[` + strings.Join(items, ",") + `]}`
}

func doneBody(requestID string, isDone string, itemIDs ...string) string {
	return strings.Replace(`{"spaceID":"family1","listID":"buy!groceries","requestID":"`+requestID+`","itemIDs":["`+
		strings.Join(itemIDs, `","`)+`"],"isDone":`+isDone+`}`, `"requestID":"",`, "", 1)
}

func (api *testAPI) receipts() (count int) {
	for _, key := range api.writes.keys {
		if strings.Contains(key, "assistantReceipts") {
			count++
		}
	}
	return
}

// both calls send at the same moment.
func both(call func() *httptest.ResponseRecorder) (results [2]*httptest.ResponseRecorder) {
	var wg sync.WaitGroup
	for i := range results {
		wg.Go(func() { results[i] = call() })
	}
	wg.Wait()
	return
}

func TestLostAnswer(t *testing.T) {
	api := newTestAPI(t)
	before := time.Now().Add(-time.Second)
	first := api.add("ann", addBody(id1, "milk"), 201)
	if first.AlreadyApplied != nil || first.AlreadyOpen != nil || len(first.Items) != 1 {
		t.Fatalf("first answer: %+v", first)
	}
	api.writes.reset()
	for _, w := range both(func() *httptest.ResponseRecorder {
		return api.call("ann", http.MethodPost, "/v0/listus/list_items_create", addBody(strings.ToUpper(id1), "milk"))
	}) {
		repeat := decode(t, w, 201)
		if repeat.itemIDs() != first.itemIDs() || repeat.AlreadyApplied == nil ||
			!slices.Equal(repeat.AlreadyApplied.ResultIDs, []string{first.Items[0].ID}) ||
			repeat.AlreadyApplied.AppliedAt.Before(before) || repeat.AlreadyApplied.AppliedAt.After(time.Now()) {
			t.Errorf("repeated answer: %s", w.Body)
		}
	}
	if len(api.writes.keys) > 0 {
		t.Errorf("a repeat wrote %v", api.writes.keys)
	}
	if list := api.get(groceries, 200); list.Total != 1 {
		t.Errorf("list: %+v", list)
	}
}

func TestSameRequestTwiceAtOnce(t *testing.T) {
	api := newTestAPI(t)
	applied := 0
	for _, w := range both(func() *httptest.ResponseRecorder {
		return api.call("ann", http.MethodPost, "/v0/listus/list_items_create", addBody(id1, "milk"))
	}) {
		if decode(t, w, 201).AlreadyApplied != nil {
			applied++
		}
	}
	if list := api.get(groceries, 200); list.Total != 1 || applied != 1 {
		t.Errorf("%d answers say already applied; list: %+v", applied, list)
	}
}

func TestBoughtMeanwhile(t *testing.T) {
	api := newTestAPI(t)
	milk := api.add("ann", addBody(id1, "milk"), 201).itemIDs()
	api.setDone("bob", doneBody("", "true", milk), 204)
	api.writes.reset()
	repeat := api.add("ann", addBody(id1, "milk"), 201)
	if repeat.itemIDs() != milk || repeat.Items[0].Status != "done" || repeat.AlreadyOpen != nil {
		t.Errorf("repeated answer: %+v", repeat)
	}
	if list := api.get(groceries, 200); !list.Items[0].IsDone || len(api.writes.keys) > 0 {
		t.Errorf("list: %+v; wrote %v", list, api.writes.keys)
	}
}

func TestSetDoneIsNotRepeatedAfterTheItemWasOpenedAgain(t *testing.T) {
	api := newTestAPI(t)
	items := api.add("ann", addBody("", "milk", "bread", "tea"), 201).Items
	milk, bread := items[0].ID, items[1].ID
	api.setDone("bob", doneBody("", "true", bread), 204)
	api.writes.reset()

	first := api.setDone("ann", doneBody(id1, "true", milk, bread, milk, "gone"), 200)
	if first.itemIDs() != milk+" "+bread || !first.Items[0].IsDone || !first.Items[1].IsDone || first.AlreadyApplied != nil {
		t.Errorf("first answer: %+v", first)
	}
	if api.receipts() != 1 {
		t.Errorf("wrote %v", api.writes.keys)
	}
	api.setDone("bob", doneBody("", "false", milk), 204)
	api.writes.reset()

	repeat := api.setDone("ann", doneBody(id1, "true", milk, bread, milk, "gone"), 200)
	if repeat.itemIDs() != milk+" "+bread || repeat.Items[0].IsDone || repeat.AlreadyApplied == nil ||
		!slices.Equal(repeat.AlreadyApplied.ResultIDs, []string{milk, bread}) {
		t.Errorf("repeated answer: %+v", repeat)
	}
	if list := api.get(groceries, 200); list.Items[0].IsDone || len(api.writes.keys) > 0 {
		t.Errorf("list: %+v; wrote %v", list, api.writes.keys)
	}
	api.setDone("ann", doneBody(id1, "false", milk), 409)
}

func TestARepeatGetsItsAnswerWhenTheItemOrTheListIsGone(t *testing.T) {
	const chores = "do!chores"
	addToChores := strings.Replace(addBody(id1, "sweep"), "buy!groceries", chores, 1)
	setDone := strings.Replace(doneBody(id2, "true", "itm1"), "buy!groceries", chores, 1)
	for name, remove := range map[string]func(api *testAPI){
		"items": func(api *testAPI) { api.change(chores, func(list *dbo4listus.ListDbo) { list.Items = nil }) },
		"list":  func(api *testAPI) { api.remove(chores) },
	} {
		t.Run(name, func(t *testing.T) {
			api := newTestAPI(t)
			api.change(chores, func(list *dbo4listus.ListDbo) {
				list.Items = []*dbo4listus.ListItemBrief{storedItem("itm1", "dust")}
			})
			added := api.add("ann", addToChores, 201).itemIDs()
			api.setDone("ann", setDone, 200)
			remove(api)
			api.writes.reset()
			for wantID, repeat := range map[string]*httptest.ResponseRecorder{
				added:  api.call("ann", http.MethodPost, "/v0/listus/list_items_create", addToChores),
				"itm1": api.call("ann", http.MethodPost, "/v0/listus/list_items_set_is_done", setDone),
			} {
				a := decode(t, repeat, repeat.Code)
				if repeat.Code >= 300 || a.AlreadyApplied == nil || !slices.Equal(a.AlreadyApplied.ResultIDs, []string{wantID}) ||
					!strings.Contains(repeat.Body.String(), `"items":[]`) {
					t.Errorf("status %d, body: %s", repeat.Code, repeat.Body)
				}
			}
			if len(api.writes.keys) > 0 {
				t.Errorf("a repeat wrote %v", api.writes.keys)
			}
		})
	}
}

func TestOtherContent(t *testing.T) {
	api := newTestAPI(t)
	api.add("ann", addBody(id1, "milk"), 201)
	api.writes.reset()
	api.add("ann", addBody(id1, "milk", "bread"), 409)
	if list := api.get(groceries, 200); list.Total != 1 || len(api.writes.keys) > 0 {
		t.Errorf("list: %+v; wrote %v", list, api.writes.keys)
	}
}

func TestFailedChange(t *testing.T) {
	api := newTestAPI(t)
	api.db = &interruptedDB{DB: api.writes}
	api.add("ann", addBody(id1, "milk"), 500)
	if a := api.add("ann", addBody(id1, "milk"), 201); a.AlreadyApplied != nil || len(a.Items) != 1 {
		t.Errorf("answer: %+v", a)
	}
	if list := api.get(groceries, 200); list.Total != 1 {
		t.Errorf("list: %+v", list)
	}
}

// Firestore runs a transaction again after a conflict. The answer must be that
// of the last attempt alone.
func TestEveryAttemptStartsAfresh(t *testing.T) {
	retry := func(api *testAPI, between func()) {
		api.db = &interruptedDB{DB: api.writes, retry: true, between: between}
	}

	t.Run("add", func(t *testing.T) {
		api := newTestAPI(t)
		api.add("bob", addBody("", "tea"), 201)
		retry(api, func() {
			api.change("buy!groceries", func(list *dbo4listus.ListDbo) { list.Items[0].Status = const4listus.ListItemStatusDone })
		})
		a := api.add("ann", addBody(id1, "tea", "milk"), 201)
		if len(a.Items) != 2 || a.AlreadyOpen != nil || a.AlreadyApplied != nil {
			t.Errorf("answer: %+v", a)
		}
	})
	t.Run("another attempt of the client was faster", func(t *testing.T) {
		api := newTestAPI(t)
		api.add("bob", addBody("", "tea"), 201)
		var milk string
		retry(api, func() { milk = api.add("ann", addBody(id1, "tea", "milk"), 201).itemIDs() })
		if a := api.add("ann", addBody(id1, "tea", "milk"), 201); a.itemIDs() != milk || a.AlreadyApplied == nil || a.AlreadyOpen != nil {
			t.Errorf("answer: %+v", a)
		}
	})
	t.Run("set done", func(t *testing.T) {
		api := newTestAPI(t)
		milk := api.add("bob", addBody("", "milk"), 201).itemIDs()
		retry(api, nil)
		a := api.setDone("ann", doneBody(id1, "true", milk), 200)
		if a.itemIDs() != milk || !a.Items[0].IsDone || a.AlreadyApplied != nil {
			t.Errorf("answer: %+v", a)
		}
	})
}

func TestRemovedMember(t *testing.T) {
	api := newTestAPI(t)
	milk := api.add("ann", addBody(id1, "milk"), 201).itemIDs()
	api.setMembers("bob")
	api.writes.reset()
	var bodies []string
	for _, body := range []string{addBody(id1, "milk"), addBody(id1, "bread"), addBody(id2, "milk")} { // repeated, other content, new
		w := api.call("ann", http.MethodPost, "/v0/listus/list_items_create", body)
		if w.Code != 401 || strings.Contains(w.Body.String(), milk) || strings.Contains(w.Body.String(), "milk") {
			t.Errorf("status %d, body: %s", w.Code, w.Body)
		}
		bodies = append(bodies, w.Body.String())
	}
	if bodies[0] != bodies[1] || bodies[0] != bodies[2] || len(api.writes.keys) > 0 {
		t.Errorf("answers: %q; wrote %v", bodies, api.writes.keys)
	}
}

func TestTwoPeopleSameID(t *testing.T) {
	api := newTestAPI(t)
	api.add("ann", addBody(id1, "milk"), 201)
	if a := api.add("bob", addBody(id1, "bread"), 201); a.AlreadyApplied != nil {
		t.Errorf("answer: %+v", a)
	}
	if list := api.get(groceries, 200); list.Total != 2 {
		t.Errorf("list: %+v", list)
	}
}

func TestAskedAgain(t *testing.T) {
	api := newTestAPI(t)
	items := api.add("ann", addBody("", "milk", "tea"), 201).Items
	milk, tea := items[0].ID, items[1].ID
	api.setDone("ann", doneBody("", "true", tea), 204)

	// Milk is open. Tea is done, so this opens it again. Bread is new, and the
	// second bread is not a sign that it was there before.
	a := api.add("ann", addBody(id2, "milk", "tea", "bread", "bread", "milk"), 201)
	if !slices.Equal(a.AlreadyOpen, []string{milk}) || a.AlreadyApplied != nil {
		t.Errorf("answer: %+v", a)
	}
	list := api.get(groceries, 200)
	if list.Total != 3 || list.Items[1].ID != tea || list.Items[1].IsDone {
		t.Errorf("list: %+v", list)
	}
}

func TestOldClient(t *testing.T) {
	api := newTestAPI(t)
	created := regexp.MustCompile(`"createdAt":"[^"]+"`)
	addOne := func() string {
		w := api.call("ann", http.MethodPost, "/v0/listus/list_items_create",
			`{"spaceID":"family1","listID":"buy!groceries","items":[{"id":"mlk","title":"milk"}]}`)
		if w.Code != 201 {
			t.Errorf("status = %d", w.Code)
		}
		return created.ReplaceAllString(w.Body.String(), `"createdAt":"T"`)
	}
	want := `{"items":[{"id":"mlk","title":"milk","emoji":"🥛","createdAt":"T","createdBy":"ann"}]}`
	for range 2 { // the second one finds an open item, and does not say so
		if got := strings.TrimSpace(addOne()); got != want {
			t.Errorf("answer: %s\n want: %s", got, want)
		}
	}
	for _, body := range []string{doneBody("", "true", "mlk"), doneBody("", "true", "unknown"), `{"spaceID":"family1","listID":"buy!groceries","itemIDs":[],"isDone":true}`} {
		if w := api.call("ann", http.MethodPost, "/v0/listus/list_items_set_is_done", body); w.Code != 204 || w.Body.Len() > 0 {
			t.Errorf("status %d, body: %s", w.Code, w.Body)
		}
	}
	decode(t, api.call("ann", http.MethodDelete, "/v0/listus/list_items_delete", `{"spaceID":"family1","listID":"buy!groceries","itemIDs":["mlk"]}`), 201)
	if api.receipts() > 0 {
		t.Errorf("wrote %v", api.writes.keys)
	}
	// A list that does not exist is still an unspecific error.
	api.add("ann", `{"spaceID":"family1","listID":"buy!none","items":[{"title":"milk"}]}`, 500)
}

func TestRequestsThatARepeatCannotHelp(t *testing.T) {
	api := newTestAPI(t)
	api.change("do!tasks", func(list *dbo4listus.ListDbo) {
		managed, dated := storedItem("managed", "Pay"), storedItem("dated", "Call")
		source := coretypes.NewFullItemRef("budgetus", "bills", family, "b1")
		managed.SourceManagement = &dbo4listus.SourceManagement{Source: source, Purpose: "pay", ActionID: "pay", Disposition: dbo4listus.SourceCompletionNavigate}
		dated.DateTask = &dbo4listus.DateTaskLink{Happening: source, Source: source, Purpose: "due", Revision: 1}
		list.Items = []*dbo4listus.ListItemBrief{managed, dated, storedItem("plain", "Rest")}
	})
	done := func(list, id string, itemIDs ...string) string {
		return strings.Replace(doneBody(id, "true", itemIDs...), "buy!groceries", list, 1)
	}
	for name, c := range map[string]struct {
		route, body string
		status      int
	}{
		"add: not a UUID":           {"list_items_create", addBody("milk-1", "milk"), 400},
		"add: no items":             {"list_items_create", addBody(id1), 400},
		"add: malformed list ID":    {"list_items_create", strings.Replace(addBody(id1, "milk"), "buy!groceries", "groceries", 1), 400},
		"add: no such list":         {"list_items_create", strings.Replace(addBody(id1, "milk"), "groceries", "none", 1), 404},
		"done: not a UUID":          {"list_items_set_is_done", done("do!tasks", "milk-1", "plain"), 400},
		"done: no items":            {"list_items_set_is_done", strings.Replace(done("do!tasks", id1, "plain"), `"plain"`, "", 1), 400},
		"done: no such item":        {"list_items_set_is_done", done("do!tasks", id1, "none", "nil"), 404},
		"done: empty standard list": {"list_items_set_is_done", done("read!books", id1, "none"), 404},
		"done: no such list":        {"list_items_set_is_done", done("do!none", id1, "plain"), 404},
		"done: managed elsewhere":   {"list_items_set_is_done", done("do!tasks", id1, "plain", "managed"), 400},
		"done: has a date":          {"list_items_set_is_done", done("do!tasks", id1, "plain", "dated"), 400},
		"old done: managed":         {"list_items_set_is_done", done("do!tasks", "", "plain", "managed"), 500},
	} {
		t.Run(name, func(t *testing.T) {
			api.writes.reset()
			w := api.call("ann", http.MethodPost, "/v0/listus/"+c.route, c.body)
			if w.Code != c.status || len(api.writes.keys) > 0 {
				t.Errorf("status %d, want %d; body: %s; wrote %v", w.Code, c.status, w.Body, api.writes.keys)
			}
		})
	}
}
