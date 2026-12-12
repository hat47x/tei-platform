package main

import (
	"path"
	"sort"
)

type importCandidate struct {
	Source      string   `json:"source"`
	Line        int      `json:"line"`
	Import      string   `json:"import"`
	Directories []string `json:"directories"`
	Status      string   `json:"status"`
}

// Exact import-path equality, not a prefix match. A directory with a tracked
// non-test source is only a physical candidate, not a buildable package.
func matchImportCandidates(names []moduleName, sources []goSource, imports []goImportFile) []importCandidate {
	modules := map[string]string{}
	for _, m := range names {
		if m.Status == "literal-candidate" {
			modules[m.File] = m.Name
		}
	}
	index := map[string]map[string]bool{}
	for _, s := range sources {
		name, ok := modules[s.ModuleFile]
		if !ok || s.Test {
			continue
		}
		dir := path.Dir(s.Path)
		base := path.Dir(s.ModuleFile)
		rel := dir
		if dir == base {
			rel = "."
		} else if base != "." {
			rel = dir[len(base)+1:]
		}
		key := name
		if rel != "." {
			key += "/" + rel
		}
		if index[key] == nil {
			index[key] = map[string]bool{}
		}
		index[key][dir] = true
	}
	result := []importCandidate{}
	for _, f := range imports {
		if f.Status != "parsed-imports" {
			continue
		}
		for _, i := range f.Imports {
			r := importCandidate{Source: f.Source, Line: i.Line, Import: i.Path, Directories: []string{}, Status: "no-local-candidate"}
			for dir := range index[i.Path] {
				r.Directories = append(r.Directories, dir)
			}
			sort.Strings(r.Directories)
			switch len(r.Directories) {
			case 0:
			case 1:
				r.Status = "single-local-candidate"
			default:
				r.Status = "multiple-local-candidates"
			}
			result = append(result, r)
		}
	}
	return result
}
