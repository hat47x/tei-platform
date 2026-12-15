package postgres_test

import (
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/schemadiff"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/validation"
)

// The warning and the database have to agree (#8288): the generated DDL of each
// declaration is applied, and hand-written INSERTs show what it refuses. The
// expected verdicts are written here, not derived from the validator.
func TestKeyGuaranteeDiagnosticsMatchWhatTheGeneratedDDLRefuses(t *testing.T) {
	db := throwawayDatabase(t)
	const (
		orderNo = core.CanonicalID("sales.line.order_no")
		lineNo  = core.CanonicalID("sales.line.line_no")
		active  = core.CanonicalID("sales.line.active")
		parent  = core.CanonicalID("sales.order.id")
	)
	predicate := &persistence.ProviderExpressionMapping{Provider: "postgres", Dialect: "postgresql", Source: "active = 1"}
	expression := &persistence.ProviderExpressionMapping{Provider: "postgres", Dialect: "postgresql", Source: "(active + 0)"}
	both := []core.CanonicalID{orderNo, lineNo}
	bothKeys := []persistence.IndexKeyMapping{{Attribute: orderNo}, {Attribute: lineNo}}
	index := func(i persistence.IndexMapping) func(*persistence.Mapping) {
		i.Unique = true
		return func(m *persistence.Mapping) {
			i.Name = "ix_" + m.Table[len("public."):]
			m.Indexes = []persistence.IndexMapping{i}
		}
	}
	unique := func(attributes ...core.CanonicalID) func(*persistence.Mapping) {
		return func(m *persistence.Mapping) {
			m.UniqueConstraints = []persistence.UniqueConstraintMapping{{Name: "uq_" + m.Table[len("public."):], Attributes: attributes}}
		}
	}

	for _, tc := range []struct {
		name    string
		declare func(*persistence.Mapping)
		// relation stores order_no as the parent key and states line_no unique
		// within it; otherwise (order_no, line_no) is a candidate key.
		relation bool
		optional bool // line_no
		// values of line_no for the two rows of parent A that differ in active
		line           string
		duplicateTaken bool
		warnings       int
	}{
		{name: "unique", declare: unique(both...), line: "1"},
		{name: "primary", declare: func(m *persistence.Mapping) { m.PrimaryKey = both }, line: "1"},
		{name: "keys_index", declare: index(persistence.IndexMapping{Keys: bothKeys}), line: "1"},
		{name: "partial", declare: index(persistence.IndexMapping{Attributes: both, Predicate: predicate}), line: "1", duplicateTaken: true, warnings: 1},
		{name: "expression", declare: index(persistence.IndexMapping{Keys: append(bothKeys[:2:2], persistence.IndexKeyMapping{Expression: expression})}), line: "1", duplicateTaken: true, warnings: 1},
		{name: "nullable_unique", declare: unique(both...), optional: true, line: "NULL", duplicateTaken: true, warnings: 1},
		{name: "not_distinct", declare: index(persistence.IndexMapping{Attributes: both, UniqueNullTreatment: "not-distinct"}), optional: true, line: "NULL", warnings: 1},
		{name: "scoped_unique", declare: unique(parent, lineNo), relation: true, line: "1"},
		{name: "scoped_keys_index", declare: index(persistence.IndexMapping{Keys: []persistence.IndexKeyMapping{{Attribute: parent}, {Attribute: lineNo}}}), relation: true, line: "1"},
		{name: "scoped_partial", declare: index(persistence.IndexMapping{Attributes: []core.CanonicalID{parent, lineNo}, Predicate: predicate}), relation: true, line: "1", duplicateTaken: true, warnings: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			column := func(attribute core.CanonicalID, name string) persistence.ColumnMapping {
				return persistence.ColumnMapping{Attribute: attribute, Column: name, Storage: persistence.StorageInt64, Nullability: persistence.Required}
			}
			mapping := persistence.Mapping{
				ID: "sales_core.line", Database: "sales_core", SemanticData: "sales.line", Table: "public." + tc.name,
				Columns: []persistence.ColumnMapping{column(lineNo, "line_no"), column(active, "active")},
			}
			if tc.optional {
				mapping.Columns[0].Nullability = persistence.Optional
			}
			data := semantic.Data{ID: "sales.line", Attributes: []semantic.Attribute{{ID: orderNo}, {ID: lineNo}, {ID: active}}}
			namespace := semantic.Namespace{ID: "sales"}
			order := semantic.Data{ID: "sales.order", Attributes: []semantic.Attribute{{ID: parent}}}
			if tc.relation {
				mapping.RelationStorage = []persistence.RelationStorageMapping{{
					Relation: "sales.order.lines",
					Components: []persistence.RelationStorageComponentMapping{{
						SourceAttribute: parent, Column: "order_no", Storage: persistence.StorageInt64, Nullability: persistence.Required,
					}},
				}}
				order.Relations = []semantic.Relation{{ID: "sales.order.lines", Target: "sales.line", Cardinality: semantic.CardinalityMany}}
				namespace.Validations = []semantic.Validation{{
					ID: "sales.order.lines.unique", Kind: semantic.ValidationRelationUnique,
					Relation: "sales.order.lines", Attribute: lineNo,
				}}
			} else {
				mapping.Columns = append(mapping.Columns, column(orderNo, "order_no"))
				data.CandidateKeys = []semantic.CandidateKey{{ID: "sales.line.key", Attributes: both}}
			}
			tc.declare(&mapping)
			namespace.Data = []semantic.Data{order, data}
			world := ir.World{Semantics: []semantic.Namespace{namespace}, Persistence: []persistence.Mapping{mapping}}

			got := len(validation.ValidateCandidateKeyUniquenessCorrespondence(world)) +
				len(validation.ValidateRulePhysicalEnforcement(world))
			if got != tc.warnings {
				t.Fatalf("warnings=%d, want %d", got, tc.warnings)
			}

			desired, err := persistence.RealizeDesired(world.Persistence, "sales_core", postgres.RealizationPolicy{})
			if err != nil {
				t.Fatalf("realize: %v", err)
			}
			diff, err := schemadiff.Compare(desired, physical.SchemaSnapshot{Database: desired.Database})
			if err != nil {
				t.Fatalf("compare: %v", err)
			}
			statements, err := postgres.RenderMigrationSQL(diff)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			for _, statement := range statements {
				if _, err := db.Exec(statement); err != nil {
					t.Fatalf("apply %s: %v", statement, err)
				}
			}

			insert := func(order, line, active string) error {
				_, err := db.Exec(`INSERT INTO public.` + tc.name + ` (order_no, line_no, active) VALUES (` + order + `, ` + line + `, ` + active + `)`)
				return err
			}
			if err := insert("1", tc.line, "1"); err != nil {
				t.Fatalf("first row: %v", err)
			}
			if err := insert("2", tc.line, "1"); err != nil && tc.line != "NULL" {
				t.Fatalf("the same line under another order was refused: %v", err)
			}
			if err := insert("1", tc.line, "0"); (err == nil) != tc.duplicateTaken {
				t.Fatalf("duplicate accepted=%v (%v), want %v", err == nil, err, tc.duplicateTaken)
			}
		})
	}
}
