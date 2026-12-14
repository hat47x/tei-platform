package plancheck

import (
	"strings"
	"testing"
)

// The negative controls: without them the check above could pass by never
// looking, or by looking at the wrong thing.

// A document whose index omits a section must be reported. An index that hides
// part of the document is worse than none: a reader trusts it and stops looking.
func TestSectionIndexReportsAnUnlistedSection(t *testing.T) {
	lines := []string{
		"# 文書",
		"",
		"## 節の索引",
		"",
		"- [1. 最初](#1-最初)",
		"",
		"## 1. 最初",
		"本文",
		"",
		"## 2. 次の節",
		"本文",
	}
	sections, hasIndex, indexed := readSectionsAndIndex(lines)
	if !hasIndex {
		t.Fatal("the index was not recognised")
	}
	if len(sections) != 2 {
		t.Fatalf("sections = %v, want the two real sections", sections)
	}
	doc := largeDocument{sections: sections, hasSectionIndex: hasIndex, indexedSlugs: indexed}
	unlisted := doc.unlistedSections()
	if len(unlisted) != 1 || !strings.Contains(unlisted[0], "次の節") {
		t.Fatalf("unlisted = %v, want the second section", unlisted)
	}
}

// A document with no index at all is not an index with an unlisted section.
func TestSectionIndexReportsAMissingIndex(t *testing.T) {
	lines := []string{
		"# 文書",
		"",
		"## 1. 最初",
		"本文",
	}
	sections, hasIndex, indexed := readSectionsAndIndex(lines)
	if hasIndex {
		t.Fatal("a document without an index was reported as having one")
	}
	if len(sections) != 1 {
		t.Fatalf("sections = %v, want one", sections)
	}
	if len(indexed) != 0 {
		t.Fatalf("indexed = %v, want none", indexed)
	}
}

// A heading inside a fenced code block is quoted text, not a section, so it is
// neither listed nor required in the index.
func TestSectionIndexIgnoresHeadingsInsideCodeFences(t *testing.T) {
	lines := []string{
		"# 文書",
		"",
		"## 節の索引",
		"",
		"- [1. 最初](#1-最初)",
		"",
		"## 1. 最初",
		"```markdown",
		"## 99. 引用された見出し",
		"```",
	}
	sections, hasIndex, indexed := readSectionsAndIndex(lines)
	if !hasIndex {
		t.Fatal("the index was not recognised")
	}
	if len(sections) != 1 {
		t.Fatalf("sections = %v, want only the real section", sections)
	}
	doc := largeDocument{sections: sections, hasSectionIndex: hasIndex, indexedSlugs: indexed}
	if unlisted := doc.unlistedSections(); len(unlisted) != 0 {
		t.Fatalf("unlisted = %v, want none", unlisted)
	}
}

// A label that carries backticks (a command in the section title) must still be
// linked and still count as listed. Reading the label with a regular expression
// that rejects brackets silently skipped such an entry once.
func TestSectionIndexReadsALabelThatCarriesBackticks(t *testing.T) {
	lines := []string{
		"# 文書",
		"",
		"## 節の索引",
		"",
		"- [1. `validate -json` が失敗する](#1-validate--json-が失敗する)",
		"",
		"## 1. `validate -json` が失敗する",
		"本文",
	}
	sections, hasIndex, indexed := readSectionsAndIndex(lines)
	if !hasIndex {
		t.Fatal("the index was not recognised")
	}
	if len(sections) != 1 {
		t.Fatalf("sections = %v, want one", sections)
	}
	doc := largeDocument{sections: sections, hasSectionIndex: hasIndex, indexedSlugs: indexed}
	if unlisted := doc.unlistedSections(); len(unlisted) != 0 {
		t.Fatalf("unlisted = %v, want none", unlisted)
	}
}
