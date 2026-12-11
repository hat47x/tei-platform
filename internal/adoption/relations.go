package adoption

import (
	"sort"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// RelationSchemaVersion identifies the shape of one relation adoption report.
// It is a separate report from PlanSchemaVersion on purpose: tables and
// relations are adopted by different evidence and can advance separately.
const RelationSchemaVersion = "tei.adoption.relations/v0"

// RelationState is how much of one observed foreign key TEI holds in accepted
// form. It mirrors CoverageState but its evidence is a Relation declaration and
// a supporting column, not a Data and a Mapping.
type RelationState string

const (
	// RelationModelled means an accepted Data declares a Relation to the
	// referenced Data, the declaring Mapping stores it, and every observed key
	// column is mapped.
	RelationModelled RelationState = "modelled"
	// RelationAcceptedNotStored means accepted meaning declares the Relation but
	// the Mapping does not store it. TEI knows the relationship and cannot yet
	// persist it, which is a different gap from "not modelled".
	RelationAcceptedNotStored RelationState = "accepted-not-stored"
	// RelationStoredNotAccepted means the Mapping stores a relation column but no
	// accepted Data declares the Relation. The physical link exists in the
	// existing system; TEI has not adopted its meaning.
	RelationStoredNotAccepted RelationState = "stored-not-accepted"
	// RelationCandidateOnly means neither side is adopted, but the observed
	// columns could back a Relation. This is the normal starting state.
	RelationCandidateOnly RelationState = "candidate-only"
	// RelationUnexplained means the report cannot decide: the referenced table
	// is not a table the plan covers, or the key widths disagree.
	RelationUnexplained RelationState = "unexplained"
)

// RelationNextStep is the smallest increment the relation report recommends.
type RelationNextStep string

const (
	// RelationStepDeclareRelation means the physical link exists and is stored,
	// but no accepted Relation declares its meaning.
	RelationStepDeclareRelation RelationNextStep = "declare-relation"
	// RelationStepStoreRelation means the Relation is accepted but not stored.
	RelationStepStoreRelation RelationNextStep = "store-relation"
	// RelationStepDeclareAndStore means neither side exists.
	RelationStepDeclareAndStore RelationNextStep = "declare-and-store"
	// RelationStepNone means no increment is recommended.
	RelationStepNone RelationNextStep = "none"
)

// RelationAdoption is the per-foreign-key answer. It is deliberately separate
// from TableAdoption: a table can be fully modelled while a foreign key it uses
// is only a physical constraint nobody has adopted as a business relation.
type RelationAdoption struct {
	// Name is the observed constraint name (may be provider-generated).
	Name string `json:"name,omitempty"`
	// FromTable and ToTable are the qualified observed table names. The direction
	// is the catalog's: FromTable holds the referencing columns.
	FromTable string `json:"fromTable"`
	ToTable   string `json:"toTable"`
	// FromColumns and ToColumns are the observed key columns, in constraint order.
	FromColumns []string `json:"fromColumns"`
	ToColumns   []string `json:"toColumns"`
	// State is the accepted-coverage state of this relation.
	State RelationState `json:"state"`
	// NextStep is the smallest increment the report recommends.
	NextStep RelationNextStep `json:"nextStep"`
	// DeclaringData is the accepted Data that declares the Relation.
	DeclaringData core.CanonicalID `json:"declaringData,omitempty"`
	// Relation is the accepted Relation identity, when one is declared.
	Relation core.CanonicalID `json:"relation,omitempty"`
	// TargetData is the accepted Data the Relation points at, when declared.
	TargetData core.CanonicalID `json:"targetData,omitempty"`
	// DeclaringMapping is the Mapping that stores the relation columns.
	DeclaringMapping core.CanonicalID `json:"declaringMapping,omitempty"`
	// StoredColumns lists the columns the Mapping declares for the relation.
	StoredColumns []string `json:"storedColumns,omitempty"`
	// MissingStoredColumns lists observed key columns the Mapping does not store.
	MissingStoredColumns []string `json:"missingStoredColumns,omitempty"`
	// DeclaredOnDelete is the delete-time related-row policy the accepted
	// relation states, when one is declared and the relation is classified.
	// Empty states none, which the database enforces as NO ACTION.
	DeclaredOnDelete string `json:"declaredOnDelete,omitempty"`
	// ObservedOnDelete is the delete action the database reports for this key.
	// Empty states none, which the database enforces as NO ACTION.
	ObservedOnDelete string `json:"observedOnDelete,omitempty"`
	// DeleteActionMatched reports whether the declared policy and the enforced
	// action agree. A mismatch does not change the coverage state (the columns
	// are stored and the relation is declared), but it is visible here rather
	// than hidden behind "modelled".
	DeleteActionMatched *bool `json:"deleteActionMatched,omitempty"`
	// UndeclaredOnUpdate is the update action the database enforces when the
	// referenced key changes, when it is something other than NO ACTION. TEI's
	// declaration language states no update-time related-row policy, so this is
	// reported rather than compared or rewritten.
	UndeclaredOnUpdate string `json:"undeclaredOnUpdate,omitempty"`
	// Owner names the existing surfaces that carry the next step, when any do.
	// See the table row's Owner for why this is a reference and not a review.
	Owner []OwnerHandoff `json:"owner,omitempty"`
	// Reasons explains the state and next step, in the order they were found.
	Reasons []string `json:"reasons"`
}

// RelationPlan is the whole relation answer for one observed schema.
type RelationPlan struct {
	SchemaVersion string           `json:"schemaVersion"`
	Effect        string           `json:"effect"`
	Database      core.CanonicalID `json:"database"`
	// Relations holds one row per observed foreign key, in normalized order.
	Relations []RelationAdoption `json:"relations"`
	// Totals counts relations per state, so a zero is visible.
	Totals RelationTotals `json:"totals"`
	// AuthorityLimits states what this report is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

// RelationTotals counts relations in each state. The counts sum to Relations.
type RelationTotals struct {
	Relations         int `json:"relations"`
	Modelled          int `json:"modelled"`
	AcceptedNotStored int `json:"acceptedNotStored"`
	StoredNotAccepted int `json:"storedNotAccepted"`
	CandidateOnly     int `json:"candidateOnly"`
	Unexplained       int `json:"unexplained"`
}

var relationAuthorityLimits = []string{
	"relation-report-is-read-only-and-does-not-change-the-world-database-or-source",
	"a-physical-foreign-key-is-not-an-accepted-business-relation",
	"an-accepted-relation-is-not-proof-the-database-enforces-it",
	"matching-column-names-is-not-an-owner-decision",
	"a-report-is-not-evidence-that-a-migration-was-applied",
}

// BuildRelations reports, for each observed foreign key, how much of the
// relation TEI has adopted. It reads the same World and snapshot as Build and
// writes nothing.
func BuildRelations(w ir.World, observed physical.SchemaSnapshot) RelationPlan {
	normalized := observed.Normalize()
	out := RelationPlan{
		SchemaVersion:   RelationSchemaVersion,
		Effect:          "read-only",
		Database:        normalized.Database,
		Relations:       []RelationAdoption{},
		AuthorityLimits: append([]string(nil), relationAuthorityLimits...),
	}

	acceptedRelations := acceptedRelationIndex(w)
	mappingByTable := mappingByObservedTable(normalized, w.Persistence)
	tableData := acceptedDataByID(w)

	for _, table := range normalized.Tables {
		from := table.QualifiedName()
		for _, fk := range table.ForeignKeys {
			row := adoptRelation(
				normalized, from, fk, acceptedRelations, mappingByTable, tableData)
			row.Owner = ownerForRelationStep(row.NextStep)
			out.Relations = append(out.Relations, row)
		}
	}
	sort.SliceStable(out.Relations, func(i, j int) bool {
		a, b := out.Relations[i], out.Relations[j]
		if a.FromTable != b.FromTable {
			return a.FromTable < b.FromTable
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		return a.ToTable < b.ToTable
	})
	out.Totals = countRelations(out.Relations)
	return out
}

// acceptedRelation is one Relation an accepted Data declares, with the physical
// columns its declaring Mapping stores for it.
type acceptedRelation struct {
	DeclaringData core.CanonicalID
	Relation      core.CanonicalID
	Target        core.CanonicalID
	Keys          []semantic.RelationKey
	// OnDelete is the delete-time related-row policy the accepted relation
	// states. Empty states none, which the database enforces as NO ACTION.
	OnDelete string
}

// acceptedRelationIndex collects every accepted Relation, keyed by the table the
// declaring Data is mapped to. Keying by Data alone would not say which physical
// table to compare against.
func acceptedRelationIndex(w ir.World) map[core.CanonicalID][]acceptedRelation {
	out := map[core.CanonicalID][]acceptedRelation{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			for _, relation := range data.Relations {
				out[data.ID] = append(out[data.ID], acceptedRelation{
					DeclaringData: data.ID,
					Relation:      relation.ID,
					Target:        relation.Target,
					Keys:          append([]semantic.RelationKey(nil), relation.Keys...),
					OnDelete:      relation.OnDelete,
				})
			}
		}
	}
	return out
}

// acceptedDataByID indexes the accepted Data IDs so a Relation target can be
// checked for acceptance without a second World walk.
func acceptedDataByID(w ir.World) map[core.CanonicalID]core.CanonicalID {
	out := map[core.CanonicalID]core.CanonicalID{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			out[data.ID] = data.ID
		}
	}
	return out
}

// mappingByObservedTable resolves each Mapping to the observed table it claims.
// A Mapping whose table the snapshot cannot resolve is left out: the table plan
// already reports it as an unbacked declaration.
func mappingByObservedTable(snapshot physical.SchemaSnapshot, mappings []persistence.Mapping) map[string]persistence.Mapping {
	out := map[string]persistence.Mapping{}
	for _, mapping := range mappings {
		table, ok := snapshot.Table(mapping.Table)
		if !ok {
			continue
		}
		// First declaration wins here only because the table plan reports the
		// ambiguity; the relation report must not silently pick a different
		// declaration than the table report did.
		if _, taken := out[table.QualifiedName()]; taken {
			continue
		}
		out[table.QualifiedName()] = mapping
	}
	return out
}

// adoptRelation decides one observed foreign key's state and next increment.
func adoptRelation(
	snapshot physical.SchemaSnapshot,
	fromTable string,
	fk physical.ForeignKey,
	acceptedRelations map[core.CanonicalID][]acceptedRelation,
	mappingByTable map[string]persistence.Mapping,
	tableData map[core.CanonicalID]core.CanonicalID,
) RelationAdoption {
	row := RelationAdoption{
		Name:        fk.Name,
		FromTable:   fromTable,
		ToTable:     referencedTableName(snapshot, fk),
		FromColumns: append([]string(nil), fk.Columns...),
		ToColumns:   append([]string(nil), fk.ReferencedColumns...),
		Reasons:     []string{},
	}

	if len(fk.Columns) != len(fk.ReferencedColumns) {
		row.State = RelationUnexplained
		row.NextStep = RelationStepNone
		row.Reasons = append(row.Reasons, "foreign-key-column-count-mismatch")
		return row
	}
	if _, ok := snapshot.Table(row.ToTable); !ok {
		row.State = RelationUnexplained
		row.NextStep = RelationStepNone
		row.Reasons = append(row.Reasons, "referenced-table-not-observed-in-catalog")
		return row
	}

	mapping, hasMapping := mappingByTable[fromTable]
	declared, hasAccepted := matchAcceptedRelation(mapping, fk, acceptedRelations)

	// The delete action the database enforces, normalized. Both sides go through
	// the same normalizer, so an unstated policy and an observed NO ACTION are
	// the same enforcement and never read as a difference.
	observedAction := physical.EffectiveForeignKeyAction(fk.OnDelete)
	row.ObservedOnDelete = observedAction
	if hasAccepted {
		row.DeclaredOnDelete = declared.OnDelete
		matched := physical.EffectiveForeignKeyAction(declared.OnDelete) == observedAction
		row.DeleteActionMatched = &matched
		if !matched {
			row.Reasons = append(row.Reasons, "declared-on-delete-differs-from-the-enforced-action")
		} else if declared.OnDelete != "" {
			row.Reasons = append(row.Reasons, "delete-action-matches-the-declaration")
		}
	}
	// The update-time action has no declaration to compare with: TEI's
	// declaration language states only on-delete. A non-default enforced action
	// is therefore undeclared, not a match and not a change.
	if updateAction := physical.EffectiveForeignKeyAction(fk.OnUpdate); updateAction != physical.OnDeleteNoAction {
		row.UndeclaredOnUpdate = updateAction
		row.Reasons = append(row.Reasons, "the-update-action-is-undeclared")
	}

	// Stored: the mapping declares relation storage whose columns cover the
	// observed referencing columns.
	var storedColumns []string
	hasStorage := false
	if hasMapping {
		if storage, ok := relationStorageForColumns(mapping, fk.Columns); ok {
			hasStorage = true
			storedColumns = storageColumnNames(storage)
			row.DeclaringMapping = mapping.ID
			row.StoredColumns = storedColumns
			row.MissingStoredColumns = missingColumns(fk.Columns, storedColumns)
		}
	}

	if hasAccepted {
		if target, ok := tableData[declared.Target]; ok {
			row.TargetData = target
		}
		row.DeclaringData = declared.DeclaringData
		row.Relation = declared.Relation
	}
	if hasAccepted && hasStorage && len(row.MissingStoredColumns) == 0 {
		row.State = RelationModelled
		row.NextStep = RelationStepNone
		row.Reasons = append(row.Reasons, "accepted-relation-declared")
		row.Reasons = append(row.Reasons, "mapping-stores-every-observed-key-column")
		return row
	}
	if hasAccepted && !hasStorage {
		row.State = RelationAcceptedNotStored
		row.NextStep = RelationStepStoreRelation
		row.Reasons = append(row.Reasons, "accepted-relation-declared")
		row.Reasons = append(row.Reasons, "mapping-does-not-store-the-relation")
		return row
	}
	if hasAccepted && hasStorage && len(row.MissingStoredColumns) > 0 {
		row.State = RelationAcceptedNotStored
		row.NextStep = RelationStepStoreRelation
		row.Reasons = append(row.Reasons, "accepted-relation-declared")
		row.Reasons = append(row.Reasons, "mapping-stores-only-part-of-the-observed-key")
		return row
	}
	if hasStorage && !hasAccepted {
		row.State = RelationStoredNotAccepted
		row.NextStep = RelationStepDeclareRelation
		row.Reasons = append(row.Reasons, "mapping-stores-the-relation")
		row.Reasons = append(row.Reasons, "no-accepted-data-declares-the-relation")
		return row
	}
	row.State = RelationCandidateOnly
	row.NextStep = RelationStepDeclareAndStore
	row.Reasons = append(row.Reasons, "physical-foreign-key-observed")
	row.Reasons = append(row.Reasons, "no-accepted-relation-and-no-relation-storage")
	return row
}

// referencedTableName resolves the referenced table to a qualified observed name.
func referencedTableName(snapshot physical.SchemaSnapshot, fk physical.ForeignKey) string {
	if fk.ReferencedSchema != "" {
		return fk.ReferencedSchema + "." + fk.ReferencedTable
	}
	if table, ok := snapshot.Table(fk.ReferencedTable); ok {
		return table.QualifiedName()
	}
	return fk.ReferencedTable
}

// matchAcceptedRelation finds an accepted Relation on the from-Data that points
// at the referenced Data and whose keys correspond to the observed columns.
// Column correspondence is required: a Relation to the right Data that joins on
// different columns is a different relationship, not a match.
func matchAcceptedRelation(
	mapping persistence.Mapping,
	fk physical.ForeignKey,
	acceptedRelations map[core.CanonicalID][]acceptedRelation,
) (acceptedRelation, bool) {
	if mapping.SemanticData == "" {
		return acceptedRelation{}, false
	}
	for _, candidate := range acceptedRelations[mapping.SemanticData] {
		if !keysCorrespond(candidate.Keys, mapping, fk) {
			continue
		}
		return candidate, true
	}
	return acceptedRelation{}, false
}

// keysCorrespond reports whether an accepted Relation's keys name the same
// mapped columns as the observed foreign key. A Relation with no keys cannot be
// matched to a specific constraint, so it does not correspond.
func keysCorrespond(keys []semantic.RelationKey, mapping persistence.Mapping, fk physical.ForeignKey) bool {
	if len(keys) == 0 || len(keys) != len(fk.Columns) {
		return false
	}
	byAttribute := map[core.CanonicalID]string{}
	for _, column := range mapping.Columns {
		byAttribute[column.Attribute] = column.Column
	}
	for i, key := range keys {
		column, ok := byAttribute[key.SourceAttribute]
		if !ok {
			return false
		}
		if normalizeColumn(column) != normalizeColumn(fk.Columns[i]) {
			return false
		}
	}
	return true
}

// relationStorageForColumns finds a RelationStorage entry of the mapping whose
// components cover exactly the observed referencing columns.
func relationStorageForColumns(mapping persistence.Mapping, columns []string) (persistence.RelationStorageMapping, bool) {
	wanted := map[string]bool{}
	for _, column := range columns {
		wanted[normalizeColumn(column)] = true
	}
	for _, storage := range mapping.RelationStorage {
		if len(storage.Components) != len(columns) {
			continue
		}
		ok := true
		for _, component := range storage.Components {
			if !wanted[normalizeColumn(component.Column)] {
				ok = false
				break
			}
		}
		if ok {
			return storage, true
		}
	}
	return persistence.RelationStorageMapping{}, false
}

func storageColumnNames(storage persistence.RelationStorageMapping) []string {
	out := make([]string, 0, len(storage.Components))
	for _, component := range storage.Components {
		out = append(out, component.Column)
	}
	return out
}

// missingColumns lists the wanted columns that stored does not contain, as sets
// of names.
func missingColumns(wanted, stored []string) []string {
	storedSet := map[string]bool{}
	for _, name := range stored {
		storedSet[normalizeColumn(name)] = true
	}
	var out []string
	for _, name := range wanted {
		if !storedSet[normalizeColumn(name)] {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func countRelations(rows []RelationAdoption) RelationTotals {
	total := RelationTotals{Relations: len(rows)}
	for _, row := range rows {
		switch row.State {
		case RelationModelled:
			total.Modelled++
		case RelationAcceptedNotStored:
			total.AcceptedNotStored++
		case RelationStoredNotAccepted:
			total.StoredNotAccepted++
		case RelationCandidateOnly:
			total.CandidateOnly++
		case RelationUnexplained:
			total.Unexplained++
		}
	}
	return total
}
