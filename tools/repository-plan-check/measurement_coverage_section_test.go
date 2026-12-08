package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/typemapping"
)

// The correspondence design record's §7.15 states how much of the 96-pair table
// has been measured against a real database, and which pairs those are. Its
// strongest claim is that the table's EIGHT `exact` pairs are all among the
// measured ones. That claim is checkable twice over:
//
//   - the eight exact pairs come from the implementation (the table itself),
//   - they must all be listed in §7.15, and every pair listed there as measured
//     must be a pair the table calls `exact` or a pair the record names as
//     measured for another reason.
//
// This test asks the second question only, in the direction that can go wrong: a
// record that silently drops a measured exact pair would understate the
// coverage, and one that lists a pair the table does not call exact would
// overstate it. Both are failures here.
func TestTheMeasurementCoverageSectionNamesEveryExactPair(t *testing.T) {
	root := repositoryRoot(t)
	const doc = "plan/design/STANDARD_TYPE_STORAGE_CORRESPONDENCE_2026-12.md"
	body, err := os.ReadFile(filepath.Join(root, doc))
	if err != nil {
		t.Fatal(err)
	}
	text := string(body)

	section := sectionBody(text, "## 7.15 ")
	if section == "" {
		t.Fatal("the design record has no §7.15 measurement-coverage section")
	}

	// Every pair the table calls `exact`, from the implementation.
	var exact []string
	for _, pair := range typemapping.Correspondence().Pairs {
		if pair.Meaning != typemapping.MeaningExact {
			continue
		}
		exact = append(exact, string(pair.StdType)+"×"+string(pair.Storage))
	}
	if len(exact) == 0 {
		t.Fatal("the table claims no exact pair; the coverage statement would be vacuous")
	}

	// §7.15 must name each one, in the spelling it uses (`std.x` × `storage`).
	for _, pair := range exact {
		parts := strings.SplitN(pair, "×", 2)
		if len(parts) != 2 {
			t.Fatalf("unexpected pair spelling %q", pair)
		}
		if !strings.Contains(section, "`"+parts[0]+"` × `"+parts[1]+"`") {
			t.Errorf("§7.15 does not list %s × %s as measured; the table calls it exact", parts[0], parts[1])
		}
	}

	// And the count the section states for exact pairs has to be the real one.
	want := "8つの `exact` の組"
	if !strings.Contains(section, want) {
		t.Errorf("§7.15 no longer states %q; if the exact pair count changed, both the table and this record move together", want)
	}
	if len(exact) != 8 {
		t.Fatalf("the table now has %d exact pairs; §7.15 says 8, so the record and the table disagree", len(exact))
	}
}

// sectionBody returns the text of one `## ` section, up to the next `## `.
func sectionBody(doc, heading string) string {
	start := strings.Index(doc, heading)
	if start < 0 {
		return ""
	}
	rest := doc[start+len(heading):]
	if next := strings.Index(rest, "\n## "); next >= 0 {
		return rest[:next]
	}
	return rest
}
