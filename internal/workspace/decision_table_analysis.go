package workspace

import (
	"fmt"
	"math/big"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// A decision table answers one question about one record: which row applies.
// This file states what can be proved about that from the table and the
// declarations alone, and what cannot.
//
// Three findings are reported, and they are different claims:
//
//	overlap   two rows apply to the same record under a hit policy that
//	          selects exactly one row. The finding carries a record both rows
//	          accept and the two rows that accept it.
//	gap       a record matches no row, in a part of the domain the table itself
//	          states. The finding carries a record no row accepts.
//	unproved  this analysis cannot decide part of the question, and says so
//	          instead of reporting "no finding".
//
// The analysis proves what it reports. An overlap is a non-empty intersection
// of two written conditions. A gap is a number outside every merged interval
// the rows of one group write, less what every other row answers. It does not
// sample, and it never turns "no finding" into "the decision is right".
//
// What it does not claim:
//
//   - It does not read a database. A row over a number no stored record happens
//     to hold is still an overlap, and a gap is a gap even when no record falls
//     in it today.
//   - It does not decide whether an answer is the business's answer, and it
//     does not accept the decision on the owner's behalf.
//   - It says nothing below the lowest bound the rows write. Whether a record
//     below that bound (a negative amount, say) is out of scope is the
//     business's statement about the input's domain, not a hole in the table.
//   - It decides coverage of a number input only for the combinations of text
//     and truth values the rows write. A combination the table never writes is
//     reported as unproved, never as covered.
//   - Without a number input it decides coverage of the truth inputs, whose
//     values are known, for every text the rows write. A text the table never
//     writes stays unproved.

// Diagnostic codes of the decision analysis. They are separate from the example
// codes because a decision is not an example: an overlap is a statement two
// rows make, and a gap is a record no row answers.
const (
	// DecisionOverlapCode: two rows apply to one record under unique.
	DecisionOverlapCode = "DECISION_OVERLAP"
	// DecisionGapCode: a record in the region the rows state matches no row.
	DecisionGapCode = "DECISION_GAP"
	// DecisionDuplicateCode: two rows write the same conditions.
	DecisionDuplicateCode = "DECISION_DUPLICATE"
	// DecisionUnprovedCode: the analysis cannot decide this table, and says so
	// rather than reporting agreement.
	DecisionUnprovedCode = "DECISION_UNPROVED"
	// DecisionCycleCode: two or more decisions wait for each other. The tables
	// are readable; what they say is that the chain has no first decision.
	DecisionCycleCode = "DECISION_CYCLE"
)

// DecisionFindingKind is what one finding proves.
type DecisionFindingKind string

const (
	// DecisionFindingOverlap: two rows accept one record under unique.
	DecisionFindingOverlap DecisionFindingKind = "overlap"
	// DecisionFindingGap: a record no row accepts, inside a region the rows
	// state or above it.
	DecisionFindingGap DecisionFindingKind = "gap"
	// DecisionFindingUnproved: this analysis cannot decide this part of the
	// question.
	DecisionFindingUnproved DecisionFindingKind = "unproved"
	// DecisionFindingDuplicate: two rows write the same conditions. Under unique
	// this is always an overlap, but it is a different defect from two different
	// conditions that happen to intersect: the author wrote one statement twice,
	// which is usually a paste left behind rather than a business conflict.
	DecisionFindingDuplicate DecisionFindingKind = "duplicate"
	// DecisionFindingCycle: two or more decisions wait for each other. This is
	// a defect the analysis proves, not a question it cannot decide: the tables
	// say so. What cannot be decided is the answer of a decision in the ring.
	DecisionFindingCycle DecisionFindingKind = "cycle"
)

// DecisionFindingSource is one place the author can act: the file the words
// are in, and the range of those words.
//
// A finding about one table uses Ranges, whose file is the table's. A finding
// about several tables may point into more than one file, so it uses Sources.
type DecisionFindingSource struct {
	Path  string
	Range sourceindex.Range
}

// DecisionFinding is one finding about one decision table.
type DecisionFinding struct {
	Kind    DecisionFindingKind
	Message string
	// Witness is one record the finding is about, rendered for a business
	// reader. For an overlap it is a record both rows accept; for a gap, a
	// record no row accepts; for an unproved question, empty.
	Witness []DecisionWitnessValue
	// Rows are the row numbers the finding is about, counted from 1 as a
	// business reader counts the rows of the table.
	Rows []int
	// Ranges are where the author can act: the cells the finding is about.
	Ranges []sourceindex.Range
	// Decisions are the decisions this finding is about. A finding about one
	// table names that table; a finding about two decisions names both, so a
	// reader can attach it to a decision the finding is really about instead of
	// to whichever decision happens to come first in a list.
	Decisions []core.CanonicalID
	// Sources are the places the author can act when the finding is about more
	// than one table: each is a file and a range in it. A finding about one
	// table leaves this empty and uses Ranges, whose file is the table's.
	Sources []DecisionFindingSource
}

// DecisionWitnessValue is one value of the witness record.
type DecisionWitnessValue struct {
	Input string
	Value string
}

// AnalyzeDecisionTable states what can be proved about one resolved decision
// table.
func AnalyzeDecisionTable(table DecisionTable) []DecisionFinding {
	if table.HitPolicy != syntax.DecisionHitPolicyUnique && table.HitPolicy != syntax.DecisionHitPolicyFirst {
		return []DecisionFinding{{
			Kind:    DecisionFindingUnproved,
			Message: fmt.Sprintf("hit policy %q is not one this analysis decides", table.HitPolicy),
			Ranges:  []sourceindex.Range{table.OperatorRange},
		}}
	}

	// Both policies are analysed. Under `first` an overlap is not a wrong
	// answer -- the order selects one row -- but it is still reported: two rows
	// that both apply mean the answer depends on the order, so a reader must be
	// told which pair competes. The finding says which rows, not that the
	// answer is unknown.
	findings := decisionDuplicates(table)
	findings = append(findings, decisionOverlaps(table)...)

	numberColumns := decisionNumberColumns(table)
	if len(numberColumns) == 0 {
		if truthFindings, ok := decisionTruthCoverage(table); ok {
			return append(findings, truthFindings...)
		}
		// The set of values a text input takes is not stated by the table, so a
		// record it does not write is not proved uncovered.
		return append(findings, DecisionFinding{
			Kind:    DecisionFindingUnproved,
			Message: "the decision has no number input, so the set of records it must answer for is not stated by the table; a record with values it does not write is not proved uncovered",
			Ranges:  []sourceindex.Range{table.OperatorRange},
		})
	}

	// Each number input is proved on its own: the rows are grouped by every
	// other input, and the records of one group that the column's own
	// conditions leave out, and no row outside the group answers, are gaps. A
	// record whose other number no row of any group writes is left out by the
	// product of the ranges alone, and is not reported here.
	sort.Slice(numberColumns, func(i, j int) bool { return numberColumns[i] < numberColumns[j] })
	for _, column := range numberColumns {
		findings = append(findings, decisionGaps(table, column)...)
		// A decision that states the records it answers for lets the analysis
		// prove the part below the lowest bound the rows write, which it
		// otherwise leaves alone. The domain is the business's statement about
		// scope; the analysis only repeats it.
		if domain, declared := decisionNumberDomain(table, column); declared {
			findings = append(findings, decisionDomainGaps(table, column, domain)...)
		}
	}
	if decisionHasUnwrittenGroupValues(table, numberColumns[0]) {
		findings = append(findings, DecisionFinding{
			Kind:    DecisionFindingUnproved,
			Message: "the decision also reads text or truth inputs; the rows state only the values they write, so a record whose values the table does not write is not proved uncovered",
			Ranges:  []sourceindex.Range{table.OperatorRange},
		})
	}
	return findings
}

// decisionTruthLimit is the most truth inputs whose combinations are listed: 6
// give 64. Every missing one is a finding, so a higher limit would bury the
// author in findings rather than prove more.
const decisionTruthLimit = 6

// decisionTruthCoverage reports the combinations of truth values no row answers. A
// truth input is true or false whatever the rows write, so the combinations are
// the domain and the rows are checked against it. Rows that write different
// texts never apply to the same record, so each written text is its own group.
//
// It reports false when it cannot speak about the table: no input is a truth, or
// one is neither a truth nor a text.
func decisionTruthCoverage(table DecisionTable) ([]DecisionFinding, bool) {
	truths := 0
	for _, input := range table.Inputs {
		switch input.Input.Type {
		case semantic.OperatorInputTruth:
			truths++
		case semantic.OperatorInputText:
		default:
			// One value of an `any` input can be written in more than one way,
			// so the rows cannot be grouped by what they write.
			return nil, false
		}
	}
	if truths == 0 {
		return nil, false
	}
	var findings []DecisionFinding
	if truths > decisionTruthLimit {
		findings = append(findings, DecisionFinding{
			Kind: DecisionFindingUnproved,
			Message: fmt.Sprintf("the decision reads %d truth inputs, and this analysis lists the combinations of at most %d; a combination the rows do not write is not proved uncovered",
				truths, decisionTruthLimit),
			Ranges: []sourceindex.Range{table.OperatorRange},
		})
	} else {
		findings = decisionTruthGaps(table, 1<<truths)
	}
	if truths < len(table.Inputs) {
		findings = append(findings, DecisionFinding{
			Kind:    DecisionFindingUnproved,
			Message: "the decision also reads text inputs; the rows state only the texts they write, so a record with another text is not proved uncovered",
			Ranges:  []sourceindex.Range{table.OperatorRange},
		})
	}
	return findings, true
}

// decisionTruthGaps reports each of the total combinations of truth values that
// the rows of one group of written texts leave out.
func decisionTruthGaps(table DecisionTable, total int) []DecisionFinding {
	type group struct {
		rows    []int
		written map[int]bool
	}
	groups := map[string]*group{}
	var order []string
	for rowIndex, row := range table.Rows {
		var key strings.Builder
		combination := 0
		for i, input := range table.Inputs {
			value := row.Conditions[i].ExactValue
			if input.Input.Type != semantic.OperatorInputTruth {
				fmt.Fprintf(&key, "%d:%s", len(value), value)
				continue
			}
			combination <<= 1
			if value == "false" {
				combination |= 1
			}
		}
		if groups[key.String()] == nil {
			groups[key.String()] = &group{written: map[int]bool{}}
			order = append(order, key.String())
		}
		collected := groups[key.String()]
		collected.rows = append(collected.rows, rowIndex+1)
		collected.written[combination] = true
	}

	var findings []DecisionFinding
	for _, key := range order {
		collected := groups[key]
		first := table.Rows[collected.rows[0]-1]
		for combination := 0; combination < total; combination++ {
			if collected.written[combination] {
				continue
			}
			finding := DecisionFinding{
				Kind: DecisionFindingGap,
				Message: fmt.Sprintf("the rows of this group write %d of the %d combinations of the truth inputs; no row applies to this one",
					len(collected.written), total),
				Rows:   collected.rows,
				Ranges: []sourceindex.Range{table.OperatorRange},
			}
			bit := total
			for i, input := range table.Inputs {
				value := first.Conditions[i].ExactValue
				if input.Input.Type == semantic.OperatorInputTruth {
					bit >>= 1
					value = fmt.Sprint(combination&bit == 0)
				}
				finding.Witness = append(finding.Witness, DecisionWitnessValue{Input: input.Name, Value: renderDecisionExact(input, value)})
			}
			findings = append(findings, finding)
		}
	}
	return findings
}

// decisionNumberDomain returns the declared bound of one number column.
func decisionNumberDomain(table DecisionTable, column int) (DecisionDomain, bool) {
	name := table.Inputs[column].Name
	for _, domain := range table.Domains {
		if domain.Input == name {
			return domain, true
		}
	}
	return DecisionDomain{}, false
}

// decisionOverlapWords states why an overlap is reported, in the words of the
// policy the table states.
//
// Under unique two applying rows contradict the table's claim of exactly one.
// Under first the table does not claim exactly one, and the overlap is still
// reported because the answer then depends on the order: a reader who cannot
// see the order cannot verify the answer.
func decisionOverlapWords(policy syntax.DecisionHitPolicy) string {
	switch policy {
	case syntax.DecisionHitPolicyFirst:
		return "hit policy first answers from the earlier row, so the answer depends on the table's order"
	default:
		return "hit policy unique needs exactly one row to apply"
	}
}

// decisionNumberColumns lists the columns whose input reads a number.
func decisionNumberColumns(table DecisionTable) []int {
	var columns []int
	for i, input := range table.Inputs {
		if input.Input.Type == semantic.OperatorInputNumber {
			columns = append(columns, i)
		}
	}
	return columns
}

// decisionHasUnwrittenGroupValues reports whether the decision groups rows by a
// text or truth value. Such a grouping proves nothing about the values the
// table never writes.
func decisionHasUnwrittenGroupValues(table DecisionTable, numberColumn int) bool {
	for i, input := range table.Inputs {
		if i == numberColumn {
			continue
		}
		if input.Input.Type == semantic.OperatorInputText || input.Input.Type == semantic.OperatorInputTruth {
			return true
		}
	}
	return false
}

// decisionDomainGaps reports the records the decision's stated domain includes
// but no row answers, outside the part the rows themselves bound.
//
// The domain is a statement by the business: "this decision answers every
// amount from zero". The analysis compares that statement with the rows. A
// domain that reaches below the lowest bound the rows write leaves the records
// between the domain's start and the rows' start uncovered, unless a row
// already reaches there.
func decisionDomainGaps(table DecisionTable, column int, domain DecisionDomain) []DecisionFinding {
	intervals := make([]decisionInterval, 0, len(table.Rows))
	for rowIndex, row := range table.Rows {
		condition := row.Conditions[column]
		if condition.Kind != syntax.DecisionCellNumberRange {
			return nil
		}
		intervals = append(intervals, decisionInterval{
			from: condition.RangeValue,
			row:  rowIndex + 1,
			at:   condition.Range,
		})
	}
	if len(intervals) == 0 {
		return nil
	}
	// The rows must not leave a hole of their own between the domain's start
	// and their span: that is the gap the table-level analysis already
	// reports, and reporting it twice would name one defect twice.
	var lowest *big.Rat
	lowestClosed := false
	for _, interval := range intervals {
		if interval.from.Lower == nil {
			// A row already reaches below every bound, so the domain adds
			// nothing.
			return nil
		}
		comparison := -1
		if lowest != nil {
			comparison = interval.from.Lower.Cmp(lowest)
		}
		if comparison < 0 {
			lowest, lowestClosed = interval.from.Lower, interval.from.LowerClosed
		} else if comparison == 0 {
			lowestClosed = lowestClosed || interval.from.LowerClosed
		}
	}
	if domain.Range.Lower == nil {
		return nil
	}
	// The records of the domain below every row. No row reaches there, so no
	// row answers them whatever the other inputs hold. When there are none, the
	// domain adds nothing the rows did not already state.
	below, ok := intersectDecisionRanges(domain.Range, syntax.DecisionRange{Upper: lowest, UpperClosed: !lowestClosed})
	if !ok {
		return nil
	}
	return []DecisionFinding{{
		Kind: DecisionFindingGap,
		Message: fmt.Sprintf(
			"the decision says it answers from %s, but its rows start at %s; a record between them is not answered",
			renderDecisionBound(domain.Range.Lower), renderDecisionBound(lowest)),
		Witness: []DecisionWitnessValue{{Input: table.Inputs[column].Name, Value: renderDecisionPoint(below)}},
		Ranges:  []sourceindex.Range{domain.At, intervals[0].at},
	}}
}

// decisionOverlaps reports every pair of rows that accept a common record.
//
// Two rows overlap when, for every input, their conditions share at least one
// value. For a number input that is a non-empty intersection of two ranges; for
// a text or truth input it is the same written value. Under unique, any such
// pair is a finding whatever the answers are: two rows that answer the same
// value still make "exactly one row applies" false.
func decisionOverlaps(table DecisionTable) []DecisionFinding {
	var findings []DecisionFinding
	for i := 0; i < len(table.Rows); i++ {
		for j := i + 1; j < len(table.Rows); j++ {
			// A row that repeats another one's conditions is a paste, not a
			// business conflict: it is reported as a duplicate and left out of
			// the overlap findings, so one defect is named once.
			if sameDecisionConditions(table.Rows[i], table.Rows[j]) {
				continue
			}
			witness, ok := sharedDecisionRecord(table, table.Rows[i], table.Rows[j])
			if !ok {
				continue
			}
			finding := DecisionFinding{
				Kind: DecisionFindingOverlap,
				Message: fmt.Sprintf(
					"row %d and row %d both apply to one record; %s",
					i+1, j+1, decisionOverlapWords(table.HitPolicy)),
				Witness: witness,
				Rows:    []int{i + 1, j + 1},
			}
			for column := range table.Rows[i].Conditions {
				finding.Ranges = append(finding.Ranges,
					table.Rows[i].Conditions[column].Range,
					table.Rows[j].Conditions[column].Range)
			}
			findings = append(findings, finding)
		}
	}
	return findings
}

// sharedDecisionRecord returns one record both rows accept, or false when no
// record is shared.
func sharedDecisionRecord(table DecisionTable, a, b DecisionTableRow) ([]DecisionWitnessValue, bool) {
	witness := make([]DecisionWitnessValue, 0, len(table.Inputs))
	for i, input := range table.Inputs {
		left, right := a.Conditions[i], b.Conditions[i]
		switch input.Input.Type {
		case semantic.OperatorInputNumber:
			if left.Kind != syntax.DecisionCellNumberRange || right.Kind != syntax.DecisionCellNumberRange {
				return nil, false
			}
			shared, ok := intersectDecisionRanges(left.RangeValue, right.RangeValue)
			if !ok {
				return nil, false
			}
			witness = append(witness, DecisionWitnessValue{Input: input.Name, Value: renderDecisionRange(shared)})
		default:
			// A text or truth input takes one written value. Two rows share a
			// record only when they write the same value.
			if left.Kind != right.Kind || left.ExactValue != right.ExactValue {
				return nil, false
			}
			witness = append(witness, DecisionWitnessValue{Input: input.Name, Value: renderDecisionExact(input, left.ExactValue)})
		}
	}
	return witness, true
}

// decisionGaps reports the records the rows of one group leave out.
//
// The rows are grouped by the values they write for every input other than the
// number input: a record carries one value for each, and two rows that write
// different values never apply to the same record. Inside one group the number
// input's conditions are intervals; merging them shows the records the group
// answers, and every other record is a gap.
//
// A row outside the group may still answer such a record when it writes another
// range of the other number input, so the gap is what every row leaves out, and
// a gap other rows answer in full is not reported.
//
// Only the part of the number line the group's rows write is reported, plus the
// part above it. Below the lowest written bound this analysis says nothing: a
// record there is a question about the input's domain, not about the table.
func decisionGaps(table DecisionTable, column int) []DecisionFinding {
	type group struct {
		rows      []int
		intervals []decisionInterval
	}
	groups := map[string]*group{}
	var order []string
	for rowIndex, row := range table.Rows {
		key := decisionGroupKey(table, row, column)
		if _, known := groups[key]; !known {
			groups[key] = &group{}
			order = append(order, key)
		}
		condition := row.Conditions[column]
		if condition.Kind != syntax.DecisionCellNumberRange {
			return []DecisionFinding{{
				Kind:    DecisionFindingUnproved,
				Message: "a row states a condition on the number input that this analysis cannot compare with the others",
				Ranges:  []sourceindex.Range{condition.Range},
			}}
		}
		groups[key].rows = append(groups[key].rows, rowIndex+1)
		groups[key].intervals = append(groups[key].intervals, decisionInterval{
			from: condition.RangeValue,
			row:  rowIndex + 1,
			at:   condition.Range,
		})
	}
	sort.Strings(order)

	var findings []DecisionFinding
	splits := decisionSplitLimit
	for _, key := range order {
		collected := groups[key]
		first := table.Rows[collected.rows[0]-1]
		for _, gap := range decisionGroupGaps(collected.intervals) {
			region := make([]syntax.DecisionRange, len(table.Inputs))
			for i := range table.Inputs {
				region[i] = first.Conditions[i].RangeValue
			}
			region[column] = gap.region
			left := decisionUnanswered(table, first, region, table.Rows, &splits)
			if splits < 0 {
				return append(findings, DecisionFinding{
					Kind:    DecisionFindingUnproved,
					Message: fmt.Sprintf("the rows write too many overlapping ranges for this analysis to compare; a record the rows leave out on input %s may not be reported", table.Inputs[column].Name),
					Ranges:  []sourceindex.Range{table.OperatorRange},
				})
			}
			if left == nil {
				continue
			}
			finding := DecisionFinding{
				Kind:    DecisionFindingGap,
				Message: gap.message,
				Rows:    collected.rows,
				Ranges:  gap.ranges,
			}
			witness := make([]DecisionWitnessValue, 0, len(table.Inputs))
			for i, input := range table.Inputs {
				if i == column {
					witness = append(witness, DecisionWitnessValue{Input: input.Name, Value: renderDecisionPoint(left[i])})
					continue
				}
				// Another number input is named as a range: the part of what
				// the author wrote in which no row answers any value.
				if input.Input.Type == semantic.OperatorInputNumber {
					witness = append(witness, DecisionWitnessValue{Input: input.Name, Value: renderDecisionRange(left[i])})
					continue
				}
				witness = append(witness, DecisionWitnessValue{Input: input.Name, Value: renderDecisionExact(input, first.Conditions[i].ExactValue)})
			}
			finding.Witness = witness
			findings = append(findings, finding)
		}
	}
	return findings
}

// decisionSplitLimit is how many times one column's gaps may be split around
// other rows before the analysis says it cannot decide. The splits can grow
// with the rows to the power of the number inputs.
const decisionSplitLimit = 10000

// decisionUnanswered returns a part of region that none of the rows answers, or
// nil when they answer all of it. A region holds one range per number input;
// its other inputs hold the values first writes.
//
// Each row that reaches into the region is cut out of it, and what is left on
// either side is compared with the remaining rows. The answer is exact. splits
// counts the cuts left; once it is below zero the answer means nothing.
func decisionUnanswered(table DecisionTable, first DecisionTableRow, region []syntax.DecisionRange, rows []DecisionTableRow, splits *int) []syntax.DecisionRange {
	for rowIndex, row := range rows {
		if !decisionRowReaches(table, first, region, row) {
			continue
		}
		if *splits--; *splits < 0 {
			return nil
		}
		rest := append([]syntax.DecisionRange(nil), region...)
		for i, input := range table.Inputs {
			if input.Input.Type != semantic.OperatorInputNumber {
				continue
			}
			written := row.Conditions[i].RangeValue
			var sides []syntax.DecisionRange
			if written.Lower != nil {
				sides = append(sides, syntax.DecisionRange{Upper: written.Lower, UpperClosed: !written.LowerClosed})
			}
			if written.Upper != nil {
				sides = append(sides, syntax.DecisionRange{Lower: written.Upper, LowerClosed: !written.UpperClosed})
			}
			for _, side := range sides {
				outside, ok := intersectDecisionRanges(rest[i], side)
				if !ok {
					continue
				}
				part := append([]syntax.DecisionRange(nil), rest...)
				part[i] = outside
				if left := decisionUnanswered(table, first, part, rows[rowIndex+1:], splits); left != nil || *splits < 0 {
					return left
				}
			}
			// The next input is cut only where this one is inside the row.
			rest[i], _ = intersectDecisionRanges(rest[i], written)
		}
		return nil
	}
	return region
}

// decisionRowReaches reports whether a row answers some record of the region.
func decisionRowReaches(table DecisionTable, first DecisionTableRow, region []syntax.DecisionRange, row DecisionTableRow) bool {
	for i, input := range table.Inputs {
		if input.Input.Type != semantic.OperatorInputNumber {
			if row.Conditions[i].ExactValue != first.Conditions[i].ExactValue {
				return false
			}
			continue
		}
		if _, ok := intersectDecisionRanges(region[i], row.Conditions[i].RangeValue); !ok {
			return false
		}
	}
	return true
}

// decisionGroupKey names the group of rows one record belongs to, by the values
// the rows write for every input that is not the column being proved. With two
// number inputs, proving one column groups the rows by the other column's
// written ranges too. Two such ranges may share a number, so rows of different
// groups can answer the same record; decisionUnanswered compares them.
func decisionGroupKey(table DecisionTable, row DecisionTableRow, column int) string {
	var builder strings.Builder
	for i, input := range table.Inputs {
		if i == column {
			continue
		}
		// A number input other than the one being proved writes a range, not
		// one value, so the range belongs in the key.
		value := row.Conditions[i].ExactValue
		if input.Input.Type == semantic.OperatorInputNumber {
			value = renderDecisionRange(row.Conditions[i].RangeValue)
		}
		// Length prefixes preserve the tuple boundary even when the text
		// itself contains the old key's separators. Input order and type
		// are fixed by the resolved table.
		fmt.Fprintf(&builder, "%d:%s%d:%s", len(input.Name), input.Name, len(value), value)
	}
	return builder.String()
}

// decisionInterval is one row's condition on the number input, with the row
// number and the cell it is written at.
type decisionInterval struct {
	from syntax.DecisionRange
	row  int
	at   sourceindex.Range
}

// decisionGapFinding is one range of records no interval covers, with what to
// tell the author about it.
type decisionGapFinding struct {
	region  syntax.DecisionRange
	message string
	ranges  []sourceindex.Range
}

// decisionGroupGaps merges one group's intervals and reports the records no
// merged interval covers.
func decisionGroupGaps(intervals []decisionInterval) []decisionGapFinding {
	if len(intervals) == 0 {
		return nil
	}
	sorted := make([]decisionInterval, len(intervals))
	copy(sorted, intervals)
	sort.SliceStable(sorted, func(i, j int) bool {
		left, right := sorted[i].from.Lower, sorted[j].from.Lower
		switch {
		case left == nil && right == nil:
			return false
		case left == nil:
			return true
		case right == nil:
			return false
		}
		return left.Cmp(right) < 0
	})

	type merged struct {
		low        *big.Rat
		lowClosed  bool
		high       *big.Rat
		highClosed bool
		at         sourceindex.Range
	}
	var union []merged
	for _, interval := range sorted {
		current := merged{
			low:        interval.from.Lower,
			lowClosed:  interval.from.Lower != nil && interval.from.LowerClosed,
			high:       interval.from.Upper,
			highClosed: interval.from.Upper != nil && interval.from.UpperClosed,
			at:         interval.at,
		}
		if len(union) == 0 {
			union = append(union, current)
			continue
		}
		last := &union[len(union)-1]
		if intervalsTouch(*last, current) {
			// The union of the two is one interval; extend the last one.
			if last.high == nil || current.high == nil {
				last.high, last.highClosed = nil, false
			} else if comparison := current.high.Cmp(last.high); comparison > 0 {
				last.high, last.highClosed = current.high, current.highClosed
			} else if comparison == 0 {
				last.highClosed = last.highClosed || current.highClosed
			}
			if current.low == nil {
				last.low, last.lowClosed = nil, false
			}
			continue
		}
		union = append(union, current)
	}

	var findings []decisionGapFinding
	for i := 0; i+1 < len(union); i++ {
		left, right := union[i], union[i+1]
		between, ok := intersectDecisionRanges(
			syntax.DecisionRange{Lower: left.high, LowerClosed: !left.highClosed},
			syntax.DecisionRange{Upper: right.low, UpperClosed: !right.lowClosed})
		if !ok {
			continue
		}
		findings = append(findings, decisionGapFinding{
			region: between,
			message: fmt.Sprintf(
				"no row of this group applies to a record between %s and %s; the rows stop on one side and start after it",
				renderDecisionBound(left.high), renderDecisionBound(right.low)),
			ranges: []sourceindex.Range{left.at, right.at},
		})
	}
	last := union[len(union)-1]
	if last.high != nil {
		findings = append(findings, decisionGapFinding{
			region: syntax.DecisionRange{Lower: last.high, LowerClosed: !last.highClosed},
			message: fmt.Sprintf(
				"no row of this group applies to a record above %s; the rows stop there and nothing in the group covers what is above",
				renderDecisionRat(last.high)),
			ranges: []sourceindex.Range{last.at},
		})
	}
	return findings
}

// intervalsTouch reports whether two intervals overlap or touch so their union
// is one interval.
func intervalsTouch(left, right struct {
	low        *big.Rat
	lowClosed  bool
	high       *big.Rat
	highClosed bool
	at         sourceindex.Range
}) bool {
	if left.high == nil || right.low == nil {
		return true
	}
	switch comparison := right.low.Cmp(left.high); {
	case comparison < 0:
		return true
	case comparison == 0:
		return left.highClosed || right.lowClosed
	}
	return false
}

// intersectDecisionRanges returns the numbers both ranges contain.
func intersectDecisionRanges(a, b syntax.DecisionRange) (syntax.DecisionRange, bool) {
	out := syntax.DecisionRange{}
	// The lower bound is the higher of the two.
	switch {
	case a.Lower == nil:
		out.Lower, out.LowerClosed = b.Lower, b.LowerClosed
	case b.Lower == nil:
		out.Lower, out.LowerClosed = a.Lower, a.LowerClosed
	default:
		switch comparison := a.Lower.Cmp(b.Lower); {
		case comparison > 0:
			out.Lower, out.LowerClosed = a.Lower, a.LowerClosed
		case comparison < 0:
			out.Lower, out.LowerClosed = b.Lower, b.LowerClosed
		default:
			out.Lower, out.LowerClosed = a.Lower, a.LowerClosed && b.LowerClosed
		}
	}
	// The upper bound is the lower of the two.
	switch {
	case a.Upper == nil:
		out.Upper, out.UpperClosed = b.Upper, b.UpperClosed
	case b.Upper == nil:
		out.Upper, out.UpperClosed = a.Upper, a.UpperClosed
	default:
		switch comparison := a.Upper.Cmp(b.Upper); {
		case comparison < 0:
			out.Upper, out.UpperClosed = a.Upper, a.UpperClosed
		case comparison > 0:
			out.Upper, out.UpperClosed = b.Upper, b.UpperClosed
		default:
			out.Upper, out.UpperClosed = a.Upper, a.UpperClosed && b.UpperClosed
		}
	}
	if out.Lower == nil && out.Upper == nil {
		return syntax.DecisionRange{}, false
	}
	if out.Lower != nil && out.Upper != nil {
		switch comparison := out.Lower.Cmp(out.Upper); {
		case comparison > 0:
			return syntax.DecisionRange{}, false
		case comparison == 0 && (!out.LowerClosed || !out.UpperClosed):
			return syntax.DecisionRange{}, false
		}
	}
	return out, true
}

// renderDecisionRange writes a range the way a business reader reads it.
func renderDecisionRange(r syntax.DecisionRange) string {
	if r.Lower != nil && r.Upper != nil && r.Lower.Cmp(r.Upper) == 0 && r.LowerClosed && r.UpperClosed {
		return renderDecisionRat(r.Lower)
	}
	left, right := "(", ")"
	lower, upper := "-inf", "+inf"
	if r.Lower != nil {
		lower = renderDecisionRat(r.Lower)
		if r.LowerClosed {
			left = "["
		}
	}
	if r.Upper != nil {
		upper = renderDecisionRat(r.Upper)
		if r.UpperClosed {
			right = "]"
		}
	}
	return left + lower + ", " + upper + right
}

// renderDecisionPoint writes one number of a range.
func renderDecisionPoint(r syntax.DecisionRange) string {
	point := new(big.Rat)
	switch {
	case r.Lower != nil && r.Upper != nil:
		point.Add(r.Lower, r.Upper).Quo(point, big.NewRat(2, 1))
	case r.Lower != nil:
		point.Add(r.Lower, big.NewRat(1, 1))
	case r.Upper != nil:
		point.Sub(r.Upper, big.NewRat(1, 1))
	}
	return renderDecisionRat(point)
}

// renderDecisionBound writes one end of a range.
func renderDecisionBound(value *big.Rat) string {
	if value == nil {
		return "+inf"
	}
	return renderDecisionRat(value)
}

// renderDecisionExact writes one exact value the way the input reads it.
func renderDecisionExact(input DecisionInput, value string) string {
	if input.Input.Type == semantic.OperatorInputText {
		return `"` + value + `"`
	}
	return value
}

// renderDecisionRat writes one number the way `tei decide` reads it: 0.5, not
// 1/2. Every number here is a written decimal, or one halved or moved by one,
// so it is a finite decimal and the digits are exact.
func renderDecisionRat(value *big.Rat) string {
	if value == nil {
		return ""
	}
	digits, _ := value.FloatPrec()
	return value.FloatString(digits)
}

// decisionDuplicates reports every pair of rows that write the same conditions.
// Under unique such a pair always overlaps, but the defect is not an
// intersection of two different statements: the author wrote one statement
// twice, and the second row can never be the one that applies on its own.
func decisionDuplicates(table DecisionTable) []DecisionFinding {
	var findings []DecisionFinding
	for i := 0; i < len(table.Rows); i++ {
		for j := i + 1; j < len(table.Rows); j++ {
			if !sameDecisionConditions(table.Rows[i], table.Rows[j]) {
				continue
			}
			finding := DecisionFinding{
				Kind: DecisionFindingDuplicate,
				Message: fmt.Sprintf(
					"row %d and row %d write the same conditions; under unique one statement is written once",
					i+1, j+1),
				Rows: []int{i + 1, j + 1},
			}
			for column := range table.Rows[i].Conditions {
				finding.Ranges = append(finding.Ranges,
					table.Rows[i].Conditions[column].Range,
					table.Rows[j].Conditions[column].Range)
			}
			if table.Rows[i].Answer != table.Rows[j].Answer {
				finding.Message += fmt.Sprintf(" (their answers differ: %q and %q)", table.Rows[i].Answer, table.Rows[j].Answer)
			}
			findings = append(findings, finding)
		}
	}
	return findings
}

// sameDecisionConditions reports whether two rows write the same conditions in
// every column.
func sameDecisionConditions(a, b DecisionTableRow) bool {
	if len(a.Conditions) != len(b.Conditions) {
		return false
	}
	for i := range a.Conditions {
		if a.Conditions[i].Written != b.Conditions[i].Written {
			return false
		}
	}
	return true
}
