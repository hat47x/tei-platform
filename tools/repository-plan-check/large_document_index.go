package plancheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// largeDocument is one document over the size limit and what the check knows
// about its navigability.
type largeDocument struct {
	rel             string
	sizeKB          int
	lines           int
	sections        []string
	hasSectionIndex bool
	indexedSlugs    map[string]bool
}

// unlistedSections returns the section labels the index does not list.
//
// A section counts as listed when the index carries a link whose fragment is
// the section's slug. The comparison is on the fragment, not on the label text:
// the label may carry formatting the slug drops.
func (d largeDocument) unlistedSections() []string {
	var unlisted []string
	for _, section := range d.sections {
		if !d.indexedSlugs[githubSlug(section)] {
			unlisted = append(unlisted, section)
		}
	}
	return unlisted
}

// sectionIndexThreshold is the number of top-level sections above which a
// document needs an index even when it is under the size limit. A document with
// fifteen parts is one a reader navigates rather than reads through, whatever its
// byte count. It was 30 for the first step and was lowered after the documents
// between 15 and 29 were measured: 123 of them had no index.
const sectionIndexThreshold = 15

// largeDocuments measures every tracked Markdown document over the limit and
// reads whether it carries a section index.
func largeDocuments(root string) ([]largeDocument, error) {
	var documents []largeDocument
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if entry.IsDir() {
			rel, _ := filepath.Rel(root, path)
			slash := filepath.ToSlash(rel)
			if entry.Name() == ".git" || entry.Name() == "node_modules" || slash == ".local" ||
				slash == "testdata" || strings.HasSuffix(slash, "/testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		sizeKB := int(info.Size() / 1024)
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := strings.Split(string(raw), "\n")
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		doc := largeDocument{
			rel:    filepath.ToSlash(rel),
			sizeKB: sizeKB,
			lines:  len(lines),
		}
		doc.sections, doc.hasSectionIndex, doc.indexedSlugs = readSectionsAndIndex(lines)
		if sizeKB <= largeDocumentLimitKB && len(doc.sections) < sectionIndexThreshold {
			return nil
		}
		documents = append(documents, doc)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(documents, func(i, j int) bool { return documents[i].sizeKB > documents[j].sizeKB })
	return documents, nil
}

// readSectionsAndIndex returns the document's top-level section labels, whether
// it carries a section index, and the fragments that index links to.
//
// The index is recognised by a heading whose text says it is one (節の索引,
// 目次, 節一覧) followed by links to the document's own sections. Requiring the
// links is what distinguishes an index from a sentence that happens to use the
// word.
//
// The links are read by structure, not by a regular expression over the label:
// a label may contain backticks (a command in the section title), and a regex
// that requires the label to be free of them silently skips that entry.
func readSectionsAndIndex(lines []string) ([]string, bool, map[string]bool) {
	var sections []string
	indexHeading := -1
	inFence := false
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") {
			inFence = !inFence
			continue
		}
		if inFence {
			continue
		}
		if !strings.HasPrefix(trimmed, "## ") {
			continue
		}
		text := strings.TrimSpace(strings.TrimPrefix(trimmed, "## "))
		if indexHeading < 0 && isIndexHeading(text) {
			indexHeading = i
			continue
		}
		// A heading like `## #387 final convergence` is an issue-reference label,
		// not a section a reader navigates by number. Its fragment cannot be
		// verified by the anchor check (the number is read from digits after
		// `## `, and `#387` is not digits), so it is not a section here and the
		// generated index does not list it.
		if strings.HasPrefix(text, "#") {
			continue
		}
		sections = append(sections, text)
	}
	indexed := map[string]bool{}
	if indexHeading < 0 {
		return sections, false, indexed
	}
	// The index must link to the sections it claims to list.
	for _, line := range lines[indexHeading+1:] {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "## ") {
			break
		}
		if !strings.HasPrefix(trimmed, "- ") {
			continue
		}
		marker := "](#"
		position := strings.Index(trimmed, marker)
		if position < 0 {
			continue
		}
		target := trimmed[position+len(marker):]
		if !strings.HasSuffix(target, ")") {
			continue
		}
		indexed[strings.TrimSuffix(target, ")")] = true
	}
	return sections, len(indexed) > 0, indexed
}

// githubSlug is the fragment GitHub derives from a heading: lowercase, with
// everything that is not a letter, digit, space, hyphen or underscore dropped
// and spaces turned into hyphens. The check uses it to compare a section's
// fragment with the one the index links to.
func githubSlug(text string) string {
	text = codeSpanPattern.ReplaceAllString(text, "$1")
	text = markdownLinkPattern.ReplaceAllString(text, "$1")
	text = strings.ToLower(text)
	var kept []rune
	for _, r := range text {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r), r == '_', r == '-':
			kept = append(kept, r)
		case unicode.IsSpace(r):
			kept = append(kept, '-')
		}
	}
	return strings.Trim(string(kept), "-")
}

func isIndexHeading(text string) bool {
	for _, word := range []string{"節の索引", "目次", "節一覧", "この文書の構成", "節の一覧"} {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}
