// package numberingprobe decides what a numbering declaration has to say before
// a number may be issued: whether a gap is allowed, when the counter restarts, and
// whether the number carries a part of the business date.
//
// The package exists because a reference low-code product left three of those
// answers implicit. Its manual on automatic numbering says the reservation is taken
// before the record write and in a transaction of its own, so a failed write leaves
// a consumed number; the restart was expressed as an optional "break key" naming
// year, year-month, or year-month-day against the moment of issuance; and the
// reference number was a fixed sequence the author could not make depend on one
// business date shared by the whole operation. A reader of the configuration could
// not tell which transaction the counter belonged to, or which date a restart
// compared.
//
// Here the declaration names the three answers; a declared style set supplies the
// two that may be omitted, so a default comes from a design decision instead of a
// silent choice in code; and an unsupported or missing answer is refused while the
// design is read, not discovered at the first issuance.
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
	// This is what the reference product did: the reservation ran before the
	// record write and in a separate transaction, and its manual tells the reader
	// that a gap appears when the later step fails.
	GapsAllowed Gaps = "allowed"
	// GapsNotAllowed advances the counter inside the business transaction, so a
	// rolled back business operation returns the counter with it.
	GapsNotAllowed Gaps = "not-allowed"
)

// Reset names when the counter goes back to its first value.
//
// The reference product expressed this as an optional break key with the choices
// year, year-month, and year-month-day, compared against the date of the moment the
// number was issued. Here the choices are named, and the date compared is the one
// business date the operation carries, not the clock.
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

// Declaration is one numbering rule as an author states it.
//
// Reset and Gaps may be left empty, but only when the style set the declaration is
// resolved under names them: a default the author did not choose is not the same as
// a default the style set declares.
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
	// Reset and Gaps are the two answers a style set may supply.
	Reset Reset
	Gaps  Gaps
}

// Defaults is the style set a declaration is resolved under: the answers a design
// chooses once for the application, instead of once per rule.
type Defaults struct {
	Reset Reset
	Gaps  Gaps
}

// StyleSet is a named Defaults, so a declaration can name the set it was written
// under instead of copying the answers.
type StyleSet struct {
	Name     string
	Defaults Defaults
}

// Contract is a declaration whose Reset and Gaps are decided.
type Contract struct {
	Rule     string
	Prefix   string
	DatePart DatePart
	Reset    Reset
	Gaps     Gaps
	// StyleSet names the set that supplied any omitted answer. It is empty when
	// the declaration stated both answers itself.
	StyleSet string
	// Counter is the formatting and overflow contract of the counter part.
	Counter numbering.Contract
}

// Resolve decides the declaration's Reset and Gaps against the style set.
//
// A declaration that states neither its own answer nor a default for one of the two
// is refused: issuing a number would then pick a behaviour the design never wrote.
func Resolve(declaration Declaration, defaults Defaults) (Contract, error) {
	contract, err := resolve(declaration, defaults)
	if err != nil {
		return Contract{}, err
	}
	return contract, nil
}

// ResolveUnder resolves a declaration under a named style set and refuses a set that
// does not name both answers.
func ResolveUnder(declaration Declaration, set StyleSet) (Contract, error) {
	if set.Name == "" {
		return Contract{}, fmt.Errorf("a style set needs a name so the resolved contract says which defaults it used")
	}
	contract, err := resolve(declaration, set.Defaults)
	if err != nil {
		return Contract{}, err
	}
	if contract.Reset == set.Defaults.Reset || contract.Gaps == set.Defaults.Gaps {
		contract.StyleSet = set.Name
	}
	return contract, nil
}

func resolve(declaration Declaration, defaults Defaults) (Contract, error) {
	reset := declaration.Reset
	if reset == "" {
		reset = defaults.Reset
	}
	gaps := declaration.Gaps
	if gaps == "" {
		gaps = defaults.Gaps
	}
	if reset == "" {
		return Contract{}, fmt.Errorf("numbering rule %q: no reset is declared and the style set names none", declaration.Rule)
	}
	if gaps == "" {
		return Contract{}, fmt.Errorf("numbering rule %q: no gaps policy is declared and the style set names none", declaration.Rule)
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
// The reference product required the author to keep this width below the storage
// column's width but did not check it, so a number that outgrew the column failed at
// the write. Here the width is a number a design can compare against a column
// declaration.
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
