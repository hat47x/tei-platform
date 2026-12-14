// Package etlbatchslice is the reference implementation of the first vertical
// ETL/Batch slice (#4410, design ・ゑｽｧ12 and ・ゑｽｧ14 W1/W2/W3/W5).
//
// It reads a fixed TSV as typed rows declared by one semantic.Data, applies one
// Filter, one Convert and one Aggregate, and writes a deterministic summary
// file plus a run record and a manifest. It never writes a database, calls an
// external API, or sends a message: the only side effect is the files it is
// asked to publish.
//
// It is a reference implementation, not a product package. A PASS here is not
// the acceptance of a business meaning, not a claim about a real database, and
// not proof that a Consumer read the output.
package etlbatchslice

import (
	"fmt"
	"strings"

	"tei/internal/ir"
	"tei/internal/runlog"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	dataimportcheck "tei/tools/reference-data-import-check"
)

const (
	// SchemaVersion identifies the JSON shapes this package emits.
	SchemaVersion = "tei.reference.etl-batch-slice/v0"

	// RulesVersion identifies the three operations and their declared order.
	// A change to the Filter, the Convert or the Aggregate changes it, so a
	// recorded digest can be traced back to the rules that produced it.
	RulesVersion = "etl-first-slice-rules/v0"

	// DefaultDataID is the Data declaration the fixed input is read through.
	DefaultDataID = "etl.order_row"

	// RateDataID is the Data declaration the conversion table is read through.
	RateDataID = "etl.rate_row"
)

// Verdict is the whole-run answer. It deliberately has no "success": a run is
// complete only when every input row was read and decided, and a partial run is
// never rounded up to a complete one (N-10).
type Verdict string

const (
	// VComplete means every row was read, every kept row was decided, and the
	// summary was published.
	VComplete Verdict = "complete"
	// VPartial means some rows were rejected or undecided, or the input could
	// not be read to its end. No summary is published.
	VPartial Verdict = "partial"
	// VUnavailable means the input could not be read at all. It is not an
	// empty input: an empty input is complete with zero rows (N-11).
	VUnavailable Verdict = "unavailable"
)

// Outcome is one row's fate. `filtered` is a business decision the Filter made,
// not a data-quality failure; `undecided` and `rejected` are not successful
// rows.
type Outcome string

const (
	// OutcomeOK is a row that passed the Filter and the Convert.
	OutcomeOK Outcome = "ok"
	// OutcomeFiltered is a well-formed row the Filter excluded.
	OutcomeFiltered Outcome = "filtered"
	// OutcomeUndecided is a row whose Filter or Convert input is absent. It is
	// not silently dropped and not counted as a zero.
	OutcomeUndecided Outcome = "undecided"
	// OutcomeRejected is a row that failed the declared shape or the Convert.
	OutcomeRejected Outcome = "rejected"
)

// RowOutcome locates a row and names its reason codes. It carries no cell value:
// a rejected row's value never leaves the reader (design ・ゑｽｧW1).
type RowOutcome struct {
	Row    int      `json:"row"`
	Status Outcome  `json:"status"`
	Codes  []string `json:"codes,omitempty"`
}

// Finding locates a problem in the header or in one row without carrying the
// value that caused it.
// Finding locates a problem in the header or in one row without carrying the
// value that caused it.
//
// It is the read check's own type, not a second one: tools/reference-data-import-check
// already defines a Finding and the vocabulary of codes a reader branches on,
// and this slice reads the same kind of file. Declaring a parallel type here
// would let the two drift, so the alias keeps one shape and one code set.
type Finding = dataimportcheck.Finding

// Cell is one read value. Present distinguishes "the TSV cell was empty" from
// "the value was the empty string": a TSV cell has no way to spell the latter,
// and the reader does not pretend it does.
type Cell struct {
	Present bool
	Raw     string
}

// Row is one typed read row keyed by attribute symbol.
type Row struct {
	Row   int
	Cells map[string]Cell
}

// Cell returns the cell for an attribute symbol.
func (r Row) Cell(attribute string) Cell {
	return r.Cells[attribute]
}

// Groups are the aggregate's rows, sorted by group key.
type Group struct {
	Key      string `json:"key"`
	Quantity int64  `json:"quantity"`
	// AmountJPY is the exact sum rendered at the contract's scale. It is a
	// string so a decimal never round-trips through binary floating point.
	AmountJPY string `json:"amountJpy"`
}

// Counts are kept apart so a caller never reads "no rows in the summary" as
// "no rows were read".
type Counts struct {
	InputRows     int `json:"inputRows"`
	Accepted      int `json:"accepted"`
	Filtered      int `json:"filtered"`
	Undecided     int `json:"undecided"`
	Rejected      int `json:"rejected"`
	Groups        int `json:"groups"`
	DuplicateKeys int `json:"duplicateKeys"`
}

// Contract declares the meaning of the slice. It is a value with one Filter,
// one Convert and one Aggregate: adding a second operator of the same kind is
// what the design forbids, so the type cannot express it.
type Contract struct {
	// DataID names the semantic.Data the input rows are read through.
	DataID    string
	Filter    Filter
	Convert   Convert
	Aggregate Aggregate
	Output    Output
}

// Filter keeps rows whose attribute equals Value. An absent attribute is
// undecided under three-valued logic; it is not excluded as if it were false.
type Filter struct {
	Attribute string
	Value     string
}

// Convert turns a row amount into JPY. The product order is fixed:
// quantity ・・・unit_price ・・・rate. No row-level rounding happens: the exact
// rational is carried into the aggregate and rounded once when rendered.
//
// The rate table is declared data with its own Source revision and business
// period (see RateTable), not a Go literal, so a run records which bytes
// converted its amounts.
type Convert struct {
	QuantityAttribute string
	AmountAttribute   string
	CurrencyAttribute string
	Rates             RateTable
	Scale             int
}

// Aggregate groups decided rows by one attribute and sums quantity and amount.
type Aggregate struct {
	GroupAttribute string
}

// Output declares the deterministic summary file.
type Output struct {
	FileName string
	// Columns is the declared header order. It is written, and compared, so a
	// silent column reorder is a visible change.
	Columns []string
}

// ContractSpec is the fixed part of the contract: which attributes the three
// operations read, and the output shape. The rate table is supplied separately
// because it is read from declared data at run time and carries the run's
// business period.
type ContractSpec struct {
	DataID    string
	Filter    Filter
	Aggregate Aggregate
	Output    Output
	// Convert names the attributes; its Rates field is filled per run.
	Convert Convert
}

// DefaultContract returns the fixed contract of examples/etl-first-slice.
func DefaultContract(rates RateTable) Contract {
	contract := DefaultContractSpec()
	contract.Convert.Rates = rates
	return contract
}

// DefaultContractSpec is the contract without a rate table.
func DefaultContractSpec() Contract {
	return Contract{
		DataID: DefaultDataID,
		Filter: Filter{Attribute: "status", Value: "accepted"},
		Convert: Convert{
			QuantityAttribute: "quantity",
			AmountAttribute:   "unit_price",
			CurrencyAttribute: "currency",
			Scale:             3,
		},
		Aggregate: Aggregate{GroupAttribute: "customer"},
		Output: Output{
			FileName: "order-summary.tsv",
			Columns:  []string{"customer", "quantity", "amount_jpy"},
		},
	}
}

// DefaultRateOptions is the business period the fixed example applies. It is a
// declared input, not the wall clock: 2026-04 is the period the fixed input's
// amounts are converted in.
func DefaultRateOptions() RateOptions {
	return RateOptions{BaseCurrency: "JPY", FiscalYear: 2026, MonthSequence: 4}
}

// InputRevision is the one revision every published member is bound to. It
// covers the input bytes, the meaning the bytes were read through, the
// conversion table and the rules, so a member produced under another revision
// cannot be listed beside this one.
func InputRevision(inputDigest, meaningRevision, ratesVersion, rulesVersion string) string {
	return sourceindex.Fingerprint([]byte(
		"tei.reference.etl-batch-slice/input/v0\n" +
			inputDigest + "\n" + meaningRevision + "\n" + ratesVersion + "\n" + rulesVersion))
}

// RunKey reuses the runlog identity rule instead of inventing a second one.
func RunKey(planID, inputRevision string) string {
	return runlog.RunKey(planID, []string{inputRevision})
}

// StartDecision is the start/resume decision for a run that has no journal yet.
// It is still taken through runlog.Decide so the attempt and fence values come
// from the one rule that defines them.
func StartDecision() runlog.Decision {
	return runlog.Decide("", runlog.Record{}, false)
}

// startOrResumeDecision decides whether this attempt may start, resume, or must
// be refused (#4411 W7, design §9.2).
//
// Without -resume-journal there is no history to consult and the answer is the
// unconditional start decision, exactly as runs have always decided. With it,
// the journal's last record for this run's key is read through
// DecideResumeFromJournal: the recorded versions are compared with the ones
// this attempt would read, and a mismatch is a refusal naming the failed
// condition — never a silent restart.
//
// The compared versions are the ones both sides know at the same moment: the
// plan half is the meaning revision of the declarations, and the source half is
// the digest of the input bytes — the same value the read records as its source
// revision and the journal carries. Comparing the input revision (the compound
// hash over bytes, meaning, rates and rules) against a recorded source revision
// would compare two different quantities and refuse every resume.
//
// The request does not claim an attempt or fence: a fresh process cannot prove
// the recorded attempt's fencing (design §9.2; shared-host fencing is #4194
// W8), so a resume of a recorded attempt is refused naming attempt-fence until
// that proof exists. The refusal is the honest answer, not a wiring gap.
func startOrResumeDecision(request Request, meaningRevision, inputDigest, inputRevision string) (runlog.Decision, resumeNoteValue, error) {
	if strings.TrimSpace(request.ResumeJournal) == "" || !request.Resume {
		return StartDecision(), resumeNoteValue{}, nil
	}
	req := ResumeRequest{
		// The batch slice is a deterministic transformation with no external
		// effect: a repeat over the same versions produces the same output
		// digest (design §9.1's first class). A batch that sends mail is a
		// different batch with a different class, and this decision would not
		// be the right one for it.
		Class:   ClassPureConversion,
		Version: Version{Plan: meaningRevision, Source: inputDigest},
	}
	// Read the journal once so the resume decision can take the lookup path
	// when the checkpoint's record carries unresolved steps (#4411 W7's
	// receipt lookup). The two entries must keep answering the same question:
	// DecideResumeFromJournal is the plain path and DecideResumeWithLookup is
	// the one that consults the caller's observations, both over this same
	// record.
	last, found, err := runlog.File{Path: request.ResumeJournal}.Last(RunKey(PlanID, inputRevision))
	if err != nil {
		return runlog.Decision{}, resumeNoteValue{}, err
	}
	runKey := RunKey(PlanID, inputRevision)
	req.RunKey = runKey
	req.Found = found
	req.RecordedRunKey = last.RunKey
	req.RecordedStatus = last.Status
	req.RecordedAttempt = last.Attempt
	req.RecordedFenceEpoch = last.FenceEpoch
	req.RecordedUnresolved = last.Unresolved
	req.RecordedVersion = JournalVersion(last)

	var decision ResumeDecision
	if len(req.RecordedUnresolved) > 0 {
		decision = DecideResumeWithLookup(req, request.EffectLookup)
	} else {
		decision = DecideResume(req)
	}
	if decision.Action == runlog.Refuse {
		return runlog.Decision{}, resumeNoteValue{}, fmt.Errorf("resume refused: %s (failed: %v)",
			decision.Reason, decision.FailedConditions)
	}
	// Run consumes the attempt identity from the record and the decision's
	// own claim (effect state and lookup requirement) from the note, so the
	// published run says both "which attempt" and "how safe is a resume".
	return runlog.Decision{
			Action:     decision.Action,
			Attempt:    decision.Attempt,
			FenceEpoch: decision.FenceEpoch,
			Reason:     decision.Reason,
		}, resumeNoteValue{
			EffectState:    decision.EffectState,
			LookupRequired: decision.LookupRequired,
			Unchecked:      notComparedEntries(decision.NotCompared),
		}, nil
}

// notComparedEntries renders the decision's not-compared conditions as the
// record's unchecked entries, so "the decision could not compare this" survives
// into the published run instead of only in memory.
func notComparedEntries(conditions []string) []string {
	if len(conditions) == 0 {
		return nil
	}
	out := make([]string, 0, len(conditions))
	for _, condition := range conditions {
		out = append(out, "resume-not-compared:"+condition)
	}
	return out
}

// DigestOf is the one digest function the slice uses for file bytes. Keeping it
// exported means the CLI entry and the tests compare the same value instead of
// two hash calls that could drift apart.
func DigestOf(content []byte) string {
	return sourceindex.Fingerprint(content)
}

// ErrUnsupported reports a conversion the contract does not declare. It is
// returned instead of substituting a zero or an empty string.
type ErrUnsupported struct {
	What   string
	Detail string
}

func (e *ErrUnsupported) Error() string {
	if e.Detail == "" {
		return "unsupported: " + e.What
	}
	return fmt.Sprintf("unsupported: %s: %s", e.What, e.Detail)
}

// DataOf finds one Data declaration in the loaded World. Reading through the
// declaration is the point: the header is checked against it instead of a
// second column list kept beside the code.
func DataOf(world ir.World, id string) (*semantic.Data, error) {
	for _, ns := range world.Semantics {
		for i := range ns.Data {
			if string(ns.Data[i].ID) == id {
				data := ns.Data[i]
				return &data, nil
			}
		}
	}
	return nil, fmt.Errorf("Data %q is not defined", id)
}
