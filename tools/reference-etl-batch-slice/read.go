package etlbatchslice

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"tei/internal/database/persistence"
	"tei/internal/operations"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	dataimportcheck "tei/tools/reference-data-import-check"
)

// Reading is the typed result of reading one fixed input. It answers more than
// "how many rows": whether the read reached the end of its input (Completeness),
// whether source order was preserved (Order), which bytes were read
// (SourceRevision), and what each row's fate was.
type Reading struct {
	Columns        []string     `json:"columns"`
	Rows           []Row        `json:"-"`
	Outcomes       []RowOutcome `json:"outcomes"`
	Findings       []Finding    `json:"findings"`
	Counts         Counts       `json:"counts"`
	Completeness   Verdict      `json:"completeness"`
	Order          string       `json:"order"`
	SourceRevision string       `json:"sourceRevision"`
	// InputClosed is its own assertion, separate from Completeness: did the
	// read reach the end of its input bytes? Completeness judges the rows
	// (rejections, undecided cells, header findings); closure judges the
	// bytes. A malformed last row leaves the bytes fully consumed
	// (InputClosed=true) while Completeness is partial — the two answers are
	// different, and folding one into the other is exactly the conflation
	// design §18.5 P0 forbids. Population completeness relative to a claim is
	// a further, undecided question and stays in Unchecked.
	InputClosed bool `json:"inputClosed"`
	// InputClosureReason names why the input was not closed: the read hit a
	// parse error, a reader failure, or was cut before the end. Empty when
	// InputClosed is true.
	InputClosureReason string `json:"inputClosureReason,omitempty"`
	// KeyObservations records one observation per well-formed row for the
	// attribute a relation-scope rule reads, before the row can be excluded.
	// It exists because a relation-unique rule speaks about every row of the
	// relation: a row the read refuses for its own reason still contributed its
	// key to the relation, and dropping it from Rows must not drop it from the
	// rule's answer. Empty when no relation rule was requested.
	KeyObservations []KeyObservation `json:"-"`
	// ObservedAttribute names the attribute the observations are of. It rides
	// with them so an evaluator can tell which rule they answer for, and is
	// empty when no observation was kept.
	ObservedAttribute string `json:"-"`
	// Unchecked names what this stage cannot decide, so a clean read is not
	// read as "the data is valid".
	Unchecked []string `json:"unchecked"`
}

// KeyObservation is one row's observed value for one relation rule's attribute,
// kept beside the row number and whether the value was present. It carries the
// value only for the uniqueness judgment: the same discipline as RelationKeys,
// "what a column says", not a copy of the row.
type KeyObservation struct {
	Row int
	// Present is false when the row's cell was absent or the row's shape was
	// too broken to read a value from it (field-count mismatch). Absent and
	// unreadable are different states and are told apart by HasCells.
	Present bool
	// HasCells is false only for a row the reader could not build cells for
	// (a field-count mismatch): nothing was observed for that row.
	HasCells bool
	Value    string
}

// ReadOptions says how the fixed input is read. Cutting the read short is a
// declared option rather than an internal failure so N-04's "input cut in the
// middle" case is exercised through the same entry as a whole read.
type ReadOptions struct {
	// TruncateAtRow stops after this many data rows (0 = read all). It models a
	// cut input: the read then knows it did not reach the end.
	TruncateAtRow int
	// FailAtRow makes the read fail when it reaches this data row (0 = never).
	FailAtRow int
	// ObserveAttribute names one attribute whose value is recorded per row
	// before the row can be excluded. It exists for a relation-scope rule:
	// uniqueness speaks about every row of the relation, so the value must be
	// observed even from a row the read refuses for its own reason. Empty
	// means no observation is kept.
	ObserveAttribute string
}

// Read reads TSV bytes as rows of the declared Data.
//
// The header is matched to the Data's attributes by symbol or by ID; a column
// the Data does not declare is rejected, and a declared attribute the header
// does not carry is reported. A row's shape, type and key are checked here; the
// Filter and Convert are not applied (they are W2).
func Read(data *semantic.Data, types map[string]semantic.Type, input []byte, opts ReadOptions) (Reading, error) {
	reading := Reading{
		Columns:        []string{},
		Outcomes:       []RowOutcome{},
		Findings:       []Finding{},
		Completeness:   VComplete,
		Order:          "source-order",
		SourceRevision: sourceindex.Fingerprint(input),
		Unchecked: []string{
			"business-validation", "authorization", "reference-targets",
			"nullability-not-declared",
		},
	}
	if len(input) == 0 {
		// An empty input is not "nothing was read": it is readable and empty.
		// The caller sees readRows=0 with completeness=complete, which is
		// different from an unavailable read (N-11). The whole input — zero
		// bytes — was consumed, so the closure assertion holds.
		reading.InputClosed = true
		reading.Unchecked = append(reading.Unchecked, "empty-input")
		return reading, nil
	}

	reader := csv.NewReader(strings.NewReader(string(input)))
	reader.Comma = '\t'
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = false
	records, err := reader.ReadAll()
	if err != nil {
		// A cut or malformed input is not silently a short read. The parse
		// stopped before the end of the bytes, so the closure assertion does
		// not hold, and it names the reason.
		reading.Completeness = VPartial
		reading.InputClosed = false
		reading.InputClosureReason = "input-unreadable:" + err.Error()
		reading.Unchecked = append(reading.Unchecked, "input-unreadable:"+err.Error())
		return reading, nil
	}
	if len(records) == 0 {
		reading.InputClosed = true
		reading.Unchecked = append(reading.Unchecked, "empty-input")
		return reading, nil
	}

	header := append([]string(nil), records[0]...)
	if len(header) > 0 {
		header[0] = strings.TrimPrefix(header[0], "\ufeff")
	}
	columns, headerFindings := matchHeader(data, header)
	reading.Columns = columns
	reading.Findings = append(reading.Findings, headerFindings...)

	keyAttributes, err := keyAttributes(data)
	if err != nil {
		return Reading{}, err
	}
	keyColumns := map[string]int{}
	for _, attribute := range keyAttributes {
		keyColumns[attribute] = columnOf(data, columns, attribute)
	}

	// The relation observation's column. An attribute the header does not
	// carry is already a declared-column-missing finding; the column lookup
	// also verifies the attribute is declared on the Data, which the option's
	// caller must name correctly.
	if opts.ObserveAttribute != "" {
		columnOf(data, columns, opts.ObserveAttribute)
		reading.ObservedAttribute = opts.ObserveAttribute
	}
	observe := func(rowNumber int, cells map[string]Cell, hasCells bool) {
		if opts.ObserveAttribute == "" {
			return
		}
		observation := KeyObservation{Row: rowNumber, HasCells: hasCells}
		if hasCells {
			cell := cells[opts.ObserveAttribute]
			observation.Present = cell.Present
			observation.Value = cell.Raw
		}
		reading.KeyObservations = append(reading.KeyObservations, observation)
	}

	seen := map[string]int{}
	rows := records[1:]
	// The closure assertion starts as "the bytes were all consumed" (ReadAll
	// read the whole input) and a stop below — a reader failure or a cut —
	// revokes it with its reason. A malformed row does not revoke it: the
	// bytes were still read to the end, and that difference from the row
	// verdict is the point of the separate assertion.
	inputClosed := true
	inputClosureReason := ""
	for index, record := range rows {
		if opts.FailAtRow > 0 && index+1 == opts.FailAtRow {
			reading.Completeness = VPartial
			inputClosed = false
			inputClosureReason = fmt.Sprintf("reader-failed-at-row:%d", index+2)
			reading.Unchecked = append(reading.Unchecked, fmt.Sprintf("reader-failed-at-row:%d", index+2))
			break
		}
		if opts.TruncateAtRow > 0 && index == opts.TruncateAtRow {
			reading.Completeness = VPartial
			inputClosed = false
			inputClosureReason = fmt.Sprintf("read-cut-after-row:%d", index+1)
			reading.Unchecked = append(reading.Unchecked, fmt.Sprintf("read-cut-after-row:%d", index+1))
			break
		}
		rowNumber := index + 2 // the header is line 1
		outcome := RowOutcome{Row: rowNumber, Status: OutcomeOK}
		if len(record) != len(header) {
			outcome.Status = OutcomeRejected
			outcome.Codes = append(outcome.Codes, dataimportcheck.CodeFieldCountMismatch)
			// The row's cells were never built, so nothing was observed for
			// the relation rule: the observation says so rather than inventing
			// an absent value.
			observe(rowNumber, nil, false)
			reading.Outcomes = append(reading.Outcomes, outcome)
			continue
		}
		cells := map[string]Cell{}
		for i, value := range record {
			column := header[i]
			attribute, ok := attributeByName(data, strings.TrimSpace(column))
			if !ok {
				continue
			}
			cell := Cell{Present: value != "", Raw: value}
			if !cell.Present {
				outcome.Status = moreSevere(outcome.Status, OutcomeUndecided)
				outcome.Codes = append(outcome.Codes, "cell-absent:"+attribute.Symbol)
			} else if code := shapeCode(types, string(attribute.TypeRef), value); code != "" {
				outcome.Status = OutcomeRejected
				outcome.Codes = append(outcome.Codes, code+":"+attribute.Symbol)
			}
			cells[attribute.Symbol] = cell
		}
		// A key value that is absent or duplicated is a business-key problem,
		// not a row that can be silently dropped (N-02).
		if len(keyAttributes) > 0 {
			parts := make([]string, 0, len(keyAttributes))
			complete := true
			for _, attribute := range keyAttributes {
				cell := cells[attribute]
				if !cell.Present {
					complete = false
					outcome.Status = moreSevere(outcome.Status, OutcomeRejected)
					outcome.Codes = append(outcome.Codes, dataimportcheck.CodeMissingKeyValue+":"+attribute)
					continue
				}
				parts = append(parts, cell.Raw)
			}
			if complete {
				// The fingerprint must be injective: a separator join (a raw
				// "\x1f" between parts) would collide when a cell itself
				// carries the separator — ("a\x1fb","c") and ("a","b\x1fc")
				// would join to the same bytes and one would be read as the
				// other's duplicate. Length-prefixing each part is injective
				// without a second escaping convention.
				var fingerprint strings.Builder
				for _, part := range parts {
					fingerprint.WriteString(strconv.Itoa(len(part)))
					fingerprint.WriteString(":")
					fingerprint.WriteString(part)
				}
				if first, duplicate := seen[fingerprint.String()]; duplicate {
					outcome.Status = moreSevere(outcome.Status, OutcomeRejected)
					outcome.Codes = append(outcome.Codes, dataimportcheck.DuplicateKeyCode(first))
					reading.Counts.DuplicateKeys++
				} else {
					seen[fingerprint.String()] = rowNumber
				}
			}
		}
		outcome.Codes = unique(outcome.Codes)
		reading.Outcomes = append(reading.Outcomes, outcome)
		// The observation happens before the exclusion: a rejected or undecided
		// row's value still entered the relation, so the relation-scope rule
		// sees it even though the row never reaches Rows.
		observe(rowNumber, cells, true)
		if outcome.Status == OutcomeRejected || outcome.Status == OutcomeUndecided {
			continue
		}
		reading.Rows = append(reading.Rows, Row{Row: rowNumber, Cells: cells})
	}
	// The closure assertion holds unless a stop above revoked it.
	reading.InputClosed = inputClosed
	reading.InputClosureReason = inputClosureReason

	reading.Counts.InputRows = len(rows)
	for _, outcome := range reading.Outcomes {
		switch outcome.Status {
		case OutcomeOK:
			reading.Counts.Accepted++
		case OutcomeUndecided:
			reading.Counts.Undecided++
		case OutcomeRejected:
			reading.Counts.Rejected++
		}
	}
	for _, finding := range reading.Findings {
		if finding.Row == 0 {
			reading.Completeness = VPartial
		}
	}
	if opts.TruncateAtRow > 0 && reading.Completeness == VComplete {
		reading.Completeness = VPartial
	}
	sort.SliceStable(reading.Outcomes, func(i, j int) bool { return reading.Outcomes[i].Row < reading.Outcomes[j].Row })
	return reading, nil
}

// ColumnOf reports the header index of an attribute, or -1.
func ColumnOf(reading Reading, data *semantic.Data, attribute string) int {
	return columnOf(data, reading.Columns, attribute)
}

// matchHeader resolves each header column to a declared attribute. It rejects
// an unknown column and a duplicate column instead of guessing which one the
// writer meant.
func matchHeader(data *semantic.Data, header []string) ([]string, []Finding) {
	var findings []Finding
	columns := make([]string, len(header))
	seen := map[string]bool{}
	for i, raw := range header {
		name := strings.TrimSpace(raw)
		attribute, ok := attributeByName(data, name)
		if !ok {
			findings = append(findings, Finding{Column: name, Code: dataimportcheck.CodeUnknownColumn})
			continue
		}
		if seen[attribute.Symbol] {
			findings = append(findings, Finding{Column: name, Code: dataimportcheck.CodeDuplicateColumn})
			continue
		}
		seen[attribute.Symbol] = true
		columns[i] = attribute.Symbol
	}
	for _, attribute := range data.Attributes {
		if !seen[attribute.Symbol] {
			findings = append(findings, Finding{Column: attribute.Symbol, Code: dataimportcheck.CodeDeclaredColumnMissing})
		}
	}
	return columns, findings
}

// columnOf finds the header index for one attribute symbol.
func columnOf(data *semantic.Data, columns []string, attribute string) int {
	for i, column := range columns {
		if column == attribute {
			return i
		}
	}
	return -1
}

func attributeByName(data *semantic.Data, name string) (semantic.Attribute, bool) {
	for _, attribute := range data.Attributes {
		if attribute.Symbol == name || string(attribute.ID) == name {
			return attribute, true
		}
	}
	return semantic.Attribute{}, false
}

// keyAttributes names the attributes of the Data's identifying key. The read has
// no Persistence Mapping, so several candidate keys are ambiguous and the read is
// refused rather than checking duplicates against one picked by order.
func keyAttributes(data *semantic.Data) ([]string, error) {
	ids, err := operations.RecordKey(*data, persistence.Mapping{})
	if err != nil {
		return nil, err
	}
	var out []string
	for _, id := range ids {
		name := strings.TrimPrefix(string(id), string(data.ID)+".")
		for _, attribute := range data.Attributes {
			if string(attribute.ID) == string(id) {
				name = attribute.Symbol
				break
			}
		}
		out = append(out, name)
	}
	return out, nil
}

// shapeCode returns a finding code when a present cell does not fit the type,
// or "" when it fits or the type's text form is open. It never returns the
// value.
func shapeCode(types map[string]semantic.Type, typeRef, value string) string {
	switch rootType(types, typeRef) {
	case "std.integer":
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return dataimportcheck.CodeTypeMismatch
		}
	case "std.decimal", "std.money":
		if !isDecimal(value) {
			return dataimportcheck.CodeTypeMismatch
		}
	case "std.boolean":
		if value != "true" && value != "false" {
			return dataimportcheck.CodeTypeMismatch
		}
	case "std.date":
		if _, err := time.Parse("2006-01-02", value); err != nil {
			return dataimportcheck.CodeTypeMismatch
		}
	case "std.datetime":
		if _, err := time.Parse(time.RFC3339, value); err != nil {
			return dataimportcheck.CodeTypeMismatch
		}
	case "std.time":
		if _, err := time.Parse("15:04:05", value); err != nil {
			return dataimportcheck.CodeTypeMismatch
		}
	case "std.json":
		if !jsonValid(value) {
			return dataimportcheck.CodeTypeMismatch
		}
	}
	return ""
}

// rootType follows an alias chain to its primitive type.
func rootType(types map[string]semantic.Type, id string) string {
	seen := map[string]bool{}
	for !seen[id] {
		seen[id] = true
		t, ok := types[id]
		if !ok || t.Kind == semantic.TypePrimitive || string(t.Underlying) == "" {
			return id
		}
		id = string(t.Underlying)
	}
	return id
}

// TypesOf collects the World's type declarations by ID.
func TypesOf(ns []semantic.Namespace) map[string]semantic.Type {
	out := map[string]semantic.Type{}
	for _, namespace := range ns {
		for _, t := range namespace.Types {
			out[string(t.ID)] = t
		}
	}
	return out
}

// isDecimal accepts digits with an optional minus sign and fraction and rejects
// exponent notation and NaN/Inf tokens: "1e3" is a different claim from "1000".
func isDecimal(text string) bool {
	digits := text
	if strings.HasPrefix(digits, "-") {
		digits = digits[1:]
	}
	seenDigit, seenPoint, fraction := false, false, 0
	for i := 0; i < len(digits); i++ {
		c := digits[i]
		switch {
		case c >= '0' && c <= '9':
			seenDigit = true
			if seenPoint {
				fraction++
			}
		case c == '.' && !seenPoint && seenDigit:
			seenPoint = true
		default:
			return false
		}
	}
	return seenDigit && !(seenPoint && fraction == 0)
}

func jsonValid(text string) bool {
	return json.Valid([]byte(text))
}

func moreSevere(current, candidate Outcome) Outcome {
	rank := map[Outcome]int{OutcomeOK: 0, OutcomeFiltered: 1, OutcomeUndecided: 2, OutcomeRejected: 3}
	if rank[candidate] > rank[current] {
		return candidate
	}
	return current
}

func unique(values []string) []string {
	if len(values) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

// readFrom is kept so callers can read from a stream without a byte digest when
// they do not need one. It is not used by the fixed slice.
func readFrom(reader io.Reader) ([]byte, error) {
	return io.ReadAll(reader)
}
