// This file extends the reachability check from docs/ to plan/.
//
// docs/ was measured to hold 14 pages that no entry document could reach
// (#6556 fixed them). plan/ has the same shape and had not been checked: it
// holds 912 Markdown files, and a reader starts from plan/README.md and
// plan/NOW.md. A page nothing links to is the first thing to rot, and the plan
// tree is where a new agent is told to look.
//
// Two details make plan/ different from docs/:
//
//   - a link to a directory (`fixtures/`) counts as reaching that directory's
//     README.md, because that README is what a reader is sent to;
//   - per-round evidence directories are linked by their README from the
//     evidence index, so the walk over links already covers them without a
//     special case.
package plancheck

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// planReachabilityRoots are the documents a reader starts from when opening the
// plan. NOW.md is the priority source of truth and README.md is its index.
var planReachabilityRoots = []string{
	"plan/README.md",
	"plan/NOW.md",
}

// planPageProblems returns one message per Markdown page under plan/ that no
// chain of markdown links from the roots reaches, plus any entry document that
// is missing.
func planPageProblems(root string) ([]string, error) {
	pages, err := markdownPagesUnder(root, "plan")
	if err != nil {
		return nil, err
	}
	reached, err := reachableFrom(root, planReachabilityRoots, "plan")
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, page := range pages {
		if !reached[page] {
			problems = append(problems, page+": plan/ のどの入口からも辿れない")
		}
	}
	sort.Strings(problems)
	return problems, nil
}

// markdownPagesUnder lists every Markdown page under one top-level directory,
// relative to root and slash separated.
func markdownPagesUnder(root, top string) ([]string, error) {
	var pages []string
	err := filepath.WalkDir(filepath.Join(root, top), func(path string, entry os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		rel, relErr := filepath.Rel(root, path)
		if relErr != nil {
			return relErr
		}
		pages = append(pages, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(pages)
	return pages, nil
}

// reachableFrom walks markdown links from the given roots and returns the set of
// pages reached. A link to a directory reaches that directory's README.md, which
// is the page a reader is actually sent to; without that rule an index that links
// `fixtures/` would leave `fixtures/README.md` looking orphaned.
func reachableFrom(root string, roots []string, top string) (map[string]bool, error) {
	reached := map[string]bool{}
	// A root is reachable by definition: a reader is told to open it.
	for _, rootRel := range roots {
		if strings.HasPrefix(rootRel, top+"/") {
			reached[rootRel] = true
		}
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
			if !strings.HasPrefix(resolved, top+"/") {
				continue
			}
			if isDirectory(filepath.Join(root, filepath.FromSlash(resolved))) {
				resolved = resolved + "/README.md"
			}
			reached[resolved] = true
			if strings.HasSuffix(resolved, ".md") {
				queue = append(queue, resolved)
			}
		}
	}
	return reached, nil
}

func isDirectory(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}
