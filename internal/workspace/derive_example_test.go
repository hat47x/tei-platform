package workspace

import (
	"path/filepath"
	"testing"

	"tei/internal/core"
)

// TestDeriveInputsAgainstTheRegulationExample checks the shipped example: its
// decision table states the derivation, the rules and their implementations are
// declared, and a record that states who approved what derives the input.
func TestDeriveInputsAgainstTheRegulationExample(t *testing.T) {
	loaded, err := Load(filepath.Join("..", "..", "examples", "regulation-governance"))
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	var table DecisionTable
	found := false
	for _, candidate := range loaded.DecisionTables {
		if candidate.Operator == "governance.exception_coverage" {
			table, found = candidate, true
		}
	}
	if !found {
		t.Fatal("the example states no governance.exception_coverage decision")
	}
	if len(table.Derivations) != 2 {
		t.Fatalf("derivations = %+v, want two (granted and in_period)", table.Derivations)
	}
	var grantedDerivation, periodDerivation *DecisionDerivation
	for index := range table.Derivations {
		switch table.Derivations[index].Input {
		case "exception_granted":
			grantedDerivation = &table.Derivations[index]
		case "exception_in_period":
			periodDerivation = &table.Derivations[index]
		}
	}
	if grantedDerivation == nil || periodDerivation == nil {
		t.Fatalf("derivations = %+v, want exception_granted and exception_in_period", table.Derivations)
	}
	if len(periodDerivation.Rules) != 2 {
		t.Fatalf("in_period rules = %v, want the two period rules", periodDerivation.Rules)
	}
	record := Record{
		"governance.exception.revoked_on":    "",
		"governance.exception.approved_on":   "2026-03-15",
		"governance.exception.approved_by":   "suzuki",
		"governance.exception.approver_role": "sales-manager",
		"governance.exception.required_role": "sales-manager",
		"governance.exception.requested_by":  "sato",
		"governance.exception.valid_from":    "2026-04-01",
		"governance.exception.evaluated_on":  "2026-05-01",
	}
	values, derived, err := DeriveInputs(loaded, table, record)
	if err != nil {
		t.Fatalf("derive: %v", err)
	}
	if got := values["exception_granted"]; got != "true" {
		t.Fatalf("exception_granted = %q, want true (%+v)", got, derived)
	}

	// Check the granted fact itself, independently of the period fact.
	// A future approval can precede the start date and still be ineffective
	// on the evaluation date. A late approval can precede the evaluation
	// date and still violate the condition that approval precedes the start.
	for _, tt := range []struct {
		name, approved, start, evaluated, want string
	}{
		{"approval-day", "2026-04-01", "2026-04-01", "2026-04-01", "true"},
		{"future-approval", "2026-04-01", "2026-04-01", "2026-03-31", "false"},
		{"approval-after-start", "2026-04-02", "2026-04-01", "2026-05-01", "false"},
		{"empty-evaluation", "2026-03-15", "2026-04-01", "", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			record := Record{
				"governance.exception.revoked_on":    "",
				"governance.exception.approved_on":   tt.approved,
				"governance.exception.approved_by":   "suzuki",
				"governance.exception.approver_role": "sales-manager",
				"governance.exception.required_role": "sales-manager",
				"governance.exception.requested_by":  "sato",
				"governance.exception.valid_from":    tt.start,
				"governance.exception.evaluated_on":  tt.evaluated,
			}
			values, derived, err := DeriveInputs(loaded, table, record)
			if err != nil {
				t.Fatalf("derive: %v", err)
			}
			if got := values["exception_granted"]; got != tt.want {
				t.Fatalf("exception_granted = %q, want %q (%+v)", got, tt.want, derived)
			}
		})
	}
	// Both revocation chronology and strict effectiveness are part of granted.
	// An empty retrieved value is not the same as an unread attribute.
	for _, tc := range []struct {
		name, revoked, want string
		unread              bool
	}{
		{"no-revocation", "", "true", false},
		{"revocation-before-approval", "2026-03-14", "false", false},
		{"future-revocation", "2026-06-01", "true", false},
		{"revocation-on-evaluation", "2026-05-01", "false", false},
		{"revocation-before-evaluation", "2026-04-30", "false", false},
		{"unread-revocation", "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := Record{
				"governance.exception.approved_on":   "2026-03-15",
				"governance.exception.approved_by":   "suzuki",
				"governance.exception.approver_role": "sales-manager",
				"governance.exception.required_role": "sales-manager",
				"governance.exception.requested_by":  "sato",
				"governance.exception.valid_from":    "2026-04-01",
				"governance.exception.evaluated_on":  "2026-05-01",
			}
			if !tc.unread {
				record["governance.exception.revoked_on"] = tc.revoked
			}
			values, derived, err := DeriveInputs(loaded, table, record)
			if err != nil {
				t.Fatal(err)
			}
			if got := values["exception_granted"]; got != tc.want {
				t.Fatalf("exception_granted = %q, want %q (%+v)", got, tc.want, derived)
			}
		})
	}
	// Missing participant and unread participant have different meanings.
	for _, tc := range []struct {
		name, want string
		unread     bool
	}{
		{"no-requester", "false", false},
		{"unread-requester", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := Record{
				"governance.exception.revoked_on":    "",
				"governance.exception.approved_on":   "2026-03-15",
				"governance.exception.approved_by":   "suzuki",
				"governance.exception.approver_role": "sales-manager",
				"governance.exception.required_role": "sales-manager",
				"governance.exception.valid_from":    "2026-04-01",
				"governance.exception.evaluated_on":  "2026-05-01",
			}
			if !tc.unread {
				record["governance.exception.requested_by"] = ""
			}
			values, derived, err := DeriveInputs(loaded, table, record)
			if err != nil {
				t.Fatal(err)
			}
			if got := values["exception_granted"]; got != tc.want {
				t.Fatalf("exception_granted = %q, want %q (%+v)", got, tc.want, derived)
			}
		})
	}

	// The role the approval was given in has to be the one the control asks for.
	// A control nobody could name leaves the fact open; a requester who approved
	// their own exception refutes it whatever the role is (#8412).
	for _, tc := range []struct {
		name, role, required, requester, want string
		unread                                string
	}{
		{"role-matches", "sales-manager", "sales-manager", "sato", "true", ""},
		{"role-differs", "sales-clerk", "sales-manager", "sato", "false", ""},
		{"role-empty", "", "sales-manager", "sato", "false", ""},
		{"role-empty-without-control", "", "", "sato", "false", ""},
		{"role-unread", "", "sales-manager", "sato", "", "approver_role"},
		{"no-control", "sales-manager", "", "sato", "", ""},
		{"control-unread", "sales-manager", "", "sato", "", "required_role"},
		{"no-control-but-same-person", "sales-manager", "", "suzuki", "false", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := Record{
				"governance.exception.approved_on":   "2026-03-15",
				"governance.exception.approved_by":   "suzuki",
				"governance.exception.approver_role": tc.role,
				"governance.exception.required_role": tc.required,
				"governance.exception.requested_by":  tc.requester,
				"governance.exception.revoked_on":    "",
				"governance.exception.valid_from":    "2026-04-01",
				"governance.exception.evaluated_on":  "2026-05-01",
			}
			if tc.unread != "" {
				delete(record, core.CanonicalID("governance.exception."+tc.unread))
			}
			values, derived, err := DeriveInputs(loaded, table, record)
			if err != nil {
				t.Fatal(err)
			}
			if got := values["exception_granted"]; got != tc.want {
				t.Fatalf("exception_granted = %q, want %q (%+v)", got, tc.want, derived)
			}
		})
	}

	// The period fact is independent of granted. A known false boundary
	// refutes the conjunction even when the other boundary is absent or unread.
	for _, tc := range []struct {
		name, from, to, asOf, want string
		unread                     string
	}{
		{"period-inside", "2026-04-01", "2026-06-30", "2026-05-01", "true", ""},
		{"period-start", "2026-04-01", "2026-06-30", "2026-04-01", "true", ""},
		{"period-end", "2026-04-01", "2026-06-30", "2026-06-30", "true", ""},
		{"period-before-known-start", "2026-04-01", "", "2026-03-31", "false", ""},
		{"period-after-known-end", "", "2026-06-30", "2026-07-01", "false", ""},
		{"period-missing-end", "2026-04-01", "", "2026-04-01", "", ""},
		{"period-missing-start", "", "2026-06-30", "2026-06-30", "", ""},
		{"period-both-missing", "", "", "2026-05-01", "", ""},
		{"period-missing-evaluation", "2026-04-01", "2026-06-30", "", "", ""},
		{"period-before-start-unread-end", "2026-04-01", "", "2026-03-31", "false", "valid_to"},
		{"period-after-end-unread-start", "", "2026-06-30", "2026-07-01", "false", "valid_from"},
		{"period-unread-end", "2026-04-01", "", "2026-04-01", "", "valid_to"},
		{"period-unread-start", "", "2026-06-30", "2026-06-30", "", "valid_from"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			record := Record{
				"governance.exception.approved_on":   "2026-03-15",
				"governance.exception.approved_by":   "suzuki",
				"governance.exception.approver_role": "sales-manager",
				"governance.exception.required_role": "sales-manager",
				"governance.exception.requested_by":  "sato",
				"governance.exception.revoked_on":    "",
				"governance.exception.valid_from":    tc.from,
				"governance.exception.valid_to":      tc.to,
				"governance.exception.evaluated_on":  tc.asOf,
			}
			if tc.unread != "" {
				delete(record, core.CanonicalID("governance.exception."+tc.unread))
			}
			values, derived, err := DeriveInputs(loaded, table, record)
			if err != nil {
				t.Fatal(err)
			}
			got, present := values["exception_in_period"]
			if got != tc.want || present != (tc.want != "") {
				t.Fatalf("period = %q present=%v, want %q (%+v)", got, present, tc.want, derived)
			}
		})
	}
}
