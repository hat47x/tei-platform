package changeclass_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/changeclass"
	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
	"tei/internal/releaseplan"
)

// The expected values below are written from the staged migration design, not
// from the implementation: a change an old reader/writer cannot observe is
// expand, one that takes away something it uses is contract, and existing rows
// are a separate question. Reading the implementation to write these would
// make the test agree with whatever it does.

func db(name string) string { return name }

func table(name string, columns ...physical.Column) physical.Table {
	return physical.Table{Schema: "public", Name: name, Kind: physical.TableKindTable, Columns: columns}
}

func column(name, kind string, nullable bool) physical.Column {
	return physical.Column{Name: name, PhysicalType: kind, Nullable: nullable}
}

func compare(t *testing.T, desired, actual physical.SchemaSnapshot) schemadiff.Diff {
	t.Helper()
	diff, err := schemadiff.Compare(desired.Normalize(), actual.Normalize())
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	return diff
}

// snapshotOf builds one snapshot from tables, all in one database.
func snapshotOf(name string, tables ...physical.Table) physical.SchemaSnapshot {
	return physical.SchemaSnapshot{Database: mustID(name), Tables: tables}
}

func TestNewTableIsExpand(t *testing.T) {
	desired := snapshotOf("sales", table("orders", column("order_id", "pg_catalog.int8", false)))
	actual := snapshotOf("sales")

	report := changeclass.Classify(compare(t, desired, actual), changeclass.Facts{})

	if report.Database != "sales" {
		t.Fatalf("database=%q", report.Database)
	}
	for _, assessment := range report.Assessments {
		if assessment.Class != releaseplan.ChangeClassExpand {
			t.Fatalf("%s on %s: class=%q reason=%q", assessment.Change.Kind, assessment.Change.Table, assessment.Class, assessment.Reason)
		}
		if assessment.DataMigration != changeclass.DataMigrationNotRequired {
			t.Fatalf("%s: dataMigration=%q", assessment.Change.Kind, assessment.DataMigration)
		}
		if assessment.Reason == "" {
			t.Fatalf("%s: a determined assessment must state why", assessment.Change.Kind)
		}
	}
	if report.UndeterminedCount != 0 {
		t.Fatalf("undetermined=%d", report.UndeterminedCount)
	}
	if len(report.Assessments) == 0 {
		t.Fatal("no change was judged; the fixture is not exercising anything")
	}
}

func TestNullableColumnAdditionIsExpandAndRequiredColumnIsAreaUnderQuestion(t *testing.T) {
	actualTable := table("orders", column("order_id", "pg_catalog.int8", false))
	actual := snapshotOf("sales", actualTable)

	optional := table("orders",
		column("order_id", "pg_catalog.int8", false),
		column("note", "pg_catalog.text", true),
	)
	required := table("orders",
		column("order_id", "pg_catalog.int8", false),
		column("note", "pg_catalog.text", false),
	)

	// A nullable column can be omitted by an old writer, so it is expand.
	addOptional := compare(t, snapshotOf("sales", optional), actual)
	report := changeclass.Classify(addOptional, changeclass.Facts{})
	if got := singleAssessment(t, report).Class; got != releaseplan.ChangeClassExpand {
		t.Fatalf("nullable addition class=%q", got)
	}

	// A required column with no default cannot be omitted by an old writer and
	// cannot be added to a table that holds rows, so it is not expand.
	addRequired := compare(t, snapshotOf("sales", required), actual)
	report = changeclass.Classify(addRequired, changeclass.Facts{})
	assessment := singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassContract {
		t.Fatalf("required addition class=%q reason=%q", assessment.Class, assessment.Reason)
	}
	if assessment.DataMigration == changeclass.DataMigrationNotRequired {
		t.Fatalf("required addition with no default must not claim existing rows need nothing: %#v", assessment)
	}
}

func TestRequiredColumnWithDefaultIsPopulate(t *testing.T) {
	actual := snapshotOf("sales", table("orders", column("order_id", "pg_catalog.int8", false)))
	withDefault := column("state", "pg_catalog.text", false)
	withDefault.Default = "'open'"
	desired := snapshotOf("sales", table("orders",
		column("order_id", "pg_catalog.int8", false), withDefault))

	report := changeclass.Classify(compare(t, desired, actual), changeclass.Facts{})
	assessment := singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassPopulate {
		t.Fatalf("class=%q reason=%q", assessment.Class, assessment.Reason)
	}
	if assessment.DataMigration != changeclass.DataMigrationRequired {
		t.Fatalf("dataMigration=%q; the default is written into existing rows", assessment.DataMigration)
	}
	assessment.Class.Phase()
	if assessment.Class.Phase() != releaseplan.PhasePopulate {
		t.Fatalf("phase=%q", assessment.Class.Phase())
	}
}

func TestDroppingColumnAndTableAreContractAndLoseValues(t *testing.T) {
	full := snapshotOf("sales",
		table("orders", column("order_id", "pg_catalog.int8", false), column("note", "pg_catalog.text", true)),
	)
	trimmed := snapshotOf("sales", table("orders", column("order_id", "pg_catalog.int8", false)))

	report := changeclass.Classify(compare(t, trimmed, full), changeclass.Facts{})
	assessment := singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassContract {
		t.Fatalf("drop-column class=%q", assessment.Class)
	}
	if assessment.Destructiveness != changeclass.DestructivenessLosesValues {
		t.Fatalf("drop-column destructiveness=%q", assessment.Destructiveness)
	}

	report = changeclass.Classify(compare(t, snapshotOf("sales"), full), changeclass.Facts{})
	assessment = singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassContract {
		t.Fatalf("drop-table class=%q", assessment.Class)
	}
	if assessment.Destructiveness != changeclass.DestructivenessLosesValues {
		t.Fatalf("drop-table destructiveness=%q", assessment.Destructiveness)
	}
}

func TestAddingUniqueConstraintIsContractAndItsDataQuestionIsSeparate(t *testing.T) {
	plain := table("orders", column("order_id", "pg_catalog.int8", false), column("external_id", "pg_catalog.varchar", true))
	unique := plain
	unique.UniqueConstraints = []physical.UniqueConstraint{{Name: "orders_external_id_key", Columns: []string{"external_id"}}}

	desired := snapshotOf("sales", unique)
	actual := snapshotOf("sales", plain)
	diff := compare(t, desired, actual)

	// Nothing observed: the class is still contract (the restriction narrows
	// what an old writer may write) but the data verdict is undetermined.
	report := changeclass.Classify(diff, changeclass.Facts{})
	assessment := singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassContract {
		t.Fatalf("class=%q reason=%q", assessment.Class, assessment.Reason)
	}
	if assessment.DataMigration != changeclass.DataMigrationUndetermined {
		t.Fatalf("unobserved dataMigration=%q; an unobserved count is not zero", assessment.DataMigration)
	}
	if report.UndeterminedCount != 0 {
		t.Fatalf("the class is known even when the data question is not: undetermined=%d", report.UndeterminedCount)
	}

	// Observed with violations: the rows must be written.
	violating := changeclass.Facts{ConstraintData: []changeclass.ConstraintRowCounts{{
		Kind: "unique-constraint", Table: "public.orders", Columns: []string{"external_id"},
		Observed: true, DuplicateRows: 3,
	}}}
	report = changeclass.Classify(diff, violating)
	assessment = singleAssessment(t, report)
	if assessment.DataMigration != changeclass.DataMigrationRequired {
		t.Fatalf("violating dataMigration=%q", assessment.DataMigration)
	}
	if !assessment.ObservedRowsKnown || assessment.ObservedRows != 3 {
		t.Fatalf("observed rows=%d known=%v", assessment.ObservedRows, assessment.ObservedRowsKnown)
	}
	if len(report.NeedsDataMigration()) != 1 || len(report.RequiresOldConsumerStop()) != 1 {
		t.Fatalf("report lists data=%d contract=%d", len(report.NeedsDataMigration()), len(report.RequiresOldConsumerStop()))
	}

	// Observed clean: no backfill, but still contract.
	clean := changeclass.Facts{ConstraintData: []changeclass.ConstraintRowCounts{{
		Kind: "unique-constraint", Table: "public.orders", Columns: []string{"external_id"},
		Observed: true,
	}}}
	report = changeclass.Classify(diff, clean)
	assessment = singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassContract {
		t.Fatalf("a satisfied constraint is still a narrowing for an old writer, got %q", assessment.Class)
	}
	if assessment.DataMigration != changeclass.DataMigrationNotRequired {
		t.Fatalf("clean dataMigration=%q", assessment.DataMigration)
	}
	if !assessment.ObservedRowsKnown || assessment.ObservedRows != 0 {
		t.Fatalf("zero must be stated as observed zero: rows=%d known=%v", assessment.ObservedRows, assessment.ObservedRowsKnown)
	}
}

func TestFailedCountIsNotZero(t *testing.T) {
	plain := table("orders", column("order_id", "pg_catalog.int8", false), column("external_id", "pg_catalog.varchar", true))
	unique := plain
	unique.UniqueConstraints = []physical.UniqueConstraint{{Columns: []string{"external_id"}}}
	diff := compare(t, snapshotOf("sales", unique), snapshotOf("sales", plain))

	failed := changeclass.Facts{ConstraintData: []changeclass.ConstraintRowCounts{{
		Kind: "unique-constraint", Table: "public.orders", Columns: []string{"external_id"},
		Observed: false, Reason: "counting existing rows failed: permission denied",
	}}}
	assessment := singleAssessment(t, changeclass.Classify(diff, failed))
	if assessment.DataMigration != changeclass.DataMigrationUndetermined {
		t.Fatalf("a failed count became %q", assessment.DataMigration)
	}
	if assessment.ObservedRowsKnown {
		t.Fatal("a failed count was reported as a known number")
	}
}

func TestCreatingATableWithConstraintsIsExpand(t *testing.T) {
	created := table("orders",
		column("order_id", "pg_catalog.int8", false),
		column("external_id", "pg_catalog.varchar", false),
	)
	created.PrimaryKey = []string{"order_id"}
	created.UniqueConstraints = []physical.UniqueConstraint{{Name: "orders_external_id_key", Columns: []string{"external_id"}}}
	desired := snapshotOf("sales", created)

	report := changeclass.Classify(compare(t, desired, snapshotOf("sales")), changeclass.Facts{})
	for _, assessment := range report.Assessments {
		if assessment.Class != releaseplan.ChangeClassExpand {
			t.Fatalf("%s on %s: class=%q reason=%q", assessment.Change.Kind, assessment.Change.Table, assessment.Class, assessment.Reason)
		}
		if assessment.DataMigration == changeclass.DataMigrationUndetermined {
			t.Fatalf("%s: a table created by the same diff holds no rows to observe", assessment.Change.Kind)
		}
	}
	if report.UndeterminedCount != 0 {
		t.Fatalf("undetermined=%d: every change creates what it declares", report.UndeterminedCount)
	}
}

func TestPrimaryKeyAddedToExistingTableIsJudgedByObservedRows(t *testing.T) {
	plain := table("orders", column("order_id", "pg_catalog.int8", false))
	keyed := plain
	keyed.PrimaryKey = []string{"order_id"}
	diff := compare(t, snapshotOf("sales", keyed), snapshotOf("sales", plain))

	clean := changeclass.Facts{ConstraintData: []changeclass.ConstraintRowCounts{{
		Kind: "primary-key", Table: "public.orders", Columns: []string{"order_id"}, Observed: true,
	}}}
	assessment := singleAssessment(t, changeclass.Classify(diff, clean))
	if assessment.Class != releaseplan.ChangeClassContract {
		t.Fatalf("adding a primary key narrows what an old writer may write: class=%q", assessment.Class)
	}
	if assessment.DataMigration != changeclass.DataMigrationNotRequired {
		t.Fatalf("clean dataMigration=%q", assessment.DataMigration)
	}

	nulls := changeclass.Facts{ConstraintData: []changeclass.ConstraintRowCounts{{
		Kind: "primary-key", Table: "public.orders", Columns: []string{"order_id"},
		Observed: true, NullKeyRows: 2,
	}}}
	assessment = singleAssessment(t, changeclass.Classify(diff, nulls))
	if assessment.DataMigration != changeclass.DataMigrationRequired {
		t.Fatalf("NULL keys need writing: dataMigration=%q", assessment.DataMigration)
	}
	if assessment.ObservedRows != 2 {
		t.Fatalf("observed rows=%d", assessment.ObservedRows)
	}
}

func TestDroppingAConstraintIsExpand(t *testing.T) {
	unique := table("orders", column("order_id", "pg_catalog.int8", false), column("external_id", "pg_catalog.varchar", true))
	unique.UniqueConstraints = []physical.UniqueConstraint{{Columns: []string{"external_id"}}}
	plain := table("orders", column("order_id", "pg_catalog.int8", false), column("external_id", "pg_catalog.varchar", true))

	report := changeclass.Classify(compare(t, snapshotOf("sales", plain), snapshotOf("sales", unique)), changeclass.Facts{})
	assessment := singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassExpand {
		t.Fatalf("dropping a constraint removes nothing a reader addresses: class=%q", assessment.Class)
	}
}

func TestIndexAndIndexStateChangesAreExpand(t *testing.T) {
	base := table("orders", column("order_id", "pg_catalog.int8", false))
	indexed := base
	indexed.Indexes = []physical.Index{{Name: "orders_order_id_idx", Keys: []physical.IndexKey{physical.ColumnIndexKey("order_id")}}}

	report := changeclass.Classify(compare(t, snapshotOf("sales", indexed), snapshotOf("sales", base)), changeclass.Facts{})
	assessment := singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassExpand {
		t.Fatalf("add-index class=%q", assessment.Class)
	}

	report = changeclass.Classify(compare(t, snapshotOf("sales", base), snapshotOf("sales", indexed)), changeclass.Facts{})
	assessment = singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassExpand {
		t.Fatalf("drop-index class=%q", assessment.Class)
	}
}

func TestLooseningColumnIsExpandAndTighteningIsUndetermined(t *testing.T) {
	required := table("orders", column("note", "pg_catalog.text", false))
	optional := table("orders", column("note", "pg_catalog.text", true))

	report := changeclass.Classify(compare(t, snapshotOf("sales", optional), snapshotOf("sales", required)), changeclass.Facts{})
	assessment := singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassExpand {
		t.Fatalf("required-to-optional class=%q reason=%q", assessment.Class, assessment.Reason)
	}

	report = changeclass.Classify(compare(t, snapshotOf("sales", required), snapshotOf("sales", optional)), changeclass.Facts{})
	assessment = singleAssessment(t, report)
	if assessment.Class != releaseplan.ChangeClassUndetermined {
		t.Fatalf("optional-to-required without a NULL count must be undetermined, got %q", assessment.Class)
	}
	if assessment.DataMigration == changeclass.DataMigrationNotRequired {
		t.Fatalf("optional-to-required claimed no data work: %#v", assessment)
	}
	if report.UndeterminedCount != 1 {
		t.Fatalf("undetermined=%d", report.UndeterminedCount)
	}
}

func TestUnknownChangeKindIsUndetermined(t *testing.T) {
	diff := schemadiff.Diff{Database: "sales", Changes: []schemadiff.Change{{Kind: schemadiff.ChangeKind("reticulate-splines"), Table: "public.orders"}}}
	report := changeclass.Classify(diff, changeclass.Facts{})
	if len(report.Assessments) != 1 {
		t.Fatalf("assessments=%d", len(report.Assessments))
	}
	if report.Assessments[0].Class != releaseplan.ChangeClassUndetermined {
		t.Fatalf("an unstated kind must stay undetermined, got %q", report.Assessments[0].Class)
	}
	if report.UndeterminedCount != 1 {
		t.Fatalf("undetermined=%d", report.UndeterminedCount)
	}
}

func TestEmptyDiffReportsNothingWithoutClaimingSafety(t *testing.T) {
	report := changeclass.Classify(schemadiff.Diff{Database: "sales"}, changeclass.Facts{})
	if len(report.Assessments) != 0 || report.UndeterminedCount != 0 {
		t.Fatalf("report=%#v", report)
	}
	if report.Database != "sales" {
		t.Fatalf("database=%q", report.Database)
	}
}

func TestReportSummaryCountsEveryAssessment(t *testing.T) {
	plain := table("orders", column("order_id", "pg_catalog.int8", false))
	changed := table("orders",
		column("order_id", "pg_catalog.int8", false),
		column("note", "pg_catalog.text", true),
	)
	diff := compare(t, snapshotOf("sales", changed), snapshotOf("sales", plain))
	report := changeclass.Classify(diff, changeclass.Facts{})

	summary := report.Summary()
	total := 0
	for _, count := range summary {
		total += count
	}
	if total != len(report.Assessments) {
		t.Fatalf("summary covers %d of %d assessments: %#v", total, len(report.Assessments), summary)
	}
	for class := range summary {
		if !class.Valid() {
			t.Fatalf("summary names unaccepted class %q", class)
		}
	}
}

func TestLexiconListsEveryAcceptedValue(t *testing.T) {
	evidence := []changeclass.Evidence{
		changeclass.EvidenceDiff, changeclass.EvidenceConstraintData, changeclass.EvidenceUnsupplied,
	}
	if len(evidence) != len(changeclass.EvidenceSources) {
		t.Fatalf("EvidenceSources has %d entries but %d are declared", len(changeclass.EvidenceSources), len(evidence))
	}
	for _, value := range changeclass.EvidenceSources {
		if !value.Valid() {
			t.Errorf("EvidenceSources lists %q but Valid() rejects it", value)
		}
	}
	for _, bad := range []changeclass.Evidence{"", "Diff", "observed"} {
		if bad.Valid() {
			t.Errorf("Valid() accepted evidence %q", bad)
		}
	}

	migration := []changeclass.DataMigration{
		changeclass.DataMigrationNotRequired, changeclass.DataMigrationRequired, changeclass.DataMigrationUndetermined,
	}
	if len(migration) != len(changeclass.DataMigrationVerdicts) {
		t.Fatalf("DataMigrationVerdicts has %d entries but %d are declared", len(changeclass.DataMigrationVerdicts), len(migration))
	}
	for _, value := range changeclass.DataMigrationVerdicts {
		if !value.Valid() {
			t.Errorf("DataMigrationVerdicts lists %q but Valid() rejects it", value)
		}
	}

	destructiveness := []changeclass.Destructiveness{
		changeclass.DestructivenessKeepsValues, changeclass.DestructivenessMayLoseValues,
		changeclass.DestructivenessLosesValues, changeclass.DestructivenessUndetermined,
	}
	if len(destructiveness) != len(changeclass.DestructivenessVerdicts) {
		t.Fatalf("DestructivenessVerdicts has %d entries but %d are declared", len(changeclass.DestructivenessVerdicts), len(destructiveness))
	}
	for _, value := range changeclass.DestructivenessVerdicts {
		if !value.Valid() {
			t.Errorf("DestructivenessVerdicts lists %q but Valid() rejects it", value)
		}
	}
}

func singleAssessment(t *testing.T, report changeclass.Report) changeclass.Assessment {
	t.Helper()
	if len(report.Assessments) != 1 {
		t.Fatalf("expected exactly one assessment, got %d: %#v", len(report.Assessments), report.Assessments)
	}
	return report.Assessments[0]
}

// TestClassifyDoesNotReadExecutionOrder pins that the same change gets the same
// answer no matter where it appears in the diff. Sequencing belongs to the
// caller; this package judges one change at a time.
func TestClassifyDoesNotReadExecutionOrder(t *testing.T) {
	one := schemadiff.Change{Kind: schemadiff.AddColumn, Table: "public.orders", Column: &physical.Column{Name: "note", PhysicalType: "pg_catalog.text", Nullable: true}}
	other := schemadiff.Change{Kind: schemadiff.DropColumn, Table: "public.orders", BeforeColumn: &physical.Column{Name: "legacy", PhysicalType: "pg_catalog.text", Nullable: true}}

	forward := changeclass.Classify(schemadiff.Diff{Database: "sales", Changes: []schemadiff.Change{one, other}}, changeclass.Facts{})
	backward := changeclass.Classify(schemadiff.Diff{Database: "sales", Changes: []schemadiff.Change{other, one}}, changeclass.Facts{})

	forwardByKind := map[schemadiff.ChangeKind]releaseplan.ChangeClassification{}
	for _, assessment := range forward.Assessments {
		forwardByKind[assessment.Change.Kind] = assessment.Class
	}
	for _, assessment := range backward.Assessments {
		if got := forwardByKind[assessment.Change.Kind]; got != assessment.Class {
			t.Fatalf("%s changed class with order: %q vs %q", assessment.Change.Kind, got, assessment.Class)
		}
	}
	// The report order follows the diff, so a caller can pair by index too.
	if forward.Assessments[0].Change.Kind != one.Kind || backward.Assessments[0].Change.Kind != other.Kind {
		t.Fatalf("assessments are not in diff order: %v", backward.Assessments)
	}
}

func mustID(value string) core.CanonicalID { return core.MustCanonicalID(value) }
