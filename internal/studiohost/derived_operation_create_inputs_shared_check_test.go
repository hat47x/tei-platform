package studiohost

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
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
	for _, valid := range []string{"", "12345", "あいうえお"} {
		if _, failure := validateDerivedCreateInputs(world, "order_entry", operation, sharedCheckInputs(map[string]any{"sales.order.code": valid})); failure != nil {
			t.Fatalf("a value within varchar(5) was refused: %q: %+v", valid, failure)
		}
	}
	for _, tooLong := range []string{"123456", "12345 ", "12345  ", "あいうえおか"} {
		failure := func() *Failure {
			_, f := validateDerivedCreateInputs(world, "order_entry", operation, sharedCheckInputs(map[string]any{"sales.order.code": tooLong}))
			return f
		}()
		if failure == nil || failure.Code != "INVALID_COMMAND_INPUT" || failure.EffectUnknown {
			t.Fatalf("varchar(5) length %q was not refused before the write: %+v", tooLong, failure)
		}
	}
}

// TestAStudioCreateRefusalNamesItsInput: the screen reports a refused value at
// its field, so the refusal says which input it is about.
func TestAStudioCreateRefusalNamesItsInput(t *testing.T) {
	loaded, err := workspace.Load(referenceWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, refused := range []string{
		"2026-12-25T09:00:00",          // no offset
		"2026-12-25T09:00:00.1234567Z", // finer than a microsecond
		"9999-12-31T23:59:59-09:00",    // UTC year 10000
		"0001-01-01T00:00:00+09:00",    // UTC year 0
	} {
		_, failure := validateDerivedCreateInputs(loaded.World, "order_entry", "order_entry.create.sales.order", map[string]any{
			"sales.order.order_id": "1", "sales.order.customer_id": "1", "sales.order.external_id": "",
			"sales.order.ordered_at": refused, "sales.order.ordered_on": "",
			"sales.order.status": "open", "sales.order.total": "10.00",
		})
		if failure == nil || failure.Code != "INVALID_COMMAND_INPUT" || failure.Input != "sales.order.ordered_at" {
			t.Fatalf("%q: failure=%+v, want a refusal that names sales.order.ordered_at", refused, failure)
		}
	}
}

// TestAStudioCreateStoresOnlyADeclaredChoice: a value of blanks reads like "no
// answer" in a dialogue, but this entrance would store the blanks.
func TestAStudioCreateStoresOnlyADeclaredChoice(t *testing.T) {
	world, operation := sharedCheckWorld(t)
	for namespace := range world.Semantics {
		for data := range world.Semantics[namespace].Data {
			attributes := world.Semantics[namespace].Data[data].Attributes
			for i := range attributes {
				if attributes[i].ID == "sales.order.code" {
					attributes[i].TypeRef = "sales.rank"
					world.Semantics[namespace].Types = append(world.Semantics[namespace].Types,
						semantic.Type{ID: "sales.rank", Symbol: "Rank", Kind: semantic.TypeAlias, Underlying: "std.text", Values: []string{"A", "B"}})
				}
			}
		}
	}
	for raw, stored := range map[string]bool{"A": true, "": true, "C": false, " ": false, "  ": false, "A ": false} {
		_, failure := validateDerivedCreateInputs(world, "order_entry", operation, sharedCheckInputs(map[string]any{"sales.order.code": raw}))
		if (failure == nil) != stored || failure != nil && failure.Input != "sales.order.code" {
			t.Errorf("%q: failure %+v, want stored %v", raw, failure, stored)
		}
	}
}

// TestAStudioCreateAsksForEveryStoredItem: the operation's own declaration names
// neither the clock nor the code, yet the entrance asks for both, so a required
// item cannot be left out without a word.
func TestAStudioCreateAsksForEveryStoredItem(t *testing.T) {
	world, operation := sharedCheckWorld(t)
	const code = "sales.order.code"
	for _, namespace := range world.Semantics {
		for _, capability := range namespace.Capabilities {
			for _, input := range capability.Inputs {
				if input.Name == "code" {
					t.Fatalf("%s now declares the code; this test needs an undeclared item", capability.ID)
				}
			}
		}
		for _, data := range namespace.Data {
			for i := range data.Attributes {
				if data.Attributes[i].ID == code {
					data.Attributes[i].Required = true
				}
			}
		}
	}
	unsent := sharedCheckInputs(nil)
	delete(unsent, code)
	for name, inputs := range map[string]map[string]any{"unsent": unsent, "empty": sharedCheckInputs(nil)} {
		if _, failure := validateDerivedCreateInputs(world, "order_entry", operation, inputs); failure == nil || failure.Input != code {
			t.Errorf("%s: failure %+v, want a refusal that names %s", name, failure, code)
		}
	}
	out, failure := validateDerivedCreateInputs(world, "order_entry", operation, sharedCheckInputs(map[string]any{code: "A"}))
	if clock, sent := out["sales.order.clock"]; failure != nil || !sent || clock != nil {
		t.Errorf("an empty undeclared item: %v sent=%t failure=%+v, want an explicit NULL", clock, sent, failure)
	}
}
