package adoption

import (
	"sort"

	"tei/internal/core"
	"tei/internal/database/physical"
	"tei/internal/ir"
	"tei/internal/releaseplan"
)

// StageSchemaVersion identifies the shape of one staged-adoption report. It is
// a separate report from the table and relation plans because it answers a
// different question: not "is this adopted" but "what stage of the migration is
// this existing object in".
const StageSchemaVersion = "tei.adoption.stages/v0"

// StageEntry walks one observed object from its current TEI coverage to the next
// migration stage. The stages are the ones this repository already uses for
// solution releases (expand, populate, transition, rollout, contract, verify);
// this package does not invent a second stage vocabulary.
//
// The mapping is deliberately conservative. A stage says only what the
// observation supports; it never claims a stage was executed.
type StageEntry struct {
	// Object is what the entry is about: a table or a relation, named the same
	// way the table and relation plans name it.
	Object string `json:"object"`
	// Aspect is "tables" or "relations", matching -aspect.
	Aspect string `json:"aspect"`
	// Coverage is the accepted-coverage state the table or relation plan
	// reported. It is copied, not re-derived.
	Coverage string `json:"coverage"`
	// Stage is the release-plan phase this object is currently in, or the phase
	// the next increment would begin. See StageMapping for why. It is empty when
	// the observation could not place the object: an unplaceable row carries no
	// stage rather than borrowing a phase whose meaning it does not have.
	Stage releaseplan.Phase `json:"stage,omitempty"`
	// NextStage is the phase after Stage, when one is reachable from this
	// observation alone. Empty when the entry cannot say.
	NextStage releaseplan.Phase `json:"nextStage,omitempty"`
	// Gate is what must be observed before NextStage can be entered. It is a
	// required-evidence sentence, not a pass.
	Gate string `json:"gate,omitempty"`
	// GateKind names the gate in a closed vocabulary, so a caller can test which
	// gate an entry is waiting on instead of matching prose.
	//
	// An entry that names a NextStage is waiting on its gate by construction: if
	// the gate were satisfied the object would already be in the next stage. So
	// this report does not carry a "gate met" boolean, which would always be
	// false and would invite a reader to treat it as a check that ran. What a
	// caller actually needs is whether re-reading the database could ever help,
	// which is GateNeedsOwnerDecision below.
	GateKind GateKind `json:"gateKind,omitempty"`
	// GateNeedsOwnerDecision is true when no catalog read can satisfy this gate.
	// A caller that sees it should stop re-reading and ask the Owner, because the
	// gate is a decision rather than an observation.
	GateNeedsOwnerDecision bool `json:"gateNeedsOwnerDecision"`
	// GateEvidence names the facts that would close this gate, so a caller knows
	// what to look for in a later observation. It is a description of the
	// condition, not a verdict: this report never says a gate is closed, because
	// the observation it came from is the one where the object was waiting.
	GateEvidence *GateEvidence `json:"gateEvidence,omitempty"`
	// CandidateDiagnostics are the codes the projection itself reported for
	// this table (no-candidate-key, dangling-foreign-key, and so on), carried
	// from the table plan. They are facts about the candidate, not findings
	// about the stage: the stage and the gate are decided without them, and a
	// caller reading them learns what the projection could not name, not that
	// the stage is wrong. Empty for relation entries, whose candidate is a
	// physical foreign key rather than a projected Data.
	CandidateDiagnostics []string `json:"candidateDiagnostics,omitempty"`
	// Reasons explains the stage in the order it was decided.
	Reasons []string `json:"reasons"`
}

// GateKind is the closed set of things that must be observed before an object
// can leave its current stage. It is a name, not a promise: an entry carries the
// kind so a caller can ask a specific question, and GateNeedsOwnerDecision says
// whether re-reading could ever answer it.
type GateKind string

const (
	// GateAcceptedDataAndMapping: an accepted Data and a Persistence Mapping
	// must both exist.
	GateAcceptedDataAndMapping GateKind = "accepted-data-and-mapping"
	// GateColumnsReconciled: the declared and observed columns must agree.
	GateColumnsReconciled GateKind = "columns-reconciled"
	// GateAcceptedBusinessKey: the Owner must name a business key.
	GateAcceptedBusinessKey GateKind = "accepted-business-key"
	// GateAcceptedRelationAndStorage: an accepted Relation and its relation
	// storage must both exist.
	GateAcceptedRelationAndStorage GateKind = "accepted-relation-and-storage"
	// GateAcceptedRelationDeclared: an accepted Data must declare the Relation.
	GateAcceptedRelationDeclared GateKind = "accepted-relation-declared"
	// GateRelationStored: the Mapping must store the relation.
	GateRelationStored GateKind = "relation-stored"
)

// gatesRequiringAnOwnerDecision reports whether only an Owner decision can
// satisfy a gate, so that re-reading the database will never close it.
//
// Only GateAcceptedBusinessKey qualifies: it asks whether a structural candidate
// is the business key, which is a decision about meaning. The other gates are
// all answerable by observation — writing a Mapping or relation storage, fixing
// a declaration that drifted, or declaring a Relation all change what the next
// read sees. A caller that re-reads after those gates can therefore advance,
// which is why this predicate is not "everything still waiting".
func gatesRequiringAnOwnerDecision(kind GateKind) bool {
	return kind == GateAcceptedBusinessKey
}

// GateKinds lists every gate in report order, so a consumer can enumerate the
// vocabulary without hard-coding it.
func GateKinds() []GateKind {
	return []GateKind{
		GateAcceptedDataAndMapping,
		GateColumnsReconciled,
		GateAcceptedBusinessKey,
		GateAcceptedRelationAndStorage,
		GateAcceptedRelationDeclared,
		GateRelationStored,
	}
}

// GateNeedsAnOwnerDecision reports whether only an Owner decision can satisfy
// the gate. It is the exported form of the rule this report applies, so a caller
// can ask the same question about a gate it received instead of duplicating the
// judgement.
func GateNeedsAnOwnerDecision(kind GateKind) bool {
	return gatesRequiringAnOwnerDecision(kind)
}

// StageTotals counts entries per stage. The counts sum to Entries.
type StageTotals struct {
	Entries    int `json:"entries"`
	Expand     int `json:"expand"`
	Populate   int `json:"populate"`
	Transition int `json:"transition"`
	Rollout    int `json:"rollout"`
	Contract   int `json:"contract"`
	// Unplaced counts the entries the observation could not place. They carry
	// no stage, so they are counted here rather than in a stage bucket: a
	// bucket named after a phase would read as a position the object has.
	Unplaced int `json:"unplaced"`
}

// StageReport is the whole staged-adoption answer for one observed schema.
type StageReport struct {
	SchemaVersion string           `json:"schemaVersion"`
	Effect        string           `json:"effect"`
	Database      core.CanonicalID `json:"database"`
	// ObservedFingerprint is the catalog read this report was computed from, so a
	// before/after comparison can say which two observations it answers for.
	ObservedFingerprint string `json:"observedFingerprint,omitempty"`
	// Entries covers every table and every foreign key in the observation, so a
	// caller can see the whole existing system in one list.
	Entries []StageEntry `json:"entries"`
	// Totals counts entries per stage, so a zero is visible.
	Totals StageTotals `json:"totals"`
	// StageMeaning states, for each stage, what this report means by it. The
	// words are the release plan's; the definitions are this report's reading of
	// them against an already-running system.
	StageMeaning []StageMeaning `json:"stageMeaning"`
	// AuthorityLimits states what this report is not.
	AuthorityLimits []string `json:"authorityLimits"`
}

// StageMeaning defines one stage as this report uses it.
type StageMeaning struct {
	Stage releaseplan.Phase `json:"stage"`
	Means string            `json:"means"`
	IsNot string            `json:"isNot"`
}

var stageAuthorityLimits = []string{
	"stage-report-is-read-only-and-does-not-change-the-world-database-or-source",
	"a-stage-is-a-position-in-the-plan-not-evidence-that-a-step-ran",
	"a-coverage-state-is-not-a-decision-to-migrate",
	"stage-labels-do-not-authorize-ddl-dml-or-owner-acceptance",
	"a-report-is-not-evidence-that-a-migration-was-applied",
}

// stageMeanings is the fixed reading of the release-plan phases for an
// already-running system. It is constant so a caller can test it and so the
// report's meaning does not vary with its input.
var stageMeanings = []StageMeaning{
	{
		Stage: releaseplan.PhaseExpand,
		Means: "the existing object is still only a physical fact, and the first step is to add TEI's declaration beside it without changing the running system",
		IsNot: "an expand change was applied, or the database was altered",
	},
	{
		Stage: releaseplan.PhasePopulate,
		Means: "TEI has the declaration and the remaining work is to fill the mapping or relation storage that makes it usable",
		IsNot: "data was backfilled or any row was written",
	},
	{
		Stage: releaseplan.PhaseTransition,
		Means: "both the existing system and TEI describe the object, and the next step is to reconcile the two descriptions before either is retired",
		IsNot: "the two sides were proven to agree",
	},
	{
		Stage: releaseplan.PhaseRollout,
		Means: "TEI's description is complete enough to serve a consumer, and the next step is widening who reads it",
		IsNot: "any consumer was switched over",
	},
	{
		Stage: releaseplan.PhaseContract,
		Means: "only retirement and cleanup remain for this object; no adoption step is outstanding",
		IsNot: "the old side was dropped or its data deleted",
	},
	{
		Stage: releaseplan.PhaseOther,
		Means: "the release plan accepts this phase for steps this report does not place, such as a step that belongs to another migration track",
		IsNot: "this report emits the phase; a coverage state never maps to it, and an object the observation could not place carries no stage at all",
	},
}

// BuildStages projects the table and relation plans onto the release-plan
// phases. It runs the same two computations the other aspects run, so there is
// one definition of coverage and no second reading of the World.
func BuildStages(w ir.World, observed physical.SchemaSnapshot) StageReport {
	tables := Build(w, observed)
	relations := BuildRelations(w, observed)

	out := StageReport{
		SchemaVersion:       StageSchemaVersion,
		Effect:              "read-only",
		Database:            tables.Database,
		ObservedFingerprint: tables.ObservedFingerprint,
		Entries:             []StageEntry{},
		StageMeaning:        append([]StageMeaning(nil), stageMeanings...),
		AuthorityLimits:     append([]string(nil), stageAuthorityLimits...),
	}
	for _, row := range tables.Tables {
		out.Entries = append(out.Entries, stageForTable(row))
	}
	for _, row := range relations.Relations {
		out.Entries = append(out.Entries, stageForRelation(row))
	}
	sort.SliceStable(out.Entries, func(i, j int) bool {
		if out.Entries[i].Aspect != out.Entries[j].Aspect {
			return out.Entries[i].Aspect < out.Entries[j].Aspect
		}
		return out.Entries[i].Object < out.Entries[j].Object
	})
	out.Totals = countStages(out.Entries)
	return out
}

// stageForTable maps one table's coverage to a stage.
//
// The reading: an unadopted table is at expand (declare it beside the running
// system). A declared-but-incomplete table is at populate (fill the mapping).
// Drift means both sides exist and disagree, which is transition. A complete
// table with a missing business key is still incomplete, so it stays at
// populate. A fully modelled table has no adoption step left, which is
// contract in the sense "only retirement remains" -- not "it was retired".
func stageForTable(row TableAdoption) StageEntry {
	entry := StageEntry{
		Object:   row.Table,
		Aspect:   "tables",
		Coverage: string(row.State),
		// The projection's own facts about the candidate travel with the
		// stage: a caller deciding whether to work on this table should see
		// what the projection itself could not name. They decide nothing.
		CandidateDiagnostics: append([]string(nil), row.CandidateDiagnostics...),
		Reasons:              []string{},
	}
	switch row.State {
	case CoverageCandidateOnly:
		entry.Stage = releaseplan.PhaseExpand
		entry.NextStage = releaseplan.PhasePopulate
		entry.Gate = "an accepted Data and a Persistence Mapping must exist before this table leaves expand"
		entry.GateKind = GateAcceptedDataAndMapping
		entry.GateNeedsOwnerDecision = gatesRequiringAnOwnerDecision(entry.GateKind)
		evidence := gateEvidenceFor(entry.GateKind)
		entry.GateEvidence = &evidence
		entry.Reasons = append(entry.Reasons, "nothing-accepted-claims-this-table")
	case CoverageMappedWithDrift:
		entry.Stage = releaseplan.PhaseTransition
		entry.NextStage = releaseplan.PhaseContract
		entry.Gate = "the declared and observed columns must be reconciled and the mapping re-read before this table leaves transition"
		entry.GateKind = GateColumnsReconciled
		entry.GateNeedsOwnerDecision = gatesRequiringAnOwnerDecision(entry.GateKind)
		evidence := gateEvidenceFor(entry.GateKind)
		entry.GateEvidence = &evidence
		entry.Reasons = append(entry.Reasons, "declared-and-observed-columns-disagree")
	case CoverageUnexplained:
		// No stage: the release-plan phases describe where an object is in a
		// migration, and this observation could not say. Placing it in a phase
		// would put a meaning on the row that the plan did not decide. The
		// coverage state already names the condition, and the next-actions
		// report reads it as "observe again".
		entry.Reasons = append(entry.Reasons, "coverage-could-not-be-decided")
	case CoverageModelled:
		if row.NextStep == StepAuthorCandidateKey {
			entry.Stage = releaseplan.PhasePopulate
			entry.NextStage = releaseplan.PhaseContract
			entry.Gate = "the Owner must name a business key before this table leaves populate"
			entry.GateKind = GateAcceptedBusinessKey
			entry.GateNeedsOwnerDecision = gatesRequiringAnOwnerDecision(entry.GateKind)
			evidence := gateEvidenceFor(entry.GateKind)
			entry.GateEvidence = &evidence
			// No catalog read can satisfy this gate; only an Owner decision can.
			entry.Reasons = append(entry.Reasons, "mapping-complete-but-no-accepted-business-key")
			return entry
		}
		entry.Stage = releaseplan.PhaseContract
		entry.Reasons = append(entry.Reasons, "no-adoption-step-remains-for-this-table")
	}
	return entry
}

// stageForRelation maps one relation's coverage to a stage.
func stageForRelation(row RelationAdoption) StageEntry {
	entry := StageEntry{
		Object:   row.FromTable + " -> " + row.ToTable,
		Aspect:   "relations",
		Coverage: string(row.State),
		Reasons:  []string{},
	}
	switch row.State {
	case RelationCandidateOnly:
		entry.Stage = releaseplan.PhaseExpand
		entry.NextStage = releaseplan.PhasePopulate
		entry.Gate = "an accepted Relation and its relation storage must exist before this relation leaves expand"
		entry.GateKind = GateAcceptedRelationAndStorage
		entry.GateNeedsOwnerDecision = gatesRequiringAnOwnerDecision(entry.GateKind)
		evidence := gateEvidenceFor(entry.GateKind)
		entry.GateEvidence = &evidence
		entry.Reasons = append(entry.Reasons, "physical-foreign-key-only")
	case RelationStoredNotAccepted:
		entry.Stage = releaseplan.PhasePopulate
		entry.NextStage = releaseplan.PhaseContract
		entry.Gate = "an accepted Data must declare this relation before it leaves populate"
		entry.GateKind = GateAcceptedRelationDeclared
		entry.GateNeedsOwnerDecision = gatesRequiringAnOwnerDecision(entry.GateKind)
		evidence := gateEvidenceFor(entry.GateKind)
		entry.GateEvidence = &evidence
		entry.Reasons = append(entry.Reasons, "stored-but-not-declared")
	case RelationAcceptedNotStored:
		entry.Stage = releaseplan.PhasePopulate
		entry.NextStage = releaseplan.PhaseContract
		entry.Gate = "the mapping must store the relation before it leaves populate"
		entry.GateKind = GateRelationStored
		entry.GateNeedsOwnerDecision = gatesRequiringAnOwnerDecision(entry.GateKind)
		evidence := gateEvidenceFor(entry.GateKind)
		entry.GateEvidence = &evidence
		entry.Reasons = append(entry.Reasons, "declared-but-not-stored")
	case RelationUnexplained:
		// No stage, for the same reason an undecidable table row carries none.
		entry.Reasons = append(entry.Reasons, "coverage-could-not-be-decided")
	case RelationModelled:
		entry.Stage = releaseplan.PhaseContract
		entry.Reasons = append(entry.Reasons, "no-adoption-step-remains-for-this-relation")
	}
	return entry
}

func countStages(entries []StageEntry) StageTotals {
	total := StageTotals{Entries: len(entries)}
	for _, entry := range entries {
		switch entry.Stage {
		case "":
			// No stage: the observation could not place the object. Counted so
			// the buckets account for every row instead of silently dropping it.
			total.Unplaced++
		case releaseplan.PhaseExpand:
			total.Expand++
		case releaseplan.PhasePopulate:
			total.Populate++
		case releaseplan.PhaseTransition:
			total.Transition++
		case releaseplan.PhaseRollout:
			total.Rollout++
		case releaseplan.PhaseContract:
			total.Contract++
		case releaseplan.PhaseVerify:
			// The report no longer emits this phase as a stage; a row that
			// carried it would be a defect in stageForTable/Relation, so it is
			// not counted into a bucket that would hide it.
			total.Unplaced++
		}
	}
	return total
}
