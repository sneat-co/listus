package api4listus

import (
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
)

func TestGetLists(t *testing.T) {
	api := newTestAPI(t)
	const target = "/v0/listus/lists?spaceID=family1"
	show := func() (lines []string) {
		for _, list := range api.get(target, 200).Lists {
			lines = append(lines, fmt.Sprintf("%s %s %s %q %d", list.ID, list.Type, list.Emoji, list.Title, list.ItemsCount))
		}
		return
	}
	want := []string{
		`buy!groceries buy 🛒 "Groceries" 0`,
		`do!tasks do ✅ "Tasks" 0`,
		`watch!movies watch 📽️ "Movies" 0`,
		`read!books read 📚 "Books" 0`,
	}
	if got := show(); !slices.Equal(got, want) {
		t.Errorf("new space: %q", got)
	}

	items := api.add("ann", addBody("", "milk", "tea"), 201).Items
	created := make(map[string]string)
	for _, title := range []string{"Trip", "Party"} {
		created[title] = decode(t, api.call("ann", http.MethodPost, "/v0/listus/create_list", `{"spaceID":"family1","type":"do","title":"`+title+`"}`), 201).ID
	}
	want[0] = `buy!groceries buy 🛒 "Groceries" 2`
	want = append(want, created["Party"]+` do ✅ "Party" 0`, created["Trip"]+` do ✅ "Trip" 0`)
	if got := show(); !slices.Equal(got, want) {
		t.Errorf("used space: %q\nwant: %q", got, want)
	}

	// The space record does not count down when items are removed.
	decode(t, api.call("ann", http.MethodDelete, "/v0/listus/list_items_delete",
		`{"spaceID":"family1","listID":"buy!groceries","itemIDs":["`+items[0].ID+`"]}`), 201)
	want[0] = `buy!groceries buy 🛒 "Groceries" 1`
	if got := show(); !slices.Equal(got, want) {
		t.Errorf("after removing: %q", got)
	}
	if title := api.get("/v0/listus/list?spaceID=family1&listID="+url.QueryEscape(created["Trip"]), 200).Title; title != "Trip" {
		t.Errorf("title = %q", title)
	}
	for _, query := range []string{"", "?spaceID=", "?spaceID=no-such-form"} {
		decode(t, api.call("ann", http.MethodGet, "/v0/listus/lists"+query, ""), 400)
	}
}

func TestGetListReturnsNoMoreThanTheContract(t *testing.T) {
	api := newTestAPI(t)
	api.change("buy!groceries", func(list *dbo4listus.ListDbo) {
		milk, tea := storedItem("mlk", "Milk"), storedItem("tea", "Tea")
		milk.Emoji, milk.Quantity, milk.Unit, milk.Overview = "🥛", 2, "l", "private"
		tea.Status = const4listus.ListItemStatusDone
		list.Items = []*dbo4listus.ListItemBrief{milk, tea}
	})
	w := api.call("ann", http.MethodGet, groceries, "")
	want := `{"id":"buy!groceries","type":"buy","title":"Groceries","items":[` +
		`{"id":"mlk","title":"Milk","emoji":"🥛","isDone":false,"quantity":2,"unit":"l"},` +
		`{"id":"tea","title":"Tea","isDone":true}],"total":2}`
	if got := strings.TrimSpace(w.Body.String()); w.Code != 200 || got != want {
		t.Errorf("status %d, body: %s", w.Code, got)
	}
	empty := api.call("ann", http.MethodGet, "/v0/listus/list?spaceID=family1&listID=read!books", "")
	want = `{"id":"read!books","type":"read","title":"Books","items":[],"total":0}`
	if got := strings.TrimSpace(empty.Body.String()); empty.Code != 200 || got != want {
		t.Errorf("status %d, body: %s", empty.Code, got)
	}
}

func TestGetListRefusesBadRequests(t *testing.T) {
	api := newTestAPI(t)
	api.add("ann", addBody("", "a", "b", "c"), 201)
	cursor := api.get(groceries+"&limit=2", 200).NextCursor
	for query, status := range map[string]int{
		"spaceID=family1&listID=buy!none":                               404,
		"spaceID=family1&listID=groceries":                              400,
		"spaceID=family1":                                               400,
		"listID=buy!groceries":                                          400,
		"spaceID=family1&listID=buy!groceries&limit=0":                  400,
		"spaceID=family1&listID=buy!groceries&limit=101":                400,
		"spaceID=family1&listID=buy!groceries&limit=ten":                400,
		"spaceID=family1&listID=buy!groceries&cursor=***":               400,
		"spaceID=family1&listID=buy!groceries&cursor=eA":                400, // x
		"spaceID=family1&listID=buy!groceries&cursor=LTEueA":            400, // -1.x
		"spaceID=family1&listID=buy!groceries&cursor=OTkueA":            409, // 99.x
		"spaceID=family1&listID=do!tasks&cursor=" + cursor:              409,
		"spaceID=family1&listID=buy!groceries&limit=1&cursor=" + cursor: 200,
	} {
		if w := api.call("ann", http.MethodGet, "/v0/listus/list?"+query, ""); w.Code != status {
			t.Errorf("%s: status = %d, want %d; body: %s", query, w.Code, status, w.Body)
		}
	}
}

func listOf(ids ...string) func(list *dbo4listus.ListDbo) {
	return func(list *dbo4listus.ListDbo) {
		list.Items = nil
		for _, id := range ids {
			list.Items = append(list.Items, storedItem(id, "Item "+id))
		}
	}
}

func TestNextPageAfterAChange(t *testing.T) {
	for name, c := range map[string]struct{ now, next string }{ // the first page was a b
		"nothing":               {"a b c d", "c d"},
		"added at the end":      {"a b c d e", "c d"},
		"added after the page":  {"a b x c d", "x c"},
		"rest was reordered":    {"a b d c", "d c"},
		"next was removed":      {"a b d", "d"},
		"rest was removed":      {"a b", ""},
		"added at the start":    {"x a b c d", "409"},
		"added within the page": {"a x b c d", "409"},
		"seen was removed":      {"b c d", "409"},
		"last seen was removed": {"a c d", "409"},
		"page was reordered":    {"b a c d", "409"},
		"seen was moved down":   {"a c d b", "409"},
		"unseen was moved up":   {"c a b d", "409"},
		"seen for unseen":       {"a c b d", "409"},
		"everything removed":    {"", "409"},
	} {
		t.Run(name, func(t *testing.T) {
			api := newTestAPI(t)
			api.change("buy!groceries", listOf("a", "b", "c", "d"))
			first := api.get(groceries+"&limit=2", 200)
			if first.itemIDs() != "a b" || first.Total != 4 || first.NextCursor == "" {
				t.Fatalf("first page: %+v", first)
			}
			api.change("buy!groceries", listOf(strings.Fields(c.now)...))
			target := groceries + "&limit=2&cursor=" + first.NextCursor
			if c.next == "409" {
				api.get(target, 409)
			} else if next := api.get(target, 200); next.itemIDs() != c.next {
				t.Errorf("next page: %q, want %q", next.itemIDs(), c.next)
			}
		})
	}
}

// Whatever happens between two pages, a client that gets to the end has seen
// every item that was there all the time, and none twice.
func TestPagesWithRandomChanges(t *testing.T) {
	api := newTestAPI(t)
	random := rand.New(rand.NewPCG(1, 2))
	finished, conflicts := 0, 0
	for round := range 300 {
		ids := strings.Fields("a b c d e f g h i j")
		kept := slices.Clone(ids)
		api.change("buy!groceries", listOf(ids...))
		var seen []string
		cursor := ""
		for {
			w := api.call("ann", http.MethodGet, fmt.Sprintf("%s&limit=%d&cursor=%s", groceries, 1+random.IntN(4), cursor), "")
			if w.Code == 409 {
				conflicts++
				break
			}
			page := decode(t, w, 200)
			seen = append(seen, strings.Fields(page.itemIDs())...)
			if cursor = page.NextCursor; cursor == "" {
				finished++
				if unique := slices.Compact(slices.Sorted(slices.Values(seen))); len(unique) != len(seen) {
					t.Fatalf("round %d: an item twice: %v", round, seen)
				}
				for _, id := range kept {
					if !slices.Contains(seen, id) {
						t.Fatalf("round %d: %s is missing: %v", round, id, seen)
					}
				}
				break
			}
			at := random.IntN(len(ids))
			switch random.IntN(4) {
			case 0: // add
				ids = slices.Insert(ids, at, fmt.Sprintf("new%d", len(seen)*100+at))
			case 1: // remove
				kept = slices.DeleteFunc(kept, func(id string) bool { return id == ids[at] })
				ids = slices.Delete(ids, at, at+1)
			case 2: // move
				id := ids[at]
				ids = slices.Delete(ids, at, at+1)
				ids = slices.Insert(ids, random.IntN(len(ids)+1), id)
			}
			api.change("buy!groceries", listOf(ids...))
		}
	}
	if finished < 30 || conflicts < 30 {
		t.Errorf("the changes do not test much: finished %d, conflicts %d", finished, conflicts)
	}
}
