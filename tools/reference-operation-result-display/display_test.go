package operationresultdisplay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/failure"
	"tei/internal/saveunit"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

func readFixture(t *testing.T, name string, into any) {
	t.Helper()
	body, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	if err := json.Unmarshal(body, into); err != nil {
		t.Fatalf("decode fixture %s: %v", name, err)
	}
}

func fixtureOutcome(t *testing.T, name string) *submit.Outcome {
	t.Helper()
	var out submit.Outcome
	readFixture(t, name, &out)
	return &out
}

func fixtureRead(t *testing.T, name string) ReadOutcome {
	t.Helper()
	var out ReadOutcome
	readFixture(t, name, &out)
	return out
}

// fixedFailure mirrors the existing machine-readable failure fields the CLI
// already exposes: code, message, kind, retryable, effectUnknown. Tests use it
// only to substitute a result at the display boundary.
type fixedFailure struct {
	Code         string              `json:"code"`
	Message      string              `json:"message"`
	KindValue    failure.Kind        `json:"kind"`
	RetryValue   failure.RetryPolicy `json:"retryable"`
	UnknownValue bool                `json:"effectUnknown"`
}

func (f *fixedFailure) Error() string                  { return f.Code + ": " + f.Message }
func (f *fixedFailure) FailureCode() string            { return f.Code }
func (f *fixedFailure) FailureMessage() string         { return f.Message }
func (f *fixedFailure) FailureCause() error            { return nil }
func (f *fixedFailure) Kind() failure.Kind             { return f.KindValue }
func (f *fixedFailure) Retryable() failure.RetryPolicy { return f.RetryValue }
func (f *fixedFailure) HasEffectUnknown() bool         { return f.UnknownValue }

var _ failure.Failure = (*fixedFailure)(nil)

func fixtureFailure(t *testing.T, name string) *fixedFailure {
	t.Helper()
	var out fixedFailure
	readFixture(t, name, &out)
	return &out
}

func mustClassify(t *testing.T, ev Evidence) View {
	t.Helper()
	view, err := Classify(ev)
	if err != nil {
		t.Fatalf("Classify: %v", err)
	}
	return view
}

// TestFrozenResponsesKeepTheThreeClassesApart freezes the three starting
// examples and checks display, next action and resend policy. The expected
// strings here are deliberately literal: they are the display contract this
// change is testing, not a copy of the implementation's constants.
func TestFrozenResponsesKeepTheThreeClassesApart(t *testing.T) {
	confirmWithRereadFailure := Evidence{
		Outcome: fixtureOutcome(t, "confirmed.json"),
		Reread:  fixtureRead(t, "read-failed.json"),
	}
	cases := []struct {
		name          string
		evidence      Evidence
		category      Category
		write         WriteState
		display       string
		next          string
		action        ActionKind
		resend        Resend
		resendAllowed bool
		lookup        bool
		reread        bool
		rereadFailed  bool
	}{
		{
			name:          "known conflict: the absence of a write is confirmed",
			evidence:      Evidence{Outcome: fixtureOutcome(t, "known-conflict.json")},
			category:      CategoryKnownConflict,
			write:         WriteNotAppliedConfirmed,
			display:       "既知の競合: 書込みは行われていません（書込み無しが確認済み）。",
			next:          "対象キーを権限に従って再読し、現在の内容を確認してから、改めて明示的に操作してください。",
			action:        ActionRereadTargetThenNewOperation,
			resend:        ResendAfterReread,
			resendAllowed: false,
			lookup:        false,
			reread:        true,
			rereadFailed:  false,
		},
		{
			name: "outcome unknown: the write may or may not have happened, with a usable lookup",
			evidence: Evidence{
				Outcome:         fixtureOutcome(t, "outcome-unknown.json"),
				LookupAvailable: true,
			},
			category:      CategoryOutcomeUnknown,
			write:         WriteUnknown,
			display:       "結果不明: 操作が確定したかどうかを確認できません（書込みの有無は未決です）。",
			next:          "同じ操作IDの実行結果を照会してください。一覧から消えたことや一覧の再読結果を、確定の根拠にしないでください。",
			action:        ActionLookupOperation,
			resend:        ResendAfterLookup,
			resendAllowed: false,
			lookup:        true,
			reread:        false,
			rereadFailed:  false,
		},
		{
			name:          "confirmed but the list re-read failed",
			evidence:      confirmWithRereadFailure,
			category:      CategoryConfirmedRereadFailed,
			write:         WriteAppliedConfirmed,
			display:       "確定済み（再読失敗）: 操作は確定しましたが、一覧の再読に失敗し、表示の更新だけ確認できていません。",
			next:          "「一覧を読み直す」で読み取りだけをやり直してください。操作を再送しないでください。",
			action:        ActionRereadList,
			resend:        ResendNever,
			resendAllowed: false,
			lookup:        false,
			reread:        true,
			rereadFailed:  true,
		},
	}

	views := make([]View, 0, len(cases))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view := mustClassify(t, tc.evidence)
			views = append(views, view)
			if view.Category != tc.category || view.Write != tc.write ||
				view.Display != tc.display || view.NextAction != tc.next ||
				view.Action != tc.action ||
				view.Resend != tc.resend || view.ResendAllowed != tc.resendAllowed ||
				view.LookupRequired != tc.lookup || view.RereadRequired != tc.reread ||
				view.RereadFailed != tc.rereadFailed {
				t.Fatalf("unexpected view:\n got  %+v\n want category=%s write=%s display=%q next=%q action=%s resend=%s allowed=%t lookup=%t reread=%t rereadFailed=%t",
					view, tc.category, tc.write, tc.display, tc.next, tc.action, tc.resend,
					tc.resendAllowed, tc.lookup, tc.reread, tc.rereadFailed)
			}
		})
	}

	for i := 0; i < len(views); i++ {
		for j := i + 1; j < len(views); j++ {
			if views[i].Category == views[j].Category {
				t.Errorf("cases %d and %d share category %q", i, j, views[i].Category)
			}
			if views[i].Write == views[j].Write {
				t.Errorf("cases %d and %d share write state %q", i, j, views[i].Write)
			}
			if views[i].Display == views[j].Display {
				t.Errorf("cases %d and %d share display text", i, j)
			}
			if views[i].NextAction == views[j].NextAction {
				t.Errorf("cases %d and %d share next action", i, j)
			}
			if views[i].Action == views[j].Action {
				t.Errorf("cases %d and %d share action kind %q", i, j, views[i].Action)
			}
			if views[i].Resend == views[j].Resend {
				t.Errorf("cases %d and %d share resend policy %q", i, j, views[i].Resend)
			}
		}
	}

	// A confirmed result stays confirmed when no read was attempted; only an
	// attempted and failed read is the third class.
	noRead := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "confirmed.json")})
	if noRead.Category != CategoryConfirmed || noRead.RereadFailed {
		t.Fatalf("confirmed without a read attempt = %+v", noRead)
	}
	notAttempted := mustClassify(t, Evidence{
		Outcome: fixtureOutcome(t, "confirmed.json"),
		Reread:  ReadOutcome{Attempted: false, Failed: true},
	})
	if notAttempted.Category != CategoryConfirmed || notAttempted.RereadFailed {
		t.Fatalf("a read that was not attempted must not look like a failed read: %+v", notAttempted)
	}
}

// TestSubmitClassifierFeedsTheDisplay anchors the three display classes in the
// target-neutral submit classifier itself, so the display is not merely parsing
// hand-written fixtures.
func TestSubmitClassifierFeedsTheDisplay(t *testing.T) {
	conflict := submit.Classify(effectcommit.Result{Status: effectcommit.StatusConflict}, nil)
	if conflict.Disposition != submit.NotCommitted || conflict.Status != effectcommit.StatusConflict {
		t.Fatalf("submit.Classify(conflict) = %+v", conflict)
	}
	if view := mustClassify(t, Evidence{Outcome: &conflict}); view.Category != CategoryKnownConflict {
		t.Fatalf("classified conflict displayed as %+v", view)
	}

	uncertain := submit.Classify(effectcommit.Result{}, &effectcommit.CommitUncertainError{Cause: errors.New("commit answer lost")})
	if uncertain.Disposition != submit.Uncertain {
		t.Fatalf("submit.Classify(commit uncertain) = %+v", uncertain)
	}
	if view := mustClassify(t, Evidence{Outcome: &uncertain}); view.Category != CategoryOutcomeUnknown {
		t.Fatalf("classified commit uncertainty displayed as %+v", view)
	}

	committed := submit.Classify(effectcommit.Result{
		Status:  effectcommit.StatusCommitted,
		Receipt: effectcommit.Receipt{OperationID: "op-committed"},
	}, nil)
	if committed.Disposition != submit.Committed {
		t.Fatalf("submit.Classify(committed) = %+v", committed)
	}
	if view := mustClassify(t, Evidence{
		Outcome: &committed,
		Reread:  fixtureRead(t, "read-failed.json"),
	}); view.Category != CategoryConfirmedRereadFailed {
		t.Fatalf("classified commit plus failed re-read displayed as %+v", view)
	}

	// The existing execution-result lookup is the recovery path for the
	// unknown class. Its two known answers must reach the right display
	// classes: a matching receipt is a replay, and no receipt is not proof of
	// a refusal or of no write.
	lookupReplayed := submit.ClassifyLookup(effectcommit.Result{
		Status:  effectcommit.StatusReplayed,
		Receipt: effectcommit.Receipt{OperationID: "op-lookup-replayed"},
	}, nil)
	if lookupReplayed.Disposition != submit.Replayed {
		t.Fatalf("submit.ClassifyLookup(replayed) = %+v", lookupReplayed)
	}
	if view := mustClassify(t, Evidence{Outcome: &lookupReplayed}); view.Category != CategoryReplayed {
		t.Fatalf("classified lookup replay displayed as %+v", view)
	}

	lookupMissing := submit.ClassifyLookup(effectcommit.Result{Status: effectcommit.StatusNotRecorded}, nil)
	if lookupMissing.Disposition != submit.NotRecorded {
		t.Fatalf("submit.ClassifyLookup(not recorded) = %+v", lookupMissing)
	}
	if view := mustClassify(t, Evidence{Outcome: &lookupMissing}); view.Category != CategoryLookupNotRecorded {
		t.Fatalf("classified lookup miss displayed as %+v", view)
	}
}

func TestControlsForTheOtherExistingClasses(t *testing.T) {
	for _, tc := range []struct {
		name     string
		evidence Evidence
		want     Category
		write    WriteState
		action   ActionKind
		lookup   bool
		reread   bool
	}{
		{"rejected", Evidence{Outcome: fixtureOutcome(t, "rejected.json")}, CategoryKnownRejection, WriteNotAppliedConfirmed, ActionReviewReason, false, false},
		{"replayed", Evidence{Outcome: fixtureOutcome(t, "replayed.json")}, CategoryReplayed, WriteAppliedConfirmed, ActionRereadTarget, false, true},
		{"lookup not recorded", Evidence{Outcome: fixtureOutcome(t, "lookup-not-recorded.json")}, CategoryLookupNotRecorded, WriteNotEstablished, ActionRereadTarget, false, true},
		{"failed outcome", Evidence{Outcome: fixtureOutcome(t, "failed.json"), LookupAvailable: true}, CategoryFailed, WriteNotEstablished, ActionLookupOperation, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			view := mustClassify(t, tc.evidence)
			if view.Category != tc.want || view.Write != tc.write || view.Action != tc.action ||
				view.LookupRequired != tc.lookup || view.RereadRequired != tc.reread {
				t.Fatalf("view = %+v, want category=%s write=%s action=%s lookup=%t reread=%t",
					view, tc.want, tc.write, tc.action, tc.lookup, tc.reread)
			}
			if view.ResendAllowed {
				t.Fatalf("%s must not allow a blind resend: %+v", tc.name, view)
			}
		})
	}

	rejected := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "rejected.json")})
	if rejected.Display != "拒否: 条件を満たさないため、書込みは行われていません。" {
		t.Fatalf("rejected display = %q", rejected.Display)
	}
	lookup := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "lookup-not-recorded.json")})
	if lookup.Display != "記録なし: 同じ操作IDの確定記録は見つかりませんでした（記録の不在だけでは未実施を証明できません）。" {
		t.Fatalf("lookup-not-recorded display = %q", lookup.Display)
	}
	if !strings.Contains(lookup.NextAction, "再読") {
		t.Fatalf("lookup-not-recorded must lead to a re-read: %q", lookup.NextAction)
	}
}

// TestLookupGuidanceRequiresOperationIDAndAuthorizedEntry keeps lookup advice
// conditional: only an operation ID plus a caller-stated, actually usable
// authorized lookup entry permits ActionLookupOperation. Otherwise the outcome
// remains unknown/failed, but the display says lookup is unavailable and never
// recommends a resend.
func TestLookupGuidanceRequiresOperationIDAndAuthorizedEntry(t *testing.T) {
	unknownWithID := fixtureOutcome(t, "outcome-unknown.json")
	unknownWithoutID := *unknownWithID
	unknownWithoutID.OperationID = ""
	commitFailure := fixtureFailure(t, "failure-commit-unknown.json")
	receiptErr := &saveunit.SaveError{
		Code: "SAVE_RECEIPT_FAILED", Message: "record", EffectUnknown: true,
	}
	committedSave := &saveunit.SaveResult{Committed: true}

	cases := []struct {
		name          string
		evidence      Evidence
		wantAvailable bool
	}{
		{"operation ID and usable entry", Evidence{Outcome: unknownWithID, LookupAvailable: true}, true},
		{"operation ID without usable entry", Evidence{Outcome: unknownWithID}, false},
		{"entry without operation ID", Evidence{Outcome: &unknownWithoutID, LookupAvailable: true}, false},
		{"error with explicit ID and entry", Evidence{Error: commitFailure, OperationID: "op-explicit", LookupAvailable: true}, true},
		{"error with entry but no ID", Evidence{Error: commitFailure, LookupAvailable: true}, false},
		{"error with ID but no entry", Evidence{Error: commitFailure, OperationID: "op-explicit"}, false},
		{"failed outcome with ID and entry", Evidence{Outcome: fixtureOutcome(t, "failed.json"), LookupAvailable: true}, true},
		{"record unconfirmed with ID and entry", Evidence{Error: receiptErr, Save: committedSave, OperationID: "op-record", LookupAvailable: true}, true},
		{"record unconfirmed without entry", Evidence{Error: receiptErr, Save: committedSave, OperationID: "op-record"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view := mustClassify(t, tc.evidence)
			if view.LookupRequired != true {
				t.Fatalf("lookup-requiring result lost LookupRequired: %+v", view)
			}
			if tc.wantAvailable {
				if view.Action != ActionLookupOperation || !view.LookupAvailable || view.LookupUnavailable ||
					view.ResendAllowed {
					t.Fatalf("usable lookup was not offered: %+v", view)
				}
				if strings.Contains(view.Display, "照会不可") {
					t.Fatalf("usable lookup was labelled unavailable: %q", view.Display)
				}
				return
			}
			if view.Action != ActionLookupUnavailable || view.LookupAvailable || !view.LookupUnavailable ||
				view.ResendAllowed || view.Resend != ResendNever {
				t.Fatalf("missing lookup was still offered as an action: %+v", view)
			}
			if !strings.Contains(view.Display, "照会不可") ||
				strings.Contains(view.Display, "同じ操作IDの実行結果を照会してください") ||
				strings.Contains(view.NextAction, "照会してください") {
				t.Fatalf("unavailable lookup still guides lookup: display=%q next=%q", view.Display, view.NextAction)
			}
		})
	}
}

// TestFailureAxesDriveTheDisplayAndDoNotInventACause uses the existing
// failure response shape (code, message, kind, retryable, effectUnknown).
// Two distinct codes with the same axes must produce the same unknown display:
// the display does not claim which DB event happened when the type does not
// establish it.
func TestFailureAxesDriveTheDisplayAndDoNotInventACause(t *testing.T) {
	commitUnknown := mustClassify(t, Evidence{
		Error:           fixtureFailure(t, "failure-commit-unknown.json"),
		OperationID:     "op-unknown",
		LookupAvailable: true,
	})
	receiptUnknown := mustClassify(t, Evidence{
		Error:           fixtureFailure(t, "failure-receipt-unknown.json"),
		OperationID:     "op-unknown",
		LookupAvailable: true,
	})
	for _, view := range []View{commitUnknown, receiptUnknown} {
		if view.Category != CategoryOutcomeUnknown || view.Write != WriteUnknown ||
			!view.LookupRequired || view.ResendAllowed || view.Resend != ResendAfterLookup {
			t.Fatalf("effect-unknown failure must be the unknown class: %+v", view)
		}
		if view.Display != "結果不明: 操作が確定したかどうかを確認できません（書込みの有無は未決です）。" {
			t.Fatalf("unknown display = %q", view.Display)
		}
		for _, word := range []string{"COMMIT", "commit", "記録", "書込み無し", "書込みは行われていません"} {
			if strings.Contains(view.Display, word) {
				t.Fatalf("unknown display invented a cause or an absence (%q): %q", word, view.Display)
			}
		}
	}
	if commitUnknown != receiptUnknown {
		t.Fatalf("two effect-unknown codes displayed differently: %+v vs %+v", commitUnknown, receiptUnknown)
	}

	conflict := mustClassify(t, Evidence{Error: fixtureFailure(t, "failure-conflict.json")})
	if conflict.Category != CategoryKnownConflict || conflict.Write != WriteNotAppliedConfirmed ||
		conflict.Action != ActionRereadTargetThenNewOperation || conflict.ResendAllowed {
		t.Fatalf("conflict failure = %+v", conflict)
	}
	expectedStateConflict := mustClassify(t, Evidence{Error: fixtureFailure(t, "failure-expected-state-conflict.json")})
	if expectedStateConflict.Category != CategoryKnownConflict ||
		expectedStateConflict.Write != WriteNotAppliedConfirmed ||
		expectedStateConflict.Action != ActionRereadTargetThenNewOperation ||
		expectedStateConflict.ResendAllowed {
		t.Fatalf("expected-state conflict failure = %+v", expectedStateConflict)
	}
	denied := mustClassify(t, Evidence{Error: fixtureFailure(t, "failure-denied.json")})
	if denied.Category != CategoryKnownRejection || denied.Write != WriteNotAppliedConfirmed ||
		denied.Action != ActionReviewReason || denied.ResendAllowed {
		t.Fatalf("denied failure = %+v", denied)
	}
	retryable := mustClassify(t, Evidence{Error: fixtureFailure(t, "failure-retryable.json")})
	if retryable.Category != CategoryFailed || retryable.Action != ActionRetryOperation ||
		retryable.Resend != ResendNow || !retryable.ResendAllowed || retryable.LookupRequired {
		t.Fatalf("retryable failure = %+v", retryable)
	}
	notRetryable := mustClassify(t, Evidence{Error: fixtureFailure(t, "failure-not-retryable.json")})
	if notRetryable.Category != CategoryFailed || notRetryable.Action != ActionReviewReason ||
		notRetryable.Resend != ResendNever || notRetryable.ResendAllowed || notRetryable.LookupRequired {
		t.Fatalf("not-retryable failure = %+v", notRetryable)
	}
	if notRetryable.Display != "失敗: 操作は完了しませんでした（結果不明ではありません）。" {
		t.Fatalf("typed failure display = %q", notRetryable.Display)
	}

	// An error outside the failure contract does not prove the write was
	// absent. The display must neither say "not applied" nor offer a resend.
	plain := mustClassify(t, Evidence{
		Error:           errors.New("unclassified failure"),
		OperationID:     "op-plain",
		LookupAvailable: true,
	})
	if plain.Category != CategoryFailed || plain.Write != WriteNotEstablished ||
		plain.Action != ActionLookupOperation || plain.ResendAllowed || !plain.LookupRequired {
		t.Fatalf("unclassified error = %+v", plain)
	}
	if strings.Contains(plain.Display, "書込みは行われていません") || strings.Contains(plain.Display, "書込み無し") {
		t.Fatalf("unclassified error invented an absence: %q", plain.Display)
	}

	partial := mustClassify(t, Evidence{
		Error:           &failure.PartialError{Code: "PARTIAL", Message: "some effects landed"},
		OperationID:     "op-partial",
		LookupAvailable: true,
	})
	if partial.Category != CategoryOutcomeUnknown || partial.Action != ActionLookupOperation ||
		!partial.LookupRequired || partial.ResendAllowed {
		t.Fatalf("partial success = %+v", partial)
	}
}

// TestCommitFailureAndLostResponseStayUnknownWithoutACause keeps the DB
// observation cases apart in the direction the current types support: a commit
// failure and a lost commit acknowledgement both arrive as effect-unknown, and
// the display must neither invent which event happened nor turn either into a
// clean refusal. A post-Commit record failure is only treated differently when
// saveunit separately reports Committed=true (covered below).
func TestCommitFailureAndLostResponseStayUnknownWithoutACause(t *testing.T) {
	commitFailure := mustClassify(t, Evidence{
		Error:           fixtureFailure(t, "failure-commit-unknown.json"),
		OperationID:     "op-unknown",
		LookupAvailable: true,
	})
	lostResponse := mustClassify(t, Evidence{
		Outcome:         fixtureOutcome(t, "outcome-unknown.json"),
		LookupAvailable: true,
	})
	receiptErrorAlone := mustClassify(t, Evidence{
		Error:           fixtureFailure(t, "failure-receipt-unknown.json"),
		OperationID:     "op-unknown",
		LookupAvailable: true,
	})
	if commitFailure != lostResponse || receiptErrorAlone != lostResponse {
		t.Fatalf("effect-unknown cases displayed differently:\n commit=%+v\n lost=%+v\n receipt-only=%+v",
			commitFailure, lostResponse, receiptErrorAlone)
	}
	if commitFailure.Write != WriteUnknown || commitFailure.Action != ActionLookupOperation ||
		commitFailure.ResendAllowed || !commitFailure.LookupRequired {
		t.Fatalf("commit failure = %+v", commitFailure)
	}
	for _, forbidden := range []string{"COMMIT", "commit", "記録", "書込み無し", "書込みは行われていません"} {
		if strings.Contains(commitFailure.Display, forbidden) {
			t.Fatalf("unknown display invented a DB event (%q): %q", forbidden, commitFailure.Display)
		}
	}
}

// TestDisplayKeepsUnknownWhenTheCommandWrapperDropsIt constructs the wrapper
// the way command.Invoker.execute does today. The current outer
// command.ExecutionError can report no effect-unknown even though its saveunit
// cause says the effect is unknown. The display walks the unwrap chain, so the
// person still gets "unknown" instead of a retryable failure.
func TestDisplayKeepsUnknownWhenTheCommandWrapperDropsIt(t *testing.T) {
	saveErr := &saveunit.SaveError{
		Code:          "SAVE_TRANSACTION_COMMIT_FAILED",
		Message:       "commit answer unavailable",
		EffectUnknown: true,
	}
	wrapped := &command.ExecutionError{
		Code:          "COMMAND_EXECUTION_FAILED",
		Message:       saveErr.Error(),
		Cause:         saveErr,
		EffectUnknown: command.EffectMayBeUnknown(saveErr),
	}

	if outer, ok := failure.AsFailure(wrapped); ok {
		t.Logf("outer failure axes today: code=%s retryable=%s effectUnknown=%v",
			outer.FailureCode(), outer.Retryable(), outer.HasEffectUnknown())
	}

	view := mustClassify(t, Evidence{
		Error:           wrapped,
		OperationID:     "op-commit",
		LookupAvailable: true,
	})
	if view.Category != CategoryOutcomeUnknown || view.Write != WriteUnknown ||
		!view.LookupRequired || view.ResendAllowed || view.Resend != ResendAfterLookup {
		t.Fatalf("wrapped saveunit unknown was flattened: %+v", view)
	}
}

func TestUnclassifiedCommandExecutionFailureDoesNotOfferBlindRetry(t *testing.T) {
	plain := errors.New("expected state input x names no attribute")
	unclassified := &command.ExecutionError{
		Code:          "COMMAND_EXECUTION_FAILED",
		Message:       plain.Error(),
		Cause:         plain,
		EffectUnknown: command.EffectMayBeUnknown(plain),
	}
	view := mustClassify(t, Evidence{Error: unclassified})
	if view.Category != CategoryFailed || view.Write != WriteNotEstablished ||
		view.Action != ActionLookupUnavailable || view.Resend != ResendNever ||
		view.ResendAllowed || !view.LookupRequired || !view.LookupUnavailable || view.LookupAvailable {
		t.Fatalf("plain executor cause under COMMAND_EXECUTION_FAILED = %+v", view)
	}
	if !strings.Contains(view.Display, "照会不可") {
		t.Fatalf("lookup-unavailable display is missing 照会不可: %q", view.Display)
	}
	if strings.Contains(view.Display, "再試行できます") {
		t.Fatalf("unclassified executor failure offers a blind retry: %q", view.Display)
	}

	// A typed retryable cause keeps its own policy through the same wrapper.
	typedRetry := fixtureFailure(t, "failure-retryable.json")
	wrapped := &command.ExecutionError{
		Code:          "COMMAND_EXECUTION_FAILED",
		Message:       typedRetry.Error(),
		Cause:         typedRetry,
		EffectUnknown: command.EffectMayBeUnknown(typedRetry),
	}
	retryView := mustClassify(t, Evidence{Error: wrapped})
	if retryView.Category != CategoryFailed || retryView.Action != ActionRetryOperation ||
		retryView.Resend != ResendNow || !retryView.ResendAllowed || retryView.LookupRequired {
		t.Fatalf("typed retryable cause = %+v", retryView)
	}
}

// A conflict that is visible only inside the Invoker's catch-all does not prove
// that an Executor did not write before the save found it. The producer reports
// a proven conflict with COMMAND_RESOURCE_CONFLICT; the generic display must
// not turn a wrapped BusinessRejection back into a no-write conflict.
func TestSaveUnitExpectedStateConflictUnderTheCatchAllIsNotProven(t *testing.T) {
	conflict := &saveunit.ExpectedStateConflict{
		Data: "sales.order_line",
		Key:  "order_line_id=3",
	}
	wrapped := &command.ExecutionError{
		Code:          "COMMAND_EXECUTION_FAILED",
		Message:       conflict.Error(),
		Cause:         conflict,
		EffectUnknown: command.EffectMayBeUnknown(conflict),
	}
	view := mustClassify(t, Evidence{Error: wrapped})
	if view.Category != CategoryFailed || view.Write != WriteNotEstablished || view.ResendAllowed {
		t.Fatalf("wrapped saveunit ExpectedStateConflict = %+v, want failed write not established", view)
	}
	proven := &command.ExecutionError{
		Code: "COMMAND_RESOURCE_CONFLICT", Message: conflict.Error(), Cause: conflict,
	}
	provenView := mustClassify(t, Evidence{Error: proven})
	if provenView.Category != CategoryKnownConflict || provenView.Write != WriteNotAppliedConfirmed ||
		provenView.ResendAllowed {
		t.Fatalf("proven saveunit ExpectedStateConflict = %+v, want known conflict and no resend", provenView)
	}
}

// TestSaveBoundaryKeepsReceiptFailureSeparateFromUnknown is the DB-observation
// control. A commit failure leaves WriteUnknown. A receipt failure reported
// with saveunit.SaveResult.Committed=true is a different observation: the rows
// are known to be stored, but the confirmed-result record is not confirmed.
// The same receipt error without the SaveResult does not establish that; it
// stays the unknown class.
func TestSaveBoundaryKeepsReceiptFailureSeparateFromUnknown(t *testing.T) {
	receiptErr := &saveunit.SaveError{
		Code: "SAVE_RECEIPT_FAILED", Message: "confirmed-result record not written", EffectUnknown: true,
	}
	withoutSave := mustClassify(t, Evidence{Error: receiptErr})
	if withoutSave.Category != CategoryOutcomeUnknown || withoutSave.Write != WriteUnknown {
		t.Fatalf("a receipt error alone must stay unknown: %+v", withoutSave)
	}

	withSave := mustClassify(t, Evidence{
		Error: receiptErr,
		Save:  &saveunit.SaveResult{Committed: true},
	})
	if withSave.Category != CategoryConfirmedRecordUnconfirmed ||
		withSave.Write != WriteAppliedConfirmed ||
		withSave.ResendAllowed || !withSave.LookupRequired || !withSave.RereadRequired {
		t.Fatalf("receipt failure after Commit = %+v", withSave)
	}
	if withSave.Display == withoutSave.Display {
		t.Fatalf("receipt failure after Commit was collapsed into unknown: %q", withSave.Display)
	}
	if !strings.Contains(withSave.Display, "書込みは確定してい") ||
		strings.Contains(withSave.Display, "書込み無し") {
		t.Fatalf("receipt failure after Commit display = %q", withSave.Display)
	}

	commitFailure := mustClassify(t, Evidence{
		Error: &saveunit.SaveError{Code: "SAVE_TRANSACTION_COMMIT_FAILED", Message: "commit failed", EffectUnknown: true},
		Save:  &saveunit.SaveResult{Committed: false},
	})
	if commitFailure.Category != CategoryOutcomeUnknown || commitFailure.Write != WriteUnknown {
		t.Fatalf("commit failure = %+v", commitFailure)
	}
}

// TestReReadDoesNotPromoteUnknownOrConflict is the "A disappeared from the
// list" control. A list re-read that removes the selected row keeps the key
// visible and marks it missing, refuses operations on it, never selects the
// new first row, and does not upgrade an unknown or conflicting operation
// result to success.
func TestReReadDoesNotPromoteUnknownOrConflict(t *testing.T) {
	for _, tc := range []struct {
		name     string
		evidence Evidence
		want     Category
	}{
		{"unknown", Evidence{Outcome: fixtureOutcome(t, "outcome-unknown.json")}, CategoryOutcomeUnknown},
		{"conflict", Evidence{Outcome: fixtureOutcome(t, "known-conflict.json")}, CategoryKnownConflict},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := NewScreen("A", "D")
			if !screen.Select("A") {
				t.Fatal("could not select A")
			}
			if !screen.BeginOperation("op-"+tc.name, "A") {
				t.Fatal("could not begin the operation for A")
			}
			view := mustClassify(t, tc.evidence)
			if !screen.ReceiveResult("op-"+tc.name, view) {
				t.Fatal("the current result was not applied")
			}
			screen.ApplyReread([]string{"D"})
			if screen.SelectedKey != "A" || !screen.SelectedMissing {
				t.Fatalf("removed key was not kept as missing: key=%q missing=%t", screen.SelectedKey, screen.SelectedMissing)
			}
			if screen.CanSubmit() {
				t.Fatal("the screen can submit a missing selected key")
			}
			if screen.Select("A") {
				t.Fatal("a missing key was selectable without returning in the read")
			}
			if screen.Result == nil || screen.Result.Category != tc.want {
				t.Fatalf("a list re-read changed the operation class: %+v", screen.Result)
			}
			if screen.BeginOperation("op-d", "D") {
				t.Fatal("the new first row was sent implicitly")
			}
			if !screen.Select("D") || !screen.BeginOperation("op-d", "D") {
				t.Fatal("an explicit selection of D must be the only way to start D")
			}
		})
	}
}

// TestMissingSelectionClearsWhenTheKeyReturns mirrors the generated screen's
// selected token: a key that disappears is marked missing, and the mark clears
// only when the same key is present in a later read. The selection never moves
// to another row.
func TestMissingSelectionClearsWhenTheKeyReturns(t *testing.T) {
	screen := NewScreen("A", "D")
	if !screen.Select("A") {
		t.Fatal("could not select A")
	}
	screen.ApplyReread([]string{"D"})
	if screen.SelectedKey != "A" || !screen.SelectedMissing || screen.CanSubmit() {
		t.Fatalf("missing selection state = key %q missing=%t canSubmit=%t",
			screen.SelectedKey, screen.SelectedMissing, screen.CanSubmit())
	}
	screen.ApplyReread([]string{"D", "A"})
	if screen.SelectedKey != "A" || screen.SelectedMissing || !screen.CanSubmit() {
		t.Fatalf("returned key state = key %q missing=%t canSubmit=%t",
			screen.SelectedKey, screen.SelectedMissing, screen.CanSubmit())
	}
}

// TestSelectionIsByKeyNotPosition keeps A selected when the row order changes
// and refuses a key that is not in the list.
func TestSelectionIsByKeyNotPosition(t *testing.T) {
	screen := NewScreen("A", "D")
	if !screen.Select("A") {
		t.Fatal("could not select A")
	}
	screen.ApplyReread([]string{"D", "A"})
	if screen.SelectedKey != "A" {
		t.Fatalf("row movement changed the key-based selection: %q", screen.SelectedKey)
	}
	screen.ApplyReread([]string{"A", "D"})
	if screen.SelectedKey != "A" {
		t.Fatalf("second row movement changed the key-based selection: %q", screen.SelectedKey)
	}
	if screen.Select("missing") {
		t.Fatal("a key outside the list was selected")
	}
}

// TestUnknownResultRecoversThroughLookupWithoutResending models the recovery
// path for the unknown class: the user asks for the existing result inquiry of
// the same operation identity, then sees the lookup outcome. The operation is
// never restarted, and no lookup outcome (including no record) allows a resend.
func TestUnknownResultRecoversThroughLookupWithoutResending(t *testing.T) {
	for _, tc := range []struct {
		name    string
		fixture string
		want    Category
	}{
		{"replayed", "replayed.json", CategoryReplayed},
		{"not-recorded", "lookup-not-recorded.json", CategoryLookupNotRecorded},
	} {
		t.Run(tc.name, func(t *testing.T) {
			screen := NewScreen("A", "D")
			if !screen.Select("A") || !screen.BeginOperation("op-a", "A") {
				t.Fatal("could not start A's operation")
			}
			unknown := mustClassify(t, Evidence{
				Outcome:         fixtureOutcome(t, "outcome-unknown.json"),
				LookupAvailable: true,
			})
			if !screen.ReceiveResult("op-a", unknown) {
				t.Fatal("unknown result was not applied")
			}
			if screen.CanResend("op-a") {
				t.Fatal("unknown identity was offered for resend")
			}
			if screen.BeginOperation("op-a", "A") {
				t.Fatal("unknown identity was restarted instead of looked up")
			}
			if !screen.BeginLookup("op-a", "A") {
				t.Fatal("result lookup after unknown was refused")
			}
			lookup := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, tc.fixture)})
			if !screen.ReceiveLookupResult("op-a", lookup) {
				t.Fatal("lookup result was not applied")
			}
			if screen.Result == nil || screen.Result.Category != tc.want {
				t.Fatalf("lookup result = %+v, want %s", screen.Result, tc.want)
			}
			if screen.CanResend("op-a") {
				t.Fatal("a lookup outcome allowed the operation to be resent")
			}
			if screen.BeginLookup("op-a", "A") {
				t.Fatal("lookup was offered again after a settled result")
			}
		})
	}
}

// TestLookupRespectsTargetSelectionAndMissingKey keeps a lookup tied to the
// operation's own target key. A lookup never applies A's result to D's view,
// remains available when A is marked missing from the list (the result inquiry
// does not need the row), and a stale lookup response does not overwrite the
// current selection.
func TestLookupRespectsTargetSelectionAndMissingKey(t *testing.T) {
	screen := NewScreen("A", "D")
	if !screen.Select("A") || !screen.BeginOperation("op-a", "A") {
		t.Fatal("could not start A's operation")
	}
	unknown := mustClassify(t, Evidence{
		Outcome:         fixtureOutcome(t, "outcome-unknown.json"),
		LookupAvailable: true,
	})
	if !screen.ReceiveResult("op-a", unknown) {
		t.Fatal("unknown result was not applied")
	}
	screen.ApplyReread([]string{"D"})
	if screen.SelectedKey != "A" || !screen.SelectedMissing {
		t.Fatalf("missing selection = key %q missing=%t", screen.SelectedKey, screen.SelectedMissing)
	}
	if !screen.BeginLookup("op-a", "A") {
		t.Fatal("lookup was refused while A was missing from the list")
	}
	// Selecting D before the lookup response makes that response stale for the
	// current view, but the lookup is still recorded against op-a.
	if !screen.Select("D") {
		t.Fatal("could not select D")
	}
	replayed := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "replayed.json")})
	if screen.ReceiveLookupResult("op-a", replayed) {
		t.Fatal("A's stale lookup response became D's result")
	}
	if screen.SelectedKey != "D" || screen.Result != nil || screen.StaleResults != 1 {
		t.Fatalf("stale lookup selection=%q result=%+v stale=%d", screen.SelectedKey, screen.Result, screen.StaleResults)
	}
	if screen.CanResend("op-a") {
		t.Fatal("a confirmed lookup replay allowed a resend")
	}
	if screen.BeginLookup("op-a", "D") {
		t.Fatal("lookup for A's operation was accepted for D")
	}
}

// TestSameKeyOutOfOrderCompletionKeepsLatestResult is the out-of-order
// completion control: two operations started for the same key share the same
// selection epoch. When the newer-started operation's result is displayed, a
// late response from the older-started operation must not overwrite it.
func TestSameKeyOutOfOrderCompletionKeepsLatestResult(t *testing.T) {
	newer := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "confirmed.json")})
	older := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "known-conflict.json")})

	t.Run("newer completes first, older late response is stale", func(t *testing.T) {
		screen := NewScreen("A")
		if !screen.Select("A") ||
			!screen.BeginOperation("op-old", "A") ||
			!screen.BeginOperation("op-new", "A") {
			t.Fatal("could not start both operations on A")
		}
		if !screen.ReceiveResult("op-new", newer) {
			t.Fatal("newer result was not applied")
		}
		if screen.ReceiveResult("op-old", older) {
			t.Fatal("older-started operation's late response overwrote the newer result")
		}
		if screen.Result == nil || screen.Result.Category != CategoryConfirmed {
			t.Fatalf("latest display was overwritten: %+v", screen.Result)
		}
		if screen.StaleResults != 1 {
			t.Fatalf("stale results = %d, want 1", screen.StaleResults)
		}
	})

	t.Run("older completes first, newer later replaces it", func(t *testing.T) {
		screen := NewScreen("A")
		if !screen.Select("A") ||
			!screen.BeginOperation("op-old", "A") ||
			!screen.BeginOperation("op-new", "A") {
			t.Fatal("could not start both operations on A")
		}
		if !screen.ReceiveResult("op-old", older) {
			t.Fatal("older result was not applied")
		}
		if !screen.ReceiveResult("op-new", newer) {
			t.Fatal("newer result did not replace the older one")
		}
		if screen.Result == nil || screen.Result.Category != CategoryConfirmed {
			t.Fatalf("newer result was not the latest display: %+v", screen.Result)
		}
		if screen.StaleResults != 0 {
			t.Fatalf("stale results = %d, want 0", screen.StaleResults)
		}
	})
}

// TestOlderSameKeyLookupCannotOverwriteNewerResult extends the ordering rule
// to a lookup started for an older operation on the same key.
func TestOlderSameKeyLookupCannotOverwriteNewerResult(t *testing.T) {
	oldUnknown := mustClassify(t, Evidence{
		Outcome:         fixtureOutcome(t, "outcome-unknown.json"),
		LookupAvailable: true,
	})
	newer := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "confirmed.json")})
	replayed := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "replayed.json")})

	t.Run("begin lookup after newer result is refused", func(t *testing.T) {
		screen := NewScreen("A")
		if !screen.Select("A") ||
			!screen.BeginOperation("op-old", "A") ||
			!screen.BeginOperation("op-new", "A") {
			t.Fatal("could not start both operations on A")
		}
		if !screen.ReceiveResult("op-old", oldUnknown) ||
			!screen.ReceiveResult("op-new", newer) {
			t.Fatal("could not apply both results")
		}
		if screen.BeginLookup("op-old", "A") {
			t.Fatal("lookup for the older operation was offered after the newer result")
		}
	})

	t.Run("in-flight lookup response after newer result is stale", func(t *testing.T) {
		screen := NewScreen("A")
		if !screen.Select("A") ||
			!screen.BeginOperation("op-old", "A") ||
			!screen.BeginOperation("op-new", "A") {
			t.Fatal("could not start both operations on A")
		}
		if !screen.ReceiveResult("op-old", oldUnknown) {
			t.Fatal("older unknown result was not applied")
		}
		if !screen.BeginLookup("op-old", "A") {
			t.Fatal("lookup for the then-latest operation was refused")
		}
		if !screen.ReceiveResult("op-new", newer) {
			t.Fatal("newer result was not applied")
		}
		if screen.ReceiveLookupResult("op-old", replayed) {
			t.Fatal("older lookup response overwrote the newer result")
		}
		if screen.Result == nil || screen.Result.Category != CategoryConfirmed {
			t.Fatalf("latest display was overwritten by older lookup: %+v", screen.Result)
		}
		if screen.StaleResults != 1 {
			t.Fatalf("stale results = %d, want 1", screen.StaleResults)
		}
	})
}

// TestStaleResponseDoesNotOverrideNewSelection is the response-owner control.
// A's response arriving after the user selected D is stale for D's view: it
// does not change the selection, does not become D's result, and does not
// start anything for D.
func TestStaleResponseDoesNotOverrideNewSelection(t *testing.T) {
	screen := NewScreen("A", "D")
	if !screen.Select("A") || !screen.BeginOperation("op-a", "A") {
		t.Fatal("could not start A's operation")
	}
	if !screen.Select("D") {
		t.Fatal("could not select D")
	}
	aConfirmed := mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "confirmed.json")})
	if screen.ReceiveResult("op-a", aConfirmed) {
		t.Fatal("A's stale response was applied to D's view")
	}
	if screen.SelectedKey != "D" {
		t.Fatalf("A's response changed the selection to %q", screen.SelectedKey)
	}
	if screen.Result != nil {
		t.Fatalf("A's response became D's result: %+v", screen.Result)
	}
	if screen.StaleResults != 1 {
		t.Fatalf("stale responses = %d, want 1", screen.StaleResults)
	}

	if !screen.BeginOperation("op-d", "D") {
		t.Fatal("D's explicit operation was refused")
	}
	if !screen.ReceiveResult("op-d", aConfirmed) {
		t.Fatal("D's current response was not applied")
	}
	if screen.Result == nil || screen.Result.Category != CategoryConfirmed {
		t.Fatalf("D's result = %+v", screen.Result)
	}
}

// TestConfirmedOperationCannotBeResent is the "do not resend a successful
// operation" control. The view says ResendNever, and the display-side screen
// refuses to start the same operation identity again.
func TestConfirmedOperationCannotBeResent(t *testing.T) {
	views := map[string]View{
		"confirmed": mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "confirmed.json")}),
		"replayed":  mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "replayed.json")}),
		"confirmed-reread-failed": mustClassify(t, Evidence{
			Outcome: fixtureOutcome(t, "confirmed.json"),
			Reread:  fixtureRead(t, "read-failed.json"),
		}),
	}
	for name, view := range views {
		t.Run(name, func(t *testing.T) {
			if view.ResendAllowed || view.Resend != ResendNever {
				t.Fatalf("confirmed result offers a resend: %+v", view)
			}
			if !strings.Contains(view.NextAction, "再送しない") {
				t.Fatalf("next action does not tell the user not to resend: %q", view.NextAction)
			}
		})
	}

	screen := NewScreen("A", "D")
	if !screen.Select("A") || !screen.BeginOperation("op-a", "A") {
		t.Fatal("could not start A")
	}
	confirmed := views["confirmed"]
	if !screen.ReceiveResult("op-a", confirmed) {
		t.Fatal("confirmed result was not applied")
	}
	if screen.CanResend("op-a") {
		t.Fatal("a confirmed operation is offered for resend")
	}
	if screen.BeginOperation("op-a", "A") {
		t.Fatal("the same operation identity was started again after success")
	}
}

// TestEveryConfirmedCategoryForbidsResend makes the "do not resend a confirmed
// write" guarantee explicit for every class whose write state is applied-
// confirmed, including the post-Commit record-unconfirmed observation.
func TestEveryConfirmedCategoryForbidsResend(t *testing.T) {
	views := map[string]View{
		"confirmed": mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "confirmed.json")}),
		"replayed":  mustClassify(t, Evidence{Outcome: fixtureOutcome(t, "replayed.json")}),
		"confirmed-reread-failed": mustClassify(t, Evidence{
			Outcome: fixtureOutcome(t, "confirmed.json"),
			Reread:  fixtureRead(t, "read-failed.json"),
		}),
		"confirmed-record-unconfirmed": mustClassify(t, Evidence{
			Error: &saveunit.SaveError{Code: "SAVE_RECEIPT_FAILED", Message: "record", EffectUnknown: true},
			Save:  &saveunit.SaveResult{Committed: true},
		}),
	}
	for name, view := range views {
		if view.Write != WriteAppliedConfirmed {
			t.Fatalf("%s: write state = %s, want %s", name, view.Write, WriteAppliedConfirmed)
		}
		if view.ResendAllowed || view.Resend != ResendNever || view.Action == ActionRetryOperation {
			t.Fatalf("%s: a confirmed write still offers a resend: %+v", name, view)
		}
	}
}

// TestRetryableFailureCanStartTheSameIdentityAgain is the counterpart control
// to the confirmed result: the boundary explicitly says ResendNow, so the
// display does not treat it as a confirmed operation.
func TestRetryableFailureCanStartTheSameIdentityAgain(t *testing.T) {
	screen := NewScreen("A")
	if !screen.Select("A") || !screen.BeginOperation("op-a", "A") {
		t.Fatal("could not start A")
	}
	retryable := mustClassify(t, Evidence{Error: fixtureFailure(t, "failure-retryable.json")})
	if !screen.ReceiveResult("op-a", retryable) {
		t.Fatal("retryable result was not applied")
	}
	if !screen.CanResend("op-a") {
		t.Fatal("an explicitly retryable failure was not offered for retry")
	}
	if !screen.BeginOperation("op-a", "A") {
		t.Fatal("the same identity could not be retried after a retryable failure")
	}
}

func TestClassifyRefusesContradictoryEvidence(t *testing.T) {
	if _, err := Classify(Evidence{}); err == nil {
		t.Fatal("empty evidence was accepted")
	}
	if _, err := Classify(Evidence{Save: &saveunit.SaveResult{Committed: false}}); err == nil {
		t.Fatal("an uncommitted save without an error was accepted")
	}
	conflict := Evidence{Outcome: fixtureOutcome(t, "known-conflict.json")}
	conflict.Save = &saveunit.SaveResult{Committed: true}
	if _, err := Classify(conflict); err == nil {
		t.Fatal("a committed save next to a known conflict was accepted")
	}
	confirmed := Evidence{Outcome: fixtureOutcome(t, "confirmed.json")}
	confirmed.Save = &saveunit.SaveResult{Committed: false}
	if _, err := Classify(confirmed); err == nil {
		t.Fatal("an uncommitted save next to a confirmed result was accepted")
	}
}

func TestPreExecutionRefusalDoesNotClaimARunnerResult(t *testing.T) {
	view := mustClassify(t, Evidence{Error: submit.ErrIntentRejected})
	if view.Category != CategoryKnownRejection || view.Write != WriteNotAppliedConfirmed ||
		view.Action != ActionCheckInput || view.ResendAllowed ||
		view.Display != "拒否（未実行）: 操作は実行されていません（書込み無し）。" {
		t.Fatalf("pre-execution refusal = %+v", view)
	}
	// The neutral helper returns NotCommitted with no Status when it refuses
	// the intent before calling the Runner. That is the same pre-execution case,
	// not a Denied/Conflict from a Runner.
	empty := mustClassify(t, Evidence{Outcome: &submit.Outcome{Disposition: submit.NotCommitted}})
	if empty.Write != WriteNotAppliedConfirmed || empty.ResendAllowed ||
		!strings.Contains(empty.Display, "未実行") {
		t.Fatalf("NotCommitted without a Runner status = %+v", empty)
	}
}

// TestActionKindAgreesWithResendAndRequiredFlags keeps the machine-readable
// action consistent with the other flags, so an existing UI/CLI cannot bind a
// "retry" button to a result that forbids a resend, or a "lookup" button to a
// result that needs none.
func TestActionKindAgreesWithResendAndRequiredFlags(t *testing.T) {
	cases := []struct {
		name     string
		evidence Evidence
	}{
		{"known conflict", Evidence{Outcome: fixtureOutcome(t, "known-conflict.json")}},
		{"unknown", Evidence{Outcome: fixtureOutcome(t, "outcome-unknown.json")}},
		{"unknown with usable lookup", Evidence{
			Outcome:         fixtureOutcome(t, "outcome-unknown.json"),
			LookupAvailable: true,
		}},
		{"confirmed", Evidence{Outcome: fixtureOutcome(t, "confirmed.json")}},
		{"confirmed with failed re-read", Evidence{
			Outcome: fixtureOutcome(t, "confirmed.json"),
			Reread:  fixtureRead(t, "read-failed.json"),
		}},
		{"rejected", Evidence{Outcome: fixtureOutcome(t, "rejected.json")}},
		{"replayed", Evidence{Outcome: fixtureOutcome(t, "replayed.json")}},
		{"lookup not recorded", Evidence{Outcome: fixtureOutcome(t, "lookup-not-recorded.json")}},
		{"failed outcome", Evidence{Outcome: fixtureOutcome(t, "failed.json")}},
		{"expected-state conflict", Evidence{Error: fixtureFailure(t, "failure-expected-state-conflict.json")}},
		{"retryable failure", Evidence{Error: fixtureFailure(t, "failure-retryable.json")}},
		{"not-retryable failure", Evidence{Error: fixtureFailure(t, "failure-not-retryable.json")}},
		{"unknown failure", Evidence{Error: fixtureFailure(t, "failure-commit-unknown.json")}},
		{"unclassified failure", Evidence{Error: errors.New("unclassified")}},
		{"pre-execution refusal", Evidence{Error: submit.ErrIntentRejected}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			view := mustClassify(t, tc.evidence)
			if view.Action == "" {
				t.Fatalf("result has no action kind: %+v", view)
			}
			if (view.Action == ActionRetryOperation) != view.ResendAllowed {
				t.Fatalf("action %q disagrees with ResendAllowed=%t: %+v", view.Action, view.ResendAllowed, view)
			}
			if view.ResendAllowed && view.Action != ActionRetryOperation {
				t.Fatalf("resend allowed without the retry action: %+v", view)
			}
			if view.LookupAvailable && view.LookupUnavailable {
				t.Fatalf("lookup cannot be both available and unavailable: %+v", view)
			}
			if view.Action == ActionLookupOperation &&
				(!view.LookupRequired || !view.LookupAvailable || view.LookupUnavailable) {
				t.Fatalf("lookup action without an available authorized lookup: %+v", view)
			}
			if view.Action == ActionLookupUnavailable &&
				(!view.LookupRequired || view.LookupAvailable || !view.LookupUnavailable ||
					view.ResendAllowed || view.Resend != ResendNever) {
				t.Fatalf("lookup-unavailable action has inconsistent flags: %+v", view)
			}
			if view.LookupAvailable && view.Action != ActionLookupOperation {
				t.Fatalf("lookup flagged available but no lookup action: %+v", view)
			}
			if view.LookupUnavailable && view.ResendAllowed {
				t.Fatalf("lookup-unavailable result still allows resend: %+v", view)
			}
			switch view.Action {
			case ActionRereadList, ActionRereadTarget, ActionRereadTargetThenNewOperation:
				if !view.RereadRequired {
					t.Fatalf("action %q without RereadRequired: %+v", view.Action, view)
				}
			}
			if view.Action == ActionNone && (view.ResendAllowed || view.LookupRequired || view.RereadRequired) {
				t.Fatalf("no-action result still requires an action: %+v", view)
			}
		})
	}
}

func TestWrappedPreExecutionRefusalStaysKnown(t *testing.T) {
	view := mustClassify(t, Evidence{Error: fmt.Errorf("caller refused: %w", submit.ErrInvalidIntent)})
	if view.Category != CategoryKnownRejection || view.Write != WriteNotAppliedConfirmed {
		t.Fatalf("wrapped pre-execution refusal = %+v", view)
	}
}
