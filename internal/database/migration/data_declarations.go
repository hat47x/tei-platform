package migration

import (
	"fmt"
	"strconv"
	"strings"
)

// A data step may declare, after its provider token, three properties that
// state how the write behaves on the rows it touches:
//
//	data sql postgres idempotent batch 500 reversible {
//	  UPDATE public.orders SET note = '' WHERE note IS NULL
//	}
//
// The declarations answer the three questions the apply boundary and the
// operator ask about a business-data write (design
// DATA_MODEL_PHYSICAL_DB_ROUNDTRIP_2026-12 §3):
//
//   - idempotent: running the step twice reaches the same state. The apply
//     boundary reports a re-run as such instead of counting the rows again.
//   - batch N: the step is to be run at most N rows per transaction. The
//     boundary does not implement chunking; it records the declared limit in
//     the outcome and refuses a statement plan that contradicts it is out of
//     scope. The number is carried so an operator can see what was promised.
//   - reversible: the write can be undone by the declared recovery strategy.
//     The boundary records it; undoing is still the Definition's recovery
//     strategy's job, never this boundary's guess.
//
// Every declaration is optional. A step that declares none behaves exactly as
// before: the rows it writes are reported once, with no idempotence claim and
// no reversibility claim. An absent declaration is never read as a yes.

// DataStepProperty names one declared property of a data step.
type DataStepProperty string

const (
	PropertyIdempotent DataStepProperty = "idempotent"
	PropertyBatch      DataStepProperty = "batch"
	PropertyReversible DataStepProperty = "reversible"
)

// DataStepProperties lists every accepted property in report order.
var DataStepProperties = []DataStepProperty{PropertyIdempotent, PropertyBatch, PropertyReversible}

func (p DataStepProperty) Valid() bool {
	for _, valid := range DataStepProperties {
		if p == valid {
			return true
		}
	}
	return false
}

// DataStepDeclarations are the declared properties of one data step. The zero
// value declares nothing: no idempotence, no batch limit, no reversibility.
type DataStepDeclarations struct {
	// Idempotent states that running the step twice reaches the same state.
	Idempotent bool `json:"idempotent,omitempty"`
	// BatchLimit is the declared maximum rows per transaction. Zero means the
	// step declares no limit. A negative value is refused at parse time.
	BatchLimit int64 `json:"batchLimit,omitempty"`
	// Reversible states that the write can be undone by the Definition's
	// declared recovery strategy.
	Reversible bool `json:"reversible,omitempty"`
}

// Empty reports whether the step declared nothing. A step with no declaration
// keeps the pre-declaration behaviour.
func (d DataStepDeclarations) Empty() bool {
	return !d.Idempotent && d.BatchLimit <= 0 && !d.Reversible
}

// ParseDataStepDeclarations reads the property tokens that follow a data
// step's provider and returns the rest.
//
// The tokens are read left to right and each may appear at most once. "batch"
// takes a positive whole-number argument. Anything else is refused with the
// offending token, so an author sees the word the parser stopped at rather
// than a generic syntax error.
func ParseDataStepDeclarations(tokens []string) (DataStepDeclarations, []string, error) {
	var out DataStepDeclarations
	seen := map[DataStepProperty]bool{}
	i := 0
	for i < len(tokens) {
		token := strings.TrimSpace(tokens[i])
		if token == "" {
			i++
			continue
		}
		property := DataStepProperty(token)
		if !property.Valid() {
			return DataStepDeclarations{}, nil, fmt.Errorf("unknown data step declaration %q; accepted words are idempotent, batch <count>, reversible", token)
		}
		if seen[property] {
			return DataStepDeclarations{}, nil, fmt.Errorf("data step declaration %q appears more than once", token)
		}
		seen[property] = true
		switch property {
		case PropertyIdempotent:
			out.Idempotent = true
			i++
		case PropertyReversible:
			out.Reversible = true
			i++
		case PropertyBatch:
			i++
			if i >= len(tokens) {
				return DataStepDeclarations{}, nil, fmt.Errorf("batch declares no row count; write `batch <count>`")
			}
			value, err := strconv.ParseInt(strings.TrimSpace(tokens[i]), 10, 64)
			if err != nil {
				return DataStepDeclarations{}, nil, fmt.Errorf("batch row count %q is not a whole number", tokens[i])
			}
			if value <= 0 {
				return DataStepDeclarations{}, nil, fmt.Errorf("batch row count %d must be at least 1", value)
			}
			out.BatchLimit = value
			i++
		}
	}
	return out, nil, nil
}

// FormatDataStepDeclarations renders the declaration tokens in a canonical
// order (idempotent, batch <n>, reversible), so a writer and the parser above
// cannot disagree about the form. An empty declaration renders as "".
func FormatDataStepDeclarations(d DataStepDeclarations) string {
	var words []string
	if d.Idempotent {
		words = append(words, string(PropertyIdempotent))
	}
	if d.BatchLimit > 0 {
		words = append(words, string(PropertyBatch), strconv.FormatInt(d.BatchLimit, 10))
	}
	if d.Reversible {
		words = append(words, string(PropertyReversible))
	}
	return strings.Join(words, " ")
}

// ValidateDataStepDeclarations refuses a declaration the Definition cannot
// honour. A reversible step inside a Definition whose recovery strategy is
// not-reversible contradicts itself: the step claims an undo that the
// definition says does not exist.
func ValidateDataStepDeclarations(definition Definition) error {
	for i, step := range definition.Steps {
		if step.Kind != StepData {
			continue
		}
		if step.Declarations != nil && step.Declarations.Reversible && definition.Recovery == RecoveryNotReversible {
			return fmt.Errorf("migration %s data step %d declares reversible, but the migration's recovery strategy is %s; a step cannot claim an undo the definition refuses",
				definition.ID, i+1, RecoveryNotReversible)
		}
	}
	return nil
}
