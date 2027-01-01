// This file extends the code-span path check in entrypathrefs.go to the design
// corpus, for one narrow class: a Go source path written in backticks.
//
// The entry-document check covers the documents a reader starts from. A design
// document is not one of those, and it cites Go files constantly
// (`internal/hook/reads.go`, `saveunit/postgres.go`). Those citations go stale
// silently: the code moves, the file is renamed or deleted, and the document
// keeps telling the next reader to look in a place that is not there.
//
// The class is kept narrow on purpose. Only a code span that ends in `.go` is
// checked, and only a path that names a repository directory prefix (internal/,
// cmd/, tools/) is treated as a source path at all. A table name, a DSL
// identifier, or a SQL column written in backticks is prose, not a citation, and
// this check must not report it. A check that reports prose teaches its readers
// to ignore it.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// designCorpusGlobs are the design documents whose Go source citations are
// checked. They are the corpus a later reader trusts when deciding what the
// implementation does.
var designCorpusGlobs = []string{
	"plan/design/*.md",
	"docs/*.md",
}

// goSourceCitationPrefixes are the directory prefixes that make a `.go` code
// span a citation of a source file. A `.go` span without one of these is
// usually an example filename in prose.
var goSourceCitationPrefixes = []string{"internal/", "cmd/", "tools/"}

// staleCitationNoteMarker closes the dated acknowledgement note. Only the
// complete paths listed immediately before it are acknowledged, not every
// citation in the document.
const staleCitationNoteMarker = "<!-- STALE-CITATION-NOTE-2026-12-07 -->"

// designCorpusGoPathProblems returns one message per Go source path a design
// document cites that does not exist.
//
// A citation resolves against the repository root only. A document inside
// plan/design/ that writes `internal/hook/reads.go` means the repository file; it
// does not mean plan/design/internal/hook/reads.go, so the document-relative
// candidate the entry check also tries is deliberately not used here.
//
// Only an explicitly acknowledged path is exempt. Newly added stale citations
// still fail even in a document carrying a historical note.
func designCorpusGoPathProblems(root string) ([]string, error) {
	var problems []string
	for _, glob := range designCorpusGlobs {
		paths, err := filepath.Glob(filepath.Join(root, glob))
		if err != nil {
			return nil, fmt.Errorf("glob %s: %w", glob, err)
		}
		sort.Strings(paths)
		for _, doc := range paths {
			raw, err := os.ReadFile(doc)
			if err != nil {
				return nil, err
			}
			acknowledged := acknowledgedStaleGoPaths(string(raw))
			rel, err := filepath.Rel(root, doc)
			if err != nil {
				rel = doc
			}
			rel = filepath.ToSlash(rel)
			for _, match := range codeSpanPattern.FindAllStringSubmatch(string(raw), -1) {
				span := match[1]
				if !isGoSourceCitation(span) {
					continue
				}
				for _, expanded := range braceExpansions(span) {
					if acknowledged[expanded] {
						continue
					}
					candidate := filepath.Join(root, filepath.FromSlash(expanded))
					if _, err := os.Stat(candidate); err != nil {
						problems = append(problems, fmt.Sprintf("%s: `%s` は実在しない Go ソースパス", rel, expanded))
					}
				}
			}
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// acknowledgedStaleGoPaths reads the existing note format: a contiguous list
// of quoted, individually named paths followed by the marker. A marker alone,
// a prose mention, or a list elsewhere in the document grants no exception.
func acknowledgedStaleGoPaths(raw string) map[string]bool {
	acknowledged := map[string]bool{}
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) != staleCitationNoteMarker {
			continue
		}
		j := i - 1
		for j >= 0 && strings.TrimSpace(lines[j]) == "" {
			j--
		}
		for ; j >= 0; j-- {
			line := strings.TrimSpace(lines[j])
			prefix := "> - "
			if !strings.HasPrefix(line, prefix) {
				break
			}
			item := strings.TrimPrefix(line, prefix)
			match := codeSpanPattern.FindStringSubmatch(item)
			if len(match) != 2 || match[0] != item || !isGoSourceCitation(match[1]) || strings.ContainsAny(match[1], "{}") {
				break
			}
			acknowledged[match[1]] = true
		}
	}
	return acknowledged
}

// isGoSourceCitation reports whether a code span names a Go source file under
// one of the repository source trees.
//
// A span carrying a glob or a placeholder is not a citation of one file: the
// documents write `cmd/tei/*_pg_test.go` and
// `internal/database/sqlgen/<dialect>/<dialect>.go` to describe a family. Those
// are skipped, because a check that reports a pattern for not being a path
// reports the same wrong thing every run and teaches its readers to ignore it.
//
// Brace expansion is expanded instead of skipped. The documents write
// `internal/hook/{reach,sequence,run}.go` to name three real files at once; each
// expanded path is checked, so a stale name inside a brace still fails.
func isGoSourceCitation(span string) bool {
	if !strings.HasSuffix(span, ".go") {
		return false
	}
	if strings.ContainsAny(span, "*?<>[]") {
		return false
	}
	for _, prefix := range goSourceCitationPrefixes {
		if strings.HasPrefix(span, prefix) {
			return true
		}
	}
	return false
}

// braceExpansions expands one brace group in a code span, so
// `a/{b,c}.go` becomes `a/b.go` and `a/c.go`. A span with no brace returns
// itself. Only the first group is expanded, which covers how the documents use
// them.
func braceExpansions(span string) []string {
	open := strings.Index(span, "{")
	if open < 0 {
		return []string{span}
	}
	closeRel := strings.Index(span[open:], "}")
	if closeRel < 0 {
		return []string{span}
	}
	closeAbs := open + closeRel
	body := span[open+1 : closeAbs]
	parts := strings.Split(body, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		expanded := span[:open] + strings.TrimSpace(part) + span[closeAbs+1:]
		out = append(out, braceExpansions(expanded)...)
	}
	return out
}
