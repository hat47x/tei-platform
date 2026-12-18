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
	if err := writeCatalog(&out, root, []string{p}, 60, nil, []string{changed, "untracked.tei", changed}, false); err != nil {
		t.Fatal(err)
	}
	var got struct{ Selection pathSelection }
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := pathSelection{
		Scope:          "explicit-path-matches-only",
		Candidates:     []pathCandidate{{changed, "probe", changed, "readme"}},
		UnmatchedPaths: []string{"untracked.tei"},
		NotSelected:    []notSelectedCase{},
	}
	if !reflect.DeepEqual(got.Selection, want) {
		t.Fatalf("selection=%+v want %+v", got.Selection, want)
	}
}

func TestSelectionSplitsChangedAndExistingCases(t *testing.T) {
	docChanged := catalogDocument{
		Readme: "README_CHANGED.md",
		Cases:  []catalogCase{{ID: "changed-1", Constraint: "C1"}, {ID: "changed-2", Constraint: "C1"}},
	}
	docExisting := catalogDocument{
		Readme: "README_EXISTING.md",
		Cases:  []catalogCase{{ID: "existing-1", Constraint: "C2"}, {ID: "existing-2", Constraint: "C2"}},
	}
	sel := selectPaths([]catalogDocument{docChanged, docExisting}, []string{"README_CHANGED.md"})
	if len(sel.Candidates) != 2 || len(sel.NotSelected) != 2 {
		t.Fatalf("split=%+v", sel)
	}
	for _, c := range sel.Candidates {
		if c.Readme != docChanged.Readme {
			t.Fatalf("candidate outside the changed document: %+v", c)
		}
	}
	for _, c := range sel.NotSelected {
		if c.Readme != docExisting.Readme {
			t.Fatalf("notSelected case came from the changed document: %+v", c)
		}
	}
	seen := map[string]int{}
	for _, c := range sel.Candidates {
		seen[c.Readme+"/"+c.CaseID]++
	}
	for _, c := range sel.NotSelected {
		seen[c.Readme+"/"+c.CaseID]++
	}
	if len(seen) != 4 {
		t.Fatalf("cases are missing or duplicated: %v", seen)
	}
	for key, count := range seen {
		if count != 1 {
			t.Fatalf("case %q appears %d times; candidates and notSelected must not overlap", key, count)
		}
	}
}

// A case matched by both the README path and its provenance link is one case
// for verification: it must appear once in candidates and never in notSelected.
func TestSelectionCountsDualMatchOnce(t *testing.T) {
	doc := catalogDocument{
		Readme: "README_A.md",
		Constraints: []catalogConstraint{
			{ID: "C1", Statement: "d", Provenance: "[x](README_A.md#L1)"},
		},
		Cases: []catalogCase{{ID: "dual", Constraint: "C1"}},
	}
	sel := selectPaths([]catalogDocument{doc}, []string{"README_A.md"})
	if len(sel.Candidates) != 1 || sel.Candidates[0].Basis != "readme" {
		t.Fatalf("self provenance link must not add a second basis: %+v", sel.Candidates)
	}
	if len(sel.NotSelected) != 0 {
		t.Fatalf("selected case leaked into notSelected: %+v", sel.NotSelected)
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
	if err := writeCatalog(&out, root, docs, 60, nil, []string{input}, false); err != nil {
		t.Fatal(err)
	}
	var got struct{ Selection pathSelection }
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Selection.Candidates) != 1 || got.Selection.Candidates[0].CaseID != "I5-customer-impact-source-location" || got.Selection.Candidates[0].ChangedPath != "examples/project-index/nested/semantic/sales/capability.tei" {
		t.Fatalf("selection=%+v", got.Selection)
	}
	var whole struct {
		Documents []catalogDocument
	}
	if err := json.Unmarshal(out.Bytes(), &whole); err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, d := range whole.Documents {
		total += len(d.Cases)
	}
	if len(got.Selection.Candidates)+len(got.Selection.NotSelected) != total {
		t.Fatalf("candidates=%d notSelected=%d, want %d cases in total", len(got.Selection.Candidates), len(got.Selection.NotSelected), total)
	}
}
