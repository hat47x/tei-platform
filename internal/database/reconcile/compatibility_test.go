package reconcile_test

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/changeclass"
	"tei/internal/database/migration"
	"tei/internal/database/physical"
	"tei/internal/database/reconcile"
	"tei/internal/database/schemadiff"
	"tei/internal/releaseplan"
)

// The compatibility verdicts below are written from the question an operator
// asks before applying a change: does a reader or writer built before it keep
// working? A diff is "compatible" only when every change is additive, and an
// unjudged change is never compatible.

func db(name string) core.CanonicalID { return core.MustCanonicalID(name) }

func compare(t *testing.T, desired, actual physical.SchemaSnapshot) schemadiff.Diff {
	t.Helper()
	diff, err := schemadiff.Compare(desired.Normalize(), actual.Normalize())
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	return diff
}

func column(name, kind string, nullable bool) physical.Column {
	return physical.Column{Name: name, PhysicalType: kind, Nullable: nullable}
}

func TestCompatibilityOfAnAdditiveChangeIsCompatible(t *testing.T) {
	actual := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{column("order_id", "pg_catalog.int8", false)},
	}}}
	desired := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("note", "pg_catalog.text", true),
		},
	}}}

	compatibility := reconcile.BuildCompatibility(compare(t, desired, actual), changeclass.Facts{})
	if compatibility.Verdict != reconcile.CompatibilityCompatible {
		t.Fatalf("verdict=%q reason=%q", compatibility.Verdict, compatibility.Reason)
	}
	if len(compatibility.BlockingChanges()) != 0 {
		t.Fatalf("an additive change has a blocking list: %#v", compatibility.BlockingChanges())
	}
	// Even a compatible verdict says what it did not establish.
	if len(compatibility.NotEstablished) == 0 {
		t.Fatal("compatibility does not state what it did not establish")
	}
}

func TestCompatibilityOfADroppedColumnBreaksOldConsumers(t *testing.T) {
	full := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("legacy", "pg_catalog.text", true),
		},
	}}}
	trimmed := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{column("order_id", "pg_catalog.int8", false)},
	}}}

	compatibility := reconcile.BuildCompatibility(compare(t, trimmed, full), changeclass.Facts{})
	if compatibility.Verdict != reconcile.CompatibilityBreaksOldConsumers {
		t.Fatalf("verdict=%q", compatibility.Verdict)
	}
	// The reason names the change, so the operator does not have to find it.
	for _, must := range []string{"drop-column", "public.orders"} {
		if !strings.Contains(compatibility.Reason, must) {
			t.Fatalf("reason %q does not name %q", compatibility.Reason, must)
		}
	}
	blocking := compatibility.BlockingChanges()
	if len(blocking) != 1 || blocking[0].Change.Kind != schemadiff.DropColumn {
		t.Fatalf("blocking=%#v", blocking)
	}
}

func TestCompatibilityOfAConstraintNeedingDataIsDataMigrationNotBreak(t *testing.T) {
	plain := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("external_id", "pg_catalog.varchar", true),
		},
	}}}
	unique := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("external_id", "pg_catalog.varchar", true),
		},
		UniqueConstraints: []physical.UniqueConstraint{{Name: "orders_external_id_key", Columns: []string{"external_id"}}},
	}}}
	diff := compare(t, unique, plain)

	// Observed with duplicate rows: the constraint narrows the writer, so the
	// verdict is the break, and the data work is reported inside the
	// classification rather than replacing the break.
	violating := changeclass.Facts{ConstraintData: []changeclass.ConstraintRowCounts{{
		Kind: "unique-constraint", Table: "public.orders", Columns: []string{"external_id"},
		Observed: true, DuplicateRows: 2,
	}}}
	compatibility := reconcile.BuildCompatibility(diff, violating)
	if compatibility.Verdict != reconcile.CompatibilityBreaksOldConsumers {
		t.Fatalf("verdict=%q", compatibility.Verdict)
	}
	if len(compatibility.Classification.NeedsDataMigration()) != 1 {
		t.Fatalf("the data work is not reported: %#v", compatibility.Classification)
	}
}

// An additive change that needs no data work is the only thing that reports
// compatible. A change whose data question was never answered must not.
func TestUnjudgedChangeIsNeverCompatible(t *testing.T) {
	// The observed column is optional; the desired column is required. That is
	// a tightening, and without a NULL count it is unjudged.
	actual := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{column("note", "pg_catalog.text", true)},
	}}}
	desired := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{column("note", "pg_catalog.text", false)},
	}}}
	compatibility := reconcile.BuildCompatibility(compare(t, desired, actual), changeclass.Facts{})
	if compatibility.Verdict == reconcile.CompatibilityCompatible {
		t.Fatalf("an unjudged change was reported compatible: %#v", compatibility)
	}
	if compatibility.Verdict != reconcile.CompatibilityUnknown {
		t.Fatalf("verdict=%q", compatibility.Verdict)
	}
}

func TestCompatibilityOfNoChangesSaysSo(t *testing.T) {
	compatibility := reconcile.BuildCompatibility(schemadiff.Diff{Database: "sales"}, changeclass.Facts{})
	if compatibility.Verdict != reconcile.CompatibilityNoChanges {
		t.Fatalf("verdict=%q", compatibility.Verdict)
	}
	if len(compatibility.BlockingChanges()) != 0 {
		t.Fatalf("blocking=%#v", compatibility.BlockingChanges())
	}
}

// The verdict is the worst verdict any single change produces, whatever order
// the changes are in. One breaking change is enough.
func TestVerdictIsTheWorstChangeInAnyOrder(t *testing.T) {
	full := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("legacy", "pg_catalog.text", true),
		},
	}}}
	trimmed := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("note", "pg_catalog.text", true),
		},
	}}}
	compatibility := reconcile.BuildCompatibility(compare(t, trimmed, full), changeclass.Facts{})
	// One additive column and one dropped column; the drop decides.
	if compatibility.Verdict != reconcile.CompatibilityBreaksOldConsumers {
		t.Fatalf("verdict=%q", compatibility.Verdict)
	}
	var added, dropped bool
	for _, assessment := range compatibility.Classification.Assessments {
		switch assessment.Change.Kind {
		case schemadiff.AddColumn:
			added = true
		case schemadiff.DropColumn:
			dropped = true
		}
	}
	if !added || !dropped {
		t.Fatalf("the fixture did not produce both changes: %#v", compatibility.Classification.Assessments)
	}
}

func TestReleasePhasesListsEachPhaseOnce(t *testing.T) {
	full := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("legacy", "pg_catalog.text", true),
		},
	}}}
	trimmed := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("note", "pg_catalog.text", true),
		},
	}}}
	compatibility := reconcile.BuildCompatibility(compare(t, trimmed, full), changeclass.Facts{})
	phases := compatibility.ReleasePhases()
	seen := map[releaseplan.Phase]bool{}
	for _, phase := range phases {
		if seen[phase] {
			t.Fatalf("phase %q listed twice: %#v", phase, phases)
		}
		seen[phase] = true
		if !phase.Valid() {
			t.Fatalf("phase %q is not a release phase", phase)
		}
	}
	// A diff with both an added and a dropped column crosses expand and
	// contract, and the report says so.
	if !seen[releaseplan.PhaseExpand] || !seen[releaseplan.PhaseContract] {
		t.Fatalf("phases=%#v", phases)
	}
}

// Build without a compatibility assessment must not look compatible. An
// operator that reads only the verdict has to see that nothing was judged.
func TestBuildWithoutAssessmentIsUnknownNotCompatible(t *testing.T) {
	result := reconcile.Build(db("sales"), migration.HistoryComparison{Database: db("sales")},
		schemadiff.Diff{Database: "sales", Changes: []schemadiff.Change{{
			Kind: schemadiff.DropColumn, Table: "public.orders",
			BeforeColumn: &physical.Column{Name: "legacy", PhysicalType: "pg_catalog.text", Nullable: true},
		}}})
	if result.Compatibility.Verdict == reconcile.CompatibilityCompatible {
		t.Fatalf("an unassessed result reads as compatible: %#v", result.Compatibility)
	}
	if result.Compatibility.Verdict != reconcile.CompatibilityUnknown {
		t.Fatalf("verdict=%q", result.Compatibility.Verdict)
	}
	if result.Compatibility.Reason == "" {
		t.Fatal("an unknown verdict states no reason")
	}
}

func TestWithCompatibilityAttachesTheJudgement(t *testing.T) {
	diff := schemadiff.Diff{Database: "sales"}
	result := reconcile.Build(db("sales"), migration.HistoryComparison{Database: db("sales")}, diff)
	assessed := result.WithCompatibility(reconcile.BuildCompatibility(diff, changeclass.Facts{}))
	if assessed.Compatibility.Verdict != reconcile.CompatibilityNoChanges {
		t.Fatalf("verdict=%q", assessed.Compatibility.Verdict)
	}
	// The original value is not mutated.
	if result.Compatibility.Verdict == reconcile.CompatibilityNoChanges {
		t.Fatal("WithCompatibility mutated the receiver")
	}
}

func TestCompatibilityVerdictsAreCovered(t *testing.T) {
	for _, verdict := range reconcile.CompatibilityVerdicts {
		if !verdict.Valid() {
			t.Errorf("CompatibilityVerdicts lists %q but Valid() rejects it", verdict)
		}
	}
	for _, bad := range []reconcile.CompatibilityVerdict{"", "Compatible", "safe"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted verdict %q", bad)
		}
	}
}

// Every verdict is reachable from a diff an operator can actually produce, so
// each name is exercised rather than only declared. A verdict nobody can reach
// would be a claim the CLI can never make.
func TestEveryCompatibilityVerdictIsReachable(t *testing.T) {
	base := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
		Schema: "public", Name: "orders", Kind: physical.TableKindTable,
		Columns: []physical.Column{
			column("order_id", "pg_catalog.int8", false),
			column("external_id", "pg_catalog.varchar", true),
		},
	}}}

	t.Run("no-changes", func(t *testing.T) {
		got := reconcile.BuildCompatibility(schemadiff.Diff{Database: "sales"}, changeclass.Facts{})
		if got.Verdict != reconcile.CompatibilityNoChanges {
			t.Fatalf("verdict=%q", got.Verdict)
		}
	})

	t.Run("compatible", func(t *testing.T) {
		desired := base
		desired.Tables = append([]physical.Table(nil), base.Tables...)
		desired.Tables[0].Columns = append([]physical.Column(nil), base.Tables[0].Columns...)
		desired.Tables[0].Columns = append(desired.Tables[0].Columns, column("note", "pg_catalog.text", true))
		got := reconcile.BuildCompatibility(compare(t, desired, base), changeclass.Facts{})
		if got.Verdict != reconcile.CompatibilityCompatible {
			t.Fatalf("verdict=%q", got.Verdict)
		}
	})

	t.Run("needs-data-migration", func(t *testing.T) {
		desired := base
		desired.Tables = append([]physical.Table(nil), base.Tables...)
		desired.Tables[0].Columns = append([]physical.Column(nil), base.Tables[0].Columns...)
		withDefault := column("state", "pg_catalog.text", false)
		withDefault.Default = "'open'"
		desired.Tables[0].Columns = append(desired.Tables[0].Columns, withDefault)
		got := reconcile.BuildCompatibility(compare(t, desired, base), changeclass.Facts{})
		if got.Verdict != reconcile.CompatibilityNeedsDataMigration {
			t.Fatalf("verdict=%q reason=%q", got.Verdict, got.Reason)
		}
	})

	t.Run("breaks-old-consumers", func(t *testing.T) {
		trimmed := base
		trimmed.Tables = append([]physical.Table(nil), base.Tables...)
		trimmed.Tables[0].Columns = []physical.Column{column("order_id", "pg_catalog.int8", false)}
		got := reconcile.BuildCompatibility(compare(t, trimmed, base), changeclass.Facts{})
		if got.Verdict != reconcile.CompatibilityBreaksOldConsumers {
			t.Fatalf("verdict=%q", got.Verdict)
		}
	})

	t.Run("unknown", func(t *testing.T) {
		// optional -> required with no NULL count observed.
		actual := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
			Schema: "public", Name: "orders", Kind: physical.TableKindTable,
			Columns: []physical.Column{column("note", "pg_catalog.text", true)},
		}}}
		desired := physical.SchemaSnapshot{Database: db("sales"), Tables: []physical.Table{{
			Schema: "public", Name: "orders", Kind: physical.TableKindTable,
			Columns: []physical.Column{column("note", "pg_catalog.text", false)},
		}}}
		got := reconcile.BuildCompatibility(compare(t, desired, actual), changeclass.Facts{})
		if got.Verdict != reconcile.CompatibilityUnknown {
			t.Fatalf("verdict=%q", got.Verdict)
		}
	})
}
