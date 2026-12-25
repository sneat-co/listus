package facade4listus

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/dal-go/record"
	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/listus/backend/dbo4listus"
	"github.com/sneat-co/sneat-core-modules/spaceus/receipts4spaceus"
	"github.com/sneat-co/sneat-go-core/facade"
)

// repeatableChange identifies a change. The content is the request as received,
// but without its requestID, whose letter case may differ between two attempts.
//
// It is encoded here, before the transaction, so that nothing that a worker does
// to the request in one attempt makes the next attempt look like another change.
func repeatableChange(tool, requestID string, content any) receipts4spaceus.Change {
	change := receipts4spaceus.Change{ExtID: const4listus.ExtensionID, Tool: tool, RequestID: requestID, Content: content}
	if requestID != "" {
		if encoded, err := json.Marshal(content); err == nil { // else receipts4spaceus.Begin reports it
			change.Content = json.RawMessage(encoded)
		}
	}
	return change
}

// repeatableError tells a client that repeats its requests that a list does not
// exist. Otherwise it would take the answer for an outage and try again. Older
// clients get the same error as before.
func repeatableError(requestID string, err error) error {
	if requestID != "" && record.IsNotFound(err) {
		return fmt.Errorf("%w: %w", facade.ErrNotFound, err)
	}
	return err
}

// itemsByIDs returns the items that are on the list, in the order of the IDs.
func itemsByIDs(items []*dbo4listus.ListItemBrief, ids []string) []*dbo4listus.ListItemBrief {
	found := make([]*dbo4listus.ListItemBrief, 0, len(ids))
	for _, id := range ids {
		if i := slices.IndexFunc(items, func(item *dbo4listus.ListItemBrief) bool { return item.ID == id }); i >= 0 {
			found = append(found, items[i])
		}
	}
	return found
}
