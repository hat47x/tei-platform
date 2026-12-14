// Package adoption builds a read-only picture of how much of one existing
// database is already expressed in a TEI World, and which concrete increments
// would move it further toward TEI without changing anything today.
//
// The package answers one question per observed physical table:
//
//	is the table described by accepted semantic Data through a Persistence
//	Mapping (modelled), does the mapping disagree with the catalog (drift),
//	would a projection of the physical catalog describe it (candidate), or
//	can the plan not decide?
//
//	what is the smallest next increment: author the business key, map the
//	Data, review the projected candidate, or reconcile the mapping?
//
// It never writes a Source, a database or the World. A candidate is a projection
// of the physical catalog, not accepted meaning, and a matching table name is
// not an Owner decision. Every row carries the reasons it has the value it has,
// because "not modelled" and "not read" are different facts.
//
// Coexistence is the organising idea: an existing system is adopted one table at
// a time, tables already modelled keep their mapping unchanged, and tables the
// plan does not cover keep working exactly as they do today.
package adoption

import (
	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
)

// PlanSchemaVersion identifies the shape of one adoption plan. The version
// describes the report, not the World or the database it was computed from.
const PlanSchemaVersion = "tei.adoption.plan/v0"

// CoverageState is how much of one observed physical table TEI holds in accepted
// form. It is deliberately about accepted meaning only: a derived candidate
// never raises the state, because a candidate is evidence, not a decision.
type CoverageState string

const (
	// CoverageModelled means exactly one Mapping claims this table, its target
	// Data is accepted in the World, and the mapped columns are the columns the
	// catalog observed.
	CoverageModelled CoverageState = "modelled"
	// CoverageMappedWithDrift means a Mapping claims this table but the declared
	// columns and the observed columns differ. Either the declaration is stale
	// or the schema moved; either way TEI's own declaration is not current.
	CoverageMappedWithDrift CoverageState = "mapped-with-drift"
	// CoverageCandidateOnly means nothing accepted claims this table, but a
	// projection of the physical catalog could describe it. This is the normal
	// starting state of an existing table and is not a defect.
	CoverageCandidateOnly CoverageState = "candidate-only"
	// CoverageUnexplained means the plan could not decide: several Mappings
	// claim one table, a Mapping targets Data the World does not declare, or no
	// projection was derived. The row says why instead of looking merely
	// "not modelled".
	CoverageUnexplained CoverageState = "unexplained"
)

// NextStepKind is the smallest increment the plan recommends for one table. The
// vocabulary is closed so a consumer can filter the plan without parsing prose.
type NextStepKind string

const (
	// StepAuthorCandidateKey means the table is mapped, but its business
	// identity is still only a structural candidate derived from the physical
	// primary key.
	StepAuthorCandidateKey NextStepKind = "author-candidate-key"
	// StepMapData means an accepted Data exists for the table but no Mapping
	// connects it to the physical columns.
	StepMapData NextStepKind = "map-data"
	// StepModelTable means no accepted Data claims the table and the projection
	// can produce one; the increment is to review that candidate and, if the
	// Owner accepts it, author it.
	StepModelTable NextStepKind = "model-table"
	// StepReconcileMapping means a Mapping claims the table but disagrees with
	// the catalog; the increment is to re-read before changing either side.
	StepReconcileMapping NextStepKind = "reconcile-mapping"
	// StepNone means no increment is recommended for this table now.
	StepNone NextStepKind = "none"
)

// TableAdoption is the per-table answer. Every row carries Reasons so a reader
// can see which observation produced it instead of inferring from the value.
type TableAdoption struct {
	// Table is the qualified physical name observed in the catalog.
	Table string `json:"table"`
	// Kind is the observed table kind (table, view, materialized-view). A view
	// is recorded so a reader does not read its row as an ordinary base table.
	Kind string `json:"kind,omitempty"`
	// State is the accepted-coverage state of this table.
	State CoverageState `json:"state"`
	// NextStep is the smallest increment the plan recommends.
	NextStep NextStepKind `json:"nextStep"`
	// SemanticData is the accepted Data this table maps to, when one exists.
	SemanticData core.CanonicalID `json:"semanticData,omitempty"`
	// Mapping is the Persistence Mapping that claims this table, when exactly
	// one does.
	Mapping core.CanonicalID `json:"mapping,omitempty"`
	// Mappings lists every accepted Mapping that claims this table when more
	// than one does. Several Mappings over one table are a partition of the
	// table's columns, not a contradiction: each covers the part of the table
	// its own Data describes. The list is sorted so two runs of the same
	// observation explain themselves the same way.
	Mappings []core.CanonicalID `json:"mappings,omitempty"`
	// MappingCount is how many Mappings claim this table.
	MappingCount int `json:"mappingCount,omitempty"`
	// CandidateData is the Data ID a fresh projection produces for this table.
	// It is a candidate: it is not in the World and nothing here accepts it.
	CandidateData core.CanonicalID `json:"candidateData,omitempty"`
	// CandidateKeyCount is how many candidate keys the projection derives. A
	// non-zero count with no accepted key is the work the first increment names.
	CandidateKeyCount int `json:"candidateKeyCount,omitempty"`
	// CandidateDiagnostics lists the codes the projection itself reported for
	// this table (no-candidate-key, dangling-foreign-key, and so on). They are
	// facts about the candidate, not accepted findings: a candidate that
	// reported a problem is still only a candidate, and the plan neither
	// resolves nor dismisses the problems it names. Empty when the projection
	// reported nothing about the table.
	CandidateDiagnostics []string `json:"candidateDiagnostics,omitempty"`
	// AcceptedCandidateKeys lists the candidate keys the accepted Data declares.
	AcceptedCandidateKeys []core.CanonicalID `json:"acceptedCandidateKeys,omitempty"`
	// MappedColumns lists the columns the Mapping declares for the table.
	MappedColumns []string `json:"mappedColumns,omitempty"`
	// ObservedColumns lists every column the catalog observed, in catalog order.
	ObservedColumns []string `json:"observedColumns,omitempty"`
	// MissingInCatalog lists mapped columns the catalog does not have.
	MissingInCatalog []string `json:"missingInCatalog,omitempty"`
	// UnmappedInMapping lists observed columns the Mapping does not declare.
	UnmappedInMapping []string `json:"unmappedInMapping,omitempty"`
	// NullabilityDrift lists mapped columns where the Mapping's declared
	// nullability disagrees with what the catalog observes. Each entry names
	// the column and the direction of the disagreement, so a reader can tell
	// which side to fix without opening the Mapping.
	NullabilityDrift []string `json:"nullabilityDrift,omitempty"`
	// Owner names the existing surface that carries the next step, when one
	// exists. This package holds no review of its own: a step that needs an
	// Owner decision points at the surface that already takes it, so a caller
	// does not have to guess where the work goes and no second review store is
	// created. Empty when this package has nothing to hand off.
	Owner []OwnerHandoff `json:"owner,omitempty"`
	// Reasons explains the state and next step, in the order they were found.
	Reasons []string `json:"reasons"`
}

// OwnerHandoff names an existing surface and what it would take from this row.
// It is a reference, not a copy: the review itself stays with its owner.
type OwnerHandoff struct {
	// Command is the CLI command that carries the step, as a caller would type
	// it. Arguments are left to the caller because they depend on what it is
	// adopting.
	Command string `json:"command"`
	// CandidateKind is the closed candidate kind that command reviews, when the
	// step is a candidate review. Empty for steps that are not.
	CandidateKind string `json:"candidateKind,omitempty"`
	// Carries is what this row hands to that surface, in one sentence.
	Carries string `json:"carries"`
	// DoesNotCarry states what the handoff deliberately leaves out, so a reader
	// does not read the reference as an answer.
	DoesNotCarry string `json:"doesNotCarry,omitempty"`
	// SubjectKind and SubjectID are the subject the target command takes, when
	// this row already knows it. They are filled only when the plan observed the
	// value: an id the plan guessed would send the caller to a subject that may
	// not exist, which is worse than making the caller supply it.
	SubjectKind string `json:"subjectKind,omitempty"`
	SubjectID   string `json:"subjectId,omitempty"`
	// Prerequisite names a step the caller must take before Command will work,
	// when the target command needs an argument this plan cannot supply. A
	// handoff that is not followable is worse than no handoff, because a caller
	// follows it and fails; this field is how the reference stays honest.
	Prerequisite *HandoffPrerequisite `json:"prerequisite,omitempty"`
	// Followable is false when this row cannot give the caller everything the
	// command needs, so the reference alone will not run. It is stated explicitly
	// rather than inferred from Prerequisite being present, because a reader
	// deciding whether to script the handoff needs one field to test.
	Followable bool `json:"followable"`
	// Arguments lists the flags this row already knows the value of, in the order
	// a caller would type them. It is not a complete command line: it is exactly
	// the values the plan observed, so a caller can build the invocation without
	// re-deriving them and without guessing the ones it must still supply.
	Arguments []HandoffArgument `json:"arguments,omitempty"`
}

// HandoffArgument is one flag and the value this row can supply for it.
type HandoffArgument struct {
	// Flag is the flag name including its dash, as the CLI takes it.
	Flag string `json:"flag"`
	// Value is the observed value. It is empty when the row knows the flag is
	// needed but not its value; ValueFrom is set in that case.
	Value string `json:"value,omitempty"`
	// ValueFrom names where to read the value, when this row cannot supply it.
	ValueFrom string `json:"valueFrom,omitempty"`
}

// HandoffPrerequisite is a step the caller must take before the named command
// will accept the call. It names the command and what that command produces.
type HandoffPrerequisite struct {
	// Command is the CLI command the caller would run first.
	Command string `json:"command"`
	// Produces is the argument or value the caller must take from it.
	Produces string `json:"produces"`
	// Why is the reason Command cannot supply it.
	Why string `json:"why"`
	// ReachableFromCLI is false when running Command does not actually yield
	// Produces, so the caller cannot complete the handoff from the command line
	// at all. Naming a command that does not produce the value would send the
	// caller in a circle, so the shortfall is stated instead of hidden.
	ReachableFromCLI bool `json:"reachableFromCLI"`
}

// GateEvidence is the concrete observation that would close a gate, stated as
// things a caller can look for in a later read. It is not an evaluation: this
// report never decides that a gate is closed, because the observation it was
// computed from is the one where the object was still waiting. What it can say is
// which facts would have to change, so a caller knows what to look for instead of
// re-reading and guessing.
type GateEvidence struct {
	// Kind is the gate this evidence is about.
	Kind GateKind `json:"kind"`
	// WouldCloseIf lists, as machine-checkable names, the facts that must hold
	// for a later observation to satisfy this gate.
	WouldCloseIf []string `json:"wouldCloseIf"`
	// ObservableByRead is true when re-reading the database after the missing
	// declaration exists could reveal the gate as satisfied. It is false for gates
	// that need an Owner decision, where no read can ever answer.
	ObservableByRead bool `json:"observableByRead"`
}

// gateEvidenceFor states what would close one gate. The facts are the same ones
// the coverage planner computed to place the object, so this names them rather
// than adding a second judgement.
func gateEvidenceFor(kind GateKind) GateEvidence {
	switch kind {
	case GateAcceptedDataAndMapping:
		return GateEvidence{
			Kind:             kind,
			WouldCloseIf:     []string{"an accepted Data exists for this table", "a Persistence Mapping claims this table"},
			ObservableByRead: true,
		}
	case GateColumnsReconciled:
		return GateEvidence{
			Kind:             kind,
			WouldCloseIf:     []string{"the mapping's declared columns equal the observed columns"},
			ObservableByRead: true,
		}
	case GateAcceptedBusinessKey:
		return GateEvidence{
			Kind: kind,
			WouldCloseIf: []string{
				"the accepted Data declares a candidate key",
				"the Owner has decided that key is the business key",
			},
			ObservableByRead: false,
		}
	case GateAcceptedRelationAndStorage:
		return GateEvidence{
			Kind:             kind,
			WouldCloseIf:     []string{"an accepted Relation declares this foreign key", "the mapping stores the relation columns"},
			ObservableByRead: true,
		}
	case GateAcceptedRelationDeclared:
		return GateEvidence{
			Kind:             kind,
			WouldCloseIf:     []string{"an accepted Data declares this relation"},
			ObservableByRead: true,
		}
	case GateRelationStored:
		return GateEvidence{
			Kind:             kind,
			WouldCloseIf:     []string{"the mapping stores the relation columns"},
			ObservableByRead: true,
		}
	}
	return GateEvidence{Kind: kind}
}

// MappingsWithoutTable names a Mapping whose declared table the catalog did not
// observe. It is the inverse of an unmapped column: a declaration with no
// physical home. The plan reports it and does not drop it.
type MappingsWithoutTable struct {
	Mapping      core.CanonicalID `json:"mapping"`
	SemanticData core.CanonicalID `json:"semanticData"`
	Table        string           `json:"table"`
	// DataAccepted is whether the World declares the target Data. A mapping to
	// a missing Data and a mapping to an unobserved table are different gaps.
	DataAccepted bool     `json:"dataAccepted"`
	Reasons      []string `json:"reasons"`
}

// Plan is the whole answer for one observed schema against one World.
type Plan struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// Database is the TEI Database definition the observation was made against.
	Database core.CanonicalID `json:"database"`
	// ObservedFingerprint is the catalog snapshot's own fingerprint, so a plan
	// can be matched to the read it was computed from.
	ObservedFingerprint string `json:"observedFingerprint,omitempty"`
	// CapturedAt is when the catalog was read, in the snapshot's own words.
	CapturedAt string `json:"capturedAt,omitempty"`
	// Tables holds one row per observed table, in normalized table order.
	Tables []TableAdoption `json:"tables"`
	// MappingsWithoutTable holds accepted declarations the catalog contradicts.
	MappingsWithoutTable []MappingsWithoutTable `json:"mappingsWithoutTable,omitempty"`
	// Totals counts tables per state, so a zero is visible rather than omitted.
	Totals PlanTotals `json:"totals"`
	// AuthorityLimits states what this plan is not, so a green plan cannot be
	// read as an accepted migration or as read/write authority.
	AuthorityLimits []string `json:"authorityLimits"`
}

// PlanTotals counts the tables in each state. The counts always sum to Tables;
// an empty database yields zeros, not a missing key.
type PlanTotals struct {
	Tables          int `json:"tables"`
	Modelled        int `json:"modelled"`
	MappedWithDrift int `json:"mappedWithDrift"`
	CandidateOnly   int `json:"candidateOnly"`
	Unexplained     int `json:"unexplained"`
}

// authorityLimits is the fixed statement printed with every plan. It is a
// constant because a caller must be able to test it, and because the plan's
// limits must not vary with its input.
var authorityLimits = []string{
	"plan-is-read-only-and-does-not-change-the-world-database-or-source",
	"candidate-is-a-projection-of-the-physical-catalog-not-accepted-meaning",
	"matching-a-table-name-is-not-an-owner-decision",
	"schema-equality-is-not-read-or-write-authority",
	"a-plan-is-not-evidence-that-a-migration-was-applied",
}

// MappedColumnNames returns the column names a Mapping declares, in declaration
// order. A caller comparing a Mapping with an observation uses this so the
// column selection rule has one owner.
func MappedColumnNames(mapping persistence.Mapping) []string {
	out := make([]string, 0, len(mapping.Columns))
	for _, column := range mapping.Columns {
		out = append(out, column.Column)
	}
	return out
}

// ObservedColumnNames returns the column names a physical table observed, in
// catalog order.
func ObservedColumnNames(table physical.Table) []string {
	out := make([]string, 0, len(table.Columns))
	for _, column := range table.Columns {
		out = append(out, column.Name)
	}
	return out
}

// SortedPlanStates lists every coverage state in report order, so a consumer can
// enumerate the vocabulary without hard-coding it.
func SortedPlanStates() []CoverageState {
	return []CoverageState{CoverageModelled, CoverageMappedWithDrift, CoverageCandidateOnly, CoverageUnexplained}
}

// SortedNextSteps lists every recommended increment in report order.
func SortedNextSteps() []NextStepKind {
	return []NextStepKind{StepAuthorCandidateKey, StepMapData, StepModelTable, StepReconcileMapping, StepNone}
}
