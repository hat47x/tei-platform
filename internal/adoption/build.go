package adoption

import (
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
	"tei/internal/ir"
)

// Build computes the adoption plan for one observed physical schema against one
// World. It does not mutate either input.
func Build(w ir.World, observed physical.SchemaSnapshot) Plan {
	normalized := observed.Normalize()
	out := Plan{
		SchemaVersion:       PlanSchemaVersion,
		Effect:              "read-only",
		Database:            normalized.Database,
		ObservedFingerprint: normalized.Fingerprint,
		CapturedAt:          normalized.CapturedAt,
		Tables:              []TableAdoption{},
		AuthorityLimits:     append([]string(nil), authorityLimits...),
	}

	accepted := acceptedData(w)
	claims, unbacked := resolvedClaims(normalized, accepted, w.Persistence)
	projected := projectedData(normalized)

	for _, table := range normalized.Tables {
		row := adoptTable(
			table,
			accepted,
			claims[table.QualifiedName()],
			projected[table.QualifiedName()],
		)
		// Attach the owner surfaces once, after the state is decided, so the
		// decision logic above stays about coverage and this stays about where
		// the work goes.
		// The review surface takes a subject. Only an accepted Data can be named as
		// one, so pass it only when the row has accepted meaning behind it.
		subjectKind, subjectID := "", ""
		if row.SemanticData != "" {
			subjectKind, subjectID = "semantic-data", string(row.SemanticData)
		}
		row.Owner = ownerForStep(row.NextStep, subjectKind, subjectID)
		out.Tables = append(out.Tables, row)
	}

	// A mapping whose declared table the snapshot cannot resolve has no physical
	// home. It is reported, not dropped: the declaration and the catalog disagree.
	for _, mapping := range unbacked {
		entry := MappingsWithoutTable{
			Mapping:      mapping.ID,
			SemanticData: mapping.SemanticData,
			Table:        mapping.Table,
		}
		_, entry.DataAccepted = accepted[mapping.SemanticData]
		entry.Reasons = append(entry.Reasons, "declared-table-not-observed-in-catalog")
		if !entry.DataAccepted {
			entry.Reasons = append(entry.Reasons, "mapping-target-data-is-not-accepted")
		}
		out.MappingsWithoutTable = append(out.MappingsWithoutTable, entry)
	}
	sort.SliceStable(out.MappingsWithoutTable, func(i, j int) bool {
		return out.MappingsWithoutTable[i].Mapping < out.MappingsWithoutTable[j].Mapping
	})

	out.Totals = countTables(out.Tables)
	return out
}

// acceptedData indexes the accepted semantic Data the World declares, with the
// candidate keys each one carries.
func acceptedData(w ir.World) map[core.CanonicalID]acceptedDataRef {
	out := map[core.CanonicalID]acceptedDataRef{}
	for _, namespace := range w.Semantics {
		for _, data := range namespace.Data {
			keys := make([]core.CanonicalID, 0, len(data.CandidateKeys))
			for _, key := range data.CandidateKeys {
				keys = append(keys, key.ID)
			}
			sort.Slice(keys, func(i, j int) bool { return keys[i] < keys[j] })
			out[data.ID] = acceptedDataRef{Namespace: namespace.ID, Keys: keys}
		}
	}
	return out
}

type acceptedDataRef struct {
	Namespace core.CanonicalID
	Keys      []core.CanonicalID
}

// mappingClaim is one accepted Mapping resolved against the observation.
type mappingClaim struct {
	MappingID    core.CanonicalID
	Data         core.CanonicalID
	DataAccepted bool
	Columns      []string
	// Nullabilities maps the column name (normalized) to the nullability the
	// Mapping declares for it, so the drift comparison can compare the
	// declared requirement against what the catalog observes.
	Nullabilities map[string]persistence.Nullability
	AcceptedKeys  []core.CanonicalID
}

// resolvedClaims groups the accepted Mappings by the observed table they claim,
// using the snapshot's own table resolution so a uniquely-named unqualified
// declaration resolves instead of looking like a missing table. A Mapping the
// snapshot cannot resolve is returned as unbacked in declaration order.
func resolvedClaims(
	snapshot physical.SchemaSnapshot,
	accepted map[core.CanonicalID]acceptedDataRef,
	mappings []persistence.Mapping,
) (map[string][]mappingClaim, []persistence.Mapping) {
	byTable := map[string][]mappingClaim{}
	var unbacked []persistence.Mapping
	for _, mapping := range mappings {
		declared, ok := snapshot.Table(mapping.Table)
		if !ok {
			unbacked = append(unbacked, mapping)
			continue
		}
		ref, isAccepted := accepted[mapping.SemanticData]
		nullabilities := make(map[string]persistence.Nullability, len(mapping.Columns))
		for _, column := range mapping.Columns {
			nullabilities[normalizeColumn(column.Column)] = column.Nullability
		}
		claim := mappingClaim{
			MappingID:     mapping.ID,
			Data:          mapping.SemanticData,
			DataAccepted:  isAccepted,
			Columns:       MappedColumnNames(mapping),
			Nullabilities: nullabilities,
		}
		if isAccepted {
			claim.AcceptedKeys = ref.Keys
		}
		byTable[declared.QualifiedName()] = append(byTable[declared.QualifiedName()], claim)
	}
	for table := range byTable {
		sort.SliceStable(byTable[table], func(i, j int) bool {
			return byTable[table][i].MappingID < byTable[table][j].MappingID
		})
	}
	return byTable, unbacked
}

// projectedDataIndex is the Data a fresh projection would derive for one table.
type projectedDataIndex struct {
	Present       bool
	Data          core.CanonicalID
	CandidateKeys int
	Diagnostics   []string
}

// projectedData runs the existing physical-to-semantic projection once and
// indexes its answer by the observed table it came from. Reusing
// schematosemantic.Project keeps the derivation rule in one place; this package
// only reads its result and never treats it as accepted meaning.
func projectedData(snapshot physical.SchemaSnapshot) map[string]projectedDataIndex {
	out := map[string]projectedDataIndex{}
	projection, err := schematosemantic.Project(snapshot, schematosemantic.DefaultOptions())
	if err != nil {
		return out
	}
	byDataID := make(map[core.CanonicalID]projectedDataIndex, len(projection.Namespace.Data))
	for _, data := range projection.Namespace.Data {
		byDataID[data.ID] = projectedDataIndex{
			Present:       true,
			Data:          data.ID,
			CandidateKeys: len(data.CandidateKeys),
		}
	}
	diagnosticsByTable := map[string][]string{}
	for _, diagnostic := range projection.Diagnostics {
		diagnosticsByTable[diagnostic.Table] = append(diagnosticsByTable[diagnostic.Table], diagnostic.Code)
	}
	for _, table := range snapshot.Tables {
		name := table.QualifiedName()
		entry, ok := byDataID[schematosemantic.TableDataID(table)]
		// A table the projection refused (its derived identity collides with
		// another observed table's) has no Data. Its refusal diagnostic still
		// belongs to it, so the row says why every caller agreed there is no
		// candidate rather than looking like a missing projection (#8286 B1).
		if ok {
			entry.Present = true
		}
		entry.Diagnostics = append([]string(nil), diagnosticsByTable[name]...)
		sort.Strings(entry.Diagnostics)
		out[name] = entry
	}
	return out
}

// adoptTable decides one observed table's state and smallest next increment.
func adoptTable(
	table physical.Table,
	accepted map[core.CanonicalID]acceptedDataRef,
	claims []mappingClaim,
	projected projectedDataIndex,
) TableAdoption {
	row := TableAdoption{
		Table:           table.QualifiedName(),
		Kind:            string(table.Kind),
		ObservedColumns: observedColumnNames(table),
		Reasons:         []string{},
	}
	if projected.Present {
		row.CandidateData = projected.Data
		row.CandidateKeyCount = projected.CandidateKeys
	}
	// The projection's own diagnostics about this table travel with the row even
	// when it derived no candidate: a refusal diagnostic (an identity collision,
	// #8286 B1) is the fact that explains why there is no candidate, and a caller
	// that only saw "no candidate" would read it as a missing projection. They
	// are facts about the candidate, never findings about the plan.
	row.CandidateDiagnostics = append([]string(nil), projected.Diagnostics...)

	row.MappingCount = len(claims)

	switch len(claims) {
	case 0:
		if !projected.Present {
			row.State = CoverageUnexplained
			row.NextStep = StepNone
			row.Reasons = append(row.Reasons, "no-accepted-mapping-claims-this-table")
			row.Reasons = append(row.Reasons, "no-projection-was-derived-for-this-table")
			if len(row.CandidateDiagnostics) > 0 {
				row.Reasons = append(row.Reasons, "the-projection-refused-this-tables-candidate-identity")
			}
			return row
		}
		row.State = CoverageCandidateOnly
		row.Reasons = append(row.Reasons, "no-accepted-mapping-claims-this-table")
		row.Reasons = append(row.Reasons, "projection-derives-a-data-candidate")
		// The World declaring Data with the projected identity is a hint that the
		// meaning may already be accepted and only the physical mapping is
		// missing. Identity equality is not proof the two are the same meaning, so
		// this is a smaller next step with a stated reason, not a claim.
		if _, declared := accepted[projected.Data]; declared {
			row.NextStep = StepMapData
			row.Reasons = append(row.Reasons, "world-declares-data-with-the-projected-identity")
			return row
		}
		row.NextStep = StepModelTable
		if projected.CandidateKeys > 0 {
			row.Reasons = append(row.Reasons, "projection-derives-structural-candidate-keys")
		} else {
			row.Reasons = append(row.Reasons, "projection-derives-no-candidate-key")
		}
		return row

	case 1:
		claim := claims[0]
		row.Mapping = claim.MappingID
		row.SemanticData = claim.Data
		row.MappedColumns = append([]string(nil), claim.Columns...)
		row.MissingInCatalog, row.UnmappedInMapping = columnDelta(claim.Columns, row.ObservedColumns)
		row.AcceptedCandidateKeys = append([]core.CanonicalID(nil), claim.AcceptedKeys...)
		if !claim.DataAccepted {
			row.State = CoverageUnexplained
			row.NextStep = StepNone
			row.Reasons = append(row.Reasons, "mapping-target-data-is-not-accepted")
			return row
		}
		// Drift is the two sides disagreeing: the Mapping declares a column the
		// catalog does not have. An observed column the Mapping does not declare
		// is not a disagreement — the declaration says what this meaning uses,
		// and a column it leaves out is a fact about the table (listed in
		// UnmappedInMapping), not a claim the declaration failed to honour.
		if len(row.MissingInCatalog) > 0 {
			row.State = CoverageMappedWithDrift
			row.NextStep = StepReconcileMapping
			row.Reasons = append(row.Reasons, "mapped-column-missing-from-catalog")
			return row
		}
		// Nullability drift: the Mapping says the column is required (or
		// optional) but the catalog observes the opposite. A required column
		// the catalog lets NULL through is a narrowing the Mapping does not
		// cover; an optional column the catalog enforces NOT NULL on is a
		// requirement the declaration does not state. Either way the two sides
		// disagree about what the column accepts, which is drift.
		row.NullabilityDrift = nullabilityDrift(claim, table)
		if len(row.NullabilityDrift) > 0 {
			row.State = CoverageMappedWithDrift
			row.NextStep = StepReconcileMapping
			row.Reasons = append(row.Reasons, "column-nullability-drift")
			return row
		}
		row.State = CoverageModelled
		row.Reasons = append(row.Reasons, "every-mapped-column-exists-in-the-catalog")
		if len(claim.AcceptedKeys) == 0 {
			row.NextStep = StepAuthorCandidateKey
			row.Reasons = append(row.Reasons, "accepted-data-declares-no-candidate-key")
			if projected.CandidateKeys > 0 {
				row.Reasons = append(row.Reasons, "physical-constraints-could-supply-a-candidate-key")
			}
			return row
		}
		row.NextStep = StepNone
		row.Reasons = append(row.Reasons, "accepted-data-declares-a-candidate-key")
		return row

	default:
		// Several accepted Mappings claim one table. A person who splits one
		// physical table across several Data is describing a partition, not
		// making a mistake: each Mapping covers the columns its own meaning
		// uses, and the table's coverage is the union of what they claim.
		// Overlapping columns are refused by validation before a plan is built
		// (the same column claimed by two Mappings of one table is a duplicate
		// declaration), so this branch does not pick a winner.
		mapped := []string{}
		mappingIDs := make([]core.CanonicalID, 0, len(claims))
		seenColumn := map[string]bool{}
		overlap := []string{}
		allAccepted := true
		dataIDs := map[core.CanonicalID]bool{}
		acceptedKeys := []core.CanonicalID{}
		for _, claim := range claims {
			mappingIDs = append(mappingIDs, claim.MappingID)
			dataIDs[claim.Data] = true
			if !claim.DataAccepted {
				allAccepted = false
			}
			acceptedKeys = append(acceptedKeys, claim.AcceptedKeys...)
			for _, name := range claim.Columns {
				key := normalizeColumn(name)
				if seenColumn[key] {
					overlap = append(overlap, name)
					continue
				}
				seenColumn[key] = true
				mapped = append(mapped, name)
			}
		}
		sort.Slice(mappingIDs, func(i, j int) bool { return mappingIDs[i] < mappingIDs[j] })
		sort.Strings(mapped)
		sort.Strings(overlap)
		row.Mappings = mappingIDs
		row.MappedColumns = mapped
		row.MissingInCatalog, row.UnmappedInMapping = columnDelta(mapped, row.ObservedColumns)
		row.AcceptedCandidateKeys = uniqueSortedIDs(acceptedKeys)
		if !allAccepted {
			row.State = CoverageUnexplained
			row.NextStep = StepNone
			row.Reasons = append(row.Reasons, "mapping-target-data-is-not-accepted")
			return row
		}
		if len(overlap) > 0 {
			// Validation refuses this before the plan is built. A plan made
			// from an unvalidated World still names the overlap rather than
			// choosing one claim, because choosing would be last-wins on a
			// declaration.
			row.State = CoverageUnexplained
			row.NextStep = StepNone
			row.Reasons = append(row.Reasons, "several-mappings-claim-the-same-column")
			return row
		}
		if len(row.MissingInCatalog) > 0 {
			row.State = CoverageMappedWithDrift
			row.NextStep = StepReconcileMapping
			row.Reasons = append(row.Reasons, "mapped-column-missing-from-catalog")
			return row
		}
		if len(dataIDs) == 1 {
			// Every claim describes the same accepted Data, so the row can name
			// it. Different Data over one table is still a partition, but the
			// row does not pretend the table has one meaning.
			for id := range dataIDs {
				row.SemanticData = id
			}
		}
		row.State = CoverageModelled
		row.Reasons = append(row.Reasons, "every-mapped-column-exists-in-the-catalog")
		if len(row.AcceptedCandidateKeys) == 0 {
			row.NextStep = StepAuthorCandidateKey
			row.Reasons = append(row.Reasons, "accepted-data-declares-no-candidate-key")
			if projected.CandidateKeys > 0 {
				row.Reasons = append(row.Reasons, "physical-constraints-could-supply-a-candidate-key")
			}
			return row
		}
		row.NextStep = StepNone
		row.Reasons = append(row.Reasons, "accepted-data-declares-a-candidate-key")
		return row
	}
}

// uniqueSortedIDs returns the IDs once each, sorted, so two runs over the same
// declarations answer the same way.
func uniqueSortedIDs(ids []core.CanonicalID) []core.CanonicalID {
	if len(ids) == 0 {
		return nil
	}
	sorted := append([]core.CanonicalID(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	out := sorted[:0]
	for _, id := range sorted {
		if len(out) > 0 && out[len(out)-1] == id {
			continue
		}
		out = append(out, id)
	}
	return append([]core.CanonicalID(nil), out...)
}

// columnDelta compares a Mapping's declared columns with the observed columns.
// Both sides are treated as sets of names: the order a Mapping declares is not
// the catalog's order, and comparing order would report false drift.
func columnDelta(mapped, observed []string) (missingInCatalog, unmappedInMapping []string) {
	observedSet := map[string]bool{}
	for _, name := range observed {
		observedSet[normalizeColumn(name)] = true
	}
	mappedSet := map[string]bool{}
	for _, name := range mapped {
		key := normalizeColumn(name)
		mappedSet[key] = true
		if !observedSet[key] {
			missingInCatalog = append(missingInCatalog, name)
		}
	}
	for _, name := range observed {
		if !mappedSet[normalizeColumn(name)] {
			unmappedInMapping = append(unmappedInMapping, name)
		}
	}
	sort.Strings(missingInCatalog)
	sort.Strings(unmappedInMapping)
	return missingInCatalog, unmappedInMapping
}

// nullabilityDrift returns the column names where the Mapping's declared
// nullability disagrees with what the catalog observes. A required column the
// catalog lets NULL through narrows what the declaration covers; an optional
// column the catalog enforces NOT NULL on is a requirement the declaration
// does not state. The comparison uses the catalog's own nullable flag, so it
// works for every provider without a policy lookup.
func nullabilityDrift(claim mappingClaim, table physical.Table) []string {
	var out []string
	observed := map[string]bool{}
	for _, column := range table.Columns {
		observed[normalizeColumn(column.Name)] = column.Nullable
	}
	for _, name := range claim.Columns {
		key := normalizeColumn(name)
		mappedNullable, has := claim.Nullabilities[key]
		if !has {
			continue
		}
		observedNullable, isObserved := observed[key]
		if !isObserved {
			continue
		}
		declaredRequired := mappedNullable == persistence.Required
		if declaredRequired != observedNullable {
			continue
		}
		if declaredRequired {
			out = append(out, name+": declared required but the catalog allows NULL")
		} else {
			out = append(out, name+": declared optional but the catalog enforces NOT NULL")
		}
	}
	sort.Strings(out)
	return out
}

func normalizeColumn(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

func observedColumnNames(table physical.Table) []string {
	out := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		out = append(out, column.Name)
	}
	return out
}

func countTables(tables []TableAdoption) PlanTotals {
	total := PlanTotals{Tables: len(tables)}
	for _, row := range tables {
		switch row.State {
		case CoverageModelled:
			total.Modelled++
		case CoverageMappedWithDrift:
			total.MappedWithDrift++
		case CoverageCandidateOnly:
			total.CandidateOnly++
		case CoverageUnexplained:
			total.Unexplained++
		}
	}
	return total
}
