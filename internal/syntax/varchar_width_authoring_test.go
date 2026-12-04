package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/database/persistence"
	"tei/internal/syntax"
)

const varcharWidthFence = `persist school_core.student {
    database school_core
    semantic school.student
    table public.students
    column school.student.code -> code storage %s required
    primary-key school.student.code
}`

// A declared varchar width is captured on the physical column, and a bare
// varchar keeps carrying no width at all. The two cases are asserted together so
// a change that makes "no width" look like "width 0" fails here.
func TestParsePersistenceCapturesOptionalVarcharWidth(t *testing.T) {
	withWidth, err := syntax.NewParser(strings.Replace(varcharWidthFence, "%s", "varchar(20)", 1)).ParsePersistence()
	if err != nil {
		t.Fatalf("varchar(20) did not parse: %v", err)
	}
	if got := withWidth.Columns[0].MaxLength; got == nil || *got != 20 {
		t.Fatalf("maxLength=%v, want 20", got)
	}
	if length, ok := withWidth.Columns[0].VarcharWidth(); !ok || length != 20 {
		t.Fatalf("VarcharWidth()=(%d,%t), want (20,true)", length, ok)
	}

	bare, err := syntax.NewParser(strings.Replace(varcharWidthFence, "%s", "varchar", 1)).ParsePersistence()
	if err != nil {
		t.Fatalf("bare varchar did not parse: %v", err)
	}
	if bare.Columns[0].MaxLength != nil {
		t.Fatalf("bare varchar gained a width: %v", *bare.Columns[0].MaxLength)
	}
	if _, ok := bare.Columns[0].VarcharWidth(); ok {
		t.Fatal("bare varchar reported a width")
	}
}

// A width on a type that cannot carry one, a zero width, and a malformed suffix
// are all parse errors. Silently ignoring them would let a Source claim a width
// the database never receives.
func TestParsePersistenceRejectsInvalidVarcharWidth(t *testing.T) {
	for _, tc := range []struct {
		name   string
		suffix string
		want   string
	}{
		{"zero", "varchar(0)", "outside 1..4000"},
		{"past the shared bound", "varchar(4001)", "outside 1..4000"},
		{"missing close", "varchar(20", "varchar width must be"},
		{"empty", "varchar()", "must be digits"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := syntax.NewParser(strings.Replace(varcharWidthFence, "%s", tc.suffix, 1)).ParsePersistence()
			if err == nil {
				t.Fatalf("%q was accepted", tc.suffix)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("%q error=%v, want it to mention %q", tc.suffix, err, tc.want)
			}
		})
	}
}

// The shared bound is the narrower of the two providers' limits, so a width that
// PostgreSQL could hold but Oracle could not is refused at the Source instead of
// working on one provider and failing on the other.
func TestVarcharWidthBoundIsTheNarrowerProviderLimit(t *testing.T) {
	if persistence.MaxVarcharLength != 4000 {
		t.Fatalf("MaxVarcharLength=%d, want 4000 (Oracle's limit)", persistence.MaxVarcharLength)
	}
	column := persistence.ColumnMapping{Storage: persistence.StorageVarchar, MaxLength: intPtr(4000)}
	if err := column.ValidateVarcharWidth(); err != nil {
		t.Fatalf("4000 was refused: %v", err)
	}
	column.MaxLength = intPtr(4001)
	if err := column.ValidateVarcharWidth(); err == nil {
		t.Fatal("4001 was accepted")
	}
}

// A width attached to a non-varchar storage is refused, so a decimal width and a
// varchar width cannot be written on the wrong column and silently ignored.
func TestVarcharWidthOnAnotherStorageIsRefused(t *testing.T) {
	column := persistence.ColumnMapping{Storage: persistence.StorageText, MaxLength: intPtr(20)}
	if err := column.ValidateVarcharWidth(); err == nil {
		t.Fatal("a width on text was accepted")
	}
}

func intPtr(v int) *int { return &v }
