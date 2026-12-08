// This file keeps a directory from holding so many subdirectories that a reader
// cannot browse it (#goal-element-count).
//
// A directory's reader-facing size is the number of entries `ls` prints: files
// plus subdirectories. The file side is already bounded for Go packages
// (package_size.go) and for documents (large_document_test.go). What is left is
// the subdirectory side: plan/evidence holds 299 round directories directly
// under it, tools/ holds 246 tool directories, and internal/ holds 88 packages.
//
// Browsing a directory with 300 entries is a scan, not a lookup: the reader has
// no way to find the one they want without an index or a grouping. This check
// makes that a decision someone records, instead of a state nobody notices.
//
// It counts subdirectories only. Files are counted by the other two checks, and
// counting both here would report the same package twice under two names.
package plancheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// directorySubdirLimit is the number of direct subdirectories above which a
// directory needs a decision. 60 is where a directory listing stops fitting on
// one screen with the entries you need; the four directories above it are listed
// below.
const directorySubdirLimit = 60

// directorySubdirAllowlist names the directories that are already over the limit.
// Each entry is a decision to defer the grouping, not a claim that the directory
// is fine as it is. Remove an entry when the subdirectories are grouped under
// intermediate directories; never add one without a stated reason.
var directorySubdirAllowlist = []string{
	// plan/evidence: one directory per dogfooding round, named by date. Grouping
	// them by month would make the parent browsable, but it changes the paths
	// that plan/evidence/README.md and several round READMEs link to.
	"plan/evidence",
	// tools: one directory per reference tool. The README index already lists
	// every one, and the tool names are the lookup keys.
	"tools",
	// internal: one directory per product package. Grouping would change import
	// paths, which the same rule that keeps documents path-stable also protects.
	"internal",
	// reference: one directory per reference sample; the README index lists them.
	"reference",
}

// directoryBreadth is one directory and how many subdirectories it holds.
type directoryBreadth struct {
	rel    string
	subdir int
}

// measureDirectoryBreadth counts direct subdirectories per directory.
//
// testdata/ is skipped, and so are .git, node_modules and .local: their contents
// are fixtures or build output, not entries a reader navigates.
func measureDirectoryBreadth(root string) ([]directoryBreadth, error) {
	counts := map[string]int{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if !entry.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		slash := filepath.ToSlash(rel)
		if entry.Name() == ".git" || entry.Name() == "node_modules" || slash == ".local" ||
			slash == "testdata" || strings.HasSuffix(slash, "/testdata") {
			return filepath.SkipDir
		}
		if slash == "." {
			return nil
		}
		parent := filepath.ToSlash(filepath.Dir(slash))
		if parent == "" {
			parent = "."
		}
		counts[parent]++
		return nil
	})
	if err != nil {
		return nil, err
	}
	out := make([]directoryBreadth, 0, len(counts))
	for rel, subdir := range counts {
		if rel == "." {
			// The repository root's entries are the published layout, and
			// root_level_paths_test.go already declares them one by one.
			continue
		}
		out = append(out, directoryBreadth{rel: rel, subdir: subdir})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].subdir != out[j].subdir {
			return out[i].subdir > out[j].subdir
		}
		return out[i].rel < out[j].rel
	})
	return out, nil
}
