package plancheck

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// largeDocumentLimitKB is the size above which a document needs a decision.
// 300 KB is roughly the point where the file is longer than a reader will
// scroll; the nine documents above it are listed in largeDocumentAllowlist.
const largeDocumentLimitKB = 300

// repositoryRootFrom resolves a path relative to this package's directory, so a
// check works whatever directory `go test` is invoked from.
func repositoryRootFrom(parts ...string) string {
	wd, err := os.Getwd()
	if err != nil {
		return ""
	}
	all := append([]string{wd}, parts...)
	return filepath.Clean(filepath.Join(all...))
}

// measureLargeDocuments returns the tracked Markdown documents over the limit,
// keyed by repository-relative slash path, valued by size in KB.
//
// testdata/ is skipped: those files are test inputs, and their size is a
// property of the fixture, not of a document a reader opens.
func measureLargeDocuments(root string) (map[string]int, error) {
	measured := map[string]int{}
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
		if sizeKB <= largeDocumentLimitKB {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		measured[filepath.ToSlash(rel)] = sizeKB
		return nil
	})
	if err != nil {
		return nil, err
	}
	return measured, nil
}
