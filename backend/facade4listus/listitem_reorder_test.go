package facade4listus

import (
	"errors"
	"slices"
	"testing"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/listus/backend/dal4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-go-core/facade"
)

func reorderRequest(listID string, toIndex int, itemIDs ...string) dto4listus.ReorderListItemsRequest {
	return dto4listus.ReorderListItemsRequest{
		ListItemIDsRequest: dto4listus.ListItemIDsRequest{
			ListRequest: listRequest(testSpaceID, listID),
			ItemIDs:     itemIDs,
		},
		ToIndex: toIndex,
	}
}

func listTitles(t *testing.T, list *dbo4listus.ListDbo) []string {
	t.Helper()
	titles := make([]string, len(list.Items))
	for i, item := range list.Items {
		titles[i] = item.Title
	}
	return titles
}

func TestReorderListItem_NonMemberRejected(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	listID := string(dbo4listus.DoTasksListID)
	createItems(t, ctx, listID, "A", "B", "C")

	err := ReorderListItem(userCtx(ctx, "outsider"), reorderRequest(listID, 0, "id-c"))
	if !errors.Is(err, facade.ErrUnauthorized) {
		t.Errorf("err = %v, want %v", err, facade.ErrUnauthorized)
	}
	want := []string{"A", "B", "C"}
	if got := listTitles(t, getListData(t, ctx, listID)); !slices.Equal(got, want) {
		t.Errorf("list changed by non-member: %v, want %v", got, want)
	}
}

// Moved items keep their relative order from the list (not from the request),
// toIndex is a position among the remaining items, and no item is lost or
// duplicated.
func TestReorderListItem_Order(t *testing.T) {
	for _, tt := range []struct {
		name    string
		itemIDs []string
		toIndex int
		want    []string
	}{
		{"two_to_start", []string{"id-c", "id-d"}, 0, []string{"C", "D", "A", "B"}},
		{"request_order_ignored", []string{"id-d", "id-b"}, 0, []string{"B", "D", "A", "C"}},
		{"two_to_middle", []string{"id-a", "id-c"}, 1, []string{"B", "A", "C", "D"}},
		{"two_to_end", []string{"id-a", "id-b"}, 2, []string{"C", "D", "A", "B"}},
		{"two_past_remaining", []string{"id-a", "id-b"}, 3, []string{"C", "D", "A", "B"}},
		{"two_past_list", []string{"id-a", "id-b"}, 100, []string{"C", "D", "A", "B"}},
		{"one_past_list", []string{"id-a"}, 100, []string{"B", "C", "D", "A"}},
		{"all", []string{"id-a", "id-b", "id-c", "id-d"}, 2, []string{"A", "B", "C", "D"}},
		{"unknown_only", []string{"nope"}, 1, []string{"A", "B", "C", "D"}},
		{"unknown_only_past_list", []string{"nope"}, 100, []string{"A", "B", "C", "D"}},
		{"unknown_and_known", []string{"nope", "id-d"}, 0, []string{"D", "A", "B", "C"}},
		{"duplicate_ids", []string{"id-d", "id-d"}, 0, []string{"D", "A", "B", "C"}},
		{"more_ids_than_items", []string{"id-d", "x1", "x2", "x3", "x4"}, 0, []string{"D", "A", "B", "C"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
			listID := string(dbo4listus.DoTasksListID)
			createItems(t, ctx, listID, "A", "B", "C", "D")

			if err := ReorderListItem(userCtx(ctx, testUserID), reorderRequest(listID, tt.toIndex, tt.itemIDs...)); err != nil {
				t.Fatalf("ReorderListItem failed: %v", err)
			}
			if got := listTitles(t, getListData(t, ctx, listID)); !slices.Equal(got, tt.want) {
				t.Errorf("order = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestReorderListItem_MissingStandardList(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	err := ReorderListItem(userCtx(ctx, testUserID), reorderRequest(string(dbo4listus.DoTasksListID), 0, "id-a"))
	if !record.IsNotFound(err) {
		t.Errorf("err = %v, want not found", err)
	}
}

func TestReorderListItem_GetRecordsError(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	listID := string(dbo4listus.DoTasksListID)
	createItems(t, ctx, listID, "A", "B")

	wantErr := errors.New("simulated read failure")
	orig := getListWorkerRecords
	defer func() { getListWorkerRecords = orig }()
	getListWorkerRecords = func(*dal4listus.ListWorkerParams, facade.ContextWithUser, dal.ReadwriteTransaction) error {
		return wantErr
	}
	if err := ReorderListItem(userCtx(ctx, testUserID), reorderRequest(listID, 0, "id-b")); !errors.Is(err, wantErr) {
		t.Errorf("err = %v, want %v", err, wantErr)
	}
}
