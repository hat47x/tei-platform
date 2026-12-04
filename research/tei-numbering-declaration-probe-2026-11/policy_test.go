package numberingprobe_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/failure"
	"tei/internal/numbering"
	numberingprobe "tei/research/tei-numbering-declaration-probe-2026-11"
)

// The expectations in this file are written from the declaration, not from the
// implementation: each case states what a reader of the numbering declaration would
// predict, and the test compares that with what the package returns.

func mustResolve(t *testing.T, declaration numberingprobe.Declaration) numberingprobe.Contract {
	t.Helper()
	contract, err := numberingprobe.Resolve(declaration)
	if err != nil {
		t.Fatalf("resolve %+v: %v", declaration, err)
	}
	return contract
}

// TestExhaustionIsABusinessRefusal checks that a full counter is reported as a
// business rejection with its own reason, and that the counter does not advance.
func TestExhaustionIsABusinessRefusal(t *testing.T) {
	contract := mustResolve(t, numberingprobe.Declaration{
		Rule:   "order-number",
		Digits: 2,
		Reset:  numberingprobe.ResetNever,
		Gaps:   numberingprobe.GapsNotAllowed,
	})
	businessDate := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)

	_, state, err := contract.Next(numbering.State{Current: 99}, businessDate)
	var exhausted *numberingprobe.Exhausted
	if !errors.As(err, &exhausted) {
		t.Fatalf("a full counter was not reported as exhaustion: %v", err)
	}
	if exhausted.FailureCode() != "sequence-exhausted" {
		t.Fatalf("reason=%q", exhausted.FailureCode())
	}
	if state.Current != 99 {
		t.Fatalf("the counter moved to %d on a refusal", state.Current)
	}
	// The same refusal has to read as a business rejection through the shared
	// failure contract, not as a technical failure.
	var asFailure failure.Failure = exhausted
	if asFailure.Kind() != failure.BusinessRejection {
		t.Fatalf("kind=%q", asFailure.Kind())
	}
	if asFailure.Retryable() != failure.NotRetryable {
		t.Fatalf("retry=%q", asFailure.Retryable())
	}
	if asFailure.HasEffectUnknown() {
		t.Fatal("a refusal that changed nothing reported an unknown effect")
	}
}

// TestWrappingIsNotOffered checks that a declaration cannot ask for the counter to
// wrap to 1: wrapping reissues numbers that are already used.
func TestWrappingIsNotOffered(t *testing.T) {
	contract := mustResolve(t, numberingprobe.Declaration{
		Rule:   "order-number",
		Digits: 1,
		Reset:  numberingprobe.ResetNever,
		Gaps:   numberingprobe.GapsAllowed,
	})
	if _, _, err := contract.Next(numbering.State{Current: 9}, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)); err == nil {
		t.Fatal("the counter wrapped instead of refusing")
	}
}

// TestResetRestartsAtThePeriodBoundary checks the restart for all four choices at the
// boundary a reader would pick: the last day of one period and the first day of
// the next.
func TestResetRestartsAtThePeriodBoundary(t *testing.T) {
	cases := []struct {
		reset  numberingprobe.Reset
		before time.Time
		after  time.Time
	}{
		{numberingprobe.ResetYearly, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
		{numberingprobe.ResetMonthly, time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC), time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)},
		{numberingprobe.ResetDaily, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)},
	}
	for _, testCase := range cases {
		contract := mustResolve(t, numberingprobe.Declaration{
			Rule:   "order-number",
			Digits: 3,
			Reset:  testCase.reset,
			Gaps:   numberingprobe.GapsAllowed,
		})
		store := numbering.NewMemoryCounterStore()
		prepared, err := numberingprobe.Prepare(contract, store)
		if err != nil {
			t.Fatalf("%s: prepare: %v", testCase.reset, err)
		}
		// The last period issues 5, so the next period has to start at 1 and not at 6.
		beforeKey, err := contract.StoreKey(testCase.before)
		if err != nil {
			t.Fatalf("%s: key: %v", testCase.reset, err)
		}
		if err := store.Save(context.Background(), beforeKey, 0, numbering.State{Current: 5}); err != nil {
			t.Fatalf("%s: seed: %v", testCase.reset, err)
		}
		beforeDate := testCase.before
		issue, err := prepared.Issue(context.Background(), beforeDate)
		if err != nil {
			t.Fatalf("%s: first period issue: %v", testCase.reset, err)
		}
		if issue.Number() != "006" {
			t.Fatalf("%s: last period number=%q want 006", testCase.reset, issue.Number())
		}
		if err := issue.Commit(); err != nil {
			t.Fatalf("%s: commit: %v", testCase.reset, err)
		}
		issue, err = prepared.Issue(context.Background(), testCase.after)
		if err != nil {
			t.Fatalf("%s: next period issue: %v", testCase.reset, err)
		}
		if issue.Number() != "001" {
			t.Fatalf("%s: the counter did not restart: %q want 001", testCase.reset, issue.Number())
		}
	}
}

// TestResetNeverDoesNotRestart checks that a rule without a restart keeps counting
// across the same boundaries the other choices restart at.
func TestResetNeverDoesNotRestart(t *testing.T) {
	contract := mustResolve(t, numberingprobe.Declaration{
		Rule:   "order-number",
		Digits: 3,
		Reset:  numberingprobe.ResetNever,
		Gaps:   numberingprobe.GapsAllowed,
	})
	store := numbering.NewMemoryCounterStore()
	prepared, err := numberingprobe.Prepare(contract, store)
	if err != nil {
		t.Fatal(err)
	}
	first := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	issue, err := prepared.Issue(context.Background(), first)
	if err != nil {
		t.Fatal(err)
	}
	if issue.Number() != "001" {
		t.Fatalf("first=%q", issue.Number())
	}
	if err := issue.Commit(); err != nil {
		t.Fatal(err)
	}
	// A year later the same row is used, so the count continues.
	next := time.Date(2027, 12, 31, 0, 0, 0, 0, time.UTC)
	issue, err = prepared.Issue(context.Background(), next)
	if err != nil {
		t.Fatal(err)
	}
	if issue.Number() != "002" {
		t.Fatalf("the counter restarted without a reset: %q", issue.Number())
	}
}

// TestDatePartComesFromTheOperationDate checks that the date in the number is the
// business date the operation carries, not a clock reading.
func TestDatePartComesFromTheOperationDate(t *testing.T) {
	contract := mustResolve(t, numberingprobe.Declaration{
		Rule:     "invoice-number",
		Digits:   3,
		Prefix:   "INV-",
		DatePart: numberingprobe.DatePartMonth,
		Reset:    numberingprobe.ResetMonthly,
		Gaps:     numberingprobe.GapsAllowed,
	})
	store := numbering.NewMemoryCounterStore()
	prepared, err := numberingprobe.Prepare(contract, store)
	if err != nil {
		t.Fatal(err)
	}
	// The year 2026 and the month 11 are deliberately different from the clock the
	// test machine runs at: if the package read a clock, the expectation below would
	// not hold.
	businessDate := time.Date(2026, 11, 24, 23, 59, 0, 0, time.UTC)
	issue, err := prepared.Issue(context.Background(), businessDate)
	if err != nil {
		t.Fatal(err)
	}
	if issue.Number() != "INV-202611001" {
		t.Fatalf("number=%q want INV-202611001", issue.Number())
	}
	if err := issue.Commit(); err != nil {
		t.Fatal(err)
	}
	// Two numbers issued for one operation use the same business date, so the date
	// part is identical even if the wall clock crossed midnight between them.
	second, err := prepared.Issue(context.Background(), businessDate)
	if err != nil {
		t.Fatal(err)
	}
	if second.Number() != "INV-202611002" {
		t.Fatalf("second=%q", second.Number())
	}
}

// TestGapAllowedKeepsTheNumberAfterAFailure checks the behaviour a reader of
// "gaps: allowed" would expect: a business operation that cannot use the number
// leaves it consumed.
func TestGapAllowedKeepsTheNumberAfterAFailure(t *testing.T) {
	contract := mustResolve(t, numberingprobe.Declaration{
		Rule:   "order-number",
		Digits: 3,
		Reset:  numberingprobe.ResetNever,
		Gaps:   numberingprobe.GapsAllowed,
	})
	store := numbering.NewMemoryCounterStore()
	prepared, err := numberingprobe.Prepare(contract, store)
	if err != nil {
		t.Fatal(err)
	}
	if !prepared.OwnTransaction {
		t.Fatal("a declaration that allows a gap did not require its own transaction")
	}
	businessDate := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	issue, err := prepared.Issue(context.Background(), businessDate)
	if err != nil {
		t.Fatal(err)
	}
	if issue.Number() != "001" {
		t.Fatalf("first=%q", issue.Number())
	}
	// The business operation fails; the declaration allowed the gap, so the caller
	// does not release the number.
	if err := issue.Commit(); err != nil {
		t.Fatal(err)
	}
	after, _, err := store.Load(context.Background(), contract.Rule)
	if err != nil {
		t.Fatal(err)
	}
	if after.Current != 1 {
		t.Fatalf("the counter is at %d; a gap the declaration allowed was not kept", after.Current)
	}
	next, err := prepared.Issue(context.Background(), businessDate)
	if err != nil {
		t.Fatal(err)
	}
	if next.Number() != "002" {
		t.Fatalf("the number after a gap=%q want 002", next.Number())
	}
}

// TestGapNotAllowedReleasesTheNumber checks the other side: a business operation
// that fails returns the counter, so no gap is left when nothing moved in between.
func TestPeriodRowSelectionCannotAuthorizeIssuanceOutsideTheBusinessTransaction(t *testing.T) {
	contract, err := numberingprobe.ResolveUnder(
		numberingprobe.Declaration{Rule: "order-number", Digits: 3, Reset: numberingprobe.ResetNever, Gaps: numberingprobe.GapsNotAllowed},
		numberingprobe.StyleSet{Name: "postgres", Counter: numberingprobe.CounterPeriodRow},
	)
	if err != nil {
		t.Fatal(err)
	}
	store := numbering.NewMemoryCounterStore()
	if _, err := numberingprobe.Prepare(contract, store); err == nil {
		t.Fatal("accepted an independent store for a no-gap declaration")
	}
	attempt := numberingprobe.Prepared{Contract: contract, Store: store}
	if _, err := attempt.Issue(context.Background(), time.Time{}); err == nil {
		t.Fatal("issued a number without sharing the caller's transaction")
	}
}

func TestCompensationProbeReleasesTheNumberWhenThereIsNoCompetitor(t *testing.T) {
	contract := mustResolve(t, numberingprobe.Declaration{
		Rule:   "order-number",
		Digits: 3,
		Reset:  numberingprobe.ResetNever,
		Gaps:   numberingprobe.GapsNotAllowed,
	})
	store := numbering.NewMemoryCounterStore()
	prepared, err := numberingprobe.PrepareCompensationProbe(contract, store)
	if err != nil {
		t.Fatal(err)
	}
	if prepared.OwnTransaction {
		t.Fatal("a declaration that does not allow a gap required its own transaction")
	}
	businessDate := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	issue, err := prepared.Issue(context.Background(), businessDate)
	if err != nil {
		t.Fatal(err)
	}
	if issue.Number() != "001" {
		t.Fatalf("first=%q", issue.Number())
	}
	if err := issue.Release(context.Background()); err != nil {
		t.Fatal(err)
	}
	after, _, err := store.Load(context.Background(), contract.Rule)
	if err != nil {
		t.Fatal(err)
	}
	if after.Current != 0 {
		t.Fatalf("the counter is at %d; a gap the declaration refused was left", after.Current)
	}
	// The next caller gets the number the failed operation returned.
	next, err := prepared.Issue(context.Background(), businessDate)
	if err != nil {
		t.Fatal(err)
	}
	if next.Number() != "001" {
		t.Fatalf("the returned number was not reused: %q want 001", next.Number())
	}
}

// TestReleaseRefusesWhenTheCounterMovedOn checks the limit of the compensation: a
// write-back that would overwrite another caller's number is refused. The declaration
// that refuses gaps therefore still leaves one when a concurrent issue happens
// between the issue and the release.
func TestReleaseRefusesWhenTheCounterMovedOn(t *testing.T) {
	contract := mustResolve(t, numberingprobe.Declaration{
		Rule:   "order-number",
		Digits: 3,
		Reset:  numberingprobe.ResetNever,
		Gaps:   numberingprobe.GapsNotAllowed,
	})
	store := numbering.NewMemoryCounterStore()
	prepared, err := numberingprobe.PrepareCompensationProbe(contract, store)
	if err != nil {
		t.Fatal(err)
	}
	businessDate := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	first, err := prepared.Issue(context.Background(), businessDate)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prepared.Issue(context.Background(), businessDate); err != nil {
		t.Fatal(err)
	}
	releaseErr := first.Release(context.Background())
	if releaseErr == nil {
		t.Fatal("a release overwrote a counter that had moved on")
	}
	if !errors.Is(releaseErr, numbering.ErrNumberingConflict) {
		t.Fatalf("the refusal is not the counter conflict: %v", releaseErr)
	}
}

// TestMissingDeclarationIsRefusedBeforeAnIssuance checks that a design that leaves
// gaps or reset unstated is refused when it is read, not when a number is wanted.
func TestMissingDeclarationIsRefusedBeforeAnIssuance(t *testing.T) {
	if _, err := numberingprobe.Resolve(numberingprobe.Declaration{Rule: "order-number", Digits: 3, Gaps: numberingprobe.GapsAllowed}); err == nil {
		t.Fatal("a declaration with no reset was accepted")
	}
	if _, err := numberingprobe.Resolve(numberingprobe.Declaration{Rule: "order-number", Digits: 3, Reset: numberingprobe.ResetNever}); err == nil {
		t.Fatal("a declaration with no gaps policy was accepted")
	}
}

// TestStyleSetCannotSupplyBusinessMeaning checks that resolving under a style set
// still refuses a declaration that leaves gaps or reset unstated: the set chooses
// how the counter is kept, not whether numbers may go missing or when they restart.
func TestStyleSetCannotSupplyBusinessMeaning(t *testing.T) {
	set := numberingprobe.StyleSet{Name: "sales-standard", Counter: numberingprobe.CounterPeriodRow}
	for name, declaration := range map[string]numberingprobe.Declaration{
		"no reset": {Rule: "order-number", Digits: 3, Gaps: numberingprobe.GapsNotAllowed},
		"no gaps":  {Rule: "order-number", Digits: 3, Reset: numberingprobe.ResetYearly},
		"neither":  {Rule: "order-number", Digits: 3},
	} {
		if _, err := numberingprobe.ResolveUnder(declaration, set); err == nil {
			t.Errorf("%s: the style set filled in business meaning", name)
		}
	}
}

// TestStyleSetChoosesOnlyTheRealization checks that the resolved contract keeps the
// declaration's answers and names the set and the realization it was resolved under.
func TestStyleSetChoosesOnlyTheRealization(t *testing.T) {
	declaration := numberingprobe.Declaration{Rule: "order-number", Digits: 4, Reset: numberingprobe.ResetYearly, Gaps: numberingprobe.GapsNotAllowed}
	contract, err := numberingprobe.ResolveUnder(declaration, numberingprobe.StyleSet{Name: "sales-standard", Counter: numberingprobe.CounterPeriodRow})
	if err != nil {
		t.Fatal(err)
	}
	if contract.Reset != numberingprobe.ResetYearly || contract.Gaps != numberingprobe.GapsNotAllowed {
		t.Fatalf("the declaration's answers changed: %+v", contract)
	}
	if contract.StyleSet != "sales-standard" || contract.Realization != numberingprobe.CounterPeriodRow {
		t.Fatalf("the contract does not name the set and realization it used: %+v", contract)
	}
	for name, set := range map[string]numberingprobe.StyleSet{
		"unnamed":             {Counter: numberingprobe.CounterPeriodRow},
		"no realization":      {Name: "sales-standard"},
		"unknown realization": {Name: "sales-standard", Counter: "hi-lo"},
	} {
		if _, err := numberingprobe.ResolveUnder(declaration, set); err == nil {
			t.Errorf("%s: the style set was accepted", name)
		}
	}
}

// TestRealizationThatCannotJoinIsUnsupported checks the design-time refusal: a
// sequence advances outside the business transaction, so it can realize
// gaps: allowed but not gaps: not-allowed. The refusal comes at resolution, not as
// a compensation at runtime.
func TestRealizationThatCannotJoinIsUnsupported(t *testing.T) {
	sequence := numberingprobe.StyleSet{Name: "sequence-backed", Counter: numberingprobe.CounterSequence}
	notAllowed := numberingprobe.Declaration{Rule: "order-number", Digits: 4, Reset: numberingprobe.ResetNever, Gaps: numberingprobe.GapsNotAllowed}
	if _, err := numberingprobe.ResolveUnder(notAllowed, sequence); err == nil {
		t.Fatal("gaps: not-allowed was accepted with a counter that cannot join the business transaction")
	}
	allowed := notAllowed
	allowed.Gaps = numberingprobe.GapsAllowed
	contract, err := numberingprobe.ResolveUnder(allowed, sequence)
	if err != nil {
		t.Fatal(err)
	}
	if !contract.GapsRequiresOwnTransaction() || contract.Realization != numberingprobe.CounterSequence {
		t.Fatalf("contract = %+v", contract)
	}
}

// TestNumberWidthIsComparable checks that a design can compare the number's width with
// a storage declaration before issuing one.
func TestNumberWidthIsComparable(t *testing.T) {
	businessDate := time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		contract numberingprobe.Contract
		width    int
		shape    string
	}{
		{
			contract: mustResolve(t, numberingprobe.Declaration{Rule: "a", Digits: 5, Reset: numberingprobe.ResetNever, Gaps: numberingprobe.GapsNotAllowed}),
			width:    5,
			shape:    "<5 digits>",
		},
		{
			contract: mustResolve(t, numberingprobe.Declaration{Rule: "b", Digits: 3, Prefix: "ORD-", DatePart: numberingprobe.DatePartMonth, Reset: numberingprobe.ResetMonthly, Gaps: numberingprobe.GapsAllowed}),
			width:    13,
			shape:    "ORD-202611<3 digits>",
		},
		{
			contract: mustResolve(t, numberingprobe.Declaration{Rule: "c", Digits: 4, Prefix: "J", DatePart: numberingprobe.DatePartDay, Reset: numberingprobe.ResetDaily, Gaps: numberingprobe.GapsNotAllowed}),
			width:    13,
			shape:    "J20261124<4 digits>",
		},
	}
	for _, testCase := range cases {
		if got := testCase.contract.NumberWidth(); got != testCase.width {
			t.Fatalf("rule %q width=%d want %d", testCase.contract.Rule, got, testCase.width)
		}
		shape, err := testCase.contract.Shape(businessDate)
		if err != nil {
			t.Fatalf("rule %q shape: %v", testCase.contract.Rule, err)
		}
		if shape != testCase.shape {
			t.Fatalf("rule %q shape=%q want %q", testCase.contract.Rule, shape, testCase.shape)
		}
	}
}

// TestYearDatePartIsFourCharacters checks the shortest date part and the width it
// contributes, so a design that wants only the year does not have to infer it from
// the shape of a number written for a different declaration.
func TestYearDatePartIsFourCharacters(t *testing.T) {
	contract := mustResolve(t, numberingprobe.Declaration{
		Rule:     "asset-number",
		Digits:   4,
		Prefix:   "FA-",
		DatePart: numberingprobe.DatePartYear,
		Reset:    numberingprobe.ResetYearly,
		Gaps:     numberingprobe.GapsNotAllowed,
	})
	if got, want := contract.DatePartWidth(), 4; got != want {
		t.Fatalf("width=%d want %d", got, want)
	}
	dateText, err := numberingprobe.DatePartText(numberingprobe.DatePartYear, time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if dateText != "2026" {
		t.Fatalf("date text=%q want 2026", dateText)
	}
	shape, err := contract.Shape(time.Date(2026, 11, 24, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if shape != "FA-2026<4 digits>" {
		t.Fatalf("shape=%q", shape)
	}
}

// TestUnsupportedValuesAreRefusedWhileReading checks that a misspelt answer is a
// design error rather than a surprise at the first issuance.
func TestUnsupportedValuesAreRefusedWhileReading(t *testing.T) {
	cases := []numberingprobe.Declaration{
		{Rule: "a", Digits: 3, Reset: "weekly", Gaps: numberingprobe.GapsNotAllowed},
		{Rule: "b", Digits: 3, Reset: numberingprobe.ResetNever, Gaps: "sometimes"},
		{Rule: "c", Digits: 0, Reset: numberingprobe.ResetNever, Gaps: numberingprobe.GapsNotAllowed},
		{Rule: "d", Digits: 10, Reset: numberingprobe.ResetNever, Gaps: numberingprobe.GapsNotAllowed},
		{Rule: "e", Digits: 3, DatePart: "quarter", Reset: numberingprobe.ResetNever, Gaps: numberingprobe.GapsNotAllowed},
	}
	for _, declaration := range cases {
		if _, err := numberingprobe.Resolve(declaration); err == nil {
			t.Fatalf("declaration %+v was accepted", declaration)
		}
	}
}
