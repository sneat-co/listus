package actions4listus_test

import (
	"context"
	"testing"
	"time"

	"github.com/dal-go/dalgo/dal"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/sneat-co/sneat-go-core/models/dbmodels"
	"github.com/sneat-co/sneat-go-core/sneatcoretesting"
)

// setupSpace creates a fresh context-scoped in-memory DB holding one active
// family space with a single member. Listus facades check space membership
// only, so no contact records are needed — and a sibling extension's backend
// must not be imported to create them.
func setupSpace(t *testing.T, spaceID coretypes.SpaceID, userID string) context.Context {
	t.Helper()
	db := sneatcoretesting.NewMemoryDB()
	now := time.Now()
	space := dbo4spaceus.NewSpaceEntry(spaceID)
	space.Data.Type = coretypes.SpaceTypeFamily
	space.Data.Title = "Listus conversation tests"
	space.Data.Status = dbmodels.StatusActive
	space.Data.CreatedAt = now
	space.Data.CreatedBy = userID
	space.Data.IncreaseVersion(now, userID)
	space.Data.UserIDs = []string{userID}
	if err := db.RunReadwriteTransaction(context.Background(), func(ctx context.Context, tx dal.ReadwriteTransaction) error {
		return tx.Insert(ctx, space.Record)
	}); err != nil {
		t.Fatalf("failed to seed space: %v", err)
	}
	return facade.WithSneatDB(context.Background(), db)
}
