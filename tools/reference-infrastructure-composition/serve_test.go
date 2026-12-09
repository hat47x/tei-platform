package main

import (
	"encoding/base64"
	"encoding/json"
	"testing"
)

func sheetRequest(t *testing.T, op string) []byte {
	t.Helper()
	raw := readFixture(t, "order-entry.sheet.json")
	req := map[string]any{"op": op, "sheet": base64.StdEncoding.EncodeToString(raw)}
	encoded, err := json.Marshal(req)
	if err != nil {
		t.Fatal(err)
	}
	return encoded
}

func TestServeDescribeListsTheGroup(t *testing.T) {
	response := handleServeLine([]byte(`{"op":"describe"}`))
	if !response.OK {
		t.Fatalf("describe was refused: %#v", response.Error)
	}
	group, ok := response.Result.(GroupDescription)
	if !ok {
		t.Fatalf("describe result is %T", response.Result)
	}
	if len(group.Generators) != 6 || len(group.Importers) != 4 {
		t.Fatalf("group surface: %d generators, %d importers", len(group.Generators), len(group.Importers))
	}
}

func TestServePlanReturnsOnePlan(t *testing.T) {
	response := handleServeLine(sheetRequest(t, "plan"))
	if !response.OK {
		t.Fatalf("plan was refused: %#v", response.Error)
	}
	result, ok := response.Result.(planResult)
	if !ok {
		t.Fatalf("plan result is %T", response.Result)
	}
	if result.Plan.ID != "order_entry" || result.PlanFingerprint == "" {
		t.Fatalf("plan result: %#v", result)
	}
}

// The protocol carries the plan as JSON on the next request, so a host can
// compose once and then ask for several generations.
func TestServeGenerateCarriesFilesAndOneRecord(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	planRaw, err := canonicalJSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	request, err := json.Marshal(map[string]any{
		"op": "generate", "plan": json.RawMessage(planRaw), "target": "aws", "generator": "terraform",
	})
	if err != nil {
		t.Fatal(err)
	}
	response := handleServeLine(request)
	if !response.OK {
		t.Fatalf("generate was refused: %#v", response.Error)
	}
	result, ok := response.Result.(serveResult)
	if !ok {
		t.Fatalf("generate result is %T", response.Result)
	}
	if len(result.Files) != 2 {
		t.Fatalf("terraform generation carried %d files", len(result.Files))
	}
	for _, f := range result.Files {
		if f.SHA256 == "" || f.Content == "" {
			t.Fatalf("file %s is incomplete: %#v", f.Path, f)
		}
	}
	if result.Record.PlanFingerprint == "" {
		t.Fatal("record has no plan fingerprint")
	}
}

func TestServeImportAndRefusals(t *testing.T) {
	cfn := []byte(`{"Resources":{"Queue":{"Type":"AWS::SQS::Queue"}}}`)
	request, err := json.Marshal(map[string]any{
		"op": "import", "format": "cloudformation", "bytes": base64.StdEncoding.EncodeToString(cfn),
	})
	if err != nil {
		t.Fatal(err)
	}
	response := handleServeLine(request)
	if !response.OK {
		t.Fatalf("import was refused: %#v", response.Error)
	}
	observation, ok := response.Result.(Observation)
	if !ok {
		t.Fatalf("import result is %T", response.Result)
	}
	if len(observation.Assets) != 1 || len(observation.Unresolved) == 0 {
		t.Fatalf("observation: %#v", observation)
	}
	for _, tc := range []struct {
		line []byte
		code string
	}{
		{[]byte(`not json`), "REQUEST_UNREADABLE"},
		{[]byte(`{"op":"launch"}`), "REQUEST_OP_UNKNOWN"},
		{[]byte(`{"op":"import","format":"cloudformation","bytes":""}`), "REQUEST_BYTES_INVALID"},
		{[]byte(`{"op":"import","format":"helm"}`), "REQUEST_BYTES_INVALID"},
	} {
		response := handleServeLine(tc.line)
		if response.OK {
			t.Fatalf("%s was accepted", tc.line)
		}
		refusal, ok := response.Error.(Refusal)
		if !ok || refusal.Code != tc.code {
			t.Fatalf("request %s: refusal = %#v, want %s", tc.line, response.Error, tc.code)
		}
	}
}
