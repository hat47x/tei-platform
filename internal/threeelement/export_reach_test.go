package threeelement

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The package's exported API is part of TEI's own Function model: a function that
// exists but nothing calls is a declaration the implementation does not honour,
// just as an unemitted vocabulary value is. Two exports in this package are called
// by nothing at all (SortedDiagnostics, CopyDiagnostics). GenerateCRUDGaps used to
// be on this list because only its own test called it; the `crud-gaps` subcommand
// now projects it, so a declared gap is reachable from the product. AnalyzeImpact
// left the list the same way: AnalyzeChangeImpact and `impact` project it.
//
// This expectation records the current reach of every exported function and fails
// when a new export is added with no reach, so the table cannot silently grow.

// unreachableExports lists the exports whose reach is below "used by the package or
// the product", with the reason. It may only shrink: an export that gains a caller
// must be removed here.
var unreachableExports = map[string]string{
	// Not called anywhere, including by tests.
	"SortedDiagnostics": "no caller in this package, cmd/ or tools; kept for API symmetry with Diagnostic sorting",
	"CopyDiagnostics":   "no caller in this package, cmd/ or tools; a copy helper nothing asks for",
	// Called only by their own tests (or by nothing).
	// Published for consumers; the CLI tests call it, no product code does yet.
	"OKScopes": "a read accessor for the okScope vocabulary; called by the CLI tests only",
	// UnregisteredDiagnosticCodes is the diagnose equivalent: the package tests
	// call it, and DiagnoseModel records the same answer in the report. No product
	// code read it directly yet, so it stays recorded rather than assumed reachable.
	"UnregisteredDiagnosticCodes": "a read accessor for the diagnose vocabulary; called by the package tests only",
	// DiagnosisSubjectKinds is the same shape for the subject kinds: the package
	// tests branch on it, and elementKindOf can only return a value from it. No
	// product code reads it directly yet, so it is recorded rather than assumed
	// reachable.
	"DiagnosisSubjectKinds": "a read accessor for the diagnosis subject kinds; called by the package tests only",
	// TestDataNotCoveredValues is the same shape for the generator: the package tests
	// call it, and GenerateTestData carries the same list in its answer.
	"TestDataNotCoveredValues": "a read accessor for the test-data vocabulary; called by the package tests only",
	// LoadRowSet decodes either row set shape without knowing the model. The
	// commands use DecodeRowSetFile, which also checks the keys against the model,
	// so this stays as the model-free entry for a caller that has no model yet. The
	// package tests call it; no product code does.
	"LoadRowSet":           "a model-free loader kept for callers without a model; called by the package tests only",
	"CRUDConflictStatuses": "a read accessor for the crudConflictStatus vocabulary; called by the package tests only",
	// The merge vocabularies are read accessors too: the merge result carries the
	// values, and a consumer that must branch on them reads the set here. The
	// package and CLI tests call them; no product code does yet.
	"MergeConflictKinds":      "a read accessor for the merge conflict vocabulary; called by the package tests only",
	"MergeResolutionStatuses": "a read accessor for the merge resolution vocabulary; called by the package tests only",
	"MergeStatuses":           "a read accessor for the merge status vocabulary; called by the package tests only",
	// RevisionFingerprints names the three versions a merge combined; the
	// base-guard test calls it, and no product path reports fingerprints this way.
	"RevisionFingerprints": "called by the base-guard test only; the CLI reports the merge result instead",
	// The review vocabularies are read accessors too: the aggregation carries the
	// values, and a consumer that branches on them reads the set here.
	"ReviewChoices":     "a read accessor for the review choice vocabulary; called by the package tests only",
	"ReviewConsensuses": "a read accessor for the review consensus vocabulary; called by the package tests only",
	// The claim vocabularies are read accessors too.
	"ClaimConflictKinds": "a read accessor for the claim conflict vocabulary; called by the package tests only",
	"ClaimStatuses":      "a read accessor for the claim status vocabulary; called by the package tests only",
	// The history event vocabulary is a closed set too; the package test
	// reads the set to prove it is closed and that the accessor copies it.
	"HistoryEventKinds": "a read accessor for the history event vocabulary; called by the package tests only",
	// The merge proposal's side and status vocabularies are read accessors. The
	// package tests call them; no product path branches on them yet, so they are
	// recorded here rather than left unexplained.
	"MergeProposalSides":    "a read accessor for the merge proposal side vocabulary; called by the package tests only",
	"MergeProposalStatuses": "a read accessor for the merge proposal currentness vocabulary; called by the package tests only",
}

// exportedFunctions returns the exported function and method names declared in the
// package's non-test sources, by file.
func exportedFunctions(t *testing.T, dir string) map[string][]string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	functionPattern := regexp.MustCompile(`(?m)^func ([A-Z][A-Za-z0-9_]*)`)
	methodPattern := regexp.MustCompile(`(?m)^func \([^)]*\) ([A-Z][A-Za-z0-9_]*)`)

	names := map[string][]string{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, match := range functionPattern.FindAllStringSubmatch(string(raw), -1) {
			names[match[1]] = append(names[match[1]], name)
		}
		for _, match := range methodPattern.FindAllStringSubmatch(string(raw), -1) {
			names[match[1]] = append(names[match[1]], name)
		}
	}
	return names
}

// referencesOutsidePackage reports whether the identifier is used in cmd/ or tools/,
// which is what makes an export part of the product surface.
func referencesOutsidePackage(t *testing.T, root, ident string) bool {
	t.Helper()
	for _, dir := range []string{"cmd", "tools"} {
		found := walkFor(t, filepath.Join(root, dir), "threeelement."+ident)
		if found {
			return true
		}
	}
	return false
}

// walkFor reports whether any non-test Go file under dir contains needle.
func walkFor(t *testing.T, dir, needle string) bool {
	t.Helper()
	found := false
	err := filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return nil
		}
		if strings.Contains(string(raw), needle) {
			found = true
			return filepath.SkipAll
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", dir, err)
	}
	return found
}

// referencesInPackage reports whether the identifier appears in the package's
// non-test sources beyond its own declaration line.
func referencesInPackage(t *testing.T, dir, ident string, files []string) bool {
	t.Helper()
	declaration := regexp.MustCompile(`^func (?:\([^)]*\) )?` + regexp.QuoteMeta(ident) + `\(`)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, line := range strings.Split(string(raw), "\n") {
			trimmed := strings.TrimSpace(line)
			// A doc comment names the identifier; it is not a call site.
			if strings.HasPrefix(trimmed, "//") {
				continue
			}
			if declaration.MatchString(line) {
				continue
			}
			if strings.Contains(line, ident) {
				return true
			}
		}
	}
	return false
}

// Every export is either reachable from the package/product, or listed in the
// table with a reason. A new unreachable export fails here.
func TestExportedFunctionsHaveReachOrAreRecorded(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	dir := filepath.Clean(".")
	exports := exportedFunctions(t, dir)

	var unexpected []string
	for ident, files := range exports {
		if referencesOutsidePackage(t, root, ident) {
			continue // product surface
		}
		if referencesInPackage(t, dir, ident, files) {
			continue // used inside the package
		}
		if _, ok := unreachableExports[ident]; ok {
			continue // recorded with a reason
		}
		unexpected = append(unexpected, ident)
	}
	sort.Strings(unexpected)
	if len(unexpected) > 0 {
		t.Fatalf("new exported functions with no reach and no recorded reason: %v", unexpected)
	}
}

// The table may only shrink: an export that gained a caller must be removed, or the
// table becomes a place where dead declarations hide.
func TestUnreachableExportTableHasNoStaleEntry(t *testing.T) {
	root := filepath.Clean(filepath.Join("..", ".."))
	dir := filepath.Clean(".")
	exports := exportedFunctions(t, dir)

	var stale []string
	for ident := range unreachableExports {
		if _, declared := exports[ident]; !declared {
			stale = append(stale, ident+" (no longer declared)")
			continue
		}
		if referencesOutsidePackage(t, root, ident) || referencesInPackage(t, dir, ident, exports[ident]) {
			stale = append(stale, ident+" (now has a caller)")
		}
	}
	sort.Strings(stale)
	if len(stale) > 0 {
		t.Fatalf("remove these entries from unreachableExports: %v", stale)
	}
}
