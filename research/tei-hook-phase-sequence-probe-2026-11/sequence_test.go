package hooksequenceprobe_test

import (
	"errors"
	"strings"
	"testing"

	hooksequenceprobe "tei/research/tei-hook-phase-sequence-probe-2026-11"
)

// The expectations below are written from a reader's answer to two questions about a
// declaration: where does this step sit, and does it still run when an earlier step
// stops the work. They are not derived from the probe's implementation.

func steps() []hooksequenceprobe.Phase {
	// The shape of a confirm sequence in the reference product: checks, number
	// reservation, write, then two groups of after-steps, one of which runs even
	// when the middle failed.
	return []hooksequenceprobe.Phase{
		{Name: "before-create", Position: 1},
		{Name: "reserve-number", Position: 2},
		{Name: "write", Position: 3},
		{Name: "after-create", Position: 4},
		{Name: "after-create-cleanup", Position: 5, Cleanup: true},
	}
}

// TestOrderIsTheDeclaredPosition checks that the sequence runs in declared position
// order and not in the order the names happen to be listed.
func TestOrderIsTheDeclaredPosition(t *testing.T) {
	sequence := hooksequenceprobe.Sequence{Phases: []hooksequenceprobe.Phase{
		{Name: "c", Position: 3},
		{Name: "a", Position: 1},
		{Name: "b", Position: 2},
	}}
	var ran []string
	body := map[string]func() error{}
	for _, name := range []string{"a", "b", "c"} {
		name := name
		body[name] = func() error { ran = append(ran, name); return nil }
	}
	result, err := sequence.Run(body)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(ran, ",") != "a,b,c" {
		t.Fatalf("ran in %v; the declaration said a,b,c", ran)
	}
	if result.Refused != "" || len(result.Cleanup) != 0 {
		t.Fatalf("an ordinary sequence reported %+v", result)
	}
}

// TestDuplicatePositionIsRefused checks that two phases cannot claim one place, which
// would leave the order unwritten.
func TestDuplicatePositionIsRefused(t *testing.T) {
	sequence := hooksequenceprobe.Sequence{Phases: []hooksequenceprobe.Phase{
		{Name: "a", Position: 1},
		{Name: "b", Position: 1},
	}}
	if _, err := sequence.Ordered(); !errors.Is(err, hooksequenceprobe.ErrDuplicatePosition) {
		t.Fatalf("err=%v", err)
	}
	if _, err := sequence.Run(map[string]func() error{}); !errors.Is(err, hooksequenceprobe.ErrDuplicatePosition) {
		t.Fatalf("a run started with an ambiguous order: %v", err)
	}
}

// TestCleanupRunsAfterAStop checks the property the reference product kept in prose:
// a cleanup phase runs even when an earlier phase stopped the work.
func TestCleanupRunsAfterAStop(t *testing.T) {
	var ran []string
	body := map[string]func() error{
		"before-create":  func() error { ran = append(ran, "before-create"); return nil },
		"reserve-number": func() error { ran = append(ran, "reserve-number"); return nil },
		"write": func() error {
			ran = append(ran, "write")
			return &hooksequenceprobe.Refusal{Business: true, Reason: "the record is not ready"}
		},
		"after-create":         func() error { ran = append(ran, "after-create"); return nil },
		"after-create-cleanup": func() error { ran = append(ran, "after-create-cleanup"); return nil },
	}
	result, err := hooksequenceprobe.Sequence{Phases: steps()}.Run(body)
	var refusal *hooksequenceprobe.Refusal
	if !errors.As(err, &refusal) || !refusal.Business {
		t.Fatalf("a business refusal was not reported as one: %v", err)
	}
	if result.Refused != "write" {
		t.Fatalf("refused=%q want write", result.Refused)
	}
	// after-create must not run, because it is not a cleanup phase.
	for _, name := range ran {
		if name == "after-create" {
			t.Fatalf("a non-cleanup phase ran after a stop: %v", ran)
		}
	}
	if len(result.Cleanup) != 1 || result.Cleanup[0] != "after-create-cleanup" {
		t.Fatalf("cleanup=%v; the cleanup phase did not run after the stop", result.Cleanup)
	}
}

// TestCleanupRunsOnSuccess checks that a cleanup phase is not skipped merely because
// nothing failed.
func TestCleanupRunsOnSuccess(t *testing.T) {
	var ran []string
	body := map[string]func() error{}
	for _, name := range []string{"before-create", "reserve-number", "write", "after-create", "after-create-cleanup"} {
		name := name
		body[name] = func() error { ran = append(ran, name); return nil }
	}
	result, err := hooksequenceprobe.Sequence{Phases: steps()}.Run(body)
	if err != nil {
		t.Fatal(err)
	}
	if result.Refused != "" {
		t.Fatalf("a successful run reported a refusal: %+v", result)
	}
	if len(result.Cleanup) != 1 || result.Cleanup[0] != "after-create-cleanup" {
		t.Fatalf("cleanup=%v", result.Cleanup)
	}
	if strings.Join(ran, ",") != "before-create,reserve-number,write,after-create,after-create-cleanup" {
		t.Fatalf("ran=%v", ran)
	}
}

// TestCleanupFailureDoesNotHideTheStop checks that a cleanup phase's own failure is
// reported separately, so the caller sees both which step stopped the work and which
// cleanup failed.
func TestCleanupFailureDoesNotHideTheStop(t *testing.T) {
	body := map[string]func() error{
		"before-create":  func() error { return nil },
		"reserve-number": func() error { return nil },
		"write": func() error {
			return &hooksequenceprobe.Refusal{Business: true, Reason: "value out of range"}
		},
		"after-create": func() error { return nil },
		"after-create-cleanup": func() error {
			return errors.New("the cleanup could not reach the queue")
		},
	}
	result, err := hooksequenceprobe.Sequence{Phases: steps()}.Run(body)
	if result.Refused != "write" {
		t.Fatalf("refused=%q", result.Refused)
	}
	if result.CleanupRefused != "after-create-cleanup" {
		t.Fatalf("cleanup refusal=%q", result.CleanupRefused)
	}
	var refusal *hooksequenceprobe.Refusal
	if !errors.As(err, &refusal) || !refusal.Business {
		t.Fatalf("the stop's business refusal was replaced: %v", err)
	}
}

// TestWarnPhaseContinuesAndKeepsTheBusinessRefusalType checks that on-failure warn
// lets the sequence continue and that a warning is not read as the stop.
func TestWarnPhaseContinuesAndKeepsTheBusinessRefusalType(t *testing.T) {
	phases := []hooksequenceprobe.Phase{
		{Name: "before-create", Position: 1},
		{Name: "notify", Position: 2, OnFailure: "warn"},
		{Name: "write", Position: 3},
	}
	var ran []string
	body := map[string]func() error{
		"before-create": func() error { ran = append(ran, "before-create"); return nil },
		"notify": func() error {
			ran = append(ran, "notify")
			return errors.New("the notification service is down")
		},
		"write": func() error { ran = append(ran, "write"); return nil },
	}
	result, err := hooksequenceprobe.Sequence{Phases: phases}.Run(body)
	if err != nil {
		t.Fatalf("a warned phase stopped the sequence: %v", err)
	}
	if len(result.Warned) != 1 || result.Warned[0] != "notify" {
		t.Fatalf("warned=%v", result.Warned)
	}
	if result.Refused != "" {
		t.Fatalf("a warning was reported as a stop: %+v", result)
	}
	if !strings.Contains(strings.Join(ran, ","), "write") {
		t.Fatalf("the phase after a warning did not run: %v", ran)
	}
}

// TestABusinessRefusalStopsEvenWhenWarnIsDeclared checks the limit of warn: it
// governs the phase's own failure, not the business refusal the phase reported.
// This is the boundary the TEI hook package already draws between NotSatisfied and a
// failure, and the probe keeps it.
func TestABusinessRefusalStopsEvenWhenWarnIsDeclared(t *testing.T) {
	phases := []hooksequenceprobe.Phase{
		{Name: "check", Position: 1, OnFailure: "warn"},
		{Name: "write", Position: 2},
	}
	var ran []string
	body := map[string]func() error{
		"check": func() error {
			ran = append(ran, "check")
			return &hooksequenceprobe.Refusal{Business: true, Reason: "the amount exceeds the approved limit"}
		},
		"write": func() error { ran = append(ran, "write"); return nil },
	}
	result, err := hooksequenceprobe.Sequence{Phases: phases}.Run(body)
	if result.Refused != "check" {
		t.Fatalf("a business refusal was warned away: %+v", result)
	}
	var refusal *hooksequenceprobe.Refusal
	if !errors.As(err, &refusal) || !refusal.Business {
		t.Fatalf("err=%v", err)
	}
	for _, name := range ran {
		if name == "write" {
			t.Fatalf("the write ran after a business refusal: %v", ran)
		}
	}
}

// TestMissingBodyStopsInsteadOfSucceeding checks that a declared phase with no
// implementation is reported, not skipped. A declaration that is present and does
// nothing is the defect the hook boundary exists to prevent.
func TestMissingBodyStopsInsteadOfSucceeding(t *testing.T) {
	body := map[string]func() error{
		"before-create": func() error { return nil },
	}
	result, err := hooksequenceprobe.Sequence{Phases: steps()}.Run(body)
	if err == nil {
		t.Fatal("a phase without a body was skipped silently")
	}
	if result.Refused != "reserve-number" {
		t.Fatalf("refused=%q; the first phase without a body has to be the stop", result.Refused)
	}
}

// TestUnusableOnFailureIsADesignError checks that a misspelt on-failure value is
// refused while the declaration is read.
func TestUnusableOnFailureIsADesignError(t *testing.T) {
	sequence := hooksequenceprobe.Sequence{Phases: []hooksequenceprobe.Phase{
		{Name: "a", Position: 1, OnFailure: "ignore"},
	}}
	if err := sequence.Validate(); !errors.Is(err, hooksequenceprobe.ErrUnknownOnFailure) {
		t.Fatalf("err=%v", err)
	}
}

// TestEmptySequenceIsRefused checks that a declaration with no phase is not a
// successful run of nothing.
func TestEmptySequenceIsRefused(t *testing.T) {
	if _, err := (hooksequenceprobe.Sequence{}).Run(map[string]func() error{}); !errors.Is(err, hooksequenceprobe.ErrNoPhases) {
		t.Fatalf("err=%v", err)
	}
}

// TestDescribeShowsBothProperties checks that a design review can read the order and
// the cleanup property from the declaration alone.
func TestDescribeShowsBothProperties(t *testing.T) {
	description, err := hooksequenceprobe.Sequence{Phases: []hooksequenceprobe.Phase{
		{Name: "check", Position: 1, OnFailure: "warn"},
		{Name: "write", Position: 2},
		{Name: "cleanup", Position: 3, Cleanup: true},
	}}.Describe()
	if err != nil {
		t.Fatal(err)
	}
	if description != "check [warn] -> write -> cleanup [cleanup]" {
		t.Fatalf("description=%q", description)
	}
}
