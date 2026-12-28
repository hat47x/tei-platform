package main

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"tei/internal/inspectoradapter"
)

func TestRuleDependenciesRejectInvalidArgumentsBeforeSelection(t *testing.T) {
	for _, raw := range []string{
		`{}`,
		`{"subjectKind":"semantic-data","subjectId":"sales.order"}`,
		`{"subjectKind":"semantic-validation","subjectId":null}`,
		`{"subjectKind":"semantic-validation","subjectId":""}`,
		`{"subjectKind":"semantic-validation","subjectId":" sales.order "}`,
		`{"subjectKind":"semantic-validation","subjectId":42}`,
		`{"subjectKind":"semantic-validation","subjectId":"sales.order","expectedFingerprint":null}`,
		`{"subjectKind":"semantic-validation","subjectId":"sales.order","expectedFingerprint":""}`,
		`{"subjectKind":"semantic-validation","subjectId":"sales.order","expectedFingerprint":42}`,
		`{"subjectKind":"semantic-validation","subjectId":"sales.order","workspace":"/PRIVATE"}`,
		`{"subjectKind":"semantic-validation","subjectId":"sales.order","providerId":"other"}`,
	} {
		t.Run(raw, func(t *testing.T) {
			var args map[string]json.RawMessage
			if err := json.Unmarshal([]byte(raw), &args); err != nil {
				t.Fatal(err)
			}
			calls := 0
			compose := func() (*inspectoradapter.LocalInspectorHost, error) {
				calls++
				return nil, errors.New("PRIVATE")
			}
			value, isError, err := readRuleDependencies(args, referenceWorkspace(t), compose)
			if err == nil || value != nil || isError || calls != 0 {
				t.Fatalf("invalid input reached selection: %v %v %v calls=%d", value, isError, err, calls)
			}
			_, code, _ := callRaw(t, referenceWorkspace(t), "tei_inspect_rule_dependencies", raw)
			if code != -32602 {
				t.Fatalf("invalid input RPC code=%d", code)
			}
		})
	}
}

func TestRuleDependenciesSelectionFailureIsMasked(t *testing.T) {
	args := map[string]json.RawMessage{
		"subjectKind": json.RawMessage(`"semantic-validation"`),
		"subjectId":   json.RawMessage(`"sales.order.lines.line_number_unique"`),
	}
	calls := 0
	compose := func() (*inspectoradapter.LocalInspectorHost, error) {
		calls++
		return nil, errors.New("PRIVATE")
	}
	value, isError, err := readRuleDependencies(args, referenceWorkspace(t), compose)
	if err != nil || !isError || calls != 1 {
		t.Fatalf("selection failure: %v %v calls=%d", isError, err, calls)
	}
	doc, ok := value.(envelope)
	if !ok || doc.OK || doc.Result != nil || doc.Error == nil ||
		doc.Error.Code != "INSPECTION_PROVIDER_UNAVAILABLE" ||
		doc.SchemaVersion != "tei.cli.inspect-rule-dependencies/v0" {
		t.Fatalf("unexpected failure: %+v", value)
	}
	raw, err := json.Marshal(doc)
	if err != nil || strings.Contains(string(raw), "PRIVATE") {
		t.Fatalf("unmasked failure: %s %v", raw, err)
	}
}
