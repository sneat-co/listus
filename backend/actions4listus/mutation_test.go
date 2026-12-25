package actions4listus

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/listus/backend/botapi"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/convo/convollm"
	"github.com/sneat-co/sneat-go-core/convo/convomodel"
	"github.com/sneat-co/sneat-go-core/convo/convoruntime"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

const (
	actionTestUserID  = "listusactionsuser"
	actionTestSpaceID = "listusactionsspace"
)

type fixedActionLLM struct {
	actionID string
}

func (f fixedActionLLM) Complete(context.Context, convollm.Request) (convollm.Response, error) {
	return convollm.Response{Calls: []convollm.ToolCall{{ActionID: f.actionID, Args: map[string]any{}}}}, nil
}

func newActionTestContext(t *testing.T) context.Context {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	space := dbo4spaceus.NewSpaceEntry(actionTestSpaceID)
	now := time.Date(2026, time.July, 22, 0, 0, 0, 0, time.UTC)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Listus action tests"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = actionTestUserID
	space.Data.IncreaseVersion(now, actionTestUserID)
	space.Data.UserIDs = []string{actionTestUserID}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, space.Record)
	}); err != nil {
		t.Fatalf("seed family space: %v", err)
	}
	return facade.WithSneatDB(context.Background(), db)
}

func groceriesRef() botapi.ListRef {
	return botapi.ListRef{Space: botapi.SpaceRef{ID: actionTestSpaceID, Type: "family"}, ID: botapi.GroceriesListID}
}

func addActionItems(t *testing.T, ctx context.Context, titles ...string) {
	t.Helper()
	if _, err := executeAddItems(ctx, actionTestUserID, actionTestSpaceID, map[string]any{"items": titles}); err != nil {
		t.Fatalf("add %v: %v", titles, err)
	}
}

func markActionItems(t *testing.T, ctx context.Context, isDone bool, titles ...string) {
	t.Helper()
	if _, err := executeSetDone(ctx, actionTestUserID, actionTestSpaceID, map[string]any{
		"itemTitles": titles,
		"isDone":     isDone,
	}); err != nil {
		t.Fatalf("mark %v done=%t: %v", titles, isDone, err)
	}
}

func assertSemanticList(t *testing.T, ctx context.Context, want map[string]bool) botapi.ListView {
	t.Helper()
	list, err := botapi.GetList(ctx, actionTestUserID, groceriesRef())
	if err != nil {
		t.Fatalf("get groceries: %v", err)
	}
	if list.Count != len(want) || len(list.Items) != len(want) {
		t.Fatalf("groceries count=%d len(items)=%d, want %d; items=%+v", list.Count, len(list.Items), len(want), list.Items)
	}
	seen := make(map[string]bool, len(list.Items))
	for _, item := range list.Items {
		wantDone, ok := want[item.Title]
		if !ok {
			t.Errorf("unexpected grocery title %q", item.Title)
			continue
		}
		if seen[item.Title] {
			t.Errorf("duplicate grocery title %q", item.Title)
		}
		seen[item.Title] = true
		if gotDone := item.Status == "done"; gotDone != wantDone {
			t.Errorf("grocery %q done=%t (status=%q), want done=%t", item.Title, gotDone, item.Status, wantDone)
		}
	}
	for title := range want {
		if !seen[title] {
			t.Errorf("missing grocery title %q", title)
		}
	}
	return list
}

func itemWithTitle(t *testing.T, list botapi.ListView, title string) botapi.ListItemView {
	t.Helper()
	for _, item := range list.Items {
		if item.Title == title {
			return item
		}
	}
	t.Fatalf("item %q not found in %+v", title, list.Items)
	return botapi.ListItemView{}
}

func TestExactTitleReaddDeduplicatesActiveItem(t *testing.T) {
	ctx := newActionTestContext(t)
	addActionItems(t, ctx, "milk")
	before := assertSemanticList(t, ctx, map[string]bool{"milk": false})
	if got := itemWithTitle(t, before, "milk").Emoji; got != "🥛" {
		t.Fatalf("milk emoji=%q, want 🥛", got)
	}

	addActionItems(t, ctx, "milk")
	after := assertSemanticList(t, ctx, map[string]bool{"milk": false})
	if got := itemWithTitle(t, after, "milk").Emoji; got != "🥛" {
		t.Errorf("re-added milk emoji=%q, want preserved 🥛", got)
	}
}

func TestExactTitleReaddReactivatesDoneItem(t *testing.T) {
	ctx := newActionTestContext(t)
	addActionItems(t, ctx, "milk")
	markActionItems(t, ctx, true, "milk")
	assertSemanticList(t, ctx, map[string]bool{"milk": true})

	addActionItems(t, ctx, "milk")
	list := assertSemanticList(t, ctx, map[string]bool{"milk": false})
	if got := itemWithTitle(t, list, "milk").Emoji; got != "🥛" {
		t.Errorf("reactivated milk emoji=%q, want preserved 🥛", got)
	}
}

func TestMarkAndSelectedRemovePreserveSemanticState(t *testing.T) {
	ctx := newActionTestContext(t)
	addActionItems(t, ctx, "milk", "bread", "eggs", "apples")
	markActionItems(t, ctx, true, "milk", "eggs")
	resolved, _, err := resolveRemoveItems(ctx, actionTestUserID, actionTestSpaceID, map[string]any{"itemTitles": []string{"bread"}})
	if err != nil {
		t.Fatalf("resolve selected removal: %v", err)
	}
	if _, err = executeRemoveItems(ctx, actionTestUserID, actionTestSpaceID, resolved); err != nil {
		t.Fatalf("remove selected item: %v", err)
	}
	assertSemanticList(t, ctx, map[string]bool{"milk": true, "eggs": true, "apples": false})
}

func confirmationRequest() convomodel.Request {
	return convomodel.Request{
		UserID:  actionTestUserID,
		SpaceID: coretypes.SpaceID(actionTestSpaceID),
		Text:    "confirmable Listus mutation",
		Scope:   []string{CatalogID},
	}
}

func newConfirmationRuntime(t *testing.T, actionID string) *convoruntime.Runtime {
	t.Helper()
	runtime, err := convoruntime.New(fixedActionLLM{actionID: actionID}, Catalog())
	if err != nil {
		t.Fatalf("new runtime for %s: %v", actionID, err)
	}
	return runtime
}

func stageAction(t *testing.T, ctx context.Context, runtime *convoruntime.Runtime, wantPrompt string) convomodel.PendingAction {
	t.Helper()
	response, err := runtime.HandleText(ctx, confirmationRequest())
	if err != nil {
		t.Fatalf("stage action: %v", err)
	}
	if response.Pending == nil {
		t.Fatalf("expected pending confirmation, got %+v", response)
	}
	if response.Pending.Prompt != wantPrompt {
		t.Errorf("confirmation prompt=%q, want %q", response.Pending.Prompt, wantPrompt)
	}
	if len(response.Executed) != 0 {
		t.Fatalf("destructive action executed before confirmation: %+v", response.Executed)
	}
	return *response.Pending
}

func TestRemoveDoneRequiresExplicitConfirmation(t *testing.T) {
	ctx := newActionTestContext(t)
	addActionItems(t, ctx, "milk", "bread", "eggs")
	markActionItems(t, ctx, true, "milk", "eggs")
	wantBefore := map[string]bool{"milk": true, "bread": false, "eggs": true}
	assertSemanticList(t, ctx, wantBefore)
	runtime := newConfirmationRuntime(t, removeDoneDef.ID)

	pending := stageAction(t, ctx, runtime, "Remove done items from the Groceries list: milk, eggs?")
	canceled, err := runtime.ResolvePending(ctx, confirmationRequest(), pending, false)
	if err != nil {
		t.Fatalf("cancel remove done: %v", err)
	}
	if canceled.ReplyText != "OK, canceled." {
		t.Errorf("cancel reply=%q", canceled.ReplyText)
	}
	assertSemanticList(t, ctx, wantBefore)

	pending = stageAction(t, ctx, runtime, "Remove done items from the Groceries list: milk, eggs?")
	confirmed, err := runtime.ResolvePending(ctx, confirmationRequest(), pending, true)
	if err != nil {
		t.Fatalf("confirm remove done: %v", err)
	}
	if len(confirmed.Executed) != 1 || confirmed.Executed[0].ActionID != removeDoneDef.ID {
		t.Fatalf("confirmed remove done execution=%+v", confirmed.Executed)
	}
	assertSemanticList(t, ctx, map[string]bool{"bread": false})
}

func TestRemoveAllRequiresExplicitConfirmation(t *testing.T) {
	ctx := newActionTestContext(t)
	addActionItems(t, ctx, "milk", "bread", "eggs", "apples")
	wantBefore := map[string]bool{"milk": false, "bread": false, "eggs": false, "apples": false}
	assertSemanticList(t, ctx, wantBefore)
	runtime := newConfirmationRuntime(t, removeAllDef.ID)

	pending := stageAction(t, ctx, runtime, "Remove all 4 items from the Groceries list?")
	if titles, ok := pending.Call.Args["itemTitles"].([]string); !ok || len(titles) != 4 {
		t.Fatalf("pending remove-all semantic titles=%v (%T), want four titles", pending.Call.Args["itemTitles"], pending.Call.Args["itemTitles"])
	}
	canceled, err := runtime.ResolvePending(ctx, confirmationRequest(), pending, false)
	if err != nil {
		t.Fatalf("cancel remove all: %v", err)
	}
	if canceled.ReplyText != "OK, canceled." {
		t.Errorf("cancel reply=%q", canceled.ReplyText)
	}
	assertSemanticList(t, ctx, wantBefore)

	pending = stageAction(t, ctx, runtime, "Remove all 4 items from the Groceries list?")
	confirmed, err := runtime.ResolvePending(ctx, confirmationRequest(), pending, true)
	if err != nil {
		t.Fatalf("confirm remove all: %v", err)
	}
	if len(confirmed.Executed) != 1 || confirmed.Executed[0].ActionID != removeAllDef.ID {
		t.Fatalf("confirmed remove all execution=%+v", confirmed.Executed)
	}
	list, err := botapi.GetList(ctx, actionTestUserID, groceriesRef())
	if err != nil {
		t.Fatalf("get groceries after remove all: %v", err)
	}
	if list.Count != 0 || len(list.Items) != 0 {
		t.Fatalf("groceries after remove all count=%d items=%+v, want empty", list.Count, list.Items)
	}
}

func TestRemoveDoneAndRemoveAllClarifyEmptyState(t *testing.T) {
	for _, test := range []struct {
		name     string
		actionID string
		question string
	}{
		{name: "remove done", actionID: removeDoneDef.ID, question: "The Groceries list has no done items."},
		{name: "remove all", actionID: removeAllDef.ID, question: "The Groceries list is empty."},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := newActionTestContext(t)
			runtime := newConfirmationRuntime(t, test.actionID)
			response, err := runtime.HandleText(ctx, confirmationRequest())
			if err != nil {
				t.Fatalf("handle empty-state action: %v", err)
			}
			if response.Pending != nil || response.Clarification == nil || response.Clarification.Question != test.question {
				t.Fatalf("empty-state response=%+v, want clarification %q", response, test.question)
			}
		})
	}
}

func TestExecuteViewAndMutationsAdditionalCases(t *testing.T) {
	ctx := newActionTestContext(t)

	// executeView on non-existent list (IsNotFound)
	res, err := executeView(ctx, actionTestUserID, actionTestSpaceID, map[string]any{"listID": botapi.TasksListID})
	if err != nil || !strings.Contains(res.Summary, "The Tasks list is empty.") {
		t.Fatalf("executeView Tasks = %v, %s", err, res.Summary)
	}

	// add items, mark one done, one not done
	addActionItems(t, ctx, "Apples", "Bananas")
	// executeSetDone isDone = false
	_, err = executeSetDone(ctx, actionTestUserID, actionTestSpaceID, map[string]any{
		"itemTitles": []string{"Bananas"},
		"isDone":     false,
	})
	if err != nil {
		t.Fatalf("executeSetDone false: %v", err)
	}

	// mark Apples done
	_, err = executeSetDone(ctx, actionTestUserID, actionTestSpaceID, map[string]any{
		"itemTitles": []string{"Apples"},
		"isDone":     true,
	})
	if err != nil {
		t.Fatalf("executeSetDone true: %v", err)
	}

	// executeView with items (one done '✓', one not '•')
	res, err = executeView(ctx, actionTestUserID, actionTestSpaceID, map[string]any{})
	if err != nil || !strings.Contains(res.Summary, "✓ Apples") || !strings.Contains(res.Summary, "• Bananas") {
		t.Fatalf("executeView with items = %v, %s", err, res.Summary)
	}

	// executeRemoveItems without itemIDs in args (resolves dynamically)
	res, err = executeRemoveItems(ctx, actionTestUserID, actionTestSpaceID, map[string]any{
		"itemTitles": []string{"Apples"},
	})
	if err != nil || !strings.Contains(res.Summary, "Removed from Groceries: Apples") {
		t.Fatalf("executeRemoveItems dynamic = %v, %s", err, res.Summary)
	}

	// Remove remaining Bananas so list exists in DB but has 0 items
	_, err = executeRemoveItems(ctx, actionTestUserID, actionTestSpaceID, map[string]any{
		"itemTitles": []string{"Bananas"},
	})
	if err != nil {
		t.Fatalf("remove Bananas: %v", err)
	}
	res, err = executeView(ctx, actionTestUserID, actionTestSpaceID, map[string]any{})
	if err != nil || res.Summary != "The Groceries list is empty." {
		t.Fatalf("executeView empty existing list = %v, %s", err, res.Summary)
	}

	// resolveItemIDs on non-existent list (IsNotFound)
	_, _, err = resolveItemIDs(ctx, actionTestUserID, botapi.ListRef{Space: botapi.SpaceRef{ID: actionTestSpaceID}, ID: botapi.TasksListID}, []string{"Task1"})
	var clar convoruntime.ClarificationError
	if !errors.As(err, &clar) || !strings.Contains(clar.Question, "The Tasks list is empty.") {
		t.Fatalf("resolveItemIDs not found list = %v", err)
	}

	// resolveRemoveItems error
	_, _, err = resolveRemoveItems(ctx, actionTestUserID, actionTestSpaceID, map[string]any{"itemTitles": []string{"NonExistent"}})
	if err == nil {
		t.Fatal("expected error on resolveRemoveItems unknown title")
	}

	// executeRemoveItems without itemIDs with unknown title
	_, err = executeRemoveItems(ctx, actionTestUserID, actionTestSpaceID, map[string]any{
		"itemTitles": []string{"NonExistentItem"},
	})
	if err == nil {
		t.Fatal("expected error on unknown item title in executeRemoveItems")
	}

	// executeResolvedRemoval with empty itemIDs
	_, err = executeResolvedRemoval(ctx, actionTestUserID, actionTestSpaceID, map[string]any{
		"itemIDs": []string{},
	}, "Removed")
	if err == nil || !strings.Contains(err.Error(), "confirmed removal has no resolved items") {
		t.Fatalf("expected no resolved items error, got %v", err)
	}

	// Error paths with failingDB
	failCtx := facade.WithSneatDB(context.Background(), failingDB{DB: sneatcoretesting.NewMemoryDB()})
	if _, err := executeAddItems(failCtx, actionTestUserID, actionTestSpaceID, map[string]any{"items": []string{"Milk"}}); err == nil {
		t.Fatal("expected error from executeAddItems with failing DB")
	}
	if _, _, err := resolveItemIDs(failCtx, actionTestUserID, groceriesRef(), []string{"Milk"}); err == nil {
		t.Fatal("expected error from resolveItemIDs with failing DB")
	}
	if _, err := executeRemoveItems(failCtx, actionTestUserID, actionTestSpaceID, map[string]any{"itemIDs": []string{"i1"}}); err == nil {
		t.Fatal("expected error from executeRemoveItems with failing DB")
	}
	if _, _, err := resolveRemoveDone(failCtx, actionTestUserID, actionTestSpaceID, map[string]any{}); err == nil {
		t.Fatal("expected error from resolveRemoveDone with failing DB")
	}
	if _, _, err := resolveRemoveAll(failCtx, actionTestUserID, actionTestSpaceID, map[string]any{}); err == nil {
		t.Fatal("expected error from resolveRemoveAll with failing DB")
	}
	if _, err := executeResolvedRemoval(failCtx, actionTestUserID, actionTestSpaceID, map[string]any{"itemIDs": []string{"i1"}}, "Removed"); err == nil {
		t.Fatal("expected error from executeResolvedRemoval with failing DB")
	}
	if _, err := executeView(failCtx, actionTestUserID, actionTestSpaceID, map[string]any{}); err == nil {
		t.Fatal("expected error from executeView with failing DB")
	}

	// executeSetDone error in SetListItemsDone after successful resolveItemIDs (fail on call 2)
	dbWithItem := sneatcoretesting.NewMemoryDB()
	seedSpace(t, dbWithItem)
	seedCtx := facade.WithSneatDB(context.Background(), dbWithItem)
	addActionItems(t, seedCtx, "Cookie")
	failTxCtx := facade.WithSneatDB(context.Background(), &failAfterDB{DB: dbWithItem, failAfter: 2})
	if _, err := executeSetDone(failTxCtx, actionTestUserID, actionTestSpaceID, map[string]any{"itemTitles": []string{"Cookie"}}); err == nil || !strings.Contains(err.Error(), "fail after limit") {
		t.Fatalf("expected error from executeSetDone with failing transaction, got %v", err)
	}

	// executeSetDone error on resolveItemIDs
	if _, err := executeSetDone(ctx, actionTestUserID, actionTestSpaceID, map[string]any{"itemTitles": []string{"NonExistent"}}); err == nil {
		t.Fatal("expected error from executeSetDone with unknown item")
	}
}

type failingDB struct {
	dal.DB
}

func (failingDB) RunReadwriteTransaction(context.Context, dal.RWTxWorker, ...dal.TransactionOption) error {
	return errors.New("db error")
}

func (failingDB) Get(context.Context, record.Record) error {
	return errors.New("db error")
}

func (failingDB) ExecuteReader(context.Context, dal.Query) (dal.Reader, error) {
	return nil, errors.New("db error")
}

type failAfterDB struct {
	dal.DB
	calls     int
	failAfter int
}

func (f *failAfterDB) RunReadwriteTransaction(ctx context.Context, handler dal.RWTxWorker, options ...dal.TransactionOption) error {
	f.calls++
	if f.calls >= f.failAfter {
		return errors.New("fail after limit")
	}
	return f.DB.RunReadwriteTransaction(ctx, handler, options...)
}

func seedSpace(t *testing.T, db dal.DB) {
	t.Helper()
	space := dbo4spaceus.NewSpaceEntry(actionTestSpaceID)
	now := time.Date(2026, time.July, 22, 0, 0, 0, 0, time.UTC)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Listus action tests"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = actionTestUserID
	space.Data.IncreaseVersion(now, actionTestUserID)
	space.Data.UserIDs = []string{actionTestUserID}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, space.Record)
	}); err != nil {
		t.Fatalf("seed space: %v", err)
	}
}
