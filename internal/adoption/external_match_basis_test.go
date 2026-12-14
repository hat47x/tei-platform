package adoption_test

import (
	"testing"

	"tei/internal/adoption"
	"tei/internal/database/physical"
	"tei/internal/reacandidate"
)

// observedTwoSchemaTables is a snapshot with two tables: one that a candidate
// names by its qualified name, and one that a candidate names only by an
// unqualified name the snapshot resolves uniquely.
func observedTwoSchemaTables() physical.SchemaSnapshot {
	return physical.SchemaSnapshot{
		Database: "legacy",
		Tables: []physical.Table{
			{
				Schema: "main", Name: "orders", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "order_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
				},
				PrimaryKey: []string{"order_id"},
			},
			{
				Schema: "main", Name: "notes", Kind: physical.TableKindTable,
				Columns: []physical.Column{
					{Name: "note_id", PhysicalType: "INTEGER", Nullable: false, Ordinal: 1},
				},
				PrimaryKey: []string{"note_id"},
			},
		},
	}
}

// candidateSetWithBothBases is an analyzer output over the same system: one
// candidate whose external identity is the qualified table name, and one whose
// external identity is the unqualified name.
func candidateSetWithBothBases() reacandidate.CandidateSet {
	set := reacandidate.CandidateSet{
		SchemaVersion: "tei.rea.candidate-set/v0",
		Effect:        reacandidate.EffectReadOnly,
		Attempt: reacandidate.AttemptProvenance{
			EvidenceID: "evidence-bases-1",
			Operation:  "analyze",
			Provider:   reacandidate.ProviderDescriptor{ID: "legacy-analyzer", Version: "1.0.0"},
		},
		Candidates: []reacandidate.StructureCandidate{
			{
				CandidateID: "candidate-qualified",
				Kind:        reacandidate.CandidateKindDataElement,
				Facts: reacandidate.StructuralFacts{
					ExternalOccurrenceID: "occurrence-qualified",
					ExternalIdentity:     "main.orders",
				},
				ReviewStatus: reacandidate.ReviewStatusRequiresOwner,
				Resolution:   reacandidate.ResolutionUnresolved,
			},
			{
				CandidateID: "candidate-unqualified",
				Kind:        reacandidate.CandidateKindDataElement,
				Facts: reacandidate.StructuralFacts{
					ExternalOccurrenceID: "occurrence-unqualified",
					ExternalIdentity:     "notes",
				},
				ReviewStatus: reacandidate.ReviewStatusRequiresOwner,
				Resolution:   reacandidate.ResolutionUnresolved,
			},
		},
		Qualification:   "candidate-only",
		AuthorityLimits: reacandidate.CandidateAuthorityLimits(),
	}
	set.Fingerprint = reacandidate.SetFingerprint(set)
	return set
}

// TestEveryAttachedCandidateStatesItsMatchBasis fixes the acceptance the
// correspondence issue asks for: the basis a correspondence rests on is part of
// the answer, because a match on a qualified name and one on an unqualified
// name the snapshot happened to resolve uniquely are different strengths of
// evidence. A row that lists candidates without saying why they were matched
// cannot be weighed.
func TestEveryAttachedCandidateStatesItsMatchBasis(t *testing.T) {
	report := adoption.AttachExternalEvidence(observedTwoSchemaTables(), candidateSetWithBothBases())

	byTable := map[string]adoption.ExternalEvidenceAttachment{}
	for _, row := range report.Tables {
		byTable[row.Table] = row
	}

	// The qualified-name match names its basis, and the identity it was tested
	// against is carried verbatim.
	orders, ok := byTable["main.orders"]
	if !ok {
		t.Fatalf("main.orders missing: %v", report.Tables)
	}
	if orders.State != adoption.ExternalEvidencePresent {
		t.Fatalf("orders state=%q", orders.State)
	}
	if len(orders.Matches) != 1 {
		t.Fatalf("orders matches=%d, want 1", len(orders.Matches))
	}
	match := orders.Matches[0]
	if match.CandidateID != "candidate-qualified" {
		t.Fatalf("candidate=%q", match.CandidateID)
	}
	if match.ExternalIdentity != "main.orders" {
		t.Fatalf("externalIdentity=%q, want the name the candidate carries", match.ExternalIdentity)
	}
	if match.MatchBasis != adoption.MatchBasisQualifiedName {
		t.Fatalf("matchBasis=%q, want qualified-table-name", match.MatchBasis)
	}
	if len(orders.Candidates) != len(orders.Matches) {
		t.Fatalf("candidates=%d but matches=%d; every candidate needs exactly one match entry",
			len(orders.Candidates), len(orders.Matches))
	}

	// The unqualified-name match names its own basis, which is weaker and
	// must be distinguishable from the qualified one.
	notes, ok := byTable["main.notes"]
	if !ok {
		t.Fatalf("main.notes missing: %v", report.Tables)
	}
	if notes.State != adoption.ExternalEvidencePresent {
		t.Fatalf("notes state=%q", notes.State)
	}
	if len(notes.Matches) != 1 {
		t.Fatalf("notes matches=%d, want 1", len(notes.Matches))
	}
	if notes.Matches[0].MatchBasis != adoption.MatchBasisUnqualifiedName {
		t.Fatalf("matchBasis=%q, want unqualified-table-name", notes.Matches[0].MatchBasis)
	}
	if notes.Matches[0].ExternalIdentity != "notes" {
		t.Fatalf("externalIdentity=%q, want the unqualified name the candidate carries", notes.Matches[0].ExternalIdentity)
	}
}

// TestAnUnmatchedCandidateNamesNoBasis keeps the negative: a candidate whose
// identity names no observed table is reported as unmatched, and no row invents
// a basis for it. Guessing a basis would turn a disagreement about what exists
// into a claim.
func TestAnUnmatchedCandidateNamesNoBasis(t *testing.T) {
	set := candidateSetWithBothBases()
	set.Candidates = append(set.Candidates, reacandidate.StructureCandidate{
		CandidateID: "candidate-ghost",
		Kind:        reacandidate.CandidateKindDataElement,
		Facts: reacandidate.StructuralFacts{
			ExternalOccurrenceID: "occurrence-ghost",
			ExternalIdentity:     "main.ghost_table",
		},
		ReviewStatus: reacandidate.ReviewStatusRequiresOwner,
		Resolution:   reacandidate.ResolutionUnresolved,
	})
	set.Fingerprint = reacandidate.SetFingerprint(set)

	report := adoption.AttachExternalEvidence(observedTwoSchemaTables(), set)
	if len(report.Unmatched) != 1 || report.Unmatched[0] != "candidate-ghost" {
		t.Fatalf("unmatched=%v, want [candidate-ghost]", report.Unmatched)
	}
	for _, row := range report.Tables {
		for _, match := range row.Matches {
			if match.CandidateID == "candidate-ghost" {
				t.Fatalf("an unmatched candidate was attached to %s with basis %q", row.Table, match.MatchBasis)
			}
		}
	}
}

// TestTheMatchBasisVocabularyIsClosed pins the two-basis vocabulary: a reader
// filtering on the basis names gets exactly these, and a third basis appearing
// would mean the match rule grew without the contract saying so.
func TestTheMatchBasisVocabularyIsClosed(t *testing.T) {
	report := adoption.AttachExternalEvidence(observedTwoSchemaTables(), candidateSetWithBothBases())
	allowed := map[string]bool{
		adoption.MatchBasisQualifiedName:   true,
		adoption.MatchBasisUnqualifiedName: true,
	}
	for _, row := range report.Tables {
		for _, match := range row.Matches {
			if !allowed[match.MatchBasis] {
				t.Fatalf("matchBasis=%q is outside the closed vocabulary", match.MatchBasis)
			}
		}
		for _, reason := range row.Reasons {
			if len(reason) > 17 && reason[:17] == "the-match-rests-on" {
				basis := reason[len("the-match-rests-on:"):]
				if !allowed[basis] {
					t.Fatalf("reason names basis %q, which is outside the closed vocabulary", basis)
				}
			}
		}
	}
}
