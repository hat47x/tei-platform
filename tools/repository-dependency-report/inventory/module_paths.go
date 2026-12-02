package main

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

type goSource struct {
	Path       string `json:"path"`
	ModuleFile string `json:"moduleFile,omitempty"`
	Test       bool   `json:"test"`
}

// modulePaths observes regular tracked go.mod and Go source files, not
// effective workspace, replace, or build selection.
func modulePaths(root, head string) ([]string, []goSource, map[string]string, error) {
	tree, err := git(root, "ls-tree", "--full-tree", "-r", "-z", head)
	if err != nil {
		return nil, nil, nil, err
	}
	result := []string{}
	sources := []goSource{}
	blobs := map[string]string{}
	for _, entry := range strings.Split(tree, "\x00") {
		if entry == "" {
			continue
		}
		meta, name, ok := strings.Cut(entry, "\t")
		if !ok {
			return nil, nil, nil, fmt.Errorf("invalid Git tree entry")
		}
		fields := strings.Fields(meta)
		if len(fields) != 3 {
			return nil, nil, nil, fmt.Errorf("invalid Git tree metadata for %q", name)
		}
		if fields[1] == "blob" && (fields[0] == "100644" || fields[0] == "100755") {
			if path.Base(name) == "go.mod" {
				result = append(result, name)
			} else if strings.HasSuffix(name, ".go") {
				sources = append(sources, goSource{Path: name, Test: strings.HasSuffix(name, "_test.go")})
				blobs[name] = fields[2]
			}
		}
	}
	sort.Strings(result)
	modules := make(map[string]string, len(result))
	for _, name := range result {
		modules[path.Dir(name)] = name
	}
	for i := range sources {
		for d := path.Dir(sources[i].Path); ; d = path.Dir(d) {
			if m, ok := modules[d]; ok {
				sources[i].ModuleFile = m
				break
			}
			if d == "." {
				break
			}
		}
	}
	sort.Slice(sources, func(i, j int) bool { return sources[i].Path < sources[j].Path })
	return result, sources, blobs, nil
}
