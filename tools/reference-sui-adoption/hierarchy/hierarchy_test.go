package hierarchy

// A SUI adoption hierarchy document declares islands and the parent/child
// links between them. Validate answers with five diagnostic codes, and
// ProjectInstanceSummary answers with the roots and the links it saw. Nothing
// tested this package, so the codes and the agreement they enforce were held
// only by whatever consumer happened to notice.
//
// The tests pin what the code states:
//
//   - Decode refuses unknown fields, trailing content, and a missing schema
//     version;
//   - each diagnostic code fires for its own defect;
//   - a well-formed document produces no diagnostic at all;
//   - diagnostics are sorted, so the same defects answer the same way;
//   - the summary sorts roots and links, so its answer does not depend on the
//     document's written order.

import (
	"strings"
	"testing"
)

// doc builds a document from the given islands.
func doc(islands ...Island) Document {
	return Document{SchemaVersion: "tei.reference.sui-adoption.hierarchy/v0", Islands: islands}
}

// parent returns a pointer to the given id.
func parent(id string) *string { return &id }

// island builds one island.
func island(id string, parentID *string, children ...string) Island {
	return Island{ID: id, ParentIslandID: parentID, ChildIslandIDs: children}
}

// A well-formed document produces no diagnostic.
func TestValidateAcceptsAWellFormedHierarchy(t *testing.T) {
	got := Validate(doc(
		island("root", nil, "child"),
		island("child", parent("root")),
	))
	if len(got) != 0 {
		t.Fatalf("a well-formed hierarchy produced %d diagnostics: %+v", len(got), got)
	}
}

// "SUI_HIERARCHY_DUPLICATE_ID" — two islands with the same id.
func TestValidateReportsADuplicateIslandID(t *testing.T) {
	got := Validate(doc(
		island("root", nil),
		island("root", nil),
	))
	requireCode(t, got, "SUI_HIERARCHY_DUPLICATE_ID")
}

// "SUI_HIERARCHY_DUPLICATE_CHILD" — the same child listed twice on one island.
func TestValidateReportsADuplicateChild(t *testing.T) {
	got := Validate(doc(island("root", nil, "child", "child"), island("child", parent("root"))))
	requireCode(t, got, "SUI_HIERARCHY_DUPLICATE_CHILD")
}

// "SUI_HIERARCHY_PARENT_MISSING" — a parent that the document does not declare.
func TestValidateReportsAMissingParent(t *testing.T) {
	got := Validate(doc(island("child", parent("nowhere"))))
	requireCode(t, got, "SUI_HIERARCHY_PARENT_MISSING")
}

// "SUI_HIERARCHY_CHILD_MISSING" — a child that the document does not declare.
func TestValidateReportsAMissingChild(t *testing.T) {
	got := Validate(doc(island("root", nil, "nowhere")))
	requireCode(t, got, "SUI_HIERARCHY_CHILD_MISSING")
}

// "SUI_HIERARCHY_PARENT_CHILD_MISMATCH" — the link is stated on one side only,
// or points somewhere else.
//
// This is the rule that keeps the two directions of one relationship in
// agreement: the parent names the child and the child names the parent, or the
// document does not describe one hierarchy.
func TestValidateReportsAParentChildMismatch(t *testing.T) {
	// root names child, but child names another parent.
	got := Validate(doc(
		island("root", nil, "child"),
		island("child", parent("other")),
		island("other", nil),
	))
	requireCode(t, got, "SUI_HIERARCHY_PARENT_CHILD_MISMATCH")
}

// "SUI_HIERARCHY_CYCLE" — following children from a node returns to it.
func TestValidateReportsACycle(t *testing.T) {
	got := Validate(doc(
		island("a", nil, "b"),
		island("b", parent("a"), "a"),
	))
	requireCode(t, got, "SUI_HIERARCHY_CYCLE")
}

// requireCode fails unless the diagnostic list holds the given code.
func requireCode(t *testing.T, diagnostics []Diagnostic, want string) {
	t.Helper()
	for _, d := range diagnostics {
		if d.Code == want {
			return
		}
	}
	t.Fatalf("no %q diagnostic; got %+v", want, diagnostics)
}

// Diagnostics are sorted, so the same defects answer identically whatever order
// the document wrote the islands in.
func TestValidateSortsDiagnostics(t *testing.T) {
	first := Validate(doc(
		island("zzz", nil, "nowhere"),
		island("aaa", parent("missing")),
	))
	second := Validate(doc(
		island("aaa", parent("missing")),
		island("zzz", nil, "nowhere"),
	))
	if len(first) != len(second) {
		t.Fatalf("the same defects produced %d and %d diagnostics", len(first), len(second))
	}
	for i := range first {
		if first[i] != second[i] {
			t.Fatalf("diagnostic %d differed by written order: %+v vs %+v", i, first[i], second[i])
		}
	}
}

// The summary answers with roots (islands with no parent) and the links it saw.
func TestProjectInstanceSummaryNamesRootsAndLinks(t *testing.T) {
	d := doc(
		island("root2", nil, "leaf"),
		island("root1", nil),
		island("leaf", parent("root2")),
	)
	roots, links := ProjectInstanceSummary(d)
	if len(roots) != 2 || roots[0] != "root1" || roots[1] != "root2" {
		t.Fatalf("roots = %v, want [root1 root2] (sorted)", roots)
	}
	if len(links) != 1 || links[0].Child != "leaf" || links[0].Parent != "root2" {
		t.Fatalf("links = %v, want leaf -> root2", links)
	}
}

// Decode refuses a document without a schema version: the version says which
// shape the rest of the document is written in.
func TestDecodeRequiresASchemaVersion(t *testing.T) {
	if _, err := Decode([]byte(`{"islands":[]}`)); err == nil {
		t.Fatal("a document with no schemaVersion was decoded")
	}
}

// Decode refuses unknown fields rather than dropping them silently.
func TestDecodeRefusesAnUnknownField(t *testing.T) {
	raw := `{"schemaVersion":"v0","islands":[],"unexpected":true}`
	if _, err := Decode([]byte(raw)); err == nil {
		t.Fatal("a document with an unknown field was decoded")
	}
}

// Decode refuses trailing content: one document per read.
func TestDecodeRefusesTrailingContent(t *testing.T) {
	if _, err := Decode([]byte(`{"schemaVersion":"v0","islands":[]}{}`)); err == nil {
		t.Fatal("a document with trailing content was decoded")
	}
}

// An island's parent being absent is different from its parent being declared:
// the pointer form keeps those apart, and a root is a nil parent.
func TestAnIslandWithoutAParentIsARoot(t *testing.T) {
	d := doc(island("root", nil, "child"), island("child", parent("root")))
	roots, links := ProjectInstanceSummary(d)
	if len(roots) != 1 || roots[0] != "root" {
		t.Fatalf("roots = %v, want [root]", roots)
	}
	if len(links) != 1 {
		t.Fatalf("links = %v, want one link", links)
	}
}

// A message the code writes names what is wrong, so a reader can act on it.
func TestDiagnosticMessagesNameTheDefect(t *testing.T) {
	got := Validate(doc(island("child", parent("nowhere"))))
	for _, d := range got {
		if d.Code == "SUI_HIERARCHY_PARENT_MISSING" {
			if !strings.Contains(d.Message, "nowhere") {
				t.Fatalf("the message does not name the missing parent: %q", d.Message)
			}
			if d.Island != "child" {
				t.Fatalf("the diagnostic names island %q, want child", d.Island)
			}
			return
		}
	}
	t.Fatalf("no parent-missing diagnostic; got %+v", got)
}
