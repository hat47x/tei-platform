package main

import (
	"reflect"
	"testing"
)

func TestModuleNameCandidates(t *testing.T) {
	root := fixture(t)
	put(t, root, "go.mod", "module example.org/root // root\n")
	put(t, root, "tools/alpha/go.mod", "module \"example.org/nested\"\n")
	put(t, root, "tools/bad/go.mod", "module a\nmodule b\n")
	put(t, root, "tools/empty/go.mod", "// module fake\n")
	commitFixture(t, root, "module declarations")
	put(t, root, "go.mod", "module changed\n")
	got, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []moduleName{
		{File: "go.mod", Name: "example.org/root", Status: "literal-candidate"},
		{File: "tools/alpha/go.mod", Name: "example.org/nested", Status: "literal-candidate"},
		{File: "tools/bad/go.mod", Status: "ambiguous"},
		{File: "tools/empty/go.mod", Status: "not-found"},
	}
	if !reflect.DeepEqual(got.ModuleNames, want) {
		t.Fatalf("got %+v, want %+v", got.ModuleNames, want)
	}
}

func TestUnsupportedModuleName(t *testing.T) {
	for _, data := range []string{"module\n", "module a b\n", "module \"bad\\q\"\n", "module \"\"\n"} {
		got := moduleNameCandidate("go.mod", data)
		if got.Status != "unsupported" || got.Name != "" {
			t.Fatalf("%q: %+v", data, got)
		}
	}
}
