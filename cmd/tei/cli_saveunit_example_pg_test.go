package main

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/saveunit"
	"tei/internal/semantic"

	_ "github.com/jackc/pgx/v5/stdlib"
)

// Derived plan (c): saveunit's parent-child single-transaction save, driven by
// the SHIPPED example's mappings. The mappings are read from
// examples/xtea-lowcode/databases/sales-core/persistence/ through the same
// reader the CLI uses — nothing in this test hand-writes a mapping — and the
// tables are the ones TEI's DDL creates from those mappings. One unit saves a
// parent and its lines; a unit whose child fails rolls the parent back too.
func TestSaveUnitSavesAParentAndItsLinesOnTheShippedExampleMappings(t *testing.T) {
	const databaseName = "tei_three_element_e2e"
	dsn := os.Getenv("TEI_ADOPTION_EXAMPLE_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_ADOPTION_EXAMPLE_PG_DSN unset")
	}
	if os.Getenv("TEI_ADOPTION_EXAMPLE_PG_CONFIRM_ISOLATED") != databaseName {
		t.Fatalf("refusing to create the saveunit tables without the explicit disposable "+
			"database confirmation (want TEI_ADOPTION_EXAMPLE_PG_CONFIRM_ISOLATED=%s)", databaseName)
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

	_, filename, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test file")
	}
	exampleRoot := filepath.Clean(filepath.Join(filepath.Dir(filename), "..", "..", "examples", "xtea-lowcode"))
	workspaceRoot := filepath.Join(t.TempDir(), "xtea-lowcode")
	if err := os.CopyFS(workspaceRoot, os.DirFS(exampleRoot)); err != nil {
		t.Fatalf("copy the shipped example: %v", err)
	}
	persistDir := filepath.Join(workspaceRoot, "databases", "sales-core", "persistence")

	// The mappings are the shipped declarations, read the way the CLI reads them.
	// #8247 added the customer mapping; this test saves a parent and its lines
	// through the order and order_line mappings, which remain the ones the
	// save-unit flow exercises.
	mappings, err := readDeclarations(persistDir)
	if err != nil {
		t.Fatalf("read the shipped declarations: %v", err)
	}
	if len(mappings) != 4 {
		t.Fatalf("the example declares %d mapping(s), want order, order_line, customer and payment", len(mappings))
	}
	byID := map[string]int{}
	for i, m := range mappings {
		byID[string(m.ID)] = i
	}
	orderIdx, ok := byID["sales_core.order"]
	if !ok {
		t.Fatalf("the shipped declarations do not include sales_core.order: %v", byID)
	}
	lineIdx, ok := byID["sales_core.order_line"]
	if !ok {
		t.Fatalf("the shipped declarations do not include sales_core.order_line: %v", byID)
	}

	// The semantic world mirrors examples/xtea-lowcode/semantic/sales/order.tei:
	// the parent carries the relation, the child carries the pairing key.
	world := &testSemanticWorld{semantics: []semantic.Namespace{{
		Data: []semantic.Data{{
			ID: "sales.order",
			Attributes: []semantic.Attribute{
				{ID: "sales.order.order_id", TypeRef: "std.identifier", Required: true},
				{ID: "sales.order.status", TypeRef: "std.code", Required: true},
				{ID: "sales.order.order_date", TypeRef: "std.date", Required: true},
			},
			Relations: []semantic.Relation{{
				ID:          "sales.order.lines",
				Target:      "sales.order_line",
				Cardinality: semantic.CardinalityMany,
				Keys: []semantic.RelationKey{{
					SourceAttribute: "sales.order.order_id",
					TargetAttribute: "sales.order_line.order_id",
				}},
				OnDelete: "cascade",
			}},
		}, {
			ID: "sales.order_line",
			Attributes: []semantic.Attribute{
				{ID: "sales.order_line.order_line_id", TypeRef: "std.identifier", Required: true},
				{ID: "sales.order_line.order_id", TypeRef: "std.identifier", Required: true},
				{ID: "sales.order_line.quantity", TypeRef: "std.decimal", Required: true},
				{ID: "sales.order_line.amount", TypeRef: "std.money"},
			},
		}},
	}}}

	// The tables are the ones TEI's DDL creates from the shipped mappings.
	binary := buildCLIForLifecycle(t)
	run := func(t *testing.T, args ...string) (int, string) {
		t.Helper()
		command := exec.Command(binary, args...)
		command.Env = os.Environ()
		var stdout, stderr strings.Builder
		command.Stdout, command.Stderr = &stdout, &stderr
		runErr := command.Run()
		code := 0
		if runErr != nil {
			exit, isExit := runErr.(*exec.ExitError)
			if !isExit {
				t.Fatalf("run %v: %v", args, runErr)
			}
			code = exit.ExitCode()
		}
		return code, stdout.String() + stderr.String()
	}
	code, out := run(t, "desired-schema", "-workspace", workspaceRoot,
		"-database", "sales_core", "-provider", "postgres", "-format", "sql")
	if code != 0 {
		t.Fatalf("desired-schema failed: code=%d out=%s", code, out)
	}
	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	for _, table := range []string{"public.xtea_notes", "public.xtea_payments", "public.xtea_customers", "public.xtea_order_lines", "public.xtea_orders"} {
		exec("drop table if exists " + table)
	}
	t.Cleanup(func() {
		for _, table := range []string{"public.xtea_notes", "public.xtea_payments", "public.xtea_customers", "public.xtea_order_lines", "public.xtea_orders"} {
			_, _ = db.ExecContext(context.Background(), "drop table if exists "+table)
		}
	})
	for _, statement := range strings.Split(out, ";\n") {
		statement = strings.TrimSpace(statement)
		if statement == "" {
			continue
		}
		exec(statement + ";")
	}

	store, err := saveunit.NewPostgresStore(db, world, []saveunit.PostgresStoreMapping{
		{
			Mapping: mappings[orderIdx],
			Key:     []saveunit.KeyPart{{Label: "order", Attribute: "sales.order.order_id"}},
		},
		{
			Mapping: mappings[lineIdx],
			Key: []saveunit.KeyPart{
				{Label: "order", Attribute: "sales.order_line.order_id"},
				{Label: "line", Attribute: "sales.order_line.order_line_id"},
			},
		},
	})
	if err != nil {
		t.Fatalf("build store from the shipped mappings: %v", err)
	}

	saver := saveunit.NewSaver(
		saveunit.WithStore(store),
		saveunit.WithUnitOfWork(store.UnitOfWork()),
	)
	ptr := func(v string) saveunit.FieldChange {
		value := v
		return saveunit.FieldChange{Value: &value}
	}

	// One unit saves the parent and its lines. The child rows' parent link comes
	// from the relation key the shipped semantic states.
	unit := &saveunit.SaveUnit{
		Application: "order_entry",
		Pattern:     "order_entry.order_edit",
		World:       world,
		Changes: []saveunit.EntityChange{{
			Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: salesOrderKey("9005"),
			Fields: saveunit.PatchSet{
				"sales.order.status":     ptr("open"),
				"sales.order.order_date": ptr("2026-12-09"),
			},
			Relations: []saveunit.RelationChange{{
				Relation: "sales.order.lines", Target: "sales.order_line",
				Kind: saveunit.ChangeKindCreate, Key: orderLineKey("9005", "9101"),
				Children: []saveunit.EntityChange{
					{
						Data: "sales.order_line", Kind: saveunit.ChangeKindCreate, Key: orderLineKey("9005", "9101"),
						Fields: saveunit.PatchSet{
							"sales.order_line.order_line_id": ptr("9101"),
							"sales.order_line.quantity":      ptr("2"),
							"sales.order_line.amount":        ptr("400"),
						},
					},
					{
						Data: "sales.order_line", Kind: saveunit.ChangeKindCreate, Key: orderLineKey("9005", "9102"),
						Fields: saveunit.PatchSet{
							"sales.order_line.order_line_id": ptr("9102"),
							"sales.order_line.quantity":      ptr("1"),
							"sales.order_line.amount":        ptr("200"),
						},
					},
				},
			}},
		}},
	}
	result, err := saver.Save(ctx, unit)
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if !result.Committed {
		t.Fatal("the save reported success but was not committed")
	}

	// Independent read: the parent and both lines are in the tables the shipped
	// mapping named, with the parent link the relation key carried.
	var lines int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.xtea_order_lines where order_id = 9005`).Scan(&lines); err != nil {
		t.Fatalf("count lines: %v", err)
	}
	if lines != 2 {
		t.Fatalf("the saved parent has %d line(s), want 2", lines)
	}

	// One transaction: a unit whose child is refused (the line id already
	// exists) rolls the parent of the SAME unit back. Order 9006 must not exist
	// even though its own insert succeeded before the child failed.
	second := &saveunit.SaveUnit{
		Application: "order_entry",
		Pattern:     "order_entry.order_edit",
		World:       world,
		Changes: []saveunit.EntityChange{{
			Data: "sales.order", Kind: saveunit.ChangeKindCreate, Key: salesOrderKey("9006"),
			Fields: saveunit.PatchSet{
				"sales.order.status":     ptr("open"),
				"sales.order.order_date": ptr("2026-12-09"),
			},
			Relations: []saveunit.RelationChange{{
				Relation: "sales.order.lines", Target: "sales.order_line",
				Kind: saveunit.ChangeKindCreate, Key: orderLineKey("9006", "9101"),
				Children: []saveunit.EntityChange{{
					Data: "sales.order_line", Kind: saveunit.ChangeKindCreate, Key: orderLineKey("9006", "9101"),
					Fields: saveunit.PatchSet{
						"sales.order_line.order_line_id": ptr("9101"),
						"sales.order_line.quantity":      ptr("1"),
					},
				}},
			}},
		}},
	}
	if _, err := saver.Save(ctx, second); err == nil {
		t.Fatal("the duplicate line id was accepted")
	}
	var orders int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.xtea_orders where order_id = 9006`).Scan(&orders); err != nil {
		t.Fatalf("count the rolled back order: %v", err)
	}
	if orders != 0 {
		t.Fatalf("the rolled back unit left the parent behind; the save is not one transaction")
	}
	var rolledLines int
	if err := db.QueryRowContext(ctx,
		`select count(*) from public.xtea_order_lines where order_line_id = 9101 and order_id = 9006`).Scan(&rolledLines); err != nil {
		t.Fatalf("count the rolled back line: %v", err)
	}
	if rolledLines != 0 {
		t.Fatalf("the rolled back unit left its line behind")
	}
}

// testSemanticWorld is the saveunit.SemanticWorld a semantic.Namespace list
// satisfies.
type testSemanticWorld struct {
	semantics []semantic.Namespace
}

func (w *testSemanticWorld) Semantics() []semantic.Namespace { return w.semantics }

func salesOrderKey(order string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.order.order_id", Value: order})
}

func orderLineKey(order, line string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "sales.order_line.order_id", Value: order}, saveunit.KeyValue{Attribute: "sales.order_line.order_line_id", Value: line})
}
