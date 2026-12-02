// This file extends the reachability check to the README of every top-level
// directory.
//
// docs/ (#6556) and plan/ (#6582) had pages that no entry document could reach.
// The same question applies to the top-level directories themselves: a reader
// is told to read "the README of the directory you are working in", and
// README.md lists some of them. Measured: product/README.md was linked from no
// tracked Markdown file at all, even though it is the entry to the value,
// vision, and principles documents.
//
// The check requires each top-level README to be reachable from README.md,
// AGENTS.md, CONTRIBUTING.md, or plan/NOW.md, directly or through other pages.
package plancheck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// topLevelReachabilityRoots are the documents a reader starts from.
var topLevelReachabilityRoots = []string{
	"README.md",
	"AGENTS.md",
	"CONTRIBUTING.md",
	"plan/NOW.md",
}

// topLevelReadmeProblems returns one message per top-level directory README that
// no chain of markdown links from the roots reaches.
//
// Directories that start with a dot are skipped: they are tooling directories
// (.github/.agents), not documentation a reader is sent to.
func topLevelReadmeProblems(root string) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	var problems []string
	reached, err := reachableDocuments(root, topLevelReachabilityRoots, "")
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		readme := entry.Name() + "/README.md"
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(readme))); err != nil {
			continue
		}
		if !reached[readme] {
			problems = append(problems, readme+": どの入口からも辿れない")
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// reachableDocuments walks markdown links from the roots and returns every
// document reached. It differs from reachableFrom in that it is not scoped to
// one top-level directory: a top-level README may be reached from any page.
//
// A link to a directory reaches that directory's README.md, matching the plan/
// check, because that README is the page a reader is sent to.
func reachableDocuments(root string, roots []string, _ string) (map[string]bool, error) {
	reached := map[string]bool{}
	for _, rootRel := range roots {
		reached[rootRel] = true
	}
	queue := append([]string(nil), roots...)
	seen := map[string]bool{}
	for len(queue) > 0 {
		rel := queue[0]
		queue = queue[1:]
		if seen[rel] {
			continue
		}
		seen[rel] = true
		targets, err := markdownLinkTargets(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, target := range targets {
			resolved, ok := resolveRepositoryPath(root, rel, target)
			if !ok {
				continue
			}
			if isDirectory(filepath.Join(root, filepath.FromSlash(resolved))) {
				resolved = resolved + "/README.md"
			}
			if !strings.HasSuffix(resolved, ".md") {
				continue
			}
			reached[resolved] = true
			queue = append(queue, resolved)
		}
	}
	return reached, nil
}
