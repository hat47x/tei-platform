package main

import (
	"reflect"
	"testing"
)

func TestCommittedModulePaths(t *testing.T) {
	root := fixture(t)
	put(t, root, "go.mod", "module example.org/root\n")
	put(t, root, "cmd/studio/go.mod", "module example.org/studio\n")
	put(t, root, "tools/alpha/nested/go.mod", "module example.org/nested\n")
	put(t, root, "tools/alpha/go.mod.txt", "not a module\n")
	commitFixture(t, root, "module paths")
	put(t, root, "tools/dirty/go.mod", "module example.org/dirty\n")
	runGit(t, root, "add", "tools/dirty/go.mod")
	got, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"cmd/studio/go.mod", "go.mod", "tools/alpha/nested/go.mod"}
	if !reflect.DeepEqual(got.GoModules, want) {
		t.Fatalf("module paths: got %v, want %v", got.GoModules, want)
	}
}
