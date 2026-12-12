package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestCommittedImportObservation(t *testing.T) {
	root := fixture(t)
	put(t, root, "go.mod", "module example.org/root\n")
	put(t, root, "tools/alpha/main.go", "package a\n//line fake.go:900\nimport (\n\t\"fmt\"\n\tx \"example.org/other\"\n)\n")
	put(t, root, "tools/alpha/bad_test.go", "package a\nimport (\"fmt\"\n")
	put(t, root, "tools/alpha/odd name.go", "package a\nimport \"example.org/odd\"\n")
	commitFixture(t, root, "imports")
	put(t, root, "tools/alpha/main.go", "package a\nimport \"changed\"\n")
	defaultResult, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	if defaultResult.GoImports != nil {
		t.Fatal("default scan must not read all Go blobs")
	}
	got, err := collectWithImports(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Commit != defaultResult.Commit || got.GoImports == nil || len(*got.GoImports) != 3 {
		t.Fatalf("unexpected scan: %+v", got)
	}
	rows := *got.GoImports
	if rows[0].Source != "tools/alpha/bad_test.go" || rows[0].Status != "parse-error" || rows[0].Error == "" || len(rows[0].Imports) != 0 {
		t.Fatalf("invalid syntax must not be reported as no imports: %+v", rows[0])
	}
	want := goImportFile{Source: "tools/alpha/main.go", Status: "parsed-imports", Imports: []goImport{{"fmt", 4}, {"example.org/other", 5}}}
	if !reflect.DeepEqual(rows[1], want) {
		t.Fatalf("got %+v, want %+v", rows[1], want)
	}
	want = goImportFile{Source: "tools/alpha/odd name.go", Status: "parsed-imports", Imports: []goImport{{"example.org/odd", 2}}}
	if !reflect.DeepEqual(rows[2], want) {
		t.Fatalf("got %+v, want %+v", rows[2], want)
	}
}

func TestImportObservationMissingBlobFails(t *testing.T) {
	root := fixture(t)
	if _, err := observeImports(root, []goSource{{Path: "missing.go"}}, map[string]string{"missing.go": strings.Repeat("0", 40)}); err == nil {
		t.Fatal("missing blob must not appear as a successful scan")
	}
}
