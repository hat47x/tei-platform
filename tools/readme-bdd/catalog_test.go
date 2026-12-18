package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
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
	if err := writeCatalog(&out, root, []string{path}, 60, nil, nil); err != nil {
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
	if err := writeCatalog(&out, root, []string{filepath.Join(root, "absent.md")}, 60, nil, nil); err == nil {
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
