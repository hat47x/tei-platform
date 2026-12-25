package validationeval_test

import (
	"math/big"
	"reflect"
	"strings"
	"testing"

	"tei/internal/semantic"
	"tei/internal/semantic/validationeval"
)

func textValue(text string) *string { return &text }
func truthValue(truth bool) *bool   { return &truth }

func TestBuiltinImplementationsDecideByTheirDefinitions(t *testing.T) {
	// Expected values are the definitions written out for five numbers.
	singleInputWant := map[string]map[string]bool{
		"tei.number.non-negative": {"-3": false, "-1/100": false, "0": true, "1/100": true, "3": true},
		"tei.number.non-zero":     {"-3": true, "-1/100": true, "0": false, "1/100": true, "3": true},
	}
	// The row-scoped implementation compares two columns of the same rows.
	// The expected answers are read from its definition: every row at most
	// its own limit, one row above its own limit, a row whose value was not
	// read, and columns of different lengths (which are not the same rows).
	rowInputWant := map[string][]struct {
		name    string
		rows    map[string][]validationeval.NumberReading
		want    validationeval.Tri
		wantErr bool
	}{
		// tei.number.every-non-negative asks the same question of every row that
		// tei.number.non-negative asks of one record. Its expectations are the
		// rows and the answer the contract states for them.
		// tei.number.every-within asks the same question of every row that
		// tei.number.within asks of one record: low <= value <= high, read by
		// the three input names. Its expectations are the rows and the answer the
		// contract states for them.
		// The four existential duals of the remaining `number` universals.
		// Each expectation is the mirror of its universal partner's: the row
		// that refutes the universal rule witnesses the existential one, and
		// the empty relation answers the opposite way (decision section 18).
		"tei.number.some-zero": {
			{name: "one value is zero", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "0"),
			}, want: validationeval.TriYes},
			{name: "no value is zero", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "2"),
			}, want: validationeval.TriNo},
			{name: "a zero row and a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {
					{State: validationeval.ValueNotFetched},
					{State: validationeval.ValuePresent, Value: big.NewRat(0, 1)},
				},
			}, want: validationeval.TriYes},
			{name: "a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			{name: "a row that holds no value", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNull}},
			}, want: validationeval.TriMaybe},
			{name: "no rows", rows: map[string][]validationeval.NumberReading{"value": {}}, want: validationeval.TriNo},
		},
		"tei.number.some-below": {
			{name: "one value below its floor", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "-1"),
				"floor": presentRows("0", "0"),
			}, want: validationeval.TriYes},
			{name: "every value on or above its floor", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("0", "5"),
				"floor": presentRows("0", "5"),
			}, want: validationeval.TriNo},
			{name: "no rows", rows: map[string][]validationeval.NumberReading{
				"value": {}, "floor": {},
			}, want: validationeval.TriNo},
			{name: "a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {
					{State: validationeval.ValueNotFetched},
					{State: validationeval.ValuePresent, Value: big.NewRat(5, 1)},
				},
				"floor": presentRows("0", "0"),
			}, want: validationeval.TriMaybe},
		},
		"tei.number.some-above": {
			{name: "one value above its limit", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "11"),
				"limit": presentRows("10", "10"),
			}, want: validationeval.TriYes},
			{name: "every value on or below its limit", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("10", "5"),
				"limit": presentRows("10", "10"),
			}, want: validationeval.TriNo},
			{name: "no rows", rows: map[string][]validationeval.NumberReading{
				"value": {}, "limit": {},
			}, want: validationeval.TriNo},
		},
		"tei.number.some-outside": {
			{name: "one value below its low", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "-1"),
				"low":   presentRows("0", "0"),
				"high":  presentRows("10", "10"),
			}, want: validationeval.TriYes},
			{name: "one value above its high", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "11"),
				"low":   presentRows("0", "0"),
				"high":  presentRows("10", "10"),
			}, want: validationeval.TriYes},
			// A value on either bound is inside, so it is not a witness: the
			// bounds are the same inclusive ones every-within uses.
			{name: "every value on its bounds", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("0", "10"),
				"low":   presentRows("0", "0"),
				"high":  presentRows("10", "10"),
			}, want: validationeval.TriNo},
			{name: "no rows", rows: map[string][]validationeval.NumberReading{
				"value": {}, "low": {}, "high": {},
			}, want: validationeval.TriNo},
			// A low above its high is a wrong range specification, not a
			// witness, so it is reported as an error.
			{name: "a low above its high", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("5"),
				"low":   presentRows("10"),
				"high":  presentRows("0"),
			}, wantErr: true},
		},
		"tei.number.every-within": {
			{name: "every value within its range", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "5"),
				"low":   presentRows("0", "5"),
				"high":  presentRows("1", "10"),
			}, want: validationeval.TriYes},
			// A value equal to either bound is inside: the bounds are inclusive.
			{name: "a value on each bound", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("0", "10"),
				"low":   presentRows("0", "0"),
				"high":  presentRows("10", "10"),
			}, want: validationeval.TriYes},
			{name: "one value below its low", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "-1"),
				"low":   presentRows("0", "0"),
				"high":  presentRows("10", "10"),
			}, want: validationeval.TriNo},
			{name: "one value above its high", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "11"),
				"low":   presentRows("0", "0"),
				"high":  presentRows("10", "10"),
			}, want: validationeval.TriNo},
			// The comparison is row against row: a later, wider range does not
			// hide the earlier row that left its own range.
			{name: "a later range hides an earlier one", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("11", "5"),
				"low":   presentRows("0", "0"),
				"high":  presentRows("10", "100"),
			}, want: validationeval.TriNo},
			{name: "a row outside its range and a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {
					{State: validationeval.ValuePresent, Value: big.NewRat(11, 1)},
					{State: validationeval.ValueNotFetched},
				},
				"low":  presentRows("0", "0"),
				"high": presentRows("10", "10"),
			}, want: validationeval.TriNo},
			{name: "a row that holds no value", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNull}},
				"low":   presentRows("0"),
				"high":  presentRows("10"),
			}, want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNotFetched}},
				"low":   presentRows("0"),
				"high":  presentRows("10"),
			}, want: validationeval.TriMaybe},
			// A range whose low is above its high is a wrong specification, not
			// an out-of-range row, so it is reported rather than answered.
			{name: "a low above its high", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("5"),
				"low":   presentRows("10"),
				"high":  presentRows("0"),
			}, wantErr: true},
			{name: "columns of different lengths", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "2"),
				"low":   presentRows("0"),
				"high":  presentRows("10"),
			}, wantErr: true},
			{name: "no low input", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1"),
				"high":  presentRows("10"),
			}, wantErr: true},
			{name: "no high input", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1"),
				"low":   presentRows("0"),
			}, wantErr: true},
			{name: "no rows", rows: map[string][]validationeval.NumberReading{
				"value": {}, "low": {}, "high": {},
			}, want: validationeval.TriYes},
		},

		"tei.number.some-negative": {
			{name: "one negative value", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "-0.01"),
			}, want: validationeval.TriYes},
			{name: "every value not negative", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "0", "0.5"),
			}, want: validationeval.TriNo},
			// A witness that was seen is a witness however many rows around
			// it were not read, so the certainty is reported (section 8).
			{name: "a negative row and a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {
					{State: validationeval.ValuePresent, Value: big.NewRat(-1, 1)},
					{State: validationeval.ValueNotFetched},
				},
			}, want: validationeval.TriYes},
			// A row that holds no value is not negative, so it leaves the
			// answer open rather than refuting the rule with a value the
			// author never wrote.
			{name: "a row that holds no value", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNull}},
			}, want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			// The empty relation refutes "some row is negative": there is no
			// row that could be a witness. This is the opposite of
			// every-non-negative's empty answer.
			{name: "no rows", rows: map[string][]validationeval.NumberReading{
				"value": {},
			}, want: validationeval.TriNo},
		},

		"tei.number.every-non-negative": {
			{name: "every value not negative", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "0", "0.5"),
			}, want: validationeval.TriYes},
			{name: "one negative value", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "-0.01"),
			}, want: validationeval.TriNo},
			// A negative row among unread rows is still a counterexample that
			// was seen, so the certainty is reported (section 8).
			{name: "a negative row and a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {
					{State: validationeval.ValuePresent, Value: big.NewRat(1, 1)},
					{State: validationeval.ValuePresent, Value: big.NewRat(-1, 1)},
					{State: validationeval.ValueNotFetched},
				},
			}, want: validationeval.TriNo},
			// A row that holds no value is not zero, so it leaves the answer
			// open rather than passing as a value the author never wrote.
			{name: "a row that holds no value", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNull}},
			}, want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			// Section 8.1: an empty relation satisfies a rule no row refutes.
			{name: "no rows", rows: map[string][]validationeval.NumberReading{
				"value": {},
			}, want: validationeval.TriYes},
			{name: "no value input", rows: map[string][]validationeval.NumberReading{},
				wantErr: true},
		},
		// tei.number.every-non-zero asks the same question of every row that
		// tei.number.non-zero asks of one record. Its expectations are the rows
		// and the answer the contract states for them.
		"tei.number.every-non-zero": {
			{name: "every value not zero", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "-0.5", "2"),
			}, want: validationeval.TriYes},
			{name: "one zero value", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "0"),
			}, want: validationeval.TriNo},
			// Zero and one spelling of zero are the same value, so "0.0" is a
			// counterexample too.
			{name: "zero written with a fraction", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("0.0"),
			}, want: validationeval.TriNo},
			{name: "a zero row and a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {
					{State: validationeval.ValuePresent, Value: big.NewRat(0, 1)},
					{State: validationeval.ValueNotFetched},
				},
			}, want: validationeval.TriNo},
			// A row that holds no value is neither zero nor a value, so it
			// leaves the answer open rather than refuting it.
			{name: "a row that holds no value", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNull}},
			}, want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			{name: "no rows", rows: map[string][]validationeval.NumberReading{
				"value": {},
			}, want: validationeval.TriYes},
			{name: "no value input", rows: map[string][]validationeval.NumberReading{},
				wantErr: true},
		},
		"tei.number.every-at-most": {
			{name: "every value at most its limit", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "0.5", "0"),
				"limit": presentRows("1", "1", "1"),
			}, want: validationeval.TriYes},
			{name: "one value above its own limit", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "2"),
				"limit": presentRows("1", "1"),
			}, want: validationeval.TriNo},
			{name: "a later limit hides an earlier one", rows: map[string][]validationeval.NumberReading{
				// The per-row comparison is what makes this TriNo: comparing
				// value 2 against the first limit (1) would also say TriNo,
				// but comparing it against the last limit (100) would not.
				"value": presentRows("1", "2"),
				"limit": presentRows("5", "1"),
			}, want: validationeval.TriNo},
			{name: "a row with no value", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNull}},
				"limit": presentRows("1"),
			}, want: validationeval.TriMaybe},
			// A declaration may state `absent as zero`, and the rule may name
			// it. This implementation reads that mapping, so an absent value
			// is a value of zero rather than an invented one. Any mapping it
			// does not know leaves the row's own reason.
			{name: "zero is read under the mapping the rule names", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "0"),
				"limit": presentRows("1", "1"),
				// The rows are the same, so the answer is TriYes after the
				// absence would be replaced; the mapping itself is asserted
				// separately below.
			}, want: validationeval.TriYes},
			{name: "columns of different lengths", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "2"),
				"limit": presentRows("100"),
			}, wantErr: true},
			{name: "no value input", rows: map[string][]validationeval.NumberReading{
				"limit": presentRows("1"),
			}, wantErr: true},
			{name: "no limit input", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1"),
			}, wantErr: true},
		},
		// tei.number.every-at-least is the mirror of every-at-most: the same
		// row-against-row comparison with the inequality turned around. Equal
		// to its floor counts as satisfying the lower bound.
		"tei.number.every-at-least": {
			{name: "every value at least its floor", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "2", "3"),
				"floor": presentRows("1", "1", "1"),
			}, want: validationeval.TriYes},
			{name: "a value equal to its floor", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("5"),
				"floor": presentRows("5"),
			}, want: validationeval.TriYes},
			{name: "one value below its own floor", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("2", "1"),
				"floor": presentRows("1", "2"),
			}, want: validationeval.TriNo},
			{name: "a later floor hides an earlier one", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("3", "4"),
				"floor": presentRows("1", "10"),
			}, want: validationeval.TriNo},
			{name: "a row with no value", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNull}},
				"floor": presentRows("1"),
			}, want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: map[string][]validationeval.NumberReading{
				"value": {{State: validationeval.ValueNotFetched}},
				"floor": presentRows("1"),
			}, want: validationeval.TriMaybe},
			{name: "no rows", rows: map[string][]validationeval.NumberReading{
				"value": {},
				"floor": {},
			}, want: validationeval.TriYes},
			{name: "columns of different lengths", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1", "2"),
				"floor": presentRows("1"),
			}, wantErr: true},
			{name: "no value input", rows: map[string][]validationeval.NumberReading{
				"floor": presentRows("1"),
			}, wantErr: true},
			{name: "no floor input", rows: map[string][]validationeval.NumberReading{
				"value": presentRows("1"),
			}, wantErr: true},
		},
	}
	multiInputWant := map[string][]struct {
		name    string
		values  map[string]*big.Rat
		want    bool
		wantErr bool
	}{
		// tei.number.at-most asks of one record the question tei.number.every-at-most
		// asks of every row: is the value at most its limit? Its expectations are
		// the two values and the answer the contract states for them.
		"tei.number.at-most": {
			{name: "value below its limit", values: map[string]*big.Rat{"value": big.NewRat(1, 1), "limit": big.NewRat(10, 1)}, want: true},
			{name: "value on its limit", values: map[string]*big.Rat{"value": big.NewRat(10, 1), "limit": big.NewRat(10, 1)}, want: true},
			{name: "value above its limit", values: map[string]*big.Rat{"value": big.NewRat(11, 1), "limit": big.NewRat(10, 1)}, want: false},
			{name: "a negative limit", values: map[string]*big.Rat{"value": big.NewRat(-2, 1), "limit": big.NewRat(-1, 1)}, want: true},
			{name: "no value input", values: map[string]*big.Rat{"limit": big.NewRat(10, 1)}, wantErr: true},
			{name: "no limit input", values: map[string]*big.Rat{"value": big.NewRat(1, 1)}, wantErr: true},
		},

		// tei.number.at-least asks the mirror question: is the value at least
		// its floor? Equality satisfies it, so value == floor is true. Its
		// expectations come from the contract's own words, not from the run.
		"tei.number.at-least": {
			{name: "value above its floor", values: map[string]*big.Rat{"value": big.NewRat(11, 1), "floor": big.NewRat(10, 1)}, want: true},
			{name: "value on its floor", values: map[string]*big.Rat{"value": big.NewRat(10, 1), "floor": big.NewRat(10, 1)}, want: true},
			{name: "value below its floor", values: map[string]*big.Rat{"value": big.NewRat(1, 1), "floor": big.NewRat(10, 1)}, want: false},
			{name: "a negative floor", values: map[string]*big.Rat{"value": big.NewRat(-1, 1), "floor": big.NewRat(-2, 1)}, want: true},
			{name: "a negative value below a negative floor", values: map[string]*big.Rat{"value": big.NewRat(-3, 1), "floor": big.NewRat(-2, 1)}, want: false},
			{name: "no value input", values: map[string]*big.Rat{"floor": big.NewRat(10, 1)}, wantErr: true},
			{name: "no floor input", values: map[string]*big.Rat{"value": big.NewRat(1, 1)}, wantErr: true},
		},

		"tei.number.within": {
			{name: "in-range", values: map[string]*big.Rat{"value": big.NewRat(0, 1), "low": big.NewRat(0, 1), "high": big.NewRat(100, 1)}, want: true},
			{name: "at-low", values: map[string]*big.Rat{"value": big.NewRat(0, 1), "low": big.NewRat(0, 1), "high": big.NewRat(100, 1)}, want: true},
			{name: "at-high", values: map[string]*big.Rat{"value": big.NewRat(100, 1), "low": big.NewRat(0, 1), "high": big.NewRat(100, 1)}, want: true},
			{name: "below-low", values: map[string]*big.Rat{"value": big.NewRat(-1, 1), "low": big.NewRat(0, 1), "high": big.NewRat(100, 1)}, want: false},
			{name: "above-high", values: map[string]*big.Rat{"value": big.NewRat(101, 1), "low": big.NewRat(0, 1), "high": big.NewRat(100, 1)}, want: false},
			// low > high is a wrong range specification: it is reported, never
			// answered as not-satisfied, and the bounds are not swapped.
			{name: "low-greater-than-high", values: map[string]*big.Rat{"value": big.NewRat(50, 1), "low": big.NewRat(100, 1), "high": big.NewRat(0, 1)}, wantErr: true},
		},
	}
	// tei.day.not-before decides days through the one value shape section 8.4
	// fixes, so its expectations are the values as the reader hands them over
	// and the answer the contract states. A day is a day, so the values carry
	// the type they were read as.
	typedInputWant := map[string][]struct {
		name    string
		values  map[string]semantic.OperatorValue
		want    bool
		wantErr bool
	}{
		"tei.day.not-before": {
			{name: "the day is the deadline", values: dayValues("2026-04-01", "2026-04-01"), want: true},
			{name: "after the deadline", values: dayValues("2026-04-02", "2026-04-01"), want: true},
			{name: "before the deadline", values: dayValues("2026-03-31", "2026-04-01"), want: false},
			{name: "no value input", values: dayValues("", "2026-04-01"), wantErr: true},
			{name: "no deadline input", values: dayValues("2026-04-01", ""), wantErr: true},
		},
		// tei.day.not-after is the upper bound of the same comparison: the day
		// is at or before the cut-off. Its expectations are the two days and
		// the answer the contract states for them, written from the meaning
		// rather than from the other direction's answers.
		"tei.day.not-after": {
			{name: "the day is the cutoff", values: cutoffValues("2026-04-01", "2026-04-01"), want: true},
			{name: "before the cutoff", values: cutoffValues("2026-03-31", "2026-04-01"), want: true},
			{name: "after the cutoff", values: cutoffValues("2026-04-02", "2026-04-01"), want: false},
			// The two directions disagree on the same pair of days, which is
			// what makes them two questions rather than one written backwards.
			{name: "one day past the cutoff by a month", values: cutoffValues("2026-05-01", "2026-04-01"), want: false},
			{name: "no value input", values: cutoffValues("", "2026-04-01"), wantErr: true},
			{name: "no cutoff input", values: cutoffValues("2026-04-01", ""), wantErr: true},
		},
		"tei.day.before": {
			{name: "before the cutoff", values: cutoffValues("2026-03-31", "2026-04-01"), want: true},
			{name: "equal to the cutoff", values: cutoffValues("2026-04-01", "2026-04-01"), want: false},
			{name: "after the cutoff", values: cutoffValues("2026-04-02", "2026-04-01"), want: false},
			{name: "leap day before March", values: cutoffValues("2028-02-29", "2028-03-01"), want: true},
			{name: "no value input", values: cutoffValues("", "2026-04-01"), wantErr: true},
			{name: "no cutoff input", values: cutoffValues("2026-04-01", ""), wantErr: true},
			{name: "text is not a day", values: map[string]semantic.OperatorValue{"value": {Text: textValue("2026-04-01")}, "cutoff": {Text: textValue("2026-04-02")}}, wantErr: true},
		},
		"tei.text.blank": {
			{name: "empty text", values: map[string]semantic.OperatorValue{"value": {Text: textValue("")}}, want: true},
			{name: "fixed-length padding", values: map[string]semantic.OperatorValue{"value": {Text: textValue("       ")}}, want: true},
			{name: "a value", values: map[string]semantic.OperatorValue{"value": {Text: textValue("P000001")}}},
			{name: "a padded value", values: map[string]semantic.OperatorValue{"value": {Text: textValue(" P1    ")}}},
			{name: "tab", values: map[string]semantic.OperatorValue{"value": {Text: textValue("\t")}}},
			{name: "newline", values: map[string]semantic.OperatorValue{"value": {Text: textValue("\n")}}},
			{name: "carriage return", values: map[string]semantic.OperatorValue{"value": {Text: textValue("\r")}}},
			{name: "no-break space", values: map[string]semantic.OperatorValue{"value": {Text: textValue("\u00a0")}}},
			{name: "full-width space", values: map[string]semantic.OperatorValue{"value": {Text: textValue("\u3000")}}},
			{name: "no text", values: map[string]semantic.OperatorValue{}, wantErr: true},
		},
		"tei.text.non-empty": {
			{name: "empty text", values: map[string]semantic.OperatorValue{"value": {Text: textValue("")}}},
			{name: "space is a character", values: map[string]semantic.OperatorValue{"value": {Text: textValue(" ")}}, want: true},
		},
		"tei.text.at-most-length": {
			{name: "empty text at zero", values: map[string]semantic.OperatorValue{
				"value": {Text: textValue("")}, "limit": {Number: new(big.Rat)},
			}, want: true},
			{name: "exactly the limit", values: map[string]semantic.OperatorValue{
				"value": {Text: textValue("A-100")}, "limit": {Number: big.NewRat(5, 1)},
			}, want: true},
			{name: "one character over", values: map[string]semantic.OperatorValue{
				"value": {Text: textValue("A-100")}, "limit": {Number: big.NewRat(4, 1)},
			}, want: false},
			{name: "three code points at the limit", values: map[string]semantic.OperatorValue{
				"value": {Text: textValue("あいう")}, "limit": {Number: big.NewRat(3, 1)},
			}, want: true},
			{name: "four code points over the limit", values: map[string]semantic.OperatorValue{
				"value": {Text: textValue("あいうえ")}, "limit": {Number: big.NewRat(3, 1)},
			}, want: false},
			{name: "two emoji at the limit", values: map[string]semantic.OperatorValue{
				"value": {Text: textValue("😀😀")}, "limit": {Number: big.NewRat(2, 1)},
			}, want: true},
			{name: "a fractional limit", values: map[string]semantic.OperatorValue{
				"value": {Text: textValue("A-100")}, "limit": {Number: big.NewRat(5, 2)},
			}, wantErr: true},
			{name: "no value input", values: map[string]semantic.OperatorValue{
				"limit": {Number: new(big.Rat)},
			}, wantErr: true},
			{name: "no limit input", values: map[string]semantic.OperatorValue{
				"value": {Text: textValue("")},
			}, wantErr: true},
		},
		"tei.text.same-as": {
			{name: "the same text", values: map[string]semantic.OperatorValue{"value": {Text: textValue("A-100")}, "other": {Text: textValue("A-100")}}, want: true},
			{name: "a different text", values: map[string]semantic.OperatorValue{"value": {Text: textValue("A-100")}, "other": {Text: textValue("B-200")}}, want: false},
			// The empty text is a value of length zero, so two of them are the
			// same text.
			{name: "the empty text", values: map[string]semantic.OperatorValue{"value": {Text: textValue("")}, "other": {Text: textValue("")}}, want: true},
			{name: "a text against an empty one", values: map[string]semantic.OperatorValue{"value": {Text: textValue("A-100")}, "other": {Text: textValue("")}}, want: false},
			{name: "no value input", values: map[string]semantic.OperatorValue{"other": {Text: textValue("A-100")}}, wantErr: true},
			{name: "no other input", values: map[string]semantic.OperatorValue{"value": {Text: textValue("A-100")}}, wantErr: true},
			// A value that was not read as a text is not one, and this
			// implementation says so rather than reading it as the nearest text.
			{name: "a value read as a number", values: map[string]semantic.OperatorValue{"value": {Number: big.NewRat(7, 1)}, "other": {Text: textValue("7")}}, wantErr: true},
		},
		"tei.any.different-from": {
			{name: "number and string", values: anyPair(anyValueOf(big.NewRat(100, 1)), anyValueOf("100")), want: true},
			{name: "equal numbers", values: anyPair(anyValueOf(big.NewRat(100, 1)), anyValueOf(big.NewRat(1000, 10)))},
			{name: "missing input", wantErr: true},
		},
		"tei.any.same-as": {
			{name: "the same number", values: anyPair(anyValueOf(big.NewRat(100, 1)), anyValueOf(big.NewRat(100, 1))), want: true},
			{name: "a different number", values: anyPair(anyValueOf(big.NewRat(100, 1)), anyValueOf(big.NewRat(200, 1))), want: false},
			{name: "the same text", values: anyPair(anyValueOf("100"), anyValueOf("100")), want: true},
			{name: "a different text", values: anyPair(anyValueOf("100"), anyValueOf("200")), want: false},
			{name: "the same truth", values: anyPair(anyValueOf(true), anyValueOf(true)), want: true},
			{name: "a different truth", values: anyPair(anyValueOf(true), anyValueOf(false)), want: false},
			// A number and a text that spell the same characters are two values,
			// which is the distinction section 8.3 makes in an example table and
			// section 8.4 carries into the value an implementation receives.
			{name: "a number against the text of the same characters", values: anyPair(anyValueOf(big.NewRat(100, 1)), anyValueOf("100")), want: false},
			{name: "no value input", values: map[string]semantic.OperatorValue{"other": anyValueOf("A-100")}, wantErr: true},
			{name: "no other input", values: map[string]semantic.OperatorValue{"value": anyValueOf("A-100")}, wantErr: true},
			// A value that was not read as a value of any type is not one, and
			// this implementation says so rather than comparing it as the
			// nearest type.
			{name: "a value read as a number", values: map[string]semantic.OperatorValue{"value": {Number: big.NewRat(7, 1)}, "other": anyValueOf("7")}, wantErr: true},
		},
		"tei.truth.is-false": {
			{name: "false", values: map[string]semantic.OperatorValue{"value": {Truth: truthValue(false)}}, want: true},
			{name: "true", values: map[string]semantic.OperatorValue{"value": {Truth: truthValue(true)}}},
			{name: "missing value", wantErr: true},
		},
		"tei.truth.is-true": {
			{name: "true", values: map[string]semantic.OperatorValue{"value": {Truth: truthValue(true)}}, want: true},
			{name: "false", values: map[string]semantic.OperatorValue{"value": {Truth: truthValue(false)}}, want: false},
			{name: "no value input", values: map[string]semantic.OperatorValue{}, wantErr: true},
			// A value read as a number is not a truth, and this implementation
			// says so rather than reading 1 as true.
			{name: "a value read as a number", values: map[string]semantic.OperatorValue{"value": {Number: big.NewRat(1, 1)}}, wantErr: true},
		},
	}
	// tei.presence.is-present answers whether a record holds a value. The
	// expectations are read from that definition: a record that holds a value
	// satisfies "the value is present", and a record that holds none refutes
	// it. An input the rule did not supply cannot be answered, so it is an
	// error rather than a "no value".
	presentInputWant := map[string][]struct {
		name    string
		present map[string]bool
		want    bool
		wantErr bool
	}{
		"tei.presence.is-absent": {
			{name: "no stored value", present: map[string]bool{"value": false}, want: true},
			{name: "a stored value", present: map[string]bool{"value": true}, want: false},
			{name: "no value input", wantErr: true},
		},
		"tei.presence.is-present": {
			{name: "the record holds a value", present: map[string]bool{"value": true}, want: true},
			{name: "the record holds no value", present: map[string]bool{"value": false}, want: false},
			{name: "no value input", present: map[string]bool{}, wantErr: true},
		},
	}
	// tei.presence.every-present decides, over the rows of a relation, whether
	// every row holds a value. Its expectations are the row states a reader
	// reports: a row that holds a value, a row that holds none, and a row
	// nobody read.
	presentRowInputWant := map[string][]struct {
		name string
		rows map[string][]validationeval.PresenceReading
		want validationeval.Tri
	}{
		"tei.presence.every-absent": {
			{name: "no rows", rows: map[string][]validationeval.PresenceReading{"value": nil}, want: validationeval.TriYes},
			{name: "only NULL", rows: map[string][]validationeval.PresenceReading{"value": {{State: validationeval.ValueNull}}}, want: validationeval.TriYes},
			{name: "unread is not absence", rows: map[string][]validationeval.PresenceReading{"value": {{State: validationeval.ValueNull}, {State: validationeval.ValueNotFetched}}}, want: validationeval.TriMaybe},
			{name: "known counterexample", rows: map[string][]validationeval.PresenceReading{"value": {{State: validationeval.ValueNotFetched}, {State: validationeval.ValuePresent}}}, want: validationeval.TriNo},
		},
		"tei.presence.every-present": {
			{name: "every row holds a value", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValuePresent}, {State: validationeval.ValuePresent}},
			}, want: validationeval.TriYes},
			{name: "one row holds no value", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValuePresent}, {State: validationeval.ValueNull}},
			}, want: validationeval.TriNo},
			{name: "a row nobody read", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValuePresent}, {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			// A counterexample that was seen is a counterexample however many
			// rows around it were not read: section 8's rule about a witnessed
			// refutation is the operator's own statement, and this implementation
			// reports the certain answer it found.
			{name: "a row that holds no value and a row nobody read", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValueNull}, {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriNo},
			// Section 8.1: the empty relation is one example, and every row
			// holding a value is true of no rows.
			{name: "no rows", rows: map[string][]validationeval.PresenceReading{
				"value": {},
			}, want: validationeval.TriYes},
		},
		// tei.presence.some-present is the existential dual: one row that
		// holds a value is a witness and answers TriYes, and only reading
		// every row without a witness answers TriNo. The expectations are the
		// mirror of every-present's, and the empty relation answers the
		// opposite, because "some row holds" is refuted by no rows.
		"tei.presence.some-present": {
			{name: "one row holds a value", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValueNull}, {State: validationeval.ValuePresent}},
			}, want: validationeval.TriYes},
			{name: "no row holds a value", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValueNull}, {State: validationeval.ValueNull}},
			}, want: validationeval.TriNo},
			{name: "a row nobody read", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValueNull}, {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			// A witness that was seen is a witness however many rows around it
			// were not read, for the same reason a refutation is.
			{name: "a row that holds a value and a row nobody read", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValueNotFetched}, {State: validationeval.ValuePresent}},
			}, want: validationeval.TriYes},
			// The empty relation refutes "some row holds": there is no row
			// that could be a witness.
			{name: "no rows", rows: map[string][]validationeval.PresenceReading{
				"value": {},
			}, want: validationeval.TriNo},
		},
		// tei.presence.some-absent is the existential dual of every-absent:
		// one row that holds no value is a witness and answers TriYes, and
		// only reading every row without a witness answers TriNo. The
		// expectations are the mirror of every-absent's, and the empty
		// relation answers the opposite, because "some row holds no value"
		// is refuted by no rows.
		"tei.presence.some-absent": {
			{name: "one row holds no value", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValuePresent}, {State: validationeval.ValueNull}},
			}, want: validationeval.TriYes},
			{name: "every row holds a value", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValuePresent}, {State: validationeval.ValuePresent}},
			}, want: validationeval.TriNo},
			{name: "a row nobody read", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValuePresent}, {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			// A witness that was seen is a witness however many rows around it
			// were not read, for the same reason a refutation is.
			{name: "a row that holds no value and a row nobody read", rows: map[string][]validationeval.PresenceReading{
				"value": {{State: validationeval.ValueNotFetched}, {State: validationeval.ValueNull}},
			}, want: validationeval.TriYes},
			// The empty relation refutes "some row holds no value": there is
			// no row that could be a witness.
			{name: "no rows", rows: map[string][]validationeval.PresenceReading{
				"value": {},
			}, want: validationeval.TriNo},
		},
	}
	// tei.day.every-not-before decides days through the one value shape section
	// 8.4 fixes, over the rows of a relation. Its expectations are the rows as
	// the reader hands them over, each value carrying the type it was read as,
	// and the answer the contract states for them.
	typedRowInputWant := map[string][]struct {
		name    string
		rows    map[string][]validationeval.RowValueReading
		want    validationeval.Tri
		wantErr bool
	}{
		"tei.day.every-not-before": {
			{name: "every day not before its deadline", rows: dayColumns(
				[2]string{"2026-04-01", "2026-04-01"}, [2]string{"2026-04-02", "2026-04-01"},
			), want: validationeval.TriYes},
			{name: "one day before its own deadline", rows: dayColumns(
				[2]string{"2026-04-01", "2026-04-05"}, [2]string{"2026-03-31", "2026-04-01"},
			), want: validationeval.TriNo},
			{name: "a later deadline hides an earlier one", rows: dayColumns(
				// The per-row comparison is what makes this TriNo: comparing the
				// second day against the first deadline would also say TriNo, but
				// comparing it against the last one would not.
				[2]string{"2026-04-01", "2026-05-01"}, [2]string{"2026-03-31", "2026-04-01"},
			), want: validationeval.TriNo},
			{name: "a row that holds no value", rows: dayColumns(
				[2]string{semantic.RowCellNoValue, "2026-04-01"}, [2]string{"2026-04-02", "2026-04-01"},
			), want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: dayColumns(
				[2]string{semantic.RowCellNotFetched, "2026-04-01"}, [2]string{"2026-04-02", "2026-04-01"},
			), want: validationeval.TriMaybe},
			// Section 8.1: the empty relation is one example. No row is before
			// its deadline, so the answer is the operator's own.
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": {}, "deadline": {},
			}, want: validationeval.TriYes},
			{name: "columns of different lengths", rows: map[string][]validationeval.RowValueReading{
				"value":    {dayCell("2026-04-01"), dayCell("2026-04-02")},
				"deadline": {dayCell("2026-04-01")},
			}, wantErr: true},
			{name: "no value input", rows: map[string][]validationeval.RowValueReading{
				"deadline": {dayCell("2026-04-01")},
			}, wantErr: true},
			{name: "no deadline input", rows: map[string][]validationeval.RowValueReading{
				"value": {dayCell("2026-04-01")},
			}, wantErr: true},
			{name: "a day nobody read is not a day", rows: map[string][]validationeval.RowValueReading{
				"value":    {{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Number: big.NewRat(20260401, 1)}}},
				"deadline": {dayCell("2026-04-01")},
			}, wantErr: true},
		},
		// tei.day.every-not-after decides, over the rows of a relation, that
		// each day is at or before its own cut-off. The expectations are the
		// rows as the reader hands them over and the answer the contract
		// states; they are written from the meaning of the comparison, not
		// carried over from the opposite direction.
		// The existential duals of the two `day` universals. Each expectation
		// is the mirror of its universal partner's: what refutes the universal
		// rule witnesses the existential one, and the empty relation answers
		// the opposite way (decision section 18).
		"tei.day.some-before": {
			{name: "one day before its own deadline", rows: deadlineColumns(
				[2]string{"2026-03-31", "2026-04-01"}, [2]string{"2026-04-01", "2026-04-01"},
			), want: validationeval.TriYes},
			{name: "every day on or after its deadline", rows: deadlineColumns(
				[2]string{"2026-04-01", "2026-04-01"}, [2]string{"2026-04-02", "2026-04-01"},
			), want: validationeval.TriNo},
			// The per-row comparison is what makes this TriYes: the second row
			// is before its own late deadline. Comparing it against the first
			// row's early deadline would not call it a witness at all.
			{name: "a later deadline on one row", rows: deadlineColumns(
				[2]string{"2026-04-01", "2026-04-01"}, [2]string{"2026-04-01", "2026-06-01"},
			), want: validationeval.TriYes},
			{name: "a row that holds no value", rows: deadlineColumns(
				[2]string{semantic.RowCellNoValue, "2026-04-01"}, [2]string{"2026-04-02", "2026-04-01"},
			), want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: deadlineColumns(
				[2]string{semantic.RowCellNotFetched, "2026-04-01"}, [2]string{"2026-04-02", "2026-04-01"},
			), want: validationeval.TriMaybe},
			// A witnessed answer settles the rule however many other rows were
			// not read (decision section 8).
			{name: "a witness among unread rows", rows: deadlineColumns(
				[2]string{"2026-03-31", "2026-04-02"}, [2]string{"2026-04-01", semantic.RowCellNotFetched},
			), want: validationeval.TriYes},
			// The empty relation holds no witness, so "some row is before its
			// deadline" is refuted.
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": nil, "deadline": nil,
			}, want: validationeval.TriNo},
		},
		"tei.day.some-after": {
			{name: "one day after its own cutoff", rows: cutoffColumns(
				[2]string{"2026-04-02", "2026-04-01"}, [2]string{"2026-04-01", "2026-04-01"},
			), want: validationeval.TriYes},
			{name: "every day on or before its cutoff", rows: cutoffColumns(
				[2]string{"2026-04-01", "2026-04-01"}, [2]string{"2026-03-31", "2026-04-01"},
			), want: validationeval.TriNo},
			{name: "a row that holds no value", rows: cutoffColumns(
				[2]string{semantic.RowCellNoValue, "2026-04-01"}, [2]string{"2026-03-31", "2026-04-01"},
			), want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: cutoffColumns(
				[2]string{semantic.RowCellNotFetched, "2026-04-01"}, [2]string{"2026-03-31", "2026-04-01"},
			), want: validationeval.TriMaybe},
			// The per-row comparison is what makes this TriYes: the second row
			// is after its own early cutoff.
			{name: "an earlier cutoff on one row", rows: cutoffColumns(
				[2]string{"2026-04-01", "2026-04-01"}, [2]string{"2026-06-01", "2026-03-01"},
			), want: validationeval.TriYes},
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": nil, "cutoff": nil,
			}, want: validationeval.TriNo},
		},
		"tei.day.every-not-after": {
			{name: "every day not after its cutoff", rows: cutoffColumns(
				[2]string{"2026-04-01", "2026-04-01"}, [2]string{"2026-03-31", "2026-04-01"},
			), want: validationeval.TriYes},
			{name: "one day after its own cutoff", rows: cutoffColumns(
				[2]string{"2026-04-02", "2026-04-01"}, [2]string{"2026-04-01", "2026-04-01"},
			), want: validationeval.TriNo},
			{name: "a later cutoff hides an earlier one", rows: cutoffColumns(
				// The per-row comparison is what makes this TriNo: the second
				// row is after its own early cut-off, and comparing it against
				// the first row's later cut-off would not call it a
				// counterexample at all.
				[2]string{"2026-04-01", "2026-06-01"}, [2]string{"2026-06-01", "2026-05-01"},
			), want: validationeval.TriNo},
			{name: "a row that holds no value", rows: cutoffColumns(
				[2]string{semantic.RowCellNoValue, "2026-04-01"}, [2]string{"2026-03-31", "2026-04-01"},
			), want: validationeval.TriMaybe},
			{name: "a row nobody read", rows: cutoffColumns(
				[2]string{semantic.RowCellNotFetched, "2026-04-01"}, [2]string{"2026-03-31", "2026-04-01"},
			), want: validationeval.TriMaybe},
			// A witnessed counterexample settles the rule however many other
			// rows were not read (decision section 8).
			{name: "a counterexample among unread rows", rows: cutoffColumns(
				[2]string{"2026-04-02", "2026-04-01"}, [2]string{semantic.RowCellNotFetched, "2026-04-01"},
			), want: validationeval.TriNo},
			// Section 8.1: the empty relation is one example. No row is after
			// its cut-off, so the answer is the operator's own.
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": {}, "cutoff": {},
			}, want: validationeval.TriYes},
			{name: "columns of different lengths", rows: map[string][]validationeval.RowValueReading{
				"value":  {dayCell("2026-04-01"), dayCell("2026-04-02")},
				"cutoff": {dayCell("2026-04-01")},
			}, wantErr: true},
			{name: "no value input", rows: map[string][]validationeval.RowValueReading{
				"cutoff": {dayCell("2026-04-01")},
			}, wantErr: true},
			{name: "no cutoff input", rows: map[string][]validationeval.RowValueReading{
				"value": {dayCell("2026-04-01")},
			}, wantErr: true},
			{name: "a cutoff that is not a day", rows: map[string][]validationeval.RowValueReading{
				"value":  {dayCell("2026-04-01")},
				"cutoff": {{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Number: big.NewRat(20260401, 1)}}},
			}, wantErr: true},
		},
		// The row forms of the text, truth and any implementations compare the
		// rows the reader hands over. The expected answers are read from their
		// definitions: the row form answers about the rows as the one-record form
		// answers about one record, so the same counterexample settles it.
		"tei.text.every-non-empty": {
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{"value": nil}, want: validationeval.TriYes},
			{name: "an empty string", rows: map[string][]validationeval.RowValueReading{"value": {{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Text: textValue("")}}}}, want: validationeval.TriNo},
		},
		// The existential duals of the two `text` universals. Each expectation
		// is the mirror of its universal partner's: the row that refutes the
		// universal rule witnesses the existential one, and the empty relation
		// answers the opposite way (decision section 18).
		"tei.text.some-empty": {
			{name: "one row's text is empty", rows: map[string][]validationeval.RowValueReading{
				"value": {textCell("\"A-100\""), textCell("\"\"")},
			}, want: validationeval.TriYes},
			{name: "every row's text is not empty", rows: map[string][]validationeval.RowValueReading{
				"value": {textCell("\"A-100\""), textCell("\"B-2\"")},
			}, want: validationeval.TriNo},
			{name: "a row nobody read", rows: map[string][]validationeval.RowValueReading{
				"value": {textCell("\"A-100\""), {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			// A witness that was seen is a witness however many rows around it
			// were not read.
			{name: "an empty row and a row nobody read", rows: map[string][]validationeval.RowValueReading{
				"value": {{State: validationeval.ValueNotFetched}, textCell("\"\"")},
			}, want: validationeval.TriYes},
			// A row that holds no value is not the empty text: it is a value
			// the author never wrote, so it leaves the answer open.
			{name: "a row that holds no value", rows: map[string][]validationeval.RowValueReading{
				"value": {{State: validationeval.ValueNull}},
			}, want: validationeval.TriMaybe},
			// The empty relation holds no witness.
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{"value": nil}, want: validationeval.TriNo},
			{name: "no value input", rows: map[string][]validationeval.RowValueReading{}, wantErr: true},
		},
		"tei.text.some-different-from": {
			{name: "one row's texts differ", rows: textColumns(
				[2]string{"\"A-100\"", "\"A-100\""}, [2]string{"\"B-2\"", "\"B-3\""},
			), want: validationeval.TriYes},
			{name: "every row's texts are the same", rows: textColumns(
				[2]string{"\"A-100\"", "\"A-100\""}, [2]string{"\"B-2\"", "\"B-2\""},
			), want: validationeval.TriNo},
			{name: "a row nobody read", rows: textColumns(
				[2]string{"\"A-100\"", "\"A-100\""}, [2]string{semantic.RowCellNotFetched, "\"B-3\""},
			), want: validationeval.TriMaybe},
			{name: "a differing row and a row nobody read", rows: textColumns(
				[2]string{semantic.RowCellNotFetched, "\"A-100\""}, [2]string{"\"B-2\"", "\"B-3\""},
			), want: validationeval.TriYes},
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": nil, "other": nil,
			}, want: validationeval.TriNo},
			{name: "columns of different lengths", rows: map[string][]validationeval.RowValueReading{
				"value": {textCell("\"A-100\""), textCell("\"B-2\"")},
				"other": {textCell("\"A-100\"")},
			}, wantErr: true},
			{name: "no other input", rows: map[string][]validationeval.RowValueReading{
				"value": {textCell("\"A-100\"")},
			}, wantErr: true},
		},
		"tei.text.every-same-as": {
			{name: "every row's texts are the same", rows: textColumns(
				[2]string{"\"A-100\"", "\"A-100\""}, [2]string{"\"B-2\"", "\"B-2\""},
			), want: validationeval.TriYes},
			{name: "one row's texts differ", rows: textColumns(
				[2]string{"\"A-100\"", "\"A-100\""}, [2]string{"\"B-2\"", "\"B-3\""},
			), want: validationeval.TriNo},
			{name: "a row nobody read", rows: textColumns(
				[2]string{"\"A-100\"", "\"A-100\""}, [2]string{semantic.RowCellNotFetched, "\"B-2\""},
			), want: validationeval.TriMaybe},
			{name: "columns of different lengths", rows: map[string][]validationeval.RowValueReading{
				"value": {textCell("\"A-100\""), textCell("\"B-2\"")},
				"other": {textCell("\"A-100\"")},
			}, wantErr: true},
			{name: "no other input", rows: map[string][]validationeval.RowValueReading{
				"value": {textCell("\"A-100\"")},
			}, wantErr: true},
		},
		"tei.truth.every-is-false": {
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{"value": nil}, want: validationeval.TriYes},
			{name: "known false", rows: map[string][]validationeval.RowValueReading{"value": {truthCell("false")}}, want: validationeval.TriYes},
			{name: "NULL is not false", rows: map[string][]validationeval.RowValueReading{"value": {{State: validationeval.ValueNull}}}, want: validationeval.TriMaybe},
			{name: "known true refutes despite unread", rows: map[string][]validationeval.RowValueReading{"value": {{State: validationeval.ValueNotFetched}, truthCell("true")}}, want: validationeval.TriNo},
			{name: "malformed present row after refutation", rows: map[string][]validationeval.RowValueReading{"value": {truthCell("true"), {State: validationeval.ValuePresent}}}, wantErr: true},
		},
		"tei.truth.some-is-true": {
			{name: "one row holds true", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("false"), truthCell("true")},
			}, want: validationeval.TriYes},
			{name: "no row holds true", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("false"), truthCell("false")},
			}, want: validationeval.TriNo},
			{name: "a row nobody read", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("false"), {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			// A witness that was seen is a witness however many rows around it
			// were not read.
			{name: "a true row and a row nobody read", rows: map[string][]validationeval.RowValueReading{
				"value": {{State: validationeval.ValueNotFetched}, truthCell("true")},
			}, want: validationeval.TriYes},
			// A row that holds no value is not true, so it leaves the answer
			// open rather than refuting the rule with a value the author
			// never wrote.
			{name: "a row that holds no value", rows: map[string][]validationeval.RowValueReading{
				"value": {{State: validationeval.ValueNull}},
			}, want: validationeval.TriMaybe},
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": nil,
			}, want: validationeval.TriNo},
			{name: "no value input", rows: map[string][]validationeval.RowValueReading{}, wantErr: true},
		},
		"tei.truth.some-is-false": {
			{name: "one row holds false", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("true"), truthCell("false")},
			}, want: validationeval.TriYes},
			{name: "no row holds false", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("true"), truthCell("true")},
			}, want: validationeval.TriNo},
			{name: "a row nobody read", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("true"), {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			{name: "a false row and a row nobody read", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("false"), {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriYes},
			{name: "a row that holds no value", rows: map[string][]validationeval.RowValueReading{
				"value": {{State: validationeval.ValueNull}},
			}, want: validationeval.TriMaybe},
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": nil,
			}, want: validationeval.TriNo},
			{name: "no value input", rows: map[string][]validationeval.RowValueReading{}, wantErr: true},
		},
		"tei.truth.every-is-true": {
			{name: "every row holds true", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("true"), truthCell("true")},
			}, want: validationeval.TriYes},
			{name: "one row holds false", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("true"), truthCell("false")},
			}, want: validationeval.TriNo},
			{name: "a row nobody read", rows: map[string][]validationeval.RowValueReading{
				"value": {truthCell("true"), {State: validationeval.ValueNotFetched}},
			}, want: validationeval.TriMaybe},
			{name: "no value input", rows: map[string][]validationeval.RowValueReading{}, wantErr: true},
			{name: "a number is not a truth", rows: map[string][]validationeval.RowValueReading{
				"value": {{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Number: big.NewRat(1, 1)}}},
			}, wantErr: true},
		},
		"tei.any.every-different-from": {
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{"value": nil, "other": nil}, want: validationeval.TriYes},
			{name: "different kinds", rows: anyColumns([2]string{"100", `"100"`}), want: validationeval.TriYes},
			{name: "equal numbers despite different spelling", rows: anyColumns([2]string{"100", "100.0"}), want: validationeval.TriNo},
			{name: "unread pair", rows: anyColumns([2]string{semantic.RowCellNotFetched, "100"}), want: validationeval.TriMaybe},
			{name: "equal pair refutes despite unread", rows: anyColumns([2]string{semantic.RowCellNotFetched, "100"}, [2]string{"100", "100"}), want: validationeval.TriNo},
			{name: "unequal column lengths", rows: map[string][]validationeval.RowValueReading{"value": {anyCell("100")}, "other": nil}, wantErr: true},
		},
		// The existential duals of the two `any` universals. Each expectation
		// is the mirror of its universal partner's, and the two must not be
		// confused: some-same-as is the dual of every-different-from, and
		// some-different-from is the dual of every-same-as (decision section
		// 18). A relation where every row's values are the same therefore
		// satisfies every-same-as, refutes some-different-from, refutes
		// every-different-from, and has a witness for some-same-as.
		"tei.any.some-same-as": {
			{name: "one row's values are the same", rows: anyColumns(
				[2]string{"100", "100"}, [2]string{"200", "100"},
			), want: validationeval.TriYes},
			{name: "every row's values differ", rows: anyColumns(
				[2]string{"100", "\"100\""}, [2]string{"200", "100"},
			), want: validationeval.TriNo},
			{name: "a row nobody read", rows: anyColumns(
				[2]string{"100", "\"100\""}, [2]string{semantic.RowCellNotFetched, "100"},
			), want: validationeval.TriMaybe},
			// A witness that was seen is a witness however many rows around it
			// were not read.
			{name: "a same row and a row nobody read", rows: anyColumns(
				[2]string{semantic.RowCellNotFetched, "100"}, [2]string{"100", "100"},
			), want: validationeval.TriYes},
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": nil, "other": nil,
			}, want: validationeval.TriNo},
			{name: "no other input", rows: map[string][]validationeval.RowValueReading{
				"value": {anyCell("100")},
			}, wantErr: true},
		},
		"tei.any.some-different-from": {
			{name: "one row's values differ", rows: anyColumns(
				[2]string{"100", "100"}, [2]string{"200", "100"},
			), want: validationeval.TriYes},
			{name: "a number and a text are not the same", rows: anyColumns(
				[2]string{"100", "\"100\""},
			), want: validationeval.TriYes},
			{name: "every row's values are the same", rows: anyColumns(
				[2]string{"100", "100"}, [2]string{"\"100\"", "\"100\""},
			), want: validationeval.TriNo},
			{name: "a row nobody read", rows: anyColumns(
				[2]string{"100", "100"}, [2]string{semantic.RowCellNotFetched, "200"},
			), want: validationeval.TriMaybe},
			{name: "no rows", rows: map[string][]validationeval.RowValueReading{
				"value": nil, "other": nil,
			}, want: validationeval.TriNo},
		},
		"tei.any.every-same-as": {
			{name: "every row's values are the same", rows: anyColumns(
				[2]string{"100", "100"}, [2]string{"\"100\"", "\"100\""},
			), want: validationeval.TriYes},
			{name: "a number and a text are not the same", rows: anyColumns(
				[2]string{"100", "\"100\""},
			), want: validationeval.TriNo},
			{name: "one row's values differ", rows: anyColumns(
				[2]string{"100", "100"}, [2]string{"200", "100"},
			), want: validationeval.TriNo},
			{name: "a row nobody read", rows: anyColumns(
				[2]string{"100", "100"}, [2]string{semantic.RowCellNotFetched, "100"},
			), want: validationeval.TriMaybe},
			{name: "no other input", rows: map[string][]validationeval.RowValueReading{
				"value": {anyCell("100")},
			}, wantErr: true},
		},
	}
	seen := map[string]bool{}
	for _, implementation := range validationeval.BuiltinImplementations() {
		if seen[implementation.ID] {
			t.Fatalf("built-in implementation %s is listed twice", implementation.ID)
		}
		seen[implementation.ID] = true
		if implementation.Number != nil {
			expected, known := singleInputWant[implementation.ID]
			if !known {
				t.Fatalf("built-in implementation %s has no expected values in this test", implementation.ID)
			}
			if implementation.Input != semantic.OperatorInputNumber {
				t.Fatalf("%s input=%q", implementation.ID, implementation.Input)
			}
			for text, satisfied := range expected {
				value, _ := new(big.Rat).SetString(text)
				got, err := implementation.Number(value)
				if err != nil || got != satisfied {
					t.Fatalf("%s(%s)=%v err=%v, want %v", implementation.ID, text, got, err, satisfied)
				}
			}
		} else if implementation.Numbers != nil {
			cases, known := multiInputWant[implementation.ID]
			if !known {
				t.Fatalf("built-in implementation %s has no expected values in this test", implementation.ID)
			}
			for _, tc := range cases {
				got, err := implementation.Numbers(tc.values)
				if tc.wantErr {
					if err == nil {
						t.Fatalf("%s(%s)=%v err=nil, want an error", implementation.ID, tc.name, got)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s(%s)=%v err=%v, want %v", implementation.ID, tc.name, got, err, tc.want)
				}
				if got != tc.want {
					t.Fatalf("%s(%s)=%v, want %v", implementation.ID, tc.name, got, tc.want)
				}
			}
		} else if implementation.NumberRows != nil {
			cases, known := rowInputWant[implementation.ID]
			if !known {
				t.Fatalf("built-in implementation %s has no expected values in this test", implementation.ID)
			}
			for _, tc := range cases {
				got, err := implementation.NumberRows(tc.rows)
				if tc.wantErr {
					if err == nil {
						t.Fatalf("%s(%s)=%d err=nil, want an error", implementation.ID, tc.name, int(got))
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s(%s)=%d err=%v, want %d", implementation.ID, tc.name, int(got), err, int(tc.want))
				}
				if got != tc.want {
					t.Fatalf("%s(%s)=%d, want %d", implementation.ID, tc.name, int(got), int(tc.want))
				}
			}
		} else if implementation.ValueRows != nil {
			cases, known := typedRowInputWant[implementation.ID]
			if !known {
				t.Fatalf("built-in implementation %s has no expected values in this test", implementation.ID)
			}
			for _, tc := range cases {
				got, err := implementation.ValueRows(tc.rows)
				if tc.wantErr {
					if err == nil {
						t.Fatalf("%s(%s)=%d err=nil, want an error", implementation.ID, tc.name, int(got))
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s(%s)=%d err=%v, want %d", implementation.ID, tc.name, int(got), err, int(tc.want))
				}
				if got != tc.want {
					t.Fatalf("%s(%s)=%d, want %d", implementation.ID, tc.name, int(got), int(tc.want))
				}
			}
		} else if implementation.Values != nil {
			cases, known := typedInputWant[implementation.ID]
			if !known {
				t.Fatalf("built-in implementation %s has no expected values in this test", implementation.ID)
			}
			for _, tc := range cases {
				got, err := implementation.Values(tc.values)
				if tc.wantErr {
					if err == nil {
						t.Fatalf("%s(%s)=%v err=nil, want an error", implementation.ID, tc.name, got)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s(%s)=%v err=%v, want %v", implementation.ID, tc.name, got, err, tc.want)
				}
				if got != tc.want {
					t.Fatalf("%s(%s)=%v, want %v", implementation.ID, tc.name, got, tc.want)
				}
			}
		} else if implementation.Presence != nil {
			cases, known := presentInputWant[implementation.ID]
			if !known {
				t.Fatalf("built-in implementation %s has no expected values in this test", implementation.ID)
			}
			for _, tc := range cases {
				got, err := implementation.Presence(tc.present)
				if tc.wantErr {
					if err == nil {
						t.Fatalf("%s(%s)=%v err=nil, want an error", implementation.ID, tc.name, got)
					}
					continue
				}
				if err != nil {
					t.Fatalf("%s(%s)=%v err=%v, want %v", implementation.ID, tc.name, got, err, tc.want)
				}
				if got != tc.want {
					t.Fatalf("%s(%s)=%v, want %v", implementation.ID, tc.name, got, tc.want)
				}
			}
		} else if implementation.PresenceRows != nil {
			cases, known := presentRowInputWant[implementation.ID]
			if !known {
				t.Fatalf("built-in implementation %s has no expected values in this test", implementation.ID)
			}
			for _, tc := range cases {
				got, err := implementation.PresenceRows(tc.rows)
				if err != nil {
					t.Fatalf("%s(%s)=%d err=%v, want %d", implementation.ID, tc.name, int(got), err, int(tc.want))
				}
				if got != tc.want {
					t.Fatalf("%s(%s)=%d, want %d", implementation.ID, tc.name, int(got), int(tc.want))
				}
			}
		} else {
			t.Fatalf("built-in implementation %s has no decision function", implementation.ID)
		}
	}
	if len(seen) != len(singleInputWant)+len(multiInputWant)+len(rowInputWant)+len(typedInputWant)+len(typedRowInputWant)+len(presentInputWant)+len(presentRowInputWant) {
		t.Fatalf("built-in implementations=%v, want exactly %d", seen, len(singleInputWant)+len(multiInputWant)+len(rowInputWant)+len(typedInputWant)+len(typedRowInputWant)+len(presentInputWant)+len(presentRowInputWant))
	}
}

// textColumns builds the two text columns a rule hands to an implementation:
// one row per pair, in the order written.
func textColumns(pairs ...[2]string) map[string][]validationeval.RowValueReading {
	rows := map[string][]validationeval.RowValueReading{}
	for _, pair := range pairs {
		rows["value"] = append(rows["value"], textCell(pair[0]))
		rows["other"] = append(rows["other"], textCell(pair[1]))
	}
	return rows
}

// anyColumns builds the two columns of an `any` input, one row per pair.
func anyColumns(pairs ...[2]string) map[string][]validationeval.RowValueReading {
	rows := map[string][]validationeval.RowValueReading{}
	for _, pair := range pairs {
		rows["value"] = append(rows["value"], anyCell(pair[0]))
		rows["other"] = append(rows["other"], anyCell(pair[1]))
	}
	return rows
}

// textCell reads one cell of a text column, in the writing section 8.3 fixes:
// quotes around the text, and the two words for "no value" and "not read".
func textCell(text string) validationeval.RowValueReading {
	switch text {
	case semantic.RowCellNoValue:
		return validationeval.RowValueReading{State: validationeval.ValueNull}
	case semantic.RowCellNotFetched:
		return validationeval.RowValueReading{State: validationeval.ValueNotFetched}
	}
	value, err := semantic.ParseOperatorTextValue(text)
	if err != nil {
		panic(err)
	}
	return validationeval.RowValueReading{
		State: validationeval.ValuePresent,
		Value: semantic.OperatorValue{Text: &value},
	}
}

// truthCell reads one cell of a truth column: the words true and false.
func truthCell(text string) validationeval.RowValueReading {
	value, err := semantic.ParseOperatorTruthValue(text)
	if err != nil {
		panic(err)
	}
	return validationeval.RowValueReading{
		State: validationeval.ValuePresent,
		Value: semantic.OperatorValue{Truth: &value},
	}
}

// anyCell reads one cell of an `any` column, where the quoting decides the type.
func anyCell(text string) validationeval.RowValueReading {
	switch text {
	case semantic.RowCellNoValue:
		return validationeval.RowValueReading{State: validationeval.ValueNull}
	case semantic.RowCellNotFetched:
		return validationeval.RowValueReading{State: validationeval.ValueNotFetched}
	}
	value, err := semantic.ParseOperatorInputValue(semantic.OperatorInputAny, text)
	if err != nil {
		panic(err)
	}
	return validationeval.RowValueReading{State: validationeval.ValuePresent, Value: value}
}

// dayColumns builds the two columns a rule about days hands to an
// implementation: one row per pair, in the order written.
func dayColumns(pairs ...[2]string) map[string][]validationeval.RowValueReading {
	rows := map[string][]validationeval.RowValueReading{}
	for _, pair := range pairs {
		rows["value"] = append(rows["value"], dayCell(pair[0]))
		rows["deadline"] = append(rows["deadline"], dayCell(pair[1]))
	}
	return rows
}

// cutoffColumns builds the two input columns tei.day.every-not-after reads. The
// second input has its own name, so it gets its own helper: a test that reused
// dayColumns would file the cut-off under "deadline" and the implementation
// would report a missing input instead of comparing the days.
func cutoffColumns(pairs ...[2]string) map[string][]validationeval.RowValueReading {
	rows := map[string][]validationeval.RowValueReading{}
	for _, pair := range pairs {
		rows["value"] = append(rows["value"], dayCell(pair[0]))
		rows["cutoff"] = append(rows["cutoff"], dayCell(pair[1]))
	}
	return rows
}

// deadlineColumns is cutoffColumns for the operators whose second input is
// named `deadline` rather than `cutoff`. The two names are the ones the
// shipped declarations state, so a test that mixes them would be asking about
// an input the operator never reads.
func deadlineColumns(pairs ...[2]string) map[string][]validationeval.RowValueReading {
	rows := map[string][]validationeval.RowValueReading{}
	for _, pair := range pairs {
		rows["value"] = append(rows["value"], dayCell(pair[0]))
		rows["deadline"] = append(rows["deadline"], dayCell(pair[1]))
	}
	return rows
}

// dayCell reads one cell the way a reader hands it over: a day, a row that
// holds no value, or a row nobody read.
func dayCell(text string) validationeval.RowValueReading {
	switch text {
	case semantic.RowCellNoValue:
		return validationeval.RowValueReading{State: validationeval.ValueNull}
	case semantic.RowCellNotFetched:
		return validationeval.RowValueReading{State: validationeval.ValueNotFetched}
	}
	day, err := semantic.ParseCalendarDate(text)
	if err != nil {
		panic(err)
	}
	return validationeval.RowValueReading{State: validationeval.ValuePresent, Value: semantic.OperatorValue{Date: &day}}
}

// dayValues builds the values a rule about two days hands to an implementation.
// An empty text is a day nobody supplied, which the implementation refuses
// rather than reading as the zero day.
func dayValues(value, deadline string) map[string]semantic.OperatorValue {
	values := map[string]semantic.OperatorValue{}
	if value != "" {
		day, err := semantic.ParseCalendarDate(value)
		if err != nil {
			panic(err)
		}
		values["value"] = semantic.OperatorValue{Date: &day}
	}
	if deadline != "" {
		day, err := semantic.ParseCalendarDate(deadline)
		if err != nil {
			panic(err)
		}
		values["deadline"] = semantic.OperatorValue{Date: &day}
	}
	return values
}

// cutoffValues builds the two inputs tei.day.not-after reads. It is a separate
// helper from dayValues because the second input has its own name: the two
// directions compare against differently named days, and a test that reused
// dayValues would pass the cut-off under the wrong input name and fail for a
// reason that says nothing about the comparison.
func cutoffValues(value, cutoff string) map[string]semantic.OperatorValue {
	values := map[string]semantic.OperatorValue{}
	if value != "" {
		day, err := semantic.ParseCalendarDate(value)
		if err != nil {
			panic(err)
		}
		values["value"] = semantic.OperatorValue{Date: &day}
	}
	if cutoff != "" {
		day, err := semantic.ParseCalendarDate(cutoff)
		if err != nil {
			panic(err)
		}
		values["cutoff"] = semantic.OperatorValue{Date: &day}
	}
	return values
}

func TestResolveImplementationsReturnsOnlyWhatWasSelected(t *testing.T) {
	var calls []string
	record := func(name string, result bool) validationeval.NamedImplementation {
		return validationeval.NamedImplementation{
			ID: name, Input: semantic.OperatorInputNumber,
			Number: func(*big.Rat) (bool, error) { calls = append(calls, name); return result, nil },
		}
	}
	a, b := record("example.a", true), record("example.b", false)
	selection := []validationeval.ImplementationSelection{{Operator: "sales.non_negative", Implementation: "example.b"}}

	for _, available := range [][]validationeval.NamedImplementation{{a, b}, {b, a}} {
		calls = nil
		var observed []validationeval.ImplementationCall
		resolved, err := validationeval.ResolveImplementations(selection, available, func(call validationeval.ImplementationCall) {
			observed = append(observed, call)
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(resolved) != 1 || resolved[0].Operator != "sales.non_negative" || resolved[0].Input != semantic.OperatorInputNumber {
			t.Fatalf("resolved=%+v", resolved)
		}
		if len(observed) != 0 {
			t.Fatalf("resolving reported a call before anything was decided: %+v", observed)
		}
		got, err := resolved[0].Number(big.NewRat(1, 1))
		if err != nil || got {
			t.Fatalf("selected B must answer false: %v %v", got, err)
		}
		if !reflect.DeepEqual(calls, []string{"example.b"}) {
			t.Fatalf("called %v, want only the selected implementation", calls)
		}
		wantCall := []validationeval.ImplementationCall{{Operator: "sales.non_negative", Implementation: "example.b"}}
		if !reflect.DeepEqual(observed, wantCall) {
			t.Fatalf("observed=%+v, want %+v", observed, wantCall)
		}
	}
}

func TestResolveImplementationsRefusals(t *testing.T) {
	one := validationeval.NamedImplementation{ID: "example.a", Input: semantic.OperatorInputNumber,
		Number: func(*big.Rat) (bool, error) { return true, nil }}
	cases := []struct {
		name      string
		selected  []validationeval.ImplementationSelection
		available []validationeval.NamedImplementation
		want      string
	}{
		{"name nobody carries",
			[]validationeval.ImplementationSelection{{Operator: "sales.op", Implementation: "example.missing"}},
			[]validationeval.NamedImplementation{one}, "TEI_OPERATOR_IMPLEMENTATION_UNAVAILABLE"},
		{"name carried twice",
			[]validationeval.ImplementationSelection{{Operator: "sales.op", Implementation: "example.a"}},
			[]validationeval.NamedImplementation{one, one}, "TEI_OPERATOR_IMPLEMENTATION_AMBIGUOUS"},
		{"operator selected twice",
			[]validationeval.ImplementationSelection{
				{Operator: "sales.op", Implementation: "example.a"}, {Operator: "sales.op", Implementation: "example.a"}},
			[]validationeval.NamedImplementation{one}, "TEI_OPERATOR_IMPLEMENTATION_AMBIGUOUS"},
		{"selection without an implementation",
			[]validationeval.ImplementationSelection{{Operator: "sales.op"}},
			[]validationeval.NamedImplementation{one}, "TEI_OPERATOR_IMPLEMENTATION_INVALID"},
		{"selection without an operator",
			[]validationeval.ImplementationSelection{{Implementation: "example.a"}},
			[]validationeval.NamedImplementation{one}, "TEI_OPERATOR_IMPLEMENTATION_INVALID"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resolved, err := validationeval.ResolveImplementations(tc.selected, tc.available, nil)
			if err == nil || !strings.Contains(err.Error(), tc.want) || resolved != nil {
				t.Fatalf("resolved=%+v err=%v, want %q", resolved, err, tc.want)
			}
		})
	}
	// The unavailable message names what can be selected instead.
	_, err := validationeval.ResolveImplementations(
		[]validationeval.ImplementationSelection{{Operator: "sales.op", Implementation: "example.missing"}},
		validationeval.BuiltinImplementations(), nil)
	if err == nil || !strings.Contains(err.Error(), "tei.number.non-negative, tei.number.non-zero") {
		t.Fatalf("message does not list the available implementations: %v", err)
	}
}

// presentRows builds the readings of one column whose rows all hold a value.
func presentRows(values ...string) []validationeval.NumberReading {
	out := make([]validationeval.NumberReading, 0, len(values))
	for _, text := range values {
		value, ok := new(big.Rat).SetString(text)
		if !ok {
			panic("not a number: " + text)
		}
		out = append(out, validationeval.NumberReading{State: validationeval.ValuePresent, Value: value})
	}
	return out
}

// within reads the same mapping every-at-most learned: an absent bound is
// zero only when the declaration states `absent as zero` and the rule names it.
func TestWithinReadsAbsentValuesUnderTheMappingItKnows(t *testing.T) {
	for _, available := range validationeval.BuiltinImplementations() {
		if available.ID != "tei.number.within" {
			continue
		}
		if available.Absent == nil {
			t.Fatal("within states no mapping reader")
		}
		zero, ok := available.Absent("zero")
		if !ok || zero.Sign() != 0 {
			t.Fatalf("zero=%v ok=%v, want the value zero", zero, ok)
		}
		if _, ok := available.Absent("open"); ok {
			t.Fatal("within read a mapping it does not state")
		}
	}
}

// An absence is read under the mapping the rule named, and a mapping the
// implementation does not know leaves the row's own reason.
func TestEveryAtMostReadsAbsentValuesUnderTheMappingItKnows(t *testing.T) {
	for _, available := range validationeval.BuiltinImplementations() {
		if available.ID != "tei.number.every-at-most" {
			continue
		}
		if available.Absent == nil {
			t.Fatal("every-at-most states no mapping reader")
		}
		zero, ok := available.Absent("zero")
		if !ok || zero.Sign() != 0 {
			t.Fatalf("zero=%v ok=%v, want the value zero", zero, ok)
		}
		// A mapping this implementation does not know is refused, so the
		// absence keeps its own reason rather than being read as zero.
		if _, ok := available.Absent("open"); ok {
			t.Fatal("every-at-most read a mapping it does not state")
		}

		// With a row whose value is absent, the mapping it states makes the
		// row a zero; without the mapping the answer stays undecided.
		rows := map[string][]validationeval.NumberReading{
			"value": {{State: validationeval.ValueNull}, {State: validationeval.ValuePresent, Value: big.NewRat(5, 1)}},
			"limit": presentRows("1", "10"),
		}
		got, err := available.NumberRows(rows)
		if err != nil {
			t.Fatalf("err=%v", err)
		}
		if got != validationeval.TriMaybe {
			t.Fatalf("an absent row answered %d; it must not be read as a value the implementation never received", int(got))
		}
	}
}

// anyPair builds the two inputs the shipped `tei.any.same-as` reads.
func anyPair(value, other semantic.OperatorValue) map[string]semantic.OperatorValue {
	return map[string]semantic.OperatorValue{"value": value, "other": other}
}
