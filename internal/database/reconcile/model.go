package reconcile

import (
	"fmt"
	"sort"
	"strings"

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
	// FindingHistoryFromAnotherServer reports that the record does not come
	// from the database this connection reached. A history carried over from
	// another server describes a different database's past, so comparing it
	// with this Workspace says nothing about this database until a person
	// decides which record is authoritative.
	FindingHistoryFromAnotherServer FindingKind = "history-from-another-server"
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

// WithHistoryServer reports when the record being compared does not come from
// the server this connection reached. The recorded identities are what the
// history rows say; observed is what the session reports. An empty observation
// (a Unix socket, or a history file that was never written by a connection)
// proves nothing, so nothing is claimed then; so does an empty record.
//
// The result keeps the comparison it already holds — a caller may still want
// the states — but the finding says the states describe another database's
// past, and names both servers so a person can tell which one to trust. This is
// a fact, not a refusal: comparing a restored copy's record against this
// Workspace is a legitimate read, and refusing it would hide the states the
// caller asked for.
//
// It is a package function rather than a method so the reachability
// measurement in tools/reference-declared-mechanism-wiring can follow the call
// from cmd/tei: that walk resolves package-qualified calls, not methods on a
// value, so an exported method here would be reported as a dead declaration
// even though the CLI calls it.
func WithHistoryServer(r Result, recorded []string, observed string) Result {
	if observed == "" {
		return r
	}
	seen := map[string]bool{}
	var others []string
	for _, identity := range recorded {
		identity = strings.TrimSpace(identity)
		if identity == "" || identity == observed || seen[identity] {
			continue
		}
		seen[identity] = true
		others = append(others, identity)
	}
	if len(others) == 0 {
		return r
	}
	sort.Strings(others)
	r.Findings = append(r.Findings, Finding{
		Kind: FindingHistoryFromAnotherServer,
		Detail: fmt.Sprintf("migration history was recorded on server %s, but this connection reached %s: the record describes another database's past",
			strings.Join(others, ", "), observed),
	})
	return r
}
