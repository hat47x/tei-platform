package schematosemantic

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/semantic"
	"tei/internal/typemapping"
)

// Provenance tracks the origin and derivation basis of a generated semantic
// model from a physical schema snapshot.
type Provenance struct {
	Source             string `json:"source"`                   // e.g. "postgres-introspection", "sqlite-introspection"
	CapturedAt         string `json:"capturedAt"`               // ISO8601 timestamp when schema was read
	SourceRevision     string `json:"sourceRevision,omitempty"` // DB version, migration version, or empty for live
	ContentFingerprint string `json:"contentFingerprint"`       // SHA256 of normalized schema snapshot
	ReasoningBasis     string `json:"reasoningBasis,omitempty"` // How structural candidates were derived
}

// Diagnostic records information that could not be determined or is ambiguous.
type Diagnostic struct {
	Code    string `json:"code"`    // e.g. "ambiguous-relation", "missing-business-key"
	Table   string `json:"table"`   // affected table, empty for global
	Column  string `json:"column"`  // affected column, empty for table-level
	Message string `json:"message"` // human-readable description
}

// SchemaDiffImpact describes the impact of a schema change on the semantic model.
type SchemaDiffImpact struct {
	AddedTables           []string `json:"addedTables,omitempty"`
	DroppedTables         []string `json:"droppedTables,omitempty"`
	AddedColumns          []string `json:"addedColumns,omitempty"`
	DroppedColumns        []string `json:"droppedColumns,omitempty"`
	AlteredColumns        []string `json:"alteredColumns,omitempty"`
	AddedRelations        []string `json:"addedRelations,omitempty"`
	DroppedRelations      []string `json:"droppedRelations,omitempty"`
	AffectedCandidateKeys []string `json:"affectedCandidateKeys,omitempty"`
}

// ProjectionResult contains the generated semantic model plus provenance and diagnostics.
type ProjectionResult struct {
	Namespace   semantic.Namespace `json:"namespace"`
	Provenance  Provenance         `json:"provenance"`
	Diagnostics []Diagnostic       `json:"diagnostics,omitempty"`
}

// Options control aspects of the schema-to-semantic projection.
type Options struct {
	// RequireOwnerAcceptance marks candidate keys derived from physical constraints
	// as needing explicit Owner acceptance rather than treating them as definitive.
	RequireOwnerAcceptance bool

	// GenerateRelationsFromFK creates semantic Relations for every foreign key.
	// When false, FKs are recorded but no Relations are emitted.
	GenerateRelationsFromFK bool

	// Source names where the observation came from, and it is carried into the
	// projection's provenance. A projection of a saved schema snapshot is not a
	// live introspection, and saying it was would be a false claim about the
	// moment the model describes. Empty means the default.
	Source string
}

// DefaultOptions returns the default projection options.
func DefaultOptions() Options {
	return Options{
		RequireOwnerAcceptance:  true,
		GenerateRelationsFromFK: true,
		Source:                  "live-introspection",
	}
}

// liveIntrospectionSource names the observation a projection of a database read
// through a provider makes. A projection of a saved snapshot names something
// else, because the two describe different moments.
const liveIntrospectionSource = "live-introspection"

// savedSnapshotSource names the observation a projection of a saved schema
// snapshot makes.
const savedSnapshotSource = "saved-schema-snapshot"

// SavedSnapshotSource is the provenance name for a projection of a saved
// schema snapshot. It is exported because the command that reads a saved
// snapshot chooses it, and a projection must not claim a live introspection it
// did not make.
const SavedSnapshotSource = savedSnapshotSource

// Project converts a physical schema snapshot into a TEI semantic model namespace.
// It does not mutate the input snapshot.
func Project(snapshot physical.SchemaSnapshot, opts Options) (ProjectionResult, error) {
	normalized := snapshot.Normalize()
	fp, err := fingerprintSchema(normalized)
	if err != nil {
		return ProjectionResult{}, fmt.Errorf("schema fingerprint: %w", err)
	}

	source := strings.TrimSpace(opts.Source)
	if source == "" {
		source = liveIntrospectionSource
	}
	provenance := Provenance{
		Source:             source,
		CapturedAt:         normalized.CapturedAt,
		ContentFingerprint: fp,
		ReasoningBasis:     "primary-key-and-unique-constraint-to-candidate-key",
	}

	ns := semantic.Namespace{
		ID: sanitizeNamespaceID(normalized.Database),
	}

	// A table whose derived candidate identity belongs to another observed table
	// cannot be projected: deriving it would make one table's candidate answer
	// for the other's columns. Those tables are refused individually, and every
	// other table keeps the candidate it had before (#8286 B1). Refusing the
	// whole observation would take unrelated tables' candidates away.
	unplaceable, diagnostics := unplaceableTables(normalized)

	for _, table := range normalized.Tables {
		if _, refused := unplaceable[table.QualifiedName()]; refused {
			continue
		}
		data, diags := projectTable(table, normalized, opts, unplaceable)
		ns.Data = append(ns.Data, data)
		diagnostics = append(diagnostics, diags...)
	}

	return ProjectionResult{
		Namespace:   ns,
		Provenance:  provenance,
		Diagnostics: diagnostics,
	}, nil
}

// Diagnostic codes the projection reports for a table or relation it cannot
// place. They are codes rather than prose because a caller testing "was this
// table projected?" needs one value to test.
const (
	// CandidateDataIDCollides is reported for a table whose derived Data identity
	// is also the derived Data identity of another observed table.
	CandidateDataIDCollides = "candidate-data-identity-collides"
	// CandidateAttributeIDCollides is reported for a table with a column whose
	// derived attribute identity is also derived for another observed column.
	CandidateAttributeIDCollides = "candidate-attribute-identity-collides"
	// RelationTargetNotProjected is reported for a foreign key whose target
	// table was itself refused by an identity collision. The relation is not
	// emitted: a relation to a candidate that does not exist would render as a
	// declaration the product refuses.
	RelationTargetNotProjected = "relation-target-was-not-projected"
)

// unplaceableTables names the tables Project must not derive a candidate for.
// Collect all owners before refusing any table: a table whose Data ID collides
// can also carry an attribute ID that collides with a third table. Every
// participant is refused, without changing the naming rule for other tables.
func unplaceableTables(snapshot physical.SchemaSnapshot) (map[string]string, []Diagnostic) {
	type attributeOwner struct {
		table  string
		column string
	}
	dataOwners := map[core.CanonicalID][]string{}
	attributeOwners := map[core.CanonicalID][]attributeOwner{}
	for _, table := range snapshot.Tables {
		name := table.QualifiedName()
		id := TableDataID(table)
		if !slices.Contains(dataOwners[id], name) {
			dataOwners[id] = append(dataOwners[id], name)
		}
		for _, column := range table.Columns {
			id := sanitizeAttributeID(name, column.Name)
			owner := attributeOwner{table: name, column: column.Name}
			if !slices.Contains(attributeOwners[id], owner) {
				attributeOwners[id] = append(attributeOwners[id], owner)
			}
		}
	}

	refused := map[string]string{}
	var diagnostics []Diagnostic
	for _, id := range slices.Sorted(maps.Keys(dataOwners)) {
		owners := dataOwners[id]
		if len(owners) < 2 {
			continue
		}
		slices.Sort(owners)
		names := make([]string, 0, len(owners))
		for _, name := range owners {
			names = append(names, fmt.Sprintf("%q", name))
		}
		message := fmt.Sprintf("candidate Data identity %q is derived for physical tables %s", id, strings.Join(names, ", "))
		for _, name := range owners {
			refused[name] = message
			diagnostics = append(diagnostics, Diagnostic{Code: CandidateDataIDCollides, Table: name, Message: message})
		}
	}
	for _, id := range slices.Sorted(maps.Keys(attributeOwners)) {
		owners := attributeOwners[id]
		if len(owners) < 2 {
			continue
		}
		slices.SortFunc(owners, func(a, b attributeOwner) int {
			if order := strings.Compare(a.table, b.table); order != 0 {
				return order
			}
			return strings.Compare(a.column, b.column)
		})
		names := make([]string, 0, len(owners))
		for _, owner := range owners {
			names = append(names, fmt.Sprintf("%q column %q", owner.table, owner.column))
		}
		message := fmt.Sprintf("candidate attribute identity %q is derived for physical columns %s", id, strings.Join(names, ", "))
		for _, owner := range owners {
			refused[owner.table] = message
			diagnostics = append(diagnostics, Diagnostic{
				Code:    CandidateAttributeIDCollides,
				Table:   owner.table,
				Column:  owner.column,
				Message: message,
			})
		}
	}
	return refused, diagnostics
}

func projectTable(table physical.Table, snapshot physical.SchemaSnapshot, opts Options, unplaceable map[string]string) (semantic.Data, []Diagnostic) {
	data := semantic.Data{
		ID:         sanitizeDataID(table.QualifiedName()),
		Symbol:     table.Name,
		Attributes: make([]semantic.Attribute, 0, len(table.Columns)),
		Relations:  make([]semantic.Relation, 0),
	}

	var diagnostics []Diagnostic

	// Project columns to attributes
	for _, col := range table.Columns {
		attr := semantic.Attribute{
			ID:       sanitizeAttributeID(table.QualifiedName(), col.Name),
			Symbol:   col.Name,
			TypeRef:  core.MustCanonicalID(mapPhysicalType(col.PhysicalType)),
			Required: !col.Nullable,
		}
		data.Attributes = append(data.Attributes, attr)
	}

	// Project primary key to candidate key
	if len(table.PrimaryKey) > 0 {
		ck := semantic.CandidateKey{
			ID:         sanitizeCandidateKeyID(table.QualifiedName(), "pk"),
			Symbol:     "PK_" + table.Name,
			Attributes: make([]core.CanonicalID, 0, len(table.PrimaryKey)),
		}
		for _, col := range table.PrimaryKey {
			ck.Attributes = append(ck.Attributes, sanitizeAttributeID(table.QualifiedName(), col))
		}
		if opts.RequireOwnerAcceptance {
			ck.Symbol = ck.Symbol + "_structural_candidate"
			diagnostics = append(diagnostics, Diagnostic{
				Code:    "physical-pk-requires-owner-acceptance",
				Table:   table.QualifiedName(),
				Message: "primary key was derived from physical constraint; Owner must accept as business key",
			})
		}
		data.CandidateKeys = append(data.CandidateKeys, ck)
	}

	// Project unique constraints to candidate keys
	for i, uc := range table.UniqueConstraints {
		ck := semantic.CandidateKey{
			ID:         sanitizeCandidateKeyID(table.QualifiedName(), fmt.Sprintf("uk_%d", i)),
			Symbol:     "UK_" + uc.Name,
			Attributes: make([]core.CanonicalID, 0, len(uc.Columns)),
		}
		for _, col := range uc.Columns {
			ck.Attributes = append(ck.Attributes, sanitizeAttributeID(table.QualifiedName(), col))
		}
		if opts.RequireOwnerAcceptance {
			ck.Symbol = ck.Symbol + "_structural_candidate"
			diagnostics = append(diagnostics, Diagnostic{
				Code:    "unique-constraint-requires-owner-acceptance",
				Table:   table.QualifiedName(),
				Message: fmt.Sprintf("unique constraint %s was derived from physical constraint; Owner must accept as business key", uc.Name),
			})
		}
		data.CandidateKeys = append(data.CandidateKeys, ck)
	}

	// Project foreign keys to relations
	if opts.GenerateRelationsFromFK {
		for i, fk := range table.ForeignKeys {
			rel, emitted, diags := projectForeignKey(table, fk, i, snapshot, unplaceable)
			if emitted {
				data.Relations = append(data.Relations, rel)
			}
			diagnostics = append(diagnostics, diags...)
		}
	}

	// Warn if no candidate keys
	if len(data.CandidateKeys) == 0 {
		diagnostics = append(diagnostics, Diagnostic{
			Code:    "no-candidate-key",
			Table:   table.QualifiedName(),
			Message: "table has no primary key or unique constraint; cannot derive candidate keys",
		})
	}

	return data, diagnostics
}

func projectForeignKey(table physical.Table, fk physical.ForeignKey, index int, snapshot physical.SchemaSnapshot, unplaceable map[string]string) (semantic.Relation, bool, []Diagnostic) {
	targetName := fk.ReferencedTable
	if strings.TrimSpace(fk.ReferencedSchema) != "" {
		targetName = fk.ReferencedSchema + "." + fk.ReferencedTable
	}
	// If the referenced schema is not declared, try to resolve it from the snapshot.
	if strings.TrimSpace(fk.ReferencedSchema) == "" {
		if ref, ok := snapshot.Table(fk.ReferencedTable); ok {
			targetName = ref.QualifiedName()
		}
	}

	// A target the projection refused has no candidate Data. Emitting the
	// relation would point at an identity that does not exist in the candidate
	// model, and a rendered source carrying such a target is refused on load.
	// Naming the refusal keeps the foreign key visible instead of dropping it.
	if reason, refused := unplaceable[targetName]; refused {
		return semantic.Relation{}, false, []Diagnostic{{
			Code:    RelationTargetNotProjected,
			Table:   table.QualifiedName(),
			Message: fmt.Sprintf("foreign key %s references %s, which was not projected: %s", fk.Name, targetName, reason),
		}}
	}

	rel := semantic.Relation{
		ID:     sanitizeRelationID(table.QualifiedName(), fk.Name, index),
		Symbol: fk.Name,
		Target: sanitizeDataID(targetName),
	}

	var diagnostics []Diagnostic

	// Map FK columns to relation keys
	if len(fk.Columns) == len(fk.ReferencedColumns) {
		rel.Keys = make([]semantic.RelationKey, 0, len(fk.Columns))
		for i := range fk.Columns {
			rel.Keys = append(rel.Keys, semantic.RelationKey{
				SourceAttribute: sanitizeAttributeID(table.QualifiedName(), fk.Columns[i]),
				// The target attribute is named by the same rule every projected
				// attribute is named with: the RESOLVED target table's qualified
				// name. The raw referenced fields do not carry it when the
				// provider reports no referenced schema — SQLite reports none —
				// and the key then names an attribute that does not exist. I
				// measured the consequence on a real SQLite catalog: the
				// rendered source stated `… -> sqlite.customers.customers_customer_id`
				// and `tei validate` refused it with
				// UNKNOWN_SEMANTIC_RELATION_KEY_TARGET_ATTRIBUTE, so the model
				// built from an existing database could not be read back.
				TargetAttribute: sanitizeAttributeID(targetName, fk.ReferencedColumns[i]),
			})
		}
	} else {
		diagnostics = append(diagnostics, Diagnostic{
			Code:    "foreign-key-column-count-mismatch",
			Table:   table.QualifiedName(),
			Message: fmt.Sprintf("foreign key %s has %d columns but referenced table has %d columns", fk.Name, len(fk.Columns), len(fk.ReferencedColumns)),
		})
	}

	// Check if referenced table exists in snapshot. The resolved name is the one
	// to look up: with no referenced schema the raw fields spell ".customers",
	// which no snapshot holds, and every valid foreign key was reported as
	// dangling.
	if _, ok := snapshot.Table(targetName); !ok {
		diagnostics = append(diagnostics, Diagnostic{
			Code:    "dangling-foreign-key",
			Table:   table.QualifiedName(),
			Message: fmt.Sprintf("foreign key %s references %s which is not in the schema snapshot", fk.Name, targetName),
		})
	}

	return rel, true, diagnostics
}

func fingerprintSchema(snapshot physical.SchemaSnapshot) (string, error) {
	bytes, err := json.Marshal(snapshot)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(bytes)
	return hex.EncodeToString(sum[:]), nil
}

func sanitizeNamespaceID(id core.CanonicalID) core.CanonicalID {
	return core.MustCanonicalID(strings.ToLower(string(id)))
}

// TableDataID is the Data identity Project derives for one physical table. It
// is exported so a consumer that holds an observed table can name the same
// candidate Project would produce, instead of re-deriving the rule and drifting
// from it. The returned identity is a candidate in the projection, not accepted
// meaning.
func TableDataID(table physical.Table) core.CanonicalID {
	return sanitizeDataID(table.QualifiedName())
}

func sanitizeDataID(qualifiedName string) core.CanonicalID {
	s := strings.ToLower(strings.ReplaceAll(qualifiedName, ".", "_"))
	s = strings.TrimPrefix(s, "_")
	return core.MustCanonicalID(s)
}

func sanitizeAttributeID(table, column string) core.CanonicalID {
	s := strings.ToLower(table + "_" + column)
	s = strings.ReplaceAll(s, ".", "_")
	s = strings.Trim(s, "_")
	return core.MustCanonicalID(s)
}

func sanitizeCandidateKeyID(table, suffix string) core.CanonicalID {
	return core.MustCanonicalID(strings.ToLower(table + "_" + suffix))
}

func sanitizeRelationID(table, fkName string, index int) core.CanonicalID {
	return core.MustCanonicalID(strings.ToLower(table + "_" + fkName + "_" + fmt.Sprintf("%d", index)))
}

// ComputeDiffImpact compares two schema snapshots and returns the semantic impact.
func ComputeDiffImpact(oldSnap, newSnap physical.SchemaSnapshot) SchemaDiffImpact {
	oldTables := make(map[string]physical.Table)
	newTables := make(map[string]physical.Table)
	for _, t := range oldSnap.Tables {
		oldTables[t.QualifiedName()] = t
	}
	for _, t := range newSnap.Tables {
		newTables[t.QualifiedName()] = t
	}

	impact := SchemaDiffImpact{}

	// Find added/dropped tables
	for name := range newTables {
		if _, ok := oldTables[name]; !ok {
			impact.AddedTables = append(impact.AddedTables, name)
		}
	}
	for name := range oldTables {
		if _, ok := newTables[name]; !ok {
			impact.DroppedTables = append(impact.DroppedTables, name)
		}
	}

	// Find added/dropped/altered columns and relations
	for name, newTable := range newTables {
		if oldTable, ok := oldTables[name]; ok {
			oldCols := make(map[string]physical.Column)
			for _, c := range oldTable.Columns {
				oldCols[c.Name] = c
			}
			newCols := make(map[string]physical.Column)
			for _, c := range newTable.Columns {
				newCols[c.Name] = c
			}

			for _, c := range newTable.Columns {
				if _, ok := oldCols[c.Name]; !ok {
					impact.AddedColumns = append(impact.AddedColumns, fmt.Sprintf("%s.%s", name, c.Name))
				} else if oldCols[c.Name] != c {
					impact.AlteredColumns = append(impact.AlteredColumns, fmt.Sprintf("%s.%s", name, c.Name))
				}
			}
			for _, c := range oldTable.Columns {
				if _, ok := newCols[c.Name]; !ok {
					impact.DroppedColumns = append(impact.DroppedColumns, fmt.Sprintf("%s.%s", name, c.Name))
				}
			}

			oldFKs := make(map[string]physical.ForeignKey)
			for _, fk := range oldTable.ForeignKeys {
				oldFKs[fk.Name] = fk
			}
			newFKs := make(map[string]physical.ForeignKey)
			for _, fk := range newTable.ForeignKeys {
				newFKs[fk.Name] = fk
			}
			for _, fk := range newTable.ForeignKeys {
				if _, ok := oldFKs[fk.Name]; !ok {
					impact.AddedRelations = append(impact.AddedRelations, fmt.Sprintf("%s.%s", name, fk.Name))
				}
			}
			for _, fk := range oldTable.ForeignKeys {
				if _, ok := newFKs[fk.Name]; !ok {
					impact.DroppedRelations = append(impact.DroppedRelations, fmt.Sprintf("%s.%s", name, fk.Name))
				}
			}

			// Check candidate key changes
			if len(oldTable.PrimaryKey) != len(newTable.PrimaryKey) {
				impact.AffectedCandidateKeys = append(impact.AffectedCandidateKeys, name)
			} else {
				for i := range oldTable.PrimaryKey {
					if oldTable.PrimaryKey[i] != newTable.PrimaryKey[i] {
						impact.AffectedCandidateKeys = append(impact.AffectedCandidateKeys, name)
						break
					}
				}
			}
		}
	}

	return impact
}

// mapPhysicalType names the semantic type a physical column type carries.
//
// The introspector states the type the server itself reported, which for
// PostgreSQL is a schema-qualified name (`pg_catalog.int8`, `pg_catalog.bool`).
// Comparing only the bare spelling answered `db.unknown` for every column of
// every table: I measured `tei db-introspect -semantic` on a live table and all
// ten columns came back unknown, whatever their type. The qualifier is dropped
// before the comparison, and the bare spellings are kept for the providers whose
// introspection states them without a schema.
//
// The answer is a `std.*` type, which is what the Workspace declares: the
// standard library namespace (`internal/stdlib`) is the set of types a source
// can name, and no `db.*` type exists. An earlier version returned `db.integer`,
// `db.text` and so on, so writing the projection into a Workspace produced
// `UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE` for every attribute and the source could not
// load at all — the projection described a namespace nobody could use. A
// PostgreSQL `jsonb` column is `std.json` for the same reason: the type exists,
// so the reader gets a name it can resolve.
//
// A physical type with no semantic counterpart still answers `db.unknown`: the
// projection then says the column was seen and could not be described, rather
// than naming a type the catalog does not hold.
// mapPhysicalType turns a column's physical type into the `std.*` type a
// Workspace can declare. It reads the one reverse table in `internal/typemapping`
// instead of keeping its own switch: the forward table (semantic type -> storage)
// and this direction then cannot name different answers for the same column.
//
// A physical type the table does not hold answers `db.unknown`: the projection
// says the column was seen and could not be described. A floating-point type is
// in that group on purpose — the number reader refuses a binary float, so
// naming it `std.decimal` would produce an attribute a rule cannot read.
func mapPhysicalType(physicalType string) string {
	std, ok := typemapping.SemanticTypeForPhysicalType(physicalType)
	if !ok {
		return "db.unknown"
	}
	return string(std)
}
