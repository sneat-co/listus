// Package actions4listus contributes Listus conversational actions through
// the published value-only bot API.
package actions4listus

import (
	"context"
	"fmt"
	"strings"

	"github.com/sneat-co/listus/backend/botapi"
	"github.com/sneat-co/listus/backend/const4listus"
	"github.com/sneat-co/sneat-ext-contracts/listus/convo4listus"
	"github.com/sneat-co/sneat-go-core/convo/convomodel"
	"github.com/sneat-co/sneat-go-core/convo/convoruntime"
	"github.com/sneat-co/sneat-go-core/convospec"
	"github.com/strongo/random"
)

const CatalogID = convo4listus.CatalogID

// Catalog binds the Listus capability that the extension declares in its own
// contract lib to handlers in this host. The declaration — actions, hints,
// triggers and deterministic rules — is authoritative: Bind fails at
// construction if this host binds a handler the extension does not declare, or
// leaves a declared action unbound.
func Catalog() convoruntime.Catalog {
	catalog := convoruntime.MustBind(convo4listus.Declaration(), map[string]convoruntime.Handler{
		"lists.add_items":    {Execute: executeAddItems},
		"lists.set_done":     {Execute: executeSetDone},
		"lists.remove_items": {Resolve: resolveRemoveItems, Execute: executeRemoveItems},
		"lists.remove_done":  {Resolve: resolveRemoveDone, Execute: executeRemoveDone},
		"lists.remove_all":   {Resolve: resolveRemoveAll, Execute: executeRemoveAll},
		"lists.view":         {Execute: executeView},
	})
	catalog = catalog.MustWithRules(convo4listus.Rules(), convo4listus.RuleFuncs())
	return catalog.WithScopedRules(convo4listus.ScopedRuleFuncs()...)
}

// Action definitions used by this package, resolved from the declaration the
// contract lib publishes so the host never keeps a second copy that could drift
// from it. Only the two the code actually references are held: Bind already
// validates every declared action against this host's handlers at construction,
// so a var per action would add no guard the registry does not already give.
var (
	removeDoneDef = declaredAction("lists.remove_done")
	removeAllDef  = declaredAction("lists.remove_all")
)

func declaredAction(id string) convospec.ActionDef {
	def, ok := convo4listus.Declaration().Action(id)
	if !ok {
		panic("Listus declaration is missing action " + id)
	}
	return def
}

// formatQuantity renders an amount for a reply: "2 L", "3", "2 pcs".
func formatQuantity(quantity float64, unit string) string {
	var text string
	if quantity == float64(int(quantity)) {
		text = fmt.Sprintf("%d", int(quantity))
	} else {
		text = strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.2f", quantity), "0"), ".")
	}
	if unit != "" {
		return text + " " + unit
	}
	return text
}

func listRef(spaceID string, args map[string]any) botapi.ListRef {
	listID, _ := args["listID"].(string)
	if listID == "" {
		listID = botapi.GroceriesListID
	}
	return botapi.ListRef{Space: botapi.SpaceRef{ID: spaceID}, ID: listID}
}

func listTitle(listID string) string {
	switch listID {
	case botapi.GroceriesListID:
		return "Groceries"
	case botapi.TasksListID:
		return "Tasks"
	case botapi.MoviesListID:
		return "Movies to watch"
	case botapi.BooksListID:
		return "Books to read"
	default:
		return listID
	}
}

func executeAddItems(ctx context.Context, userID, spaceID string, args map[string]any) (result convomodel.ActionResult, err error) {
	ref := listRef(spaceID, args)
	items := args["items"].([]string)
	quantity, _ := args["quantity"].(float64)
	unit, _ := args["unit"].(string)
	// A quantity describes ONE item. Silently spreading it across several would
	// claim the user asked for 2 L of bread as well as of milk, so refuse and
	// let them say it again — the catalog's hints tell the model to emit one
	// call per quantified item.
	if (quantity != 0 || unit != "") && len(items) != 1 {
		return result, convoruntime.ClarificationError{
			Question: fmt.Sprintf("Which one is %s of — %s?", formatQuantity(quantity, unit), strings.Join(items, ", ")),
		}
	}
	request := botapi.CreateListItemsRequest{List: ref, Items: make([]botapi.ListItemInput, 0, len(items))}
	for _, title := range items {
		item := botapi.ListItemInput{ID: random.ID(9), Title: title}
		if len(items) == 1 {
			item.Quantity, item.Unit = quantity, unit
		}
		request.Items = append(request.Items, item)
	}
	response, err := botapi.CreateListItems(ctx, userID, request)
	if err != nil {
		return result, err
	}
	created := make([]string, 0, len(response.Items))
	for _, item := range response.Items {
		title := item.Title
		if item.Quantity != 0 || item.Unit != "" {
			title += " (" + formatQuantity(item.Quantity, item.Unit) + ")"
		}
		created = append(created, title)
	}
	result.Summary = fmt.Sprintf("Added to %s: %s.", listTitle(ref.ID), strings.Join(created, ", "))
	result.Data = response.Items
	return result, nil
}

func resolveItemIDs(ctx context.Context, userID string, ref botapi.ListRef, titles []string) (ids, matched []string, err error) {
	list, err := botapi.GetList(ctx, userID, ref)
	if err != nil {
		if botapi.IsNotFound(err) {
			return nil, nil, convoruntime.ClarificationError{Question: fmt.Sprintf("The %s list is empty.", listTitle(ref.ID))}
		}
		return nil, nil, err
	}
	for _, title := range titles {
		found := false
		for _, item := range list.Items {
			if strings.EqualFold(item.Title, title) {
				ids, matched, found = append(ids, item.ID), append(matched, item.Title), true
				break
			}
		}
		if !found {
			return nil, nil, convoruntime.ClarificationError{Question: fmt.Sprintf("I could not find %q on the %s list.", title, listTitle(ref.ID))}
		}
	}
	return ids, matched, nil
}

func executeSetDone(ctx context.Context, userID, spaceID string, args map[string]any) (result convomodel.ActionResult, err error) {
	ref := listRef(spaceID, args)
	ids, matched, err := resolveItemIDs(ctx, userID, ref, args["itemTitles"].([]string))
	if err != nil {
		return result, err
	}
	isDone := true
	if value, ok := args["isDone"].(bool); ok {
		isDone = value
	}
	if _, err = botapi.SetListItemsDone(ctx, userID, botapi.SetListItemsDoneRequest{ListItemsRequest: botapi.ListItemsRequest{List: ref, ItemIDs: ids}, IsDone: isDone}); err != nil {
		return result, err
	}
	state := "done"
	if !isDone {
		state = "not done"
	}
	result.Summary = fmt.Sprintf("Marked as %s: %s.", state, strings.Join(matched, ", "))
	return result, nil
}

func resolveRemoveItems(ctx context.Context, userID, spaceID string, args map[string]any) (map[string]any, string, error) {
	ref := listRef(spaceID, args)
	ids, matched, err := resolveItemIDs(ctx, userID, ref, args["itemTitles"].([]string))
	if err != nil {
		return nil, "", err
	}
	resolved := map[string]any{"listID": ref.ID, "itemTitles": matched, "itemIDs": ids}
	return resolved, fmt.Sprintf("Remove %s from the %s list?", strings.Join(matched, ", "), listTitle(ref.ID)), nil
}

func executeRemoveItems(ctx context.Context, userID, spaceID string, args map[string]any) (result convomodel.ActionResult, err error) {
	ref := listRef(spaceID, args)
	ids, ok := args["itemIDs"].([]string)
	if !ok {
		var matched []string
		if ids, matched, err = resolveItemIDs(ctx, userID, ref, args["itemTitles"].([]string)); err != nil {
			return result, err
		}
		args["itemTitles"] = matched
	}
	deleted, err := botapi.DeleteListItems(ctx, userID, botapi.ListItemsRequest{List: ref, ItemIDs: ids})
	if err != nil {
		return result, err
	}
	titles := make([]string, 0, len(deleted.Items))
	for _, item := range deleted.Items {
		titles = append(titles, item.Title)
	}
	result.Summary = fmt.Sprintf("Removed from %s: %s.", listTitle(ref.ID), strings.Join(titles, ", "))
	return result, nil
}

func resolveRemoveDone(ctx context.Context, userID, spaceID string, args map[string]any) (map[string]any, string, error) {
	ref := listRef(spaceID, args)
	ids, titles, err := resolveListItems(ctx, userID, ref, func(item botapi.ListItemView) bool {
		return item.Status == string(const4listus.ListItemStatusDone)
	})
	if err != nil {
		return nil, "", err
	}
	if len(ids) == 0 {
		return nil, "", convoruntime.ClarificationError{Question: fmt.Sprintf("The %s list has no done items.", listTitle(ref.ID))}
	}
	resolved := map[string]any{"listID": ref.ID, "itemTitles": titles, "itemIDs": ids}
	return resolved, fmt.Sprintf("Remove done items from the %s list: %s?", listTitle(ref.ID), strings.Join(titles, ", ")), nil
}

func executeRemoveDone(ctx context.Context, userID, spaceID string, args map[string]any) (convomodel.ActionResult, error) {
	return executeResolvedRemoval(ctx, userID, spaceID, args, "Removed done items from")
}

func resolveRemoveAll(ctx context.Context, userID, spaceID string, args map[string]any) (map[string]any, string, error) {
	ref := listRef(spaceID, args)
	ids, titles, err := resolveListItems(ctx, userID, ref, func(botapi.ListItemView) bool { return true })
	if err != nil {
		return nil, "", err
	}
	if len(ids) == 0 {
		return nil, "", convoruntime.ClarificationError{Question: fmt.Sprintf("The %s list is empty.", listTitle(ref.ID))}
	}
	resolved := map[string]any{"listID": ref.ID, "itemTitles": titles, "itemIDs": ids}
	return resolved, fmt.Sprintf("Remove all %d items from the %s list?", len(ids), listTitle(ref.ID)), nil
}

func executeRemoveAll(ctx context.Context, userID, spaceID string, args map[string]any) (convomodel.ActionResult, error) {
	return executeResolvedRemoval(ctx, userID, spaceID, args, "Removed all items from")
}

func resolveListItems(
	ctx context.Context,
	userID string,
	ref botapi.ListRef,
	include func(botapi.ListItemView) bool,
) (ids, titles []string, err error) {
	list, err := botapi.GetList(ctx, userID, ref)
	if err != nil {
		if botapi.IsNotFound(err) {
			return nil, nil, nil
		}
		return nil, nil, err
	}
	for _, item := range list.Items {
		if include(item) {
			ids = append(ids, item.ID)
			titles = append(titles, item.Title)
		}
	}
	return ids, titles, nil
}

func executeResolvedRemoval(
	ctx context.Context,
	userID, spaceID string,
	args map[string]any,
	summaryPrefix string,
) (result convomodel.ActionResult, err error) {
	ref := listRef(spaceID, args)
	ids, ok := args["itemIDs"].([]string)
	if !ok || len(ids) == 0 {
		return result, fmt.Errorf("confirmed removal has no resolved items")
	}
	deleted, err := botapi.DeleteListItems(ctx, userID, botapi.ListItemsRequest{List: ref, ItemIDs: ids})
	if err != nil {
		return result, err
	}
	titles := make([]string, 0, len(deleted.Items))
	for _, item := range deleted.Items {
		titles = append(titles, item.Title)
	}
	result.Summary = fmt.Sprintf("%s %s: %s.", summaryPrefix, listTitle(ref.ID), strings.Join(titles, ", "))
	result.Data = deleted.Items
	return result, nil
}

func executeView(ctx context.Context, userID, spaceID string, args map[string]any) (result convomodel.ActionResult, err error) {
	ref := listRef(spaceID, args)
	list, err := botapi.GetList(ctx, userID, ref)
	if err != nil {
		if botapi.IsNotFound(err) {
			result.Summary = fmt.Sprintf("The %s list is empty.", listTitle(ref.ID))
			return result, nil
		}
		return result, err
	}
	if len(list.Items) == 0 {
		result.Summary = fmt.Sprintf("The %s list is empty.", listTitle(ref.ID))
		return result, nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "%s:", listTitle(ref.ID))
	for _, item := range list.Items {
		mark := "•"
		if item.Status == "done" {
			mark = "✓"
		}
		fmt.Fprintf(&b, "\n%s %s", mark, item.Title)
	}
	result.Summary, result.Data = b.String(), list.Items
	return result, nil
}
