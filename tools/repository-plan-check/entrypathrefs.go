// This file checks that the paths the entry documents name in code spans point
// at something that exists.
//
// Two kinds of links send a reader somewhere: an inline markdown link (checked
// by readmeindexlinks.go for directory READMEs, and by plancheck_test.go for
// every Markdown file), and a code span that names a repository path. The
// second kind is how the entry documents actually refer to files and
// directories (`docs/status.md`, `plan/fixtures/`, `cmd/tei`), and nothing
// checked it. docs/README.md carried a `docs/audits/` row for a directory that
// does not exist; #6231 removed it by hand, and the same shape stayed possible
// everywhere a code span names a path.
//
// The check reads tracked paths only: an untracked local file must not make a
// reference look satisfied on one machine.
package plancheck

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// entryDocumentPath is one entry document whose code-span paths are checked,
// relative to the repository root.
type entryDocumentPath string

// entryDocuments are the documents a reader starts from: the repository entry
// files, every docs/ page, and the README of a top-level directory a reader is
// sent to. A document deeper in the tree may legitimately quote paths from the
// past or from another root, so it is not checked here.
var entryDocuments = []string{
	"AGENTS.md",
	"CLAUDE.md",
	"CONTRIBUTING.md",
	"README.md",
	"docs/README.md",
	"docs/agent-development-guide.md",
	"docs/agent-knowledge.md",
	"docs/architecture.md",
	"docs/documentation-quality.md",
	"docs/getting-started.md",
	"docs/naming.md",
	"docs/status.md",
	"plan/README.md",
	"product/README.md",
	"requirements/README.md",
	"tools/README.md",
}

// entryPathReferenceAllowed names code-span paths that are deliberately not
// repository paths. Every entry must say why the text is not a path a reader
// can follow, because the alternative is a check that quietly skips the
// documents it is meant to guard. Entries are either output locations inside
// the reader's workspace or records kept outside the repository; a repository
// path that does not resolve is fixed, not listed.
var entryPathReferenceAllowed = map[string]string{
	// A record kept outside the repository. The knowledge row cites it as the
	// source of an upstream validator's rejection list; it is not a file a
	// reader of this repository can open.
	"tools/dev/experiments/bot_cli_host.gd": "a record kept outside the repository",
}

// codeSpanPattern matches a code span's content.
var codeSpanPattern = regexp.MustCompile("`([^`\\s]+)`")

// looksLikeRepositoryPath reports whether one code span names a repository
// path. It accepts a path with an extension that documents use
// (`.md`, `.sh`, `.yml`, `.go`), a directory written with a trailing `/`, or a
// path whose first segment is a directory at the repository root. A bare name
// such as `go.mod` or a flag such as `-workspace` is not a path here.
func looksLikeRepositoryPath(span string, topLevelDirs map[string]bool) bool {
	if span == "" || strings.HasPrefix(span, "-") {
		return false
	}
	if strings.ContainsAny(span, "*{}<>()|") {
		return false
	}
	trimmed := strings.TrimSuffix(span, "/")
	if trimmed == "" {
		return false
	}
	if strings.HasSuffix(span, "/") {
		// A directory reference. Only count it when it can be a repository
		// directory, i.e. its first segment is one.
		return topLevelDirs[firstSegment(trimmed)]
	}
	if !strings.Contains(trimmed, "/") {
		return topLevelDirs[firstSegment(trimmed)]
	}
	// A path with a slash. A last segment that carries a dot with an extension
	// documents use is a file; a last segment with no dot is a directory. A dot
	// with any other tail is a Go identifier (`internal/failure.Failure`) or a
	// version, not a path, so it is left alone.
	last := lastSegment(trimmed)
	if hasDocumentExtension(trimmed) {
		// A document extension only makes the span a repository path when the
		// path starts at a top-level directory. The entry documents also hand a
		// reader workspace-relative locations (`applications/...`,
		// `persistence/order.tei`, `.tei/plugin-lock.json`); those are not paths
		// in this repository, and treating them as ones would force an allow-list
		// entry per example.
		return topLevelDirs[firstSegment(trimmed)]
	}
	if strings.Contains(last, ".") {
		return false
	}
	return topLevelDirs[firstSegment(trimmed)]
}

func lastSegment(path string) string {
	if i := strings.LastIndex(path, "/"); i >= 0 {
		return path[i+1:]
	}
	return path
}

func firstSegment(path string) string {
	if i := strings.Index(path, "/"); i >= 0 {
		return path[:i]
	}
	return path
}

func hasDocumentExtension(path string) bool {
	for _, ext := range []string{
		".md", ".sh", ".yml", ".yaml", ".go",
		// Entry documents also hand a reader files of these kinds, and a
		// renamed or removed one is the same defect as a stale `.md` path.
		// The list stays explicit: a dot with any other tail is a Go
		// identifier or a version, not a path.
		".json", ".tei", ".js", ".mjs", ".cjs", ".ts", ".gd", ".c", ".h",
		".sql", ".toml", ".html", ".css", ".ps1", ".cmd", ".txt",
	} {
		if strings.HasSuffix(path, ext) {
			return true
		}
	}
	return false
}

// entryPathRefProblems returns one message per code-span path in the entry
// documents that resolves to nothing. A path resolves against the document's
// own directory first (so `research/README.md` inside plan/README.md means
// plan/research/README.md) and then against the repository root.
func entryPathRefProblems(root string) ([]string, error) {
	topLevel := map[string]bool{}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if entry.IsDir() && entry.Name() != ".git" {
			topLevel[entry.Name()] = true
		}
	}

	var problems []string
	for _, rel := range entryDocuments {
		doc := filepath.Join(root, filepath.FromSlash(rel))
		raw, err := os.ReadFile(doc)
		if err != nil {
			if os.IsNotExist(err) {
				problems = append(problems, fmt.Sprintf("%s: entry document is missing", rel))
				continue
			}
			return nil, err
		}
		dir := filepath.Dir(doc)
		for _, line := range strings.Split(string(raw), "\n") {
			for _, match := range codeSpanPattern.FindAllStringSubmatch(line, -1) {
				span := match[1]
				if !looksLikeRepositoryPath(span, topLevel) {
					continue
				}
				if _, allowed := entryPathReferenceAllowed[span]; allowed {
					continue
				}
				path := strings.TrimSuffix(span, "/")
				candidates := []string{
					filepath.Join(dir, filepath.FromSlash(path)),
					filepath.Join(root, filepath.FromSlash(path)),
				}
				resolves := false
				for _, candidate := range candidates {
					if _, err := os.Stat(candidate); err == nil {
						resolves = true
						break
					}
				}
				if !resolves {
					problems = append(problems, fmt.Sprintf("%s: `%s` は実在しないパス", rel, span))
				}
			}
		}
	}
	sort.Strings(problems)
	return problems, nil
}
