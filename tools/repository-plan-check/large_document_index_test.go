package plancheck

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// TestLargeDocumentsHaveASectionIndex gives the largest documents a navigable
// index.
//
// The nine documents over 300 KB already carry a status line, so a reader knows
// what they are. What they do not carry is a way to find the part they need:
// MASTER_PLAN.md has 35 sections over 3,028 lines, and the dogfooding workstream
// has 162 over 6,232. Searching for a section number is the only way in, and
// that is the state a reader gives up in.
//
// The check asks for a section index near the top: a heading that says what the
// index is, followed by links to the document's own sections. The expectation is
// that every section is listed, because an index that hides half the document
// is worse than none: a reader trusts it and stops looking.
//
// The documents that fail today are listed in the report below, so the index is
// something a person adds rather than something the check demands of every
// document at once.
func TestLargeDocumentsHaveASectionIndex(t *testing.T) {
	root := repositoryRootFrom("..", "..")
	documents, err := largeDocuments(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(documents) == 0 {
		t.Fatal("no document over the limit was found; the measurement is wrong")
	}
	var missing []string
	var incomplete []string
	for _, doc := range documents {
		if !doc.hasSectionIndex {
			missing = append(missing, doc.rel)
			continue
		}
		if unlisted := doc.unlistedSections(); len(unlisted) > 0 {
			incomplete = append(incomplete, fmt.Sprintf("%s (%s)", doc.rel, strings.Join(unlisted, ", ")))
		}
	}
	sort.Strings(missing)
	sort.Strings(incomplete)
	if len(missing) > 0 {
		t.Errorf("%d 件の大きな文書に節の索引がありません:\n  %s\n"+
			"各文書の冒頭に「## 節の索引」を置き、## 見出しへのリンクを並べてください",
			len(missing), strings.Join(missing, "\n  "))
	}
	if len(incomplete) > 0 {
		t.Errorf("%d 件の大きな文書の索引が節を網羅していません:\n  %s\n"+
			"索引には ## 見出しがすべて並ぶようにし、新しい節を足したら索引にも足してください",
			len(incomplete), strings.Join(incomplete, "\n  "))
	}
}

// A heading like `## #387 final convergence` is an issue-reference label, not a
// section a reader navigates by number: the anchor check reads the section number
// from digits after `## `, and `#387` is not digits, so its fragment cannot be
// verified. It is therefore neither required in the index nor counted as a
// section, which keeps the completeness check and the anchor check from
// contradicting each other.
func TestSectionIndexIgnoresHashPrefixedHeadings(t *testing.T) {
	lines := []string{
		"# a",
		"",
		"## 節の索引",
		"",
		"- [1. 最初](#1-最初)",
		"",
		"## 1. 最初",
		"本文",
		"",
		"## #387 final convergence",
		"図のラベル",
	}
	sections, hasIndex, indexed := readSectionsAndIndex(lines)
	if !hasIndex {
		t.Fatal("the index was not recognised")
	}
	for _, section := range sections {
		if strings.HasPrefix(section, "#") {
			t.Fatalf("a hash-prefixed heading was counted as a section: %q", section)
		}
	}
	doc := largeDocument{sections: sections, hasSectionIndex: hasIndex, indexedSlugs: indexed}
	if unlisted := doc.unlistedSections(); len(unlisted) != 0 {
		t.Fatalf("the hash-prefixed heading was required in the index: %v", unlisted)
	}
}
