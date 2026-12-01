package threeelement

import (
	"os"
	"strings"
	"testing"
)

// The public API documentation is what a Go caller reads before using the package.
// UnusedData's doc described what counts as a reach but not a consequence the
// implementation has: a declared CrossReference counts as a reach EVEN WHEN the
// cross-reference projection does not show it (Validate warns as
// DECLARED_CROSS_REF_NOT_PROJECTED, #6472). So a Data element can be absent from
// UnusedData and still be absent from every projection.
//
// These expectations keep that documented and keep it true of the code.

// sourceDoc returns the doc comment block immediately above a declaration.
func sourceDoc(t *testing.T, file, signature string) string {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	lines := strings.Split(string(raw), "\n")

	var index int
	for i, line := range lines {
		if strings.Contains(line, signature) {
			index = i
			break
		}
		if i == len(lines)-1 {
			t.Fatalf("%s: %q not found", file, signature)
		}
	}

	// Collect the contiguous run of comment lines ending just before the declaration.
	var docLines []string
	for i := index - 1; i >= 0; i-- {
		if strings.HasPrefix(lines[i], "//") {
			docLines = append([]string{lines[i]}, docLines...)
			continue
		}
		break
	}
	if len(docLines) == 0 {
		t.Fatalf("%s: %q has no doc comment", file, signature)
	}
	return strings.Join(docLines, "\n")
}

// The UnusedData doc states that an unprojected declaration still counts as a reach.
func TestUnusedDataDocStatesTheProjectionGap(t *testing.T) {
	doc := sourceDoc(t, "model.go", "func (m ThreeElementModel) UnusedData() []string")

	for _, need := range []string{
		"DECLARED_CROSS_REF_NOT_PROJECTED",
		"#6472",
		"absent from every projection",
	} {
		if !strings.Contains(doc, need) {
			t.Errorf("the UnusedData doc does not mention %q", need)
		}
	}
}

// And the behaviour the doc describes: a declared CrossReference whose edge no
// projection shows still suppresses the element from UnusedData.
func TestUnusedDataCountsAnUnprojectedDeclaredReference(t *testing.T) {
	model := NewThreeElementModel("probe", "Probe")
	model.DataElements = []DataElement{{ID: "only", Name: "Only"}}
	model.CrossReferences = []CrossReference{{
		ID: "unprojected", Kind: "data-to-data",
		FromKind: "data", FromID: "only", ToKind: "data", ToID: "only",
	}}

	report := ValidateModel(model)
	for _, unused := range report.UnusedData {
		if unused == "only" {
			t.Fatalf("UnusedData reported %q as unused despite the declared reference", unused)
		}
	}
	// The same model warns that the projection does not show the declaration, which
	// is why the two statements differ.
	found := false
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code == "DECLARED_CROSS_REF_NOT_PROJECTED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("Validate did not warn about the unprojected declaration")
	}
}
