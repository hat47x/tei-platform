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
		Cases:          []selectedCase{{changed, "probe"}},
		UnmatchedPaths: []string{"untracked.tei"},
		NotSelected:    []notSelectedCase{},
	}
	if !reflect.DeepEqual(got.Selection, want) {
		t.Fatalf("selection=%+v want %+v", got.Selection, want)
	}
}

func TestSelectionMatchesPathsNamedInCaseArguments(t *testing.T) {
	nested := catalogDocument{
		Readme: "README_A.md",
		Cases: []catalogCase{
			{ID: "invokes-nested", Cwd: ".", Argv: []string{"go", "run", "./cmd/tei", "project-index", "-workspace", "examples/nested", "-trace", "x"}},
			{ID: "invokes-other", Cwd: ".", Argv: []string{"go", "run", "./cmd/tei", "project-index", "-workspace", "examples/other"}},
			{ID: "no-path", Cwd: ".", Argv: []string{"go", "version"}},
		},
	}
	for _, tt := range []struct {
		name      string
		changed   string
		wantBasis string
	}{
		{"exact directory token", "examples/nested", "argv-path"},
		{"file below the token directory", "examples/nested/semantic/a.tei", "argv-dir"},
		{"only one workspace is named", "examples/other/x.tei", "argv-dir"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			sel := selectPaths([]catalogDocument{nested}, []string{tt.changed})
			if len(sel.Candidates) != 1 || sel.Candidates[0].Basis != tt.wantBasis || len(sel.UnmatchedPaths) != 0 {
				t.Fatalf("selection=%+v", sel)
			}
			if tt.wantBasis == "argv-dir" && tt.changed == "examples/other/x.tei" && sel.Candidates[0].CaseID != "invokes-other" {
				t.Fatalf("wrong case: %+v", sel.Candidates)
			}
		})
	}
	sel := selectPaths([]catalogDocument{nested}, []string{"examples/absent.tei"})
	if len(sel.Candidates) != 0 || len(sel.UnmatchedPaths) != 1 {
		t.Fatalf("unmatched selection=%+v", sel)
	}
}

// Every case that names the same argument path is selected; a first match must
// not consume the hint for later cases.
func TestSelectionKeepsAllCasesForASharedArgumentPath(t *testing.T) {
	doc := catalogDocument{
		Readme: "README_A.md",
		Cases: []catalogCase{
			{ID: "one", Cwd: ".", Argv: []string{"go", "run", "./cmd/tei", "-workspace", "examples/shared"}},
			{ID: "two", Cwd: ".", Argv: []string{"go", "run", "./cmd/tei", "-workspace", "examples/shared"}},
			{ID: "three", Cwd: ".", Argv: []string{"go", "run", "./cmd/tei", "-workspace", "examples/shared"}},
		},
	}
	sel := selectPaths([]catalogDocument{doc}, []string{"examples/shared/unit.tei"})
	if len(sel.Candidates) != 3 {
		t.Fatalf("shared path did not select every case: %+v", sel)
	}
	ids := map[string]bool{}
	for _, c := range sel.Candidates {
		ids[c.CaseID] = true
	}
	if !ids["one"] || !ids["two"] || !ids["three"] {
		t.Fatalf("missing case in %+v", sel.Candidates)
	}
}

// The case argument paths are resolved against the case cwd, so a case that
// runs from a subdirectory still names the same repository file.
func TestArgumentPathsResolveAgainstCaseCwd(t *testing.T) {
	doc := catalogDocument{
		Readme: "README_A.md",
		Cases: []catalogCase{
			{ID: "file-from-subdir", Cwd: "examples/nested", Argv: []string{"go", "run", "./tool", "semantic/unit.tei"}},
			{ID: "dir-from-subdir", Cwd: "examples/nested", Argv: []string{"go", "run", "./tool", "semantic"}},
		},
	}
	sel := selectPaths([]catalogDocument{doc}, []string{"examples/nested/semantic/unit.tei"})
	if len(sel.Candidates) != 2 {
		t.Fatalf("cwd-relative arguments not resolved: %+v", sel)
	}
	bases := map[string]string{}
	for _, c := range sel.Candidates {
		bases[c.CaseID] = c.Basis
	}
	if bases["file-from-subdir"] != "argv-path" || bases["dir-from-subdir"] != "argv-dir" {
		t.Fatalf("bases=%v", bases)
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

// A case may be named by several hints. Each basis is a candidate entry, but the
// case to re-verify appears exactly once in selection.cases.
func TestSelectionListsEachSelectedCaseOnce(t *testing.T) {
	doc := catalogDocument{
		Readme: "README_A.md",
		Constraints: []catalogConstraint{
			{ID: "C1", Statement: "d", Provenance: "[x](README_A.md#L1)"},
		},
		Cases: []catalogCase{{
			ID: "dual", Constraint: "C1", Cwd: ".",
			Argv: []string{"go", "run", "./cmd/tei", "-workspace", "README_A.md"},
		}},
	}
	sel := selectPaths([]catalogDocument{doc}, []string{"README_A.md"})
	if len(sel.Candidates) != 2 || len(sel.Cases) != 1 || len(sel.NotSelected) != 0 {
		t.Fatalf("selection=%+v", sel)
	}
	if sel.Cases[0].Readme != doc.Readme || sel.Cases[0].CaseID != "dual" {
		t.Fatalf("distinct case list is wrong: %+v", sel.Cases)
	}
}

// A case matched by both the README path and its provenance link is one case
// for verification: it must appear once in cases and never in notSelected.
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

// A design-asset change under a Workspace that a case invokes selects that case
// even when no provenance link names the changed file.
func TestArgumentPathSelectionOnShippedProjectIndexExample(t *testing.T) {
	root := repoRoot(t)
	docs, err := discoverReadmes(root)
	if err != nil {
		t.Fatal(err)
	}
	changed := "examples/project-index/nested/semantic/customer/customer.tei"
	var out bytes.Buffer
	if err := writeCatalog(&out, root, docs, 60, nil, []string{changed}, false); err != nil {
		t.Fatal(err)
	}
	var plan struct{ Selection pathSelection }
	if err := json.Unmarshal(out.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{
		"I3-nested-reading-order-and-reference": true,
		"I4-unknown-feature-is-refused":         true,
		"I5-customer-impact-source-location":    true,
	}
	if len(plan.Selection.Candidates) != len(want) {
		t.Fatalf("candidates=%+v", plan.Selection.Candidates)
	}
	for _, c := range plan.Selection.Candidates {
		if c.Readme != "examples/project-index/README.md" || c.Basis != "argv-dir" || !want[c.CaseID] {
			t.Fatalf("unexpected candidate: %+v", c)
		}
		delete(want, c.CaseID)
	}
	if len(want) != 0 {
		t.Fatalf("missing candidates: %v", want)
	}
	for _, c := range plan.Selection.NotSelected {
		if c.Readme == "examples/project-index/README.md" && (c.CaseID == "I3-nested-reading-order-and-reference" || c.CaseID == "I4-unknown-feature-is-refused" || c.CaseID == "I5-customer-impact-source-location") {
			t.Fatalf("selected case leaked into notSelected: %+v", c)
		}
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
	provenance := false
	for _, c := range got.Selection.Candidates {
		if c.ChangedPath != "examples/project-index/nested/semantic/sales/capability.tei" {
			t.Fatalf("candidate names a different path: %+v", c)
		}
		if c.CaseID == "I5-customer-impact-source-location" && c.Basis == "provenance-link" {
			provenance = true
		}
	}
	if !provenance {
		t.Fatalf("the explicit provenance link did not select I5: %+v", got.Selection)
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
	seenCases := map[string]bool{}
	for _, c := range got.Selection.Candidates {
		seenCases[c.Readme+"/"+c.CaseID] = true
	}
	for _, c := range got.Selection.NotSelected {
		seenCases[c.Readme+"/"+c.CaseID] = true
	}
	if len(seenCases) != total {
		t.Fatalf("selected and notSelected cover %d cases, want %d", len(seenCases), total)
	}
	if len(got.Selection.Cases) != len(seenCases)-len(got.Selection.NotSelected) {
		t.Fatalf("cases=%d notSelected=%d candidates=%d, want distinct selected cases", len(got.Selection.Cases), len(got.Selection.NotSelected), len(got.Selection.Candidates))
	}
	counted := 0
	for _, c := range got.Selection.Cases {
		if c.CaseID == "I5-customer-impact-source-location" {
			counted++
		}
	}
	if counted != 1 {
		t.Fatalf("I5 appears %d times in selection.cases, want exactly once: %+v", counted, got.Selection.Cases)
	}
	if len(got.Selection.Candidates) < 3 {
		t.Fatalf("argument paths of the nested workspace did not select cases: %+v", got.Selection.Candidates)
	}
}
