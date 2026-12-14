package threeelementpersist

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/database/persistence"
	"tei/internal/syntax"
	"tei/internal/threeelement"
	"tei/internal/threeelementpg"
)

// teiOwnDeclaration is TEI's own persistence declaration, copied verbatim from the
// workspace TEI's store path applies (`cmd/tei/cli_postgres_store_pg_test.go` builds it for
// `-postgres-store`). The point of this test is that the declaration is TEI's, not one
// written for the test: the three-element declarations are derived from it.
const teiOwnDeclaration = `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.xtea_orders

    column sales.order.order_id -> order_id storage int64 required
    column sales.order.status -> status storage varchar required
    column sales.order.order_date -> order_date storage date required

    primary-key sales.order.order_id
}
`

// probeModelForTEIDeclaration is a three-element model of the same semantic data. Only the
// identities have to line up; the table and columns are what the bridge copies from TEI's
// declaration.
func probeModelForTEIDeclaration() threeelement.ThreeElementModel {
	model := threeelement.NewThreeElementModel("sales-core", "Sales core")
	model.DataElements = []threeelement.DataElement{{
		ID: "sales.order", Name: "Order",
		CompositeKey: []string{"sales.order.order_id"},
		Attributes: []threeelement.DataAttribute{
			{ID: "sales.order.order_id", Name: "Order ID", Type: "text", Key: true},
			{ID: "sales.order.status", Name: "Status", Type: "text"},
			{ID: "sales.order.order_date", Name: "Order date", Type: "date"},
		},
	}}
	return model
}

// The bridge reads TEI's declaration and produces the three-element mapping. TEI already
// states where the rows live; making a developer write the same facts twice would be
// duplicating the source of truth.
func TestTEIsOwnDeclarationBecomesTheThreeElementMapping(t *testing.T) {
	mapping, err := syntax.NewParser(teiOwnDeclaration).ParsePersistence()
	if err != nil {
		t.Fatalf("TEI's own declaration does not parse: %v", err)
	}

	applied := ApplyPersistenceDeclarations(probeModelForTEIDeclaration(),
		[]persistence.Mapping{mapping})
	if len(applied.Unmatched) != 0 {
		t.Fatalf("the declaration names a Data the model does not: %+v", applied.Unmatched)
	}
	if len(applied.KeyDisagreements) != 0 {
		t.Fatalf("the model and the declaration disagree on the key: %+v",
			applied.KeyDisagreements)
	}
	model := applied.Model

	persisting := threeelement.DerivePersistenceMapping(model)
	if !persisting.Mapped {
		t.Fatalf("the derived model declares no mapping")
	}
	if persisting.Tables[0].Table != "public.xtea_orders" {
		t.Fatalf("table = %q", persisting.Tables[0].Table)
	}
	want := map[string]string{
		"sales.order.order_id":   "order_id",
		"sales.order.status":     "status",
		"sales.order.order_date": "order_date",
	}
	for _, column := range persisting.Tables[0].Columns {
		if want[column.Attribute] != column.Column {
			t.Fatalf("column %q = %q, want %q", column.Attribute, column.Column, want[column.Attribute])
		}
		// Every column in TEI's declaration is `required`, so the model must state the
		// attributes as non-nullable; otherwise a null there could not be reported.
		if column.Source != threeelement.ColumnSourceDeclared {
			t.Fatalf("column %q source = %q, want declared", column.Attribute, column.Source)
		}
	}
	for _, element := range model.DataElements {
		for _, attribute := range element.Attributes {
			if attribute.Nullable {
				t.Fatalf("attribute %q is nullable although TEI declares the column required",
					attribute.ID)
			}
		}
	}
}

// Real PostgreSQL: read the table TEI's own declaration names, through the mapping derived
// from that declaration, and judge the rows.
//
// The table below is created WITHOUT the constraints TEI's declaration states, which is
// what a source that does not enforce them looks like: a duplicate key and a null in a
// required column can then exist, and the row check must find both. This is the point of
// reading real data — a source that enforces the declaration would make the verdict
// vacuous.
func TestReadTEIDeclaredTableAgainstRealPostgres(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_THREE_ELEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_THREE_ELEMENT_PG_DSN unset")
	}
	if os.Getenv("TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create public.xtea_orders_read without the explicit "+
			"disposable database confirmation (want TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED=%s)",
			databaseName)
	}

	mapping, err := syntax.NewParser(teiOwnDeclaration).ParsePersistence()
	if err != nil {
		t.Fatalf("TEI's own declaration does not parse: %v", err)
	}
	model := ApplyPersistenceDeclarations(probeModelForTEIDeclaration(),
		[]persistence.Mapping{mapping}).Model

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

	// A separate table name, so this does not race the store-path suite.
	const table = "public.xtea_orders_read"
	if _, err := db.ExecContext(ctx, "drop table if exists "+table); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if _, err := db.ExecContext(ctx, "create table "+table+` (
		order_id bigint,
		status varchar,
		order_date date
	)`); err != nil {
		t.Fatalf("create: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), "drop table if exists "+table)
	})
	if _, err := db.ExecContext(ctx, "insert into "+table+
		` (order_id, status, order_date) values
		 (1, 'open', '2026-01-01'), (1, 'open', '2026-01-02'), (2, null, '2026-01-03')`); err != nil {
		t.Fatalf("insert: %v", err)
	}

	// Point the derived model at the table this test created. The columns are still the
	// ones TEI's declaration names.
	model.DataElements[0].Table = table

	dataset, derived, err := threeelementpg.ReadRows(ctx, db, model,
		threeelementpg.ReadOptions{RowsPerElement: 100})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if derived.Tables[0].Table != table {
		t.Fatalf("the reader used %q", derived.Tables[0].Table)
	}
	if len(dataset.Rows) != 3 {
		t.Fatalf("read %d row(s), want 3", len(dataset.Rows))
	}

	report := threeelement.CheckRows(model, dataset)
	if report.GeneratorOutput {
		t.Fatalf("the row check treats the database rows as generator output, so its verdict is vacuous")
	}
	if report.Violated == 0 {
		t.Fatalf("the duplicate key that exists in the declared table was not reported")
	}
	if len(report.NullsInNonNullable) == 0 {
		t.Fatalf("the null in a column TEI declares required was not reported")
	}
}

// The declaration for a child table that references a parent mapping. TEI's parser reads
// one mapping per declaration, so a reference to another mapping needs that mapping too.
const teiChildDeclaration = `persist sales_core.order {
    database sales_core
    semantic sales.order
    table tei_three_element_fk_orders

    column sales.order.order_id -> orderId storage varchar required
    column sales.order.customer_id -> customerId storage varchar required

    primary-key sales.order.order_id

    foreign-key order_customer {
        source sales.order.customer_id
        references sales_core.customer
        target sales.customer.customer_id
    }
}
`

const teiParentDeclaration = `persist sales_core.customer {
    database sales_core
    semantic sales.customer
    table tei_three_element_fk_customers

    column sales.customer.customer_id -> customerId storage varchar required

    primary-key sales.customer.customer_id
}
`

// Real PostgreSQL: a child row whose declared reference has no parent must be reported.
//
// Two limitations are enforced rather than papered over: with no child rows the reference
// cannot be judged, and with no parent set it is not-evaluable. Only when both sets are
// present can a dangling reference be found.
func TestReadDeclaredReferenceAgainstRealPostgres(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_THREE_ELEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_THREE_ELEMENT_PG_DSN unset")
	}
	if os.Getenv("TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the reference tables without the explicit disposable "+
			"database confirmation (want TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}

	parentMapping, err := syntax.NewParser(teiParentDeclaration).ParsePersistence()
	if err != nil {
		t.Fatalf("the parent declaration does not parse: %v", err)
	}
	childMapping, err := syntax.NewParser(teiChildDeclaration).ParsePersistence()
	if err != nil {
		t.Fatalf("the child declaration does not parse: %v", err)
	}

	// The model states no mapping and no reference: both come from the declarations.
	model := threeelement.NewThreeElementModel("sales-core", "Sales core")
	model.DataElements = []threeelement.DataElement{
		{ID: "sales.order", Name: "Order", Attributes: []threeelement.DataAttribute{
			{ID: "sales.order.order_id", Name: "Order ID", Type: "text"},
			{ID: "sales.order.customer_id", Name: "Customer ID", Type: "text"},
		}},
		{ID: "sales.customer", Name: "Customer", Attributes: []threeelement.DataAttribute{
			{ID: "sales.customer.customer_id", Name: "Customer ID", Type: "text"},
		}},
	}
	applied := ApplyPersistenceDeclarations(model,
		[]persistence.Mapping{parentMapping, childMapping})
	if len(applied.UnresolvedRefs) != 0 {
		t.Fatalf("the reference did not resolve: %+v", applied.UnresolvedRefs)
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

	drops := []string{
		"drop table if exists tei_three_element_fk_orders",
		"drop table if exists tei_three_element_fk_customers",
	}
	for _, statement := range drops {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})
	// The child table is created WITHOUT the constraint, which is what a source that does
	// not enforce it looks like: a dangling reference can exist and the read must find it.
	for _, statement := range []string{
		`create table tei_three_element_fk_customers ("customerId" varchar)`,
		`create table tei_three_element_fk_orders ("orderId" varchar, "customerId" varchar)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	if _, err := db.ExecContext(ctx,
		`insert into tei_three_element_fk_customers ("customerId") values ('c-1')`); err != nil {
		t.Fatalf("insert parent: %v", err)
	}
	// o-1 references c-1 (exists); o-2 references c-9 (does not).
	if _, err := db.ExecContext(ctx,
		`insert into tei_three_element_fk_orders ("orderId", "customerId") values
		 ('o-1', 'c-1'), ('o-2', 'c-9')`); err != nil {
		t.Fatalf("insert child: %v", err)
	}

	dataset, _, err := threeelementpg.ReadRows(ctx, db, applied.Model,
		threeelementpg.ReadOptions{RowsPerElement: 100})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(dataset.Rows) != 3 {
		t.Fatalf("read %d row(s), want 3 (one parent, two children)", len(dataset.Rows))
	}

	report := threeelement.CheckRows(applied.Model, dataset)
	found := false
	for _, finding := range report.Findings {
		if finding.Obligation != threeelement.ObligationForeignKeyResolves {
			continue
		}
		found = true
		if finding.Verdict != threeelement.RowVerdictViolated {
			t.Fatalf("the dangling reference read from the table is %q, want violated",
				finding.Verdict)
		}
	}
	if !found {
		t.Fatalf("no finding is stated for the declared reference")
	}
}

// Real PostgreSQL: the rows of a relation's own storage are read, and a value the source
// element never has is found.
//
// The relation's table is created WITHOUT the constraint that its column references the
// source table, which is what a source that does not enforce it looks like: a dangling pair
// can exist and the read must find it.
func TestReadRelationStorageAgainstRealPostgres(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_THREE_ELEMENT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_THREE_ELEMENT_PG_DSN unset")
	}
	if os.Getenv("TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the relation tables without the explicit disposable "+
			"database confirmation (want TEI_THREE_ELEMENT_PG_CONFIRM_ISOLATED=%s)", databaseName)
	}

	// TEI's own declaration: the mapping whose table holds the relation, plus the
	// relation-storage declaration naming it.
	mapping, err := syntax.NewParser(`persist sales_core.order {
    database sales_core
    semantic sales.order
    table tei_rs_orders

    column sales.order.order_id -> orderId storage varchar required

    primary-key sales.order.order_id
}
`).ParsePersistence()
	if err != nil {
		t.Fatalf("the mapping declaration does not parse: %v", err)
	}
	authoring, err := syntax.NewParser(`relation-storage sales_core.order {
    relation sales.order.lines

    component sales.order.order_id -> orderId storage varchar required
}
`).ParseRelationStorage()
	if err != nil {
		t.Fatalf("the relation-storage declaration does not parse: %v", err)
	}
	mapping.RelationStorage = append(mapping.RelationStorage, authoring.Storage)

	// The model declares the element and the relation, and states no mapping.
	model := threeelement.NewThreeElementModel("sales-core", "Sales core")
	model.DataElements = []threeelement.DataElement{{
		ID: "sales.order", Name: "Order",
		Attributes: []threeelement.DataAttribute{
			{ID: "sales.order.order_id", Name: "Order ID", Type: "text"},
		},
		Relations: []threeelement.DataRelation{
			{ID: "sales.order.lines", TargetID: "sales.order", Kind: "one-to-many"},
		},
	}}
	applied := ApplyPersistenceDeclarations(model, []persistence.Mapping{mapping})
	if applied.Model.DataElements[0].Relations[0].StorageTable != "tei_rs_orders" {
		t.Fatalf("the relation storage was not carried: %+v", applied.Model.DataElements[0].Relations[0])
	}
	resolved := applied.Model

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

	drops := []string{
		"drop table if exists tei_rs_lines",
		"drop table if exists tei_rs_orders",
	}
	for _, statement := range drops {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("drop: %v", err)
		}
	}
	t.Cleanup(func() {
		for _, statement := range drops {
			_, _ = db.ExecContext(context.Background(), statement)
		}
	})
	for _, statement := range []string{
		`create table tei_rs_orders ("orderId" varchar)`,
		// The relation's table has no constraint back to the source table.
		`create table tei_rs_lines ("orderId" varchar)`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("create: %v", err)
		}
	}
	if _, err := db.ExecContext(ctx, `insert into tei_rs_orders values ('o-1')`); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	// One pointer to an existing order, one to an order the source does not have.
	if _, err := db.ExecContext(ctx,
		`insert into tei_rs_lines values ('o-1'), ('o-9')`); err != nil {
		t.Fatalf("insert relation: %v", err)
	}

	// Point both declarations at the relation table by reusing the mapping's own table for
	// the relation storage: the storage attaches to the mapping whose table holds it.
	resolved.DataElements[0].Relations[0].StorageTable = "tei_rs_lines"

	dataset, _, err := threeelementpg.ReadRows(ctx, db, resolved,
		threeelementpg.ReadOptions{RowsPerElement: 100})
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(dataset.RelationRows) != 2 {
		t.Fatalf("read %d relation row(s), want 2", len(dataset.RelationRows))
	}

	report := threeelement.CheckRows(resolved, dataset)
	found := false
	for _, finding := range report.Findings {
		if finding.Obligation != threeelement.ObligationRelationStorageResolves {
			continue
		}
		found = true
		if finding.Verdict != threeelement.RowVerdictViolated {
			t.Fatalf("the dangling pair read from the relation table is %q, want violated",
				finding.Verdict)
		}
	}
	if !found {
		t.Fatalf("no finding is stated for the relation storage")
	}
}
