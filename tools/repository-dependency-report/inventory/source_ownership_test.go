package main

import (
	"reflect"
	"testing"
)

func TestLexicalGoSourceOwnership(t *testing.T) {
	root := fixture(t)
	put(t, root, "go.mod", "module example.org/root\n")
	put(t, root, "tools/alpha/nested/go.mod", "module example.org/nested\n")
	put(t, root, "tools/alpha/nested/a_test.go", "package nested\n")
	put(t, root, "tools/alpha/nested-extra/a.go", "package extra\n")
	put(t, root, "tools/alpha/nested/testdata/a.go", "package fixture\n")
	commitFixture(t, root, "lexical source ownership")
	put(t, root, "tools/alpha/nested-extra/go.mod", "module example.org/dirty\n")
	got, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []goSource{
		{Path: "tools/alpha/main.go", ModuleFile: "go.mod"},
		{Path: "tools/alpha/nested-extra/a.go", ModuleFile: "go.mod"},
		{Path: "tools/alpha/nested/a_test.go", ModuleFile: "tools/alpha/nested/go.mod", Test: true},
		{Path: "tools/alpha/nested/testdata/a.go", ModuleFile: "tools/alpha/nested/go.mod"},
	}
	if !reflect.DeepEqual(got.GoSources, want) {
		t.Fatalf("sources: got %+v, want %+v", got.GoSources, want)
	}
}

func TestGoSourceWithoutModule(t *testing.T) {
	got, err := collect(fixture(t))
	if err != nil {
		t.Fatal(err)
	}
	want := []goSource{{Path: "tools/alpha/main.go"}}
	if !reflect.DeepEqual(got.GoSources, want) {
		t.Fatalf("sources: got %+v, want %+v", got.GoSources, want)
	}
}
