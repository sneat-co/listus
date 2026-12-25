package facade4listus

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// The rules of the API are tested through its routes, in api4listus.

const requestID = "123e4567-e89b-12d3-a456-426614174000"

var withRequestID = receipts4spaceus.WithRequestID{RequestID: requestID}

var errStorage = errors.New("storage is down")

// faultyDB fails to read records whose key ends with a suffix. With conflict it
// drops the first attempt of a transaction after its work, and calls conflict.
// It calls before after the check of access that precedes a transaction.
type faultyDB struct {
	dal.DB
	before     func()
	unreadable string
	conflict   func()
}

func (db *faultyDB) RunReadonlyTransaction(ctx context.Context, f dal.ROTxWorker, o ...dal.TransactionOption) error {
	return db.DB.RunReadonlyTransaction(ctx, func(ctx context.Context, tx dal.ReadTransaction) error {
		return f(ctx, faultyReadTx{tx, db.unreadable})
	}, o...)
}

func (db *faultyDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, o ...dal.TransactionOption) error {
	if db.before != nil {
		db.before()
	}
	if db.conflict != nil {
		if err := db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			if err := f(ctx, tx); err != nil {
				return err
			}
			return errStorage
		}, o...); !errors.Is(err, errStorage) {
			return err
		}
		db.conflict()
		db.conflict = nil
	}
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, faultyTx{tx, db.unreadable})
	}, o...)
}

func isUnreadable(suffix string, records ...record.Record) bool {
	return suffix != "" && slices.ContainsFunc(records, func(r record.Record) bool { return strings.HasSuffix(r.Key().String(), suffix) })
}

type faultyReadTx struct {
	dal.ReadTransaction
	unreadable string
}

func (tx faultyReadTx) Get(ctx context.Context, r record.Record) error {
	if isUnreadable(tx.unreadable, r) {
		return errStorage
	}
	return tx.ReadTransaction.Get(ctx, r)
}

func (tx faultyReadTx) GetMulti(ctx context.Context, records []record.Record) error {
	if isUnreadable(tx.unreadable, records...) {
		return errStorage
	}
	return tx.ReadTransaction.GetMulti(ctx, records)
}

type faultyTx struct {
	dal.ReadwriteTransaction
	unreadable string
}

func (tx faultyTx) Get(ctx context.Context, r record.Record) error {
	if isUnreadable(tx.unreadable, r) {
		return errStorage
	}
	return tx.ReadwriteTransaction.Get(ctx, r)
}

func addRequest(id receipts4spaceus.WithRequestID, titles ...string) dto4listus.CreateListItemsRequest {
	request := dto4listus.CreateListItemsRequest{ListRequest: listRequest(testSpaceID, dbo4listus.DoTasksListID), WithRequestID: id}
	for _, title := range titles {
		request.Items = append(request.Items, dto4listus.CreateListItemRequest{ListItemBase: dbo4listus.ListItemBase{Title: title}})
	}
	return request
}

func setDoneRequest(ids ...string) dto4listus.ListItemsSetIsDoneRequest {
	return dto4listus.ListItemsSetIsDoneRequest{
		ListItemIDsRequest: dto4listus.ListItemIDsRequest{ListRequest: listRequest(testSpaceID, dbo4listus.DoTasksListID), ItemIDs: ids},
		WithRequestID:      withRequestID, IsDone: true,
	}
}

func TestRepeatedChanges(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	user := userCtx(ctx, testUserID)
	first, _, err := CreateListItems(user, addRequest(withRequestID, "Rest", "Rest"))
	if err != nil || len(first.CreatedItems) != 2 || first.AlreadyOpen != nil {
		t.Fatalf("first answer: %+v, %v", first, err)
	}
	restID := first.CreatedItems[0].ID
	repeat, list, err := CreateListItems(user, addRequest(withRequestID, "Rest", "Rest"))
	if err != nil || repeat.AlreadyApplied == nil || len(repeat.CreatedItems) != 2 || repeat.CreatedItems[1].ID != restID || list.Data.Count != 1 {
		t.Errorf("repeated answer: %+v, %v", repeat, err)
	}
	other := receipts4spaceus.WithRequestID{RequestID: strings.Replace(requestID, "1", "2", 1)}
	if again, _, err := CreateListItems(user, addRequest(other, "Rest")); err != nil || !slices.Equal(again.AlreadyOpen, []string{restID}) {
		t.Errorf("asked again: %+v, %v", again, err)
	}

	for _, applied := range []bool{false, true} {
		response, err := SetListItemsIsDoneOnce(user, setDoneRequest(restID))
		if err != nil || len(response.Items) != 1 || !response.Items[0].IsDone || (response.AlreadyApplied != nil) != applied {
			t.Errorf("set done: %+v, %v", response, err)
		}
	}

	fresh := setDoneRequest("unknown")
	fresh.WithRequestID = other
	if _, err = SetListItemsIsDoneOnce(user, fresh); !errors.Is(err, facade.ErrNotFound) {
		t.Errorf("unknown item: %v", err)
	}
	fresh.ListID = "do!none"
	if _, err = SetListItemsIsDoneOnce(user, fresh); !errors.Is(err, facade.ErrNotFound) {
		t.Errorf("unknown list: %v", err)
	}
	markItemSourceManaged(t, ctx, db, restID)
	fresh = setDoneRequest(restID)
	fresh.WithRequestID = other
	if _, err = SetListItemsIsDoneOnce(user, fresh); !errors.Is(err, facade.ErrBadRequest) {
		t.Errorf("managed item: %v", err)
	}
}

// A client may repeat a request with its requestID in other letters.
func TestTheRequestIDIsNotContent(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	user := userCtx(ctx, testUserID)
	add, upper := addRequest(withRequestID, "Rest"), strings.ToUpper(requestID)
	added, _, err := CreateListItems(user, add)
	if err != nil {
		t.Fatal(err)
	}
	add.RequestID = upper
	if repeat, _, err := CreateListItems(user, add); err != nil || repeat.AlreadyApplied == nil {
		t.Errorf("add: %+v, %v", repeat, err)
	}
	done := setDoneRequest(added.CreatedItems[0].ID)
	if _, err = SetListItemsIsDoneOnce(user, done); err != nil {
		t.Fatal(err)
	}
	done.RequestID = upper
	if repeat, err := SetListItemsIsDoneOnce(user, done); err != nil || repeat.AlreadyApplied == nil {
		t.Errorf("set done: %+v, %v", repeat, err)
	}
}

// A worker may change the request in one attempt. That must not make the next
// attempt, or the next request, look like another change.
func TestContentIsEncodedBeforeTheTransaction(t *testing.T) {
	request := addRequest(receipts4spaceus.WithRequestID{}, "Rest")
	change := repeatableChange("test", requestID, request)
	before, err := json.Marshal(change.Content)
	if err != nil {
		t.Fatal(err)
	}
	request.Items[0].Title = "Changed by a worker"
	if after, err := json.Marshal(change.Content); err != nil || string(after) != string(before) {
		t.Errorf("content was %s, now %s, %v", before, after, err)
	}

	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	request = addRequest(withRequestID, "Rest")
	conflict := func() { request.Items[0].Title = "Changed by a worker" }
	user := userCtx(facade.WithSneatDB(context.Background(), &faultyDB{DB: db, conflict: conflict}), testUserID)
	if _, _, err = CreateListItems(user, request); err != nil {
		t.Fatal(err)
	}
	if repeat, _, err := CreateListItems(userCtx(ctx, testUserID), addRequest(withRequestID, "Rest")); err != nil || repeat.AlreadyApplied == nil {
		t.Errorf("repeated request: %+v, %v", repeat, err)
	}
}

func TestContentThatCannotBeEncoded(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	request := addRequest(withRequestID, "Rest")
	request.Items[0].Quantity = math.NaN()
	if _, _, err := CreateListItems(userCtx(ctx, testUserID), request); err == nil {
		t.Error("want an error")
	}
}

// Firestore runs a transaction again after a conflict. What a facade returns
// must come from the last attempt alone.
func TestResultsComeFromTheLastAttempt(t *testing.T) {
	newConflict := func(t *testing.T, conflict func(ctx context.Context)) (user facade.ContextWithUser, itemID string) {
		ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
		itemID = createItems(t, ctx, dbo4listus.DoTasksListID, "Rest").CreatedItems[0].ID
		faulty := &faultyDB{DB: db, conflict: func() { conflict(ctx) }}
		return userCtx(facade.WithSneatDB(context.Background(), faulty), testUserID), itemID
	}
	nothing := func(context.Context) {}

	t.Run("set is done", func(t *testing.T) {
		user, itemID := newConflict(t, nothing)
		request := setDoneRequest(itemID)
		request.RequestID = ""
		if changed, _, err := SetListItemsIsDone(user, request); err != nil || len(changed) != 1 {
			t.Errorf("changed %d items, %v", len(changed), err)
		}
	})
	t.Run("delete", func(t *testing.T) {
		user, itemID := newConflict(t, nothing)
		deleted, _, err := DeleteListItems(user, setDoneRequest(itemID).ListItemIDsRequest)
		if err != nil || len(deleted) != 1 {
			t.Errorf("deleted %d items, %v", len(deleted), err)
		}
	})
	t.Run("set watch with", func(t *testing.T) {
		user, itemID := newConflict(t, func(ctx context.Context) { // the item goes between the attempts
			if _, _, err := DeleteListItems(userCtx(ctx, testUserID), setDoneRequest("*").ListItemIDsRequest); err != nil {
				t.Fatal(err)
			}
		})
		request := dto4listus.SetListItemWatchWithRequest{WatchWith: dbo4listus.WatchWith{Mode: dbo4listus.WatchWithModeAlone}}
		request.ListRequest, request.ItemID = listRequest(testSpaceID, dbo4listus.DoTasksListID), itemID
		if item, _, err := SetListItemWatchWith(user, request); err == nil {
			t.Errorf("changed an item that is gone: %+v", item)
		}
	})
}

func TestAMemberWhoWasJustRemovedCannotDeleteItems(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	itemID := createItems(t, ctx, dbo4listus.DoTasksListID, "Rest").CreatedItems[0].ID
	user := userCtx(facade.WithSneatDB(context.Background(), &faultyDB{DB: db, before: func() {
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		if err := db.Get(ctx, space.Record); err != nil {
			t.Fatal(err)
		}
		space.Data.UserIDs = []string{"user2"}
		if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, space.Record)
		}); err != nil {
			t.Fatal(err)
		}
	}}), testUserID)
	deleted, list, err := DeleteListItems(user, setDoneRequest(itemID).ListItemIDsRequest)
	if !errors.Is(err, facade.ErrUnauthorized) || deleted != nil || list.Data != nil {
		t.Errorf("deleted %v of %+v, %v", deleted, list.Data, err)
	}
	if items := getListData(t, ctx, dbo4listus.DoTasksListID).Items; len(items) != 1 {
		t.Errorf("the list has %d items", len(items))
	}
}

func TestGetListsOfOldSpaces(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	createItems(t, ctx, dbo4listus.DoTasksListID, "Rest", "Walk")
	space := newListusSpaceEntry(testSpaceID)
	if err := db.Get(ctx, space.Record); err != nil {
		t.Fatal(err)
	}
	brief := func(listType, title, emoji string, count int) *dbo4listus.ListBrief {
		return &dbo4listus.ListBrief{ListBase: dbo4listus.ListBase{Type: listType, Title: title, Emoji: emoji}, ItemsCount: count}
	}
	space.Data.Lists["groceries"] = brief("buy", "Groceries", "", 1) // an ID that nothing can open
	space.Data.Lists["recipes!b"] = brief("recipes", "Soups", "", 0)
	space.Data.Lists["recipes!a"] = brief("recipes", "Soups", "🥣", 7) // its record is gone
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, space.Record)
	}); err != nil {
		t.Fatal(err)
	}
	response, err := GetLists(userCtx(ctx, testUserID), spaceRequest(testSpaceID))
	want := []dto4listus.ListSummary{
		{ID: "buy!groceries", Type: "buy", Title: "Groceries", Emoji: "🛒"},
		{ID: "do!tasks", Type: "do", Title: "Tasks", Emoji: "✅", ItemsCount: 2},
		{ID: "watch!movies", Type: "watch", Title: "Movies", Emoji: "📽️"},
		{ID: "read!books", Type: "read", Title: "Books", Emoji: "📚"},
		{ID: "recipes!a", Type: "recipes", Title: "Soups", Emoji: "🥣"},
		{ID: "recipes!b", Type: "recipes", Title: "Soups", Emoji: "🍳"},
	}
	if err != nil || !slices.Equal(response.Lists, want) {
		t.Errorf("got %+v, %v", response.Lists, err)
	}
}

func TestGetListPage(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	createItems(t, ctx, dbo4listus.DoTasksListID, "1", "2", "3")
	user := userCtx(ctx, testUserID)
	request := dto4listus.GetListPageRequest{ListRequest: listRequest(testSpaceID, dbo4listus.DoTasksListID), Limit: 2}
	first, err := GetListPage(user, request)
	if err != nil || len(first.Items) != 2 || first.Total != 3 {
		t.Fatalf("first page: %+v, %v", first, err)
	}
	request.Cursor = first.NextCursor
	last, err := GetListPage(user, request)
	if err != nil || len(last.Items) != 1 || last.Items[0].Title != "3" || last.NextCursor != "" {
		t.Errorf("last page: %+v, %v", last, err)
	}
	for name, tt := range map[string]struct {
		edit func(r *dto4listus.GetListPageRequest)
		want error
	}{
		"cursor of another list": {func(r *dto4listus.GetListPageRequest) { r.ListID = dbo4listus.BuyGroceriesListID }, ErrListChanged},
		"limit":                  {func(r *dto4listus.GetListPageRequest) { r.Limit = 0 }, nil},
		"cursor":                 {func(r *dto4listus.GetListPageRequest) { r.Cursor = "?" }, nil},
		"no such list":           {func(r *dto4listus.GetListPageRequest) { r.ListID = "do!none" }, facade.ErrNotFound},
		"no such space":          {func(r *dto4listus.GetListPageRequest) { r.SpaceID = "space9" }, facade.ErrUnauthorized},
	} {
		r := request
		tt.edit(&r)
		if response, err := GetListPage(user, r); err == nil || tt.want != nil && !errors.Is(err, tt.want) || response.Items != nil {
			t.Errorf("%s: %+v, %v", name, response, err)
		}
	}
}

func TestStorageErrorsAreReported(t *testing.T) {
	ctx, db := newTestDBWithSpace(t, testSpaceID, testUserID)
	createItems(t, ctx, dbo4listus.DoTasksListID, "Rest")
	noDB := userCtx(facade.WithSneatDBProvider(context.Background(), func(context.Context) (dal.DB, error) { return nil, errStorage }), testUserID)
	failing := func(suffix string) facade.ContextWithUser {
		return userCtx(facade.WithSneatDB(context.Background(), &faultyDB{DB: db, unreadable: suffix}), testUserID)
	}
	for name, user := range map[string]facade.ContextWithUser{
		"database": noDB, "space record": failing("/ext/listus"), "lists": failing("/lists/read!books"),
	} {
		if _, err := GetLists(user, spaceRequest(testSpaceID)); !errors.Is(err, errStorage) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := GetLists(userCtx(ctx, testUserID), spaceRequest("")); !errors.Is(err, facade.ErrBadRequest) {
		t.Errorf("no space ID: %v", err)
	}
	task := dto4listus.SaveListItemDateTaskRequest{
		SpaceID: testSpaceID, ListID: dbo4listus.DoTasksListID, ItemID: "id-a", OperationID: "o1", DueDate: "2027-01-10", State: "active",
	}
	if _, err := SaveListItemDateTask(failing("spaces/"+string(testSpaceID)), task, new(fakeDateTaskProvider)); !errors.Is(err, errStorage) {
		t.Errorf("date task: %v", err)
	}
}
