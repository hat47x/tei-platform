package reconcile

import (
	"tei/internal/core"
	"tei/internal/database/changeclass"
	"tei/internal/database/migration"
	"tei/internal/database/schemadiff"
)

type FindingKind string

const (
	FindingPendingMigration  FindingKind = "pending-migration"
	FindingFailedMigration   FindingKind = "failed-migration"
	FindingDivergedMigration FindingKind = "diverged-migration"
	FindingOrphanApplied     FindingKind = "orphan-applied-migration"
	FindingSchemaDrift       FindingKind = "schema-drift"
)

type Finding struct {
	Kind      FindingKind `json:"kind"`
	Migration string      `json:"migration,omitempty"`
	Detail    string      `json:"detail,omitempty"`
}

type Result struct {
	Database         core.CanonicalID            `json:"database"`
	MigrationHistory migration.HistoryComparison `json:"migrationHistory"`
	SchemaDiff       schemadiff.Diff             `json:"schemaDiff"`
	// Compatibility answers whether an old consumer survives the diff. It is
	// separate from Findings because a finding is a fact about a database and
	// compatibility is a judgement about the change; a caller may want one
	// without the other.
	Compatibility Compatibility `json:"compatibility"`
	Findings      []Finding     `json:"findings,omitempty"`
}

// Build reports the facts of one reconciliation pass. It does not judge
// compatibility: that needs the existing-row observations a database read
// supplies, so BuildCompatibility is called separately and its result attached
// with WithCompatibility.
func Build(database core.CanonicalID, history migration.HistoryComparison, diff schemadiff.Diff) Result {
	r := Result{
		Database:         database,
		MigrationHistory: history,
		SchemaDiff:       diff,
		Compatibility: Compatibility{
			Verdict:        CompatibilityUnknown,
			Reason:         "compatibility was not assessed: no existing-row observation was supplied",
			NotEstablished: []string{"whether an old consumer survives the change"},
			Classification: changeclass.Report{Database: string(database)},
		},
	}
	for _, e := range history.Entries {
		switch e.State {
		case migration.RepoPending:
			r.Findings = append(r.Findings, Finding{Kind: FindingPendingMigration, Migration: e.ID})
		case migration.RepoFailed:
			r.Findings = append(r.Findings, Finding{Kind: FindingFailedMigration, Migration: e.ID})
		case migration.RepoDiverged:
			r.Findings = append(r.Findings, Finding{Kind: FindingDivergedMigration, Migration: e.ID, Detail: "repository checksum differs from applied history"})
		case migration.RepoOrphanApplied:
			r.Findings = append(r.Findings, Finding{Kind: FindingOrphanApplied, Migration: e.ID})
		}
	}
	if len(diff.Changes) > 0 {
		r.Findings = append(r.Findings, Finding{Kind: FindingSchemaDrift, Detail: "actual physical schema differs from desired physical schema"})
	}
	return r
}

// WithCompatibility attaches a compatibility judgement to a reconciliation
// result. It is a method rather than a Build argument so a caller that cannot
// observe existing rows still gets a requirement to say so instead of an
// accidental "compatible".
func (r Result) WithCompatibility(compatibility Compatibility) Result {
	r.Compatibility = compatibility
	return r
}
