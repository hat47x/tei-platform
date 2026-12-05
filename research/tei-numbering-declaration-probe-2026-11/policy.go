// package numberingprobe decides what a numbering declaration has to say before
// a number may be issued: whether a gap is allowed, when the counter restarts, and
// whether the number carries a part of the business date.
//
// The failure this package guards against is a numbering configuration that leaves
// those answers implicit: the reservation runs in a transaction of its own unless a
// reader knows otherwise, so a failed write leaves a consumed number; the restart is
// compared against the moment of issuance rather than one business date shared by
// the whole operation; and a reader of the configuration cannot tell which
// transaction the counter belongs to, or which date a restart compares.
//
// Here the declaration states every answer that carries business meaning. Whether a
// number may go missing (gaps) and when the counter restarts (reset) are visible to
// the business, so they are required in the declaration and nothing fills them in.
// A style set chooses only how the counter is realized, and a realization that
// cannot give what the declaration asks for is refused while the design is read,
// not discovered at the first issuance (design §10.2.1, #5798).
//
// This package is a reference implementation: the counter state is supplied by the
// caller and no database or clock is read. Number formatting and the overflow limit
// are not re-implemented; numbering.Contract owns them.
package numberingprobe

import (
	"fmt"
	"strings"

	"tei/internal/numbering"
)

// Gaps names whether a failed business operation may leave a consumed number
// behind.
type Gaps string

const (
	// GapsAllowed advances the counter in a transaction of its own, so a rolled
	// back business operation leaves one consumed number: a gap.
	//
	GapsAllowed Gaps = "allowed"
	// GapsNotAllowed advances the counter inside the business transaction, so a
	// rolled back business operation returns the counter with it.
	GapsNotAllowed Gaps = "not-allowed"
)

// Reset names when the counter goes back to its first value.
//
// The choices are named, and the date compared is the one business date the
// operation carries, not the moment of issuance or the clock.
type Reset string

const (
	// ResetNever keeps one counter for the whole rule.
	ResetNever Reset = "never"
	// ResetYearly restarts the counter when the business date's year changes.
	ResetYearly Reset = "yearly"
	// ResetMonthly restarts the counter when the business date's month changes.
	ResetMonthly Reset = "monthly"
	// ResetDaily restarts the counter when the business date's day changes.
	ResetDaily Reset = "daily"
)

// DatePart names which part of the business date the issued number carries.
type DatePart string

const (
	// DatePartNone puts no date in the number.
	DatePartNone DatePart = ""
	// DatePartYear writes the four-digit year.
	DatePartYear DatePart = "year"
	// DatePartMonth writes the four-digit year and the two-digit month.
	DatePartMonth DatePart = "month"
	// DatePartDay writes the four-digit year, the two-digit month, and the
	// two-digit day.
	DatePartDay DatePart = "day"
)

// Declaration is one numbering rule as an author states it. Reset and Gaps are
// required: a style set does not supply them.
type Declaration struct {
	// Rule is the identity of the numbering rule inside its Data. An empty rule
	// means the Data holds one rule.
	Rule string
	// Digits is the width of the counter, 1..9. numbering.Contract owns the limit.
	Digits int
	// Prefix is written before the date part.
	Prefix string
	// DatePart is the part of the business date the number carries.
	DatePart DatePart
	// Reset and Gaps carry business meaning, so the declaration must state them.
	Reset Reset
	Gaps  Gaps
}

// CounterRealization names how a style set realizes the counter.
type CounterRealization string

const (
	// CounterPeriodRow keeps one row per rule and period in a table the business
	// transaction can lock and write, so the counter can join that transaction.
	CounterPeriodRow CounterRealization = "period-row"
	// CounterSequence uses a database sequence. A sequence advances outside the
	// transaction that draws from it, so a rolled back business operation still
	// consumes the number: it can only realize gaps: allowed. The probe resolves
	// this choice to show the design-time refusal; it does not issue from one.
	CounterSequence CounterRealization = "sequence"
)

// joinsBusinessTransaction reports whether the realization can advance the counter
// inside the business transaction.
func (r CounterRealization) joinsBusinessTransaction() bool { return r == CounterPeriodRow }

// StyleSet is the realization a design chooses once for the application. It holds
// how the counter is kept, never what a number means: it has no place for gaps or
// reset, so changing the target environment cannot change whether numbers may go
// missing or when they restart.
type StyleSet struct {
	Name    string
	Counter CounterRealization
}

// Contract is a declaration whose answers are checked.
type Contract struct {
	Rule     string
	Prefix   string
	DatePart DatePart
	Reset    Reset
	Gaps     Gaps
	// StyleSet and Realization name the set the contract was resolved under and
	// the counter realization it chose. Both are empty when the declaration was
	// resolved without a style set.
	StyleSet    string
	Realization CounterRealization
	// Counter is the formatting and overflow contract of the counter part.
	Counter numbering.Contract
}

// Resolve checks a declaration on its own. A declaration that leaves gaps or reset
// unstated is refused: issuing a number would then pick a behaviour the design
// never wrote.
func Resolve(declaration Declaration) (Contract, error) {
	return resolve(declaration)
}

// ResolveUnder checks a declaration under a named style set. The set contributes
// only the counter realization, and a realization that cannot give what the
// declaration asks for is refused as unsupported here, not compensated at runtime:
// gaps: not-allowed needs a counter that joins the business transaction, and a
// write-back after the fact still leaves gaps under concurrent issuance.
func ResolveUnder(declaration Declaration, set StyleSet) (Contract, error) {
	if set.Name == "" {
		return Contract{}, fmt.Errorf("a style set needs a name so the resolved contract says which realization it used")
	}
	switch set.Counter {
	case CounterPeriodRow, CounterSequence:
	case "":
		return Contract{}, fmt.Errorf("style set %q: no counter realization is chosen", set.Name)
	default:
		return Contract{}, fmt.Errorf("style set %q: unsupported counter realization %q", set.Name, set.Counter)
	}
	contract, err := resolve(declaration)
	if err != nil {
		return Contract{}, err
	}
	if contract.Gaps == GapsNotAllowed && !set.Counter.joinsBusinessTransaction() {
		return Contract{}, fmt.Errorf("numbering rule %q: gaps: not-allowed is unsupported by style set %q: a %s counter cannot join the business transaction", declaration.Rule, set.Name, set.Counter)
	}
	contract.StyleSet = set.Name
	contract.Realization = set.Counter
	return contract, nil
}

func resolve(declaration Declaration) (Contract, error) {
	reset, gaps := declaration.Reset, declaration.Gaps
	if reset == "" {
		return Contract{}, fmt.Errorf("numbering rule %q: no reset is declared; when the counter restarts is business meaning and has no default", declaration.Rule)
	}
	if gaps == "" {
		return Contract{}, fmt.Errorf("numbering rule %q: no gaps policy is declared; whether a number may go missing is business meaning and has no default", declaration.Rule)
	}
	switch declaration.DatePart {
	case DatePartNone, DatePartYear, DatePartMonth, DatePartDay:
	default:
		return Contract{}, fmt.Errorf("numbering rule %q: unsupported date part %q", declaration.Rule, declaration.DatePart)
	}
	// An unsupported reset or gaps value is refused here rather than at the first
	// issuance, so a design error is not reported as a busy counter.
	switch reset {
	case ResetNever, ResetYearly, ResetMonthly, ResetDaily:
	default:
		return Contract{}, fmt.Errorf("numbering rule %q: unsupported reset %q", declaration.Rule, reset)
	}
	switch gaps {
	case GapsAllowed, GapsNotAllowed:
	default:
		return Contract{}, fmt.Errorf("numbering rule %q: unsupported gaps policy %q", declaration.Rule, gaps)
	}
	if err := validateCounter(numbering.Contract{Digits: declaration.Digits}); err != nil {
		return Contract{}, fmt.Errorf("numbering rule %q: %w", declaration.Rule, err)
	}
	return Contract{
		Rule:     declaration.Rule,
		Prefix:   declaration.Prefix,
		DatePart: declaration.DatePart,
		Reset:    reset,
		Gaps:     gaps,
		Counter:  numbering.Contract{Digits: declaration.Digits},
	}, nil
}

// validateCounter checks the counter contract without issuing a number.
//
// numbering.Contract keeps its width check unexported because an issuance reports
// the same problem with the same error. This package needs the check before an
// issuance, so it asks for a format of the first value: that path runs the same
// check and produces the same refusal, without this package owning a second width
// rule.
func validateCounter(contract numbering.Contract) error {
	_, err := contract.Format(0)
	return err
}

// GapsRequiresOwnTransaction reports whether the declaration requires the counter to
// be advanced in a transaction separate from the business operation.
//
// The answer is a property of the declaration, so a caller can check it before it
// starts the business transaction rather than discover it when the counter does not
// roll back.
func (c Contract) GapsRequiresOwnTransaction() bool { return c.Gaps == GapsAllowed }

// NumberWidth is the width an issued number occupies: the prefix, the date part, and
// the counter.
//
// A width that is only described, not checked, lets a number outgrow its storage
// column and fail at the write. Here the width is a number a design can compare
// against a column declaration.
func (c Contract) NumberWidth() int {
	return len(c.Prefix) + c.DatePartWidth() + c.Counter.Digits
}

// DatePartWidth is the number of characters the date part occupies.
func (c Contract) DatePartWidth() int {
	switch c.DatePart {
	case DatePartYear:
		return 4
	case DatePartMonth:
		return 6
	case DatePartDay:
		return 8
	}
	return 0
}

// String describes the contract in the terms a design review needs: what the number
// looks like, when it restarts, and what happens to a gap.
func (c Contract) String() string {
	var shape strings.Builder
	shape.WriteString(c.Prefix)
	if c.DatePart != DatePartNone {
		shape.WriteString("<" + string(c.DatePart) + ">")
	}
	shape.WriteString(fmt.Sprintf("<%d digits>", c.Counter.Digits))
	return fmt.Sprintf("rule %q number %s reset %s gaps %s", c.Rule, shape.String(), c.Reset, c.Gaps)
}
