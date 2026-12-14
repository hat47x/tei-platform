package reconcile

import (
	"strings"

	"tei/internal/database/changeclass"
	"tei/internal/database/schemadiff"
	"tei/internal/releaseplan"
)

// CompatibilityVerdict is the answer to one question: if this schema change is
// applied, can a reader or a writer built before it keep working?
//
// It is separate from the database-contract compatibility that
// internal/database/release reports. That one compares declared contract
// versions; this one reads the physical changes and what an old consumer would
// meet. A database can be contract-compatible and still break an old reader by
// dropping a column.
type CompatibilityVerdict string

const (
	// CompatibilityCompatible means every change is additive: an old reader
	// and an old writer keep working, and no existing row needs writing.
	CompatibilityCompatible CompatibilityVerdict = "compatible"
	// CompatibilityNeedsDataMigration means no change removes what an old
	// consumer uses, but some change needs existing rows written before it can
	// hold. Applying it halfway leaves the database in a state neither the old
	// nor the new consumer expects.
	CompatibilityNeedsDataMigration CompatibilityVerdict = "needs-data-migration"
	// CompatibilityBreaksOldConsumers means at least one change removes or
	// replaces something an old reader or writer uses.
	CompatibilityBreaksOldConsumers CompatibilityVerdict = "breaks-old-consumers"
	// CompatibilityUnknown means at least one change could not be judged, and
	// no worse verdict was found. Unknown is never reported as compatible.
	CompatibilityUnknown CompatibilityVerdict = "unknown"
	// CompatibilityNoChanges means the diff was empty, so there is nothing to
	// be incompatible about.
	CompatibilityNoChanges CompatibilityVerdict = "no-changes"
)

// CompatibilityVerdicts lists every verdict in report order, from the least to
// the most demanding.
var CompatibilityVerdicts = []CompatibilityVerdict{
	CompatibilityNoChanges, CompatibilityCompatible, CompatibilityNeedsDataMigration,
	CompatibilityBreaksOldConsumers, CompatibilityUnknown,
}

func (v CompatibilityVerdict) Valid() bool {
	for _, valid := range CompatibilityVerdicts {
		if v == valid {
			return true
		}
	}
	return false
}

// Compatibility is the schema-compatibility half of a reconciliation result.
type Compatibility struct {
	Verdict CompatibilityVerdict `json:"verdict"`
	// Reason states which change produced the verdict, so an operator does not
	// have to search the classification to find the blocking one.
	Reason string `json:"reason,omitempty"`
	// Classification is the per-change judgement. It is kept whole rather than
	// summarised into counts, because "three contract changes" does not say
	// which column an old reader will miss.
	Classification changeclass.Report `json:"classification"`
	// NotEstablished states what this verdict does not answer. A compatibility
	// verdict is exactly the kind of answer that is read too broadly.
	NotEstablished []string `json:"notEstablished"`
}

// BuildCompatibility judges a diff's changes and states the verdict.
//
// The verdict is the worst verdict any single change produces, because one
// breaking change breaks the old consumer whatever the other changes do. The
// ordering is fixed in CompatibilityVerdicts so two readers cannot disagree
// about which of two findings is worse.
func BuildCompatibility(diff schemadiff.Diff, facts changeclass.Facts) Compatibility {
	report := changeclass.Classify(diff, facts)
	out := Compatibility{
		Classification: report,
		NotEstablished: []string{
			"whether an old consumer exists, is deployed or still runs: no consumer inventory is read",
			"whether the migration was applied, and whether it succeeded",
			"whether the change is wanted: accepted meaning is not read here",
			"database-contract compatibility, which internal/database/release reports separately from declared contract versions",
		},
	}
	if len(report.Assessments) == 0 {
		out.Verdict = CompatibilityNoChanges
		out.Reason = "the desired and actual physical schemas declare the same structure"
		return out
	}
	out.Verdict = CompatibilityCompatible
	out.Reason = "every change is additive for a reader or writer built before it"

	for _, assessment := range report.Assessments {
		switch verdictFor(assessment) {
		case CompatibilityBreaksOldConsumers:
			out.Verdict = CompatibilityBreaksOldConsumers
			out.Reason = describeBreak(assessment)
			return out
		case CompatibilityNeedsDataMigration:
			if out.Verdict == CompatibilityCompatible || out.Verdict == CompatibilityNeedsDataMigration {
				out.Verdict = CompatibilityNeedsDataMigration
				out.Reason = describeDataWork(assessment)
			}
		case CompatibilityUnknown:
			if out.Verdict == CompatibilityCompatible {
				out.Verdict = CompatibilityUnknown
				out.Reason = describeUnknown(assessment)
			}
		}
	}
	return out
}

func verdictFor(assessment changeclass.Assessment) CompatibilityVerdict {
	if assessment.Class == releaseplan.ChangeClassContract {
		return CompatibilityBreaksOldConsumers
	}
	if assessment.Class == releaseplan.ChangeClassUndetermined {
		return CompatibilityUnknown
	}
	if assessment.DataMigration == changeclass.DataMigrationRequired {
		return CompatibilityNeedsDataMigration
	}
	return CompatibilityCompatible
}

func describeBreak(assessment changeclass.Assessment) string {
	change := assessment.Change
	return strings.TrimSpace(string(change.Kind)) + " on " + strings.TrimSpace(change.Table) +
		" removes or replaces structure an old consumer uses: " + assessment.Reason
}

func describeDataWork(assessment changeclass.Assessment) string {
	change := assessment.Change
	return strings.TrimSpace(string(change.Kind)) + " on " + strings.TrimSpace(change.Table) +
		" needs existing rows written before it can hold: " + assessment.Reason
}

func describeUnknown(assessment changeclass.Assessment) string {
	change := assessment.Change
	return strings.TrimSpace(string(change.Kind)) + " on " + strings.TrimSpace(change.Table) +
		" was not judged: " + assessment.Reason
}

// BlockingChanges lists the changes that produce the compatibility verdict, in
// diff order, so an operator can act on exactly those.
func (c Compatibility) BlockingChanges() []changeclass.Assessment {
	var out []changeclass.Assessment
	for _, assessment := range c.Classification.Assessments {
		if verdictFor(assessment) != CompatibilityCompatible {
			out = append(out, assessment)
		}
	}
	return out
}

// ReleasePhases lists the distinct release phases the changes belong to, in
// Phase report order. It answers "what order must this be applied in" without
// pretending to produce an execution plan.
func (c Compatibility) ReleasePhases() []releaseplan.Phase {
	seen := map[releaseplan.Phase]bool{}
	for _, assessment := range c.Classification.Assessments {
		seen[assessment.Class.Phase()] = true
	}
	var out []releaseplan.Phase
	for _, phase := range releaseplan.Phases {
		if seen[phase] {
			out = append(out, phase)
		}
	}
	return out
}
