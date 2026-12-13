package dslsurface

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"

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
)

// TypedValue is one cell read from a row set.
type TypedValue struct {
	Kind   ValueKind
	Number float64
	Text   string
	Truth  bool
}

func (v TypedValue) IsAbsent() bool { return v.Kind == ValueAbsent }

// Row maps canonical attribute ids to typed values. Reading a local symbol
// here would be a second, guessed identity; the loader refuses it.
type Row map[string]TypedValue

// Rows maps canonical data ids to the rows that were read for them.
type Rows map[string][]Row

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
// where value is a JSON number, string, boolean or null. Arrays and objects
// are refused: a cell is one value, and a cell holding a structure would need a
// declared shape rather than an inferred one.
func LoadRowsFile(path string) (Rows, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return ParseRows(b)
}

// ParseRows parses the row-set JSON documented on LoadRowsFile.
func ParseRows(src []byte) (Rows, error) {
	var raw map[string][]map[string]json.RawMessage
	if err := json.Unmarshal(src, &raw); err != nil {
		return nil, &Diagnostics{Items: []Diagnostic{{Code: "E_ROWS_JSON", Message: err.Error()}}}
	}
	var diags []Diagnostic
	out := Rows{}
	for dataID, rawRows := range raw {
		if _, ok := parseCanonical(dataID); !ok || !strings.Contains(dataID, ".") {
			diags = append(diags, Diagnostic{Code: "E_ROWS_DATA_ID", Message: fmt.Sprintf("row set key %q is not a qualified canonical data id", dataID)})
			continue
		}
		rows := make([]Row, 0, len(rawRows))
		for _, rr := range rawRows {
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
		out[dataID] = rows
	}
	if len(diags) > 0 {
		return nil, &Diagnostics{Items: diags}
	}
	return out, nil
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
	case strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{"):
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
	"sales.non_negative": func(args []TypedValue) (bool, error) {
		if len(args) != 1 {
			return false, fmt.Errorf("sales.non_negative takes one value, got %d", len(args))
		}
		if args[0].Kind != ValueNumber {
			return false, fmt.Errorf("sales.non_negative reads a number")
		}
		return args[0].Number >= 0, nil
	},
	"club.non_empty": func(args []TypedValue) (bool, error) {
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

// Decide evaluates one lowered rule over the rows that were read for its
// subject. It is deterministic and uses no clock, locale or randomness.
func (w *Workspace) Decide(ruleID string, rows Rows) (Decision, error) {
	d, ok := w.RuleByID(ruleID)
	if !ok {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_RULE_UNKNOWN", Message: fmt.Sprintf("no lowered rule %q", ruleID)}}}
	}
	out := Decision{Rule: ruleID, Coverage: CoverageComplete}
	rowSet, present := rows[d.Subject]
	if !present {
		out.State = StateUndecided
		out.Reason = "rows-not-read"
		out.Coverage = CoveragePartial
		return out, nil
	}
	if len(rowSet) == 0 {
		// Reading zero rows is not the same as reading none: an empty set
		// holds no witness for a universal rule and no counterexample either.
		out.State = StateUndecided
		out.Reason = "no-rows"
		return out, nil
	}

	switch d.Rule.Kind {
	case semantic.ValidationPositive:
		return decideEach(rowSet, func(v TypedValue) (bool, error) { return v.Number > 0, nil }, d, ValueNumber)
	case semantic.ValidationRelationUnique:
		return decideUnique(rowSet, d.Attribute, out)
	case semantic.ValidationOperator:
		return decideOperator(rowSet, d, w.Operators[d.OperatorID], out)
	default:
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_RULE_KIND", Message: fmt.Sprintf("rule %s has no reference operation for kind %q", ruleID, d.Rule.Kind)}}}
	}
}

func decideEach(rows []Row, holds func(TypedValue) (bool, error), d *RuleDecl, want ValueKind) (Decision, error) {
	out := Decision{Rule: string(d.Rule.ID), Coverage: CoverageComplete}
	for i, row := range rows {
		v, ok := row[d.Attribute]
		if !ok || v.IsAbsent() {
			out.State = StateUndecided
			out.Reason = fmt.Sprintf("value-absent-at-row-%d", i+1)
			out.Coverage = CoveragePartial
			return out, nil
		}
		if v.Kind != want {
			return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_TYPE", Message: fmt.Sprintf("rule %s reads a %s value at row %d, got %s", d.Rule.ID, want, i+1, v.Kind)}}}
		}
		got, err := holds(v)
		if err != nil {
			return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_OPERATION", Message: err.Error()}}}
		}
		if !got {
			out.State = StateNotSatisfied
			out.Reason = fmt.Sprintf("counterexample-at-row-%d", i+1)
			return out, nil
		}
	}
	out.State = StateSatisfied
	out.Reason = "all-rows-hold"
	return out, nil
}

func decideUnique(rows []Row, attr string, out Decision) (Decision, error) {
	seen := map[string]int{}
	for i, row := range rows {
		v, ok := row[attr]
		if !ok || v.IsAbsent() {
			out.State = StateUndecided
			out.Reason = fmt.Sprintf("value-absent-at-row-%d", i+1)
			out.Coverage = CoveragePartial
			return out, nil
		}
		key := string(v.Kind) + ":" + fmt.Sprintf("%g", v.Number) + ":" + v.Text
		if prev, dup := seen[key]; dup {
			out.State = StateNotSatisfied
			out.Reason = fmt.Sprintf("duplicate-at-row-%d-of-row-%d", i+1, prev)
			return out, nil
		}
		seen[key] = i + 1
	}
	out.State = StateSatisfied
	out.Reason = "all-values-unique"
	return out, nil
}

func decideOperator(rows []Row, d *RuleDecl, op semantic.Operator, out Decision) (Decision, error) {
	impl, ok := referenceOperators[d.OperatorID]
	if !ok {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_NO_IMPLEMENTATION", Message: fmt.Sprintf("operator %s is declared but has no reference implementation; declaration is not execution authority", d.OperatorID)}}}
	}
	if len(d.Rule.Inputs) == 0 {
		return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_INPUT_UNBOUND", Message: fmt.Sprintf("rule %s binds no input", d.Rule.ID)}}}
	}
	for i, row := range rows {
		args := make([]TypedValue, 0, len(d.Rule.Inputs))
		for _, in := range d.Rule.Inputs {
			decl := operatorInputByName(op, in.Name)
			v, ok := row[in.Value]
			if !ok || v.IsAbsent() {
				out.State = StateUndecided
				out.Reason = fmt.Sprintf("value-absent-at-row-%d", i+1)
				out.Coverage = CoveragePartial
				return out, nil
			}
			if dg := checkValueKind(decl.Type, v, in.Name); dg != nil {
				return Decision{}, &Diagnostics{Items: []Diagnostic{*dg}}
			}
			args = append(args, v)
		}
		got, err := impl(args)
		if err != nil {
			return Decision{}, &Diagnostics{Items: []Diagnostic{{Code: "E_OPERATION", Message: err.Error()}}}
		}
		if !got {
			out.State = StateNotSatisfied
			out.Reason = fmt.Sprintf("counterexample-at-row-%d", i+1)
			return out, nil
		}
	}
	out.State = StateSatisfied
	out.Reason = "all-rows-hold"
	return out, nil
}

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
	case semantic.OperatorInputAny:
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
