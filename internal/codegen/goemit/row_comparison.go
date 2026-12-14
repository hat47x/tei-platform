package goemit

import (
	"fmt"

	"tei/internal/core"
	"tei/internal/semantic"
)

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
	if isUnaryRowKind(binding.Kind) {
		// The unary kinds were checked above: no bound, no named input.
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
		if mapping != "zero" {
			return reject("reads only the absent mapping `zero`")
		}
		switch binding.Kind {
		case "some-above", "some-below", "some-zero", "some-negative", "every-non-zero":
			return reject("the existential comparisons and every-non-zero read no absent mapping")
		}
	}
	switch binding.PartialWrite {
	case "", "refutes on some rows", "confirms on some rows":
	default:
		return reject("carries an unknown partial-read statement")
	}
	if !isUnaryRowKind(binding.Kind) && len(v.Inputs) == 0 {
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
