package externalcall

import (
	"encoding/json"
	"testing"

	"tei/internal/operations"
)

func TestConformanceBoundaryCompleteJSON(t *testing.T) {
	for _, tt := range []struct {
		name string
		body string
		ok   bool
	}{
		{"complete", "{\"amount\":12.50} \n", true},
		{"trailing-object", "{\"amount\":12.50}{}", false},
		{"trailing-text", "{\"amount\":12.50}junk", false},
		{"null", "null", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := jsonObject([]byte(tt.body))
			if (err == nil) != tt.ok {
				t.Fatalf("jsonObject error = %v, want ok %t", err, tt.ok)
			}
		})
	}
}

func TestConformanceBoundaryNumberType(t *testing.T) {
	for _, tt := range []struct {
		body string
		ok   bool
	}{
		{"12.50", true},
		{"1", true},
		{"\"12.50\"", false},
		{"\"1\"", false},
		{"null", false},
		{"1 2", false},
	} {
		t.Run(tt.body, func(t *testing.T) {
			n, ok := jsonNumber(json.RawMessage(tt.body))
			if ok != tt.ok || (ok && string(n) != tt.body) {
				t.Fatalf("jsonNumber = %q, %t; want ok %t and original spelling", n, ok, tt.ok)
			}
			if isJSONNumber(tt.body) != tt.ok {
				t.Fatalf("isJSONNumber(%q) disagrees with expected %t", tt.body, tt.ok)
			}
		})
	}
}

func TestConformanceBoundaryInlineShape(t *testing.T) {
	for _, tt := range []struct {
		typ  string
		body string
		want ConformanceStatus
	}{
		{"array", "{}", Nonconforming},
		{"array", "[]", NotChecked},
		{"object", "[]", Nonconforming},
		{"object", "{}", NotChecked},
	} {
		t.Run(tt.typ+tt.body, func(t *testing.T) {
			field := operations.ExternalSchemaField{Name: "value", Type: tt.typ}
			got := statusFromFindings(checkRawValue(operationsContract{}, field, json.RawMessage(tt.body), 0))
			if got.Status != tt.want {
				t.Fatalf("status = %s, want %s (%+v)", got.Status, tt.want, got.Findings)
			}
		})
	}
}

func TestConformanceBoundaryReferenceDepth(t *testing.T) {
	for _, tt := range []struct {
		typ  string
		body string
	}{
		{"object", "{\"next\":{\"next\":{\"next\":{}}}}"},
		{"array", "{\"next\":[{\"next\":[{\"next\":[{}]}]}]}"},
	} {
		t.Run(tt.typ, func(t *testing.T) {
			field := operations.ExternalSchemaField{Name: "next", Type: tt.typ}
			if tt.typ == "object" {
				field.Ref = "Node"
			} else {
				field.ItemsRef = "Node"
			}
			fields := operations.ExternalSchemaFields{Schema: "Node", Type: "object", Properties: []operations.ExternalSchemaField{field}}
			contract := operationsContract{Schemas: operations.ExternalSchemas{Fields: []operations.ExternalSchemaFields{fields}}}
			got := conformanceForBody(contract, "Node", []byte(tt.body))
			if got.Status != NotChecked || len(got.Findings) != 1 || got.Findings[0].Reason != "nesting-depth-not-checked" {
				t.Fatalf("conformance = %+v; want only the nesting-depth finding", got)
			}
		})
	}
}
