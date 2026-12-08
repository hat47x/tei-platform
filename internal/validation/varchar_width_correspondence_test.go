package validation_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

func widthPtr(v int) *int { return &v }

// varcharWorld is one Data with a varchar attribute that states a maximum
// length, plus one Persistence Mapping whose column width is left to the test.
func varcharWorld(attributeWidth, columnWidth *int) ir.World {
	return ir.World{
		Semantics: []semantic.Namespace{{
			ID: "school",
			Data: []semantic.Data{{
				ID:     "school.student",
				Symbol: "Student",
				Attributes: []semantic.Attribute{{
					ID: "school.student.code", Symbol: "code", TypeRef: "std.text",
					MaxLength: attributeWidth,
				}},
			}},
		}},
		Persistence: []persistence.Mapping{{
			ID:           "school_core.student",
			Database:     "school_core",
			SemanticData: "school.student",
			Table:        "public.students",
			Columns: []persistence.ColumnMapping{{
				Attribute: "school.student.code", Column: "code",
				Storage: persistence.StorageVarchar, Nullability: persistence.Required,
				MaxLength: columnWidth,
			}},
		}},
	}
}

// A mapping that states a width different from the attribute's max-length is
// reported. The mapping wins for the DDL, so a reader who is told only one of
// the two numbers is told something the database does not enforce.
func TestVarcharWidthMismatchIsReported(t *testing.T) {
	diagnostics := validation.ValidateVarcharWidthCorrespondence(varcharWorld(widthPtr(20), widthPtr(50)))
	if len(diagnostics) != 1 {
		t.Fatalf("diagnostics=%v, want one", codesOf(diagnostics))
	}
	if diagnostics[0].Code != "VARCHAR_WIDTH_CORRESPONDENCE" {
		t.Fatalf("code=%q", diagnostics[0].Code)
	}
	if diagnostics[0].Severity != validation.Warning {
		t.Fatalf("severity=%v, want a warning: neither declaration is wrong by itself", diagnostics[0].Severity)
	}
	if !strings.Contains(diagnostics[0].Message, "varchar(50)") ||
		!strings.Contains(diagnostics[0].Message, "max-length 20") {
		t.Fatalf("message=%q, want both numbers named", diagnostics[0].Message)
	}
}

// Agreeing widths are not reported. The normal case must stay silent or the
// warning becomes noise.
func TestAgreeingVarcharWidthsAreSilent(t *testing.T) {
	if got := validation.ValidateVarcharWidthCorrespondence(varcharWorld(widthPtr(20), widthPtr(20))); len(got) != 0 {
		t.Fatalf("diagnostics=%v, want none", codesOf(got))
	}
}

// A mapping that leaves the width open is not a disagreement: `desired-schema`
// derives it from the attribute, so the two agree by construction.
func TestOpenMappingWidthIsNotAMismatch(t *testing.T) {
	if got := validation.ValidateVarcharWidthCorrespondence(varcharWorld(widthPtr(20), nil)); len(got) != 0 {
		t.Fatalf("diagnostics=%v, want none", codesOf(got))
	}
}

// An attribute that states no length is not a disagreement with whatever the
// mapping chose: nobody stated a bound to disagree with.
func TestAttributeWithoutMaxLengthIsNotAMismatch(t *testing.T) {
	if got := validation.ValidateVarcharWidthCorrespondence(varcharWorld(nil, widthPtr(50))); len(got) != 0 {
		t.Fatalf("diagnostics=%v, want none", codesOf(got))
	}
}

// A text column carries no width, so the database cannot enforce the bound the
// attribute states. Measured: `max-length 20` onto `storage text` gives
// `pg_catalog.text`, and a 21-character value is stored. This is the case where
// the declaration is silently dropped, so it must be reported even though no two
// numbers disagree — there is no second number to compare with.
func TestMaxLengthOnATextColumnIsReported(t *testing.T) {
	world := varcharWorld(widthPtr(20), widthPtr(50))
	world.Persistence[0].Columns[0].Storage = persistence.StorageText
	got := validation.ValidateVarcharWidthCorrespondence(world)
	if len(got) != 1 {
		t.Fatalf("diagnostics=%v, want one", codesOf(got))
	}
	if got[0].Code != "MAX_LENGTH_NOT_CARRIED_BY_STORAGE" {
		t.Fatalf("code=%q", got[0].Code)
	}
	if got[0].Severity != validation.Warning {
		t.Fatalf("severity=%v, want a warning", got[0].Severity)
	}
	// The message must name both the declared bound and the storage that drops
	// it, so the author knows which of the two to change.
	if !strings.Contains(got[0].Message, "max-length 20") ||
		!strings.Contains(got[0].Message, "text") {
		t.Fatalf("message=%q, want the bound and the storage named", got[0].Message)
	}
}

// A text column whose attribute states no length is the ordinary case: no bound
// was declared, so nothing was dropped. It must stay silent.
func TestTextColumnWithoutMaxLengthIsSilent(t *testing.T) {
	world := varcharWorld(nil, nil)
	world.Persistence[0].Columns[0].Storage = persistence.StorageText
	if got := validation.ValidateVarcharWidthCorrespondence(world); len(got) != 0 {
		t.Fatalf("diagnostics=%v, want none", codesOf(got))
	}
}

// The dropped-bound warning reaches the aggregate validation output too, so
// `tei validate` reports it rather than leaving it to whoever calls this
// function directly.
func TestDroppedMaxLengthReachesTheAggregateValidation(t *testing.T) {
	world := varcharWorld(widthPtr(20), widthPtr(50))
	world.Persistence[0].Columns[0].Storage = persistence.StorageText
	found := false
	for _, diagnostic := range validation.Validate(world) {
		if diagnostic.Code == "MAX_LENGTH_NOT_CARRIED_BY_STORAGE" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("the dropped max-length did not reach the aggregate validation output")
	}
}

// The check reaches the aggregate validation output, so `tei validate` reports
// it rather than leaving it to a caller who happens to run this function.
func TestVarcharWidthMismatchReachesTheAggregateValidation(t *testing.T) {
	world := varcharWorld(widthPtr(20), widthPtr(50))
	// The aggregate runs shape checks too; this test only asks that the width
	// warning is present among them.
	found := false
	for _, diagnostic := range validation.Validate(world) {
		if diagnostic.Code == "VARCHAR_WIDTH_CORRESPONDENCE" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("the width mismatch did not reach the aggregate validation output")
	}
}

var _ = core.CanonicalID("")
