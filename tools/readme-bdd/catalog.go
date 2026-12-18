package main

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
)

const catalogFormat = "tei.readme-bdd.catalog/v0"

type catalogCase struct {
	ID         string   `json:"caseId"`
	Constraint string   `json:"constraint"`
	Kind       string   `json:"kind"`
	Line       int      `json:"line"`
	Cwd        string   `json:"cwd"`
	Argv       []string `json:"argv"`
	Expect     *Expect  `json:"expect,omitempty"`
}

type catalogConstraint struct {
	ID         string `json:"id"`
	Statement  string `json:"statement"`
	Provenance string `json:"provenance"`
}

type catalogDocument struct {
	Readme        string              `json:"readme"`
	SectionSHA256 string              `json:"sectionSha256"`
	Constraints   []catalogConstraint `json:"constraints"`
	Cases         []catalogCase       `json:"cases"`
}

// writeCatalog shares the execution parser but never starts a command.
func writeCatalog(w io.Writer, root string, paths []string, timeout int, initialErrors []readmeError, changedPaths []string, requireMatch bool) error {
	catalog := struct {
		Format    string            `json:"format"`
		Documents []catalogDocument `json:"documents"`
		Errors    []readmeError     `json:"errors"`
		Selection *pathSelection    `json:"selection,omitempty"`
	}{Format: catalogFormat, Documents: []catalogDocument{}, Errors: append([]readmeError{}, initialErrors...)}
	for _, path := range paths {
		doc, err := parseREADME(path, root, timeout)
		if err != nil {
			catalog.Errors = append(catalog.Errors, readmeError{Readme: path, Error: err.Error()})
			continue
		}
		name := doc.Path
		if rel, err := filepath.Rel(doc.Root, doc.Path); err == nil {
			name = rel
		}
		d := catalogDocument{Readme: filepath.ToSlash(name), SectionSHA256: doc.SectionSHA256}
		for _, c := range doc.Constraints {
			d.Constraints = append(d.Constraints, catalogConstraint{c.ID, c.Statement, c.Provenance})
		}
		for _, c := range doc.Cases {
			cwd := c.Cwd
			if rel, err := filepath.Rel(doc.Root, c.CwdAbs); err == nil {
				cwd = filepath.ToSlash(rel)
			}
			d.Cases = append(d.Cases, catalogCase{ID: c.CaseID, Constraint: c.Constraint, Kind: c.Kind, Line: c.Line, Cwd: cwd, Argv: append([]string(nil), c.Argv...), Expect: &c.Expect})
		}
		catalog.Documents = append(catalog.Documents, d)
	}
	catalog.Selection = selectPaths(catalog.Documents, changedPaths)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(catalog); err != nil {
		return err
	}
	if len(catalog.Errors) != 0 {
		return fmt.Errorf("catalog: %d documents could not be listed", len(catalog.Errors))
	}
	// The strict check runs only when every document parsed: a partial catalog
	// can leave a path unmatched merely because its document failed to parse.
	if requireMatch && catalog.Selection != nil && len(catalog.Selection.UnmatchedPaths) != 0 {
		return fmt.Errorf("catalog: %d changed paths matched no documented example: %s", len(catalog.Selection.UnmatchedPaths), strings.Join(catalog.Selection.UnmatchedPaths, ", "))
	}
	return nil
}
