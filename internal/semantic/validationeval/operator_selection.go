package validationeval

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"unicode/utf8"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/numberwithin"
)

// This file connects a declared operator to the implementation a composition
// selected for it.
//
// Three things stay separate. A document declares the operator (what it is
// called and what it reads). A composition, such as a Workspace manifest,
// selects an implementation for it by name. The running program carries
// implementations under those names. An operator rule is decided only when
// the selection names exactly one implementation the program carries.
//
// The implementations compiled into this binary are generic checks on one
// number. They are not a plugin registry; an implementation supplied by a
// plugin has to arrive through the existing plugin selection and lock, and
// then enters ResolveImplementations as one more NamedImplementation.

// NamedImplementation is an implementation the running program carries, under
// the name a composition selects it by.
type NamedImplementation struct {
	ID     string
	Input  semantic.OperatorInput
	Number func(value *big.Rat) (bool, error)
	// Numbers decides for a multi-input operator. Exactly one of Number and
	// Numbers is non-nil.
	Numbers func(values map[string]*big.Rat) (bool, error)
	// NumberRows decides for an operator whose input reads every row of a
	// relation. At most one of Number, Numbers, NumberRows, Values and
	// ValueRows is non-nil.
	NumberRows func(rows map[string][]NumberReading) (Tri, error)
	// ValueRows decides for an operator whose input reads every row of a
	// relation in a type other than number. It receives, per input name, the
	// rows that were read in the order they were read, each value carrying the
	// type it was read as (section 8.4). At most one of Number, Numbers,
	// NumberRows, Values and ValueRows is non-nil.
	ValueRows func(rows map[string][]RowValueReading) (Tri, error)
	// Values decides for an operator whose inputs are of any type. It receives
	// one value per input name, each carrying the type it was read as
	// (section 8.4), so a day is decided by the same field that decides a
	// number and a text.
	Values func(values map[string]semantic.OperatorValue) (bool, error)
	// Presence decides for an operator whose input asks whether an attribute
	// holds a value (decision section 3). It receives, per input name, whether
	// the record holds a value: true when it holds one, false when it holds
	// none. At most one of Number, Numbers, NumberRows, Values, ValueRows and
	// Presence is non-nil.
	Presence func(present map[string]bool) (bool, error)
	// PresenceRows decides for an operator whose input asks, of every row of a
	// relation, whether it holds a value (decision section 15.1). It receives,
	// per input name, the state of every row in the order the rows were read,
	// and answers TriYes, TriNo or TriMaybe.
	//
	// At most one of Number, Numbers, NumberRows, Values, ValueRows, Presence
	// and PresenceRows is non-nil.
	PresenceRows func(rows map[string][]PresenceReading) (Tri, error)
	// Absent reads an absent value under the mapping the rule named, or
	// reports that this implementation cannot read that mapping. A shipped
	// implementation that states none leaves every absence undecided.
	Absent func(mapping string) (*big.Rat, bool)
	// AbsentValue is the same reader for an input of a type other than number
	// (decision section 8.7): the mapped value carries its own type, because the
	// implementation that declared the name is the one that knows which type
	// the name denotes. A shipped implementation that states none leaves a
	// typed absence undecided.
	AbsentValue func(mapping string) (*semantic.OperatorValue, bool)
}

// ImplementationSelection is one choice of a composition: this operator is
// decided by that implementation.
type ImplementationSelection struct {
	Operator       core.CanonicalID `json:"operator"`
	Implementation string           `json:"implementation"`
}

// ImplementationCall records that a selected implementation was actually
// asked to decide. Being selected and being called are different facts.
type ImplementationCall struct {
	Operator       core.CanonicalID
	Implementation string
}

// BuiltinImplementations lists the implementations compiled into this binary.
// It is a function so no caller can mutate a shared table.
func BuiltinImplementations() []NamedImplementation {
	return []NamedImplementation{
		{
			ID:    "tei.number.non-negative",
			Input: semantic.OperatorInputNumber,
			Number: func(value *big.Rat) (bool, error) {
				return value.Sign() >= 0, nil
			},
		},
		{
			ID:    "tei.number.non-zero",
			Input: semantic.OperatorInputNumber,
			Number: func(value *big.Rat) (bool, error) {
				return value.Sign() != 0, nil
			},
		},
		{
			// tei.number.within decides "low <= value <= high" by input name.
			// It reads inputs named value, low, and high; a declaration that
			// names them otherwise is not this operator and is reported.
			ID:    "tei.number.within",
			Input: semantic.OperatorInputNumber,
			Numbers: func(values map[string]*big.Rat) (bool, error) {
				v, ok := values["value"]
				if !ok {
					return false, fmt.Errorf("within reads an input named \"value\"; the rule supplied no value input")
				}
				low, ok := values["low"]
				if !ok {
					return false, fmt.Errorf("within reads an input named \"low\"; the rule supplied no low input")
				}
				high, ok := values["high"]
				if !ok {
					return false, fmt.Errorf("within reads an input named \"high\"; the rule supplied no high input")
				}
				return numberwithin.DecideNumberWithin(v, low, high)
			},
			// A bound that holds no value is read as zero only when the
			// declaration states `absent as zero` and the rule names it. Any
			// other mapping is refused, so an absence keeps its own reason
			// rather than being read as a value this implementation invented.
			Absent: func(mapping string) (*big.Rat, bool) {
				if mapping != "zero" {
					return nil, false
				}
				return new(big.Rat), true
			},
		},
		{
			// tei.number.at-most decides "the value is at most its limit" for one
			// record. It is the one-record form of tei.number.every-at-most, which
			// already ships for a relation's rows; without it an operator declared
			// with two single-value inputs had no shipped implementation whose
			// meaning was a comparison, and the relation form was the only place
			// that comparison could be stated.
			//
			// The comparison is the same one every-at-most makes per row: the
			// value is at most its own limit. A missing input is reported rather
			// than read as zero.
			ID:    "tei.number.at-most",
			Input: semantic.OperatorInputNumber,
			Numbers: func(values map[string]*big.Rat) (bool, error) {
				value, ok := values["value"]
				if !ok {
					return false, fmt.Errorf("at-most reads an input named \"value\"; the rule supplied no value input")
				}
				limit, ok := values["limit"]
				if !ok {
					return false, fmt.Errorf("at-most reads an input named \"limit\"; the rule supplied no limit input")
				}
				return value.Cmp(limit) <= 0, nil
			},
			// A limit that holds no value is read as zero only when the
			// declaration states `absent as zero` and the rule names it, exactly
			// as tei.number.within reads its bounds. Any other mapping is refused,
			// so an absence keeps its own reason rather than being read as a value
			// this implementation invented.
			Absent: func(mapping string) (*big.Rat, bool) {
				if mapping != "zero" {
					return nil, false
				}
				return new(big.Rat), true
			},
		},
		{
			// tei.number.every-within decides "every row's value is within its
			// own range". It is the row form of tei.number.within, and it reads
			// the same three input names: value, low and high. A constant bound
			// is one value for the whole relation (the evaluator writes it into
			// every row), so a rule states either a bound column or a limit, and
			// the comparison is always row against row.
			//
			// A range whose low is above its high is a wrong specification, not
			// an out-of-range row: it is reported and never answered as
			// not-satisfied. A row whose value or bound was not read leaves the
			// answer to the composition, so that row's own reason is reported. A
			// row outside its own range is the counterexample the declaration's
			// `refutes on some rows` is about, and it is found even when another
			// row was not read (decision section 8).
			ID:    "tei.number.every-within",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-within reads an input named \"value\"; the rule supplied no value input")
				}
				lows, ok := rows["low"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-within reads an input named \"low\"; the rule supplied no low input")
				}
				highs, ok := rows["high"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-within reads an input named \"high\"; the rule supplied no high input")
				}
				if len(values) != len(lows) || len(values) != len(highs) {
					// The three inputs are columns of the same rows, so they must
					// be the same length. Comparing rows that do not belong
					// together would answer a question about other records.
					return TriMaybe, fmt.Errorf("every-within reads %d value rows, %d low rows and %d high rows; all are columns of the same rows",
						len(values), len(lows), len(highs))
				}
				// A row the reader reports as present without a value is a
				// contract violation, not a row that holds none. It is checked for
				// every row before any row is compared, so a known counterexample
				// cannot hide it (decision section 8.1).
				for index := range values {
					for name, column := range map[string][]NumberReading{"value": values, "low": lows, "high": highs} {
						if column[index].State == ValuePresent && column[index].Value == nil {
							return TriMaybe, fmt.Errorf("every-within reads row %d as present without a %s", index, name)
						}
					}
				}
				// A low above its high is the same wrong specification on every
				// row it is stated for, so it is reported before any row is
				// compared rather than turned into a decided answer.
				for index := range values {
					if lows[index].State != ValuePresent || highs[index].State != ValuePresent {
						continue
					}
					if lows[index].Value.Cmp(highs[index].Value) > 0 {
						return TriMaybe, fmt.Errorf("every-within: row %d states low (%s) above high (%s); the range specification is wrong",
							index, lows[index].Value.RatString(), highs[index].Value.RatString())
					}
				}
				unreadable := false
				for index := range values {
					value, low, high := values[index], lows[index], highs[index]
					if value.State != ValuePresent || low.State != ValuePresent || high.State != ValuePresent {
						unreadable = true
						continue
					}
					if value.Value.Cmp(low.Value) < 0 || value.Value.Cmp(high.Value) > 0 {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
			// A bound that holds no value is read as zero only when the
			// declaration states `absent as zero` and the rule names it, exactly
			// as tei.number.within reads it. Any other mapping is refused, so an
			// absence keeps its own reason.
			Absent: func(mapping string) (*big.Rat, bool) {
				if mapping != "zero" {
					return nil, false
				}
				return new(big.Rat), true
			},
		},
		{
			// tei.number.every-non-negative decides "every row's value is not
			// negative". It is the row form of tei.number.non-negative, which
			// already ships for one record; a rule about a column of amounts asks
			// the same question of every row, and before this the only row form
			// of a number was a comparison against another column.
			//
			// A row that holds no value is not zero: it is a row the operator
			// was not given a value for, so it answers TriMaybe and the
			// evaluator reports that row's own reason (section 5). A row that
			// was not read is the same. A witnessed negative row refutes the
			// contract however many other rows are unknown, which is the same
			// rule tei.number.every-at-most follows.
			ID:    "tei.number.every-non-negative",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-non-negative reads an input named \"value\"; the rule supplied no value input")
				}
				// A row the reader reports as present without a value is a
				// contract violation, not a row that holds none. It is reported
				// before any row is compared, so a known counterexample cannot
				// hide it.
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value == nil {
						return TriMaybe, fmt.Errorf("every-non-negative reads row %d as present without a value", index)
					}
				}
				unreadable := false
				for index := range values {
					row := values[index]
					if row.State != ValuePresent {
						unreadable = true
						continue
					}
					if row.Value.Sign() < 0 {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
			// A declaration may state how an absent value is read. This
			// implementation reads no mapping: "absent is zero" would answer
			// the question with a value the author never wrote, and zero is
			// only non-negative by construction.
			Absent: func(mapping string) (*big.Rat, bool) {
				if mapping != "zero" {
					return nil, false
				}
				return new(big.Rat), true
			},
		},
		{
			// tei.number.some-negative decides "some row's value is negative".
			// It is the existential dual of every-non-negative, which states
			// ∀x. x >= 0: the dual is ∃x. ¬(x >= 0), that is ∃x. x < 0, and
			// this operator answers exactly that question. It is NOT
			// "some row's value is not negative" — that would be
			// ∃x. x >= 0, a different question with a different answer
			// (decision section 17.7).
			//
			// A row whose value is negative is the witness, so it answers
			// TriYes; a row whose value is non-negative is a counterexample
			// to "some row is negative" and answers TriNo. A row that holds
			// no value or was not read leaves TriMaybe, so the row's own
			// reason is reported unless a witness was seen.
			//
			// The fold is the disjunction: TriYes as soon as one row is
			// negative, TriNo only when every row was read and none is. The
			// empty relation refutes "some row is negative", which is why the
			// identity is TriNo and why this answer is the opposite of
			// every-non-negative's.
			ID:    "tei.number.some-negative",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-negative reads an input named \"value\"; the rule supplied no value input")
				}
				// A row the reader reports as present without a value is a
				// contract violation, not a row that holds none. It is
				// reported before any row is compared, so a known witness
				// cannot hide it.
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value == nil {
						return TriMaybe, fmt.Errorf("some-negative reads row %d as present without a value", index)
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					row := values[index]
					switch {
					case row.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case row.Value.Sign() < 0:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
			// A declaration may state how an absent value is read. This
			// implementation reads no mapping: "absent is zero" would answer
			// the question with a value the author never wrote, and zero is
			// non-negative, so it would also refute "some row is negative"
			// on a row that states nothing.
			Absent: func(mapping string) (*big.Rat, bool) {
				return nil, false
			},
		},
		{
			// tei.number.every-non-zero decides "every row's value is not zero".
			// It is the row form of tei.number.non-zero, which already ships for
			// one record; without it a rule about a column of amounts could not
			// ask the question every one-record form already answers.
			//
			// A row that holds no value and a row nobody read are not zero and
			// not a value either: they leave the answer to the composition
			// (TriMaybe), so the row's own reason is reported (section 5). A
			// zero row that was seen refutes the contract however many other
			// rows are unknown.
			ID:    "tei.number.every-non-zero",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-non-zero reads an input named \"value\"; the rule supplied no value input")
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value == nil {
						return TriMaybe, fmt.Errorf("every-non-zero reads row %d as present without a value", index)
					}
				}
				unreadable := false
				for index := range values {
					row := values[index]
					if row.State != ValuePresent {
						unreadable = true
						continue
					}
					if row.Value.Sign() == 0 {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
			// An absent value is not zero and is not a value: reading it as zero
			// would refute the rule from a value the author never wrote, and
			// reading it as anything else would invent one. This implementation
			// therefore reads no mapping and leaves the row's own reason.
			Absent: func(string) (*big.Rat, bool) { return nil, false },
		},
		{
			// tei.number.at-least decides "the value is at least its floor" for
			// one record. It is the mirror of tei.number.at-most: the upper
			// bound shipped in both forms, but a rule that states a lower bound
			// had no shipped implementation whose meaning was that comparison,
			// so it had to be rewritten with the operands swapped and read as
			// an upper bound instead (decision section 8.4).
			//
			// The comparison includes equality: a value equal to its floor is
			// at least it. A missing input is reported rather than read as
			// zero.
			ID:    "tei.number.at-least",
			Input: semantic.OperatorInputNumber,
			Numbers: func(values map[string]*big.Rat) (bool, error) {
				value, ok := values["value"]
				if !ok {
					return false, fmt.Errorf("at-least reads an input named \"value\"; the rule supplied no value input")
				}
				floor, ok := values["floor"]
				if !ok {
					return false, fmt.Errorf("at-least reads an input named \"floor\"; the rule supplied no floor input")
				}
				return value.Cmp(floor) >= 0, nil
			},
			// A floor that holds no value is read as zero only when the
			// declaration states `absent as zero` and the rule names it, exactly
			// as tei.number.at-most reads its limit. Any other mapping is
			// refused, so an absence keeps its own reason rather than being read
			// as a value this implementation invented.
			Absent: func(mapping string) (*big.Rat, bool) {
				if mapping != "zero" {
					return nil, false
				}
				return new(big.Rat), true
			},
		},
		{
			// tei.number.every-at-least decides "every row's value is at least
			// its floor". Both inputs are columns of the relation's rows: a
			// row-scoped input reads a column, never one constant, so the
			// comparison is row against row and a single row below its own
			// floor is the counterexample the declaration's `refutes on some
			// rows` is about. It is the mirror of tei.number.every-at-most.
			//
			// A row whose value or floor was not read answers TriMaybe, so the
			// evaluator reports that row's own reason instead of reading it as
			// zero.
			ID:    "tei.number.every-at-least",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-at-least reads an input named \"value\"; the rule supplied no value input")
				}
				floors, ok := rows["floor"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-at-least reads an input named \"floor\"; the rule supplied no floor input")
				}
				if len(values) != len(floors) {
					// Both inputs are columns of the same rows, so they must
					// be the same length. Comparing a short column against a
					// long one would compare rows that do not belong together.
					return TriMaybe, fmt.Errorf("every-at-least reads %d value rows and %d floor rows; both are columns of the same rows", len(values), len(floors))
				}
				// The reasons given for every-at-most apply unchanged: a
				// witnessed counterexample is a counterexample however many
				// rows around it were not read, so every row is looked at
				// before an unreadable row decides the answer, and a row the
				// reader reports as present without a value is a contract
				// violation checked for every row before any row is compared.
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value == nil {
						return TriMaybe, fmt.Errorf("every-at-least reads row %d as present without a value", index)
					}
					if floors[index].State == ValuePresent && floors[index].Value == nil {
						return TriMaybe, fmt.Errorf("every-at-least reads row %d as present without a floor", index)
					}
				}
				unreadable := false
				for index := range values {
					value, floor := values[index], floors[index]
					if value.State != ValuePresent || floor.State != ValuePresent {
						unreadable = true
						continue
					}
					if value.Value.Cmp(floor.Value) < 0 {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
			// An absence is read as zero only when the declaration states the
			// mapping and the rule names it, exactly as every-at-most reads its
			// limit (decision section 5).
			Absent: func(mapping string) (*big.Rat, bool) {
				if mapping != "zero" {
					return nil, false
				}
				return new(big.Rat), true
			},
		},
		{
			// tei.number.every-at-most decides "every row's value is at most
			// its limit". Both inputs are columns of the relation's rows: a
			// row-scoped input reads a column, never one constant, so the
			// comparison is row against row and a single row above its own
			// limit is the counterexample the declaration's `refutes on some
			// rows` is about.
			//
			// A row whose value or limit was not read answers TriMaybe, so
			// the evaluator reports that row's own reason instead of reading
			// it as zero.
			ID:    "tei.number.every-at-most",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-at-most reads an input named \"value\"; the rule supplied no value input")
				}
				limits, ok := rows["limit"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-at-most reads an input named \"limit\"; the rule supplied no limit input")
				}
				if len(values) != len(limits) {
					// Both inputs are columns of the same rows, so they must
					// be the same length. Comparing a short column against a
					// long one would compare rows that do not belong together.
					return TriMaybe, fmt.Errorf("every-at-most reads %d value rows and %d limit rows; both are columns of the same rows", len(values), len(limits))
				}
				// A row that cannot be compared leaves the answer undecided
				// only when no other row already refutes the contract. A
				// witnessed counterexample is a counterexample however many
				// rows around it were not read, so the rows are all looked at
				// before a row that cannot be compared decides the answer:
				// stopping at the first such row made the answer depend on the
				// order the rows happened to be read in (decision section 8).
				// A row the reader reports as present without a value is a
				// contract violation, not a value that was absent. It is
				// checked for every row before any row is compared: a known
				// counterexample must not hide a violation the reader made
				// (decision section 8.1).
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value == nil {
						return TriMaybe, fmt.Errorf("every-at-most reads row %d as present without a value", index)
					}
					if limits[index].State == ValuePresent && limits[index].Value == nil {
						return TriMaybe, fmt.Errorf("every-at-most reads row %d as present without a limit", index)
					}
				}
				unreadable := false
				for index := range values {
					value, limit := values[index], limits[index]
					if value.State != ValuePresent || limit.State != ValuePresent {
						unreadable = true
						continue
					}
					if value.Value.Cmp(limit.Value) > 0 {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
			// A declaration may state how an absent value is read, and a rule
			// may name that mapping. This implementation reads the one
			// mapping it knows: `zero`, which the author states on the
			// declaration. An absence is then a value of zero rather than
			// something this implementation invented, and a mapping it does
			// not know leaves the row's own reason (decision section 5).
			Absent: func(mapping string) (*big.Rat, bool) {
				if mapping != "zero" {
					return nil, false
				}
				return new(big.Rat), true
			},
		},
		{
			// tei.number.some-zero decides "some row's value is zero". It is
			// the existential dual of every-non-zero, which states
			// ∀x. x != 0: the dual is ∃x. ¬(x != 0), that is ∃x. x = 0.
			//
			// It is NOT "some row's value is not zero" (that would be
			// ∃x. x != 0, which is a different question; decision section
			// 17.7). The name says which question it answers: zero is the
			// witness.
			//
			// A row whose value is zero is the witness and answers TriYes; a
			// row whose value is not zero is a counterexample and answers
			// TriNo. A row that holds no value or was not read answers
			// TriMaybe, so the row's own reason is reported unless a witness
			// was seen. The empty relation refutes "some row is zero".
			ID:    "tei.number.some-zero",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-zero reads an input named \"value\"; the rule supplied no value input")
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value == nil {
						return TriMaybe, fmt.Errorf("some-zero reads row %d as present without a value", index)
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					row := values[index]
					switch {
					case row.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case row.Value.Sign() == 0:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
			// A declaration may state how an absent value is read.
			// `absent as zero` would turn a row the author never wrote into
			// the witness itself, so this implementation reads no mapping.
			Absent: func(mapping string) (*big.Rat, bool) { return nil, false },
		},
		{
			// tei.number.some-below decides "some row's value is below its
			// floor". It is the existential dual of every-at-least, which
			// states ∀x. x >= floor: the dual is ∃x. ¬(x >= floor), that is
			// ∃x. x < floor.
			//
			// It is NOT "some row's value is at least its floor". The name
			// says which question it answers, and the inequality turns over.
			//
			// A row whose value is below its floor is the witness and answers
			// TriYes; a row on or above its floor is a counterexample and
			// answers TriNo. A row that holds no value or was not read
			// answers TriMaybe. The empty relation refutes "some row is
			// below".
			ID:    "tei.number.some-below",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-below reads an input named \"value\"; the rule supplied no value input")
				}
				floors, ok := rows["floor"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-below reads an input named \"floor\"; the rule supplied no floor input")
				}
				if len(values) != len(floors) {
					return TriMaybe, fmt.Errorf("some-below reads %d value rows and %d floor rows; both are columns of the same rows", len(values), len(floors))
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value == nil {
						return TriMaybe, fmt.Errorf("some-below reads row %d as present without a value", index)
					}
					if floors[index].State == ValuePresent && floors[index].Value == nil {
						return TriMaybe, fmt.Errorf("some-below reads row %d as present without a floor", index)
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					value, floor := values[index], floors[index]
					switch {
					case value.State != ValuePresent || floor.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case value.Value.Cmp(floor.Value) < 0:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
			Absent: func(mapping string) (*big.Rat, bool) { return nil, false },
		},
		{
			// tei.number.some-above decides "some row's value is above its
			// limit". It is the existential dual of every-at-most, which
			// states ∀x. x <= limit: the dual is ∃x. ¬(x <= limit), that is
			// ∃x. x > limit.
			//
			// A row whose value is above its limit is the witness and answers
			// TriYes; a row on or below its limit is a counterexample. The
			// empty relation refutes "some row is above".
			ID:    "tei.number.some-above",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-above reads an input named \"value\"; the rule supplied no value input")
				}
				limits, ok := rows["limit"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-above reads an input named \"limit\"; the rule supplied no limit input")
				}
				if len(values) != len(limits) {
					return TriMaybe, fmt.Errorf("some-above reads %d value rows and %d limit rows; both are columns of the same rows", len(values), len(limits))
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value == nil {
						return TriMaybe, fmt.Errorf("some-above reads row %d as present without a value", index)
					}
					if limits[index].State == ValuePresent && limits[index].Value == nil {
						return TriMaybe, fmt.Errorf("some-above reads row %d as present without a limit", index)
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					value, limit := values[index], limits[index]
					switch {
					case value.State != ValuePresent || limit.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case value.Value.Cmp(limit.Value) > 0:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
			Absent: func(mapping string) (*big.Rat, bool) { return nil, false },
		},
		{
			// tei.number.some-outside decides "some row's value is outside
			// its range". It is the existential dual of every-within, which
			// states ∀x. low <= x <= high: the dual is
			// ∃x. ¬(low <= x <= high), that is ∃x. x < low or x > high.
			//
			// The bounds run in one direction: a value outside the closed
			// range is the witness. A low above its high is the same wrong
			// range specification every-within refuses, so it is reported as
			// an error before any row is compared rather than turned into a
			// decided answer.
			ID:    "tei.number.some-outside",
			Input: semantic.OperatorInputNumber,
			NumberRows: func(rows map[string][]NumberReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-outside reads an input named \"value\"; the rule supplied no value input")
				}
				lows, ok := rows["low"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-outside reads an input named \"low\"; the rule supplied no low input")
				}
				highs, ok := rows["high"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-outside reads an input named \"high\"; the rule supplied no high input")
				}
				if len(values) != len(lows) || len(values) != len(highs) {
					return TriMaybe, fmt.Errorf("some-outside reads %d value rows, %d low rows and %d high rows; all are columns of the same rows",
						len(values), len(lows), len(highs))
				}
				for index := range values {
					for name, column := range map[string][]NumberReading{"value": values, "low": lows, "high": highs} {
						if column[index].State == ValuePresent && column[index].Value == nil {
							return TriMaybe, fmt.Errorf("some-outside reads row %d as present without a %s", index, name)
						}
					}
				}
				for index := range values {
					if lows[index].State != ValuePresent || highs[index].State != ValuePresent {
						continue
					}
					if lows[index].Value.Cmp(highs[index].Value) > 0 {
						return TriMaybe, fmt.Errorf("some-outside: row %d states low (%s) above high (%s); the range specification is wrong",
							index, lows[index].Value.RatString(), highs[index].Value.RatString())
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					value, low, high := values[index], lows[index], highs[index]
					switch {
					case value.State != ValuePresent || low.State != ValuePresent || high.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case value.Value.Cmp(low.Value) < 0 || value.Value.Cmp(high.Value) > 0:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
			Absent: func(mapping string) (*big.Rat, bool) { return nil, false },
		},
		{
			// tei.day.not-before decides "the value's day is not before the
			// deadline's day". Both inputs are calendar days, and a day is
			// read as a day: the reader reports which day each attribute
			// holds, and this implementation compares the two. A day is never
			// read through the decimal reader, where `2026-04-01` would not be
			// a value anyone wrote.
			//
			// The two days are the same day when the rule's subject and its
			// deadline name the same attribute; the answer is then that the day
			// is not before itself, which holds.
			ID:    "tei.day.not-before",
			Input: semantic.OperatorInputDate,
			// A deadline that holds no day is read as `open`, meaning "no
			// deadline was set", only when the declaration (or the rule) states
			// `absent as open`. An open deadline constrains nothing, so the
			// rule holds. Any other name is refused, so an absence keeps its
			// own reason rather than becoming a day this implementation
			// invented (decision section 8.7).
			AbsentValue: absentOpenDeadline,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value, ok := values["value"]
				if !ok || value.Date == nil {
					return false, fmt.Errorf("not-before reads an input named \"value\" as a calendar day; the rule supplied no day")
				}
				deadline, ok := values["deadline"]
				if !ok || deadline.Date == nil {
					return false, fmt.Errorf("not-before reads an input named \"deadline\" as a calendar day; the rule supplied no day")
				}
				return value.Date.Compare(*deadline.Date) >= 0, nil
			},
		},
		{
			// tei.day.every-not-before decides "every row's day is not before
			// the deadline's day". It is the row form of tei.day.not-before:
			// the same two days, asked of every row of a relation instead of
			// of one record. Both inputs are calendar days, and a day is read
			// as a day: the reader reports which day each attribute holds, and
			// this implementation compares the two. A day is never read through
			// the decimal reader, where `2026-04-01` would not be a value
			// anyone wrote.
			//
			// The deadline may be a column of the rows or one constant for the
			// whole relation; either way every row is compared against its own
			// deadline, and one row before its own deadline is the
			// counterexample the declaration's `refutes on some rows` is about.
			//
			// A row whose day or deadline was not read, or holds no value,
			// answers TriMaybe, so the evaluator reports that row's own reason
			// instead of reading it as a day this implementation invented. The
			// rows are all looked at before such a row decides the answer: a
			// counterexample that was seen is a counterexample however many
			// rows around it were not read (decision section 8).
			ID:    "tei.day.every-not-before",
			Input: semantic.OperatorInputDate,
			// The row form reads the same `open` name as the one-record form: a
			// row that holds no deadline has none set (decision section 8.7).
			AbsentValue: absentOpenDeadline,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-not-before reads an input named \"value\"; the rule supplied no value input")
				}
				deadlines, ok := rows["deadline"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-not-before reads an input named \"deadline\"; the rule supplied no deadline input")
				}
				if len(values) != len(deadlines) {
					// Both inputs are columns of the same rows, so they must be
					// the same length. Comparing a short column against a long
					// one would compare rows that do not belong together.
					return TriMaybe, fmt.Errorf("every-not-before reads %d value rows and %d deadline rows; both are columns of the same rows", len(values), len(deadlines))
				}
				// A row the reader reports as present without a value is a
				// contract violation, not a value that was absent. It is checked
				// for every row before any row is compared: a known
				// counterexample must not hide a violation the reader made
				// (decision section 8.1).
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputDate {
						return TriMaybe, fmt.Errorf("every-not-before reads row %d as present without a day", index)
					}
					if deadlines[index].State == ValuePresent && deadlines[index].Value.Kind() != semantic.OperatorInputDate {
						return TriMaybe, fmt.Errorf("every-not-before reads row %d as present without a deadline day", index)
					}
				}
				unreadable := false
				for index := range values {
					value, deadline := values[index], deadlines[index]
					if value.State != ValuePresent || deadline.State != ValuePresent {
						unreadable = true
						continue
					}
					if value.Value.Date.Compare(*deadline.Value.Date) < 0 {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
		},
		{
			// tei.day.not-after decides "the value's day is not after the
			// cut-off's day". It is the upper bound of the same comparison
			// tei.day.not-before states at the lower end, and the day is read
			// as a day: the reader reports which day each attribute holds and
			// this implementation compares the two, never the decimal reader,
			// where `2026-04-01` would not be a value anyone wrote.
			//
			// The two days are the same day when the rule's subject and its
			// cut-off name the same attribute; the answer is then that the day
			// is not after itself, which holds.
			//
			// A cut-off that holds no day is read as `open`, meaning "no
			// cut-off was set", only when the declaration (or the rule) states
			// `absent as open`. An open cut-off constrains nothing, so the rule
			// holds. The name means the same thing for both bounds — nothing is
			// imposed — but the day it denotes has to be the far end for this
			// direction: the earliest possible day closes a lower bound and
			// leaves an upper one empty, so an open cut-off reads as the last
			// day the calendar allows rather than the first (absentOpenCutoff).
			ID:          "tei.day.not-after",
			Input:       semantic.OperatorInputDate,
			AbsentValue: absentOpenCutoff,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value, ok := values["value"]
				if !ok || value.Date == nil {
					return false, fmt.Errorf("not-after reads an input named \"value\" as a calendar day; the rule supplied no day")
				}
				cutoff, ok := values["cutoff"]
				if !ok || cutoff.Date == nil {
					return false, fmt.Errorf("not-after reads an input named \"cutoff\" as a calendar day; the rule supplied no day")
				}
				return value.Date.Compare(*cutoff.Date) <= 0, nil
			},
		},
		{
			// tei.day.before is the strict upper bound. Equality refutes it.
			// The rule must supply both days; this implementation deliberately
			// supplies no absent-value mapping. An open strict bound is not a
			// substitute for the greatest calendar day.
			ID:    "tei.day.before",
			Input: semantic.OperatorInputDate,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value, ok := values["value"]
				if !ok || value.Kind() != semantic.OperatorInputDate {
					return false, fmt.Errorf("before reads an input named \"value\" as a calendar day; the rule supplied no day")
				}
				cutoff, ok := values["cutoff"]
				if !ok || cutoff.Kind() != semantic.OperatorInputDate {
					return false, fmt.Errorf("before reads an input named \"cutoff\" as a calendar day; the rule supplied no day")
				}
				return value.Date.Compare(*cutoff.Date) < 0, nil
			},
		},
		{
			// tei.day.every-not-after decides "every row's day is not after the
			// cut-off's day". It is the row form of tei.day.not-after: the same
			// two days, asked of every row of a relation instead of one record.
			//
			// The cut-off may be a column of the rows or one constant for the
			// whole relation; either way every row is compared against its own
			// cut-off, and one row after its own cut-off is the counterexample
			// the declaration's `refutes on some rows` is about.
			//
			// A row whose day or cut-off was not read, or holds no value,
			// answers TriMaybe, so the evaluator reports that row's own reason
			// instead of reading it as a day this implementation invented. The
			// rows are all looked at before such a row decides the answer: a
			// counterexample that was seen is a counterexample however many
			// rows around it were not read (decision section 8).
			ID:          "tei.day.every-not-after",
			Input:       semantic.OperatorInputDate,
			AbsentValue: absentOpenCutoff,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-not-after reads an input named \"value\"; the rule supplied no value input")
				}
				cutoffs, ok := rows["cutoff"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-not-after reads an input named \"cutoff\"; the rule supplied no cutoff input")
				}
				if len(values) != len(cutoffs) {
					// Both inputs are columns of the same rows, so they must be
					// the same length. Comparing a short column against a long
					// one would compare rows that do not belong together.
					return TriMaybe, fmt.Errorf("every-not-after reads %d value rows and %d cutoff rows; both are columns of the same rows", len(values), len(cutoffs))
				}
				// A row the reader reports as present without a value is a
				// contract violation, not a value that was absent. It is checked
				// for every row before any row is compared: a known
				// counterexample must not hide a violation the reader made
				// (decision section 8.1).
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputDate {
						return TriMaybe, fmt.Errorf("every-not-after reads row %d as present without a day", index)
					}
					if cutoffs[index].State == ValuePresent && cutoffs[index].Value.Kind() != semantic.OperatorInputDate {
						return TriMaybe, fmt.Errorf("every-not-after reads row %d as present without a cutoff day", index)
					}
				}
				unreadable := false
				for index := range values {
					value, cutoff := values[index], cutoffs[index]
					if value.State != ValuePresent || cutoff.State != ValuePresent {
						unreadable = true
						continue
					}
					if value.Value.Date.Compare(*cutoff.Value.Date) > 0 {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
		},
		{
			// tei.day.some-before decides "some row's day is before its
			// deadline". It is the existential dual of every-not-before,
			// which states ∀x. x >= deadline: the dual is ∃x. ¬(x >= deadline),
			// that is ∃x. x < deadline.
			//
			// It is NOT "some row's day is not before its deadline" (that
			// would be ∃x. x >= deadline, a different question with a
			// different answer; decision section 17.7).
			//
			// A row whose day is before its deadline is the witness and
			// answers TriYes; a row on or after its deadline is a
			// counterexample and answers TriNo. A row that holds no day or was
			// not read answers TriMaybe, so the row's own reason is reported
			// unless a witness was seen. The empty relation refutes "some row
			// is before its deadline".
			ID:    "tei.day.some-before",
			Input: semantic.OperatorInputDate,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-before reads an input named \"value\"; the rule supplied no value input")
				}
				deadlines, ok := rows["deadline"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-before reads an input named \"deadline\"; the rule supplied no deadline input")
				}
				if len(values) != len(deadlines) {
					return TriMaybe, fmt.Errorf("some-before reads %d value rows and %d deadline rows; both are columns of the same rows", len(values), len(deadlines))
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputDate {
						return TriMaybe, fmt.Errorf("some-before reads row %d as present without a day", index)
					}
					if deadlines[index].State == ValuePresent && deadlines[index].Value.Kind() != semantic.OperatorInputDate {
						return TriMaybe, fmt.Errorf("some-before reads row %d as present without a deadline day", index)
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					value, deadline := values[index], deadlines[index]
					switch {
					case value.State != ValuePresent || deadline.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case value.Value.Date.Compare(*deadline.Value.Date) < 0:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
		},
		{
			// tei.day.some-after decides "some row's day is after its cutoff".
			// It is the existential dual of every-not-after, which states
			// ∀x. x <= cutoff: the dual is ∃x. ¬(x <= cutoff), that is
			// ∃x. x > cutoff.
			//
			// It is NOT "some row's day is not after its cutoff". The name
			// says which question it answers.
			//
			// A row whose day is after its cutoff is the witness and answers
			// TriYes; a row on or before its cutoff is a counterexample and
			// answers TriNo. A row that holds no day or was not read answers
			// TriMaybe. The empty relation refutes "some row is after its
			// cutoff".
			ID:    "tei.day.some-after",
			Input: semantic.OperatorInputDate,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-after reads an input named \"value\"; the rule supplied no value input")
				}
				cutoffs, ok := rows["cutoff"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-after reads an input named \"cutoff\"; the rule supplied no cutoff input")
				}
				if len(values) != len(cutoffs) {
					return TriMaybe, fmt.Errorf("some-after reads %d value rows and %d cutoff rows; both are columns of the same rows", len(values), len(cutoffs))
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputDate {
						return TriMaybe, fmt.Errorf("some-after reads row %d as present without a day", index)
					}
					if cutoffs[index].State == ValuePresent && cutoffs[index].Value.Kind() != semantic.OperatorInputDate {
						return TriMaybe, fmt.Errorf("some-after reads row %d as present without a cutoff day", index)
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					value, cutoff := values[index], cutoffs[index]
					switch {
					case value.State != ValuePresent || cutoff.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case value.Value.Date.Compare(*cutoff.Value.Date) > 0:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
		},
		{
			// tei.text.blank decides "the text holds nothing but blanks": the
			// empty text, or U+0020 only, which is what a fixed-length column
			// pads with. Tab, newline and the full-width space are characters
			// somebody wrote, so they are not blanks here. It is not presence:
			// a record that holds no value is read as `empty` only when the
			// declaration states `absent as empty` (decision section 8.7).
			ID:          "tei.text.blank",
			Input:       semantic.OperatorInputText,
			AbsentValue: absentEmptyText,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value := values["value"]
				if value.Kind() != semantic.OperatorInputText {
					return false, fmt.Errorf("blank requires a text input named value")
				}
				return strings.Trim(*value.Text, " ") == "", nil
			},
		},
		{
			ID:    "tei.text.non-empty",
			Input: semantic.OperatorInputText,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value := values["value"]
				if value.Kind() != semantic.OperatorInputText {
					return false, fmt.Errorf("non-empty requires a text input named value")
				}
				return *value.Text != "", nil
			},
		},
		{
			// tei.text.at-most-length decides "the text holds at most limit
			// characters". One character is one Unicode code point (a Go rune),
			// so the text "25" holds two characters and an emoji holds one; an
			// empty text holds zero. The limit is a count, so a limit that is
			// not an integer is a declaration error rather than a character
			// count rounded to whichever side this implementation chose.
			ID:    "tei.text.at-most-length",
			Input: semantic.OperatorInputText,
			// A text that holds nothing is read as `empty`, the text of length
			// zero, only when the declaration (or the rule) states
			// `absent as empty` (decision section 8.7). Any other name is
			// refused, so an absence keeps its own reason.
			AbsentValue: absentEmptyText,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value, ok := values["value"]
				if !ok {
					return false, fmt.Errorf("at-most-length reads an input named \"value\"; the rule supplied no value input")
				}
				limit, ok := values["limit"]
				if !ok {
					return false, fmt.Errorf("at-most-length reads an input named \"limit\"; the rule supplied no limit input")
				}
				if value.Text == nil {
					return false, fmt.Errorf("at-most-length reads a text; its value input was not read as a text")
				}
				if limit.Number == nil {
					return false, fmt.Errorf("at-most-length reads a number for its limit; its limit input was not read as a number")
				}
				if !limit.Number.IsInt() {
					return false, fmt.Errorf("at-most-length reads the limit as a count of characters, but the rule supplied %s", limit.Number.RatString())
				}
				count := new(big.Rat).SetInt64(int64(utf8.RuneCountInString(*value.Text)))
				return count.Cmp(limit.Number) <= 0, nil
			},
		},
		{
			ID:    "tei.text.every-non-empty",
			Input: semantic.OperatorInputText,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-non-empty requires an input named value")
				}
				// The rows are all read before an answer is given: a row that
				// cannot be compared is reported before a row that refutes the
				// rule, so a known counterexample does not hide a reader that
				// contradicts itself (decision section 8.1). The answers are
				// combined by the one fold the three-valued answers have, not
				// by a loop written here.
				answers := make([]Tri, 0, len(values))
				for i, value := range values {
					if value.State != ValuePresent {
						answers = append(answers, TriMaybe)
						continue
					}
					if value.Value.Kind() != semantic.OperatorInputText {
						return TriMaybe, fmt.Errorf("every-non-empty reads row %d as present without a text", i)
					}
					if *value.Value.Text == "" {
						answers = append(answers, TriNo)
						continue
					}
					answers = append(answers, TriYes)
				}
				return TriFold(TriYes, TriAnd, answers), nil
			},
		},
		{
			// tei.text.some-empty decides "some row's text is empty". It is the
			// existential dual of every-non-empty, which states ∀x. x != "": the
			// dual is ∃x. ¬(x != ""), that is ∃x. x = "".
			//
			// It is NOT "some row's text is not empty" (that would be
			// ∃x. x != "", a different question with a different answer;
			// decision section 17.7). The name says which question it answers:
			// an empty text is the witness.
			//
			// A row whose text is empty is the witness and answers TriYes; a
			// row whose text is not empty is a counterexample and answers
			// TriNo. A row that holds no value or was not read answers
			// TriMaybe, so the row's own reason is reported unless a witness
			// was seen. The empty relation refutes "some row is empty".
			ID:    "tei.text.some-empty",
			Input: semantic.OperatorInputText,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-empty reads an input named \"value\"; the rule supplied no value input")
				}
				for i := range values {
					if values[i].State == ValuePresent && values[i].Value.Kind() != semantic.OperatorInputText {
						return TriMaybe, fmt.Errorf("some-empty reads row %d as present without a text", i)
					}
				}
				answers := make([]Tri, 0, len(values))
				for _, value := range values {
					switch {
					case value.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case *value.Value.Text == "":
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
		},
		{
			// tei.text.some-different-from decides "some row's text differs
			// from the other text". It is the existential dual of
			// every-same-as, which states ∀x. x = other: the dual is
			// ∃x. ¬(x = other), that is ∃x. x != other.
			//
			// It is NOT "some row's text is not the same as the other" read
			// the other way round — the question is asked per row, against
			// the row's own `other` value, exactly as every-same-as is.
			//
			// A row whose texts differ is the witness and answers TriYes; a
			// row whose texts are the same is a counterexample and answers
			// TriNo. A row whose texts were not read, or holds no text,
			// answers TriMaybe. The empty relation refutes "some row differs".
			ID:    "tei.text.some-different-from",
			Input: semantic.OperatorInputText,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-different-from reads an input named \"value\"; the rule supplied no value input")
				}
				others, ok := rows["other"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-different-from reads an input named \"other\"; the rule supplied no other input")
				}
				if len(values) != len(others) {
					return TriMaybe, fmt.Errorf("some-different-from reads %d value rows and %d other rows; both are columns of the same rows", len(values), len(others))
				}
				for i := range values {
					if values[i].State == ValuePresent && values[i].Value.Kind() != semantic.OperatorInputText {
						return TriMaybe, fmt.Errorf("some-different-from reads row %d as present without a text", i)
					}
					if others[i].State == ValuePresent && others[i].Value.Kind() != semantic.OperatorInputText {
						return TriMaybe, fmt.Errorf("some-different-from reads row %d as present without an other text", i)
					}
				}
				answers := make([]Tri, 0, len(values))
				for i := range values {
					value, other := values[i], others[i]
					switch {
					case value.State != ValuePresent || other.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case *value.Value.Text != *other.Value.Text:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
		},
		{
			// tei.text.every-same-as decides "every row's text is exactly the
			// other text". It is the row form of tei.text.same-as: the same two
			// texts, asked of every row of a relation instead of of one record.
			// Both inputs are texts, and a text is read as a text: the reader
			// reports what each attribute holds, and this implementation
			// compares the two. A text is never read as a number, so the text
			// "7" and the number 7 are not the same value and are never
			// compared.
			//
			// One row whose two texts differ is the counterexample the
			// declaration's `refutes on some rows` is about. A row whose texts
			// were not read, or holds no text, answers TriMaybe, so the evaluator
			// reports that row's own reason instead of reading it as a text this
			// implementation invented. The rows are all looked at before such a
			// row decides the answer: a counterexample that was seen is a
			// counterexample however many rows around it were not read (decision
			// section 8).
			ID:    "tei.text.every-same-as",
			Input: semantic.OperatorInputText,
			// The row form reads the same `empty` name as the one-record form:
			// a row that holds no text holds the text of length zero (section
			// 8.7).
			AbsentValue: absentEmptyText,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-same-as reads an input named \"value\"; the rule supplied no value input")
				}
				others, ok := rows["other"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-same-as reads an input named \"other\"; the rule supplied no other input")
				}
				if len(values) != len(others) {
					return TriMaybe, fmt.Errorf("every-same-as reads %d value rows and %d other rows; both are columns of the same rows", len(values), len(others))
				}
				// A row the reader reports as present without a text is a
				// contract violation, not a text that was absent. It is checked
				// for every row before any row is compared: a known
				// counterexample must not hide a violation the reader made
				// (decision section 8.1).
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputText {
						return TriMaybe, fmt.Errorf("every-same-as reads row %d as present without a text", index)
					}
					if others[index].State == ValuePresent && others[index].Value.Kind() != semantic.OperatorInputText {
						return TriMaybe, fmt.Errorf("every-same-as reads row %d as present without an other text", index)
					}
				}
				unreadable := false
				for index := range values {
					value, other := values[index], others[index]
					if value.State != ValuePresent || other.State != ValuePresent {
						unreadable = true
						continue
					}
					if *value.Value.Text != *other.Value.Text {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
		},
		{
			ID:    "tei.truth.is-false",
			Input: semantic.OperatorInputTruth,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value := values["value"]
				if value.Kind() != semantic.OperatorInputTruth {
					return false, fmt.Errorf("is-false requires a truth input named value")
				}
				return !*value.Truth, nil
			},
		},
		{
			ID:    "tei.truth.every-is-false",
			Input: semantic.OperatorInputTruth,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-is-false requires an input named value")
				}
				// All the rows are read before an answer is given, so a reader
				// that contradicts itself is reported whatever order it appears
				// in, and a known counterexample does not hide it (decision
				// section 8.1). The one fold combines the answers.
				answers := make([]Tri, 0, len(values))
				for i, value := range values {
					if value.State != ValuePresent {
						answers = append(answers, TriMaybe)
						continue
					}
					if value.Value.Kind() != semantic.OperatorInputTruth {
						return TriMaybe, fmt.Errorf("every-is-false reads row %d as present without a truth", i)
					}
					if *value.Value.Truth {
						answers = append(answers, TriNo)
						continue
					}
					answers = append(answers, TriYes)
				}
				return TriFold(TriYes, TriAnd, answers), nil
			},
		},
		{
			// tei.truth.every-is-true decides "every row's truth holds". It is
			// the row form of tei.truth.is-true: the same truth, asked of every
			// row of a relation instead of of one record. A truth is read as a
			// truth, never as the number 1, which would answer a different
			// question.
			//
			// One row that holds false is the counterexample the declaration's
			// `refutes on some rows` is about. A row whose truth was not read, or
			// holds no truth, answers TriMaybe, so the evaluator reports that
			// row's own reason.
			ID:    "tei.truth.every-is-true",
			Input: semantic.OperatorInputTruth,
			// The row form reads the same `false` name as the one-record form:
			// a row that holds no truth does not hold true (section 8.7).
			AbsentValue: absentFalseTruth,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-is-true reads an input named \"value\"; the rule supplied no value input")
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputTruth {
						return TriMaybe, fmt.Errorf("every-is-true reads row %d as present without a truth", index)
					}
				}
				unreadable := false
				for index := range values {
					if values[index].State != ValuePresent {
						unreadable = true
						continue
					}
					if !*values[index].Value.Truth {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
		},
		{
			// tei.any.every-same-as decides "every row's value is exactly the
			// other value". It is the row form of tei.any.same-as, and it keeps
			// the same rule about kinds: an `any` value carries the type it was
			// read as, so a number and a text that spell the same characters are
			// different values and are never the same.
			//
			// One row whose two values differ is the counterexample. A row whose
			// value was not read answers TriMaybe, so the evaluator reports that
			// row's own reason.
			ID:    "tei.any.every-same-as",
			Input: semantic.OperatorInputAny,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-same-as reads an input named \"value\"; the rule supplied no value input")
				}
				others, ok := rows["other"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-same-as reads an input named \"other\"; the rule supplied no other input")
				}
				if len(values) != len(others) {
					return TriMaybe, fmt.Errorf("every-same-as reads %d value rows and %d other rows; both are columns of the same rows", len(values), len(others))
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputAny {
						return TriMaybe, fmt.Errorf("every-same-as reads row %d as present without a value", index)
					}
					if others[index].State == ValuePresent && others[index].Value.Kind() != semantic.OperatorInputAny {
						return TriMaybe, fmt.Errorf("every-same-as reads row %d as present without an other value", index)
					}
				}
				unreadable := false
				for index := range values {
					value, other := values[index], others[index]
					if value.State != ValuePresent || other.State != ValuePresent {
						unreadable = true
						continue
					}
					same, err := sameAnyOperatorValue(value.Value, other.Value)
					if err != nil {
						return TriMaybe, err
					}
					if !same {
						return TriNo, nil
					}
				}
				if unreadable {
					return TriMaybe, nil
				}
				return TriYes, nil
			},
		},
		{
			// tei.text.same-as decides "the text holds exactly the other text".
			// Both inputs are texts, and a text is read as a text: the reader
			// reports what each attribute holds, and this implementation
			// compares the two. A text is never read as a number, so the text
			// "7" and the number 7 are not the same value and are never
			// compared.
			//
			// Two spellings of one text are one text, because the reader
			// reports the text and not its spelling. The empty text is a value
			// of length zero, so a record that holds it and a record that holds
			// no text are different states and only the first is asked about
			// here (decision section 8.3).
			ID:    "tei.text.same-as",
			Input: semantic.OperatorInputText,
			// A text that holds nothing is read as `empty`, the text of length
			// zero, only when the declaration (or the rule) states
			// `absent as empty`. Any other name is refused, so an absence keeps
			// its own reason (decision section 8.7).
			AbsentValue: absentEmptyText,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value, ok := values["value"]
				if !ok {
					return false, fmt.Errorf("same-as reads an input named \"value\"; the rule supplied no value input")
				}
				other, ok := values["other"]
				if !ok {
					return false, fmt.Errorf("same-as reads an input named \"other\"; the rule supplied no other input")
				}
				if value.Text == nil || other.Text == nil {
					return false, fmt.Errorf("same-as reads two texts; one of its inputs was not read as a text")
				}
				return *value.Text == *other.Text, nil
			},
		},
		{
			// tei.truth.is-true decides "the truth holds". A truth is read as a
			// truth: the reader reports whether the attribute holds true, and
			// this implementation answers that. A truth is never read as the
			// number 1, which would answer a different question.
			ID:    "tei.truth.is-true",
			Input: semantic.OperatorInputTruth,
			// A truth that holds nothing is read as `false`, the truth that
			// does not hold, only when the declaration (or the rule) states
			// `absent as false`. Any other name is refused, so an absence keeps
			// its own reason (decision section 8.7).
			AbsentValue: absentFalseTruth,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				value, ok := values["value"]
				if !ok {
					return false, fmt.Errorf("is-true reads an input named \"value\"; the rule supplied no value input")
				}
				if value.Truth == nil {
					return false, fmt.Errorf("is-true reads a truth; its input was not read as a truth")
				}
				return *value.Truth, nil
			},
		},
		{
			ID:    "tei.any.different-from",
			Input: semantic.OperatorInputAny,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				same, err := anySameAs(values)
				return err == nil && !same, err
			},
		},
		{
			ID:        "tei.any.every-different-from",
			Input:     semantic.OperatorInputAny,
			ValueRows: everyAnyDifferent,
		},
		{
			// tei.any.some-same-as decides "some row's value is exactly the
			// other value". It is the existential dual of
			// every-different-from (∀x. x != other): the dual is
			// ∃x. x = other.
			//
			// It is NOT "some row's value differs" — that is
			// tei.any.some-different-from, the dual of every-same-as. The
			// two answer different questions (decision section 17.7).
			ID:        "tei.any.some-same-as",
			Input:     semantic.OperatorInputAny,
			ValueRows: someAnySame,
		},
		{
			// tei.any.some-different-from decides "some row's value differs
			// from the other value". It is the existential dual of
			// every-same-as (∀x. x = other): the dual is ∃x. x != other.
			ID:        "tei.any.some-different-from",
			Input:     semantic.OperatorInputAny,
			ValueRows: someAnyDifferent,
		},
		{
			// tei.any.same-as decides "the value holds exactly the other
			// value", for inputs declared `any`. A value of an `any` input
			// keeps the type it was read as, so the comparison reads the kind
			// from there: a number and a text that spell the same characters
			// are different values and are never the same.
			ID:    "tei.any.same-as",
			Input: semantic.OperatorInputAny,
			Values: func(values map[string]semantic.OperatorValue) (bool, error) {
				return anySameAs(values)
			},
		},
		{
			ID:    "tei.presence.is-absent",
			Input: semantic.OperatorInputPresence,
			Presence: func(present map[string]bool) (bool, error) {
				value, ok := present["value"]
				if !ok {
					return false, fmt.Errorf("is-absent requires an input named value")
				}
				return !value, nil
			},
		},
		{
			ID:    "tei.presence.every-absent",
			Input: semantic.OperatorInputPresence,
			PresenceRows: func(rows map[string][]PresenceReading) (Tri, error) {
				column, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-absent requires an input named value")
				}
				// All the rows are read before an answer is given, so a reader
				// that contradicts itself is reported whatever order it appears
				// in, and a known counterexample does not hide it (decision
				// section 8.1). The one fold combines the answers.
				answers := make([]Tri, 0, len(column))
				for _, row := range column {
					switch row.State {
					case ValuePresent:
						answers = append(answers, TriNo)
					case ValueNotFetched:
						answers = append(answers, TriMaybe)
					case ValueNull:
						answers = append(answers, TriYes)
					default:
						return TriMaybe, fmt.Errorf("every-absent received unknown presence state %q", row.State)
					}
				}
				return TriFold(TriYes, TriAnd, answers), nil
			},
		},
		{
			// tei.presence.is-present decides "the attribute holds a value".
			// It is the shipped implementation of a presence input: the reader
			// states whether the record holds a value, and this answers that
			// question. A record that holds no value is an answer (it does not
			// hold one), so the rule is refuted there rather than left
			// undecided; only a value nobody read leaves the rule undecided,
			// and the evaluator settles that before an implementation is asked.
			ID:    "tei.presence.is-present",
			Input: semantic.OperatorInputPresence,
			Presence: func(present map[string]bool) (bool, error) {
				value, ok := present["value"]
				if !ok {
					return false, fmt.Errorf("is-present reads an input named \"value\"; the rule supplied no value input")
				}
				return value, nil
			},
		},
		{
			// tei.presence.every-present decides "every row of the relation
			// holds a value". It is the row form of is-present: the same
			// question, asked of a column instead of one record (section 15.1).
			//
			// A row that holds no value is a counterexample, so it answers
			// TriNo; a row nobody read leaves the answer unknown unless a
			// counterexample was already seen, which is what TriMaybe says and
			// what the evaluator composes with Coverage and the operator's
			// `refutes on some rows` statement.
			ID:    "tei.presence.every-present",
			Input: semantic.OperatorInputPresence,
			PresenceRows: func(rows map[string][]PresenceReading) (Tri, error) {
				column, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("every-present reads an input named \"value\"; the rule supplied no value input")
				}
				answers := make([]Tri, 0, len(column))
				for _, row := range column {
					switch row.State {
					case ValueNull:
						answers = append(answers, TriNo)
					case ValueNotFetched:
						answers = append(answers, TriMaybe)
					case ValuePresent:
						answers = append(answers, TriYes)
					default:
						return TriMaybe, fmt.Errorf("every-present reads whether a row holds a value; the reader reported the unknown state %q", row.State)
					}
				}
				return TriFold(TriYes, TriAnd, answers), nil
			},
		},
		{
			// tei.presence.some-present decides "some row of the relation holds
			// a value". It is the existential dual of every-present: one row
			// that holds a value is a witness and settles the rule, and a row
			// nobody read leaves the answer unknown unless a witness was
			// already seen (decision section 16, and the duality
			// ∃x.P ≡ ¬∀x.¬P read on the three-valued answers).
			//
			// The fold is the disjunction: TriYes as soon as one row holds a
			// value, TriNo only when every row was read and none holds one.
			// The empty relation refutes "some row holds", which is why the
			// identity is TriNo and why this operator's empty-relation answer
			// is the opposite of every-present's.
			ID:    "tei.presence.some-present",
			Input: semantic.OperatorInputPresence,
			PresenceRows: func(rows map[string][]PresenceReading) (Tri, error) {
				column, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-present reads an input named \"value\"; the rule supplied no value input")
				}
				answers := make([]Tri, 0, len(column))
				for _, row := range column {
					switch row.State {
					case ValuePresent:
						answers = append(answers, TriYes)
					case ValueNotFetched:
						answers = append(answers, TriMaybe)
					case ValueNull:
						answers = append(answers, TriNo)
					default:
						return TriMaybe, fmt.Errorf("some-present reads whether a row holds a value; the reader reported the unknown state %q", row.State)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
		},
		{
			// tei.presence.some-absent decides "some row of the relation holds
			// no value". It is the existential dual of every-absent: one row
			// that holds none is a witness and settles the rule, and a row
			// nobody read leaves the answer unknown unless a witness was
			// already seen (decision section 17, the duality
			// ∃x.P ≡ ¬∀x.¬P read on the three-valued answers).
			//
			// The fold is the disjunction over "this row holds no value": a
			// row that holds a value is a counterexample to it (TriNo), and a
			// row that holds none is a witness (TriYes). The empty relation
			// refutes "some row holds no value", which is why the identity is
			// TriNo and why this answer is the opposite of every-absent's.
			ID:    "tei.presence.some-absent",
			Input: semantic.OperatorInputPresence,
			PresenceRows: func(rows map[string][]PresenceReading) (Tri, error) {
				column, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-absent reads an input named \"value\"; the rule supplied no value input")
				}
				answers := make([]Tri, 0, len(column))
				for _, row := range column {
					switch row.State {
					case ValueNull:
						answers = append(answers, TriYes)
					case ValueNotFetched:
						answers = append(answers, TriMaybe)
					case ValuePresent:
						answers = append(answers, TriNo)
					default:
						return TriMaybe, fmt.Errorf("some-absent reads whether a row holds a value; the reader reported the unknown state %q", row.State)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
		},
		{
			// tei.truth.some-is-true decides "some row's truth holds". It is the
			// existential dual of every-is-false, which states ∀x. x = false:
			// the dual is ∃x. ¬(x = false), that is ∃x. x = true.
			//
			// It is NOT "some row's truth does not hold" (that would be
			// ∃x. x = false, which is tei.truth.some-is-false). Reading the
			// name as the negation of every-is-true would answer the other
			// question (decision section 17.7).
			//
			// A row that holds true is the witness and answers TriYes; a row
			// that holds false is a counterexample and answers TriNo. A row
			// that holds no value or was not read answers TriMaybe, so the
			// row's own reason is reported unless a witness was seen. The fold
			// is the disjunction, and the empty relation refutes "some row is
			// true".
			ID:    "tei.truth.some-is-true",
			Input: semantic.OperatorInputTruth,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-is-true reads an input named \"value\"; the rule supplied no value input")
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputTruth {
						return TriMaybe, fmt.Errorf("some-is-true reads row %d as present without a truth", index)
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					value := values[index]
					switch {
					case value.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case *value.Value.Truth:
						answers = append(answers, TriYes)
					default:
						answers = append(answers, TriNo)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
		},
		{
			// tei.truth.some-is-false decides "some row's truth does not
			// hold". It is the existential dual of every-is-true, which states
			// ∀x. x = true: the dual is ∃x. ¬(x = true), that is
			// ∃x. x = false.
			//
			// It is NOT "some row's truth holds" (that is
			// tei.truth.some-is-true), and it is not the negation of
			// every-is-false either. The name says which question it answers.
			//
			// A row that holds false is the witness and answers TriYes; a row
			// that holds true is a counterexample and answers TriNo. A row
			// that holds no value or was not read answers TriMaybe. The empty
			// relation refutes "some row is false".
			ID:    "tei.truth.some-is-false",
			Input: semantic.OperatorInputTruth,
			ValueRows: func(rows map[string][]RowValueReading) (Tri, error) {
				values, ok := rows["value"]
				if !ok {
					return TriMaybe, fmt.Errorf("some-is-false reads an input named \"value\"; the rule supplied no value input")
				}
				for index := range values {
					if values[index].State == ValuePresent && values[index].Value.Kind() != semantic.OperatorInputTruth {
						return TriMaybe, fmt.Errorf("some-is-false reads row %d as present without a truth", index)
					}
				}
				answers := make([]Tri, 0, len(values))
				for index := range values {
					value := values[index]
					switch {
					case value.State != ValuePresent:
						answers = append(answers, TriMaybe)
					case *value.Value.Truth:
						answers = append(answers, TriNo)
					default:
						answers = append(answers, TriYes)
					}
				}
				return TriFold(TriNo, TriOr, answers), nil
			},
		},
	}
}

// implementations. Every selection must name exactly one available
// implementation, and one operator may be selected only once. Nothing is
// chosen by position, and an implementation nobody selected is not returned.
//
// called, when not nil, receives one entry each time a returned implementation
// is asked to decide. It observes the call; it cannot change the result.
func ResolveImplementations(selected []ImplementationSelection, available []NamedImplementation, called func(ImplementationCall)) ([]OperatorImplementation, error) {
	seen := map[core.CanonicalID]bool{}
	out := make([]OperatorImplementation, 0, len(selected))
	for _, selection := range selected {
		if selection.Operator == "" || selection.Implementation == "" {
			return nil, fmt.Errorf("TEI_OPERATOR_IMPLEMENTATION_INVALID: a selection needs an operator and an implementation")
		}
		if seen[selection.Operator] {
			return nil, fmt.Errorf("TEI_OPERATOR_IMPLEMENTATION_AMBIGUOUS: operator %s has more than one selected implementation", selection.Operator)
		}
		seen[selection.Operator] = true

		var matches []NamedImplementation
		for _, candidate := range available {
			if candidate.ID == selection.Implementation {
				matches = append(matches, candidate)
			}
		}
		switch {
		case len(matches) == 0:
			return nil, fmt.Errorf("TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE: operator %s selects implementation %q, which this tei does not carry (available: %s)",
				selection.Operator, selection.Implementation, availableImplementationNames(available))
		case len(matches) > 1:
			return nil, fmt.Errorf("TEI_OPERATOR_IMPLEMENTATION_AMBIGUOUS: implementation %q exists %d times; exactly one must be available",
				selection.Implementation, len(matches))
		}
		match := matches[0]
		implementation := OperatorImplementation{Operator: selection.Operator, Input: match.Input}
		if match.Number != nil {
			call := ImplementationCall{Operator: selection.Operator, Implementation: match.ID}
			decide := match.Number
			implementation.Number = func(value *big.Rat) (bool, error) {
				if called != nil {
					called(call)
				}
				return decide(value)
			}
		}
		if match.Numbers != nil {
			call := ImplementationCall{Operator: selection.Operator, Implementation: match.ID}
			decide := match.Numbers
			implementation.Numbers = func(values map[string]*big.Rat) (bool, error) {
				if called != nil {
					called(call)
				}
				return decide(values)
			}
		}
		if match.NumberRows != nil {
			call := ImplementationCall{Operator: selection.Operator, Implementation: match.ID}
			decide := match.NumberRows
			implementation.NumberRows = func(rows map[string][]NumberReading) (Tri, error) {
				if called != nil {
					called(call)
				}
				return decide(rows)
			}
		}
		if match.Presence != nil {
			// Presence asks whether a record holds a value, so its answer is
			// carried as the two states the reader states, not as a value of a
			// type. A field of OperatorValue would let an implementation answer
			// a question about a value from a record that holds none.
			call := ImplementationCall{Operator: selection.Operator, Implementation: match.ID}
			decide := match.Presence
			implementation.Presence = func(present map[string]bool) (bool, error) {
				if called != nil {
					called(call)
				}
				return decide(present)
			}
		}
		if match.PresenceRows != nil {
			// Whether every row of a relation holds a value is decided from
			// the row states the reader reports, not from one record's answer
			// (section 15.1). The implementation sees no Source.
			call := ImplementationCall{Operator: selection.Operator, Implementation: match.ID}
			decide := match.PresenceRows
			implementation.PresenceRows = func(rows map[string][]PresenceReading) (Tri, error) {
				if called != nil {
					called(call)
				}
				return decide(rows)
			}
		}
		if match.Values != nil {
			// A value of any type is decided by the one field that carries the
			// type it was read as (section 8.4). A day, a number and a text are
			// all decided by it, so there is no second field a rule could be
			// answered from.
			call := ImplementationCall{Operator: selection.Operator, Implementation: match.ID}
			decide := match.Values
			implementation.Values = func(values map[string]semantic.OperatorValue) (bool, error) {
				if called != nil {
					called(call)
				}
				return decide(values)
			}
		}
		if match.ValueRows != nil {
			// A row of any type is decided by the one field that carries the
			// type it was read as (section 8.4), exactly as a value of one
			// record is: a day, a number and a text are all decided by it, so
			// there is no second field a rule could be answered from.
			call := ImplementationCall{Operator: selection.Operator, Implementation: match.ID}
			decide := match.ValueRows
			implementation.ValueRows = func(rows map[string][]RowValueReading) (Tri, error) {
				if called != nil {
					called(call)
				}
				return decide(rows)
			}
		}
		// A shipped implementation may know how to read an absent value under
		// one named mapping; the rule names which mapping it wants, so the
		// reader is carried as it is.
		implementation.Absent = match.Absent
		// A typed absence is read the same way: the name the rule states is
		// answered by the implementation that declared it, as a value of the
		// input's type (decision section 8.7).
		implementation.AbsentValue = match.AbsentValue
		out = append(out, implementation)
	}
	return out, nil
}

func availableImplementationNames(available []NamedImplementation) string {
	seen := map[string]bool{}
	var names []string
	for _, candidate := range available {
		if !seen[candidate.ID] {
			seen[candidate.ID] = true
			names = append(names, candidate.ID)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// absentOpenDeadline reads the name `open` as the open deadline: no deadline was
// set. It answers the earliest day, so a rule "the day is not before its
// deadline" holds for every day when the deadline is open -- an open deadline
// constrains nothing. A name the day implementations do not state is refused,
// so an absence keeps its own reason instead of becoming a day nobody declared
// (decision section 8.7).
func absentOpenDeadline(mapping string) (*semantic.OperatorValue, bool) {
	if mapping != "open" {
		return nil, false
	}
	day, err := semantic.ParseCalendarDate("0001-01-01")
	if err != nil {
		return nil, false
	}
	return &semantic.OperatorValue{Date: &day}, true
}

// absentOpenCutoff reads the name `open` as "no cut-off was set" for an upper
// bound. The name means the same thing as it does for tei.day.not-before — the
// declaration imposes nothing — but the day it denotes has to be the far end
// for the direction being asked. absentOpenDeadline reads the earliest possible
// day, which leaves a lower bound empty; using it for an upper bound would make
// every day after it a counterexample, so an open cut-off would reject the
// reading it is meant to allow. The largest day this repository's calendar can
// carry is therefore the value, and no day a reader reports is after it.
func absentOpenCutoff(mapping string) (*semantic.OperatorValue, bool) {
	if mapping != "open" {
		return nil, false
	}
	day, err := semantic.ParseCalendarDate("9999-12-31")
	if err != nil {
		return nil, false
	}
	return &semantic.OperatorValue{Date: &day}, true
}

// absentEmptyText reads the name `empty` as the text of length zero, which is a
// value the text readers report and the text implementations compare (decision
// section 8.7). A name the text implementations do not state is refused, so an
// absence keeps its own reason.
func absentEmptyText(mapping string) (*semantic.OperatorValue, bool) {
	if mapping != "empty" {
		return nil, false
	}
	text := ""
	return &semantic.OperatorValue{Text: &text}, true
}

// absentFalseTruth reads the name `false` as the truth that does not hold
// (decision section 8.7). A name the truth implementations do not state is
// refused, so an absence keeps its own reason.
func absentFalseTruth(mapping string) (*semantic.OperatorValue, bool) {
	if mapping != "false" {
		return nil, false
	}
	truth := false
	return &semantic.OperatorValue{Truth: &truth}, true
}
