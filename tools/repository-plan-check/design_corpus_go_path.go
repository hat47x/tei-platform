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

// designCorpusGoPathProblems returns one message per Go source path a design
// document cites that does not exist.
//
// A citation resolves against the repository root only. A document inside
// plan/design/ that writes `internal/hook/reads.go` means the repository file; it
// does not mean plan/design/internal/hook/reads.go, so the document-relative
// candidate the entry check also tries is deliberately not used here.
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
				candidate := filepath.Join(root, filepath.FromSlash(span))
				if _, err := os.Stat(candidate); err != nil {
					problems = append(problems, fmt.Sprintf("%s: `%s` は実在しない Go ソースパス", rel, span))
				}
			}
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// isGoSourceCitation reports whether a code span names a Go source file under
// one of the repository source trees.
//
// A span carrying a glob or a placeholder is not a citation of one file: the
// documents write `cmd/tei/*_pg_test.go` and
// `internal/database/sqlgen/<dialect>/<dialect>.go` to describe a family. Those
// are skipped, because a check that reports a pattern for not being a path
// reports the same wrong thing every run and teaches its readers to ignore it.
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
