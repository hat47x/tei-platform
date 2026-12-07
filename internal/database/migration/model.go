package migration

import (
	"tei/internal/core"
	"tei/internal/database/schemadiff"
	"tei/internal/environment"
)

type RecoveryStrategy string

const (
	RecoveryForwardFix       RecoveryStrategy = "forward-fix"
	RecoveryExplicitRollback RecoveryStrategy = "explicit-rollback"
	RecoveryNotReversible    RecoveryStrategy = "not-reversible"
)

// RecoveryStrategies lists every accepted recovery strategy in report order.
// Valid and the validation diagnostic read this list (#4094).
var RecoveryStrategies = []RecoveryStrategy{
	RecoveryForwardFix, RecoveryExplicitRollback, RecoveryNotReversible,
}

func (r RecoveryStrategy) Valid() bool {
	for _, valid := range RecoveryStrategies {
		if r == valid {
			return true
		}
	}
	return false
}

type StepKind string

const (
	StepSchema StepKind = "schema"
	StepData   StepKind = "data"
	StepVerify StepKind = "verify"
	// StepInstruction is prose a caller must act on, not something this
	// boundary executes. A plan that cannot know the query for a check states
	// the check as an instruction instead of emitting a verify step with no
	// SQL, which ApplyDataSteps would refuse.
	StepInstruction StepKind = "instruction"
)

// StepKinds lists every accepted migration step kind in report order.
var StepKinds = []StepKind{StepSchema, StepData, StepVerify, StepInstruction}

// ExecutableStepKinds lists the kinds the apply boundary executes. An
// instruction is deliberately absent: it is a statement for the caller.
var ExecutableStepKinds = []StepKind{StepSchema, StepData, StepVerify}

func (k StepKind) Valid() bool {
	for _, valid := range StepKinds {
		if k == valid {
			return true
		}
	}
	return false
}

type Definition struct {
	ID                       string           `json:"id"`
	Database                 core.CanonicalID `json:"database"`
	Parents                  []string         `json:"parents,omitempty"`
	BasedOnActualFingerprint string           `json:"basedOnActualFingerprint,omitempty"`
	Recovery                 RecoveryStrategy `json:"recovery"`
	Steps                    []Step           `json:"steps,omitempty"`
	Realizations             []Realization    `json:"realizations,omitempty"`
}

type Step struct {
	Kind        StepKind           `json:"kind"`
	Change      *schemadiff.Change `json:"change,omitempty"`
	SQL         *SQLStep           `json:"sql,omitempty"`
	Description string             `json:"description,omitempty"`
	// Declarations are the properties a data step declares about the write it
	// performs (idempotent, batch <n>, reversible). They are optional; nil
	// declares nothing. A pointer keeps an undeclared step out of the JSON of
	// a World: a non-pointer struct with omitempty always marshals, and that
	// would change every migration's JSON — and with it the reference
	// Workspace fingerprint — even when nothing was declared.
	Declarations *DataStepDeclarations `json:"declarations,omitempty"`
}

type SQLStep struct {
	Provider environment.DatabaseProvider `json:"provider"`
	Source   string                       `json:"source"`
}

type Realization struct {
	Provider   environment.DatabaseProvider `json:"provider"`
	Statements []string                     `json:"statements,omitempty"`
}
