package main

import (
	"os"
	"strings"
	"testing"
)

// TestTheCommittedReferenceMatchesTheParserTable keeps the document and the
// parser's table in step: a declaration added to the parser without a regenerated
// document, or a row left behind after a declaration is removed, fails here.
func TestTheCommittedReferenceMatchesTheParserTable(t *testing.T) {
	root := "../.."
	generated, err := generate(root)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	current, err := os.ReadFile(root + "/" + docPath)
	if err != nil {
		t.Fatalf("read the committed reference: %v", err)
	}
	if string(current) != generated {
		t.Fatalf("%s is stale; run `go run ./tools/reference-syntax-reference -out %s`", docPath, docPath)
	}
	for _, word := range []string{"application", "environment", "database", "persist", "validation", "query", "contract"} {
		if !strings.Contains(string(current), "| `"+word+"` |") {
			t.Fatalf("the reference does not name the declaration %q", word)
		}
	}
}
