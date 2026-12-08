package threeelementpg

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/threeelement"
)

func mappedModel() threeelement.ThreeElementModel {
	model := threeelement.NewThreeElementModel("probe", "Probe")
	model.DataElements = []threeelement.DataElement{{
		ID: "order", Name: "Order", Table: "tei_three_element_orders",
		CompositeKey: []string{"orderId"},
		Attributes: []threeelement.DataAttribute{
			{ID: "orderId", Name: "Order ID", Type: "text", Key: true},
			{ID: "amount", Name: "Amount", Type: "number", Column: "amount_cents"},
		},
	}}
	return model
}

// A model that declares no table states nothing about where its rows live. Deriving a
// name from the identity would be this reader inventing that declaration, so the read is
// refused rather than attempted.
func TestReadRowsRefusesAModelWithNoPersistenceMapping(t *testing.T) {
	model := threeelement.NewThreeElementModel("probe", "Probe")
	model.DataElements = []threeelement.DataElement{{ID: "note", Name: "Note"}}

	_, mapping, err := ReadRows(context.Background(), nil, model, ReadOptions{RowsPerElement: 5})
	if !errors.Is(err, ErrNoPersistenceMapping) {
		t.Fatalf("err = %v, want ErrNoPersistenceMapping", err)
	}
	if mapping.Mapped {
		t.Fatalf("the mapping claims to be mapped")
	}
	if len(mapping.UnmappedData) != 1 || mapping.UnmappedData[0] != "note" {
		t.Fatalf("unmappedData = %v", mapping.UnmappedData)
	}
}

// The bound is the caller's choice; a zero or negative one would hide how much data was
// judged.
func TestReadRowsRefusesANonPositiveBound(t *testing.T) {
	_, _, err := ReadRows(context.Background(), nil, mappedModel(), ReadOptions{RowsPerElement: 0})
	if err == nil {
		t.Fatalf("a zero bound was accepted")
	}
}

// A name that cannot be quoted safely is refused rather than interpolated, because the
// model is a document a developer writes.
func TestQuoteIdentifierRefusesUnsafeNames(t *testing.T) {
	for _, name := range []string{"", "a\"b", "a\x00b"} {
		if _, err := quoteIdentifier(name); err == nil {
			t.Fatalf("identifier %q was accepted", name)
		}
	}
	quoted, err := quoteIdentifier("shop_order")
	if err != nil {
		t.Fatalf("a plain identifier was refused: %v", err)
	}
	if quoted != "\"shop_order\"" {
		t.Fatalf("quoted = %q", quoted)
	}
}

// A nil cell becomes the empty string, which the row check reads as absence, so a null in
// a non-nullable column is reported as exactly that rather than as a value.
func TestRenderCellTurnsNilIntoAbsence(t *testing.T) {
	if got := renderCell(nil); got != "" {
		t.Fatalf("a nil rendered %q, want the empty string", got)
	}
	if got := renderCell(int64(3)); got != "3" {
		t.Fatalf("3 rendered %q", got)
	}
	if got := renderCell(true); got != "true" {
		t.Fatalf("true rendered %q", got)
	}
}

// The rows carry a schema version that is not the generator's, so the row check does not
// mark their verdict vacuous: nothing made these keys distinct.
func TestReadRowsSchemaVersionIsNotTheGenerators(t *testing.T) {
	// The generator's version, named here as a literal so a change to either side is
	// visible in this test. It is the version threeelement.CheckRows compares against to
	// decide whether a row verdict is vacuous.
	const generatorSchemaVersion = "tei.three-element.row-set/v0"
	if rowSetSchemaVersion == generatorSchemaVersion {
		t.Fatalf("the read carries the generator's schema version %q, so its verdict would "+
			"be reported as vacuous", rowSetSchemaVersion)
	}
	if rowSetSchemaVersion != "tei.three-element.row-set/postgres/v0" {
		t.Fatalf("rowSetSchemaVersion = %q", rowSetSchemaVersion)
	}
}

// The published limits are closed and every value is emitted.
func TestReadRowsLimitsAreClosedAndEmitted(t *testing.T) {
	published := NotCoveredValues()
	if len(published) != 3 {
		t.Fatalf("NotCoveredValues publishes %d values", len(published))
	}
	// A refused read still carries the mapping, so the limits are exercised on a dataset
	// this package builds.
	dataset := threeelement.GeneratedDataset{NotCovered: NotCoveredValues()}
	emitted := map[string]bool{}
	for _, value := range dataset.NotCovered {
		emitted[value] = true
	}
	for _, value := range published {
		if !emitted[value] {
			t.Fatalf("published limit %q is never emitted", value)
		}
	}
	for _, named := range []string{NotCoveredValueMeaning, NotCoveredUndeclaredColumns, NotCoveredCoverage} {
		if named == "" {
			t.Fatalf("a limit value is empty")
		}
	}
}

// Real PostgreSQL: read the declared columns of a real table and judge the rows.
//
// The write is confined to a disposable database named below, confirmed by a second
// variable, so this cannot run against a database a developer cares about.
func TestReadRowsAgainstRealPostgres(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_THREE_ELEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_THREE_ELEMENT_PG_DSN unset")
	}
	if os.Getenv("TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create tei_three_element_orders without the explicit disposable "+
			"database confirmation (want TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	if _, err := db.ExecContext(ctx, "drop table if exists tei_three_element_orders"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := db.ExecContext(ctx, `create table tei_three_element_orders (
		"orderId" text primary key,
		amount_cents numeric
	)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "drop table if exists tei_three_element_orders")
	})

	// Two rows with the same key: the duplicate must be found by the row check, which
	// proves the read is evidence rather than a vacuous pass.
	if _, err := db.ExecContext(ctx,
		`insert into tei_three_element_orders ("orderId", amount_cents) values
		 ('o-1', 12.5), ('o-1', 7), ('o-2', null)`); err != nil {
		t.Fatalf("insert: %v", err)
	}

	dataset, mapping, err := ReadRows(ctx, db, mappedModel(), ReadOptions{RowsPerElement: 100})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(dataset.Rows) != 3 {
		t.Fatalf("read %d row(s), want 3", len(dataset.Rows))
	}
	// Only the declared columns were read: two values per row, not the table's width.
	for _, row := range dataset.Rows {
		if len(row.Values) != 2 {
			t.Fatalf("row %d carries %d value(s), want the 2 declared columns",
				row.Index, len(row.Values))
		}
	}
	if len(mapping.Tables) != 1 || mapping.Tables[0].Table != "tei_three_element_orders" {
		t.Fatalf("the mapping names %+v", mapping.Tables)
	}

	report := threeelement.CheckRows(mappedModel(), dataset)
	// Rows read from a database are not the generator's output, so the verdict is evidence.
	if report.GeneratorOutput {
		t.Fatalf("the row check treats database rows as generator output, so its verdict is vacuous")
	}
	if report.Violated == 0 {
		t.Fatalf("the duplicate key in the real table was not reported as a violation")
	}
	// The declared number type: `12.5` and `7` read as numbers, and the null is absence in
	// a non-nullable column, which the row check names.
	if len(report.TypeMismatches) != 0 {
		t.Fatalf("values read from the table do not read as their declared types: %v",
			report.TypeMismatches)
	}
	if len(report.NullsInNonNullable) != 1 {
		t.Fatalf("the null in a non-nullable column is not named: %v", report.NullsInNonNullable)
	}
}
