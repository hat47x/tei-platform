package threeelement

import (
	"os"
	"strings"
	"testing"
)

// ModelFingerprint's doc now states which fields it excludes from "model content".
// That sentence is the contract a caller relies on when deciding whether two
// revisions differ, so the doc and the implementation have to be checked together:
// a field added to the cleared set without a doc update (or the reverse) would make
// the doc wrong in a way no other test sees.

// The doc names every field the implementation clears.
func TestModelFingerprintDocListsTheExcludedFields(t *testing.T) {
	doc := sourceDoc(t, "model.go", "func ModelFingerprint(model ThreeElementModel) string")

	for _, need := range []string{
		"ThreeElementModel.ModelFingerprint",
		"ThreeElementModel.Diagnostics",
		"AuthorityLimits",
		"Every other field IS content",
	} {
		if !strings.Contains(doc, need) {
			t.Errorf("the ModelFingerprint doc does not mention %q", need)
		}
	}
}

// The doc's list matches the clears in the function body: every field the doc says
// is excluded is actually cleared, and every cleared assignment is named in the doc.
func TestModelFingerprintDocMatchesTheClearedFields(t *testing.T) {
	raw, err := os.ReadFile("model.go")
	if err != nil {
		t.Fatalf("read model.go: %v", err)
	}
	text := string(raw)

	start := strings.Index(text, "func ModelFingerprint(model ThreeElementModel) string {")
	if start < 0 {
		t.Fatalf("ModelFingerprint not found")
	}
	rest := text[start:]
	end := strings.Index(rest, "\n}\n")
	if end < 0 {
		t.Fatalf("ModelFingerprint body end not found")
	}
	body := rest[:end]

	doc := sourceDoc(t, "model.go", "func ModelFingerprint(model ThreeElementModel) string")

	// Each cleared field must be named in the doc (with or without the type prefix).
	for _, cleared := range []string{"ModelFingerprint", "Diagnostics", "AuthorityLimits"} {
		if !strings.Contains(body, "model."+cleared) {
			t.Errorf("the body does not clear %s, but the doc says it is excluded", cleared)
		}
		if !strings.Contains(doc, cleared) {
			t.Errorf("the body clears %s, but the doc does not name it", cleared)
		}
	}

	// And no other TOP-LEVEL model field is cleared without appearing in the doc.
	// Nested clears (model.DataElements[i].X) belong to the collection the doc
	// already names, so the inspection stops at the outermost field.
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if !strings.HasPrefix(trimmed, "model.") {
			continue
		}
		if !strings.Contains(trimmed, "= nil") && !strings.Contains(trimmed, `= ""`) {
			continue
		}
		remainder := strings.TrimPrefix(trimmed, "model.")
		if strings.Contains(remainder, "[") || strings.Contains(remainder, ".") && !strings.HasPrefix(remainder, "ModelFingerprint") {
			continue // a nested field; its collection is what the doc names
		}
		field := strings.SplitN(remainder, " ", 2)[0]
		field = strings.SplitN(field, "=", 2)[0]
		field = strings.TrimSpace(field)
		if field != "" && !strings.Contains(doc, field) {
			t.Errorf("the body clears model.%s, which the doc does not name", field)
		}
	}
}
