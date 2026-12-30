package dal4listus

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/dal-go/record/update"
	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
)

func TestRunRepeatableMemberListWorkerRequiresMembershipInSystemSpace(t *testing.T) {
	ctx, db := seedDB(t)
	space := dbo4spaceus.NewSpaceEntry(testSpaceID)
	if err := db.Get(ctx, space.Record); err != nil {
		t.Fatal(err)
	}
	space.Data.Type, space.Data.UserIDs = coretypes.SpaceTypeSystem, []string{"another-user"}
	if err := db.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Set(ctx, space.Record)
	}); err != nil {
		t.Fatal(err)
	}
	request := dto4listus.ListRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ListID: dbo4listus.BuyGroceriesListID}
	_, err := RunRepeatableMemberListWorker(userCtx(ctx), request, receipts4spaceus.Change{},
		func(facade.ContextWithUser, dal.ReadwriteTransaction, *ListWorkerParams) (struct{}, []string, error) {
			t.Fatal("non-member reached the shopping mutation")
			return struct{}{}, nil, nil
		}, nil)
	if !errors.Is(err, facade.ErrUnauthorized) {
		t.Fatalf("non-member: %v", err)
	}
}

// unreadableDB fails to read the records of lists in a transaction.
type unreadableDB struct{ dal.DB }

type unreadableTx struct{ dal.ReadwriteTransaction }

var errUnreadable = errors.New("storage is down")

func (db unreadableDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, o ...dal.TransactionOption) error {
	return db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return f(ctx, unreadableTx{tx})
	}, o...)
}

func (tx unreadableTx) Get(ctx context.Context, r record.Record) error {
	if strings.Contains(r.Key().String(), "/lists/") {
		return errUnreadable
	}
	return tx.ReadwriteTransaction.Get(ctx, r)
}

func TestRunRepeatableListWorker(t *testing.T) {
	const listID = dbo4listus.ListKey("do!party")
	ctx, db := seedDB(t)
	list := NewListEntry(testSpaceID, listID)
	list.Data.Type = dbo4listus.ListTypeToDo
	// A repeat must not even tidy up the title of the list, as a change does.
	list.Data.Title = string(listID)
	list.Data.WithUserIDs = dbmodels.WithUserIDs{UserIDs: []string{testUserID}}
	list.Data.WithSpaceIDs = dbmodels.WithSingleSpaceID(testSpaceID)
	inTx := func(f dal.RWTxWorker) {
		t.Helper()
		if err := db.RunReadwriteTransaction(context.Background(), f); err != nil {
			t.Fatal(err)
		}
	}
	setList := func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Set(ctx, list.Record) }
	inTx(setList)

	request := dto4listus.ListRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ListID: listID}
	calls := 0
	run := func(ctx context.Context, content string) (string, error) {
		change := receipts4spaceus.Change{
			ExtID: const4listus.ExtensionID, Tool: "test", RequestID: "123e4567-e89b-12d3-a456-426614174000", Content: content,
		}
		return RunRepeatableListWorker(userCtx(ctx), request, change,
			func(_ facade.ContextWithUser, _ dal.ReadwriteTransaction, params *ListWorkerParams) (string, []string, error) {
				calls++
				params.List.Record.MarkAsChanged()
				params.ListUpdates = append(params.ListUpdates, update.ByFieldName("emoji", "🎉"))
				return "changed", []string{"b", "a"}, nil
			},
			func(applied *receipts4spaceus.Applied, list ListEntry) string {
				if !slices.Equal(applied.ResultIDs, []string{"b", "a"}) {
					t.Errorf("result IDs: %v", applied.ResultIDs)
				}
				if !list.Record.Exists() {
					return "repeated, list is gone"
				}
				return "repeated " + list.Data.Emoji + list.Data.Title
			})
	}
	check := func(want string) {
		t.Helper()
		if got, err := run(ctx, "1"); err != nil || got != want || calls != 1 {
			t.Errorf("got %q, %v after %d calls, want %q", got, err, calls, want)
		}
	}

	check("changed")
	check("repeated 🎉")
	inTx(setList)
	check("repeated " + string(listID))
	check("repeated " + string(listID))

	if _, err := run(ctx, "2"); !errors.Is(err, receipts4spaceus.ErrOtherContent) || calls != 1 {
		t.Errorf("other content: %v after %d calls", err, calls)
	}
	if _, err := run(facade.WithSneatDB(context.Background(), unreadableDB{db}), "1"); !errors.Is(err, errUnreadable) {
		t.Errorf("unreadable list: %v", err)
	}
	inTx(func(ctx context.Context, tx dal.ReadwriteTransaction) error { return tx.Delete(ctx, list.Key) })
	check("repeated, list is gone")
}

// interferingDB runs a function between the check before a transaction and the
// transaction. With another attempt it drops the first one after its work.
type interferingDB struct {
	dal.DB
	before         func()
	anotherAttempt bool
}

func (db interferingDB) RunReadwriteTransaction(ctx context.Context, f dal.RWTxWorker, o ...dal.TransactionOption) error {
	db.before()
	if db.anotherAttempt {
		if err := db.DB.RunReadwriteTransaction(ctx, func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			_ = f(ctx, tx)
			return errUnreadable
		}, o...); !errors.Is(err, errUnreadable) {
			return err
		}
	}
	return db.DB.RunReadwriteTransaction(ctx, f, o...)
}

func TestRunListWorker_RefusesAMemberWhoWasJustRemoved(t *testing.T) {
	_, db := seedDB(t)
	ctx := userCtx(facade.WithSneatDB(context.Background(), interferingDB{DB: db, before: func() {
		space := dbo4spaceus.NewSpaceEntry(testSpaceID)
		if err := db.Get(context.Background(), space.Record); err != nil {
			t.Fatal(err)
		}
		space.Data.UserIDs = []string{"user2"}
		if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
			return tx.Set(ctx, space.Record)
		}); err != nil {
			t.Fatal(err)
		}
	}}))
	for _, listID := range []dbo4listus.ListKey{dbo4listus.DoTasksListID, "do!missing"} { // both get the same answer
		request := dto4listus.ListRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ListID: listID}
		err := RunListWorker(ctx, request, func(facade.ContextWithUser, dal.ReadwriteTransaction, *ListWorkerParams) error {
			t.Error("the worker ran")
			return nil
		})
		if !errors.Is(err, facade.ErrUnauthorized) {
			t.Errorf("%s: %v", listID, err)
		}
	}
}

func TestRunRepeatableListWorker_DropsTheResultOfAnEarlierAttempt(t *testing.T) {
	_, db := seedDB(t)
	ctx := userCtx(facade.WithSneatDB(context.Background(), interferingDB{DB: db, before: func() {}, anotherAttempt: true}))
	request := dto4listus.ListRequest{SpaceRequest: dto4spaceus.SpaceRequest{SpaceID: testSpaceID}, ListID: dbo4listus.DoTasksListID}
	change := receipts4spaceus.Change{ExtID: const4listus.ExtensionID, Tool: "test", RequestID: "123e4567-e89b-12d3-a456-426614174000"}
	attempts := 0
	// The second attempt fails before the worker runs.
	content := contentFunc(func() ([]byte, error) {
		if attempts++; attempts > 1 {
			return nil, errUnreadable
		}
		return []byte(`"first"`), nil
	})
	change.Content = content
	result, err := RunRepeatableListWorker(ctx, request, change,
		func(facade.ContextWithUser, dal.ReadwriteTransaction, *ListWorkerParams) (string, []string, error) {
			return "first attempt", nil, nil
		}, nil)
	if attempts != 2 || !errors.Is(err, errUnreadable) || result != "" {
		t.Errorf("after %d attempts: %q, %v", attempts, result, err)
	}
}

type contentFunc func() ([]byte, error)

func (f contentFunc) MarshalJSON() ([]byte, error) { return f() }
