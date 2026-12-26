package studiohost

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// sharedCheckWorld adds a time kept in varchar and a varchar(5) column to the
// public reference world. They exercise the shared input check through the
// Studio create entrance.
func sharedCheckWorld(t *testing.T) (ir.World, core.CanonicalID) {
	t.Helper()
	loaded, err := workspace.Load(referenceWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	w := loaded.World
	length := 5
	for namespace := range w.Semantics {
		for data := range w.Semantics[namespace].Data {
			if w.Semantics[namespace].Data[data].ID != "sales.order" {
				continue
			}
			w.Semantics[namespace].Data[data].Attributes = append(w.Semantics[namespace].Data[data].Attributes,
				semantic.Attribute{ID: "sales.order.clock", Symbol: "clock", TypeRef: "std.time"},
				semantic.Attribute{ID: "sales.order.code", Symbol: "code", TypeRef: "std.text"})
		}
	}
	for mapping := range w.Persistence {
		if w.Persistence[mapping].SemanticData != "sales.order" {
			continue
		}
		w.Persistence[mapping].Columns = append(w.Persistence[mapping].Columns,
			persistence.ColumnMapping{Attribute: "sales.order.clock", Column: "clock", Storage: persistence.StorageVarchar, Nullability: persistence.Optional, MaxLength: &length},
			persistence.ColumnMapping{Attribute: "sales.order.code", Column: "code", Storage: persistence.StorageVarchar, Nullability: persistence.Optional, MaxLength: &length})
	}
	return w, core.CanonicalID("order_entry.create.sales.order")
}

func sharedCheckInputs(overrides map[string]any) map[string]any {
	inputs := map[string]any{
		"sales.order.order_id": "1", "sales.order.customer_id": "1", "sales.order.external_id": "",
		"sales.order.ordered_at": "2026-01-01T00:00:00+09:00", "sales.order.ordered_on": "",
		"sales.order.status": "open", "sales.order.total": "10.00",
		"sales.order.clock": "", "sales.order.code": "",
	}
	for key, value := range overrides {
		inputs[key] = value
	}
	return inputs
}

// TestTheStudioCreateEntranceUsesTheSharedCheckForTimeAndTextWidth fixes the
// entry-level consequences of the shared check: a time 9:05 is stored as its
// canonical 09:05, an optional time that is empty is NULL (not an empty
// string), and a trailing space is not counted (PostgreSQL drops it; C05 8068755203).
func TestTheStudioCreateEntranceUsesTheSharedCheckForTimeAndTextWidth(t *testing.T) {
	world, operation := sharedCheckWorld(t)
	out, failure := validateDerivedCreateInputs(world, "order_entry", operation, sharedCheckInputs(nil))
	if failure != nil {
		t.Fatalf("a complete create was refused: %+v", failure)
	}
	if got := out["sales.order.clock"]; got != nil {
		t.Fatalf("an empty optional time must be NULL, got %#v", got)
	}
	clocked, failure := validateDerivedCreateInputs(world, "order_entry", operation, sharedCheckInputs(map[string]any{"sales.order.clock": "9:05"}))
	if failure != nil {
		t.Fatalf("9:05 was refused: %+v", failure)
	}
	if got := clocked["sales.order.clock"]; got != "09:05" {
		t.Fatalf("9:05 must be stored as 09:05, got %#v", got)
	}
	for _, valid := range []string{"", "12345", "12345 ", "12345  ", "あいうえお"} {
		if _, failure := validateDerivedCreateInputs(world, "order_entry", operation, sharedCheckInputs(map[string]any{"sales.order.code": valid})); failure != nil {
			t.Fatalf("a value within varchar(5) was refused: %q: %+v", valid, failure)
		}
	}
	for _, tooLong := range []string{"123456", "あいうえおか"} {
		failure := func() *Failure {
			_, f := validateDerivedCreateInputs(world, "order_entry", operation, sharedCheckInputs(map[string]any{"sales.order.code": tooLong}))
			return f
		}()
		if failure == nil || failure.Code != "INVALID_COMMAND_INPUT" || failure.EffectUnknown {
			t.Fatalf("varchar(5) length %q was not refused before the write: %+v", tooLong, failure)
		}
	}
}

// TestTheStudioCreateEntranceKeepsTheOldMomentBehaviourUntilTheScreenReportsIt:
// C05 (8068755203) asked the Studio entrance alone to keep accepting a moment
// finer than a microsecond and a moment outside the UTC years 1..9999, while
// the shared check itself stays strict so the generated create does not widen.
// The time.Parse arm in the Studio validator is that compatibility branch.
func TestTheStudioCreateEntranceKeepsTheOldMomentBehaviourUntilTheScreenReportsIt(t *testing.T) {
	loaded, err := workspace.Load(referenceWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	const app = "order_entry"
	id := core.CanonicalID("order_entry.create.sales.order")
	base := map[string]any{
		"sales.order.order_id": "1", "sales.order.customer_id": "1", "sales.order.external_id": "",
		"sales.order.ordered_at": "2026-01-01T00:00:00+09:00", "sales.order.ordered_on": "",
		"sales.order.status": "open", "sales.order.total": "10.00",
	}
	for _, keep := range []string{
		"2026-12-25T09:00:00.1234567Z", // finer than a microsecond: old Studio rounded it in the database
		"9999-12-31T23:59:59-09:00",    // UTC year 10000
		"0001-01-01T00:00:00+09:00",    // UTC year 0
	} {
		inputs := copyInputs(base)
		inputs["sales.order.ordered_at"] = keep
		out, failure := validateDerivedCreateInputs(loaded.World, app, id, inputs)
		if failure != nil {
			t.Fatalf("C05 decided the Studio entrance keeps %q as before: %+v", keep, failure)
		}
		if out["sales.order.ordered_at"] != keep {
			t.Fatalf("the compatibility arm must pass %q through unchanged: %#v", keep, out["sales.order.ordered_at"])
		}
	}
	for _, refuse := range []string{"2026-12-25T09:00:00", "0000-01-01T00:00:00Z"} {
		inputs := copyInputs(base)
		inputs["sales.order.ordered_at"] = refuse
		if _, failure := validateDerivedCreateInputs(loaded.World, app, id, inputs); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
			t.Fatalf("the shared refusal for %q must stay: %+v", refuse, failure)
		}
	}
	// The shared check itself stays strict: the compatibility is the Studio
	// entrance's alone, so a generated create does not widen through it.
	for _, strict := range []string{
		"2026-12-25T09:00:00.1234567Z", "9999-12-31T23:59:59-09:00", "0001-01-01T00:00:00+09:00",
	} {
		if _, refusal := operations.CheckInputValue("std.datetime", nil, false, strict); refusal == nil {
			t.Fatalf("the shared CheckInputValue must keep refusing %q", strict)
		}
	}
}

// TestTheStudioCompatBranchOnlyOverridesTheMomentRefusal: the exception names
// the one shared refusal kind it may override (C09 8069449992). A later rule
// with another Code must not be bypassed by this compatibility arm.
func TestTheStudioCompatBranchOnlyOverridesTheMomentRefusal(t *testing.T) {
	const text = "2026-01-01T00:00:00.1234567Z"
	if !oldStudioMomentCompat(string(persistence.StorageDateTimeTZ), &operations.InputValueRefusal{Code: operations.InputValueNotAMoment, Detail: "x"}, text) {
		t.Fatal("the known moment refusal is not covered by the Studio compatibility arm")
	}
	for _, code := range []operations.InputValueRefusalCode{
		operations.InputValueNotANumber, operations.InputValueDoesNotFit, operations.InputValueTooLong,
	} {
		if oldStudioMomentCompat(string(persistence.StorageDateTimeTZ), &operations.InputValueRefusal{Code: code, Detail: "x"}, text) {
			t.Fatalf("refusal code %q was overridden by the moment compatibility arm", code)
		}
	}
	if oldStudioMomentCompat(string(persistence.StorageDecimal), &operations.InputValueRefusal{Code: operations.InputValueNotAMoment, Detail: "x"}, text) {
		t.Fatal("the compatibility arm must stay on the datetime storage")
	}
	if oldStudioMomentCompat(string(persistence.StorageDateTimeTZ), &operations.InputValueRefusal{Code: operations.InputValueNotAMoment, Detail: "x"}, "2026-01-01T00:00:00") {
		t.Fatal("an offset-less value must not be covered by the compatibility arm")
	}
}
