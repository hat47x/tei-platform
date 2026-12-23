package changeclass_test

import (
	"testing"

	"tei/internal/database/changeclass"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

// 件数は今の列の型で数える。同じ差分がその列の型を変えるなら、0件は変更後の
// 型での0件を意味しない。varchar の 'AB' と 'AB ' は char(7) では同じ値になり、
// 索引の作成が失敗する。期待はこの規則から書いている。データは合成である。
func TestZeroViolationsDoNotAnswerForARetypedKeyColumn(t *testing.T) {
	const old, padded = "pg_catalog.varchar(7)", "pg_catalog.bpchar(7)"
	keyed := func(codeType, noteType string, primary []string, unique ...string) physical.SchemaSnapshot {
		lines := table("order_lines",
			column("id", "pg_catalog.int8", false),
			column("code", codeType, false),
			column("note", noteType, false),
		)
		lines.PrimaryKey = primary
		if len(unique) > 0 {
			lines.UniqueConstraints = []physical.UniqueConstraint{{Name: "order_lines_code_key", Columns: unique}}
		}
		return snapshotOf("sales", lines)
	}
	id, code := []string{"id"}, []string{"code"}
	replaced := changeclass.ConstraintRowCounts{Kind: "primary-key-replace", Columns: code, BeforeColumns: id}
	unique := changeclass.ConstraintRowCounts{Kind: "unique-constraint", Columns: code}

	cases := map[string]struct {
		desired, actual physical.SchemaSnapshot
		kind            schemadiff.ChangeKind
		counts          changeclass.ConstraintRowCounts
		duplicates      int64
		want            changeclass.DataMigration
	}{
		"replaced key, key column retyped": {
			keyed(padded, old, code), keyed(old, old, id), schemadiff.ChangePrimaryKey, replaced, 0,
			changeclass.DataMigrationUndetermined},
		"replaced key, another column retyped": {
			keyed(old, padded, code), keyed(old, old, id), schemadiff.ChangePrimaryKey, replaced, 0,
			changeclass.DataMigrationNotRequired},
		"replaced key, retyped, duplicates already found": {
			keyed(padded, old, code), keyed(old, old, id), schemadiff.ChangePrimaryKey, replaced, 2,
			changeclass.DataMigrationRequired},
		"unique constraint, column retyped": {
			keyed(padded, old, id, "code"), keyed(old, old, id), schemadiff.AddUniqueConstraint, unique, 0,
			changeclass.DataMigrationUndetermined},
		"unique constraint, nothing retyped": {
			keyed(old, old, id, "code"), keyed(old, old, id), schemadiff.AddUniqueConstraint, unique, 0,
			changeclass.DataMigrationNotRequired},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			tc.counts.Table, tc.counts.Observed, tc.counts.DuplicateRows = "public.order_lines", true, tc.duplicates
			report := changeclass.Classify(compare(t, tc.desired, tc.actual),
				changeclass.Facts{ConstraintData: []changeclass.ConstraintRowCounts{tc.counts}})
			for _, assessment := range report.Assessments {
				if assessment.Change.Kind != tc.kind {
					continue
				}
				if assessment.DataMigration != tc.want {
					t.Fatalf("dataMigration=%q want %q (%s)", assessment.DataMigration, tc.want, assessment.Reason)
				}
				return
			}
			t.Fatalf("no %s in %+v", tc.kind, report.Assessments)
		})
	}
}
