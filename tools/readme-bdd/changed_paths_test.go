package main

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProvenancePath(t *testing.T) {
	for _, tt := range []struct{ link, want string }{
		{"[`input` の宣言](nested/sales.tei#L5)", "examples/index/nested/sales.tei"},
		{"[expected](../../testdata/expected.json)", "testdata/expected.json"},
		{"[outside](../../../outside.tei)", ""},
		{"[absolute](/root.tei)", ""},
		{"[host](//host/file)", ""},
		{"[external](https://example.test/a)", ""},
		{"[encoded](..%2Fprivate.tei)", ""},
		{"[one](a.tei) と [two](b.tei)", ""},
	} {
		if got := provenancePath("examples/index/README.md", tt.link); got != tt.want {
			t.Errorf("link %q: got %q want %q", tt.link, got, tt.want)
		}
	}
	for _, p := range []string{"../outside", "/absolute", `C:\absolute`, `\rooted\file.go`, `\\server\share\file.go`, `examples\..\outside.tei`, `examples/project-index\..\outside.tei`, "a/../b", "a//b", "..", ".", ""} {
		if err := validateChangedPaths([]string{p}); err == nil {
			t.Errorf("accepted %q", p)
		}
	}
	for _, p := range []string{`examples\project-index\README.md`, `dir\subdir\file.txt`} {
		got := []string{p}
		if err := validateChangedPaths(got); err != nil {
			t.Errorf("rejected safe Windows-relative path %q: %v", p, err)
			continue
		}
		if strings.Contains(got[0], `\`) || !fs.ValidPath(got[0]) {
			t.Errorf("path was not normalized: %q -> %q", p, got[0])
		}
	}
}

func TestSelectPathsPreservesReadmeAndProvenanceCandidates(t *testing.T) {
	docA := catalogDocument{
		Readme: "README_A.md",
		Constraints: []catalogConstraint{
			{ID: "C1", Statement: "dummy", Provenance: "[link](README_B.md)"},
		},
		Cases: []catalogCase{{ID: "caseA", Constraint: "C1", Kind: "normal", Line: 1}},
	}
	docB := catalogDocument{
		Readme: "README_B.md",
		Cases:  []catalogCase{{ID: "caseB", Constraint: "C2", Kind: "normal", Line: 1}},
	}
	sel := selectPaths([]catalogDocument{docA, docB}, []string{"README_B.md"})
	if len(sel.Candidates) != 2 {
		t.Fatalf("expected 2 candidates (readme + provenance-link), got %d: %+v", len(sel.Candidates), sel.Candidates)
	}
	bases := map[string]string{}
	for _, c := range sel.Candidates {
		bases[c.Basis] = c.CaseID
	}
	if bases["readme"] != "caseB" || bases["provenance-link"] != "caseA" {
		t.Fatalf("wrong bases: %+v", sel.Candidates)
	}
	if len(sel.UnmatchedPaths) != 0 {
		t.Fatalf("unexpected unmatched: %v", sel.UnmatchedPaths)
	}
}

func TestCatalogSelectsChangedReadmeWithoutExecuting(t *testing.T) {
	root := t.TempDir()
	p := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "probe", "constraint": "C1", "kind": "normal",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"not the actual version"}},
	}))
	changed := filepath.Base(p)
	var out bytes.Buffer
	if err := writeCatalog(&out, root, []string{p}, 60, nil, []string{changed, "untracked.tei", changed}); err != nil {
		t.Fatal(err)
	}
	var got struct{ Selection pathSelection }
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := pathSelection{"explicit-path-matches-only", []pathCandidate{{changed, "probe", changed, "readme"}}, []string{"untracked.tei"}}
	if !reflect.DeepEqual(got.Selection, want) {
		t.Fatalf("selection=%+v want %+v", got.Selection, want)
	}
}

func TestWindowsRelativeChangedPathMatchesRepositorySlashPath(t *testing.T) {
	root := repoRoot(t)
	docs, err := discoverReadmes(root)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	input := `examples\project-index\nested\semantic\sales\capability.tei`
	if err := writeCatalog(&out, root, docs, 60, nil, []string{input}); err != nil {
		t.Fatal(err)
	}
	var got struct{ Selection pathSelection }
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Selection.Candidates) != 1 || got.Selection.Candidates[0].CaseID != "I5-customer-impact-source-location" || got.Selection.Candidates[0].ChangedPath != "examples/project-index/nested/semantic/sales/capability.tei" {
		t.Fatalf("selection=%+v", got.Selection)
	}
}
