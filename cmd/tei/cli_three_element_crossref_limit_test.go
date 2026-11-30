package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/threeelement"
)

// cross-reference projects four typed arrays derived from Function.Operations,
// BusinessElement.Activities.FunctionIDs and DataElement.Relations. It does NOT read
// the model document's declared `crossReferences`, and validate does not say so
// (#6472). This expectation pins the current behaviour so a reader of the design
// doc's §35.3 statement can see it is checked, and so that a change which starts
// honouring the declarations has to update the statement and this test together.

// writeProbeModel writes a model JSON to a temp file and returns its path.
func writeProbeModel(t *testing.T, model threeelement.ThreeElementModel) string {
	t.Helper()
	raw, err := json.Marshal(model)
	if err != nil {
		t.Fatalf("encode probe: %v", err)
	}
	path := filepath.Join(t.TempDir(), "probe.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatalf("write probe: %v", err)
	}
	return path
}

// runCrossReference returns the decoded result of cross-reference for a model path.
func runCrossReference(t *testing.T, modelPath string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"cross-reference", "-model", modelPath}, &out)
	if err != nil {
		t.Fatalf("cross-reference: %v", err)
	}
	if exit != 0 {
		t.Fatalf("cross-reference exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return envelope.Result
}

// A declared function-to-data reference that no Function.Operations backs is not
// projected. This is the current, documented limit.
func TestCrossReferenceDoesNotProjectUnbackedDeclarations(t *testing.T) {
	model := threeelement.NewThreeElementModel("probe", "Probe")
	model.DataElements = []threeelement.DataElement{
		{ID: "order", Name: "Order"},
	}
	model.FunctionElements = []threeelement.FunctionElement{
		{ID: "registerCustomer", Name: "Register customer",
			Operations: []threeelement.FunctionOperation{{DataID: "customer", Operations: "C"}}},
	}
	// A declaration the Function.Operations do not back.
	model.CrossReferences = []threeelement.CrossReference{{
		ID: "xref", Kind: "function-to-data",
		FromKind: "function", FromID: "registerCustomer",
		ToKind: "data", ToID: "order",
	}}

	result := runCrossReference(t, writeProbeModel(t, model))
	entries, _ := result["functionData"].([]any)
	for _, raw := range entries {
		entry, _ := raw.(map[string]any)
		if entry["functionId"] == "registerCustomer" && entry["dataId"] == "order" {
			t.Fatalf("cross-reference projected a declaration that Function.Operations do not back")
		}
	}
}

// The declaration still counts as use for unusedData, so a Data that no projection
// emits is not reported unused. The two propositions are different and this pins the
// current behaviour.
func TestUnusedDataCountsADeclaredReferenceEvenIfNoProjectionEmitsIt(t *testing.T) {
	model := threeelement.NewThreeElementModel("probe", "Probe")
	model.DataElements = []threeelement.DataElement{
		{ID: "order", Name: "Order"},
	}
	model.CrossReferences = []threeelement.CrossReference{{
		ID: "xref", Kind: "function-to-data",
		FromKind: "function", FromID: "nowhere",
		ToKind: "data", ToID: "order",
	}}

	report := threeelement.ValidateModel(model)
	for _, unused := range report.UnusedData {
		if unused == "order" {
			t.Fatalf("UnusedData reports %q as unused despite a declared cross-reference; the current behaviour counts the declaration as use", unused)
		}
	}
	// The declaration is not projected by cross-reference, which is the point: a
	// declared edge is "used" for UnusedData and absent from the projection.
	dataData, ok := runCrossReference(t, writeProbeModel(t, model))["dataData"].([]any)
	if !ok {
		// An empty array may be omitted from the JSON; absence is the same as no
		// entries for this probe.
		return
	}
	if len(dataData) != 0 {
		t.Fatalf("the probe unexpectedly produced dataData entries")
	}
}

// The design doc states the limit, so the behaviour and the sentence are changed
// together or not at all.
func TestDesignDocStatesTheCrossrefLimit(t *testing.T) {
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	for _, need := range []string{
		"`crossReferences` は `cross-reference` の投影の入力ではない",
		"投影に出ない参照が `unusedData` では「使用済み」と数えられる",
		"#6472",
	} {
		if !bytes.Contains(raw, []byte(need)) {
			t.Errorf("the design doc does not state %q", need)
		}
	}
}
