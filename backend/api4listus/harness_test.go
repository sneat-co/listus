package api4listus

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/listus/backend/dal4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/apicore"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatauth"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

const family = coretypes.SpaceID("family1")

// testAPI serves the registered routes from an in-memory database with the real
// checks of a request. Only the token is faked: it is the user ID.
type testAPI struct {
	t      *testing.T
	db     dal.DB
	writes *recordingDB
	routes map[string]http.HandlerFunc
}

// newTestAPI has one space with the members ann and bob.
func newTestAPI(t *testing.T) *testAPI {
	t.Helper()
	old := apicore.GetAuthTokenFromHttpRequest
	t.Cleanup(func() { apicore.GetAuthTokenFromHttpRequest = old })
	apicore.GetAuthTokenFromHttpRequest = func(r *http.Request, _ bool) (*sneatauth.Token, error) {
		if userID := r.Header.Get("X-Test-User"); userID != "" {
			return &sneatauth.Token{UID: userID}, nil
		}
		return nil, nil
	}
	writes := &recordingDB{DB: sneatcoretesting.NewMemoryDB()}
	api := &testAPI{t: t, db: writes, writes: writes, routes: make(map[string]http.HandlerFunc)}
	RegisterHttpRoutes(func(method, path string, handler http.HandlerFunc) {
		api.routes[method+" "+path] = handler
	}, Dependencies{SourceLinkedDateTasks: fakeCalendar{}})
	api.setMembers("ann", "bob")
	return api
}

func (api *testAPI) setMembers(userIDs ...string) {
	api.t.Helper()
	space := dbo4spaceus.NewSpaceEntry(family)
	created := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	space.Data.Type, space.Data.Title, space.Data.Status = coretypes.SpaceTypeFamily, "Secret family", dbmodels.StatusActive
	space.Data.CreatedAt, space.Data.CreatedBy = created, "ann"
	space.Data.IncreaseVersion(created, "ann")
	space.Data.UserIDs = userIDs
	api.store(space.Record)
}

func (api *testAPI) store(records ...record.Record) {
	api.t.Helper()
	if err := api.writes.DB.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.SetMulti(ctx, records)
	}); err != nil {
		api.t.Fatal(err)
	}
}

// change edits the stored list, as another person could.
func (api *testAPI) change(id dbo4listus.ListKey, edit func(list *dbo4listus.ListDbo)) {
	api.t.Helper()
	list := dal4listus.NewListEntry(family, id)
	if err := api.db.Get(context.Background(), list.Record); err != nil && !record.IsNotFound(err) {
		api.t.Fatal(err)
	}
	edit(list.Data)
	list.Data.Type = id.ListType()
	list.Data.Count = len(list.Data.Items)
	list.Data.SpaceIDs, list.Data.UserIDs = []coretypes.SpaceID{family}, []string{"ann", "bob"}
	stored := dal4listus.NewListEntry(family, id)
	*stored.Data = *list.Data
	api.store(stored.Record)
}

func (api *testAPI) remove(id dbo4listus.ListKey) {
	api.t.Helper()
	if err := api.writes.DB.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Delete(ctx, dal4listus.NewListKey(family, id))
	}); err != nil {
		api.t.Fatal(err)
	}
}

func storedItem(id, title string) *dbo4listus.ListItemBrief {
	item := &dbo4listus.ListItemBrief{ID: id, ListItemBase: dbo4listus.ListItemBase{Title: title}}
	item.CreatedAt, item.CreatedBy = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), "ann"
	return item
}

// call sends a request; an empty userID is a caller who is not signed in.
func (api *testAPI) call(userID, method, target, body string) *httptest.ResponseRecorder {
	path, _, _ := strings.Cut(target, "?")
	handler := api.routes[method+" "+path]
	if handler == nil {
		api.t.Errorf("no route %s %s", method, path)
		return httptest.NewRecorder()
	}
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r = r.WithContext(facade.WithSneatDB(api.t.Context(), api.db))
	r.Header.Set("X-Test-User", userID)
	w := httptest.NewRecorder()
	handler(w, r)
	return w
}

// get calls a route as ann and returns the decoded answer.
func (api *testAPI) get(target string, wantStatus int) answer {
	api.t.Helper()
	return decode(api.t, api.call("ann", http.MethodGet, target, ""), wantStatus)
}

func (api *testAPI) add(userID, body string, wantStatus int) answer {
	api.t.Helper()
	return decode(api.t, api.call(userID, http.MethodPost, "/v0/listus/list_items_create", body), wantStatus)
}

func (api *testAPI) setDone(userID, body string, wantStatus int) answer {
	api.t.Helper()
	return decode(api.t, api.call(userID, http.MethodPost, "/v0/listus/list_items_set_is_done", body), wantStatus)
}

// answer has the fields of all answers that the tests look at.
type answer struct {
	Lists []struct {
		ID, Type, Title, Emoji string
		ItemsCount             int
	}
	ID, Type, Title string
	Items           []struct {
		ID, Title, Status, Unit string
		IsDone                  bool
		Quantity                float64
	}
	Total          int
	NextCursor     string
	AlreadyOpen    []string
	AlreadyApplied *struct {
		AppliedAt time.Time
		ResultIDs []string
	}
}

func (a answer) itemIDs() string {
	ids := make([]string, len(a.Items))
	for i, item := range a.Items {
		ids[i] = item.ID
	}
	return strings.Join(ids, " ")
}

func decode(t *testing.T, w *httptest.ResponseRecorder, wantStatus int) (a answer) {
	t.Helper()
	if w.Code != wantStatus {
		t.Fatalf("status = %d, want %d; body: %s", w.Code, wantStatus, w.Body)
	}
	if w.Code < 300 && w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &a); err != nil {
			t.Fatalf("%v; body: %s", err, w.Body)
		}
	}
	return
}

// recordingDB remembers the key of every record that a transaction tries to write.
type recordingDB struct {
	dal.DB
	mu   sync.Mutex
	keys []string
}

func (db *recordingDB) reset() { db.keys = nil }

func (db *recordingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, recordingTx{ReadwriteTransaction: tx, db: db})
	}, options...)
}

type recordingTx struct {
	dal.ReadwriteTransaction
	db *recordingDB
}

func (tx recordingTx) wrote(keys ...*record.Key) {
	tx.db.mu.Lock()
	defer tx.db.mu.Unlock()
	for _, key := range keys {
		tx.db.keys = append(tx.db.keys, key.String())
	}
}
func (tx recordingTx) wroteRecords(records []record.Record) {
	for _, r := range records {
		tx.wrote(r.Key())
	}
}
func (tx recordingTx) Set(ctx context.Context, r record.Record) error {
	tx.wrote(r.Key())
	return tx.ReadwriteTransaction.Set(ctx, r)
}
func (tx recordingTx) SetMulti(ctx context.Context, records []record.Record) error {
	tx.wroteRecords(records)
	return tx.ReadwriteTransaction.SetMulti(ctx, records)
}
func (tx recordingTx) Insert(ctx context.Context, r record.Record, opts ...dal.InsertOption) error {
	tx.wrote(r.Key())
	return tx.ReadwriteTransaction.Insert(ctx, r, opts...)
}
func (tx recordingTx) InsertMulti(ctx context.Context, records []record.Record, opts ...dal.InsertOption) error {
	tx.wroteRecords(records)
	return tx.ReadwriteTransaction.InsertMulti(ctx, records, opts...)
}
func (tx recordingTx) Delete(ctx context.Context, key *record.Key) error {
	tx.wrote(key)
	return tx.ReadwriteTransaction.Delete(ctx, key)
}
func (tx recordingTx) DeleteMulti(ctx context.Context, keys []*record.Key) error {
	tx.wrote(keys...)
	return tx.ReadwriteTransaction.DeleteMulti(ctx, keys)
}
func (tx recordingTx) Update(ctx context.Context, key *record.Key, updates []update.Update, p ...dal.Precondition) error {
	tx.wrote(key)
	return tx.ReadwriteTransaction.Update(ctx, key, updates, p...)
}
func (tx recordingTx) UpdateRecord(ctx context.Context, r record.Record, updates []update.Update, p ...dal.Precondition) error {
	tx.wrote(r.Key())
	return tx.ReadwriteTransaction.UpdateRecord(ctx, r, updates, p...)
}
func (tx recordingTx) UpdateMulti(ctx context.Context, keys []*record.Key, updates []update.Update, p ...dal.Precondition) error {
	tx.wrote(keys...)
	return tx.ReadwriteTransaction.UpdateMulti(ctx, keys, updates, p...)
}

// interruptedDB lets the first attempt of the next transaction do all its work,
// and then drops it. With retry it runs the worker again, as Firestore does after
// a conflict. Without retry the request fails.
type interruptedDB struct {
	dal.DB
	retry   bool
	between func()
	used    bool
}

var errInterrupted = errors.New("interrupted before the commit")

func (db *interruptedDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, options ...dal.TransactionOption) error {
	if !db.used {
		db.used = true
		err := db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			if err := f(ctx, tx); err != nil {
				return err
			}
			return errInterrupted
		}, options...)
		if !db.retry || !errors.Is(err, errInterrupted) {
			return err
		}
		if db.between != nil {
			db.between()
		}
	}
	return db.DB.RunReadwriteTransaction(ctx, f, options...)
}
