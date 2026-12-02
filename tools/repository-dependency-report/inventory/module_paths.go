package main

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// modulePaths observes regular tracked go.mod files, not effective Go
// workspace, replace, or build selection. It reads the same commit as collect.
func modulePaths(root, head string) ([]string, error) {
	tree, err := git(root, "ls-tree", "--full-tree", "-r", "-z", head)
	if err != nil {
		return nil, err
	}
	result := []string{}
	for _, entry := range strings.Split(tree, "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok {
			return nil, fmt.Errorf("invalid Git tree entry")
		}
		if path.Base(name) != "go.mod" {
			continue
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return nil, fmt.Errorf("invalid Git tree metadata for %q", name)
		}
		if fields[1] == "blob" && (fields[0] == "100644" || fields[0] == "100755") {
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result, nil
}
