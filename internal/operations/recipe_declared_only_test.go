package operations

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/database"
	"tei/internal/ir"
)

// recipeWorldWithNoteDeclaration is recipeWorld with one declaration added: a
// record pattern on the keyless sales.note. The derivation reports a list and a
// read gap for note, so the pattern has no derived read operation to replace and
// the surface lists it as a declared-only read.
func recipeWorldWithNoteDeclaration() ir.World {
	world := recipeWorld()
	world.Applications[0].Patterns = append(world.Applications[0].Patterns,
		application.Pattern{ID: "order_entry.note_record", Kind: application.PatternRecord, Data: "sales.note"})
	return world
}

// recipeWorldWithWriteOnlySalesAlias is recipeWorld with the sales alias made
// write-only. The keyless sales.note then derives no list (a conflict gap) and
// no write (a missing-key gap), so the derivation carries nothing for it; the
// declared-only record pattern must not be read as carried either.
func recipeWorldWithWriteOnlySalesAlias() ir.World {
	world := recipeWorldWithNoteDeclaration()
	for i := range world.Applications[0].Databases {
		if world.Applications[0].Databases[i].Alias == "sales" {
			world.Applications[0].Databases[i].Access = database.AccessWrite
		}
	}
	return world
}

// TestADeclaredOnlyOperationIsNotCarried fixes R1 of #8608: a record declaration
// on keyless sales.note leaves the composition with the derived list only and
// the state partial. The declared read is design intent, reported under
// declarations and its gap, not counted in operations (W3-F1).
func TestADeclaredOnlyOperationIsNotCarried(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorldWithNoteDeclaration(), "order_entry")
	note := compositionOf(t, report, "sales.note")
	if want := []string{"list"}; !reflect.DeepEqual(note.Operations, want) {
		t.Fatalf("sales.note operations = %v, want %v: the record declaration is not carried", note.Operations, want)
	}
	if len(note.OperationIDs) != 1 {
		t.Fatalf("sales.note operationIds = %v, want only the derived list", note.OperationIDs)
	}
	if note.State != CompositionPartial {
		t.Fatalf("sales.note state = %q, want partial: list is carried but read is not", note.State)
	}
	// The declaration is kept, with its own gap: a declared-only operation is
	// reported as design intent, never dropped.
	var declared bool
	for _, declaration := range note.Declarations {
		if declaration.Pattern == "order_entry.note_record" {
			declared = true
		}
	}
	if !declared {
		t.Fatalf("sales.note declarations = %+v, want the record pattern", note.Declarations)
	}
	var readGap bool
	for _, gap := range note.Gaps {
		if gap.Kind == "read" {
			readGap = true
		}
	}
	if !readGap {
		t.Fatalf("sales.note gaps = %+v, want the read gap the declaration could not replace", note.Gaps)
	}
	// The other compositions are the derivation's own: order 4, order_line 4,
	// customer 2, note 1.
	if report.Summary.Operations != 11 {
		t.Fatalf("operations = %d, want 11 (a declared-only operation is not counted)", report.Summary.Operations)
	}
	if report.Summary.Usable != 3 || report.Summary.Partial != 1 {
		t.Fatalf("states = usable %d partial %d, want 3/1: note stays partial", report.Summary.Usable, report.Summary.Partial)
	}
}

// TestAWriteOnlyAliasWithoutAKeyIsBlocked fixes R2 of #8608: under a write-only
// alias a keyless Data carries no operation at all, so the composition is
// blocked. The declaration and the gaps stay; the composition itself does not
// disappear.
func TestAWriteOnlyAliasWithoutAKeyIsBlocked(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorldWithWriteOnlySalesAlias(), "order_entry")
	var note *DataComposition
	for i := range report.Compositions {
		if report.Compositions[i].Data == "sales.note" {
			note = &report.Compositions[i]
		}
	}
	if note == nil {
		t.Fatalf("sales.note is missing from %+v; a composition with no carried operation is still reported", report.Compositions)
	}
	if len(note.Operations) != 0 || len(note.OperationIDs) != 0 {
		t.Fatalf("sales.note operations=%v ids=%v, want none: nothing is carried", note.Operations, note.OperationIDs)
	}
	if note.State != CompositionBlocked {
		t.Fatalf("sales.note state = %q, want blocked", note.State)
	}
	if len(note.Declarations) == 0 {
		t.Fatalf("sales.note declarations = %+v, want the record pattern kept", note.Declarations)
	}
	if len(note.Gaps) == 0 {
		t.Fatalf("sales.note gaps = %+v, want the derivation gaps kept", note.Gaps)
	}
	if report.Summary.Blocked != 1 {
		t.Fatalf("blocked = %d, want exactly the keyless note under the write-only alias", report.Summary.Blocked)
	}
	// A blocked composition is the only one with no carried operation, and it
	// still names the mapping that produced it.
	if !strings.Contains(note.Basis, "mapping sales_core.note") {
		t.Fatalf("basis=%q, want the mapping that produced the composition", note.Basis)
	}
}

// TestAnOverriddenOperationStaysCarried fixes R3 of #8608: a declaration that
// replaces a derived operation (origin=overridden) is carried — its replacement
// is reported beside it and the derived kind stays in operations. Only
// origin=declared is excluded.
func TestAnOverriddenOperationStaysCarried(t *testing.T) {
	report := DeriveStandardRecipes(recipeWorld(), "order_entry")
	order := compositionOf(t, report, "sales.order")
	if want := []string{"list", "read", "create", "update"}; !reflect.DeepEqual(order.Operations, want) {
		t.Fatalf("sales.order operations = %v, want %v", order.Operations, want)
	}
	if len(order.Replacements) == 0 {
		t.Fatalf("sales.order replacements = %+v, want the declared replacements", order.Replacements)
	}
}
