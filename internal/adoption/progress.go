package adoption

import (
	"sort"

	"tei/internal/core"
	"tei/internal/releaseplan"
)

// ProgressSchemaVersion identifies the shape of one before/after comparison.
// It is separate from the plan versions because it versions the comparison, not
// the observation.
const ProgressSchemaVersion = "tei.adoption.progress/v0"

// ProgressMovement is how one object's coverage changed between two plans.
type ProgressMovement string

const (
	// ProgressAdvanced means the coverage state moved to a strictly later stage.
	ProgressAdvanced ProgressMovement = "advanced"
	// ProgressRegressed means the coverage state moved to an earlier stage, or a
	// modelled object stopped being modelled. A system that regressed is not
	// making progress even if the totals look fine.
	ProgressRegressed ProgressMovement = "regressed"
	// ProgressUnchanged means the state is the same in both plans.
	ProgressUnchanged ProgressMovement = "unchanged"
	// ProgressAppeared means the object is only in the later plan.
	ProgressAppeared ProgressMovement = "appeared"
	// ProgressDisappeared means the object is only in the earlier plan. It is
	// reported rather than treated as progress: a table that vanished from the
	// catalog may have been dropped, or the second read may have failed to see
	// it, and those are different facts.
	ProgressDisappeared ProgressMovement = "disappeared"
	// ProgressIncomparable means the two plans cannot be compared for this
	// object: different databases, or different aspects.
	ProgressIncomparable ProgressMovement = "incomparable"
)

// ProgressEntry is one object's before/after relationship.
type ProgressEntry struct {
	// Object is the table or relation, named the way the aspect names it.
	Object string `json:"object"`
	// Aspect is "tables" or "relations".
	Aspect string `json:"aspect"`
	// Before and After are the coverage states, empty when the object is absent
	// from that plan.
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	// BeforeStage and AfterStage are the release-plan stages, empty when absent.
	BeforeStage releaseplan.Phase `json:"beforeStage,omitempty"`
	AfterStage  releaseplan.Phase `json:"afterStage,omitempty"`
	// Movement is how the object changed.
	Movement ProgressMovement `json:"movement"`
	// Reasons explains the movement, in the order it was decided.
	Reasons []string `json:"reasons"`
}

// ProgressTotals counts entries per movement. The counts sum to Entries.
type ProgressTotals struct {
	Entries      int `json:"entries"`
	Advanced     int `json:"advanced"`
	Regressed    int `json:"regressed"`
	Unchanged    int `json:"unchanged"`
	Appeared     int `json:"appeared"`
	Disappeared  int `json:"disappeared"`
	Incomparable int `json:"incomparable"`
}

// ProgressReport is the comparison of two observations of the same database.
type ProgressReport struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// Database is the database both plans describe.
	Database core.CanonicalID `json:"database"`
	// BeforeFingerprint and AfterFingerprint are the catalog reads compared, so
	// a caller can tell which two observations this answers for.
	BeforeFingerprint string `json:"beforeFingerprint,omitempty"`
	AfterFingerprint  string `json:"afterFingerprint,omitempty"`
	// Entries covers every object seen in either plan.
	Entries []ProgressEntry `json:"entries"`
	// Totals counts entries per movement.
	Totals ProgressTotals `json:"totals"`
	// AuthorityLimits states what this comparison is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

var progressAuthorityLimits = []string{
	"progress-report-is-read-only-and-compares-two-observations-only",
	"a-movement-is-a-change-in-what-tei-holds-not-proof-a-step-ran",
	"an-advanced-object-is-not-an-accepted-migration",
	"a-disappeared-object-is-not-evidence-that-it-was-dropped",
	"touching-neither-database-nor-source-is-how-this-stays-a-report",
}

// stageRank orders the release-plan phases for comparison. A later number is a
// later stage. PhaseVerify and PhaseOther are not on the line: they mean "this
// report could not place the object", so they compare as incomparable rather
// than as early or late.
func stageRank(phase releaseplan.Phase) (int, bool) {
	switch phase {
	case releaseplan.PhaseExpand:
		return 0, true
	case releaseplan.PhasePopulate:
		return 1, true
	case releaseplan.PhaseTransition:
		return 2, true
	case releaseplan.PhaseRollout:
		return 3, true
	case releaseplan.PhaseContract:
		return 4, true
	}
	return 0, false
}

// BuildProgress compares two stage reports of the same database. It takes the
// reports rather than the Worlds and snapshots because the caller already had to
// read both; recomputing here would let the comparison disagree with what each
// plan said.
//
// A comparison of different databases is reported as incomparable per object
// rather than silently producing zeros.
func BuildProgress(before, after StageReport) ProgressReport {
	out := ProgressReport{
		SchemaVersion:     ProgressSchemaVersion,
		Effect:            "read-only",
		Database:          after.Database,
		BeforeFingerprint: before.ObservedFingerprint,
		AfterFingerprint:  after.ObservedFingerprint,
		Entries:           []ProgressEntry{},
		AuthorityLimits:   append([]string(nil), progressAuthorityLimits...),
	}
	beforeIndex := indexStageEntries(before)
	afterIndex := indexStageEntries(after)

	keys := make([]string, 0, len(beforeIndex)+len(afterIndex))
	seen := map[string]bool{}
	for key := range beforeIndex {
		keys = append(keys, key)
		seen[key] = true
	}
	for key := range afterIndex {
		if !seen[key] {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)

	sameDatabase := before.Database == after.Database
	for _, key := range keys {
		beforeEntry, inBefore := beforeIndex[key]
		afterEntry, inAfter := afterIndex[key]
		out.Entries = append(out.Entries, compareStageEntry(
			key, beforeEntry, inBefore, afterEntry, inAfter, sameDatabase))
	}
	out.Totals = countProgress(out.Entries)
	return out
}

// indexStageEntries keys stage entries by aspect and object.
func indexStageEntries(report StageReport) map[string]StageEntry {
	out := map[string]StageEntry{}
	for _, entry := range report.Entries {
		out[entry.Aspect+"\x00"+entry.Object] = entry
	}
	return out
}

// compareStageEntry decides one object's movement.
func compareStageEntry(
	key string,
	before StageEntry, inBefore bool,
	after StageEntry, inAfter bool,
	sameDatabase bool,
) ProgressEntry {
	aspect, object := splitStageKey(key)
	out := ProgressEntry{
		Object:  object,
		Aspect:  aspect,
		Reasons: []string{},
	}
	if inBefore {
		out.Before = before.Coverage
		out.BeforeStage = before.Stage
	}
	if inAfter {
		out.After = after.Coverage
		out.AfterStage = after.Stage
	}

	// A different database means the two observations are not of the same thing,
	// so no per-object movement is meaningful.
	if !sameDatabase {
		out.Movement = ProgressIncomparable
		out.Reasons = append(out.Reasons, "the-two-plans-describe-different-databases")
		return out
	}
	// An aspect mismatch inside one database would mean the caller compared a
	// table report with a relation report; the object names would collide.
	if inBefore && inAfter && before.Aspect != after.Aspect {
		out.Movement = ProgressIncomparable
		out.Reasons = append(out.Reasons, "the-two-entries-describe-different-aspects")
		return out
	}

	switch {
	case !inBefore && inAfter:
		out.Movement = ProgressAppeared
		out.Reasons = append(out.Reasons, "the-object-appears-only-in-the-later-observation")
		return out
	case inBefore && !inAfter:
		out.Movement = ProgressDisappeared
		out.Reasons = append(out.Reasons, "the-object-appears-only-in-the-earlier-observation")
		out.Reasons = append(out.Reasons, "a-missing-object-is-not-evidence-it-was-dropped")
		return out
	}

	beforeRank, beforeOnLine := stageRank(before.Stage)
	afterRank, afterOnLine := stageRank(after.Stage)
	if !beforeOnLine || !afterOnLine {
		// verify/other means the report could not place the object, which is not
		// an early stage and not a late one.
		if before.Stage == after.Stage {
			out.Movement = ProgressUnchanged
			out.Reasons = append(out.Reasons, "the-object-could-not-be-placed-in-either-observation")
			return out
		}
		out.Movement = ProgressIncomparable
		out.Reasons = append(out.Reasons, "at-least-one-observation-could-not-place-the-object")
		return out
	}
	switch {
	case afterRank > beforeRank:
		out.Movement = ProgressAdvanced
		out.Reasons = append(out.Reasons, "the-stage-moved-to-a-later-phase")
	case afterRank < beforeRank:
		out.Movement = ProgressRegressed
		out.Reasons = append(out.Reasons, "the-stage-moved-to-an-earlier-phase")
		out.Reasons = append(out.Reasons, "a-regression-is-reported-not-treated-as-progress")
	default:
		out.Movement = ProgressUnchanged
		out.Reasons = append(out.Reasons, "the-stage-is-the-same-in-both-observations")
	}
	return out
}

func splitStageKey(key string) (aspect, object string) {
	for i := 0; i < len(key); i++ {
		if key[i] == 0 {
			return key[:i], key[i+1:]
		}
	}
	return "", key
}

func countProgress(entries []ProgressEntry) ProgressTotals {
	total := ProgressTotals{Entries: len(entries)}
	for _, entry := range entries {
		switch entry.Movement {
		case ProgressAdvanced:
			total.Advanced++
		case ProgressRegressed:
			total.Regressed++
		case ProgressUnchanged:
			total.Unchanged++
		case ProgressAppeared:
			total.Appeared++
		case ProgressDisappeared:
			total.Disappeared++
		case ProgressIncomparable:
			total.Incomparable++
		}
	}
	return total
}
