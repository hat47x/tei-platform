package main

import (
	"reflect"
	"testing"
)

func TestCommittedAssetUsageAcrossObservationLayers(t *testing.T) {
	root := fixture(t)
	put(t, root, "go.mod", "module example.org/root\n")
	put(t, root, "tools/alpha/main.go", "package alpha\nimport \"example.org/provider\"\n")
	put(t, root, "tools/alpha/main_test.go", "package alpha\nimport \"example.org/provider\"\n")
	put(t, root, "tools/provider/go.mod", "module example.org/provider\n")
	put(t, root, "tools/provider/provider.go", "package provider\n")
	put(t, root, "cmd/consumer/main.go", "package main\nimport \"example.org/provider\"\n")
	put(t, root, ".github/workflows/b.yml", "# tools/provider\nrun: go test ./tools/alpha\n")
	commitFixture(t, root, "cross-layer usage")
	put(t, root, "tools/alpha/main.go", "package alpha\n")
	put(t, root, "tools/provider/go.mod", "module example.org/changed\n")
	runGit(t, root, "add", "tools/provider/go.mod")
	put(t, root, ".github/workflows/b.yml", "run: echo changed\n")

	base, err := collect(root)
	if err != nil {
		t.Fatal(err)
	}
	if base.GoImports != nil || base.GoCandidates != nil || base.ToolEdges != nil {
		t.Fatal("default scan must not report unobserved imports or edges")
	}
	got, err := collectWithImports(root, true)
	if err != nil {
		t.Fatal(err)
	}
	if got.Commit != base.Commit || !reflect.DeepEqual(got.Assets, base.Assets) || !reflect.DeepEqual(got.References, base.References) {
		t.Fatal("optional import scan must preserve the fixed-commit inventory")
	}
	wantRefs := []reference{
		{"tools/README.md", 1, "tools/alpha", "readme-table-link", "top-level-found"},
		{"tools/README.md", 2, "tools/missing", "readme-table-link", "top-level-not-found"},
		{".github/workflows/b.yml", 1, "tools/provider", "workflow-literal-candidate", "top-level-found"},
		{".github/workflows/b.yml", 2, "tools/alpha", "workflow-literal-candidate", "top-level-found"},
	}
	if !reflect.DeepEqual(got.References, wantRefs) {
		t.Fatalf("references: got %+v, want %+v", got.References, wantRefs)
	}
	wantEdges := []toolEdge{
		{From: "cmd/consumer", To: "tools/provider", ProductionSites: 1},
		{From: "tools/alpha", To: "tools/provider", ProductionSites: 1, TestSites: 1},
	}
	if got.ToolEdges == nil || !reflect.DeepEqual(*got.ToolEdges, wantEdges) {
		t.Fatalf("edges: got %+v, want %+v", got.ToolEdges, wantEdges)
	}
}
