package artifact

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
)

// The artifact snapshot is the realization of the declaration, not a second
// builder that happens to agree with it. This states the shape (columns,
// ordinals, nullability, primary key, index method and keys, unique constraints,
// foreign key) as equal to the one persistence.RealizeDesired returns, so a
// second builder cannot come back without this failing.
func TestTableDefinitionSnapshotIsTheRealization(t *testing.T) {
	customer := persistence.Mapping{
		ID: "sales_core.customer", Database: "sales_core", SemanticData: "sales.customer",
		Table: "public.customers",
		Columns: []persistence.ColumnMapping{
			{Attribute: "sales.customer.customer_id", Column: "customer_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
		},
	}
	mapping := ddlCheckMapping()
	mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{
		Attribute: "sales.order.customer_id", Column: "customer_id", Storage: persistence.StorageInt64, Nullability: persistence.Required,
	})
	mapping.Indexes = []persistence.IndexMapping{{
		Name: "orders_status_idx", Attributes: []core.CanonicalID{"sales.order.status"}, Unique: true,
	}}
	// An unnamed unique constraint: its name is whatever the provider's naming
	// policy derives, so the test compares the two builders rather than a name
	// it would have to restate.
	mapping.UniqueConstraints = []persistence.UniqueConstraintMapping{{
		Attributes: []core.CanonicalID{"sales.order.status"},
	}}
	mapping.ForeignKeys = []persistence.ForeignKeyMapping{{
		Name:                 "orders_customer_fk",
		Attributes:           []core.CanonicalID{"sales.order.customer_id"},
		ReferencedMapping:    "sales_core.customer",
		ReferencedAttributes: []core.CanonicalID{"sales.customer.customer_id"},
	}}
	resolve := func(id core.CanonicalID) (persistence.Mapping, bool) {
		if id == customer.ID {
			return customer, true
		}
		return persistence.Mapping{}, false
	}

	artifactSnapshot, err := TableDefinitionSnapshotWith(mapping, resolve, postgresPolicy(t))
	if err != nil {
		t.Fatalf("build the artifact snapshot: %v", err)
	}
	if len(artifactSnapshot.Tables) != 1 {
		t.Fatalf("the artifact snapshot holds %d table(s), want 1", len(artifactSnapshot.Tables))
	}

	realized, err := persistence.RealizeDesired([]persistence.Mapping{mapping, customer}, string(mapping.Database), postgresPolicy(t))
	if err != nil {
		t.Fatalf("realize the same mappings: %v", err)
	}
	var realizedTable *physical.Table
	for i := range realized.Tables {
		if realized.Tables[i].Name == "orders" {
			realizedTable = &realized.Tables[i]
		}
	}
	if realizedTable == nil {
		t.Fatalf("the realization holds no table orders: %+v", realized.Tables)
	}
	if !reflect.DeepEqual(artifactSnapshot.Tables[0], *realizedTable) {
		t.Fatalf("the artifact snapshot is not the realization:\nartifact=%#v\nrealized=%#v",
			artifactSnapshot.Tables[0], *realizedTable)
	}
}

// The provider decides the namespace a table lands in, and PostgreSQL's rule is
// identity: a table named without a schema stays without one. The snapshot states
// that answer instead of inventing a schema, so an unqualified mapping is not
// silently promoted to public.
func TestTableDefinitionSnapshotKeepsTheProvidersNamespaceAnswer(t *testing.T) {
	mapping := ddlCheckMapping()
	mapping.Table = "orders"
	snapshot, err := TableDefinitionSnapshot(mapping, postgresPolicy(t))
	if err != nil {
		t.Fatalf("build the snapshot: %v", err)
	}
	table := snapshot.Tables[0]
	if table.Name != "orders" {
		t.Fatalf("table name lost: %+v", table)
	}
	if table.Schema != "" {
		t.Fatalf("an unqualified table gained a schema the provider did not decide: %q", table.Schema)
	}
}

// Comparing a declaration with a snapshot built from the same declaration and
// the same resolved mappings reports no change: the foreign key is compared by
// the table and columns it resolves to, on both sides.
func TestCompareTableDefinitionWithResolvedForeignKeysIsSilent(t *testing.T) {
	customer := persistence.Mapping{
		ID: "sales_core.customer", Database: "sales_core", SemanticData: "sales.customer",
		Table: "public.customers",
		Columns: []persistence.ColumnMapping{
			{Attribute: "sales.customer.customer_id", Column: "customer_id", Storage: persistence.StorageInt64, Nullability: persistence.Required},
		},
	}
	mapping := ddlCheckMapping()
	mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{
		Attribute: "sales.order.customer_id", Column: "customer_id", Storage: persistence.StorageInt64, Nullability: persistence.Required,
	})
	mapping.ForeignKeys = []persistence.ForeignKeyMapping{{
		Name:                 "orders_customer_fk",
		Attributes:           []core.CanonicalID{"sales.order.customer_id"},
		ReferencedMapping:    "sales_core.customer",
		ReferencedAttributes: []core.CanonicalID{"sales.customer.customer_id"},
	}}
	resolve := func(id core.CanonicalID) (persistence.Mapping, bool) {
		if id == customer.ID {
			return customer, true
		}
		return persistence.Mapping{}, false
	}
	target, err := TableDefinitionSnapshotWith(mapping, resolve, postgresPolicy(t))
	if err != nil {
		t.Fatalf("build the target snapshot: %v", err)
	}
	diff, err := CompareTableDefinitionWith(mapping, target, resolve, postgresPolicy(t))
	if err != nil {
		t.Fatalf("compare: %v", err)
	}
	if len(diff.Changes) != 0 {
		t.Fatalf("the same declaration and resolution produced a diff: %+v", diff.Changes)
	}
}

// A caller that holds one mapping cannot know the referenced mapping's table
// name. The snapshot states the reference as the declaration states it — the
// referenced mapping's identifier is the table and its attributes name the
// columns — and does not pretend to have resolved it.
func TestUnresolvedForeignKeyCarriesTheDeclaredReference(t *testing.T) {
	mapping := ddlCheckMapping()
	mapping.Columns = append(mapping.Columns, persistence.ColumnMapping{
		Attribute: "sales.order.customer_id", Column: "customer_id", Storage: persistence.StorageInt64, Nullability: persistence.Required,
	})
	mapping.ForeignKeys = []persistence.ForeignKeyMapping{{
		Name:                 "orders_customer_fk",
		Attributes:           []core.CanonicalID{"sales.order.customer_id"},
		ReferencedMapping:    "sales_core.customer",
		ReferencedAttributes: []core.CanonicalID{"sales.customer.customer_id"},
	}}
	snapshot, err := TableDefinitionSnapshot(mapping, postgresPolicy(t))
	if err != nil {
		t.Fatalf("build the snapshot: %v", err)
	}
	foreignKey := snapshot.Tables[0].ForeignKeys[0]
	if foreignKey.ReferencedSchema != "sales_core" || foreignKey.ReferencedTable != "customer" {
		t.Fatalf("the declared reference was not carried: %+v", foreignKey)
	}
	if len(foreignKey.ReferencedColumns) != 1 || foreignKey.ReferencedColumns[0] != "sales.customer.customer_id" {
		t.Fatalf("the declared referenced attribute was not carried as its column: %+v", foreignKey)
	}
}

// The one place that turns a mapping into a physical table is the persistence
// realization (#7154 acceptance 7). This package may shape inputs and compare
// snapshots, but it must not assemble a table of its own — that is how the two
// builders came to exist in the first place.
func TestArtifactAssemblesNoPhysicalTable(t *testing.T) {
	dir := packageDir(t)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read the package directory: %v", err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		source, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if assemblesAPhysicalTable(string(source)) {
			t.Fatalf("%s assembles a physical.Table; the table must come from persistence.RealizeDesired", name)
		}
	}
}

// assemblesAPhysicalTable reports a composite literal of physical.Table that
// builds a table. A slice literal that holds an element realizing the table
// (`[]physical.Table{table}`) is not assembly: it places a value the realization
// returned, so it is allowed.
func assemblesAPhysicalTable(source string) bool {
	const marker = "physical.Table{"
	for offset := 0; ; {
		at := strings.Index(source[offset:], marker)
		if at < 0 {
			return false
		}
		at += offset
		before := ""
		if at > 0 {
			before = source[:at]
			before = before[len(before)-1:]
		}
		if before != "]" {
			return true
		}
		offset = at + len(marker)
	}
}

// packageDir returns the directory this test's package sources live in.
func packageDir(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	// The test runs in the package directory; parse one known file to confirm
	// the directory really holds this package before scanning it.
	parsed, err := parser.ParseFile(token.NewFileSet(), filepath.Join(wd, "ddlcheck.go"), nil, 0)
	if err != nil {
		t.Fatalf("parse ddlcheck.go in %s: %v", wd, err)
	}
	if parsed.Name.Name != "artifact" {
		t.Fatalf("the scanned directory holds package %q, not artifact", parsed.Name.Name)
	}
	return wd
}
