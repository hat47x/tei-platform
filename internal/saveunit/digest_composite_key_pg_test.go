package saveunit_test

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/detaildigest"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// worldForComposite is the SemanticWorld view the store reads its declared
// relation keys from.
type worldForComposite struct {
	namespaces []semantic.Namespace
}

func (w worldForComposite) Semantics() []semantic.Namespace { return w.namespaces }

// compositeKeyWorld is a header with a detail set whose identifier key has TWO
// attributes. The digest must order by BOTH, which is what the #8359 review
// addendum asks to fix independently: "全複合PKの順序".
func compositeKeyWorld() (worldForComposite, []saveunit.PostgresStoreMapping) {
	world := worldForComposite{namespaces: []semantic.Namespace{{
		ID: "comp",
		Data: []semantic.Data{
			{
				ID: "comp.order",
				Attributes: []semantic.Attribute{
					{ID: "comp.order.order_id", TypeRef: "std.identifier"},
				},
				Relations: []semantic.Relation{{
					ID:          "comp.order.lines",
					Target:      "comp.line",
					Cardinality: "many",
					Keys: []semantic.RelationKey{{
						SourceAttribute: "comp.order.order_id",
						TargetAttribute: "comp.line.order_id",
					}},
				}},
			},
			{
				ID: "comp.line",
				Attributes: []semantic.Attribute{
					{ID: "comp.line.tenant", TypeRef: "std.integer"},
					{ID: "comp.line.seq", TypeRef: "std.integer"},
					{ID: "comp.line.order_id", TypeRef: "std.identifier"},
					{ID: "comp.line.payload", TypeRef: "std.text"},
				},
			},
		},
	}}}
	mappings := []saveunit.PostgresStoreMapping{
		{
			Mapping: persistence.Mapping{
				ID: "comp.order", SemanticData: "comp.order", Table: "public.comp_orders",
				Columns:    []persistence.ColumnMapping{{Attribute: "comp.order.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required}},
				PrimaryKey: []core.CanonicalID{"comp.order.order_id"},
			},
			Key: []saveunit.KeyPart{{Label: "order_id", Attribute: "comp.order.order_id"}},
		},
		{
			Mapping: persistence.Mapping{
				ID: "comp.line", SemanticData: "comp.line", Table: "public.comp_lines",
				Columns: []persistence.ColumnMapping{
					{Attribute: "comp.line.tenant", Column: "tenant", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "comp.line.seq", Column: "seq", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "comp.line.order_id", Column: "order_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
					{Attribute: "comp.line.payload", Column: "payload", Storage: persistence.StorageText, Nullability: persistence.Optional},
				},
				PrimaryKey: []core.CanonicalID{"comp.line.tenant", "comp.line.seq"},
			},
			Key: []saveunit.KeyPart{
				{Label: "tenant", Attribute: "comp.line.tenant"},
				{Label: "seq", Attribute: "comp.line.seq"},
			},
		},
	}
	return world, mappings
}

// TestACompositeDetailKeyOrdersTheDigestByEveryKeyAttribute fixes that the row
// order is the declared identifier (both attributes), not the physical order,
// the insertion order, or the first key attribute alone.
func TestACompositeDetailKeyOrdersTheDigestByEveryKeyAttribute(t *testing.T) {
	dsn := os.Getenv("TEI_SAVEUNIT_PG_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_SAVEUNIT_PG_DSN unset")
	}
	if os.Getenv("TEI_SAVEUNIT_PG_CONFIRM_ISOLATED") != "tei_saveunit_e2e" {
		t.Fatal("refusing to create fixture tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	ctx := context.Background()
	var current string
	if err := db.QueryRowContext(ctx, "select current_database()").Scan(&current); err != nil || current != "tei_saveunit_e2e" {
		t.Fatalf("isolated database check failed: actual=%q err=%v", current, err)
	}
	for _, ddl := range []string{
		`drop table if exists public.comp_lines cascade`,
		`drop table if exists public.comp_orders cascade`,
		`create table public.comp_orders (order_id bigint primary key)`,
		`create table public.comp_lines (tenant bigint not null, seq bigint not null, order_id bigint not null, payload text, primary key (tenant, seq))`,
		`insert into public.comp_orders values (1)`,
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			t.Fatalf("fixture: %v", err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.comp_lines cascade`)
		_, _ = db.ExecContext(context.Background(), `drop table if exists public.comp_orders cascade`)
	})

	world, mappings := compositeKeyWorld()
	store, err := saveunit.NewPostgresStore(db, world, mappings)
	if err != nil {
		t.Fatalf("build the store: %v", err)
	}
	ref := saveunit.DetailSetRef{
		Relation:  "comp.order.lines",
		Target:    "comp.line",
		Parent:    "comp.order",
		ParentKey: compositeOrderKey("1"),
	}

	// The physical rows arrive in the order the statements were written, which is
	// NOT the identifier order (2,1) then (1,1) then (1,2).
	for _, insert := range []string{
		`insert into public.comp_lines values (2, 1, 1, 'c')`,
		`insert into public.comp_lines values (1, 1, 1, 'a')`,
		`insert into public.comp_lines values (1, 2, 1, 'b')`,
	} {
		if _, err := db.ExecContext(ctx, insert); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	got, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("read the digest: %v", err)
	}

	// The independent expectation is written here, from the declaration: both key
	// attributes decide the order, and each value is canonical text of its
	// declared storage type.
	columns := []detaildigest.Column{
		{Attribute: "comp.line.tenant", Storage: persistence.StorageInt64},
		{Attribute: "comp.line.seq", Storage: persistence.StorageInt64},
		{Attribute: "comp.line.order_id", Storage: persistence.StorageInt64},
		{Attribute: "comp.line.payload", Storage: persistence.StorageText},
	}
	text := func(value string) *string { return &value }
	want, err := detaildigest.Of(columns, []detaildigest.Row{
		{text("1"), text("1"), text("1"), text("a")},
		{text("1"), text("2"), text("1"), text("b")},
		{text("2"), text("1"), text("1"), text("c")},
	})
	if err != nil {
		t.Fatalf("build the expected digest: %v", err)
	}
	if got != want {
		t.Fatalf("digest = %s, want %s (the declared (tenant, seq) order)", got, want)
	}

	// Re-inserting in a different physical order keeps the value: the order is the
	// declaration's, not the table's storage order.
	if _, err := db.ExecContext(ctx, `delete from public.comp_lines`); err != nil {
		t.Fatalf("clear the set: %v", err)
	}
	for _, insert := range []string{
		`insert into public.comp_lines values (1, 2, 1, 'b')`,
		`insert into public.comp_lines values (2, 1, 1, 'c')`,
		`insert into public.comp_lines values (1, 1, 1, 'a')`,
	} {
		if _, err := db.ExecContext(ctx, insert); err != nil {
			t.Fatalf("insert: %v", err)
		}
	}
	again, err := store.ReadDetailDigest(ctx, ref)
	if err != nil {
		t.Fatalf("read the digest after re-insert: %v", err)
	}
	if again != got {
		t.Fatalf("a different physical order changed the digest: %s -> %s", got, again)
	}
}

func compositeOrderKey(id string) string {
	return saveunit.EncodeKey(saveunit.KeyValue{Attribute: "comp.order.order_id", Value: id})
}
