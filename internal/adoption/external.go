package adoption

import (
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/reacandidate"
)

// This file connects the plan to evidence that came from OUTSIDE the database:
// an analyzer's structural candidate set. The plan's own coverage answer comes
// from the World and the catalog; this adds "and here is what else has been
// observed about this table", so a reader does not conclude that an unadopted
// table has no evidence behind it.
//
// The connection is deliberately one-way and non-promoting. An external
// candidate never changes a coverage state, never satisfies a gate, and never
// becomes accepted meaning. It only adds a reference, in the same spirit as the
// owner handoff: this package points at evidence that already exists elsewhere
// instead of re-deriving it.

// ExternalEvidenceSchemaVersion identifies the shape of one evidence
// attachment.
const ExternalEvidenceSchemaVersion = "tei.adoption.external-evidence/v0"

// ExternalEvidenceState says how much external evidence names one observed
// table.
type ExternalEvidenceState string

const (
	// ExternalEvidenceNone means no external candidate refers to this table. That
	// is not a defect: most tables have no analyzer run against them.
	ExternalEvidenceNone ExternalEvidenceState = "none"
	// ExternalEvidencePresent means at least one external candidate refers to
	// this table, and the plan reports which ones.
	ExternalEvidencePresent ExternalEvidenceState = "present"
	// ExternalEvidenceAmbiguous means several external candidates claim the same
	// observed table. The plan reports the count and does not pick one, for the
	// same reason it does not pick between two Mappings.
	ExternalEvidenceAmbiguous ExternalEvidenceState = "ambiguous"
)

// ExternalEvidenceAttachment is one observed table's external evidence.
type ExternalEvidenceAttachment struct {
	// Table is the qualified observed table name.
	Table string `json:"table"`
	// State is how much external evidence names it.
	State ExternalEvidenceState `json:"state"`
	// Candidates lists the external candidate IDs that refer to this table, in
	// the candidate set's own order. They are references: resolving one means
	// reading the candidate set, which this report does not copy.
	Candidates []string `json:"candidates,omitempty"`
	// CandidateKinds lists the kinds of those candidates, once each, sorted.
	CandidateKinds []string `json:"candidateKinds,omitempty"`
	// Reasons explains the state in the order it was decided.
	Reasons []string `json:"reasons"`
}

// ExternalEvidenceReport is the whole attachment for one observation.
type ExternalEvidenceReport struct {
	SchemaVersion string           `json:"schemaVersion"`
	Effect        string           `json:"effect"`
	Database      core.CanonicalID `json:"database"`
	// CandidateSetFingerprint is the set's own fingerprint, so the attachment can
	// be matched to the intake it came from.
	CandidateSetFingerprint string `json:"candidateSetFingerprint,omitempty"`
	// EvidenceID is the external evidence the candidate set was read from.
	EvidenceID string `json:"evidenceId,omitempty"`
	// Tables holds one row per observed table, including tables with no evidence,
	// so a zero is visible rather than omitted.
	Tables []ExternalEvidenceAttachment `json:"tables"`
	// Unmatched lists external candidates whose external identity does not name an
	// observed table. They are reported, not dropped: the candidate and the
	// catalog disagree about what exists.
	Unmatched []string `json:"unmatched,omitempty"`
	// Totals counts observed tables per state.
	Totals ExternalEvidenceTotals `json:"totals"`
	// AuthorityLimits states what this attachment is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

// ExternalEvidenceTotals counts observed tables per evidence state.
type ExternalEvidenceTotals struct {
	Tables    int `json:"tables"`
	None      int `json:"none"`
	Present   int `json:"present"`
	Ambiguous int `json:"ambiguous"`
}

var externalEvidenceAuthorityLimits = []string{
	"external-evidence-report-is-read-only-and-attaches-evidence-it-does-not-accept",
	"an-external-candidate-is-not-accepted-meaning",
	"an-external-candidate-does-not-change-a-coverage-state-or-satisfy-a-gate",
	"a-matching-name-is-not-evidence-that-the-candidate-describes-this-table",
	"attaching-evidence-is-not-evidence-that-a-migration-was-applied",
}

// AttachExternalEvidence reports, per observed table, which external structural
// candidates refer to it. The match is on the external identity naming the
// observed table: a candidate whose ExternalIdentity equals the qualified table
// name, or the unqualified name when the snapshot resolves it uniquely.
//
// A name match is only a pointer. The candidate's own facts stay with the
// candidate set; this report does not copy or re-derive them.
func AttachExternalEvidence(
	observed physical.SchemaSnapshot,
	set reacandidate.CandidateSet,
) ExternalEvidenceReport {
	normalized := observed.Normalize()
	out := ExternalEvidenceReport{
		SchemaVersion:           ExternalEvidenceSchemaVersion,
		Effect:                  "read-only",
		Database:                normalized.Database,
		CandidateSetFingerprint: set.Fingerprint,
		EvidenceID:              set.Attempt.EvidenceID,
		Tables:                  []ExternalEvidenceAttachment{},
		AuthorityLimits:         append([]string(nil), externalEvidenceAuthorityLimits...),
	}

	// Index candidates by the observed table their external identity names.
	byTable := map[string][]reacandidate.StructureCandidate{}
	var unmatched []string
	for _, candidate := range set.Candidates {
		table, ok := resolveExternalIdentity(normalized, candidate.Facts.ExternalIdentity)
		if !ok {
			unmatched = append(unmatched, candidate.CandidateID)
			continue
		}
		byTable[table] = append(byTable[table], candidate)
	}
	sort.Strings(unmatched)
	out.Unmatched = unmatched

	for _, table := range normalized.Tables {
		name := table.QualifiedName()
		candidates := byTable[name]
		row := ExternalEvidenceAttachment{
			Table:   name,
			Reasons: []string{},
		}
		switch len(candidates) {
		case 0:
			row.State = ExternalEvidenceNone
			row.Reasons = append(row.Reasons, "no-external-candidate-names-this-table")
			row.Reasons = append(row.Reasons, "absence-of-evidence-is-not-evidence-of-absence")
		case 1:
			row.State = ExternalEvidencePresent
			row.Candidates = []string{candidates[0].CandidateID}
			row.CandidateKinds = []string{candidates[0].Kind}
			row.Reasons = append(row.Reasons, "one-external-candidate-names-this-table")
		default:
			row.State = ExternalEvidenceAmbiguous
			row.Candidates = make([]string, 0, len(candidates))
			for _, candidate := range candidates {
				row.Candidates = append(row.Candidates, candidate.CandidateID)
			}
			row.Reasons = append(row.Reasons, "several-external-candidates-name-this-table")
			row.Reasons = append(row.Reasons, "the-report-does-not-choose-between-them")
		}
		row.CandidateKinds = sortedKinds(candidates)
		out.Tables = append(out.Tables, row)
	}
	out.Totals = countExternalEvidence(out.Tables)
	return out
}

// resolveExternalIdentity maps an external identity onto a qualified observed
// table name. It accepts the qualified name directly, or an unqualified name the
// snapshot resolves uniquely. Anything else is unmatched rather than guessed.
func resolveExternalIdentity(observed physical.SchemaSnapshot, identity string) (string, bool) {
	identity = strings.TrimSpace(identity)
	if identity == "" {
		return "", false
	}
	if table, ok := observed.Table(identity); ok {
		return table.QualifiedName(), true
	}
	return "", false
}

// sortedKinds returns the distinct candidate kinds, sorted.
func sortedKinds(candidates []reacandidate.StructureCandidate) []string {
	seen := map[string]bool{}
	var out []string
	for _, candidate := range candidates {
		if seen[candidate.Kind] {
			continue
		}
		seen[candidate.Kind] = true
		out = append(out, candidate.Kind)
	}
	sort.Strings(out)
	return out
}

func countExternalEvidence(rows []ExternalEvidenceAttachment) ExternalEvidenceTotals {
	total := ExternalEvidenceTotals{Tables: len(rows)}
	for _, row := range rows {
		switch row.State {
		case ExternalEvidenceNone:
			total.None++
		case ExternalEvidencePresent:
			total.Present++
		case ExternalEvidenceAmbiguous:
			total.Ambiguous++
		}
	}
	return total
}

// AttachExternalEvidenceToPlan is the convenience shape: it runs the plan and
// the attachment over the same inputs, so both describe the same observation.
func AttachExternalEvidenceToPlan(
	w ir.World,
	observed physical.SchemaSnapshot,
	set reacandidate.CandidateSet,
) (Plan, ExternalEvidenceReport) {
	return Build(w, observed), AttachExternalEvidence(observed, set)
}
