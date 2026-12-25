package actions4listus

import (
	"testing"

	"github.com/sneat-co/listus/backend/botapi"
)

func TestCatalogSpecAndValueHelpers(t *testing.T) {
	catalog := Catalog()
	if err := catalog.Validate(); err != nil {
		t.Fatalf("Catalog().Validate(): %v", err)
	}
	if catalog.ID != CatalogID || len(catalog.Actions) != 6 {
		t.Fatalf("unexpected catalog: %#v", catalog)
	}
	ref := listRef("space-1", map[string]any{})
	if ref.Space.ID != "space-1" || ref.ID != botapi.GroceriesListID {
		t.Fatalf("unexpected default ref: %#v", ref)
	}
	if got := listTitle(botapi.MoviesListID); got != "Movies to watch" {
		t.Fatalf("listTitle() = %q", got)
	}
	if got := listTitle("custom!items"); got != "custom!items" {
		t.Fatalf("custom list title = %q", got)
	}
}

func TestDeclaredActionPanic(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatal("expected panic on missing action")
		}
	}()
	declaredAction("nonexistent.action")
}

func TestFormatQuantityNoUnit(t *testing.T) {
	if got := formatQuantity(2.5, ""); got != "2.5" {
		t.Fatalf("formatQuantity(2.5, \"\") = %q, want 2.5", got)
	}
	if got := formatQuantity(3.0, ""); got != "3" {
		t.Fatalf("formatQuantity(3.0, \"\") = %q, want 3", got)
	}
}

func TestListTitles(t *testing.T) {
	if got := listTitle(botapi.TasksListID); got != "Tasks" {
		t.Fatalf("listTitle(Tasks) = %q", got)
	}
	if got := listTitle(botapi.BooksListID); got != "Books to read" {
		t.Fatalf("listTitle(Books) = %q", got)
	}
}
