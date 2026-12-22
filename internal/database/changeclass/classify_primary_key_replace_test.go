package changeclass_test

import (
	"testing"

	"tei/internal/database/changeclass"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/releaseplan"
)

// 主キーの置換も、新しいキーを既存の行が満たすかどうかを問う。期待値は実装
// からではなく、「観測していない件数は0ではない」という規則と、CLIの
// -observation の説明から書いている。段階（class）は、置換では常に contract。

// orderLineKeyDiff は order_lines の主キーを before から after へ置き換える
// 差分を作る。列の追加・削除・改名は含まない。データは合成である。
func orderLineKeyDiff(t *testing.T, before, after []string) schemadiff.Diff {
	t.Helper()
	keyed := func(key []string) physical.SchemaSnapshot {
		lines := table("order_lines",
			column("order_no", "pg_catalog.int8", false),
			column("line_no", "pg_catalog.int8", false),
		)
		lines.PrimaryKey = key
		return snapshotOf("sales", lines)
	}
	diff := compare(t, keyed(after), keyed(before))
	if len(diff.Changes) != 1 || diff.Changes[0].Kind != schemadiff.ChangePrimaryKey {
		t.Fatalf("the fixture must produce one primary-key change: %#v", diff.Changes)
	}
	return diff
}

func TestPrimaryKeyReplacementIsJudgedByObservedRows(t *testing.T) {
	keys := map[string]struct{ before, after []string }{
		"narrower key": {[]string{"order_no", "line_no"}, []string{"line_no"}},
		"wider key":    {[]string{"line_no"}, []string{"order_no", "line_no"}},
	}
	cases := map[string]struct {
		observation *changeclass.ConstraintRowCounts
		data        changeclass.DataMigration
		evidence    changeclass.Evidence
		rows        int64
		known       bool
	}{
		"no observation": {
			data: changeclass.DataMigrationUndetermined, evidence: changeclass.EvidenceUnsupplied,
		},
		"duplicates observed": {
			observation: &changeclass.ConstraintRowCounts{Observed: true, DuplicateRows: 2},
			data:        changeclass.DataMigrationRequired, evidence: changeclass.EvidenceConstraintData,
			rows: 2, known: true,
		},
		"NULL key rows observed": {
			observation: &changeclass.ConstraintRowCounts{Observed: true, NullKeyRows: 3},
			data:        changeclass.DataMigrationRequired, evidence: changeclass.EvidenceConstraintData,
			rows: 3, known: true,
		},
		"observed clean": {
			observation: &changeclass.ConstraintRowCounts{Observed: true},
			data:        changeclass.DataMigrationNotRequired, evidence: changeclass.EvidenceConstraintData,
			known: true,
		},
		"observation failed": {
			observation: &changeclass.ConstraintRowCounts{Observed: false, Reason: "permission denied"},
			data:        changeclass.DataMigrationUndetermined, evidence: changeclass.EvidenceUnsupplied,
		},
	}
	for keyName, key := range keys {
		for caseName, tc := range cases {
			t.Run(keyName+"/"+caseName, func(t *testing.T) {
				diff := orderLineKeyDiff(t, key.before, key.after)
				facts := changeclass.Facts{}
				if tc.observation != nil {
					observation := *tc.observation
					observation.Kind = "primary-key-replace"
					observation.Table = "public.order_lines"
					observation.Columns = key.after
					facts.ConstraintData = []changeclass.ConstraintRowCounts{observation}
				}

				report := changeclass.Classify(diff, facts)
				assessment := singleAssessment(t, report)

				if assessment.Class != releaseplan.ChangeClassContract {
					t.Errorf("class=%q", assessment.Class)
				}
				if assessment.DataMigration != tc.data {
					t.Errorf("dataMigration=%q want %q", assessment.DataMigration, tc.data)
				}
				if assessment.Evidence != tc.evidence {
					t.Errorf("evidence=%q want %q", assessment.Evidence, tc.evidence)
				}
				if assessment.ObservedRows != tc.rows || assessment.ObservedRowsKnown != tc.known {
					t.Errorf("observedRows=%d known=%v want %d %v", assessment.ObservedRows, assessment.ObservedRowsKnown, tc.rows, tc.known)
				}
				wantCount := 0
				if tc.data != changeclass.DataMigrationNotRequired {
					wantCount = 1
				}
				if report.DataMigrationCount != wantCount {
					t.Errorf("dataMigrationCount=%d want %d", report.DataMigrationCount, wantCount)
				}
				// 段階は分かっているので、data の問いが未回答でも未判定の変更には数えない。
				if report.UndeterminedCount != 0 {
					t.Errorf("undeterminedCount=%d", report.UndeterminedCount)
				}
			})
		}
	}
}
