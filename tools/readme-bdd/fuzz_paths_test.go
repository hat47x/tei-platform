package main

import (
	"strings"
	"testing"
)

func validBasis(basis string) bool {
	switch basis {
	case "readme", "provenance-link", "argv-path", "argv-dir":
		return true
	}
	return false
}

// The accepted form of -changed-path is a normalized repository-relative slash
// path: accepted input never keeps a backslash, never escapes the repository,
// and normalizing twice changes nothing.
func FuzzNormalizeChangedPathIsIdempotentAndContained(f *testing.F) {
	for _, seed := range []string{
		"examples/project-index/README.md",
		`examples\project-index\README.md`,
		"../outside",
		"/absolute",
		`C:\absolute`,
		`\\server\share\file`,
		"a/../b",
		"a//b",
		".",
		"",
		"examples/nested/semantic/customer/customer.tei",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, input string) {
		p, err := normalizeChangedPath(input)
		if err != nil {
			return
		}
		if !validRepoPath(p) {
			t.Fatalf("normalized %q is not a repository-relative path: %q", input, p)
		}
		if strings.ContainsAny(p, "\\\r\n\x00") || strings.HasPrefix(p, "/") {
			t.Fatalf("normalized %q kept a refused character: %q", input, p)
		}
		for _, part := range strings.Split(p, "/") {
			if part == "." || part == ".." {
				t.Fatalf("normalized %q kept a traversal segment: %q", input, p)
			}
		}
		again, err := normalizeChangedPath(p)
		if err != nil || again != p {
			t.Fatalf("normalization is not idempotent: %q -> %q -> %q (%v)", input, p, again, err)
		}
	})
}

// Selection is a name-level join: every candidate names the changed path, uses a
// known basis, and cases/notSelected stay disjoint and complete over the input.
func FuzzSelectionJoinsNamesOnly(f *testing.F) {
	f.Add("examples/shared", "go run ./tool -workspace examples/shared")
	f.Add("examples/shared/unit.tei", "go run ./tool examples/shared")
	f.Add("outside/absent.tei", "go run ./tool")
	f.Add("README.md", "-workspace README.md")
	f.Fuzz(func(t *testing.T, changed string, argvLine string) {
		if len(changed) > 512 || len(argvLine) > 512 {
			t.Skip()
		}
		normalized, err := normalizeChangedPath(changed)
		if err != nil {
			return
		}
		doc := catalogDocument{
			Readme: "README_A.md",
			Cases: []catalogCase{{
				ID: "probe", Cwd: ".", Argv: strings.Fields(argvLine),
			}},
		}
		sel := selectPaths([]catalogDocument{doc}, []string{changed})
		if sel == nil {
			t.Fatalf("selection is nil for a non-empty changed list")
		}
		for _, c := range sel.Candidates {
			if c.Readme != doc.Readme || c.CaseID != "probe" || c.ChangedPath != normalized || !validBasis(c.Basis) {
				t.Fatalf("candidate is not a name-level join: %+v normalized=%q", c, normalized)
			}
		}
		if len(sel.Cases)+len(sel.NotSelected) != 1 || len(sel.Cases) > 1 || len(sel.NotSelected) > 1 {
			t.Fatalf("cases=%+v notSelected=%+v", sel.Cases, sel.NotSelected)
		}
		if len(sel.Cases) == 1 && (sel.Cases[0].Readme != doc.Readme || sel.Cases[0].CaseID != "probe") {
			t.Fatalf("cases names the wrong example: %+v", sel.Cases)
		}
		if len(sel.Cases) == 1 && len(sel.Candidates) == 0 {
			t.Fatalf("a selected case has no candidate basis: %+v", sel)
		}
		if len(sel.Candidates) > 0 && len(sel.Cases) != 1 {
			t.Fatalf("a candidate did not select its case: %+v", sel)
		}
		if len(sel.UnmatchedPaths) > 1 || (len(sel.UnmatchedPaths) == 1 && sel.UnmatchedPaths[0] != normalized) {
			t.Fatalf("unmatched paths are wrong: %+v normalized=%q", sel.UnmatchedPaths, normalized)
		}
	})
}
