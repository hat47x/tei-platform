package migration

import (
	"fmt"
	"strconv"
	"strings"
)

// ExpectedRowsPrefix begins the expectation a verify step declares.
//
// A verify step without an expectation is not a check: there is nothing to
// compare the measured number against, and treating "no expectation" as "must
// be zero" would report an arbitrary count as a failure of the wrong kind. The
// authored grammar therefore writes the number explicitly:
//
//	verify sql postgres expect 0 {
//	  SELECT count(*) FROM public.orders WHERE note IS NULL
//	}
//
// The number is part of the step's declaration, so it is carried in the
// step's Description rather than inferred from the SQL text. Reading a number
// out of arbitrary SQL would be a guess.
const ExpectedRowsPrefix = "expect "

// ParseExpectedRows reads the expected row count from a verify step's
// declaration. The declaration is "expect <count>" possibly followed by a
// note; a note is kept in the returned text.
func ParseExpectedRows(declaration string) (int64, bool) {
	trimmed := strings.TrimSpace(declaration)
	if !strings.HasPrefix(trimmed, ExpectedRowsPrefix) {
		return 0, false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(trimmed, ExpectedRowsPrefix))
	if rest == "" {
		return 0, false
	}
	fields := strings.Fields(rest)
	if len(fields) == 0 {
		return 0, false
	}
	value, err := strconv.ParseInt(fields[0], 10, 64)
	if err != nil || value < 0 {
		return 0, false
	}
	return value, true
}

// FormatExpectedRows renders the declaration of a verify step's expected row
// count, so a writer and the reader above cannot disagree about the form.
func FormatExpectedRows(count int64, note string) string {
	declaration := fmt.Sprintf("%s%d", ExpectedRowsPrefix, count)
	if strings.TrimSpace(note) != "" {
		declaration += " " + strings.TrimSpace(note)
	}
	return declaration
}

// ExpectedRowsDeclaration turns the count token a verify step wrote (for
// example "0") into the declaration ParseExpectedRows reads back. It refuses a
// token that is not a non-negative whole number, so the authored form and the
// stored form cannot drift.
func ExpectedRowsDeclaration(countToken string) (string, error) {
	value, err := strconv.ParseInt(strings.TrimSpace(countToken), 10, 64)
	if err != nil {
		return "", fmt.Errorf("expected row count %q is not a whole number", countToken)
	}
	if value < 0 {
		return "", fmt.Errorf("expected row count %d must not be negative", value)
	}
	return FormatExpectedRows(value, ""), nil
}

// DeclarationFromExpectedRows is the round-trip helper: it renders a count the
// way ExpectedRowsDeclaration does, so a test can compare the two directly.
func DeclarationFromExpectedRows(count int64) string {
	return FormatExpectedRows(count, "")
}

// ViolationRowsDeclaration is the other form a verify step may declare: the
// step's SQL names the offending rows themselves, and a row returned is the
// violation. It is a separate declaration from `expect <count>` because the
// two answer different questions — one compares a number, the other asks
// whether anything at all came back. Writing COUNT(*) under this declaration
// would report one row for a clean database, and writing a violations query
// under `expect 0` would compare the wrong number against the wrong thing.
//
//	verify sql postgres violations {
//	  SELECT id FROM public.orders WHERE note IS NULL LIMIT 1
//	}
const ViolationRowsDeclaration = "violations"

// IsViolationRowsDeclaration reports whether a verify step declares the
// violation-rows form.
func IsViolationRowsDeclaration(declaration string) bool {
	fields := strings.Fields(strings.TrimSpace(declaration))
	return len(fields) == 1 && strings.EqualFold(fields[0], ViolationRowsDeclaration)
}

// ValidateVerifySteps refuses verify steps that declare no expectation. It is a
// validation-time check: the apply boundary refuses them too, but an author
// finds the mistake earlier here.
func ValidateVerifySteps(definition Definition) error {
	for i, step := range definition.Steps {
		if step.Kind != StepVerify {
			continue
		}
		if IsViolationRowsDeclaration(step.Description) {
			continue
		}
		if _, ok := ParseExpectedRows(step.Description); !ok {
			return fmt.Errorf("migration %s verify step %d declares no expectation; write `expect <count>` for a counted check or `violations` when a returned row is the violation, so the check has something to compare against", definition.ID, i+1)
		}
	}
	return nil
}
