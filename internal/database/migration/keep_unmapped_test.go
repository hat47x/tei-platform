package migration

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"tei/internal/database/physical"
	"tei/internal/database/schemadiff"
)

func TestKeepUnmappedColumnsKeepsWhatIsOnThem(t *testing.T) {
	column := func(name string) physical.Column {
		return physical.Column{Name: name, PhysicalType: "pg_catalog.text", Nullable: true}
	}
	index := func(name, key string, included ...string) physical.Index {
		return physical.Index{Name: name, Keys: []physical.IndexKey{physical.ColumnIndexKey(key)}, IncludedColumns: included}
	}
	table := physical.Table{Schema: "public", Name: "t", Columns: []physical.Column{column("code")}}
	actual := table
	actual.Columns = []physical.Column{column("code"), column("Legacy")}
	actual.UniqueConstraints = []physical.UniqueConstraint{{Name: "u_legacy", Columns: []string{"code", "Legacy"}}, {Name: "u_code", Columns: []string{"code"}}}
	actual.ForeignKeys = []physical.ForeignKey{
		{Name: "f_legacy", Columns: []string{"Legacy"}, ReferencedSchema: "public", ReferencedTable: "r", ReferencedColumns: []string{"id"}},
		{Name: "f_code", Columns: []string{"code"}, ReferencedSchema: "public", ReferencedTable: "r", ReferencedColumns: []string{"id"}},
	}
	actual.Indexes = []physical.Index{index("i_legacy", "Legacy"), index("i_included", "code", "Legacy"), index("i_code", "code"), index("i_replaced", "Legacy")}
	// An index may be declared with the name a kept foreign key has.
	actual.ForeignKeys = append(actual.ForeignKeys, physical.ForeignKey{Name: "shared", Columns: []string{"Legacy"}, ReferencedSchema: "public", ReferencedTable: "s", ReferencedColumns: []string{"id"}})
	expression := index("i_expression", "")
	expression.Keys[0].Expression = &physical.ProviderExpression{Provider: "postgres", Source: "lower(code)"}
	partial := index("i_partial", "code")
	partial.Predicate = &physical.ProviderExpression{Provider: "postgres", Source: "code IS NOT NULL"}
	actual.Indexes = append(actual.Indexes, expression, partial)
	table.Indexes = []physical.Index{index("i_replaced", "code"), index("shared", "code")}

	observed := physical.SchemaSnapshot{Tables: []physical.Table{actual}}
	diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{table}}, observed)
	if err != nil {
		t.Fatal(err)
	}
	diff, kept, err := KeepUnmapped(diff, observed)
	if err != nil {
		t.Fatal(err)
	}
	wantKept := []string{"public.t.Legacy", "unique constraint u_legacy on public.t", "foreign key f_legacy on public.t", "foreign key shared on public.t", "index i_expression on public.t (which columns its expression or predicate reads was not observed)", "index i_included on public.t", "index i_legacy on public.t", "index i_partial on public.t (which columns its expression or predicate reads was not observed)"}
	if !reflect.DeepEqual(kept, wantKept) {
		t.Errorf("kept=%q\nwant %q", kept, wantKept)
	}
	var planned []string
	for _, change := range diff.Changes {
		_, name, _ := constraintOrIndex(change)
		planned = append(planned, string(change.Kind)+" "+name)
	}
	wantPlanned := []string{"drop-unique-constraint u_code", "drop-foreign-key f_code", "drop-index i_code", "drop-index i_replaced", "add-index i_replaced", "add-index shared"}
	if !reflect.DeepEqual(planned, wantPlanned) {
		t.Errorf("planned=%q\nwant %q", planned, wantPlanned)
	}
}

func TestKeepUnmappedColumnsPlansAnExpressionIndexOfAFullyMappedTable(t *testing.T) {
	index := physical.Index{Name: "i", Keys: []physical.IndexKey{{Expression: &physical.ProviderExpression{Provider: "postgres", Source: "lower(code)"}}}}
	diff, kept, err := KeepUnmapped(schemadiff.Diff{Changes: []schemadiff.Change{{Kind: schemadiff.DropIndex, Table: "public.t", Index: &index}}}, physical.SchemaSnapshot{})
	if err != nil {
		t.Fatal(err)
	}
	if len(kept) != 0 || len(diff.Changes) != 1 {
		t.Fatalf("kept=%q changes=%+v", kept, diff.Changes)
	}
}

func TestKeepUnmappedKeepsTablesAndViews(t *testing.T) {
	mapped := physical.Table{Schema: "public", Name: "orders", Columns: []physical.Column{{Name: "id", PhysicalType: "pg_catalog.int8"}}}
	audit, view := mapped, mapped
	audit.Name = "legacy_audit"
	view.Name, view.Kind = "legacy_view", physical.TableKindView
	declared := mapped
	declared.Columns = append([]physical.Column{{Name: "note", PhysicalType: "pg_catalog.text", Nullable: true}}, mapped.Columns...)
	parent := physical.Table{Schema: "public", Name: "parents", Columns: mapped.Columns}
	observedParent := parent
	observedParent.Columns = append([]physical.Column{{Name: "legacy", PhysicalType: "pg_catalog.int8", Nullable: true}}, mapped.Columns...)

	mapped.ForeignKeys = []physical.ForeignKey{
		{Name: "f_audit", Columns: []string{"id"}, ReferencedSchema: "public", ReferencedTable: "legacy_audit", ReferencedColumns: []string{"id"}},
		{Name: "f_no_schema", Columns: []string{"id"}, ReferencedTable: "legacy_audit", ReferencedColumns: []string{"id"}},
		{Name: "f_column", Columns: []string{"id"}, ReferencedSchema: "public", ReferencedTable: "parents", ReferencedColumns: []string{"legacy"}},
		{Name: "f_self", Columns: []string{"id"}, ReferencedSchema: "public", ReferencedTable: "orders", ReferencedColumns: []string{"id"}},
	}
	observed := physical.SchemaSnapshot{Tables: []physical.Table{mapped, audit, view, observedParent}}
	diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{declared, parent}}, observed)
	if err != nil {
		t.Fatal(err)
	}
	diff, kept, err := KeepUnmapped(diff, observed)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"public.legacy_audit", "public.legacy_view", "foreign key f_no_schema on public.orders", "foreign key f_audit on public.orders", "foreign key f_column on public.orders", "public.parents.legacy"}; !reflect.DeepEqual(kept, want) {
		t.Errorf("kept=%q want %q", kept, want)
	}
	// The foreign key between mapped tables is one the mapping could state.
	if len(diff.Changes) != 2 || diff.Changes[0].Kind != schemadiff.AddColumn || diff.Changes[1].Kind != schemadiff.DropForeignKey || diff.Changes[1].ForeignKey.Name != "f_self" {
		t.Errorf("only the mapped table's changes belong in the plan: %+v", diff.Changes)
	}
}

func TestKeepUnmappedKeepsTheUniqueKeyAKeptForeignKeyReferences(t *testing.T) {
	column := func(name string) physical.Column { return physical.Column{Name: name, PhysicalType: "TEXT"} }
	index := func(name string, unique bool, keys ...string) physical.Index {
		out := physical.Index{Name: name, Unique: unique}
		for _, name := range keys {
			out.Keys = append(out.Keys, physical.ColumnIndexKey(name))
		}
		return out
	}
	references := func(from string, columns ...string) physical.ForeignKey {
		return physical.ForeignKey{Name: "f_" + from, Columns: []string{from}, ReferencedTable: "o", ReferencedColumns: columns}
	}
	mapped := physical.Table{Schema: "main", Name: "o", Columns: []physical.Column{column("a"), column("b"), column("c"), column("d")}}
	actual := mapped
	actual.Columns = append([]physical.Column{column("legacy")}, mapped.Columns...)
	actual.Indexes = []physical.Index{index("i_plain", false, "a"), index("u_a", true, "A"), index("u_bc", true, "b", "c"), index("u_c", true, "c"), index("u_unreferenced", true, "b")}
	actual.UniqueConstraints = []physical.UniqueConstraint{{Name: "q_d", Columns: []string{"d"}}}
	actual.ForeignKeys = []physical.ForeignKey{references("legacy", "c")}
	audit := physical.Table{Schema: "main", Name: "audit", Columns: []physical.Column{column("x"), column("y"), column("z")},
		ForeignKeys: []physical.ForeignKey{references("x", "a"), references("y", "c", "b"), references("z", "d")}}

	observed := physical.SchemaSnapshot{Tables: []physical.Table{actual, audit}}
	diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{mapped}}, observed)
	if err != nil {
		t.Fatal(err)
	}
	diff, kept, err := KeepUnmapped(diff, observed)
	if err != nil {
		t.Fatal(err)
	}
	const why = " on main.o (a foreign key that is kept references it)"
	for _, want := range []string{"index u_a" + why, "index u_bc" + why, "index u_c" + why, "unique constraint q_d" + why} {
		if !slices.Contains(kept, want) {
			t.Errorf("%q is not in kept=%q", want, kept)
		}
	}
	var planned []string
	for _, change := range diff.Changes {
		_, name, _ := constraintOrIndex(change)
		planned = append(planned, name)
	}
	if want := []string{"i_plain", "u_unreferenced"}; !reflect.DeepEqual(planned, want) {
		t.Errorf("planned=%q want %q", planned, want)
	}
}

// A foreign key the mapping states too is no difference, and still needs the key it references.
func TestKeepUnmappedKeepsTheUniqueKeyAMappedForeignKeyReferences(t *testing.T) {
	index := func(unique bool, column string) []physical.Index {
		return []physical.Index{{Name: "u", Unique: unique, Keys: []physical.IndexKey{physical.ColumnIndexKey(column)}}}
	}
	parent := physical.Table{Schema: "main", Name: "o", Columns: []physical.Column{{Name: "code", PhysicalType: "TEXT"}, {Name: "other", PhysicalType: "TEXT"}}}
	child := physical.Table{Schema: "main", Name: "c", Columns: []physical.Column{{Name: "x", PhysicalType: "TEXT"}},
		ForeignKeys: []physical.ForeignKey{{Name: "f", Columns: []string{"x"}, ReferencedSchema: "main", ReferencedTable: "o", ReferencedColumns: []string{"code"}}}}
	childWithoutKey := child
	childWithoutKey.ForeignKeys = nil
	for _, test := range []struct {
		name          string
		child         physical.Table
		indexes       []physical.Index
		kept, refused bool
	}{
		{"removed", child, nil, true, false},
		{"another column", child, index(true, "other"), false, true},
		{"not unique", child, index(false, "code"), false, true},
		{"removed with the foreign key", childWithoutKey, nil, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			before, after := parent, parent
			before.Indexes, after.Indexes = index(true, "code"), test.indexes
			observed := physical.SchemaSnapshot{Tables: []physical.Table{before, child}}
			diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{after, test.child}}, observed)
			if err != nil {
				t.Fatal(err)
			}
			_, kept, err := KeepUnmapped(diff, observed)
			if (err != nil) != test.refused || (len(kept) == 1) != test.kept {
				t.Fatalf("kept=%q err=%v", kept, err)
			}
		})
	}
}

// The mapping states neither the foreign key nor one of the columns it references, so both stay.
func TestKeepUnmappedRefusesToNarrowAUniqueKeyOnAnUnmappedColumn(t *testing.T) {
	column := func(name string) physical.Column { return physical.Column{Name: name, PhysicalType: "TEXT"} }
	index := func(columns ...string) []physical.Index {
		out := physical.Index{Name: "u", Unique: true}
		for _, name := range columns {
			out.Keys = append(out.Keys, physical.ColumnIndexKey(name))
		}
		return []physical.Index{out}
	}
	parent := physical.Table{Schema: "main", Name: "p", Columns: []physical.Column{column("a")}, Indexes: index("a")}
	child := physical.Table{Schema: "main", Name: "c", Columns: []physical.Column{column("x"), column("y")}}
	observedParent, observedChild := parent, child
	observedParent.Columns, observedParent.Indexes = []physical.Column{column("a"), column("b")}, index("a", "b")
	observedChild.ForeignKeys = []physical.ForeignKey{{Name: "f", Columns: []string{"x", "y"}, ReferencedSchema: "main", ReferencedTable: "p", ReferencedColumns: []string{"a", "b"}}}
	observed := physical.SchemaSnapshot{Tables: []physical.Table{observedParent, observedChild}}
	diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{parent, child}}, observed)
	if err != nil {
		t.Fatal(err)
	}
	if _, kept, err := KeepUnmapped(diff, observed); err == nil || !strings.Contains(err.Error(), "index u on main.p") {
		t.Fatalf("kept=%q err=%v", kept, err)
	}
}

func TestKeepUnmappedRefusesToReplaceAReferencedUniqueKey(t *testing.T) {
	index := func(unique bool, keys ...physical.IndexKey) []physical.Index {
		return []physical.Index{{Name: "u", Unique: unique, Keys: keys}}
	}
	code, other := physical.ColumnIndexKey("code"), physical.ColumnIndexKey("other")
	descending := code
	descending.Order = physical.IndexOrderDesc
	nocase, nocaseDescending := code, descending
	nocase.Collation, nocaseDescending.Collation = "NOCASE", "NOCASE"
	// u moves to another column and v takes the referenced one.
	moved := func(key physical.IndexKey) []physical.Index {
		return append(index(true, other), physical.Index{Name: "v", Unique: true, Keys: []physical.IndexKey{key}})
	}
	table := physical.Table{Schema: "main", Name: "o", Columns: []physical.Column{{Name: "code", PhysicalType: "TEXT"}, {Name: "other", PhysicalType: "TEXT"}}}
	observedTable := table
	observedTable.Indexes = index(true, code)
	observedNocase := table
	observedNocase.Indexes = index(true, nocase)
	audit := physical.Table{Schema: "main", Name: "audit", Columns: []physical.Column{{Name: "x", PhysicalType: "TEXT"}},
		ForeignKeys: []physical.ForeignKey{{Name: "f", Columns: []string{"x"}, ReferencedTable: "o", ReferencedColumns: []string{"code"}}}}

	for _, test := range []struct {
		name     string
		mapped   []physical.Index
		observed []physical.Table
		refused  bool
		unique   []physical.UniqueConstraint
	}{
		{"another column", index(true, other), []physical.Table{observedTable, audit}, true, nil},
		{"not unique", index(false, code), []physical.Table{observedTable, audit}, true, nil},
		{"more columns", index(true, code, other), []physical.Table{observedTable, audit}, true, nil},
		{"the same column in another order", index(true, descending), []physical.Table{observedTable, audit}, false, nil},
		{"nothing references it", index(true, other), []physical.Table{observedTable}, false, nil},
		{"another collation", index(true, nocaseDescending), []physical.Table{observedTable, audit}, true, nil},
		{"a second index in another collation", moved(nocase), []physical.Table{observedTable, audit}, true, nil},
		{"a second index in the column's collation", moved(code), []physical.Table{observedTable, audit}, false, nil},
		{"a second index in the replaced collation", moved(nocase), []physical.Table{observedNocase, audit}, false, nil},
		{"the replaced collation to the column's", moved(code), []physical.Table{observedNocase, audit}, false, nil},
		{"a unique constraint", index(true, other), []physical.Table{observedTable, audit}, false, []physical.UniqueConstraint{{Name: "c", Columns: []string{"code"}}}},
	} {
		t.Run(test.name, func(t *testing.T) {
			mapped := table
			mapped.Indexes, mapped.UniqueConstraints = test.mapped, test.unique
			observed := physical.SchemaSnapshot{Tables: test.observed}
			diff, err := schemadiff.Compare(physical.SchemaSnapshot{Tables: []physical.Table{mapped}}, observed)
			if err != nil {
				t.Fatal(err)
			}
			_, _, err = KeepUnmapped(diff, observed)
			if (err != nil) != test.refused || err != nil && !strings.Contains(err.Error(), "index u on main.o") {
				t.Fatalf("refused=%v err=%v", test.refused, err)
			}
		})
	}
}
