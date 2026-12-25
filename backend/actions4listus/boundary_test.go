package actions4listus

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// allowedImports is every non-standard-library package this catalog may use.
var allowedImports = map[string]struct{}{
	"github.com/sneat-co/listus/backend/botapi":                   {},
	"github.com/sneat-co/listus/backend/const4listus":             {},
	"github.com/sneat-co/sneat-ext-contracts/listus/convo4listus": {},
	"github.com/sneat-co/sneat-go-core/convo/convomodel":          {},
	"github.com/sneat-co/sneat-go-core/convo/convoruntime":        {},
	"github.com/sneat-co/sneat-go-core/convospec":                 {},
	"github.com/strongo/random":                                   {},
}

// TestCatalogImportBoundary keeps the conversation catalog controller code
// only: it reaches the extension through the value-only botapi package.
// Storage (DALgo, dal4*, dbo4*), facades and bot transports must not appear.
// Only direct imports of non-test files are checked; test files may seed an
// in-memory DB.
func TestCatalogImportBoundary(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		checked++
		parsed, err := parser.ParseFile(token.NewFileSet(), file, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, spec := range parsed.Imports {
			path, err := strconv.Unquote(spec.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(path, ".") {
				continue // standard library
			}
			if _, ok := allowedImports[path]; !ok {
				t.Errorf("%s imports %q, which is outside the catalog's boundary", file, path)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no source files were checked")
	}
}
