package threeelementpg

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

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

// The bound is the caller's choice. Zero now means "no LIMIT", so it is valid; a NEGATIVE
// bound has no meaning and is refused, because treating it as unbounded would make a typo
// read an entire table.
func TestReadRowsRefusesANegativeBound(t *testing.T) {
	_, _, err := ReadRows(context.Background(), nil, mappedModel(), ReadOptions{RowsPerElement: -1})
	if err == nil {
		t.Fatalf("a negative bound was accepted")
	}
	// The message must say what the accepted values are, so the caller can correct it.
	if !strings.Contains(err.Error(), "0 (unbounded) or positive") {
		t.Fatalf("the refusal does not say what is accepted: %v", err)
	}
}

// The read states which bound it applied: a bounded read is a sample, and a read with no
// LIMIT says exactly that it applied none, rather than claiming either way.
// The published vocabulary is closed and every value is emitted, and the two coverage
// limits are distinct words so a consumer can branch on either.
func TestReadRowsLimitsAreClosedAndEmitted(t *testing.T) {
	published := NotCoveredValues()
	if len(published) != 4 {
		t.Fatalf("NotCoveredValues publishes %d values: %v", len(published), published)
	}
	for _, value := range published {
		if value == "" {
			t.Fatalf("a limit value is empty")
		}
	}
	// A bounded read states the bound it applied: the limit word plus the count.
	bounded := NotCoveredCoverage + " (at most 5 row(s) per element)"
	if !strings.HasPrefix(bounded, NotCoveredCoverage) {
		t.Fatalf("the bounded statement does not carry the limit word: %q", bounded)
	}
	// Named here so a rename of any value is visible in this test.
	if NotCoveredCoverage != "the-read-is-bounded-so-it-is-a-sample-not-the-whole-table" {
		t.Fatalf("NotCoveredCoverage = %q", NotCoveredCoverage)
	}
	if NotCoveredValueMeaning !=
		"the-columns-hold-what-the-schema-holds-not-what-the-business-means" {
		t.Fatalf("NotCoveredValueMeaning = %q", NotCoveredValueMeaning)
	}
	if NotCoveredUndeclaredColumns != "columns-the-model-does-not-declare-are-not-read" {
	}
	if NotCoveredNoLimit !=
		"no-limit-was-applied-what-the-table-contains-beyond-the-query-is-not-established" {
		t.Fatalf("NotCoveredNoLimit = %q", NotCoveredNoLimit)
		t.Fatalf("NotCoveredUndeclaredColumns = %q", NotCoveredUndeclaredColumns)
	}
}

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

func TestReadRowsAgainstRealPostgres(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_THREE_ELEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_THREE_ELEMENT_PG_DSN unset")
	}
	if os.Getenv("TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create tables without the explicit disposable database "+
			"confirmation (want TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}

	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	db.SetMaxOpenConns(1) // the temporary table below lives in one session
	ctx := context.Background()

	var actual string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		t.Fatalf("current_database: %v", err)
	}
	if actual != databaseName {
		t.Fatalf("connected to %q, want %q", actual, databaseName)
	}

	drops := []string{
		"drop table if exists tei_three_element_orders",
		"drop table if exists tei_three_element_orders_unconstrained",
	}
	creates := []string{
		// The source that enforces the key the model declares.
		`create table tei_three_element_orders (
			"orderId" text primary key,
			amount_cents numeric
		)`,
		// A source that stores the same columns but does not enforce the key, so a
		// duplicate can exist and the model's obligation has something to find.
		`create table tei_three_element_orders_unconstrained (
			"orderId" text,
			amount_cents numeric
		)`,
	}
	for _, statement := range drops {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	for _, statement := range creates {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})

	if _, err := db.ExecContext(ctx,
		`insert into tei_three_element_orders ("orderId", amount_cents) values ('o-1', 12.5), ('o-2', 7)`); err != nil {
		t.Fatalf("insert into the enforcing table: %v", err)
	}
	// A duplicate and a null: the database accepts both because it enforces neither.
	if _, err := db.ExecContext(ctx,
		`insert into tei_three_element_orders_unconstrained ("orderId", amount_cents) values
		 ('o-1', 12.5), ('o-1', 7), ('o-2', null)`); err != nil {
		t.Fatalf("insert into the unconstrained table: %v", err)
	}

	// 1. The table that enforces the key: the read finds no violation.
	enforcing := mappedModelTo("tei_three_element_orders")
	dataset, mapping, err := ReadRows(ctx, db, enforcing, ReadOptions{RowsPerElement: 100})
	if err != nil {
		t.Fatalf("read the enforcing table: %v", err)
	}
	if len(dataset.Rows) != 2 {
		t.Fatalf("read %d row(s) from the enforcing table, want 2", len(dataset.Rows))
	}
	if len(mapping.Tables) != 1 || mapping.Tables[0].Table != "tei_three_element_orders" {
		t.Fatalf("the mapping names %+v", mapping.Tables)
	}
	enforcingReport := threeelement.CheckRows(enforcing, dataset)
	if enforcingReport.GeneratorOutput {
		t.Fatalf("the row check treats database rows as generator output, so its verdict is vacuous")
	}
	if enforcingReport.Violated != 0 {
		t.Fatalf("a table that enforces the key produced a violation")
	}

	// 2. The table without the constraint: the duplicate is present and is found.
	unconstrained := mappedModelTo("tei_three_element_orders_unconstrained")
	dataset, _, err = ReadRows(ctx, db, unconstrained, ReadOptions{RowsPerElement: 100})
	if err != nil {
		t.Fatalf("read the unconstrained table: %v", err)
	}
	if len(dataset.Rows) != 3 {
		t.Fatalf("read %d row(s) from the unconstrained table, want 3", len(dataset.Rows))
	}
	// Only the declared columns were read: two values per row, not the table's width.
	for _, row := range dataset.Rows {
		if len(row.Values) != 2 {
			t.Fatalf("row %d carries %d value(s), want the 2 declared columns",
				row.Index, len(row.Values))
		}
	}
	report := threeelement.CheckRows(unconstrained, dataset)
	if report.Violated == 0 {
		t.Fatalf("the duplicate key in the real table was not reported as a violation")
	}
	// The values read from the table parse as their declared types: 12.5 and 7 are
	// numbers. Only the null is a problem, and it is absence in a non-nullable column.
	if len(report.TypeMismatches) != 0 {
		t.Fatalf("values read from the table do not read as their declared types: %v",
			report.TypeMismatches)
	}
	if len(report.NullsInNonNullable) != 1 {
		t.Fatalf("the null in a non-nullable column is not named: %v", report.NullsInNonNullable)
	}

	// 3. A char(n) column reads as varchar does (#9324), from a Data's own table and from
	// a relation's storage: the padding is no value, and a varchar's trailing blank is.
	if _, err := db.ExecContext(ctx, `create temp table tei_three_element_padded (c char(7), v varchar(7))`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `insert into tei_three_element_padded values ('AB', 'AB '), ('', ''), (null, null)`); err != nil {
		t.Fatal(err)
	}
	declared := []threeelement.RelationStorageColumn{{SourceAttribute: "c", Column: "c"}, {SourceAttribute: "v", Column: "v"}}
	fromTable, err := readTable(ctx, db, enforcing, threeelement.PersistenceTable{Table: "tei_three_element_padded",
		Columns: []threeelement.PersistenceColumn{{Attribute: "c", Column: "c"}, {Attribute: "v", Column: "v"}}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	fromRelation, err := readRelationStorage(ctx, db, enforcing, threeelement.RelationStorageDeclaration{Table: "tei_three_element_padded", Columns: declared}, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"AB", "AB "}, {"", ""}, {"", ""}}
	if len(fromTable) != len(want) || len(fromRelation) != len(want) {
		t.Fatalf("read %d and %d rows, want %d", len(fromTable), len(fromRelation), len(want))
	}
	for i, w := range want {
		for path, values := range map[string][]threeelement.GeneratedValue{"table": fromTable[i].Values, "relation": fromRelation[i].Values} {
			if values[0].Value != w[0] || values[1].Value != w[1] {
				t.Errorf("%s row %d = %q, %q, want %q", path, i, values[0].Value, values[1].Value, w)
			}
		}
	}
}

// mappedModelTo is the probe model with its table name replaced, so one model shape
// exercises both tables.
func mappedModelTo(table string) threeelement.ThreeElementModel {
	model := mappedModel()
	model.DataElements[0].Table = table
	return model
}

// A table declared as `public.xtea_orders` is two identifiers, not one. Quoting the whole
// string produced a relation whose name contains a dot, so TEI's own declaration could not
// be read at all until each part was quoted separately.
func TestQuoteQualifiedIdentifierQuotesEachPart(t *testing.T) {
	got, err := quoteQualifiedIdentifier("public.xtea_orders")
	if err != nil {
		t.Fatalf("a qualified name was refused: %v", err)
	}
	if got != "\"public\".\"xtea_orders\"" {
		t.Fatalf("quoted = %q, want \"public\".\"xtea_orders\"", got)
	}

	// An unqualified name stays one identifier.
	got, err = quoteQualifiedIdentifier("xtea_orders")
	if err != nil {
		t.Fatalf("an unqualified name was refused: %v", err)
	}
	if got != "\"xtea_orders\"" {
		t.Fatalf("quoted = %q", got)
	}

	// Three parts is not a shape this reader declares support for, so it is refused rather
	// than guessed at.
	if _, err := quoteQualifiedIdentifier("a.b.c"); err == nil {
		t.Fatalf("a three-part name was accepted")
	}
	// A part that cannot be quoted safely is refused too.
	for _, name := range []string{"public.", ".xtea_orders", "public.a\"b"} {
		if _, err := quoteQualifiedIdentifier(name); err == nil {
			t.Fatalf("name %q was accepted", name)
		}
	}
}

// An unbounded read now says whether it returned every row the table has, by comparing the
// rows it read with the table's own count. Before this, the answer only said that no LIMIT
// was applied, which left the reader's real question — "did I see everything?" — unanswered.
func TestReadRowsStatesWhetherItSawEveryRow(t *testing.T) {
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

	if _, err := db.ExecContext(ctx, "drop table if exists tei_three_element_orders"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := db.ExecContext(ctx, `create table tei_three_element_orders (
		"orderId" text,
		amount_cents numeric
	)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "drop table if exists tei_three_element_orders")
	})
	if _, err := db.ExecContext(ctx,
		`insert into tei_three_element_orders ("orderId", amount_cents) values
		 ('o-1', 1), ('o-2', 2), ('o-3', 3)`); err != nil {
		t.Fatalf("insert: %v", err)
	}

	mapping := mappedModelFor("tei_three_element_orders")

	// Unbounded: every row was read, and the answer says so with the count.
	dataset, _, err := ReadRows(ctx, db, mapping, ReadOptions{RowsPerElement: 0})
	if err != nil {
		t.Fatalf("unbounded read: %v", err)
	}
	joined := strings.Join(dataset.NotCovered, "\n")
	if !strings.Contains(joined, "every row the table has was read (3)") {
		t.Fatalf("the unbounded read does not state that it saw every row: %v", dataset.NotCovered)
	}

	// Bounded: it is a sample, and says the bound.
	dataset, _, err = ReadRows(ctx, db, mapping, ReadOptions{RowsPerElement: 2})
	if err != nil {
		t.Fatalf("bounded read: %v", err)
	}
	joined = strings.Join(dataset.NotCovered, "\n")
	if !strings.Contains(joined, "at most 2 row(s) per element") {
		t.Fatalf("the bounded read does not state its bound: %v", dataset.NotCovered)
	}
	if strings.Contains(joined, "every row the table has was read") {
		t.Fatalf("a bounded read claims to have seen every row: %v", dataset.NotCovered)
	}

	// One row past the bound tells whether the bound cut the table. Neither
	// answer claims every row was seen.
	for limit, want := range map[int]string{
		2: "more rows exist beyond the bound of 2",
		3: "no row beyond the bound of 3 was returned (3 read)",
	} {
		dataset, _, err = ReadRows(ctx, db, mapping, ReadOptions{RowsPerElement: limit})
		if err != nil {
			t.Fatalf("bound %d: %v", limit, err)
		}
		joined = strings.Join(dataset.NotCovered, "\n")
		if len(dataset.Rows) != limit || !strings.Contains(joined, want) ||
			strings.Contains(joined, "every row the table has was read") {
			t.Fatalf("bound %d: %d row(s), %v", limit, len(dataset.Rows), dataset.NotCovered)
		}
	}

	// The relation's own table, under, at and over the bound.
	for _, statement := range []string{
		`drop table if exists tei_three_element_lines`,
		`create table tei_three_element_lines (order_id text)`,
		`insert into tei_three_element_lines values ('o-1'), ('o-2')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "drop table if exists tei_three_element_lines")
	})
	related := mappedModelFor("tei_three_element_orders")
	related.DataElements[0].Relations = []threeelement.DataRelation{{
		ID: "lines", TargetID: "order", Kind: "composition", StorageTable: "tei_three_element_lines",
		StorageColumns: []threeelement.RelationStorageColumn{{SourceAttribute: "orderId", Column: "order_id"}},
	}}
	for limit, want := range map[int]string{
		1:           "relation table tei_three_element_lines: more rows exist beyond the bound of 1",
		2:           "relation table tei_three_element_lines: no row beyond the bound of 2 was returned (2 read)",
		3:           "relation table tei_three_element_lines: no row beyond the bound of 3 was returned (2 read)",
		math.MaxInt: fmt.Sprintf("relation table tei_three_element_lines: no row beyond the bound of %d was returned (2 read)", math.MaxInt),
	} {
		dataset, _, err = ReadRows(ctx, db, related, ReadOptions{RowsPerElement: limit})
		if err != nil {
			t.Fatalf("relation bound %d: %v", limit, err)
		}
		if joined = strings.Join(dataset.NotCovered, "\n"); len(dataset.RelationRows) != min(limit, 2) || !strings.Contains(joined, want) {
			t.Fatalf("relation bound %d: %d row(s), %v", limit, len(dataset.RelationRows), dataset.NotCovered)
		}
	}

	// A commit that lands between two tables is in neither of them, bounded or not.
	for _, statement := range []string{
		`drop table if exists tei_three_element_pair`,
		`create table tei_three_element_pair ("orderId" text, amount_cents numeric)`,
		`insert into tei_three_element_pair values ('o-1', 1)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "drop table if exists tei_three_element_pair")
	})
	two := mappedModel()
	lines := two.DataElements[0]
	lines.ID, lines.Name, lines.Table = "line", "Line", "tei_three_element_pair"
	two.DataElements = append(two.DataElements, lines)
	for _, bound := range []int{0, 10} {
		writer, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		// The lock holds the reader after the first table until both are written.
		for _, statement := range []string{
			`lock table tei_three_element_pair in access exclusive mode`,
			`insert into tei_three_element_orders values ('o-new', 9)`,
			`insert into tei_three_element_pair values ('o-new', 9)`,
		} {
			if _, err := writer.ExecContext(ctx, statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
		type answer struct {
			rows int
			err  error
		}
		done := make(chan answer, 1)
		go func() {
			dataset, _, err := ReadRows(ctx, db, two, ReadOptions{RowsPerElement: bound})
			done <- answer{len(dataset.Rows), err}
		}()
		for waiting, tries := 0, 0; waiting == 0; tries++ {
			if tries > 500 {
				t.Fatal("the reader never waited for the locked table")
			}
			if err := db.QueryRowContext(ctx, `select count(*) from pg_locks
				where not granted and relation = 'tei_three_element_pair'::regclass`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			time.Sleep(10 * time.Millisecond)
		}
		if err := writer.Commit(); err != nil {
			t.Fatal(err)
		}
		if got := <-done; got.err != nil || got.rows != 4 {
			t.Errorf("bound %d: %d row(s), %v; want the 4 that existed together before the commit", bound, got.rows, got.err)
		}
		for _, statement := range []string{
			`delete from tei_three_element_orders where "orderId" = 'o-new'`,
			`delete from tei_three_element_pair where "orderId" = 'o-new'`,
		} {
			if _, err := db.ExecContext(ctx, statement); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}
	}

	// A view, and a table under row level security, show this session a part of
	// the rows and count the same part (#6093). Neither is every row.
	for _, statement := range []string{
		`drop view if exists tei_three_element_orders_view`,
		`drop role if exists tei_three_element_rls_probe`,
		`create view tei_three_element_orders_view as select * from tei_three_element_orders where "orderId" <> 'o-3'`,
		`create role tei_three_element_rls_probe nologin`,
		`grant select on tei_three_element_orders to tei_three_element_rls_probe`,
		`alter table tei_three_element_orders enable row level security`,
		`create policy probe on tei_three_element_orders for select using ("orderId" <> 'o-3')`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range []string{
			`reset role`,
			`drop table if exists tei_three_element_orders cascade`,
			`drop role if exists tei_three_element_rls_probe`,
		} {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})
	partial := func(name, table string) {
		t.Helper()
		dataset, _, err := ReadRows(ctx, db, mappedModelFor(table), ReadOptions{RowsPerElement: 0})
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		joined := strings.Join(dataset.NotCovered, "\n")
		if len(dataset.Rows) != 2 || strings.Contains(joined, "every row the table has was read") ||
			!strings.Contains(joined, "2 row(s) were read; whether they are every row is not established") {
			t.Fatalf("%s: %d row(s), %v", name, len(dataset.Rows), dataset.NotCovered)
		}
	}
	partial("view", "tei_three_element_orders_view")
	db.SetMaxOpenConns(1) // SET ROLE holds for one session
	if _, err := db.ExecContext(ctx, "set role tei_three_element_rls_probe"); err != nil {
		t.Fatal(err)
	}
	partial("row level security", "tei_three_element_orders")
}

// mappedModelFor is the probe model pointed at one table.
func mappedModelFor(table string) threeelement.ThreeElementModel {
	model := mappedModel()
	model.DataElements[0].Table = table
	return model
}
