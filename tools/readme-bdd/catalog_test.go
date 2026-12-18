package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestCatalogListsDeclarationsDespiteUnrunnableCommand(t *testing.T) {
	root := t.TempDir()
	path := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "unrunnable", "constraint": "C1", "kind": "error",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"deliberately wrong"}},
	}))
	t.Setenv("PATH", "")
	var out bytes.Buffer
	if err := writeCatalog(&out, root, []string{path}, 60, nil, nil, false); err != nil {
		t.Fatal(err)
	}
	var result struct {
		Format    string
		Documents []struct {
			Readme        string
			SectionSHA256 string
			Constraints   []struct {
				ID         string
				Provenance string
			}
			Cases []struct {
				ID         string   `json:"caseId"`
				Constraint string   `json:"constraint"`
				Kind       string   `json:"kind"`
				Line       int      `json:"line"`
				Cwd        string   `json:"cwd"`
				Argv       []string `json:"argv"`
				Expect     *Expect  `json:"expect"`
			}
		}
		Errors []readmeError
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Format != "tei.readme-bdd.catalog/v0" || len(result.Documents) != 1 || result.Errors == nil || len(result.Errors) != 0 {
		t.Fatalf("wrong envelope: %s", &out)
	}
	d := result.Documents[0]
	if d.Readme != filepath.Base(path) || len(d.SectionSHA256) != 64 || len(d.Constraints) != 1 || d.Constraints[0].ID != "C1" || d.Constraints[0].Provenance == "" || len(d.Cases) != 1 {
		t.Fatalf("wrong document: %s", &out)
	}
	c := d.Cases[0]
	if c.ID != "unrunnable" || c.Constraint != "C1" || c.Kind != "error" || c.Line == 0 || c.Cwd != "." || len(c.Argv) != 2 || c.Expect == nil || len(c.Expect.StdoutContains) != 1 {
		t.Fatalf("wrong catalog candidate: %+v", c)
	}
}

func TestCatalogReportsUnreadableDocument(t *testing.T) {
	root := t.TempDir()
	var out bytes.Buffer
	if err := writeCatalog(&out, root, []string{filepath.Join(root, "absent.md")}, 60, nil, nil, false); err == nil {
		t.Fatal("unreadable document accepted")
	}
	var result struct {
		Documents []catalogDocument
		Errors    []readmeError
	}
	if err := json.Unmarshal(out.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Documents == nil || len(result.Documents) != 0 || len(result.Errors) != 1 {
		t.Fatalf("wrong error envelope: %s", &out)
	}
}

// Strict matching is a coverage gate for an adoption or replacement change:
// every supplied path must be named by at least one documented example. The
// catalog is still emitted so the caller can read the unmatched paths.
func TestCatalogStrictMatchRequiresEveryChangedPathToBeNamed(t *testing.T) {
	root := t.TempDir()
	p := writeTestReadme(t, root, "C1", mustCase(t, map[string]any{
		"format": caseFormat, "caseId": "probe", "constraint": "C1", "kind": "normal",
		"argv": []string{"go", "version"}, "expect": map[string]any{"exitCode": 0, "stdoutContains": []string{"go version"}},
	}))
	named := filepath.Base(p)
	var matched bytes.Buffer
	if err := writeCatalog(&matched, root, []string{p}, 60, nil, []string{named}, true); err != nil {
		t.Fatalf("strict match refused a named path: %v", err)
	}

	var unmatched bytes.Buffer
	err := writeCatalog(&unmatched, root, []string{p}, 60, nil, []string{named, "absent.tei"}, true)
	if err == nil || !strings.Contains(err.Error(), "matched no documented example") || !strings.Contains(err.Error(), "absent.tei") {
		t.Fatalf("strict match accepted an unnamed path: %v", err)
	}
	var plan struct{ Selection pathSelection }
	if err := json.Unmarshal(unmatched.Bytes(), &plan); err != nil {
		t.Fatalf("strict failure must still emit the plan: %v", err)
	}
	if len(plan.Selection.UnmatchedPaths) != 1 || plan.Selection.UnmatchedPaths[0] != "absent.tei" {
		t.Fatalf("plan does not name the unmatched path: %+v", plan.Selection)
	}

	var lenient bytes.Buffer
	if err := writeCatalog(&lenient, root, []string{p}, 60, nil, []string{"absent.tei"}, false); err != nil {
		t.Fatalf("non-strict catalog refused an unmatched path: %v", err)
	}
}

// A partial catalog can leave a path unmatched just because its document failed
// to parse. The parse failure is the reason, so strict mode must report it and
// must not blame the path.
func TestCatalogStrictMatchReportsParseFailureFirst(t *testing.T) {
	root := t.TempDir()
	var out bytes.Buffer
	err := writeCatalog(&out, root, []string{filepath.Join(root, "absent.md")}, 60, nil, []string{"absent.tei"}, true)
	if err == nil || strings.Contains(err.Error(), "matched no documented example") || !strings.Contains(err.Error(), "could not be listed") {
		t.Fatalf("strict mode blamed the path instead of the parse failure: %v", err)
	}
}
