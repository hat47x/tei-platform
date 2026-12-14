package syntax

import (
	"fmt"
	"math/big"
	"strings"

	"tei/internal/core"
	"tei/internal/decisiontable"
	"tei/internal/semantic"
)

// This file reads a business decision written as a table:
//
//	<!-- tei: decision of sales.order_line.discount_rate unique -->
//	| member_class | purchase_amount | answer |
//	| --- | --- | --- |
//	| standard | 0 ..< 10000 | 0 |
//	| standard | 10000 .. | 5 |
//	| premium | 0 .. | 10 |
//
// The document above the table is the business statement, the table is the
// decision. Each column but the last names an input by the name the decision's
// operator declares. The last column is the answer of the row.
//
// A cell is one of three writings:
//
//	0 ..< 10000   the numbers in [0, 10000), from the first up to but not
//	              including the second
//	10000 ..      the numbers from 10000 up, with no upper end
//	10000         exactly 10000
//
// The separators are `..` for "up to and including" and `..<` for "up to but
// not including". A side may be absent: `10000 ..` has no upper end and
// `..< 10000` has no lower end. Both sides absent is refused, because the cell
// would state no condition at all.
//
// Only this one writing is read. It is not a notation a business reader has to
// learn from a manual: `..` and `..<` are the two separators of a range, and a
// bound written alone selects exactly that number. The table keeps the bytes
// the author wrote, so a later view can render the same statement in another
// form without changing the source.
//
// A number cell names a range of one input. A text cell names the exact value
// it is written as, without its quotes (section 8.3 writes a text in quotes).
// A truth cell names true or false.
//
// The mark states the hit policy. This reader knows one policy, `unique`: the
// inputs of one record select exactly one row. More than one row and no row are
// reported by the analysis, not by this reader: they are findings about the
// decision, not failures to read it.
//
// The reader does not decide what the answer means, whether the decision's
// operator exists, or whether the answer is an output of it. It reads the table
// and the spans of every cell, so a later stage can refuse what does not fit
// the whole Workspace at the exact cell the author wrote.

// DecisionHitPolicy is the rule for selecting a row among those whose
// conditions hold. Only one policy is read; a second is added when a business
// statement needs it, not before.
// The decision-table vocabularies are defined in internal/decisiontable, so the
// fixed-World API build (which must not link this package) shares one
// definition with the authoring side instead of keeping a second copy. These
// aliases keep every name this package published.
type DecisionHitPolicy = decisiontable.DecisionHitPolicy

const DecisionHitPolicyUnique = decisiontable.DecisionHitPolicyUnique

// DecisionHitPolicyFirst is the first row in table order that applies.
const DecisionHitPolicyFirst = decisiontable.DecisionHitPolicyFirst

type DecisionCellKind = decisiontable.DecisionCellKind

const (
	DecisionCellNumberRange = decisiontable.DecisionCellNumberRange
	DecisionCellExactValue  = decisiontable.DecisionCellExactValue
)

type DecisionRange = decisiontable.DecisionRange

type DecisionAnswerKind = decisiontable.DecisionAnswerKind

// DecisionDependency is one decision this decision is applied after, written
// `after <operator>` in the mark. It states an order between two tables: the
// named decision must be decided first, and a chain that comes back to its
// start is reported as a cycle.
//
// The span is a source position, so this type lives here rather than with the
// meaning the shared decisiontable package holds.
type DecisionDependency struct {
	// Operator is the decision that must be decided first.
	Operator core.CanonicalID
	// Span is the bytes of the reference.
	Span Anchor
	// Takes is the input of THIS decision that the earlier answer feeds, when
	// the mark states one. It is empty when the mark states only the order.
	//
	// The order and the feed are stated in one word of the mark so the table
	// says which answer it reads, instead of the caller saying it on the
	// command line (plan/design/BRMS_DECISION_ANALYSIS_INTEGRATION_2026-11.md
	// §67.2 候補B). A dependency without Takes is an order alone: the earlier
	// decision is decided first, and nothing it answers is offered.
	Takes string
	// TakesSpan is where the input is written, for a refusal at its words.
	TakesSpan Anchor
}

const (
	DecisionAnswerNumber = decisiontable.DecisionAnswerNumber
	DecisionAnswerText   = decisiontable.DecisionAnswerText
	DecisionAnswerTruth  = decisiontable.DecisionAnswerTruth
)

// DecisionDerivation states how one truth input of a decision is derived from
// rules the Workspace declares, written in the mark as
// `derives <input> from <rule>[,<rule>...]`.
//
// A derivation is a statement about where a fact comes from, not an evaluation:
// this package only reads the words. Whether the input exists, whether it is a
// truth input, whether the named rules exist, and how their three-valued
// results combine into one truth value, is decided against the whole Workspace
// by the caller that has the rules.
type DecisionDerivation struct {
	// Input is the input the derivation fills.
	Input string
	// InputSpan is where the input name is written.
	InputSpan Anchor
	// Rules are the rules whose results are combined, in written order.
	Rules []core.CanonicalID
	// RuleSpans are where each rule reference is written, in the same order.
	RuleSpans []Anchor
	// Span covers the whole derivation.
	Span Anchor
}

// DecisionCell is one condition cell, read and kept with where it is written.
// DecisionDomain is the set of records a decision claims to answer for, when
// the table states more than its own rows.
type DecisionDomain struct {
	// Input is the column the domain speaks about.
	Input string
	// Range is the domain's own range, in the input's kind.
	Range DecisionRange
	// Written is the range as the author wrote it.
	Written string
	// Span is the bytes of the range.
	Span Anchor
}
type DecisionCell struct {
	// Kind is what the cell states.
	Kind DecisionCellKind
	// Range is set when Kind is DecisionCellNumberRange.
	Range DecisionRange
	// Value is the exact value a text or truth cell states, without the quotes
	// of a text. It is set when Kind is DecisionCellExactValue.
	Value string
	// Written is the cell as the author wrote it.
	Written string
	// Span is the bytes of the cell.
	Span Anchor
}

// DecisionRow is one row of a decision table: the condition of every input and
// the answer the row states.
type DecisionRow struct {
	Conditions []DecisionCell
	// Answer is the answer cell as written, and where it is.
	Answer     string
	AnswerSpan Anchor
}

// DecisionAuthoring is one parsed decision table. It names the operator whose
// inputs the condition columns are; whether that operator exists, and whether
// its inputs are the ones the table names, is decided against the whole
// Workspace, not here.
type DecisionAuthoring struct {
	Mark     Anchor
	Operator core.CanonicalID
	// OperatorSpan is the bytes the operator reference is written in.
	OperatorSpan Anchor
	HitPolicy    DecisionHitPolicy
	// Domains state, per input, the records the decision claims to answer for.
	// A table with no domain answers only what its rows say; the gap analysis
	// then proves nothing below the lowest bound the rows write.
	Domains []DecisionDomain
	// After names the decisions this one is applied after, written
	// `after <operator>` in the mark.
	After []DecisionDependency
	// Derivations state, per truth input, the rules that derive its value,
	// written `derives <input> from <rule>` in the mark.
	Derivations []DecisionDerivation
	// AnswerKind is the kind every answer cell is written as. It is empty when
	// the mark states none; the table then keeps each cell as written and
	// nothing checks it.
	AnswerKind DecisionAnswerKind
	// AnswerKindSpan is where the answer kind is written.
	AnswerKindSpan Anchor
	// Inputs are the condition columns, in table order.
	Inputs []MarkdownCell
	// Rows are the body rows, in table order. The row order is the table's own
	// order and is not a priority: under unique, a second matching row is a
	// finding whatever the order.
	Rows []DecisionRow
}

// decisionDots is the separator that states a range in two dots, and the
// separator that states the same with an upper bound not included.
const (
	decisionRangeClosedSeparator = ".."
	decisionRangeOpenSeparator   = "..<"
)

// decisionAnswerHeader is the fixed name of the answer column.
const decisionAnswerHeader = "answer"

// parseDecisionDomains reads the bounds a decision's mark states after the hit
// policy. Each bound is written `<input> <range>`, with the range in the same
// writing a condition cell uses.
// parseDecisionMarkTail reads what a decision's mark states after the hit
// policy: the bounds on the records the decision answers for, the kind its
// answers are written as, and the decisions it is applied after.
//
//	within <input> <range>   the records the decision claims to answer for
//	answers <kind>           number, text or truth; every answer cell must be one
//	after <operator>         a decision this one is applied after
//
// The three may appear in any order. `within` may appear once per input,
// `answers` once per table, and `after` once per decision. The words of a range
// are one cell in a table but several words here, so the reader takes the range
// as every word up to the next keyword.
func parseDecisionMarkTail(words []MarkdownCell, mark Anchor) ([]DecisionDomain, DecisionAnswerKind, Anchor, []DecisionDependency, []DecisionDerivation, error) {
	if len(words) == 0 {
		return nil, "", Anchor{}, nil, nil, nil
	}
	markError := func(message string) error {
		return &ParseError{Pos: mark.Start, End: mark.End, Msg: message}
	}
	var domains []DecisionDomain
	var answerKind DecisionAnswerKind
	var answerKindSpan Anchor
	var afters []DecisionDependency
	var derivations []DecisionDerivation
	seenDerived := map[string]bool{}
	seenDecisions := map[core.CanonicalID]bool{}
	seen := map[string]bool{}
	i := 0
	for i < len(words) {
		switch words[i].Text {
		case "after":
			if i+1 >= len(words) {
				return nil, "", Anchor{}, nil, nil, markError("after names a decision: after <operator>")
			}
			reference := words[i+1]
			if !strings.Contains(reference.Text, ".") {
				return nil, "", Anchor{}, nil, nil, cellError(reference, fmt.Sprintf("decision %q is not a qualified canonical id; write it with its namespace", reference.Text))
			}
			operator, err := core.ParseCanonicalID(reference.Text)
			if err != nil {
				return nil, "", Anchor{}, nil, nil, cellError(reference, err.Error())
			}
			if seenDecisions[operator] {
				return nil, "", Anchor{}, nil, nil, cellError(reference, fmt.Sprintf("decision %s is named more than once after; one decision is applied after another once", operator))
			}
			seenDecisions[operator] = true
			dependency := DecisionDependency{Operator: operator, Span: reference.Anchor}
			i += 2
			// The mark may state which input of this decision the earlier
			// answer feeds: `after sales.rate takes band`. The order alone is
			// still read when no input is stated.
			if i < len(words) && words[i].Text == "takes" {
				if i+1 >= len(words) {
					return nil, "", Anchor{}, nil, nil, cellError(words[i], "takes names the input the earlier answer feeds: takes <input>")
				}
				input := words[i+1]
				if _, err := core.ParseLocalName(input.Text); err != nil {
					return nil, "", Anchor{}, nil, nil, cellError(input, fmt.Sprintf("input %q is not a usable input name: %v", input.Text, err))
				}
				dependency.Takes = input.Text
				dependency.TakesSpan = input.Anchor
				i += 2
			}
			afters = append(afters, dependency)
		case "answers":
			if answerKind != "" {
				return nil, "", Anchor{}, nil, nil, cellError(words[i], "the answer kind is stated more than once; one table has one answer kind")
			}
			if i+1 >= len(words) {
				return nil, "", Anchor{}, nil, nil, markError("answers names a kind: answers number, answers text or answers truth")
			}
			kindCell := words[i+1]
			switch DecisionAnswerKind(kindCell.Text) {
			case DecisionAnswerNumber, DecisionAnswerText, DecisionAnswerTruth:
				answerKind, answerKindSpan = DecisionAnswerKind(kindCell.Text), kindCell.Anchor
			default:
				return nil, "", Anchor{}, nil, nil, cellError(kindCell, fmt.Sprintf("answer kind %q is not one this tei reads; write number, text or truth", kindCell.Text))
			}
			i += 2
		case "within":
			if i+1 >= len(words) {
				return nil, "", Anchor{}, nil, nil, markError("within names an input and a range: <!-- tei: decision of <operator> unique within 0 .. -->")
			}
			name := words[i+1].Text
			if seen[name] {
				return nil, "", Anchor{}, nil, nil, cellError(words[i+1], fmt.Sprintf("input %q is bounded more than once; one input has one domain", name))
			}
			seen[name] = true
			i += 2
			start := i
			for i < len(words) && words[i].Text != "within" && words[i].Text != "answers" && words[i].Text != "after" && words[i].Text != "derives" {
				i++
			}
			if start == i {
				return nil, "", Anchor{}, nil, nil, markError(fmt.Sprintf("within %s states no range", name))
			}
			written := joinDecisionWords(words[start:i])
			cell := MarkdownCell{Text: written, Anchor: anchorOf(words[start], words[i-1])}
			condition, err := parseDecisionCell(cell)
			if err != nil {
				return nil, "", Anchor{}, nil, nil, err
			}
			if condition.Kind != DecisionCellNumberRange {
				return nil, "", Anchor{}, nil, nil, cellError(cell, fmt.Sprintf("the domain of input %s is %q; a domain bounds a number with a range", name, written))
			}
			domains = append(domains, DecisionDomain{
				Input:   name,
				Range:   condition.Range,
				Written: written,
				Span:    cell.Anchor,
			})
		case "derives":
			// `derives <input> from <rule>[,<rule>...]` states where one truth
			// input of the decision comes from. It names rules the Workspace
			// declares; this reader keeps the words and their spans.
			if i+2 >= len(words) {
				return nil, "", Anchor{}, nil, nil, markError("derives names an input and a rule: derives <input> from <rule>")
			}
			input := words[i+1]
			if words[i+2].Text != "from" {
				return nil, "", Anchor{}, nil, nil, cellError(words[i+2], "derives states where the input comes from: derives <input> from <rule>")
			}
			if seenDerived[input.Text] {
				return nil, "", Anchor{}, nil, nil, cellError(input, fmt.Sprintf("input %q is derived more than once; one input has one derivation", input.Text))
			}
			seenDerived[input.Text] = true
			i += 3
			derivation := DecisionDerivation{Input: input.Text, InputSpan: input.Anchor}
			start := i
			for i < len(words) && words[i].Text != "within" && words[i].Text != "answers" && words[i].Text != "after" && words[i].Text != "derives" {
				reference := words[i]
				if !strings.Contains(reference.Text, ".") {
					return nil, "", Anchor{}, nil, nil, cellError(reference, fmt.Sprintf("rule %q is not a qualified canonical id; write it with its namespace", reference.Text))
				}
				rule, err := core.ParseCanonicalID(reference.Text)
				if err != nil {
					return nil, "", Anchor{}, nil, nil, cellError(reference, err.Error())
				}
				derivation.Rules = append(derivation.Rules, rule)
				derivation.RuleSpans = append(derivation.RuleSpans, reference.Anchor)
				i++
			}
			if start == i {
				return nil, "", Anchor{}, nil, nil, markError(fmt.Sprintf("derives %s states no rule", input.Text))
			}
			derivation.Span = anchorOf(input, words[i-1])
			derivations = append(derivations, derivation)
		default:
			return nil, "", Anchor{}, nil, nil, cellError(words[i], fmt.Sprintf("after the hit policy, write within <input> <range>, answers <kind>, after <operator> or derives <input> from <rule>, not %q", words[i].Text))
		}
	}
	return domains, answerKind, answerKindSpan, afters, derivations, nil
}

// joinDecisionWords writes a range the way the author wrote it, with single
// spaces between the words.
func joinDecisionWords(words []MarkdownCell) string {
	parts := make([]string, 0, len(words))
	for _, word := range words {
		parts = append(parts, word.Text)
	}
	return strings.Join(parts, " ")
}

// anchorOf covers the bytes from the first word to the last.
func anchorOf(first, last MarkdownCell) Anchor {
	return Anchor{Start: first.Anchor.Start, End: last.Anchor.End}
}

// ParseDecisionTable reads a marked table as a business decision.
func ParseDecisionTable(table MarkdownTable) (DecisionAuthoring, error) {
	var out DecisionAuthoring
	out.Mark = table.Mark
	markError := func(message string) error {
		return &ParseError{Pos: table.Mark.Start, End: table.Mark.End, Msg: message}
	}
	words := table.Words
	if len(words) < 3 || words[0].Text != "decision" || words[1].Text != "of" {
		return out, markError("unknown tei mark; a decision is marked <!-- tei: decision of <operator> <hit policy> -->")
	}
	reference := words[2]
	if !strings.Contains(reference.Text, ".") {
		return out, cellError(reference, fmt.Sprintf("operator %q is not a qualified canonical id; write it with its namespace", reference.Text))
	}
	operator, err := core.ParseCanonicalID(reference.Text)
	if err != nil {
		return out, cellError(reference, err.Error())
	}
	out.Operator, out.OperatorSpan = operator, reference.Anchor
	if len(words) < 4 {
		return out, markError("a decision names its hit policy after the operator: <!-- tei: decision of <operator> unique -->")
	}
	policyCell := words[3]
	switch DecisionHitPolicy(policyCell.Text) {
	case DecisionHitPolicyUnique:
		out.HitPolicy = DecisionHitPolicyUnique
	case DecisionHitPolicyFirst:
		out.HitPolicy = DecisionHitPolicyFirst
	default:
		return out, cellError(policyCell, fmt.Sprintf("hit policy %q is not one this tei reads; write unique or first", policyCell.Text))
	}
	// The mark may bound the records the decision answers for, after the hit
	// policy: `within <input> <range>`, and a second `within` for a second
	// input. The bound keeps the bytes the author wrote and is read the way a
	// condition cell is, so a reader learns one range writing rather than two.
	domains, answerKind, answerKindSpan, afters, derivations, err := parseDecisionMarkTail(words[4:], table.Mark)
	if err != nil {
		return out, err
	}
	out.Domains = domains
	out.Derivations = derivations
	out.AnswerKind, out.AnswerKindSpan = answerKind, answerKindSpan
	out.After = afters
	if len(table.Header) < 2 {
		return out, markError("a decision table needs at least one condition column and the answer column")
	}

	// The last column is the answer. Every column before it names an input.
	header := table.Header
	for _, cell := range header {
		if cell.Text == "" {
			return out, cellError(cell, "a column header is empty; name an input, or the answer column")
		}
	}
	answerIndex := len(header) - 1
	if header[answerIndex].Text != decisionAnswerHeader {
		return out, cellError(header[answerIndex], fmt.Sprintf("the last column of a decision table is the answer; name it %q, not %q", decisionAnswerHeader, header[answerIndex].Text))
	}
	seen := map[string]Anchor{}
	for i := 0; i < answerIndex; i++ {
		cell := header[i]
		if cell.Text == decisionAnswerHeader {
			return out, cellError(cell, fmt.Sprintf("the answer column is named %q; an input cannot take that name", decisionAnswerHeader))
		}
		if prior, repeated := seen[cell.Text]; repeated {
			return out, &ParseError{Pos: prior.Start, End: prior.End,
				Msg: fmt.Sprintf("input %q appears in more than one column; one input is written once", cell.Text)}
		}
		seen[cell.Text] = cell.Anchor
		out.Inputs = append(out.Inputs, cell)
	}
	if len(table.Rows) == 0 {
		return out, markError("a decision table states at least one row; the rows are the decision")
	}

	for _, row := range table.Rows {
		parsed := DecisionRow{
			Answer:     row[answerIndex].Text,
			AnswerSpan: row[answerIndex].Anchor,
		}
		if parsed.Answer == "" {
			return out, cellError(row[answerIndex], "the answer cell is empty; every row states its answer")
		}
		for i := 0; i < answerIndex; i++ {
			cell := row[i]
			if cell.Text == "" {
				// An empty condition cell states no condition. Under unique,
				// "no condition" would silently match every record, so it is
				// refused here rather than read as a match-all.
				return out, cellError(cell, fmt.Sprintf("the condition cell of input %q is empty; write the range or value the row applies to", header[i].Text))
			}
			condition, err := parseDecisionCell(cell)
			if err != nil {
				return out, err
			}
			parsed.Conditions = append(parsed.Conditions, condition)
		}
		out.Rows = append(out.Rows, parsed)
	}
	return out, nil
}

// parseDecisionCell reads one condition cell in the writing section 8.3 and
// the decision section fix.
func parseDecisionCell(cell MarkdownCell) (DecisionCell, error) {
	text := cell.Text
	condition := DecisionCell{Written: text, Span: cell.Anchor}
	// A text states itself with its quotes, so a quoted cell is read as a text
	// before the two dots are looked for: a text may contain dots.
	if isDecisionTextValue(text) {
		condition.Kind = DecisionCellExactValue
		condition.Value = text[1 : len(text)-1]
		return condition, nil
	}
	switch {
	case strings.Contains(text, decisionRangeOpenSeparator):
		// `..<` does not include its upper bound; its lower bound, when
		// written, is included.
		bounds := strings.Split(text, decisionRangeOpenSeparator)
		lower, upper, err := parseDecisionBounds(bounds, cell)
		if err != nil {
			return condition, err
		}
		condition.Kind = DecisionCellNumberRange
		condition.Range = DecisionRange{Lower: lower, LowerClosed: lower != nil, Upper: upper, UpperClosed: false}
		return condition, nil
	case strings.Contains(text, "...") && !strings.Contains(text, decisionRangeClosedSeparator):
		return condition, cellError(cell, fmt.Sprintf("condition %q is not a range; a range is written with two dots, as in 0 ..< 10000 or 0 ..", text))
	case strings.Contains(text, decisionRangeClosedSeparator):
		// A third dot would read as a number `. 10`, so it is refused as a
		// writing of a range rather than as a malformed bound.
		if strings.Contains(text, "...") {
			return condition, cellError(cell, fmt.Sprintf("condition %q is not a range; a range is written with two dots, as in 0 ..< 10000 or 0 ..", text))
		}
		// `..` includes both bounds that it writes.
		parts := strings.Split(text, decisionRangeClosedSeparator)
		lower, upper, err := parseDecisionBounds(parts, cell)
		if err != nil {
			return condition, err
		}
		condition.Kind = DecisionCellNumberRange
		condition.Range = DecisionRange{Lower: lower, LowerClosed: lower != nil, Upper: upper, UpperClosed: upper != nil}
		return condition, nil
	}
	if value, err := semantic.ParseOperatorCaseValue(text); err == nil {
		condition.Kind = DecisionCellNumberRange
		condition.Range = DecisionRange{Lower: value, LowerClosed: true, Upper: value, UpperClosed: true}
		return condition, nil
	}
	if isDecisionTextValue(text) {
		condition.Kind = DecisionCellExactValue
		condition.Value = text[1 : len(text)-1]
		return condition, nil
	}
	if text == "true" || text == "false" {
		condition.Kind = DecisionCellExactValue
		condition.Value = text
		return condition, nil
	}
	return condition, cellError(cell, fmt.Sprintf("condition %q is not a range (for example 0 ..< 10000 or 0 ..), a number, a text in quotes, or the word true or false", text))
}

// parseDecisionBounds reads the two sides of a range. A side may be absent:
// `10000 ..` states a range with no upper end, and `..< 10000` a range with no
// lower end. An absent side is open, so no bound belongs to the range there.
func parseDecisionBounds(bounds []string, cell MarkdownCell) (*big.Rat, *big.Rat, error) {
	if len(bounds) != 2 {
		return nil, nil, cellError(cell, fmt.Sprintf("range %q has %d parts; write at most one lower and one upper bound", cell.Text, len(bounds)))
	}
	var lower, upper *big.Rat
	var err error
	if text := strings.TrimSpace(bounds[0]); text != "" {
		lower, err = semantic.ParseOperatorCaseValue(text)
		if err != nil {
			return nil, nil, cellError(cell, fmt.Sprintf("lower bound: %v", err))
		}
	}
	if text := strings.TrimSpace(bounds[1]); text != "" {
		upper, err = semantic.ParseOperatorCaseValue(text)
		if err != nil {
			return nil, nil, cellError(cell, fmt.Sprintf("upper bound: %v", err))
		}
	}
	if lower == nil && upper == nil {
		return nil, nil, cellError(cell, "the range states neither a lower nor an upper bound; write the values it applies to")
	}
	return lower, upper, nil
}

// isDecisionTextValue reports whether the cell writes a text the way section
// 8.3 fixes: the text in double quotes.
func isDecisionTextValue(text string) bool {
	return len(text) >= 2 && strings.HasPrefix(text, `"`) && strings.HasSuffix(text, `"`)
}
