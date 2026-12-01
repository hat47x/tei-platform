package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The three shipped reference-corpus fixtures declare a different schema and
// carry members this command has no field for. Reading them used to fail inside
// the strict decode with PROCEDURE_LOAD_FAILED, so the refusal
// reference/business-system-design/README.md documents for them
// (PROCEDURE_SCHEMA_UNSUPPORTED) never appeared: a caller could not tell "a
// schema this command refuses" from "malformed JSON".
func TestBusinessProcedureShippedCorpusFixturesReportTheSchemaRefusal(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	for _, name := range []string{
		"order-entry-business-procedure.json",
		"order-entry-follow-up-procedure.json",
		"order-entry-procedure-reference-set.json",
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join("..", "..", "reference", "business-system-design", name)
			declared := procedureFixtureSchema(t, path)

			code, body := runBusinessProcedure(t, "-workspace", root, "-procedure", path)
			if code != 2 {
				t.Fatalf("exit=%d want 2: %s", code, body)
			}
			var envelope struct {
				Error *struct {
					Code    string `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal([]byte(body), &envelope); err != nil {
				t.Fatalf("not one envelope: %v (%s)", err, body)
			}
			if envelope.Error == nil || envelope.Error.Code != "PROCEDURE_SCHEMA_UNSUPPORTED" {
				t.Fatalf("code=%+v want PROCEDURE_SCHEMA_UNSUPPORTED: %s", envelope.Error, body)
			}
			// Both schemas must be named: the one the fixture declares and the
			// one this command reads. Naming only "unsupported" leaves a caller
			// guessing which of the shipped schemas they passed.
			for _, want := range []string{declared, businessProcedureReadSchema} {
				if !strings.Contains(envelope.Error.Message, want) {
					t.Errorf("the refusal does not name %q: %s", want, envelope.Error.Message)
				}
			}
			// The refusal must not read as an unknown member: that is the
			// misleading answer this test exists to prevent.
			if strings.Contains(envelope.Error.Message, "unknown field") {
				t.Errorf("the refusal still reads as an unknown member: %s", envelope.Error.Message)
			}
		})
	}
}

// businessProcedureReadSchema is the one schema the command reads; naming it
// here keeps the expectation readable without exporting the package constant.
const businessProcedureReadSchema = "business-procedure-model-reference-v0"

// procedureFixtureSchema reads the schema a fixture declares, tolerantly, so the
// test can assert the refusal names it back.
func procedureFixtureSchema(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var envelope struct {
		SchemaVersion string `json:"schemaVersion"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	if envelope.SchemaVersion == "" {
		t.Fatalf("%s declares no schemaVersion", path)
	}
	return envelope.SchemaVersion
}

// A file that holds a second JSON document keeps its own, different refusal:
// the schema shortcut must not hide "more than one document".
func TestBusinessProcedureMultiDocumentFileStillReportsItsOwnRefusal(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	dir := t.TempDir()
	path := filepath.Join(dir, "two.json")
	body, err := os.ReadFile(businessProcedureFixturePath())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(body, []byte(" {}")...), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out := runBusinessProcedure(t, "-workspace", root, "-procedure", path)
	if code != 2 {
		t.Fatalf("exit=%d want 2: %s", code, out)
	}
	var envelope struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if err := json.Unmarshal([]byte(out), &envelope); err != nil {
		t.Fatalf("not one envelope: %v (%s)", err, out)
	}
	if envelope.Error == nil || envelope.Error.Code != "PROCEDURE_LOAD_FAILED" {
		t.Fatalf("code=%+v want PROCEDURE_LOAD_FAILED, not the schema refusal: %s", envelope.Error, out)
	}
}

var _ = bytes.MinRead
