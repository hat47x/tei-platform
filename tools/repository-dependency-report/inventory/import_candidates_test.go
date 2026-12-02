package main

import (
	"reflect"
	"testing"
)

func TestImportCandidates(t *testing.T) {
	names := []moduleName{
		{File: "go.mod", Name: "tei", Status: "literal-candidate"},
		{File: "nested/go.mod", Name: "tei", Status: "literal-candidate"},
		{File: "bad/go.mod", Status: "ambiguous"},
	}
	sources := []goSource{
		{Path: "tools/a/a.go", ModuleFile: "go.mod"},
		{Path: "nested/tools/a/a.go", ModuleFile: "nested/go.mod"},
		{Path: "tools/b/b.go", ModuleFile: "go.mod"},
		{Path: "tools/b/b2.go", ModuleFile: "go.mod"},
		{Path: "tools/testonly/a_test.go", ModuleFile: "go.mod", Test: true},
		{Path: "bad/a.go", ModuleFile: "bad/go.mod"},
	}
	imports := []goImportFile{{Source: "cmd/main.go", Status: "parsed-imports", Imports: []goImport{
		{"tei/tools/a", 2}, {"tei/tools/b", 3}, {"tei/tools/b-extra", 4}, {"tei/tools/testonly", 5}, {"fmt", 6},
	}}, {Source: "bad.go", Status: "parse-error"}}
	want := []importCandidate{
		{"cmd/main.go", 2, "tei/tools/a", []string{"nested/tools/a", "tools/a"}, "multiple-local-candidates"},
		{"cmd/main.go", 3, "tei/tools/b", []string{"tools/b"}, "single-local-candidate"},
		{"cmd/main.go", 4, "tei/tools/b-extra", []string{}, "no-local-candidate"},
		{"cmd/main.go", 5, "tei/tools/testonly", []string{}, "no-local-candidate"},
		{"cmd/main.go", 6, "fmt", []string{}, "no-local-candidate"},
	}
	if got := matchImportCandidates(names, sources, imports); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}
