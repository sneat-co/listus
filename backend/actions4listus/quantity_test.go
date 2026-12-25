package actions4listus_test

import (
	"context"
	"testing"

	"github.com/sneat-co/listus/backend/actions4listus"
	"github.com/sneat-co/listus/backend/botapi"
	"github.com/sneat-co/sneat-ext-contracts/listus/convo4listus"
	"github.com/sneat-co/sneat-go-core/convo/convollm/llmmock"
	"github.com/sneat-co/sneat-go-core/convo/convomodel"
	"github.com/sneat-co/sneat-go-core/convo/convoruntime"
	"github.com/sneat-co/sneat-go-core/coretypes"
)

const quantityUserID = "user1"

// newListusRuntime runs the whole loop against an in-memory DB: user text →
// the rules Listus declares → typed action → host handler → botapi → facade.
func newListusRuntime(t *testing.T, spaceID coretypes.SpaceID) (context.Context, *convoruntime.Runtime) {
	t.Helper()
	ctx := setupSpace(t, spaceID, quantityUserID)
	registry, err := convoruntime.NewRegistry(actions4listus.Catalog())
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}
	llm := llmmock.NewClient(
		llmmock.WithCatalogRules(registry.Rules(nil), registry.RuleFuncs(nil)),
		llmmock.WithScopedCatalogRules(registry.ScopedRuleFuncs(nil)),
	)
	runtime, err := convoruntime.NewWithRegistry(llm, registry)
	if err != nil {
		t.Fatalf("NewWithRegistry: %v", err)
	}
	return ctx, runtime
}

func askListus(t *testing.T, ctx context.Context, runtime *convoruntime.Runtime, spaceID coretypes.SpaceID, text string) convomodel.Response {
	t.Helper()
	response, err := runtime.HandleText(ctx, convomodel.Request{
		UserID: quantityUserID, SpaceID: spaceID, Text: text,
	})
	if err != nil {
		t.Fatalf("HandleText(%q): %v", text, err)
	}
	return response
}

func groceries(t *testing.T, ctx context.Context, spaceID coretypes.SpaceID) botapi.ListView {
	t.Helper()
	list, err := botapi.GetList(ctx, quantityUserID, botapi.ListRef{
		Space: botapi.SpaceRef{ID: string(spaceID)}, ID: convo4listus.GroceriesListID,
	})
	if err != nil {
		t.Fatalf("GetList: %v", err)
	}
	return list
}

// The headline pilot case: the amount is stored as DATA and the title stays the
// bare noun, which is what keeps "bought milk" able to find it.
func TestQuantifiedItemIsStoredStructured(t *testing.T) {
	const spaceID = coretypes.SpaceID("spaceqty")
	ctx, runtime := newListusRuntime(t, spaceID)

	if response := askListus(t, ctx, runtime, spaceID, "milk 2 liters"); len(response.Executed) != 1 {
		t.Fatalf("expected one executed action, got %+v", response)
	}

	list := groceries(t, ctx, spaceID)
	if len(list.Items) != 1 {
		t.Fatalf("want one item, got %+v", list.Items)
	}
	item := list.Items[0]
	if item.Title != "milk" {
		t.Errorf("title = %q, want the bare noun %q — the amount must not be in the title", item.Title, "milk")
	}
	if item.Quantity != 2 {
		t.Errorf("quantity = %v, want 2", item.Quantity)
	}
	if item.Unit != "L" {
		t.Errorf("unit = %q, want canonical %q", item.Unit, "L")
	}
}

// Because the title stayed a bare noun, the follow-up turn still matches it.
func TestBoughtStillMatchesQuantifiedItem(t *testing.T) {
	const spaceID = coretypes.SpaceID("spaceqtydone")
	ctx, runtime := newListusRuntime(t, spaceID)

	askListus(t, ctx, runtime, spaceID, "milk 2 liters")
	if response := askListus(t, ctx, runtime, spaceID, "bought milk"); len(response.Executed) != 1 {
		t.Fatalf("expected the item to be marked done, got %+v", response)
	}

	list := groceries(t, ctx, spaceID)
	if len(list.Items) != 1 {
		t.Fatalf("want one item, got %+v", list.Items)
	}
	if item := list.Items[0]; item.Status != "done" {
		t.Errorf("status = %q, want done (quantity %v %s must not have blocked the title match)",
			item.Status, item.Quantity, item.Unit)
	}
}

// A quantity that cannot be attributed to one item must be refused, not spread
// across every item — 2 L of bread is not what anyone asked for.
func TestQuantifiedAddRejectsMultipleItems(t *testing.T) {
	const spaceID = coretypes.SpaceID("spaceqtymulti")
	ctx := setupSpace(t, spaceID, quantityUserID)

	catalog := actions4listus.Catalog()
	var execute convoruntime.NeutralActionFunc
	for _, action := range catalog.Actions {
		if action.Def.ID == "lists.add_items" {
			execute = action.NeutralExecute
		}
	}
	if execute == nil {
		t.Fatal("lists.add_items has no bound handler")
	}

	_, err := execute(ctx, quantityUserID, string(spaceID), map[string]any{
		"items": []string{"milk", "bread"}, "quantity": 2.0, "unit": "L",
	})
	var clarification convoruntime.ClarificationError
	if err == nil {
		t.Fatal("expected a clarification, got success")
	}
	if !asClarification(err, &clarification) {
		t.Fatalf("expected a ClarificationError, got %T: %v", err, err)
	}

	// Nothing may have been written.
	if _, err := botapi.GetList(ctx, quantityUserID, botapi.ListRef{
		Space: botapi.SpaceRef{ID: string(spaceID)}, ID: convo4listus.GroceriesListID,
	}); err == nil {
		t.Error("a refused quantified add must not create the list")
	}
}

func asClarification(err error, target *convoruntime.ClarificationError) bool {
	for err != nil {
		if c, ok := err.(convoruntime.ClarificationError); ok {
			*target = c
			return true
		}
		unwrapper, ok := err.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		err = unwrapper.Unwrap()
	}
	return false
}
