package dbo4listus

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// StandardListIDs are the lists that every space has, in the order in which
// they are shown. Adding the first item creates the record of such a list.
func StandardListIDs() []ListKey {
	return []ListKey{BuyGroceriesListID, DoTasksListID, WatchMoviesListID, ReadBooksListID}
}

// ListTitle returns the title that people see: the first stored title, or else
// the short ID with a capital letter, as in the app (base-list-page.ts), so
// that `buy!groceries` is "Groceries".
//
// A list that was created by adding its first item has its ID stored as its
// title. That is not a title.
func ListTitle(id ListKey, stored ...string) string {
	for _, title := range stored {
		if title = strings.TrimSpace(title); title != "" && title != string(id) {
			return title
		}
	}
	shortID := id.ListSubID()
	first, size := utf8.DecodeRuneInString(shortID)
	return string(unicode.ToUpper(first)) + shortID[size:]
}

// ListEmoji returns the first stored emoji, or else the emoji of the list type,
// as in the app (built-in-lists.ts).
func ListEmoji(listType ListType, stored ...string) string {
	for _, emoji := range stored {
		if emoji != "" {
			return emoji
		}
	}
	switch listType {
	case ListTypeToBuy:
		return "🛒"
	case ListTypeToDo:
		return "✅"
	case ListTypeToWatch:
		return "📽️"
	case ListTypeToRead:
		return "📚"
	case ListTypeCook, ListTypeRecipes:
		return "🍳"
	case ListTypeRsvp:
		return "💌"
	default:
		return "📋"
	}
}
