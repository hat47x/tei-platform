package main

import (
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/database"
)

func dbCallInputContract(inputs ...database.QueryInput) database.QueryContract {
	return database.QueryContract{Name: "find_by_id", Inputs: inputs}
}

func TestConvertDBCallInputsByDeclaredType(t *testing.T) {
	contract := dbCallInputContract(
		database.QueryInput{Name: "id", Type: "std.integer"},
		database.QueryInput{Name: "amount", Type: "std.decimal"},
		database.QueryInput{Name: "active", Type: "std.boolean"},
		database.QueryInput{Name: "ordered_on", Type: "std.date"},
		database.QueryInput{Name: "created_at", Type: "std.datetime"},
		database.QueryInput{Name: "code", Type: "std.text"},
		database.QueryInput{Name: "customer", Type: "customer.customer_id"},
	)
	inputs := map[string]any{
		"id":         int64(42),
		"amount":     "1234.5678",
		"active":     true,
		"ordered_on": "2026-12-09",
		"created_at": "2026-12-09T03:00:00Z",
		"code":       "A-1",
		"customer":   "cust-42",
	}
	converted, err := convertDBCallInputs(contract, inputs)
	if err != nil {
		t.Fatalf("valid typed inputs were refused: %v", err)
	}
	if converted["id"] != int64(42) {
		t.Fatalf("std.integer changed: %#v", converted["id"])
	}
	if converted["amount"] != "1234.5678" {
		t.Fatalf("std.decimal text changed: %#v", converted["amount"])
	}
	if converted["active"] != true {
		t.Fatalf("std.boolean changed: %#v", converted["active"])
	}
	day, ok := converted["ordered_on"].(time.Time)
	if !ok || day.Format("2006-01-02") != "2026-12-09" {
		t.Fatalf("std.date was not converted to a date instant: %#v", converted["ordered_on"])
	}
	moment, ok := converted["created_at"].(time.Time)
	if !ok || !moment.Equal(time.Date(2026, 12, 9, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("std.datetime was not converted: %#v", converted["created_at"])
	}
	if converted["code"] != "A-1" {
		t.Fatalf("std.text changed: %#v", converted["code"])
	}
	if converted["customer"] != "cust-42" {
		t.Fatalf("a custom type value was converted without a rule: %#v", converted["customer"])
	}
}

func TestConvertDBCallInputsRefusesWrongShapes(t *testing.T) {
	cases := []struct {
		name  string
		input database.QueryInput
		value any
		want  string
	}{
		{"fractional integer", database.QueryInput{Name: "id", Type: "std.integer"}, 1.5, "whole number"},
		{"binary float decimal", database.QueryInput{Name: "amount", Type: "std.decimal"}, 1.25, "binary float"},
		{"exponent decimal", database.QueryInput{Name: "amount", Type: "std.decimal"}, "1e5", "exact decimal spelling"},
		{"text boolean", database.QueryInput{Name: "active", Type: "std.boolean"}, "true", "true or false"},
		{"bad date", database.QueryInput{Name: "day", Type: "std.date"}, "2026/12/09", "YYYY-MM-DD"},
		{"bad datetime", database.QueryInput{Name: "at", Type: "std.datetime"}, "2026-12-09", "RFC3339"},
		{"number text", database.QueryInput{Name: "code", Type: "std.text"}, 42, "text"},
		{"unrepresented json", database.QueryInput{Name: "payload", Type: "std.json"}, `{"a":1}`, "no binding rule"},
		{"unknown standard", database.QueryInput{Name: "x", Type: "std.unknown"}, "x", "no binding rule"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := convertDBCallInputs(dbCallInputContract(testCase.input), map[string]any{string(testCase.input.Name): testCase.value})
			if err == nil || !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("expected refusal naming %q, got %v", testCase.want, err)
			}
		})
	}
}

func TestConvertDBCallInputsLeavesUndeclaredInputsForTheExecutorToRefuse(t *testing.T) {
	contract := dbCallInputContract(database.QueryInput{Name: "id", Type: "std.integer"})
	converted, err := convertDBCallInputs(contract, map[string]any{"id": int64(1), "extra": "x"})
	if err != nil {
		t.Fatalf("conversion failed: %v", err)
	}
	// The extra input is not completed away or mapped: the realization's
	// MapRuntimeParameters refuses it later.
	if converted["extra"] != "x" {
		t.Fatalf("an undeclared input was changed: %#v", converted)
	}
}

// An explicit JSON null is how a caller leaves an optional input out. It is not
// converted by type, and a required input refuses it by name.
func TestConvertDBCallInputsTakesAnExplicitNullOnlyForAnOptionalInput(t *testing.T) {
	for _, typeID := range []core.CanonicalID{"std.integer", "std.decimal", "std.boolean", "std.date", "std.datetime", "std.text", "std.identifier"} {
		contract := dbCallInputContract(database.QueryInput{Name: "value", Type: typeID, Nullable: true})
		converted, err := convertDBCallInputs(contract, map[string]any{"value": nil})
		if err != nil {
			t.Fatalf("%s: %v", typeID, err)
		}
		if value, ok := converted["value"]; !ok || value != nil {
			t.Fatalf("%s: explicit null became %#v", typeID, converted)
		}
		required := dbCallInputContract(database.QueryInput{Name: "value", Type: typeID})
		if _, err := convertDBCallInputs(required, map[string]any{"value": nil}); err == nil || !strings.Contains(err.Error(), "value is required") {
			t.Fatalf("%s: a required input took null: %v", typeID, err)
		}
	}
}
