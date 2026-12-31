package dslsurface

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"tei/internal/semantic"
)

// State is the three-valued answer the typed evaluator reports. It is not the
// product evaluator's Decision type: this reference exists to show that one
// canonical operation can be read from several surfaces, and it says so
// explicitly instead of borrowing the product's acceptance status.
const (
	StateSatisfied    = "satisfied"
	StateNotSatisfied = "not-satisfied"
	StateUndecided    = "undecided"
	CoverageComplete  = "complete"
	CoveragePartial   = "partial"
)

// ValueKind is the kind carried with one typed value. A number and the text
// "5" are two different values.
type ValueKind string

const (
	ValueNumber ValueKind = "number"
	ValueText   ValueKind = "text"
	ValueTruth  ValueKind = "truth"
	ValueDate   ValueKind = "date"
	ValueAbsent ValueKind = "absent"
	// ValueUnread is a cell the reader did not return. It is not an absent
	// value: nobody read the cell, so a rule cannot settle on it.
	ValueUnread ValueKind = "unread"
)

// TypedValue is one cell read from a row set.
type TypedValue struct {
	Kind   ValueKind
	Number float64
	Text   string
	Truth  bool
}

func (v TypedValue) IsAbsent() bool { return v.Kind == ValueAbsent }

func (v TypedValue) IsUnread() bool { return v.Kind == ValueUnread }

// Row maps canonical attribute ids to typed values. Reading a local symbol
// here would be a second, guessed identity; the loader refuses it.
type Row map[string]TypedValue

// RowSet is the rows read for one data plus the coverage the reader states.
// Coverage is explicit: "" means the reader claims every row was read.
type RowSet struct {
	Rows     []Row
	Coverage string
	// Form records how the rows were written: "array", "coverage" or "csv".
	// It is input provenance, not part of the decision.
	Form string
}

// Rows maps canonical data ids to the rows that were read for them.
type Rows map[string]RowSet

// Decision is the reported answer for one rule.
type Decision struct {
	Rule     string `json:"rule"`
	State    string `json:"state"`
	Reason   string `json:"reason"`
	Coverage string `json:"coverage"`
}

// LoadRowsFile reads a row-set JSON file. The format is
//
//	{"<data id>": [{"<attribute id>": value, ...}, ...]}
//
// or, when the reader knows it read only part of the data,
//
//	{"<data id>": {"coverage": "partial", "rows": [...]}}
//
// where value is a JSON number, string, boolean, null or the object
// {"unread": true}. Arrays and other objects are refused: a cell is one value,
// except that an unread column is stated as a reader fact rather than a value.
func LoadRowsFile(path string) (Rows, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseRows(b)
}

// ParseRows parses the row-set JSON documented on LoadRowsFile.
func ParseRows(src []byte) (Rows, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(src, &raw); err != nil {
		return nil, &Diagnostics{Items: []Diagnostic{{Code: "E_ROWS_JSON", Message: err.Error()}}}
	}
	var diags []Diagnostic
	out := Rows{}
	for dataID, rawSet := range raw {
		if _, ok := parseCanonical(dataID); !ok || !strings.Contains(dataID, ".") {
			diags = append(diags, Diagnostic{Code: "E_ROWS_DATA_ID", Message: fmt.Sprintf("row set key %q is not a qualified canonical data id", dataID)})
			continue
		}
		set, dg := decodeRowSet(rawSet)
		if dg != nil {
			diags = append(diags, *dg)
			continue
		}
		out[dataID] = set
	}
	if len(diags) > 0 {
		return nil, &Diagnostics{Items: diags}
	}
	return out, nil
}

func decodeRowSet(raw json.RawMessage) (RowSet, *Diagnostic) {
	trimmed := strings.TrimSpace(string(raw))
	switch {
	case strings.HasPrefix(trimmed, "["):
		var rows []map[string]json.RawMessage
		if err := json.Unmarshal(raw, &rows); err != nil {
			bad := Diagnostic{Code: "E_ROWS_JSON", Message: err.Error()}
			return RowSet{}, &bad
		}
		decoded, diags := decodeRows(rows)
		if len(diags) > 0 {
			return RowSet{}, &diags[0]
		}
		return RowSet{Rows: decoded, Coverage: CoverageComplete, Form: "array"}, nil
	case strings.HasPrefix(trimmed, "{"):
		var set struct {
			Coverage string                        `json:"coverage"`
			Rows     *[]map[string]json.RawMessage `json:"rows"`
		}
		if err := json.Unmarshal(raw, &set); err != nil {
			bad := Diagnostic{Code: "E_ROWS_JSON", Message: err.Error()}
			return RowSet{}, &bad
		}
		if set.Rows == nil {
			bad := Diagnostic{Code: "E_ROWS_COVERAGE", Message: "a coverage object must state its rows; a missing rows array is not an empty read"}
			return RowSet{}, &bad
		}
		switch set.Coverage {
		case "", CoverageComplete:
			set.Coverage = CoverageComplete
		case CoveragePartial:
		default:
			bad := Diagnostic{Code: "E_ROWS_COVERAGE", Message: fmt.Sprintf("coverage must be complete or partial, got %q", set.Coverage)}
			return RowSet{}, &bad
		}
		decoded, diags := decodeRows(*set.Rows)
		if len(diags) > 0 {
			return RowSet{}, &diags[0]
		}
		return RowSet{Rows: decoded, Coverage: set.Coverage, Form: "coverage"}, nil
	default:
		bad := Diagnostic{Code: "E_ROWS_SHAPE", Message: "a row set is an array of rows or an object with coverage and rows"}
		return RowSet{}, &bad
	}
}

func decodeRows(raw []map[string]json.RawMessage) ([]Row, []Diagnostic) {
	var diags []Diagnostic
	rows := make([]Row, 0, len(raw))
	for _, rr := range raw {
		row := Row{}
		for attr, cell := range rr {
			if _, ok := parseCanonical(attr); !ok || !strings.Contains(attr, ".") {
				diags = append(diags, Diagnostic{Code: "E_ROWS_ATTRIBUTE_ID", Message: fmt.Sprintf("cell key %q is not a qualified canonical attribute id", attr)})
				continue
			}
			v, dg := decodeCell(cell)
			if dg != nil {
				diags = append(diags, *dg)
				continue
			}
			row[attr] = v
		}
		rows = append(rows, row)
	}
	return rows, diags
}

func decodeCell(raw json.RawMessage) (TypedValue, *Diagnostic) {
	trimmed := strings.TrimSpace(string(raw))
	switch {
	case trimmed == "null":
		return TypedValue{Kind: ValueAbsent}, nil
	case trimmed == "true" || trimmed == "false":
		return TypedValue{Kind: ValueTruth, Truth: trimmed == "true"}, nil
	case strings.HasPrefix(trimmed, `"`):
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			bad := Diagnostic{Code: "E_ROWS_CELL", Message: "unquoted text cannot be read as a cell"}
			return TypedValue{}, &bad
		}
		return TypedValue{Kind: ValueText, Text: s}, nil
	case strings.HasPrefix(trimmed, "{"):
		// { "unread": true } is the only object a cell accepts. It states that
		// the reader did not return this column, which is not the same as a
		// value the record does not hold (null).
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(raw, &obj); err != nil || len(obj) != 1 || strings.TrimSpace(string(obj["unread"])) != "true" {
			bad := Diagnostic{Code: "E_ROWS_CELL", Message: "a cell holds one value; only {\"unread\": true} marks an unread cell"}
			return TypedValue{}, &bad
		}
		return TypedValue{Kind: ValueUnread}, nil
	case strings.HasPrefix(trimmed, "["):
		bad := Diagnostic{Code: "E_ROWS_CELL", Message: "a cell holds one value; arrays and objects are refused"}
		return TypedValue{}, &bad
	default:
		var n float64
		if err := json.Unmarshal(raw, &n); err != nil {
			bad := Diagnostic{Code: "E_ROWS_CELL", Message: fmt.Sprintf("cannot read %q as a number", trimmed)}
			return TypedValue{}, &bad
		}
		if math.IsNaN(n) || math.IsInf(n, 0) {
			bad := Diagnostic{Code: "E_ROWS_CELL", Message: "NaN and infinity are not row values"}
			return TypedValue{}, &bad
		}
		return TypedValue{Kind: ValueNumber, Number: n}, nil
	}
}

// operatorImpl is one reference implementation of a declared operator. A
// declaration alone never authorizes execution: the evaluator looks the
// implementation up by canonical id and refuses when it is absent.
type operatorImpl func(args []TypedValue) (bool, error)

var referenceOperators = map[string]operatorImpl{
	"tei.number.non-negative": func(args []TypedValue) (bool, error) {
		if len(args) != 1 {
			return false, fmt.Errorf("sales.non_negative takes one value, got %d", len(args))
		}
		if args[0].Kind != ValueNumber {
			return false, fmt.Errorf("sales.non_negative reads a number")
		}
		return args[0].Number >= 0, nil
	},
	"tei.number.within": func(args []TypedValue) (bool, error) {
		if len(args) != 3 {
			return false, fmt.Errorf("sales.within takes value, low and high")
		}
		for i, a := range args {
			if a.Kind != ValueNumber {
				return false, fmt.Errorf("sales.within input %d is not a number", i+1)
			}
		}
		if args[1].Number > args[2].Number {
			return false, fmt.Errorf("sales.within low %g is greater than high %g; the range is wrong, not the value", args[1].Number, args[2].Number)
		}
		return args[0].Number >= args[1].Number && args[0].Number <= args[2].Number, nil
	},
	"tei.text.non-empty": func(args []TypedValue) (bool, error) {
		if len(args) != 1 {
			return false, fmt.Errorf("club.non_empty takes one value, got %d", len(args))
		}
		if args[0].Kind != ValueText {
			return false, fmt.Errorf("club.non_empty reads text")
		}
		// An empty string is a value; a null cell is absence and never reaches
		// this implementation. The two states stay distinct.
		return len(args[0].Text) > 0, nil
	},
	// tei.truth.is-false is the product's single-record truth predicate: a
	// present truth is asked whether it is false. A row that holds no value
	// or was not read never reaches this implementation; the evaluator keeps
	// those undecided rather than inventing a truth.
	"tei.truth.is-false": func(args []TypedValue) (bool, error) {
		if len(args) != 1 {
			return false, fmt.Errorf("tei.truth.is-false takes one value, got %d", len(args))
		}
		if args[0].Kind != ValueTruth {
			return false, fmt.Errorf("tei.truth.is-false reads a truth, got %s", args[0].Kind)
		}
		return !args[0].Truth, nil
	},
	// tei.truth.is-true is the positive twin of is-false: a present truth is
	// asked whether it is true.
	"tei.truth.is-true": func(args []TypedValue) (bool, error) {
		if len(args) != 1 {
			return false, fmt.Errorf("tei.truth.is-true takes one value, got %d", len(args))
		}
		if args[0].Kind != ValueTruth {
			return false, fmt.Errorf("tei.truth.is-true reads a truth, got %s", args[0].Kind)
		}
		return args[0].Truth, nil
	},
	// The day predicates (#6485's shipped day family). A day is read as a day
	// (YYYY-MM-DD text checked by parseCalendarDay), never through the decimal
	// reader where "2026-04-01" would not be a value anyone wrote. before is
	// strict; not-before / not-after include equality. An absent deadline or
	// cutoff keeps its own reason unless a mapping states `open` (this
	// reference carries no `open`), so it stays undecided rather than becoming
	// a day nobody wrote.
	"tei.day.before": func(args []TypedValue) (bool, error) {
		return dayCompare(args, "before", func(c int) bool { return c < 0 })
	},
	"tei.day.not-before": func(args []TypedValue) (bool, error) {
		return dayCompare(args, "not-before", func(c int) bool { return c >= 0 })
	},
	"tei.day.not-after": func(args []TypedValue) (bool, error) {
		return dayCompare(args, "not-after", func(c int) bool { return c <= 0 })
	},
	// tei.text.same-as is the product's single-record text equality: both
	// inputs are texts and the record answers whether they spell the same
	// text. An absent cell is a reading the evaluator keeps undecided unless a
	// mapping states `empty`; it never reaches this implementation.
	"tei.text.same-as": func(args []TypedValue) (bool, error) {
		if len(args) != 2 {
			return false, fmt.Errorf("tei.text.same-as takes value and other")
		}
		if args[0].Kind != ValueText || args[1].Kind != ValueText {
			return false, fmt.Errorf("tei.text.same-as reads two texts")
		}
		return args[0].Text == args[1].Text, nil
	},
	// tei.any.same-as / different-from compare two values of an `any` input as
	// the values they were read as: a number and a text that spell the same
	// characters are different values (#6485, decision section 8.4). The kind
	// is read from the value, never chosen by the implementation.
	"tei.any.same-as": func(args []TypedValue) (bool, error) {
		same, err := anySameAs(args)
		if err != nil {
			return false, err
		}
		return same, nil
	},
	"tei.any.different-from": func(args []TypedValue) (bool, error) {
		same, err := anySameAs(args)
		if err != nil {
			return false, err
		}
		return !same, nil
	},
	// tei.text.blank decides "the text is empty or holds only U+0020". Other
	// white space is a character the author wrote, so it is not a blank.
	"tei.text.blank": func(args []TypedValue) (bool, error) {
		if len(args) != 1 || args[0].Kind != ValueText {
			return false, fmt.Errorf("tei.text.blank takes one text")
		}
		return strings.Trim(args[0].Text, " ") == "", nil
	},
	// tei.text.at-most-length decides "the text holds at most limit
	// characters", where one character is one Unicode code point (a Go rune):
	// "25" holds two, an emoji holds one, and the empty text holds zero. The
	// limit is a count, so a limit that is not an integer is an error rather
	// than a character count rounded to whichever side.
	"tei.text.at-most-length": func(args []TypedValue) (bool, error) {
		if len(args) != 2 {
			return false, fmt.Errorf("tei.text.at-most-length takes value and limit")
		}
		if args[0].Kind != ValueText {
			return false, fmt.Errorf("tei.text.at-most-length reads a text, got %s", args[0].Kind)
		}
		if args[1].Kind != ValueNumber {
			return false, fmt.Errorf("tei.text.at-most-length reads a number for its limit, got %s", args[1].Kind)
		}
		if args[1].Number != math.Trunc(args[1].Number) {
			return false, fmt.Errorf("tei.text.at-most-length reads the limit as a count of characters, but got %g", args[1].Number)
		}
		return float64(utf8.RuneCountInString(args[0].Text)) <= args[1].Number, nil
	},
	// tei.number.at-most / at-least / non-zero are the product's one-sided
	// number predicates: value <= limit, value >= floor, value != 0. An absent
	// limit or floor is read as zero only when the declaration or rule states
	// `absent as zero` (mapAbsent below); otherwise the evaluator keeps it
	// undecided rather than inventing a bound.
	"tei.number.at-most": func(args []TypedValue) (bool, error) {
		if len(args) != 2 {
			return false, fmt.Errorf("tei.number.at-most takes value and limit")
		}
		for _, v := range args {
			if v.Kind != ValueNumber {
				return false, fmt.Errorf("tei.number.at-most reads numbers, got %s", v.Kind)
			}
		}
		return args[0].Number <= args[1].Number, nil
	},
	"tei.number.at-least": func(args []TypedValue) (bool, error) {
		if len(args) != 2 {
			return false, fmt.Errorf("tei.number.at-least takes value and floor")
		}
		for _, v := range args {
			if v.Kind != ValueNumber {
				return false, fmt.Errorf("tei.number.at-least reads numbers, got %s", v.Kind)
			}
		}
		return args[0].Number >= args[1].Number, nil
	},
	"tei.number.non-zero": func(args []TypedValue) (bool, error) {
		if len(args) != 1 {
			return false, fmt.Errorf("tei.number.non-zero takes one value, got %d", len(args))
		}
		if args[0].Kind != ValueNumber {
			return false, fmt.Errorf("tei.number.non-zero reads a number, got %s", args[0].Kind)
		}
		return args[0].Number != 0, nil
	},
	"tei.number.every-at-most": func(args []TypedValue) (bool, error) {
		if len(args) != 2 {
			return false, fmt.Errorf("tei.number.every-at-most takes value and limit")
		}
		for i, a := range args {
			if a.Kind != ValueNumber {
				return false, fmt.Errorf("tei.number.every-at-most input %d is not a number", i+1)
			}
		}
		return args[0].Number <= args[1].Number, nil
	},
	"stock.at_most_limit": func(args []TypedValue) (bool, error) {
		if len(args) != 2 {
			return false, fmt.Errorf("stock.at_most_limit takes value and limit")
		}
		for i, a := range args {
			if a.Kind != ValueNumber {
				return false, fmt.Errorf("stock.at_most_limit input %d is not a number", i+1)
			}
		}
		return args[0].Number <= args[1].Number, nil
	},
	"tei.date.not_after": func(args []TypedValue) (bool, error) {
		if len(args) != 2 {
			return false, fmt.Errorf("tei.date.not_after takes value and limit")
		}
		for i, a := range args {
			if _, err := parseCalendarDay(a.Text); err != nil {
				return false, fmt.Errorf("tei.date.not_after input %d: %v", i+1, err)
			}
		}
		return args[0].Text <= args[1].Text, nil
	},
}

func parseCalendarDay(s string) (time.Time, error) {
	if len(s) != len("2006-01-02") {
		return time.Time{}, fmt.Errorf("a calendar day is written YYYY-MM-DD, got %q", s)
	}
	return time.Parse("2006-01-02", s)
}

// RuleByID returns the lowered rule with the given canonical id.
func (w *Workspace) RuleByID(id string) (*RuleDecl, bool) {
	for i := range w.Rules {
		if string(w.Rules[i].Rule.ID) == id {
			return &w.Rules[i], true
		}
	}
	return nil, false
}

// referenceImplementationExists reports whether this reference carries the
// selected implementation. The program's carried implementations and the
// relation's rows are different facts: a missing implementation is refused
// before any row is read.
func referenceImplementationExists(implID string, rowScoped bool) bool {
	if implID == "" {
		return false
	}
	if rowScoped {
		_, ok := rowReferenceOperators[implID]
		return ok
	}
	if _, ok := presenceReferenceOperators[implID]; ok {
		return true
	}
	_, ok := referenceOperators[implID]
	return ok
}

// Decide evaluates one lowered rule over the rows that were read for its
// subject. It is deterministic and uses no clock, locale or randomness.
func (w *Workspace) Decide(ruleID string, rows Rows) (Decision, error) {
	d, ok := w.RuleByID(ruleID)
	if !ok {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_RULE_UNKNOWN", Message: fmt.Sprintf("no lowered rule %q", ruleID)}}}
	}
	set, present := rows[d.Subject]
	if !present {
		return Decision{Rule: ruleID, State: StateUndecided, Reason: "rows-not-read", Coverage: CoveragePartial}, nil
	}
	coverage := set.Coverage
	if coverage == "" {
		coverage = CoverageComplete
	}
	if coverage != CoverageComplete && coverage != CoveragePartial {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_ROWS_COVERAGE", Message: fmt.Sprintf("rule %s read rows with unknown coverage %q", ruleID, coverage)}}}
	}
	refutes, confirms := false, false
	rowScoped := false
	implID := ""
	if d.Rule.Kind == semantic.ValidationOperator {
		op := w.Operators[d.OperatorID]
		selected, ok := w.Implementations[d.OperatorID]
		if !ok {
			return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_NO_IMPLEMENTATION", Message: fmt.Sprintf("operator %s has no selected implementation; a declaration is not execution authority", d.OperatorID)}}}
		}
		implID = selected
		refutes, confirms = op.RefutesOnSomeRows, op.ConfirmsOnSomeRows
		rowScoped = operatorHasEachRowInput(op)
		if !referenceImplementationExists(implID, rowScoped) {
			// A selected implementation the program does not carry is refused
			// whatever the rows are: the missing implementation is a property
			// of the program, not of this relation.
			return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_NO_IMPLEMENTATION", Message: fmt.Sprintf("operator %s selects implementation %s, which this reference does not provide", d.OperatorID, implID)}}}
		}
	}
	if len(set.Rows) == 0 {
		// A row-scoped fold has an identity: "every row holds" over no rows
		// holds, and "some row holds" over no rows fails. Uniqueness reads the
		// whole relation too. Any other rule holds no witness and no
		// counterexample, so it stays undecided.
		if !rowScoped && d.Rule.Kind != semantic.ValidationRelationUnique {
			return Decision{Rule: ruleID, State: StateUndecided, Reason: "no-rows", Coverage: coverage}, nil
		}
	}
	if d.ScopeRelation == "" && rowScoped {
		// A row-scoped rule is asked of a relation's rows. Forgetting the scope
		// would answer from a data this rule never named.
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_RULE_SCOPE", Message: fmt.Sprintf("rule %s reads every row but names no relation; write per <relation>", d.Rule.ID)}}}
	}
	if d.ScopeRelation != "" && d.Target == "" {
		// A scope the source does not declare is not guessed: the evaluator
		// refuses rather than reading rows from an invented data.
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_RULE_RELATION", Message: fmt.Sprintf("rule %s reads rows per %s, whose target this source does not declare", d.Rule.ID, d.ScopeRelation)}}}
	}

	switch d.Rule.Kind {
	case semantic.ValidationPositive:
		return decideEach(set.Rows, coverage, refutes, confirms, string(d.Rule.ID), func(row Row, i int) (bool, bool, bool, *Diagnostic) {
			v, ok := row[d.Attribute]
			if !ok {
				return false, true, false, nil
			}
			if v.IsUnread() {
				return false, false, true, nil
			}
			if v.IsAbsent() {
				return false, true, false, nil
			}
			if v.Kind != ValueNumber {
				bad := Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("rule %s reads a number at row %d, got %s", d.Rule.ID, i+1, v.Kind)}
				return false, false, false, &bad
			}
			return v.Number > 0, false, false, nil
		})
	case semantic.ValidationRelationUnique:
		return decideUnique(set.Rows, coverage, d)
	case semantic.ValidationNotAfter:
		return decideNotAfter(set.Rows, coverage, refutes, confirms, d)
	case semantic.ValidationOperator:
		op := w.Operators[d.OperatorID]
		if rowScoped {
			return decideRowScopedOperator(set.Rows, coverage, refutes, confirms, d, op, implID)
		}
		if operatorReadsPresence(op) {
			return decidePresenceOperator(set.Rows, coverage, refutes, confirms, d, op, implID)
		}
		return decideOperator(set.Rows, coverage, refutes, confirms, d, op, implID)
	default:
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_RULE_KIND", Message: fmt.Sprintf("rule %s has no reference operation for kind %q", ruleID, d.Rule.Kind)}}}
	}
}

type rowCheck func(row Row, index int) (holds bool, absent bool, unread bool, diag *Diagnostic)

// decideEach applies a universal check with the declared coverage policy.
// A refutation settles a partial read only when the operator declares
// `refutes on some rows`; a witness settles it only with `confirms on some rows`.
func decideEach(rows []Row, coverage string, refutes, confirms bool, ruleID string, check rowCheck) (Decision, error) {
	out := Decision{Rule: ruleID, Coverage: coverage}
	unreadAt := 0
	for i, row := range rows {
		holds, absent, unread, dg := check(row, i)
		if dg != nil {
			return Decision{}, &Diagnostics{Items: []Diagnostic{*dg}}
		}
		if unread {
			// A row that was not read cannot be compared, but it also cannot
			// hide a counterexample another row states: keep scanning and
			// report the counterexample if one is found.
			if unreadAt == 0 {
				unreadAt = i + 1
			}
			continue
		}
		if absent {
			out.State = StateUndecided
			out.Reason = fmt.Sprintf("value-absent-at-row-%d", i+1)
			out.Coverage = CoveragePartial
			return out, nil
		}
		if !holds {
			if coverage == CoverageComplete || refutes {
				out.State = StateNotSatisfied
				out.Reason = fmt.Sprintf("counterexample-at-row-%d", i+1)
				return out, nil
			}
			out.State = StateUndecided
			out.Reason = fmt.Sprintf("counterexample-in-partial-read-at-row-%d", i+1)
			out.Coverage = CoveragePartial
			return out, nil
		}
	}
	if unreadAt > 0 {
		out.State = StateUndecided
		out.Reason = fmt.Sprintf("value-not-read-at-row-%d", unreadAt)
		out.Coverage = CoveragePartial
		return out, nil
	}
	if coverage == CoverageComplete || confirms {
		out.State = StateSatisfied
		out.Reason = "all-rows-hold"
		if confirms && coverage != CoverageComplete {
			out.Reason = "witness-confirmed-in-partial-read"
		}
		return out, nil
	}
	out.State = StateUndecided
	out.Reason = "rows-partially-read"
	return out, nil
}

// decideUnique answers as the product's decideRelationUnique
// (internal/semantic/validationeval/reading.go) does: a duplicate that was read
// settles the rule whatever else is unknown, one row without a value shares its
// key with no other row, and a value nobody read can collide with any other row.
func decideUnique(rows []Row, coverage string, d *RuleDecl) (Decision, error) {
	if d.Target == "" {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_RULE_RELATION", Message: fmt.Sprintf("rule %s names relation %s but this source does not declare its target; the evaluator will not guess it", d.Rule.ID, d.Rule.Relation)}}}
	}
	out := Decision{Rule: string(d.Rule.ID), Coverage: coverage}
	seen := map[string]int{}
	unreadAt, absentAt, absent := 0, 0, 0
	for i, row := range rows {
		v, ok := row[d.Attribute]
		if !ok || v.IsUnread() {
			if unreadAt == 0 {
				unreadAt = i + 1
			}
			continue
		}
		if v.IsAbsent() {
			if absent++; absent == 1 {
				absentAt = i + 1
			}
			continue
		}
		key := string(v.Kind) + ":" + fmt.Sprintf("%g", v.Number) + ":" + v.Text
		if prev, dup := seen[key]; dup {
			out.State = StateNotSatisfied
			out.Reason = fmt.Sprintf("duplicate-at-row-%d-of-row-%d", i+1, prev)
			return out, nil
		}
		seen[key] = i + 1
	}
	out.State = StateUndecided
	switch {
	case unreadAt > 0 && len(rows) > 1:
		out.Reason = fmt.Sprintf("value-not-read-at-row-%d", unreadAt)
		out.Coverage = CoveragePartial
	case coverage != CoverageComplete:
		out.Reason = "rows-partially-read"
	case absent > 1:
		out.Reason = fmt.Sprintf("value-absent-at-row-%d", absentAt)
		out.Coverage = CoveragePartial
	default:
		out.State = StateSatisfied
		out.Reason = "all-values-unique"
	}
	return out, nil
}

func decideNotAfter(rows []Row, coverage string, refutes, confirms bool, d *RuleDecl) (Decision, error) {
	return decideEach(rows, coverage, refutes, confirms, string(d.Rule.ID), func(row Row, i int) (bool, bool, bool, *Diagnostic) {
		start, ok := row[d.Attribute]
		if !ok {
			return false, true, false, nil
		}
		if start.IsUnread() {
			return false, false, true, nil
		}
		if start.IsAbsent() {
			return false, true, false, nil
		}
		end, ok := row[d.Compared]
		if !ok {
			if d.IfPresent {
				return true, false, false, nil
			}
			return false, true, false, nil
		}
		if end.IsUnread() {
			return false, false, true, nil
		}
		if end.IsAbsent() {
			if d.IfPresent {
				// `if present` states that a record without the second date
				// satisfies the rule. It is never assumed.
				return true, false, false, nil
			}
			return false, true, false, nil
		}
		if _, err := parseCalendarDay(start.Text); err != nil {
			bad := Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("row %d: subject date: %v", i+1, err)}
			return false, false, false, &bad
		}
		if _, err := parseCalendarDay(end.Text); err != nil {
			bad := Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("row %d: compared date: %v", i+1, err)}
			return false, false, false, &bad
		}
		return start.Text <= end.Text, false, false, nil
	})
}

// dayCompare compares two calendar days for a per-record day predicate. Both
// inputs must be days; the comparison is the ordering the day text states.
func dayCompare(args []TypedValue, operator string, holds func(int) bool) (bool, error) {
	if len(args) != 2 {
		return false, fmt.Errorf("tei.day.%s takes value and its bound", operator)
	}
	value, err := dayText(args[0])
	if err != nil {
		return false, fmt.Errorf("tei.day.%s: %v", operator, err)
	}
	bound, err := dayText(args[1])
	if err != nil {
		return false, fmt.Errorf("tei.day.%s: %v", operator, err)
	}
	cmp := 0
	switch {
	case value < bound:
		cmp = -1
	case value > bound:
		cmp = 1
	}
	return holds(cmp), nil
}

// dayText reads one calendar day from a value. The loaders deliver a date as
// YYYY-MM-DD text, and the check is the same parseCalendarDay the type check
// uses, so a malformed day is a type error rather than a string comparison.
func dayText(v TypedValue) (string, error) {
	switch v.Kind {
	case ValueText, ValueDate:
		if _, err := parseCalendarDay(v.Text); err != nil {
			return "", err
		}
		return v.Text, nil
	default:
		return "", fmt.Errorf("reads a calendar day, got %s", v.Kind)
	}
}

// anySameAs compares two values of an `any` input as the values they were
// read as. A value whose kind is absent or unread states no value to compare,
// so it is refused rather than treated as equal or unequal.
func anySameAs(args []TypedValue) (bool, error) {
	if len(args) != 2 {
		return false, fmt.Errorf("tei.any.same-as takes value and other")
	}
	for _, v := range args {
		switch v.Kind {
		case ValueNumber, ValueText, ValueTruth, ValueDate:
		default:
			return false, fmt.Errorf("tei.any.same-as reads values of any type; got %s", v.Kind)
		}
	}
	return sameTypedValue(args[0], args[1]), nil
}

// ReferenceImplementationNames returns every implementation name this package
// can look up: the per-record, row-scoped and presence maps. It exists so the
// name-alignment guard reads the same sets the evaluator uses instead of a
// hand-maintained list that can lag behind them.
func ReferenceImplementationNames() map[string]bool {
	names := map[string]bool{}
	for name := range referenceOperators {
		names[name] = true
	}
	for name := range rowReferenceOperators {
		names[name] = true
	}
	for name := range presenceReferenceOperators {
		names[name] = true
	}
	return names
}

// presenceOperatorImpl is one reference implementation of a declared operator
// whose inputs ask whether a record holds a value, not which value it holds.
type presenceOperatorImpl func(present map[string]bool) (bool, error)

var presenceReferenceOperators = map[string]presenceOperatorImpl{
	"tei.presence.is-absent": func(present map[string]bool) (bool, error) {
		value, ok := present["value"]
		if !ok {
			return false, fmt.Errorf("tei.presence.is-absent takes a value")
		}
		return !value, nil
	},
	"tei.presence.is-present": func(present map[string]bool) (bool, error) {
		value, ok := present["value"]
		if !ok {
			return false, fmt.Errorf("tei.presence.is-present takes a value")
		}
		return value, nil
	},
}

// operatorReadsPresence reports whether every input of the operator asks a
// presence question. Such a rule is decided by the presence path: an absent
// cell is a reading ("this record holds no value"), not the undecidability a
// value read would carry, while a column nobody read stays undecided.
func operatorReadsPresence(op semantic.Operator) bool {
	if len(op.Inputs) == 0 {
		return false
	}
	for _, in := range op.Inputs {
		if in.Type != semantic.OperatorInputPresence {
			return false
		}
	}
	return true
}

// decidePresenceOperator answers a presence rule per record. A cell the reader
// did not return is undecided (nobody read the cell); an absent cell is the
// reading that the record holds no value, which is the answer the presence
// implementation is asked about.
func decidePresenceOperator(rows []Row, coverage string, refutes, confirms bool, d *RuleDecl, op semantic.Operator, implID string) (Decision, error) {
	impl, ok := presenceReferenceOperators[implID]
	if !ok {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_NO_IMPLEMENTATION", Message: fmt.Sprintf("operator %s selects implementation %s, which this reference does not provide", d.OperatorID, implID)}}}
	}
	if len(d.Inputs) == 0 {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_INPUT_UNBOUND", Message: fmt.Sprintf("rule %s binds no input", d.Rule.ID)}}}
	}
	return decideEach(rows, coverage, refutes, confirms, string(d.Rule.ID), func(row Row, i int) (bool, bool, bool, *Diagnostic) {
		present := make(map[string]bool, len(d.Inputs))
		for _, in := range d.Inputs {
			if in.Constant != nil {
				bad := Diagnostic{Code: "E_INPUT_UNBOUND", Message: fmt.Sprintf("presence input %s cannot be bound to a constant", in.Name)}
				return false, false, false, &bad
			}
			read, exists := row[in.Ref]
			if !exists || read.IsUnread() {
				return false, false, true, nil
			}
			present[in.Name] = !read.IsAbsent()
		}
		got, err := impl(present)
		if err != nil {
			bad := Diagnostic{Code: "E_OPERATION", Message: err.Error()}
			return false, false, false, &bad
		}
		return got, false, false, nil
	})
}

func decideOperator(rows []Row, coverage string, refutes, confirms bool, d *RuleDecl, op semantic.Operator, implID string) (Decision, error) {
	impl, ok := referenceOperators[implID]
	if !ok {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_NO_IMPLEMENTATION", Message: fmt.Sprintf("operator %s selects implementation %s, which this reference does not provide", d.OperatorID, implID)}}}
	}
	if len(d.Inputs) == 0 {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_INPUT_UNBOUND", Message: fmt.Sprintf("rule %s binds no input", d.Rule.ID)}}}
	}
	return decideEach(rows, coverage, refutes, confirms, string(d.Rule.ID), func(row Row, i int) (bool, bool, bool, *Diagnostic) {
		args := make([]TypedValue, 0, len(d.Inputs))
		for _, in := range d.Inputs {
			decl := operatorInputByName(op, in.Name)
			var v TypedValue
			if in.Constant != nil {
				v = *in.Constant
			} else {
				read, ok := row[in.Ref]
				if ok && read.IsUnread() {
					return false, false, true, nil
				}
				if !ok || read.IsAbsent() {
					if in.IfPresent {
						return true, false, false, nil
					}
					mapping := in.AbsentAs
					if mapping == "" {
						mapping = decl.AbsentAs
					}
					mapped, ok := mapAbsent(mapping, implID)
					if !ok {
						return false, true, false, nil
					}
					read = mapped
				}
				v = read
			}
			if dg := checkValueKind(decl.Type, v, in.Name); dg != nil {
				return false, false, false, dg
			}
			args = append(args, v)
		}
		got, err := impl(args)
		if err != nil {
			bad := Diagnostic{Code: "E_OPERATION", Message: err.Error()}
			return false, false, false, &bad
		}
		return got, false, false, nil
	})
}

// mapAbsent reads the explicit absent-value mapping a declaration or rule
// stated. No name is invented: an absent value without a mapping is undecided.
//
// `open` is direction-dependent: "no deadline was set" constrains nothing, so a
// lower bound (not-before) opens at the earliest calendar day and an upper bound
// (not-after) opens at the latest one. The implementation id the operator
// selected decides the direction, exactly as the product maps an open deadline
// and an open cutoff to opposite ends of the calendar.
func mapAbsent(name, implID string) (TypedValue, bool) {
	switch name {
	case "zero":
		return TypedValue{Kind: ValueNumber, Number: 0}, true
	case "empty":
		return TypedValue{Kind: ValueText, Text: ""}, true
	case "false":
		return TypedValue{Kind: ValueTruth, Truth: false}, true
	case "open":
		switch implID {
		case "tei.day.not-before", "tei.day.every-not-before", "tei.day.some-before":
			return TypedValue{Kind: ValueDate, Text: earliestCalendarDay}, true
		case "tei.day.not-after", "tei.day.every-not-after", "tei.day.some-after":
			return TypedValue{Kind: ValueDate, Text: latestCalendarDay}, true
		default:
			return TypedValue{}, false
		}
	default:
		return TypedValue{}, false
	}
}

// The ends of the calendar the reference compares open bounds against.
const (
	earliestCalendarDay = "0001-01-01"
	latestCalendarDay   = "9999-12-31"
)

func operatorInputByName(op semantic.Operator, name string) semantic.OperatorInputDeclaration {
	for _, in := range op.Inputs {
		if in.Name == name {
			return in
		}
	}
	// A rule may name an input the operator does not declare only if lowering
	// refused it; at this point the declaration is authoritative.
	return semantic.OperatorInputDeclaration{}
}

func checkValueKind(want semantic.OperatorInput, v TypedValue, name string) *Diagnostic {
	var expected ValueKind
	switch want {
	case semantic.OperatorInputNumber:
		expected = ValueNumber
	case semantic.OperatorInputText:
		expected = ValueText
	case semantic.OperatorInputTruth:
		expected = ValueTruth
	case semantic.OperatorInputDate:
		expected = ValueDate
		if v.Kind == ValueText {
			if _, err := parseCalendarDay(v.Text); err != nil {
				bad := Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("input %s: %v", name, err)}
				return &bad
			}
			return nil
		}
	case semantic.OperatorInputAny, semantic.OperatorInputPresence:
		// A presence input asks whether a row holds a value, not which value
		// it holds: the reading's state, not its kind, is the answer.
		return nil
	default:
		bad := Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("input %s has an input kind this reference cannot check: %q", name, want)}
		return &bad
	}
	if v.Kind != expected {
		bad := Diagnostic{Code: "E_TYPE", Message: fmt.Sprintf("input %s expects %s, got %s", name, expected, v.Kind)}
		return &bad
	}
	return nil
}
