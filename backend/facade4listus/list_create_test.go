package facade4listus

import (
	"strings"
	"testing"

	"github.com/sneat-co/listus/backend/dto4listus"
)

// An unknown list type passes request validation, so the record check is what
// stops it from being stored.
func TestCreateList_UnknownTypeRejected(t *testing.T) {
	ctx, _ := newTestDBWithSpace(t, testSpaceID, testUserID)
	_, err := CreateList(userCtx(ctx, testUserID), dto4listus.CreateListRequest{
		SpaceRequest: spaceRequest(testSpaceID),
		Type:         "no-such-type",
		Title:        "Groceries",
	})
	if err == nil || !strings.Contains(err.Error(), "formed listDbo DTO struct is not valid") {
		t.Fatalf("err = %v, want the invalid record error", err)
	}
}
