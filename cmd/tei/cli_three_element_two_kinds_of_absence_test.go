package main

import (
	"bytes"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// Issue #6676: the self-model's `nullable: true` covers two different behaviours.
// A bool tagged omitempty is OMITTED from the object entirely; a nil slice without
// omitempty is PRESENT with a null value. A consumer that reads both as "nullable"
// cannot tell a version difference from an empty collection.
//
// These expectations pin the two behaviours as measured, so the documentation
// cannot drift from what the encoder does, and so a future change to either tag
// shows up here rather than silently changing what `nullable` means.

// probeModel is the minimal model that produces both kinds of absence.
func probeModel(t *testing.T) string {
	t.Helper()
	path := t.TempDir() + "/presence-probe.json"
	model := `{
  "schemaVersion": "tei.three-element.model/v0",
  "modelId": "presence-probe",
  "name": "Presence probe",
  "effect": "read-only",
  "dataElements": [
    {"id": "a", "name": "A",
     "attributes": [{"id": "x", "name": "X", "type": "text"}],
     "relations": [{"id": "r1", "targetId": "b", "kind": "one-to-many"}]},
    {"id": "b", "name": "B"}
  ],
  "functionElements": [
    {"id": "f", "name": "F", "operations": [{"dataId": "a", "operations": "R"}]}
  ],
  "businessElements": [
    {"id": "biz", "name": "Biz", "role": "actor",
     "activities": [{"id": "act", "name": "Act"}]}
  ],
  "crossReferences": []
}
`
	if err := os.WriteFile(path, []byte(model), 0o600); err != nil {
		t.Fatalf("write probe model: %v", err)
	}
	return path
}

// runProbe runs one subcommand against the probe model and returns the decoded
// plain map, so the test can tell "key absent" from "value null".
func runProbe(t *testing.T, args ...string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(args, &out)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("%v exited %d: %s", args, exit, out.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(out.Bytes(), &payload); err != nil {
		t.Fatalf("%v produced invalid JSON: %v", args, err)
	}
	result, _ := payload["result"].(map[string]any)
	if result == nil {
		t.Fatalf("%v produced no result object", args)
	}
	return result
}

// A bool tagged omitempty is absent from the object when false.
func TestOmitemptyBoolIsAbsentNotNUll(t *testing.T) {
	path := probeModel(t)
	result := runProbe(t, "cross-reference", "-model", path)

	dataData, _ := result["dataData"].([]any)
	if len(dataData) == 0 {
		t.Fatalf("cross-reference produced no dataData entries")
	}
	entry, _ := dataData[0].(map[string]any)
	if entry == nil {
		t.Fatalf("the first dataData entry is not an object")
	}

	if _, present := entry["directed"]; present {
		t.Fatalf("directed is present; the probe expects a false value to be omitted, which is the behaviour #6676 records. If the tag changed, update §34.2b as well")
	}
}

// A nil slice without omitempty is present with a null value.
func TestNilSliceWithoutOmitemptyIsPresentAsNull(t *testing.T) {
	path := probeModel(t)
	result := runProbe(t, "validate", "-model", path)

	value, present := result["diagnostics"]
	if !present {
		t.Fatalf("diagnostics is absent; a nil slice without omitempty must be present as null, which is the behaviour #6676 records")
	}
	if value != nil {
		t.Fatalf("diagnostics is %v; the probe declares no diagnostics, so a nil slice must decode as null", value)
	}
}

// The two behaviours are DIFFERENT, which is the whole point of #6676: one flag
// cannot describe both.
func TestTheTwoKindsOfAbsenceDiffer(t *testing.T) {
	path := probeModel(t)

	crossRef := runProbe(t, "cross-reference", "-model", path)
	dataData, _ := crossRef["dataData"].([]any)
	if len(dataData) == 0 {
		t.Fatalf("cross-reference produced no dataData entries")
	}
	entry := dataData[0].(map[string]any)
	_, fieldPresent := entry["directed"]

	validate := runProbe(t, "validate", "-model", path)
	_, keyPresent := validate["diagnostics"]

	if fieldPresent == keyPresent {
		t.Fatalf("both kinds of absence behave the same (present=%v); #6676 depends on their differing, so the preconditions changed", fieldPresent)
	}
}

// The design doc records the distinction and cites the issue.
func TestDesignDocRecordsTheTwoKindsOfNullable(t *testing.T) {
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	doc := string(raw)

	for _, need := range []struct {
		text string
		why  string
	}{
		{"#6676", "the issue number must be cited"},
		{"キーが丸ごと消える", "the omitted-key case must be described"},
		{"キーは在り、値が `null`", "the present-null case must be described"},
		{"どちらを意味するかを書く欄が無い", "the missing expressor must be stated"},
	} {
		if !strings.Contains(doc, need.text) {
			t.Errorf("the design doc does not record %q (%s)", need.text, need.why)
		}
	}
}
