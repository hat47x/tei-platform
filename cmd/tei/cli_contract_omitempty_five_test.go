package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// `ValidationReport` has FIVE `omitempty` fields, but the CLI contract's sentence
// said "この4つは空のときキーごと省く" — naming only
// contradictoryCrudDefinitions / opposingCrudPairs / unknownDependencies /
// sameNameConflicts. The fifth, `authorityLimits`, is the MODEL's own declaration
// copied through, so it disappears whenever the document declares none. A consumer
// reading that sentence would treat a missing authorityLimits key as an error rather
// than as "the model declared none".
//
// These expectations pin the fifth field and its behaviour.

// minimalModelWithoutLimits is a valid model that declares no authorityLimits.
const minimalModelWithoutLimits = `{
 "schemaVersion": "tei.three-element.model/v0",
 "modelId": "no-limits",
 "name": "No limits declared",
 "dataElements": [{"id": "d1", "name": "D1"}],
 "functionElements": [{"id": "f1", "name": "F1", "description": "a function"}],
 "businessElements": [{"id": "b1", "name": "B1", "role": "actor"}],
 "crossReferences": [],
 "crudDefinitions": []
}`

// The contract must name authorityLimits among the omitempty fields.
func TestCLIContractNamesAuthorityLimitsAmongTheOmittedKeys(t *testing.T) {
	row := cliContractRow(t, readFileOrFail(t, cliContractPath), "| `three-element` |")

	need := "`authorityLimits` も同じく `omitempty` である"
	if !strings.Contains(row, need) {
		t.Errorf("the contract does not say authorityLimits is omitempty; expected %q", need)
	}
	// And it must say WHY: validate copies the model's declaration.
	if !strings.Contains(row, "モデル文書が宣言した `authorityLimits` をそのまま写したもの") {
		t.Errorf("the contract does not say validate's authorityLimits comes from the model document")
	}
}

// And a model that declares none really omits the key — while the four conflict
// fields are also absent, and the always-present fields are present.
func TestValidateOmitsAuthorityLimitsWhenTheModelDeclaresNone(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "no-limits.json")
	if err := os.WriteFile(path, []byte(minimalModelWithoutLimits), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}

	raw := runThreeElementRaw(t, "validate", "-model", path)
	var envelope struct {
		Result map[string]any `json:"result"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatalf("decode validate: %v", err)
	}
	result := envelope.Result
	if result == nil {
		t.Fatalf("validate wrote no result")
	}
	if result["ok"] != true {
		t.Fatalf("the minimal model did not validate: %v", result["diagnostics"])
	}

	if _, present := result["authorityLimits"]; present {
		t.Errorf("authorityLimits is present although the model declares none; the omitempty note would be wrong")
	}

	// The four conflict fields are also omitted on a clean model.
	for _, field := range []string{"contradictoryCrudDefinitions", "opposingCrudPairs",
		"unknownDependencies", "sameNameConflicts"} {
		if _, present := result[field]; present {
			t.Errorf("%q is present on a clean model; the omitempty note would be wrong", field)
		}
	}

	// And the always-present fields really are present, so the absence above is
	// selective rather than a broken response.
	for _, field := range []string{"notCovered", "notCoveredReasons", "diagnostics", "okScope"} {
		if _, present := result[field]; !present {
			t.Errorf("%q is absent; it has no omitempty and must always be written", field)
		}
	}
}
