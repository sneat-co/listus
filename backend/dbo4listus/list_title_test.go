package dbo4listus

import "testing"

func TestListTitle(t *testing.T) {
	for _, tt := range []struct {
		id     ListKey
		stored []string
		want   string
	}{
		{BuyGroceriesListID, nil, "Groceries"},
		{BuyGroceriesListID, []string{BuyGroceriesListID, " "}, "Groceries"}, // stored when the first item was added
		{DoTasksListID, []string{"", "Our tasks"}, "Our tasks"},
		{"do!x7", []string{"Party", "Old name"}, "Party"},
		{"do!x7", nil, "X7"},
		{"do!échecs", nil, "Échecs"},
	} {
		if got := ListTitle(tt.id, tt.stored...); got != tt.want {
			t.Errorf("ListTitle(%q, %q) = %q, want %q", tt.id, tt.stored, got, tt.want)
		}
	}
	for _, id := range StandardListIDs() {
		if !IsStandardList(id) || id.Validate() != nil {
			t.Errorf("%s is not a standard list", id)
		}
	}
}

func TestListEmoji(t *testing.T) {
	if got := ListEmoji(ListTypeToBuy, "", "🧀", "🛒"); got != "🧀" {
		t.Errorf("got %q", got)
	}
	for listType, want := range map[ListType]string{
		ListTypeToBuy: "🛒", ListTypeToDo: "✅", ListTypeToWatch: "📽️", ListTypeToRead: "📚",
		ListTypeCook: "🍳", ListTypeRecipes: "🍳", ListTypeRsvp: "💌", ListTypeGeneral: "📋", ListTypeOther: "📋",
	} {
		if got := ListEmoji(listType, ""); got != want {
			t.Errorf("%s: got %q, want %q", listType, got, want)
		}
	}
}
