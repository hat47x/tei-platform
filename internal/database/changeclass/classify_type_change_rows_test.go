package changeclass_test

import (
	"strings"
	"testing"

	"tei/internal/database/changeclass"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/releaseplan"
)

// 件数は、変更前の列の型で数えている。同じ差分がその列の型も変えるなら、変更
// 前に0件でも、変更後の型では同じ値になる行があり得る。例: varchar(7) の
// 'AB' と 'AB ' は別の値だが、char(7) では等しい。したがって0件は答えになら
// ない。期待値はこの規則から書いている。データは合成である。
func TestZeroRowsCountedBeforeATypeChangeDoNotAnswerTheConstraint(t *testing.T) {
	const narrow, padded = "pg_catalog.varchar(7)", "pg_catalog.bpchar(7)"
	// codes は code と note を持つ表、items は code で codes を参照できる表。
	codes := func(codeType, noteType string, change func(*physical.Table)) physical.Table {
		out := table("codes", column("id", "pg_catalog.int8", false), column("code", codeType, false), column("note", noteType, false))
		out.PrimaryKey = []string{"id"}
		if change != nil {
			change(&out)
		}
		return out
	}
	items := func(codeType string, foreignKey bool) physical.Table {
		out := table("items", column("item_id", "pg_catalog.int8", false), column("code", codeType, false))
		if foreignKey {
			out.ForeignKeys = []physical.ForeignKey{{Name: "items_code_fk", Columns: []string{"code"}, ReferencedSchema: "public", ReferencedTable: "codes", ReferencedColumns: []string{"code"}}}
		}
		return out
	}
	keyOnCode := func(out *physical.Table) { out.PrimaryKey = []string{"code"} }
	noKey := func(out *physical.Table) { out.PrimaryKey = nil }
	uniqueCode := func(out *physical.Table) {
		out.UniqueConstraints = []physical.UniqueConstraint{{Name: "codes_code_uq", Columns: []string{"code"}}}
	}
	replace := changeclass.ConstraintRowCounts{Kind: "primary-key-replace", Table: "public.codes", Columns: []string{"code"}, BeforeColumns: []string{"id"}, Observed: true}
	add := changeclass.ConstraintRowCounts{Kind: "primary-key", Table: "public.codes", Columns: []string{"code"}, Observed: true}
	unique := changeclass.ConstraintRowCounts{Kind: "unique-constraint", Table: "public.codes", Columns: []string{"code"}, Observed: true}
	foreign := changeclass.ConstraintRowCounts{Kind: "foreign-key", Table: "public.items", Columns: []string{"code"}, ReferencedTable: "public.codes", ReferencedColumns: []string{"code"}, Observed: true}
	withDuplicates := func(counts changeclass.ConstraintRowCounts) changeclass.ConstraintRowCounts {
		counts.DuplicateRows = 2
		return counts
	}
	tables := func(tables ...physical.Table) physical.SchemaSnapshot { return snapshotOf("sales", tables...) }

	const undetermined, notRequired, required = changeclass.DataMigrationUndetermined, changeclass.DataMigrationNotRequired, changeclass.DataMigrationRequired
	cases := map[string]struct {
		before, after physical.SchemaSnapshot
		counts        changeclass.ConstraintRowCounts
		data          changeclass.DataMigration
		rows          int64
		known         bool
		names         string // 理由が名指すべき列
	}{
		"replaced key, its column changes type":  {tables(codes(narrow, narrow, nil)), tables(codes(padded, narrow, keyOnCode)), replace, undetermined, 0, false, "public.codes.code"},
		"added key, its column changes type":     {tables(codes(narrow, narrow, noKey)), tables(codes(padded, narrow, keyOnCode)), add, undetermined, 0, false, "public.codes.code"},
		"unique, its column changes type":        {tables(codes(narrow, narrow, nil)), tables(codes(padded, narrow, uniqueCode)), unique, undetermined, 0, false, "public.codes.code"},
		"foreign key, own column changes type":   {tables(codes(padded, narrow, uniqueCode), items(narrow, false)), tables(codes(padded, narrow, uniqueCode), items(padded, true)), foreign, undetermined, 0, false, "public.items.code"},
		"foreign key, referenced column changes": {tables(codes(narrow, narrow, uniqueCode), items(padded, false)), tables(codes(padded, narrow, uniqueCode), items(padded, true)), foreign, undetermined, 0, false, "public.codes.code"},
		// 数えて見つかった違反は、型の変更があっても作業が要る側に残す。
		"rows found before the type change": {tables(codes(narrow, narrow, nil)), tables(codes(padded, narrow, keyOnCode)), withDuplicates(replace), required, 2, true, "before the same diff changes the type of public.codes.code"},
		// 対照: 制約の外の列、または型以外の変更は、0件という答えを変えない。
		"another column changes type":        {tables(codes(narrow, narrow, nil)), tables(codes(narrow, padded, keyOnCode)), replace, notRequired, 0, true, ""},
		"same column name in another table":  {tables(codes(narrow, narrow, nil), items(narrow, false)), tables(codes(narrow, narrow, keyOnCode), items(padded, false)), replace, notRequired, 0, true, ""},
		"only the default of the key column": {tables(codes(narrow, narrow, nil)), tables(codes(narrow, narrow, func(out *physical.Table) { keyOnCode(out); out.Columns[1].Default = "'X'" })), replace, notRequired, 0, true, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			report := changeclass.Classify(compare(t, tc.after, tc.before), changeclass.Facts{ConstraintData: []changeclass.ConstraintRowCounts{tc.counts}})
			var found []changeclass.Assessment
			for _, assessment := range report.Assessments {
				change := assessment.Change
				if len(change.PrimaryKey) > 0 || change.UniqueConstraint != nil || change.ForeignKey != nil {
					found = append(found, assessment)
				}
			}
			if len(found) != 1 {
				t.Fatalf("the fixture must produce one constraint change: %#v", report.Assessments)
			}
			got := found[0]
			if got.DataMigration != tc.data || got.ObservedRows != tc.rows || got.ObservedRowsKnown != tc.known {
				t.Errorf("dataMigration=%q rows=%d known=%v, want %q %d %v; reason=%q", got.DataMigration, got.ObservedRows, got.ObservedRowsKnown, tc.data, tc.rows, tc.known, got.Reason)
			}
			wantEvidence := changeclass.EvidenceConstraintData
			if tc.data == undetermined {
				wantEvidence = changeclass.EvidenceUnsupplied
			}
			if got.Evidence != wantEvidence {
				t.Errorf("evidence=%q want %q", got.Evidence, wantEvidence)
			}
			if !strings.Contains(got.Reason, tc.names) {
				t.Errorf("reason=%q does not name %q", got.Reason, tc.names)
			}
		})
	}
}

// A type change reaches rows no count covered, even when no key changes with
// it: PostgreSQL 16 refuses these with 22003, 22001, 23505 and 23502. The last
// two are safe, and stay undetermined until something observes that they are.
func TestTypeChangeAloneDoesNotAnswerForTheRows(t *testing.T) {
	for name, tc := range map[string]struct {
		before, after         string
		nullable, stillAllows bool
	}{
		"a value out of range":         {"pg_catalog.int8", "pg_catalog.int4", false, false},
		"a value too long":             {"pg_catalog.varchar(10)", "pg_catalog.varchar(3)", false, false},
		"values equal after rounding":  {"pg_catalog.numeric(10,4)", "pg_catalog.numeric(10,2)", false, false},
		"required in the same change":  {"pg_catalog.int4", "pg_catalog.int8", true, false},
		"a widening":                   {"pg_catalog.int4", "pg_catalog.int8", false, false},
		"a widening of a nullable one": {"pg_catalog.varchar(3)", "pg_catalog.text", true, true},
	} {
		t.Run(name, func(t *testing.T) {
			report := changeclass.Classify(schemadiff.Diff{Changes: []schemadiff.Change{{
				Kind: schemadiff.AlterColumn, Table: "public.t",
				BeforeColumn: &physical.Column{Name: "c", PhysicalType: tc.before, Nullable: tc.nullable},
				Column:       &physical.Column{Name: "c", PhysicalType: tc.after, Nullable: tc.stillAllows},
			}}}, changeclass.Facts{})
			got := report.Assessments[0]
			if got.DataMigration != changeclass.DataMigrationUndetermined || got.Class != releaseplan.ChangeClassContract || report.DataMigrationCount != 1 {
				t.Fatalf("data=%s class=%s count=%d", got.DataMigration, got.Class, report.DataMigrationCount)
			}
		})
	}
}
