// This file holds the repository Markdown walker the checks share.
//
// It lives in a non-test file because a non-test check (anchorlinks.go) needs
// it: an earlier version called a helper that was only defined in plancheck_test.go,
// so `go build ./tools/repository-plan-check` failed for the whole package and
// the CI job that runs govulncheck caught it. The walker's scope rules are
// stated once here, and the test helper delegates to it.
package plancheck

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// skipVanishedPath decides what a walk over the repository should do when the
// entry it was handed can no longer be read.
//
// Several tests create a temporary directory under the repository root and
// remove it again (cmd/tei and tools/reference-go-build-from-plan do, for
// build fixtures whose plans locate sources relative to the repository).
// When the removal lands between a directory being listed and being visited,
// WalkDir reports fs.ErrNotExist for a path that has nothing to do with the
// property being checked, and the check fails for reasons that depend on test
// scheduling. Skipping only that case keeps the run deterministic.
//
// Every other error is returned to the caller. A permission failure or an I/O
// error could hide a file the check exists to inspect, and swallowing those
// would make the check quietly weaker rather than more stable.
func skipVanishedPath(err error) error {
	if err != nil && errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// walkMarkdown visits every Markdown file under root, skipping the directories
// this check cannot judge.
//
// .local/ is git-ignored local state (see .gitignore): archived checkouts under
// it carry their own links, whose targets are not in this repository. Walking it
// makes the result depend on which archives a given machine happens to hold, so
// it is not content this check can judge.
func walkMarkdown(root string, visit func(rel, text string)) error {
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if err := skipVanishedPath(walkErr); err != nil {
			return err
		}
		if entry.IsDir() {
			rel, _ := filepath.Rel(root, path)
			if entry.Name() == ".git" || entry.Name() == "node_modules" || filepath.ToSlash(rel) == ".local" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(entry.Name(), ".md") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, path)
		visit(filepath.ToSlash(rel), string(content))
		return nil
	})
	return err
}
