package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// crudGapsFixture writes a model where one declared function-to-data reference
// has no CRUD cell, so the command has something to report.
func crudGapsFixture(t *testing.T, dir string) string {
	t.Helper()
	model := threeelement.NewThreeElementModel("cli-gap", "CLI gap fixture")
	model.DataElements = []threeelement.DataElement{{ID: "order", Name: "Order"}}
	model.FunctionElements = []threeelement.FunctionElement{{ID: "submit", Name: "Submit"}}
	model.CrossReferences = []threeelement.CrossReference{{
		ID: "submit-order", Kind: "function-to-data",
		FromID: "submit", FromKind: "function", ToID: "order", ToKind: "data",
		Directed: true,
	}}
	encoded, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "model.json")
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The subcommand reports the gap the model declares, with the reference that
// implies it. The expectation is written from the fixture, not from the output.
func TestThreeElementCRUDGapsReportsADeclaredGap(t *testing.T) {
	path := crudGapsFixture(t, t.TempDir())
	var out bytes.Buffer
	code, err := runThreeElementCommand([]string{"crud-gaps", "-model", path}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var response struct {
		SchemaVersion string `json:"schemaVersion"`
		OK            bool   `json:"ok"`
		OKScope       string `json:"okScope"`
		Result        struct {
			threeelement.CRUDGapProjection
			StructuralOK bool `json:"structuralOk"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v %s", err, out.String())
	}
	if response.SchemaVersion != "tei.cli.three-element.crud-gaps/v0" || !response.OK {
		t.Fatalf("envelope: %+v", response)
	}
	// Producing the projection is all `ok` says here; it is not a soundness or
	// acceptance claim.
	if response.OKScope != threeelement.OKScopeProjectionProducedOnly {
		t.Fatalf("okScope=%q", response.OKScope)
	}
	gaps := response.Result.Gaps
	if len(gaps) != 1 {
		t.Fatalf("gaps=%+v", gaps)
	}
	if gaps[0].FunctionID != "submit" || gaps[0].DataID != "order" {
		t.Fatalf("reported the wrong cell: %+v", gaps[0])
	}
	if gaps[0].Missing != "CRUD" {
		t.Fatalf("Missing=%q, want CRUD for a pair with no definition", gaps[0].Missing)
	}
	if response.Result.ModelFingerprint == "" {
		t.Fatal("the projection carries no model fingerprint")
	}
	// The inner document carries its own version beside the CLI envelope's, the
	// same way diff and the other projections do. A reader that parses only
	// `result` needs it to know which shape it got.
	if response.Result.SchemaVersion != "tei.three-element.crud-gaps/v0" {
		t.Fatalf("result.schemaVersion=%q", response.Result.SchemaVersion)
	}
}

// An empty gaps list must say what it established. A consumer that branches on
// len(gaps)==0 without reading EmptyMeans would take "no declared gap" for "the
// model is complete".
func TestThreeElementCRUDGapsExplainsAnEmptyList(t *testing.T) {
	// The shipped self-model covers every declared reference.
	path := filepath.Join("..", "..", "testdata", "three-element", "tei-self-model", "model.json")
	var out bytes.Buffer
	code, err := runThreeElementCommand([]string{"crud-gaps", "-model", path}, &out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var response struct {
		OK     bool `json:"ok"`
		Result struct {
			threeelement.CRUDGapProjection
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &response); err != nil {
		t.Fatalf("decode: %v %s", err, out.String())
	}
	if len(response.Result.Gaps) != 0 {
		t.Skipf("the shipped model now declares a gap; this test needs a clean fixture: %+v", response.Result.Gaps)
	}
	if response.Result.EmptyMeans == "" {
		t.Fatal("an empty gaps list was returned without saying what it means")
	}
	if len(response.Result.NotCovered) == 0 || len(response.Result.AuthorityLimits) == 0 {
		t.Fatalf("the projection dropped its non-claims: %+v", response.Result)
	}
}

// A missing -model is a usage error, not an empty answer.
func TestThreeElementCRUDGapsRequiresAModel(t *testing.T) {
	var out bytes.Buffer
	code, err := runThreeElementCommand([]string{"crud-gaps"}, &out)
	if err != nil || code != 2 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("INVALID_ARGUMENT")) {
		t.Fatalf("body=%s", out.String())
	}
}

// The discovery table has to advertise the subcommand and its required flag, or
// a caller cannot find the grammar.
func TestThreeElementCRUDGapsIsAdvertised(t *testing.T) {
	var found bool
	for _, sub := range threeElementSubcommands {
		if sub.Name != "crud-gaps" {
			continue
		}
		found = true
		if len(sub.RequiredFlags) != 1 || sub.RequiredFlags[0] != "model" {
			t.Fatalf("requiredFlags=%v", sub.RequiredFlags)
		}
		if sub.Output != "tei.cli.three-element.crud-gaps/v0" {
			t.Fatalf("output=%q", sub.Output)
		}
	}
	if !found {
		t.Fatal("crud-gaps is not in the discovery table")
	}
}
