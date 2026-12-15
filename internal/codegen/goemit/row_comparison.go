package goemit

import (
	"fmt"
	"math/big"

	"tei/internal/core"
	"tei/internal/semantic"
)

// isTextUnaryKind reports whether the operator asks one text of each row for an
// emptiness: the empty text is the counterexample or the witness.
func isTextUnaryKind(kind string) bool {
	switch kind {
	case "every-non-empty", "some-empty":
		return true
	}
	return false
}

// isTextBinaryKind reports whether the operator compares each row's text with
// another text.
func isTextBinaryKind(kind string) bool {
	switch kind {
	case "every-same-as", "some-different-from":
		return true
	}
	return false
}

// isTextRowKind reports whether the operator reads texts of the relation.
func isTextRowKind(kind string) bool {
	return isTextUnaryKind(kind) || isTextBinaryKind(kind)
}

// RowComparisonBinding is the resolved shape of one row-scoped comparison
// rule: the operator's meaning (every-at-most or every-at-least), the value
// column, the limit/floor column or constant, the absent mappings the rule
// names, and the operator's statement about a partly read relation.
type RowComparisonBinding struct {
	// Kind is "every-at-most" or "every-at-least".
	Kind string
	// ValueAttribute is the column that holds the subject of each row.
	ValueAttribute core.CanonicalID
	// LimitAttribute is the column the value is compared with. It is empty
	// when the limit is one constant written in the rule.
	LimitAttribute core.CanonicalID
	// LimitConstant is the decimal the rule wrote, when it wrote one.
	LimitConstant string
	// LimitName is "limit" or "floor", the input name the operator reads.
	LimitName string
	// LowAttribute and HighAttribute are the range columns of a within or
	// outside comparison. A constant the rule wrote fills the matching *Constant.
	LowAttribute  core.CanonicalID
	LowConstant   string
	HighAttribute core.CanonicalID
	HighConstant  string
	// ValueKind and OtherKind are the declared types an any comparison reads
	// (number, date, text or truth). They are empty for every other kind.
	ValueKind string
	OtherKind string
	// ValueAbsentAs and LimitAbsentAs are the mappings the rule names for a
	// row that holds no value; both are empty or "zero".
	ValueAbsentAs string
	LimitAbsentAs string
	// PartialWrite is "refutes on some rows", "confirms on some rows", or
	// empty when the operator states neither.
	PartialWrite string
}

// isUnaryRowKind reports whether the operator reads one column of the relation
// and no bound: the sign and zero predicates.
func isUnaryRowKind(kind string) bool {
	switch kind {
	case "every-non-negative", "every-non-zero", "some-zero", "some-negative":
		return true
	}
	return false
}

type rowComparisonRule struct {
	binding RowComparisonBinding
}

// resolveRowComparisonRule checks the shape of one row-scoped comparison rule.
func resolveRowComparisonRule(rule Rule) (rowComparisonRule, error) {
	v := rule.Validation
	binding := rule.RowComparison
	reject := func(reason string) (rowComparisonRule, error) {
		return rowComparisonRule{}, fmt.Errorf("semantic validation %s: cannot generate row-scoped operator: %s", v.ID, reason)
	}
	if v.Kind != semantic.ValidationOperator {
		return reject("requires the operator kind")
	}
	switch binding.Kind {
	case "every-at-most", "every-at-least", "some-above", "some-below":
	case "any-every-same-as", "any-every-different-from", "any-some-same-as", "any-some-different-from":
		// An any comparison reads each row's value and another value of any
		// declared type; a number and a text that spell the same characters are
		// different values.
		if len(v.Inputs) != 1 {
			return reject("an any comparison requires the other input assignment it reads")
		}
	case "every-within", "some-outside":
		// A range comparison reads the value and its low and high bounds, each
		// a column of the same rows or a decimal written in the rule.
		if len(v.Inputs) != 2 {
			return reject("a range comparison requires the low and high input assignments it reads")
		}
	case "every-not-before", "every-not-after", "some-before", "some-after":
		// A day comparison reads a day of each row and a deadline or cut-off,
		// which may be a column of the same rows or one calendar day written in
		// the rule. The bound input is named after the direction.
		if len(v.Inputs) == 0 {
			return reject("a day comparison requires the named input assignment it reads")
		}
	case "every-non-empty", "some-empty":
		// A unary text row operator reads one column: the empty text is the
		// counterexample or the witness, and the text is never a number.
		if binding.LimitAttribute != "" || binding.LimitConstant != "" || binding.LimitName != "" || len(v.Inputs) != 0 {
			return reject("a unary text row operator reads one column and no bound")
		}
	case "every-is-true", "every-is-false", "some-is-true", "some-is-false":
		// A truth row operator asks one truth of each row: one column, no bound
		// and no named input.
		if binding.LimitAttribute != "" || binding.LimitConstant != "" || binding.LimitName != "" || len(v.Inputs) != 0 {
			return reject("a truth row operator reads one column and no bound")
		}
	case "every-same-as", "some-different-from":
		// A binary text row operator compares each row's text with another
		// text: a column of the same rows or one text written in the rule.
		if len(v.Inputs) == 0 {
			return reject("a text comparison requires the named input assignment it reads")
		}
	case "every-present", "every-absent", "some-present", "some-absent":
		// A presence row operator asks whether each row holds a value: one
		// column, no bound and no mapping.
		if binding.LimitAttribute != "" || binding.LimitConstant != "" || binding.LimitName != "" {
			return reject("a presence row operator reads one column and no bound")
		}
		if len(v.Inputs) != 0 {
			return reject("a presence row operator takes no named input")
		}
	case "every-non-negative", "every-non-zero", "some-zero", "some-negative":
		// A unary row operator reads one column and no bound; the limit
		// fields must stay empty and the rule assigns no named input.
		if binding.LimitAttribute != "" || binding.LimitConstant != "" || binding.LimitName != "" {
			return reject("a unary row operator reads one column and no bound")
		}
		if len(v.Inputs) != 0 {
			return reject("a unary row operator takes no named input")
		}
	default:
		return reject("requires a resolved row-scoped operator")
	}
	if v.Relation == "" || v.Attribute == "" || v.Operator == "" {
		return reject("requires one relation and the subject Attribute")
	}
	if core.CanonicalID(v.Attribute) != binding.ValueAttribute {
		return reject("the resolved value column does not match the rule")
	}
	if isUnaryRowKind(binding.Kind) || isPresenceRowKind(binding.Kind) || isTextUnaryKind(binding.Kind) || isTruthRowKind(binding.Kind) {
		// The unary, presence and unary text kinds were checked above: no
		// bound, no named input.
	} else if isDayRowKind(binding.Kind) {
		// The day comparisons need a bound, and the bound is a day: a column or
		// one calendar day. The input name is checked against the direction.
		if binding.LimitName != "deadline" && binding.LimitName != "cutoff" {
			return reject("requires the deadline or cut-off input the day comparison reads")
		}
		if binding.LimitAttribute == "" && binding.LimitConstant == "" {
			return reject("requires a day column or a calendar day constant")
		}
		if binding.LimitAttribute != "" && binding.LimitConstant != "" {
			return reject("binds both a day column and a day constant")
		}
		if binding.LimitAttribute != "" {
			if parsed, err := core.ParseCanonicalID(string(binding.LimitAttribute)); err != nil || parsed != binding.LimitAttribute {
				return reject("requires a canonical day column")
			}
		}
		if binding.LimitConstant != "" {
			day, err := semantic.ParseCalendarDate(binding.LimitConstant)
			if err != nil {
				return reject("the bound is not a calendar day")
			}
			_ = day
		}
	} else if isAnyRowKind(binding.Kind) {
		if binding.LimitName != "other" {
			return reject("requires the other input the any comparison reads")
		}
		if binding.LimitAttribute == "" && binding.LimitConstant == "" {
			return reject("requires an any column or a constant value")
		}
		if binding.LimitAttribute != "" && binding.LimitConstant != "" {
			return reject("binds both an any column and a constant value")
		}
		if binding.LimitAttribute != "" {
			if parsed, err := core.ParseCanonicalID(string(binding.LimitAttribute)); err != nil || parsed != binding.LimitAttribute {
				return reject("requires a canonical any column")
			}
		}
		if binding.ValueKind != "" && !isAnyKind(binding.ValueKind) {
			return reject("the value kind is not a type an any comparison reads")
		}
		if binding.OtherKind != "" && !isAnyKind(binding.OtherKind) {
			return reject("the other kind is not a type an any comparison reads")
		}
	} else if isRangeRowKind(binding.Kind) {
		checkBound := func(name string, attribute core.CanonicalID, constant string) (bool, error) {
			if attribute == "" && constant == "" {
				return false, fmt.Errorf("requires a %s column or a decimal constant", name)
			}
			if attribute != "" && constant != "" {
				return false, fmt.Errorf("binds both a %s column and a %s constant", name, name)
			}
			if attribute != "" {
				if parsed, err := core.ParseCanonicalID(string(attribute)); err != nil || parsed != attribute {
					return false, fmt.Errorf("requires a canonical %s column", name)
				}
			}
			if constant != "" {
				if _, ok := new(big.Rat).SetString(constant); !ok {
					return false, fmt.Errorf("the %s bound is not a decimal", name)
				}
			}
			return true, nil
		}
		if _, err := checkBound("low", binding.LowAttribute, binding.LowConstant); err != nil {
			return reject(err.Error())
		}
		if _, err := checkBound("high", binding.HighAttribute, binding.HighConstant); err != nil {
			return reject(err.Error())
		}
	} else if isTextBinaryKind(binding.Kind) {
		// The text comparisons read a text named other: a column of the same
		// rows or one quoted text written in the rule.
		if binding.LimitName != "other" {
			return reject("requires the other input the text comparison reads")
		}
		if binding.LimitAttribute == "" && binding.LimitConstant == "" {
			return reject("requires a text column or a quoted text constant")
		}
		if binding.LimitAttribute != "" && binding.LimitConstant != "" {
			return reject("binds both a text column and a text constant")
		}
		if binding.LimitAttribute != "" {
			if parsed, err := core.ParseCanonicalID(string(binding.LimitAttribute)); err != nil || parsed != binding.LimitAttribute {
				return reject("requires a canonical text column")
			}
		}

	} else {
		if binding.LimitAttribute == "" && binding.LimitConstant == "" {
			return reject("requires a limit column or a decimal constant")
		}
		if binding.LimitAttribute != "" && binding.LimitConstant != "" {
			return reject("binds both a limit column and a limit constant")
		}
		if binding.LimitAttribute != "" {
			if parsed, err := core.ParseCanonicalID(string(binding.LimitAttribute)); err != nil || parsed != binding.LimitAttribute {
				return reject("requires a canonical limit column")
			}
		}
	}
	for _, mapping := range []string{binding.ValueAbsentAs, binding.LimitAbsentAs} {
		if mapping == "" {
			continue
		}
		switch {
		case isAnyRowKind(binding.Kind):
			return reject("an any comparison reads no absent mapping")
		case isRangeRowKind(binding.Kind):
			// A range comparison reads no absent mapping: the evaluator states
			// none, so a stated mapping stays as it was read.
			return reject("a range comparison reads no absent mapping")
		case isTruthRowKind(binding.Kind):
			// The truth readings state `false` for an absent truth only in the
			// every-is-true implementation.
			if mapping != "false" {
				return reject("the truth comparisons read only the absent mapping `false`")
			}
			if binding.Kind != "every-is-true" {
				return reject("only every-is-true reads the absent mapping `false`")
			}
		case isTextRowKind(binding.Kind):
			// The text readings state `empty` for an absent text: the text of
			// length zero. Only the every-same-as implementation reads it.
			if mapping != "empty" {
				return reject("the text comparisons read only the absent mapping `empty`")
			}
			if binding.Kind == "some-empty" || binding.Kind == "some-different-from" {
				return reject("the existential text comparisons read no absent mapping")
			}
		case isPresenceRowKind(binding.Kind):
			// A presence row operator reads no mapping: a row that was not read
			// is not a row that holds no value.
			return reject("a presence row operator reads no absent mapping")
		case isDayRowKind(binding.Kind):
			// The day readings state `open` for an absent day: "no day was set".
			if mapping != "open" {
				return reject("the day comparisons read only the absent mapping `open`")
			}
			if binding.Kind == "some-before" || binding.Kind == "some-after" {
				return reject("the existential day comparisons read no absent mapping")
			}
		case binding.Kind == "some-above" || binding.Kind == "some-below" || binding.Kind == "some-zero" || binding.Kind == "some-negative" || binding.Kind == "every-non-zero":
			return reject("the existential comparisons and every-non-zero read no absent mapping")
		default:
			if mapping != "zero" {
				return reject("reads only the absent mapping `zero`")
			}
		}
	}
	switch binding.PartialWrite {
	case "", "refutes on some rows", "confirms on some rows":
	default:
		return reject("carries an unknown partial-read statement")
	}
	if !isUnaryRowKind(binding.Kind) && !isPresenceRowKind(binding.Kind) && !isDayRowKind(binding.Kind) && !isTextUnaryKind(binding.Kind) && !isTruthRowKind(binding.Kind) && len(v.Inputs) == 0 {
		return reject("requires the named input assignments the operator reads")
	}
	if !commentText(rule.DisplayName) {
		return reject("the display name holds a control character or invalid UTF-8, so it cannot be written into a Go comment")
	}
	return rowComparisonRule{binding: *binding}, nil
}

// rowComparisonFile builds the decision and the check of one row-scoped
// comparison rule. The check follows the evaluator: a present row that is a
// counterexample settles the rule before anything unread is reported; a row
// that cannot be compared leaves its own reason unless a witness was seen.
func rowComparisonFile(packageName string, rule Rule, names ruleNames, resolved rowComparisonRule) ([]byte, error) {
	v := rule.Validation
	b := resolved.binding
	if isUnaryRowKind(b.Kind) {
		return unaryRowFile(packageName, rule, names, resolved)
	}
	if isPresenceRowKind(b.Kind) {
		return presenceRowFile(packageName, rule, names, resolved)
	}
	if isTextRowKind(b.Kind) {
		return textRowFile(packageName, rule, names, resolved)
	}
	if isTruthRowKind(b.Kind) {
		return truthRowFile(packageName, rule, names, resolved)
	}
	if isRangeRowKind(b.Kind) {
		return rangeRowFile(packageName, rule, names, resolved)
	}
	if isAnyRowKind(b.Kind) {
		return anyRowFile(packageName, rule, names, resolved)
	}
	if isDayRowKind(b.Kind) {
		return dayRowFile(packageName, rule, names, resolved)
	}
	limitAbout := string(b.LimitAttribute)
	if limitAbout == "" {
		limitAbout = string(b.ValueAttribute)
	}
	comparison := "value.Value.Cmp(limit.Value) > 0"
	meaning := "every row's value is at most its limit"
	every := "true"
	switch b.Kind {
	case "every-at-least":
		comparison = "value.Value.Cmp(limit.Value) < 0"
		meaning = "every row's value is at least its floor"
	case "some-above":
		meaning = "some row's value is above its limit"
		every = "false"
	case "some-below":
		comparison = "value.Value.Cmp(limit.Value) < 0"
		meaning = "some row's value is below its floor"
		every = "false"
	}
	source := fmt.Sprintf(rowComparisonRuleSource, packageName, names.Decision, names.Check,
		v.ID, v.Relation, string(b.ValueAttribute), limitAbout, string(b.ValueAttribute),
		comparison, meaning, b.PartialWrite, limitAbout, every)
	return withHeader(fmt.Sprintf("// Code generated by TEI from %s; DO NOT EDIT.", v.ID), []byte(source))
}

const rowComparisonRuleSource = `package %s

import "fmt"

// %[2]s reports whether one present row is a witness of the comparison:
// a value above its limit, or below its floor. It looks at every row, so a
// witness is found even when another row cannot be compared.
func %[2]s(values, limits []NumberReading) bool {
	if len(values) != len(limits) {
		return false
	}
	for i := range values {
		value, limit := values[i], limits[i]
		if value.State != "present" || limit.State != "present" {
			continue
		}
		if %[9]s {
			return true
		}
	}
	return false
}

// %[3]s decides rule %[4]s: %[10]s over the rows of %[5]s.
// Value is %[6]s and the compared column is %[7]s. The answer needs the
// coverage of the read and the operator's statement about a partly read
// relation (%[11]q).
func %[3]s(values, limits []NumberReading, coverage, partialWrite string) (Result, string, string, error) {
	switch coverage {
	case "complete", "partial", "unestablished":
	default:
		return "", "", "", fmt.Errorf("row-scoped comparison received the unknown coverage %%q", coverage)
	}
	if partialWrite != "" && partialWrite != "refutes on some rows" && partialWrite != "confirms on some rows" {
		return "", "", "", fmt.Errorf("row-scoped comparison received the unknown partial-read statement %%q", partialWrite)
	}
	if len(values) != len(limits) {
		return "", "", "", fmt.Errorf("row-scoped comparison reads %%d value rows and %%d limit rows; both are columns of the same rows", len(values), len(limits))
	}
	for i := range values {
		if err := CheckNumberReading(values[i]); err != nil {
			return "", "", "", err
		}
		if err := CheckNumberReading(limits[i]); err != nil {
			return "", "", "", err
		}
	}
	// A row that cannot be compared keeps its own reason; the first such row
	// in read order is reported. The value column is looked at before the
	// compared column, the order the evaluator reads the inputs in.
	reason, about := "", ""
	for i := range values {
		if values[i].State == "present" {
			continue
		}
		reason = %[2]sRowReason(values[i].State)
		about = %[8]q
		break
	}
	if reason == "" {
		for i := range limits {
			if limits[i].State == "present" {
				continue
			}
			reason = %[2]sRowReason(limits[i].State)
			about = %[12]q
			break
		}
	}
	every := %[13]s
	answer := "maybe"
	if %[2]s(values, limits) {
		if every {
			answer = "no"
		} else {
			answer = "yes"
		}
	} else if reason == "" {
		if every {
			answer = "yes"
		} else {
			answer = "no"
		}
	}
	settling := ""
	switch partialWrite {
	case "refutes on some rows":
		settling = "no"
	case "confirms on some rows":
		settling = "yes"
	}
	if answer == "maybe" {
		if reason != "" {
			return Undecided, reason, about, nil
		}
		return Undecided, "value-not-fetched", %[6]q, nil
	}
	if answer != settling && reason != "" {
		return Undecided, reason, about, nil
	}
	if answer == settling && partialWrite != "" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	if coverage == "complete" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	return Undecided, "relation-partially-read", %[6]q, nil
}

// %[2]sRowReason names why a row of one numeric input cannot be compared.
func %[2]sRowReason(state string) string {
	switch state {
	case "null":
		return "value-null"
	case "not-fetched":
		return "value-not-fetched"
	default:
		return "value-not-fetched"
	}
}

`

// unaryRowFile builds the decision and the check of one row operator that reads
// a sign or a zero: every-non-negative, every-non-zero, some-zero and
// some-negative. The evaluator's fold is the authority: a decisive row settles
// the rule before anything unread is reported, and the identity of the fold
// decides what an empty relation answers.
func unaryRowFile(packageName string, rule Rule, names ruleNames, resolved rowComparisonRule) ([]byte, error) {
	v := rule.Validation
	b := resolved.binding
	predicate := "value.Value.Sign() < 0"
	meaning := "every row's value is not negative"
	every := "true"
	switch b.Kind {
	case "every-non-zero":
		predicate = "value.Value.Sign() == 0"
		meaning = "every row's value is not zero"
	case "some-zero":
		predicate = "value.Value.Sign() == 0"
		meaning = "some row's value is zero"
		every = "false"
	case "some-negative":
		predicate = "value.Value.Sign() < 0"
		meaning = "some row's value is negative"
		every = "false"
	}
	meaning = meaning + " over the rows of " + string(v.Relation)
	source := fmt.Sprintf(unaryRowSource, packageName, names.Decision, names.Check,
		v.ID, v.Relation, string(b.ValueAttribute), predicate, meaning, b.PartialWrite, every)
	return withHeader(fmt.Sprintf("// Code generated by TEI from %s; DO NOT EDIT.", v.ID), []byte(source))
}

const unaryRowSource = `package %s

import "fmt"

// %[2]s reports whether one present row is decisive for the operator: the value
// the operator looks for, or the value it forbids. It looks at every row, so a
// decisive row is found even when another row cannot be read.
func %[2]s(values []NumberReading) bool {
	for i := range values {
		value := values[i]
		if value.State != "present" {
			continue
		}
		if %[7]s {
			return true
		}
	}
	return false
}

// %[3]s decides rule %[4]s: %[8]s.
// Value is %[5]s. The answer needs the coverage of the read and the operator's
// statement about a partly read relation (%[9]q).
func %[3]s(values, limits []NumberReading, coverage, partialWrite string) (Result, string, string, error) {
	switch coverage {
	case "complete", "partial", "unestablished":
	default:
		return "", "", "", fmt.Errorf("row operator received the unknown coverage %%q", coverage)
	}
	if partialWrite != "" && partialWrite != "refutes on some rows" && partialWrite != "confirms on some rows" {
		return "", "", "", fmt.Errorf("row operator received the unknown partial-read statement %%q", partialWrite)
	}
	for i := range values {
		if err := CheckNumberReading(values[i]); err != nil {
			return "", "", "", err
		}
	}
	// A row that cannot be read keeps its own reason; the first such row in
	// read order is reported.
	reason := ""
	for i := range values {
		if values[i].State == "present" {
			continue
		}
		reason = "value-" + values[i].State
		break
	}
	every := %[10]s
	answer := "maybe"
	if %[2]s(values) {
		if every {
			answer = "no"
		} else {
			answer = "yes"
		}
	} else if reason == "" {
		if every {
			answer = "yes"
		} else {
			answer = "no"
		}
	}
	if answer == "maybe" {
		return Undecided, reason, %[6]q, nil
	}
	settling := ""
	switch partialWrite {
	case "refutes on some rows":
		settling = "no"
	case "confirms on some rows":
		settling = "yes"
	}
	if answer != settling && reason != "" {
		return Undecided, reason, %[6]q, nil
	}
	if answer == settling && partialWrite != "" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	if coverage == "complete" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	return Undecided, "relation-partially-read", %[6]q, nil
}
`

// isDayRowKind reports whether the operator compares a day of each row with its
// deadline or cut-off.
func isDayRowKind(kind string) bool {
	switch kind {
	case "every-not-before", "every-not-after", "some-before", "some-after":
		return true
	}
	return false
}

// dayRowFile builds the decision and the check of one day row comparison. The
// evaluator is the authority: a counterexample or witness that was seen settles
// the rule before an unread row is reported, and the identity of the fold decides
// what an empty relation answers. A day is compared as the normalised day
// ("2006-01-02"), never as a number.
func dayRowFile(packageName string, rule Rule, names ruleNames, resolved rowComparisonRule) ([]byte, error) {
	v := rule.Validation
	b := resolved.binding
	comparison := "value.Day < bound.Day"
	meaning := "every row's day is not before its deadline"
	every := "true"
	switch b.Kind {
	case "every-not-after":
		comparison = "value.Day > bound.Day"
		meaning = "every row's day is not after its cut-off"
	case "some-before":
		meaning = "some row's day is before its deadline"
		every = "false"
	case "some-after":
		comparison = "value.Day > bound.Day"
		meaning = "some row's day is after its cut-off"
		every = "false"
	}
	boundAbout := string(b.LimitAttribute)
	if boundAbout == "" {
		// A plain day constant has no column. The reason then names the subject
		// day the reader could not read, which is the one an author can act on.
		boundAbout = string(b.ValueAttribute)
	}
	source := fmt.Sprintf(dayRowSource, packageName, names.Decision, names.Check,
		v.ID, v.Relation, string(b.ValueAttribute), boundAbout,
		comparison, meaning, b.PartialWrite, every)
	return withHeader(fmt.Sprintf("// Code generated by TEI from %s; DO NOT EDIT.", v.ID), []byte(source))
}

const dayRowSource = `package %s

import "fmt"

// %[2]s reports whether one row is decisive for the comparison: a day before its
// deadline, or after its cut-off. It looks at every row, so a decisive row is
// found even when another row cannot be read.
func %[2]s(values, bounds []RelationDateReading) bool {
	if len(values) != len(bounds) {
		return false
	}
	for i := range values {
		value, bound := values[i], bounds[i]
		if value.State != "present" || bound.State != "present" {
			continue
		}
		if %[8]s {
			return true
		}
	}
	return false
}

// %[3]s decides rule %[4]s: %[9]s over the rows of %[5]s.
// Value is %[6]s and the compared day is %[7]s. The answer needs the coverage
// of the read and the operator's statement about a partly read relation (%[10]q).
func %[3]s(values, bounds []RelationDateReading, coverage, partialWrite string) (Result, string, string, error) {
	switch coverage {
	case "complete", "partial", "unestablished":
	default:
		return "", "", "", fmt.Errorf("day comparison received the unknown coverage %%q", coverage)
	}
	if partialWrite != "" && partialWrite != "refutes on some rows" && partialWrite != "confirms on some rows" {
		return "", "", "", fmt.Errorf("day comparison received the unknown partial-read statement %%q", partialWrite)
	}
	if len(values) != len(bounds) {
		return "", "", "", fmt.Errorf("day comparison reads %%d value rows and %%d bound rows; both are columns of the same rows", len(values), len(bounds))
	}
	check := func(reading RelationDateReading) error {
		switch reading.State {
		case "present":
			if reading.Day == "" {
				return fmt.Errorf("day comparison received a present row without a day")
			}
		case "null", "not-fetched":
			if reading.Day != "" {
				return fmt.Errorf("day comparison received the %%s state together with a day", reading.State)
			}
		default:
			return fmt.Errorf("day comparison received the unknown state %%q", reading.State)
		}
		return nil
	}
	for i := range values {
		if err := check(values[i]); err != nil {
			return "", "", "", err
		}
		if err := check(bounds[i]); err != nil {
			return "", "", "", err
		}
	}
	// A row that cannot be compared keeps its own reason; the first such row in
	// read order is reported. The value is looked at before the bound, the order
	// the evaluator reads the inputs in.
	reason, about := "", ""
	for i := range values {
		if values[i].State == "present" {
			continue
		}
		reason = "value-" + values[i].State
		about = %[6]q
		break
	}
	if reason == "" {
		for i := range bounds {
			if bounds[i].State == "present" {
				continue
			}
			reason = "value-" + bounds[i].State
			about = %[7]q
			break
		}
	}
	every := %[11]s
	answer := "maybe"
	if %[2]s(values, bounds) {
		if every {
			answer = "no"
		} else {
			answer = "yes"
		}
	} else if reason == "" {
		if every {
			answer = "yes"
		} else {
			answer = "no"
		}
	}
	if answer == "maybe" {
		return Undecided, reason, about, nil
	}
	settling := ""
	switch partialWrite {
	case "refutes on some rows":
		settling = "no"
	case "confirms on some rows":
		settling = "yes"
	}
	if answer != settling && reason != "" {
		return Undecided, reason, about, nil
	}
	if answer == settling && partialWrite != "" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	if coverage == "complete" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	return Undecided, "relation-partially-read", %[6]q, nil
}
`

// isPresenceRowKind reports whether the operator asks, of every row, whether
// the row holds a value.
func isPresenceRowKind(kind string) bool {
	switch kind {
	case "every-present", "every-absent", "some-present", "some-absent":
		return true
	}
	return false
}

// presenceRowFile builds the decision and the check of one presence row
// operator. A row that holds a value is TriYes, a row that holds none is TriNo,
// and a row that was not read is unknown: the evaluator never takes an unread
// row as "no value".
func presenceRowFile(packageName string, rule Rule, names ruleNames, resolved rowComparisonRule) ([]byte, error) {
	v := rule.Validation
	b := resolved.binding
	presentDecisive, nullDecisive := "false", "true"
	meaning := "every row holds a value"
	every := "true"
	switch b.Kind {
	case "every-absent":
		presentDecisive, nullDecisive = "true", "false"
		meaning = "every row holds no value"
	case "some-present":
		presentDecisive, nullDecisive = "true", "false"
		meaning = "some row holds a value"
		every = "false"
	case "some-absent":
		presentDecisive, nullDecisive = "false", "true"
		meaning = "some row holds no value"
		every = "false"
	}
	source := fmt.Sprintf(presenceRowSource, packageName, names.Decision, names.Check,
		v.ID, v.Relation, string(b.ValueAttribute), presentDecisive, nullDecisive,
		meaning, b.PartialWrite, every)
	return withHeader(fmt.Sprintf("// Code generated by TEI from %s; DO NOT EDIT.", v.ID), []byte(source))
}

const presenceRowSource = `package %s

import "fmt"

// %[2]s reports whether one row decides the operator: a row that holds a value,
// or one that holds none, depending on the direction. A row that was not read
// decides nothing, so a decisive row is found even when another row is unknown.
func %[2]s(values []PresenceReading) (bool, error) {
		for i := range values {
		switch values[i].State {
		case "present":
			if %[7]s {
				return true, nil
			}
		case "null":
			if %[8]s {
				return true, nil
			}
		case "not-fetched":
		default:
			return false, fmt.Errorf("presence comparison received the unknown state %%q", values[i].State)
		}
	}
	return false, nil
}

// %[3]s decides rule %[4]s: %[9]s over the rows of %[5]s.
// Value is %[6]s. The answer needs the coverage of the read and the operator's
// statement about a partly read relation (%[10]q).
func %[3]s(values []PresenceReading, coverage, partialWrite string) (Result, string, string, error) {
	switch coverage {
	case "complete", "partial", "unestablished":
	default:
		return "", "", "", fmt.Errorf("presence comparison received the unknown coverage %%q", coverage)
	}
	if partialWrite != "" && partialWrite != "refutes on some rows" && partialWrite != "confirms on some rows" {
		return "", "", "", fmt.Errorf("presence comparison received the unknown partial-read statement %%q", partialWrite)
	}
	decisive, err := %[2]s(values)
	if err != nil {
		return "", "", "", err
	}
	// A row that was not read keeps its own reason; the first such row in
	// read order is reported.
	reason := ""
	for i := range values {
		if values[i].State != "not-fetched" {
			continue
		}
		reason = "value-not-fetched"
		break
	}
	every := %[11]s
	answer := "maybe"
	if decisive {
		if every {
			answer = "no"
		} else {
			answer = "yes"
		}
	} else if reason == "" {
		if every {
			answer = "yes"
		} else {
			answer = "no"
		}
	}
	if answer == "maybe" {
		return Undecided, reason, %[6]q, nil
	}
	settling := ""
	switch partialWrite {
	case "refutes on some rows":
		settling = "no"
	case "confirms on some rows":
		settling = "yes"
	}
	if answer != settling && reason != "" {
		return Undecided, reason, %[6]q, nil
	}
	if answer == settling && partialWrite != "" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	if coverage == "complete" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	return Undecided, "relation-partially-read", %[6]q, nil
}
`

// textRowFile builds the decision and the check of one text row comparison. The
// evaluator is the authority: an empty text is the counterexample or witness of
// the emptiness operators, and a difference is the counterexample or witness of
// the text comparisons. A text that was not read keeps its own reason.
func textRowFile(packageName string, rule Rule, names ruleNames, resolved rowComparisonRule) ([]byte, error) {
	v := rule.Validation
	b := resolved.binding
	binary := "false"
	predicate, binaryPredicate := `value.Text == ""`, `false`
	meaning := "every row's text is not empty"
	every := "true"
	switch b.Kind {
	case "some-empty":
		meaning = "some row's text is empty"
		every = "false"
	case "every-same-as":
		binary = "true"
		binaryPredicate = "value.Text != other.Text"
		meaning = "every row's text is the same as its other text"
	case "some-different-from":
		binary = "true"
		binaryPredicate = "value.Text != other.Text"
		meaning = "some row's text differs from its other text"
		every = "false"
	}
	otherAbout := string(b.LimitAttribute)
	if otherAbout == "" {
		otherAbout = string(b.ValueAttribute)
	}
	fmtArgs := []any{packageName, names.Decision, names.Check, v.ID, v.Relation,
		string(b.ValueAttribute), otherAbout, predicate, meaning, b.PartialWrite, every, binary, binaryPredicate}
	return withHeader(fmt.Sprintf("// Code generated by TEI from %s; DO NOT EDIT.", v.ID),
		[]byte(fmt.Sprintf(textRowSource, fmtArgs...)))
}

const textRowSource = `package %s

import "fmt"

// %[2]s reports whether one row decides the operator: a text that is empty,
// or a text that differs from its other text. A text that was not read decides
// nothing, so a decisive row is found even when another row is unknown.
func %[2]s(values, others []TextReading) (bool, error) {
	binary := %[12]s
	if binary && len(values) != len(others) {
		return false, fmt.Errorf("text comparison reads %%d value rows and %%d other rows; both are columns of the same rows", len(values), len(others))
	}
	for i := range values {
		value := values[i]
		if err := CheckTextReading(value); err != nil {
			return false, err
		}
		if binary {
			other := others[i]
			if err := CheckTextReading(other); err != nil {
				return false, err
			}
			if value.State == "present" && other.State == "present" && %[13]s {
				return true, nil
			}
			continue
		}
		if value.State == "present" && %[8]s {
			return true, nil
		}
	}
	return false, nil
}

// %[3]s decides rule %[4]s: %[9]s over the rows of %[5]s.
// Value is %[6]s and the compared text is %[7]s. The answer needs the coverage
// of the read and the operator's statement about a partly read relation (%[10]q).
func %[3]s(values, others []TextReading, coverage, partialWrite string) (Result, string, string, error) {
	switch coverage {
	case "complete", "partial", "unestablished":
	default:
		return "", "", "", fmt.Errorf("text comparison received the unknown coverage %%q", coverage)
	}
	if partialWrite != "" && partialWrite != "refutes on some rows" && partialWrite != "confirms on some rows" {
		return "", "", "", fmt.Errorf("text comparison received the unknown partial-read statement %%q", partialWrite)
	}
	binary := %[12]s
	if binary && len(values) != len(others) {
		return "", "", "", fmt.Errorf("text comparison reads %%d value rows and %%d other rows; both are columns of the same rows", len(values), len(others))
	}
	decisive, err := %[2]s(values, others)
	if err != nil {
		return "", "", "", err
	}
	// A row that was not read keeps its own reason; the first such row in
	// read order is reported. The value is looked at before the other text.
	reason, about := "", ""
	for i := range values {
		if values[i].State == "present" {
			continue
		}
		reason = "value-" + values[i].State
		about = %[6]q
		break
	}
	if reason == "" && binary {
		for i := range others {
			if others[i].State == "present" {
				continue
			}
			reason = "value-" + others[i].State
			about = %[7]q
			break
		}
	}
	every := %[11]s
	answer := "maybe"
	if decisive {
		if every {
			answer = "no"
		} else {
			answer = "yes"
		}
	} else if reason == "" {
		if every {
			answer = "yes"
		} else {
			answer = "no"
		}
	}
	if answer == "maybe" {
		return Undecided, reason, about, nil
	}
	settling := ""
	switch partialWrite {
	case "refutes on some rows":
		settling = "no"
	case "confirms on some rows":
		settling = "yes"
	}
	if answer != settling && reason != "" {
		return Undecided, reason, about, nil
	}
	if answer == settling && partialWrite != "" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	if coverage == "complete" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	return Undecided, "relation-partially-read", %[6]q, nil
}
`

// isTruthRowKind reports whether the operator asks, of every row, whether the
// row's truth is true or false.
func isTruthRowKind(kind string) bool {
	switch kind {
	case "every-is-true", "every-is-false", "some-is-true", "some-is-false":
		return true
	}
	return false
}

// truthRowFile builds the decision and the check of one truth row operator. A
// row that holds a truth is decided; a row that holds no truth or was not read
// keeps its own reason, and the `false` mapping turns an absent truth into the
// truth false only where the evaluator reads it.
func truthRowFile(packageName string, rule Rule, names ruleNames, resolved rowComparisonRule) ([]byte, error) {
	v := rule.Validation
	b := resolved.binding
	predicate := "!value.Truth"
	meaning := "every row's truth is true"
	every := "true"
	switch b.Kind {
	case "every-is-false":
		predicate = "value.Truth"
		meaning = "every row's truth is false"
	case "some-is-true":
		predicate = "value.Truth"
		meaning = "some row's truth is true"
		every = "false"
	case "some-is-false":
		predicate = "!value.Truth"
		meaning = "some row's truth is false"
		every = "false"
	}
	source := fmt.Sprintf(truthRowSource, packageName, names.Decision, names.Check,
		v.ID, v.Relation, string(b.ValueAttribute), predicate, meaning, b.PartialWrite, every)
	return withHeader(fmt.Sprintf("// Code generated by TEI from %s; DO NOT EDIT.", v.ID), []byte(source))
}

const truthRowSource = `package %s

import "fmt"

// %[2]s reports whether one row decides the operator: a truth that is not the
// asked one. A row that was not read decides nothing, so a decisive row is found
// even when another row is unknown.
func %[2]s(values []TruthReading) (bool, error) {
	for i := range values {
		value := values[i]
		if err := CheckTruthReading(value); err != nil {
			return false, err
		}
		if value.State != "present" {
			continue
		}
		if %[7]s {
			return true, nil
		}
	}
	return false, nil
}

// %[3]s decides rule %[4]s: %[8]s over the rows of %[5]s.
// Value is %[6]s. The answer needs the coverage of the read and the operator's
// statement about a partly read relation (%[9]q).
func %[3]s(values []TruthReading, coverage, partialWrite string) (Result, string, string, error) {
	switch coverage {
	case "complete", "partial", "unestablished":
	default:
		return "", "", "", fmt.Errorf("truth comparison received the unknown coverage %%q", coverage)
	}
	if partialWrite != "" && partialWrite != "refutes on some rows" && partialWrite != "confirms on some rows" {
		return "", "", "", fmt.Errorf("truth comparison received the unknown partial-read statement %%q", partialWrite)
	}
	decisive, err := %[2]s(values)
	if err != nil {
		return "", "", "", err
	}
	// A row that was not read or holds no value keeps its own reason; the first
	// such row in read order is reported.
	reason := ""
	for i := range values {
		if values[i].State == "present" {
			continue
		}
		reason = "value-" + values[i].State
		break
	}
	every := %[10]s
	answer := "maybe"
	if decisive {
		if every {
			answer = "no"
		} else {
			answer = "yes"
		}
	} else if reason == "" {
		if every {
			answer = "yes"
		} else {
			answer = "no"
		}
	}
	if answer == "maybe" {
		return Undecided, reason, %[6]q, nil
	}
	settling := ""
	switch partialWrite {
	case "refutes on some rows":
		settling = "no"
	case "confirms on some rows":
		settling = "yes"
	}
	if answer != settling && reason != "" {
		return Undecided, reason, %[6]q, nil
	}
	if answer == settling && partialWrite != "" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	if coverage == "complete" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	return Undecided, "relation-partially-read", %[6]q, nil
}
`

// isRangeRowKind reports whether the operator compares each row's value with a
// low and a high bound.
func isRangeRowKind(kind string) bool {
	switch kind {
	case "every-within", "some-outside":
		return true
	}
	return false
}

// rangeRowFile builds the decision and the check of one range comparison: every
// row's value lies within its low and high, or some row's value lies outside
// them. A row whose low is above its high is a wrong specification and is
// reported, not compared.
func rangeRowFile(packageName string, rule Rule, names ruleNames, resolved rowComparisonRule) ([]byte, error) {
	v := rule.Validation
	b := resolved.binding
	meaning := "every row's value is within its low and high"
	every := "true"
	if b.Kind == "some-outside" {
		meaning = "some row's value is outside its low and high"
		every = "false"
	}
	lowAbout := string(b.LowAttribute)
	if lowAbout == "" {
		lowAbout = string(b.ValueAttribute)
	}
	highAbout := string(b.HighAttribute)
	if highAbout == "" {
		highAbout = string(b.ValueAttribute)
	}
	source := fmt.Sprintf(rangeRowSource, packageName, names.Decision, names.Check,
		v.ID, v.Relation, string(b.ValueAttribute), lowAbout, highAbout,
		meaning, b.PartialWrite, every)
	return withHeader(fmt.Sprintf("// Code generated by TEI from %s; DO NOT EDIT.", v.ID), []byte(source))
}

const rangeRowSource = `package %s

import "fmt"

// %[2]s reports whether one row decides the comparison: a value below its low
// or above its high. A row that was not read decides nothing, so a decisive row
// is found even when another row cannot be compared.
func %[2]s(values, lows, highs []NumberReading) (bool, error) {
	if len(values) != len(lows) || len(values) != len(highs) {
		return false, fmt.Errorf("range comparison reads %%d value rows, %%d low rows and %%d high rows; all are columns of the same rows", len(values), len(lows), len(highs))
	}
	for i := range values {
		for _, reading := range []NumberReading{values[i], lows[i], highs[i]} {
			if err := CheckNumberReading(reading); err != nil {
				return false, err
			}
		}
		value, low, high := values[i], lows[i], highs[i]
		if low.State != "present" || high.State != "present" {
			continue
		}
		if low.Value.Cmp(high.Value) > 0 {
			return false, fmt.Errorf("row %%d states low (%%s) above high (%%s); the range specification is wrong", i, low.Value.RatString(), high.Value.RatString())
		}
		if value.State != "present" {
			continue
		}
		if value.Value.Cmp(low.Value) < 0 || value.Value.Cmp(high.Value) > 0 {
			return true, nil
		}
	}
	return false, nil
}

// %[3]s decides rule %[4]s: %[9]s over the rows of %[5]s.
// Value is %[6]s, the low bound %[7]s and the high bound %[8]s. The answer needs
// the coverage of the read and the operator's statement about a partly read
// relation (%[10]q).
func %[3]s(values, lows, highs []NumberReading, coverage, partialWrite string) (Result, string, string, error) {
	switch coverage {
	case "complete", "partial", "unestablished":
	default:
		return "", "", "", fmt.Errorf("range comparison received the unknown coverage %%q", coverage)
	}
	if partialWrite != "" && partialWrite != "refutes on some rows" && partialWrite != "confirms on some rows" {
		return "", "", "", fmt.Errorf("range comparison received the unknown partial-read statement %%q", partialWrite)
	}
	if len(values) != len(lows) || len(values) != len(highs) {
		return "", "", "", fmt.Errorf("range comparison reads %%d value rows, %%d low rows and %%d high rows; all are columns of the same rows", len(values), len(lows), len(highs))
	}
	decisive, err := %[2]s(values, lows, highs)
	if err != nil {
		return "", "", "", err
	}
	// A row that cannot be compared keeps its own reason; the first such row in
	// read order is reported. The value is looked at before the bounds.
	reason, about := "", ""
	for i := range values {
		if values[i].State == "present" {
			continue
		}
		reason = "value-" + values[i].State
		about = %[6]q
		break
	}
	if reason == "" {
		for i := range lows {
			if lows[i].State == "present" {
				continue
			}
			reason = "value-" + lows[i].State
			about = %[7]q
			break
		}
	}
	if reason == "" {
		for i := range highs {
			if highs[i].State == "present" {
				continue
			}
			reason = "value-" + highs[i].State
			about = %[8]q
			break
		}
	}
	every := %[11]s
	answer := "maybe"
	if decisive {
		if every {
			answer = "no"
		} else {
			answer = "yes"
		}
	} else if reason == "" {
		if every {
			answer = "yes"
		} else {
			answer = "no"
		}
	}
	if answer == "maybe" {
		return Undecided, reason, about, nil
	}
	settling := ""
	switch partialWrite {
	case "refutes on some rows":
		settling = "no"
	case "confirms on some rows":
		settling = "yes"
	}
	if answer != settling && reason != "" {
		return Undecided, reason, about, nil
	}
	if answer == settling && partialWrite != "" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	if coverage == "complete" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	return Undecided, "relation-partially-read", %[6]q, nil
}
`

// isAnyRowKind reports whether the operator compares values of any declared
// type.
func isAnyRowKind(kind string) bool {
	switch kind {
	case "any-every-same-as", "any-every-different-from", "any-some-same-as", "any-some-different-from":
		return true
	}
	return false
}

// isAnyKind reports whether a root type is one an any comparison can read.
func isAnyKind(kind string) bool {
	switch kind {
	case "number", "date", "text", "truth":
		return true
	}
	return false
}

// anyRowFile builds the decision and the check of one any comparison: every row's
// value is the same as its other value, or differs from it, or one row is. Two
// values read as different kinds are never the same, even when they spell the
// same characters.
func anyRowFile(packageName string, rule Rule, names ruleNames, resolved rowComparisonRule) ([]byte, error) {
	v := rule.Validation
	b := resolved.binding
	predicate := "!SameAny(value, other)"
	meaning := "every row's value is the same as its other value"
	every := "true"
	switch b.Kind {
	case "any-every-different-from":
		predicate = "SameAny(value, other)"
		meaning = "every row's value differs from its other value"
	case "any-some-same-as":
		predicate = "SameAny(value, other)"
		meaning = "some row's value is the same as its other value"
		every = "false"
	case "any-some-different-from":
		meaning = "some row's value differs from its other value"
		every = "false"
	}
	otherAbout := string(b.LimitAttribute)
	if otherAbout == "" {
		otherAbout = string(b.ValueAttribute)
	}
	source := fmt.Sprintf(anyRowSource, packageName, names.Decision, names.Check,
		v.ID, v.Relation, string(b.ValueAttribute), otherAbout, predicate, meaning, b.PartialWrite, every)
	return withHeader(fmt.Sprintf("// Code generated by TEI from %s; DO NOT EDIT.", v.ID), []byte(source))
}

const anyRowSource = `package %s

import "fmt"

// %[2]s reports whether one row decides the comparison: values that are the
// same, or that differ, depending on the direction. A row that was not read
// decides nothing, so a decisive row is found even when another row is unknown.
func %[2]s(values, others []AnyReading) (bool, error) {
	if len(values) != len(others) {
		return false, fmt.Errorf("any comparison reads %%d value rows and %%d other rows; both are columns of the same rows", len(values), len(others))
	}
	for i := range values {
		value, other := values[i], others[i]
		if err := CheckAnyReading(value); err != nil {
			return false, err
		}
		if err := CheckAnyReading(other); err != nil {
			return false, err
		}
		if value.State != "present" || other.State != "present" {
			continue
		}
		if %[8]s {
			return true, nil
		}
	}
	return false, nil
}

// %[3]s decides rule %[4]s: %[9]s over the rows of %[5]s.
// Value is %[6]s and the compared value is %[7]s. The answer needs the coverage
// of the read and the operator's statement about a partly read relation (%[10]q).
func %[3]s(values, others []AnyReading, coverage, partialWrite string) (Result, string, string, error) {
	switch coverage {
	case "complete", "partial", "unestablished":
	default:
		return "", "", "", fmt.Errorf("any comparison received the unknown coverage %%q", coverage)
	}
	if partialWrite != "" && partialWrite != "refutes on some rows" && partialWrite != "confirms on some rows" {
		return "", "", "", fmt.Errorf("any comparison received the unknown partial-read statement %%q", partialWrite)
	}
	if len(values) != len(others) {
		return "", "", "", fmt.Errorf("any comparison reads %%d value rows and %%d other rows; both are columns of the same rows", len(values), len(others))
	}
	decisive, err := %[2]s(values, others)
	if err != nil {
		return "", "", "", err
	}
	// A row that was not read keeps its own reason; the first such row in read
	// order is reported. The value is looked at before the other value.
	reason, about := "", ""
	for i := range values {
		if values[i].State == "present" {
			continue
		}
		reason = "value-" + values[i].State
		about = %[6]q
		break
	}
	if reason == "" {
		for i := range others {
			if others[i].State == "present" {
				continue
			}
			reason = "value-" + others[i].State
			about = %[7]q
			break
		}
	}
	every := %[11]s
	answer := "maybe"
	if decisive {
		if every {
			answer = "no"
		} else {
			answer = "yes"
		}
	} else if reason == "" {
		if every {
			answer = "yes"
		} else {
			answer = "no"
		}
	}
	if answer == "maybe" {
		return Undecided, reason, about, nil
	}
	settling := ""
	switch partialWrite {
	case "refutes on some rows":
		settling = "no"
	case "confirms on some rows":
		settling = "yes"
	}
	if answer != settling && reason != "" {
		return Undecided, reason, about, nil
	}
	if answer == settling && partialWrite != "" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	if coverage == "complete" {
		if answer == "no" {
			return NotSatisfied, "", "", nil
		}
		return Satisfied, "", "", nil
	}
	return Undecided, "relation-partially-read", %[6]q, nil
}
`
