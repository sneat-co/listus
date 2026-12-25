package facade4listus

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/dal-go/dalgo/dal"
	"github.com/dal-go/record"
	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/listus/backend/dal4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/listus/backend/dto4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dal4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dbo4spaceus"
	"github.com/sneat-co/sneat-core-modules/spaceus/dto4spaceus"
	"github.com/sneat-co/sneat-go-core/coretypes"
	"github.com/sneat-co/sneat-go-core/facade"
	"github.com/strongo/validation"
)

// ErrListChanged is returned for a cursor that no longer fits the list.
var ErrListChanged = fmt.Errorf("%w: the list has changed, start again from its first page", facade.ErrConflict)

// GetLists returns the standard lists, also those without a record yet, and
// then the other lists of the space by title.
func GetLists(ctx facade.ContextWithUser, request dto4spaceus.SpaceRequest) (response dto4listus.GetListsResponse, err error) {
	if err = request.Validate(); err != nil {
		return response, fmt.Errorf("%w: %w", facade.ErrBadRequest, err)
	}
	err = readInSpace(ctx, request.SpaceID, func(ctx context.Context, tx dal.ReadTransaction) error {
		space := newListusSpaceEntry(request.SpaceID)
		if err := tx.Get(ctx, space.Record); err != nil && !record.IsNotFound(err) {
			return fmt.Errorf("failed to read the lists of a space: %w", err)
		}
		listIDs := dbo4listus.StandardListIDs()
		for id := range space.Data.Lists {
			// The app does not show a list with a malformed ID either: nothing can open it.
			if listID := dbo4listus.ListKey(id); listID.Validate() == nil && !dbo4listus.IsStandardList(listID) {
				listIDs = append(listIDs, listID)
			}
		}
		lists := make([]dal4listus.ListEntry, len(listIDs))
		records := make([]record.Record, len(listIDs))
		for i, listID := range listIDs {
			lists[i] = dal4listus.NewListEntry(request.SpaceID, listID)
			records[i] = lists[i].Record
		}
		// The count in the space record is only brought up to date when items are
		// added, not when they are removed. So the count comes from the lists.
		if err := tx.GetMulti(ctx, records); err != nil {
			return fmt.Errorf("failed to read the lists of a space: %w", err)
		}
		response.Lists = make([]dto4listus.ListSummary, len(listIDs))
		for i, listID := range listIDs {
			response.Lists[i] = newListSummary(listID, space.Data.Lists[string(listID)], lists[i].Data)
		}
		slices.SortFunc(response.Lists[len(dbo4listus.StandardListIDs()):], func(a, b dto4listus.ListSummary) int {
			return cmp.Or(cmp.Compare(a.Title, b.Title), cmp.Compare(a.ID, b.ID))
		})
		return nil
	})
	return response, err
}

// GetListPage returns one page of a list, in list order. A standard list
// without a record is empty.
func GetListPage(ctx facade.ContextWithUser, request dto4listus.GetListPageRequest) (response dto4listus.GetListPageResponse, err error) {
	if err = request.Validate(); err != nil {
		return
	}
	offset, seen, err := parseCursor(request.Cursor)
	if err != nil {
		return
	}
	space := newListusSpaceEntry(request.SpaceID)
	list := dal4listus.NewListEntry(request.SpaceID, request.ListID)
	if err = readInSpace(ctx, request.SpaceID, func(ctx context.Context, tx dal.ReadTransaction) error {
		return tx.GetMulti(ctx, []record.Record{space.Record, list.Record})
	}); err != nil {
		return response, fmt.Errorf("failed to read a list: %w", err)
	}
	if !list.Record.Exists() && !dbo4listus.IsStandardList(request.ListID) {
		return response, fmt.Errorf("%w: there is no such list in this space", facade.ErrNotFound)
	}

	items := list.Data.Items
	if offset > len(items) || seen != itemsDigest(request.ListRequest, items[:offset]) {
		return response, ErrListChanged
	}
	end := min(offset+request.Limit, len(items))
	summary := newListSummary(request.ListID, space.Data.Lists[string(request.ListID)], list.Data)
	response = dto4listus.GetListPageResponse{
		ID:    summary.ID,
		Type:  summary.Type,
		Title: summary.Title,
		Items: dto4listus.NewListItems(items[offset:end]),
		Total: len(items),
	}
	if end < len(items) {
		response.NextCursor = newCursor(end, itemsDigest(request.ListRequest, items[:end]))
	}
	return response, nil
}

func newListSummary(id dbo4listus.ListKey, brief *dbo4listus.ListBrief, list *dbo4listus.ListDbo) dto4listus.ListSummary {
	if brief == nil {
		brief = new(dbo4listus.ListBrief)
	}
	return dto4listus.ListSummary{
		ID:         id,
		Type:       id.ListType(),
		Title:      dbo4listus.ListTitle(id, brief.Title, list.Title),
		Emoji:      dbo4listus.ListEmoji(id.ListType(), brief.Emoji, list.Emoji),
		ItemsCount: len(list.Items),
	}
}

// readInSpace checks access to the space before it reads anything else of it.
func readInSpace(ctx facade.ContextWithUser, spaceID coretypes.SpaceID, read func(ctx context.Context, tx dal.ReadTransaction) error) error {
	db, err := facade.GetSneatDB(ctx)
	if err != nil {
		return err
	}
	return db.RunReadonlyTransaction(ctx, func(txCtx context.Context, tx dal.ReadTransaction) error {
		if err := dal4spaceus.NewSpaceWorkerParams(ctx.User(), spaceID).AuthorizeSpaceAccess(txCtx, tx); err != nil {
			return err
		}
		return read(txCtx, tx)
	})
}

func newListusSpaceEntry(spaceID coretypes.SpaceID) dal4listus.ListusSpaceEntry {
	return record.NewDataWithID(const4listus.ExtensionID, dbo4spaceus.NewSpaceModuleKey(spaceID, const4listus.ExtensionID), new(dbo4listus.ListusSpaceDbo))
}

// A cursor holds the number of items that the client has seen, and a digest of
// their IDs in list order.
//
// The list is one record, so the next page starts right after those items as
// long as they are still the first ones, in the same order. Then every item is
// returned once, whatever happened to the rest of the list. If one of them was
// removed or moved, or another item was put between them, the digest differs and
// the client starts again. It must not matter that an item was renamed or done.
func newCursor(offset int, digest string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(strconv.Itoa(offset) + "." + digest))
}

func parseCursor(cursor string) (offset int, digest string, err error) {
	if cursor == "" {
		return
	}
	decoded, err := base64.RawURLEncoding.DecodeString(cursor)
	if err == nil {
		var count string
		count, digest, _ = strings.Cut(string(decoded), ".")
		offset, err = strconv.Atoi(count)
	}
	if err != nil || offset < 1 || digest == "" {
		return 0, "", validation.NewErrBadRequestFieldValue("cursor", "must be the nextCursor of the previous page")
	}
	return
}

// itemsDigest is empty for no items, like the digest of a missing cursor.
func itemsDigest(list dto4listus.ListRequest, items []*dbo4listus.ListItemBrief) string {
	if len(items) == 0 {
		return ""
	}
	// The space and the list are part of it, so a cursor does not fit another list.
	parts := []string{string(list.SpaceID), string(list.ListID)}
	for _, item := range items {
		parts = append(parts, item.ID)
	}
	encoded, _ := json.Marshal(parts) // strings can always be encoded
	digest := sha256.Sum256(encoded)
	return base64.RawURLEncoding.EncodeToString(digest[:16])
}
