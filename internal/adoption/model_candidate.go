package adoption

import (
	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/database/schematosemantic"
	"tei/internal/ir"
	"tei/internal/semantic"
)

// ModelCandidateSchemaVersion identifies the shape of one model-candidate
// report.
const ModelCandidateSchemaVersion = "tei.adoption.model-candidate/v0"

// modelCandidateAuthorityLimits states what this report is not. The candidate
// is a projection of the physical catalog; the provenance names the moment it
// was observed, and naming it does not accept it.
var modelCandidateAuthorityLimits = []string{
	"model-candidate-report-is-read-only-and-does-not-change-the-world-database-or-source",
	"candidate-is-a-projection-of-the-physical-catalog-not-accepted-meaning",
	"a-candidate-is-not-a-declaration-to-write-or-an-owner-acceptance",
}

// ModelCandidateReport is the candidate model for one observed schema, one row
// per observed table. It is the plan's `candidate-only` half made concrete:
// the same projection the plan already runs, over the same observation, in one
// report a caller can read next to the plan instead of connecting to the
// database a second time.
//
// The projection is reported as the model it derives, per table, with the
// provenance the projection itself states. Nothing here is accepted, written,
// or named a declaration.
type ModelCandidateReport struct {
	SchemaVersion string           `json:"schemaVersion"`
	Effect        string           `json:"effect"`
	Database      core.CanonicalID `json:"database"`
	// ObservedFingerprint matches the plan's, so a caller can check the two
	// reports describe the same observation.
	ObservedFingerprint string           `json:"observedFingerprint,omitempty"`
	CapturedAt          string           `json:"capturedAt,omitempty"`
	Tables              []TableCandidate `json:"tables"`
	// Provenance is the projection's own provenance, carried verbatim: where
	// the observation came from, when it was captured, and the fingerprint of
	// the content it was computed from.
	Provenance      schematosemantic.Provenance `json:"provenance"`
	Totals          ModelCandidateTotals        `json:"totals"`
	AuthorityLimits []string                    `json:"authorityLimits"`
}

// TableCandidate is one observed table's candidate model. Every field states a
// fact the projection derived; no field states a decision.
type TableCandidate struct {
	// Table is the qualified physical name observed in the catalog.
	Table string `json:"table"`
	// State is the plan's coverage state for the table, repeated so this report
	// reads next to the plan without joining two files by hand.
	State CoverageState `json:"state"`
	// CandidateData is the Data ID the projection derives for the table.
	CandidateData core.CanonicalID `json:"candidateData,omitempty"`
	// Data is the projected candidate model for the table, verbatim from the
	// projection. A nil means the projection derived none, and Reasons says so.
	Data *semantic.Data `json:"data,omitempty"`
	// Diagnostics are the codes the projection itself reported for the table.
	// They are facts about the candidate, not findings about the plan.
	Diagnostics []string `json:"diagnostics,omitempty"`
	// Reasons explains what this row can and cannot say, in the order decided.
	Reasons []string `json:"reasons"`
}

// ModelCandidateTotals counts the candidate facts the projection could name,
// so a zero is visible rather than omitted.
type ModelCandidateTotals struct {
	Tables        int `json:"tables"`
	Projected     int `json:"projected"`
	NotProjected  int `json:"notProjected"`
	Attributes    int `json:"attributes"`
	CandidateKeys int `json:"candidateKeys"`
	Relations     int `json:"relations"`
	Diagnostics   int `json:"diagnostics"`
}

// BuildModelCandidate reports, for one observed schema, the candidate model the
// existing projection derives for each observed table. It is computed from the
// same snapshot the plan reads, so the plan and this report describe the same
// moment of the database.
//
// The projection is the one the plan already runs (schematosemantic.Project
// with its default derivation options); source identifies how the caller obtained
// the observation. This package adds no second projection rule and accepts no
// meaning.
func BuildModelCandidate(w ir.World, observed physical.SchemaSnapshot, source string) ModelCandidateReport {
	normalized := observed.Normalize()
	plan := Build(w, normalized)
	byTable := map[string]TableAdoption{}
	for _, row := range plan.Tables {
		byTable[row.Table] = row
	}

	out := ModelCandidateReport{
		SchemaVersion:       ModelCandidateSchemaVersion,
		Effect:              "read-only",
		Database:            normalized.Database,
		ObservedFingerprint: normalized.Fingerprint,
		CapturedAt:          normalized.CapturedAt,
		Tables:              []TableCandidate{},
		AuthorityLimits:     append([]string(nil), modelCandidateAuthorityLimits...),
	}
	opts := schematosemantic.DefaultOptions()
	opts.Source = source
	projection, err := schematosemantic.Project(normalized, opts)
	if err != nil {
		// The projection refused the snapshot. The report still exists, one row
		// per observed table, each saying it could not be projected; a caller
		// gets an honest empty answer instead of an error that hides the rows.
		out.Provenance = projection.Provenance
		for _, table := range normalized.Tables {
			planRow := byTable[table.QualifiedName()]
			out.Tables = append(out.Tables, TableCandidate{
				Table:   table.QualifiedName(),
				State:   planRow.State,
				Reasons: append(append([]string(nil), planRow.Reasons...), "the-projection-could-not-be-derived-for-this-observation"),
			})
		}
		out.Totals.Tables = len(out.Tables)
		out.Totals.NotProjected = len(out.Tables)
		return out
	}
	out.Provenance = projection.Provenance

	// Index the projected Data by the table it came from, using the projection's
	// own naming rule.
	dataByTable := map[string]*semantic.Data{}
	for i := range projection.Namespace.Data {
		data := &projection.Namespace.Data[i]
		for _, table := range normalized.Tables {
			if schematosemantic.TableDataID(table) == data.ID {
				dataByTable[table.QualifiedName()] = data
				break
			}
		}
	}

	for _, table := range normalized.Tables {
		name := table.QualifiedName()
		row := TableCandidate{
			Table:   name,
			Reasons: []string{},
		}
		// The plan's coverage answer travels with the candidate, so the two
		// reports read as one without joining files by hand.
		if planRow, ok := byTable[name]; ok {
			row.State = planRow.State
			row.CandidateData = planRow.CandidateData
			row.Diagnostics = append([]string(nil), planRow.CandidateDiagnostics...)
			row.Reasons = append(row.Reasons, planRow.Reasons...)
		}
		if data, ok := dataByTable[name]; ok {
			row.Data = data
			out.Totals.Projected++
			out.Totals.Attributes += len(data.Attributes)
			out.Totals.CandidateKeys += len(data.CandidateKeys)
			out.Totals.Relations += len(data.Relations)
		} else {
			row.Reasons = append(row.Reasons, "the-projection-derived-no-data-for-this-table")
			out.Totals.NotProjected++
		}
		out.Tables = append(out.Tables, row)
	}
	out.Totals.Diagnostics = len(projection.Diagnostics)
	out.Totals.Tables = len(out.Tables)
	return out
}
