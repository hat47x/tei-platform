package changeclass_test

import (
	"strings"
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
					observation.BeforeColumns = key.before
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
				if !strings.Contains(assessment.Reason, "replacing the primary key") {
					t.Errorf("reason=%q does not say the key is replaced", assessment.Reason)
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

// 件数は、同じ旧キーから同じ新キーへの置換を数えた観測だけが答えになる。旧キー
// が違う観測、旧キーを述べない観測は、この変更の観測ではない。
func TestPrimaryKeyReplacementUsesOnlyTheObservationOfTheSameOldKey(t *testing.T) {
	observed := func(before []string, duplicates int64) changeclass.ConstraintRowCounts {
		return changeclass.ConstraintRowCounts{
			Kind: "primary-key-replace", Table: "public.order_lines",
			Columns: []string{"line_no"}, BeforeColumns: before,
			Observed: true, DuplicateRows: duplicates,
		}
	}
	matching := []string{"order_no", "line_no"}
	other := []string{"other_no", "line_no"}
	cases := map[string]struct {
		observations []changeclass.ConstraintRowCounts
		data         changeclass.DataMigration
		rows         int64
		known        bool
	}{
		"same old key, clean":      {[]changeclass.ConstraintRowCounts{observed(matching, 0)}, changeclass.DataMigrationNotRequired, 0, true},
		"same old key, duplicates": {[]changeclass.ConstraintRowCounts{observed(matching, 2)}, changeclass.DataMigrationRequired, 2, true},
		"another old key":          {[]changeclass.ConstraintRowCounts{observed(other, 0)}, changeclass.DataMigrationUndetermined, 0, false},
		"old key in another order": {[]changeclass.ConstraintRowCounts{observed([]string{"line_no", "order_no"}, 0)}, changeclass.DataMigrationUndetermined, 0, false},
		"old key not stated":       {[]changeclass.ConstraintRowCounts{observed(nil, 0)}, changeclass.DataMigrationUndetermined, 0, false},
		"both, matching first":     {[]changeclass.ConstraintRowCounts{observed(matching, 2), observed(other, 0)}, changeclass.DataMigrationRequired, 2, true},
		"both, matching last":      {[]changeclass.ConstraintRowCounts{observed(other, 0), observed(matching, 2)}, changeclass.DataMigrationRequired, 2, true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			diff := orderLineKeyDiff(t, matching, []string{"line_no"})
			assessment := singleAssessment(t, changeclass.Classify(diff, changeclass.Facts{ConstraintData: tc.observations}))
			if assessment.DataMigration != tc.data || assessment.ObservedRows != tc.rows || assessment.ObservedRowsKnown != tc.known {
				t.Fatalf("dataMigration=%q rows=%d known=%v, want %q %d %v",
					assessment.DataMigration, assessment.ObservedRows, assessment.ObservedRowsKnown, tc.data, tc.rows, tc.known)
			}
		})
	}
}
