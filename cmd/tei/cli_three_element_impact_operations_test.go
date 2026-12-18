package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// A newcomer changing a Data asks "who writes this" against "who reads it".
// The CRUD edges of the impact projection name the effective operations, and
// when a declared definition replaced the Function's own operations they say
// so, because the same pair also appears as an operation edge and the two
// declarations disagree (#6113 §35.3).
func TestThreeElementImpactNamesTheEffectiveCRUDOperations(t *testing.T) {
	model := filepath.Join("..", "..", "testdata", "three-element", "order-system", "model.json")
	envelope, code := runImpact(t, "-model", model, "-subject-kind", "data", "-subject-id", "order")
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d ok=%v error=%+v", code, envelope.OK, envelope.Error)
	}
	crud := 0
	equalCrud := 0
	for _, impact := range envelope.Result.Impacts {
		if impact.Impact != "crud-definition" {
			continue
		}
		crud++
		if impact.SubjectKind == "function" && impact.SubjectID == "listOrders" && impact.Direction == "referenced-by" {
			equalCrud++
			if !strings.Contains(impact.Detail, "(read)") || strings.Contains(impact.Detail, "the declared operations replace the function's own") {
				t.Fatalf("equal CRUD and Function operations must report read without replacement: %q", impact.Detail)
			}
		}
		// The fixture's submitOrder definition states more than the Function's
		// own operations, so that CRUD edge names the effective set and replacement.
		if impact.SubjectKind != "function" || impact.SubjectID != "submitOrder" {
			continue
		}
		for _, want := range []string{"(create,read)", "the declared operations replace the function's own create"} {
			if !strings.Contains(impact.Detail, want) {
				t.Fatalf("submitOrder's CRUD detail lacks %q: %q", want, impact.Detail)
			}
		}
	}
	if crud == 0 {
		t.Fatalf("no CRUD edge was reported: %+v", envelope.Result.Impacts)
	}
	if equalCrud != 1 {
		t.Fatalf("expected exactly one listOrders CRUD edge with equal operations, got %d: %+v", equalCrud, envelope.Result.Impacts)
	}
	// The Function's own edge keeps its own words, so a reader can see the two
	// declarations are different and which one the model treats as effective.
	for _, impact := range envelope.Result.Impacts {
		if impact.Impact != "operation" || impact.SubjectID != "submitOrder" {
			continue
		}
		if !strings.Contains(impact.Detail, "create") || strings.Contains(impact.Detail, "read") {
			t.Fatalf("the operation edge does not keep its own intent: %q", impact.Detail)
		}
	}
}
