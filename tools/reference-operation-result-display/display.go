// Package operationresultdisplay turns the operation result types TEI already
// publishes into the display a person needs in order to decide what to do next.
//
// This is a display-side reference and pre-verification harness, not a product
// entry and not a new response contract. It does not build requests, execute
// operations, write data, or inspect a database. The only inputs are the
// existing public result types:
//
//   - internal/security/effectcommit/submit.Outcome (Disposition, Status,
//     OperationID) and the sentinels around Caller.Execute/Lookup,
//   - internal/failure.Failure (Kind, Retryable, HasEffectUnknown), which is
//     what internal/command and internal/saveunit errors satisfy,
//   - internal/saveunit.SaveResult (Committed, Applied, Persistence).
//
// The caller may pass whichever of those it has. A separate read attempt is
// passed beside the operation result: the list or target re-read is not a
// second result of the operation, and its failure must not be shown as one.
//
// The three starting classes are deliberately different:
//
//   - known conflict: the write was not applied (confirmed),
//   - outcome unknown: the write may or may not have happened,
//   - confirmed then re-read failed: the write is confirmed and only the
//     display refresh is unconfirmed.
//
// The display never upgrades one class into another. In particular, the
// absence of a row from a list is not evidence that the operation succeeded,
// and an unknown effect is never reported as a clean refusal.
package operationresultdisplay

import (
	"errors"
	"fmt"

	"tei/internal/failure"
	"tei/internal/saveunit"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/submit"
)

// WriteState is what the display can honestly say about the write itself.
type WriteState string

const (
	// WriteNotAppliedConfirmed: the boundary established that nothing was
	// applied (a business rejection, a known conflict, or a pre-execution
	// refusal).
	WriteNotAppliedConfirmed WriteState = "not-applied-confirmed"
	// WriteUnknown: the operation may or may not have applied its effect.
	WriteUnknown WriteState = "unknown"
	// WriteAppliedConfirmed: the operation's write is confirmed. The display
	// refresh may still be stale (see CategoryConfirmedRereadFailed).
	WriteAppliedConfirmed WriteState = "applied-confirmed"
	// WriteNotEstablished: the result says the operation did not complete, but
	// it does not establish whether a write landed.
	WriteNotEstablished WriteState = "not-established"
)

// Category is the display classification. It is display vocabulary only, not
// a new operation-result enum. Each value keeps the distinction the existing
// types establish and refuses to invent the ones they do not.
type Category string

const (
	CategoryKnownConflict         Category = "known-conflict"
	CategoryKnownRejection        Category = "known-rejection"
	CategoryOutcomeUnknown        Category = "outcome-unknown"
	CategoryConfirmed             Category = "confirmed"
	CategoryConfirmedRereadFailed Category = "confirmed-reread-failed"
	CategoryReplayed              Category = "replayed"
	CategoryLookupNotRecorded     Category = "lookup-not-recorded"
	CategoryFailed                Category = "failed"
	// CategoryConfirmedRecordUnconfirmed is the save-boundary observation
	// "Commit succeeded, but the confirmed-result record is not confirmed".
	// It is not the same DB observation as an unknown commit answer.
	CategoryConfirmedRecordUnconfirmed Category = "confirmed-record-unconfirmed"
)

// Resend is what the display says about sending the same operation again.
// ResendAllowed is true only for ResendNow. The other values say what must
// happen first; they never mean that an automatic resend is permitted.
type Resend string

const (
	// ResendNever: do not resend. The operation is confirmed already, or the
	// refusal/condition must be changed before any new operation.
	ResendNever Resend = "never"
	// ResendAfterLookup: look up the same operation identity first. Whether a
	// new operation is then safe is decided from that answer, not guessed.
	ResendAfterLookup Resend = "after-lookup"
	// ResendAfterReread: re-read the target key and decide whether to perform a
	// new explicit operation with the current version. The same request must
	// not be replayed blind.
	ResendAfterReread Resend = "after-reread-and-new-operation"
	// ResendNow: the boundary says this retryable failure did not leave an
	// unknown effect. The user may retry the same operation explicitly.
	ResendNow Resend = "retryable-now"
	// ResendNotEstablished: the result does not say whether a resend is safe.
	ResendNotEstablished Resend = "not-established"
)

// ActionKind is the machine-readable next action the display offers to the
// user. The human sentence is View.NextAction; this value is what an existing
// UI/CLI can bind to a button or command without parsing the sentence. It is
// display vocabulary, not a new operation or response contract.
type ActionKind string

const (
	// ActionNone: no further action is required (the operation is confirmed
	// and the display is current).
	ActionNone ActionKind = "none"
	// ActionRereadTarget: re-read the target key; do not re-execute the
	// operation.
	ActionRereadTarget ActionKind = "reread-target"
	// ActionRereadTargetThenNewOperation: re-read the target key and decide
	// whether to perform a new explicit operation with the current version.
	ActionRereadTargetThenNewOperation ActionKind = "reread-target-then-new-operation"
	// ActionLookupOperation: look up the same operation identity through the
	// existing result inquiry.
	ActionLookupOperation ActionKind = "lookup-operation"
	// ActionLookupUnavailable: a lookup would be needed, but the operation ID
	// or an actually usable authorized lookup entry is absent. Do not offer a
	// lookup button or recommend a resend.
	ActionLookupUnavailable ActionKind = "lookup-unavailable"
	// ActionRereadList: retry only the list read; do not resend the operation.
	ActionRereadList ActionKind = "reread-list"
	// ActionCheckInput: fix the input or authority before a new explicit
	// operation.
	ActionCheckInput ActionKind = "check-input"
	// ActionReviewReason: review the stated refusal/failure reason; change
	// the condition before a new explicit operation.
	ActionReviewReason ActionKind = "review-reason"
	// ActionRetryOperation: the contract explicitly says the same operation
	// may be retried without a prior lookup.
	ActionRetryOperation ActionKind = "retry-operation"
)

// ReadOutcome is one separate read attempt (a list or target re-read), not a
// result of the operation. Error text is never printed: a read failure must
// not leak provider detail, and the display only needs the fact that the read
// failed. The structure is a test-side input; it is not a proposed response
// field.
type ReadOutcome struct {
	Attempted bool
	Failed    bool
}

// Evidence is everything the display may use. The fields are existing public
// result values, not new response items. Outcome is the typed result preferred
// when present; Error is the boundary error when the caller has it; Save is
// the save-unit result when that boundary returned it; Reread is the separate
// read attempt.
type Evidence struct {
	Outcome *submit.Outcome
	Error   error
	Save    *saveunit.SaveResult
	Reread  ReadOutcome
	// OperationID is the operation this evidence is about and the identity to
	// look up when only an Error is available (or the Outcome has no ID). An
	// Outcome that names a different non-empty operation is not evidence about
	// this one; it cannot confirm or refuse this operation.
	OperationID string
	// FromLookup marks Outcome/Error as the answer of the result inquiry rather
	// than the original execution. A refusal to run the inquiry (for example
	// ErrIntentRejected or ErrGrantUnavailable) does not establish whether the
	// earlier attempt wrote. Callers that have not established that distinction
	// leave this false; existing execution-refusal display is then unchanged.
	FromLookup bool
	// LookupAvailable is set by the caller only when an actually usable,
	// authorized result-inquiry entry exists for this operation now. It is
	// never inferred from the presence of a result or an operation ID.
	LookupAvailable bool
}

// View is the display projection. The fields are display output, not a new
// wire contract. A UI or CLI may render them in its own language and layout.
type View struct {
	Category          Category   `json:"category"`
	Write             WriteState `json:"write"`
	Display           string     `json:"display"`
	NextAction        string     `json:"nextAction"`
	Action            ActionKind `json:"action"`
	Resend            Resend     `json:"resend"`
	ResendAllowed     bool       `json:"resendAllowed"`
	LookupRequired    bool       `json:"lookupRequired"`
	LookupAvailable   bool       `json:"lookupAvailable"`
	LookupUnavailable bool       `json:"lookupUnavailable"`
	RereadRequired    bool       `json:"rereadRequired"`
	RereadFailed      bool       `json:"rereadFailed"`
}

// Classify projects the given evidence onto a display view. It refuses
// contradictory evidence (for example, a committed save next to a known
// refusal) instead of choosing whichever looks nicer.
func Classify(ev Evidence) (View, error) {
	var view View
	have := false

	if ev.OperationID != "" && ev.Outcome != nil && ev.Outcome.OperationID != "" && ev.Outcome.OperationID != ev.OperationID {
		// An answer for another operation cannot confirm or refuse this one.
		// Keep only an inconclusive result for the requested identity.
		ev.Outcome = &submit.Outcome{Disposition: submit.Failed, OperationID: ev.OperationID}
	}
	if ev.Outcome != nil {
		view = fromOutcome(ev.Outcome)
		have = true
	}
	if ev.Error != nil {
		errView := fromError(ev.Error)
		if ev.FromLookup {
			// Any error here is about the inquiry. It says nothing about whether
			// the earlier attempt wrote, so it cannot permit a resend either.
			errView = failedResult()
		}
		if !have {
			view, have = errView, true
		} else {
			view = merge(view, errView)
		}
	}
	if ev.Save != nil {
		next, err := applySave(view, have, ev.Save)
		if err != nil {
			return View{}, err
		}
		view, have = next, true
	}
	if !have {
		return View{}, errors.New("operationresultdisplay: no result evidence was given")
	}

	if ev.Reread.Attempted && ev.Reread.Failed {
		switch view.Category {
		case CategoryConfirmed:
			view = confirmedRereadFailed()
		case CategoryConfirmedRecordUnconfirmed:
			view.RereadRequired = true
			view.Display = displayConfirmedRecordUnconfirmed + " 一覧の再読にも失敗しました。"
			view.NextAction = nextConfirmedRecordUnconfirmed
		case CategoryReplayed:
			view.RereadRequired = true
			view.Display = displayReplayed + " 一覧の再読にも失敗しました。"
			view.NextAction = nextReplayed
		}
		view.RereadFailed = true
	}

	// A lookup is guided only when both the operation identity and an actually
	// usable, authorized lookup entry are stated by the caller. Otherwise the
	// result stays unknown/unconfirmed, but the display says lookup is
	// unavailable and does not recommend resend.
	if view.Action == ActionLookupOperation {
		lookupID := ev.OperationID
		if ev.Outcome != nil && ev.Outcome.OperationID != "" {
			lookupID = ev.Outcome.OperationID
		}
		if lookupID != "" && ev.LookupAvailable {
			view.LookupAvailable = true
		} else {
			view = lookupUnavailableFor(view)
		}
	}
	return view, nil
}

// fromOutcome maps the target-neutral submit classification. The mapping is
// exhaustive on purpose: a status this display does not know is a failed
// result, never silently confirmed.
func fromOutcome(out *submit.Outcome) View {
	switch out.Disposition {
	case submit.Committed:
		return confirmed()
	case submit.Replayed:
		return replayed()
	case submit.NotCommitted:
		switch out.Status {
		case effectcommit.StatusConflict:
			return knownConflict()
		case effectcommit.StatusDenied:
			return knownRejection()
		case "":
			// submit.Caller's refusalOutcome uses NotCommitted with no Status
			// only when the intent is refused before the Runner is called.
			return preExecutionRejection()
		default:
			return failedResult()
		}
	case submit.Uncertain:
		return outcomeUnknown()
	case submit.NotRecorded:
		return lookupNotRecorded()
	case submit.Failed:
		return failedResult()
	default:
		return failedResult()
	}
}

// fromError maps the failure contract. It walks the whole unwrap chain because
// an outer wrapper can lose an inner effect-unknown flag (for example
// command.ExecutionError wraps a saveunit.SaveError). An inner unknown is
// allowed to dominate: that is the safe direction. The display never invents a
// cause; codes are not shown to the person.
func fromError(err error) View {
	// A pre-execution refusal is not evidence about a write. These sentinels
	// come from submit.Caller before the Runner is called.
	if isPreExecutionRefusal(err) {
		return preExecutionRejection()
	}

	nodes := failureNodes(err)
	if len(nodes) == 0 {
		// The type does not classify this error. Saying "no write" would be an
		// invented fact, so the display says the outcome must be looked up.
		return failedUnclassified()
	}
	for _, f := range nodes {
		if f.HasEffectUnknown() || f.Retryable() == failure.LookupFirst {
			return outcomeUnknown()
		}
	}
	for _, f := range nodes {
		if f.Kind() == failure.PartialSuccess {
			return outcomeUnknown()
		}
	}
	var expectedStateConflict *saveunit.ExpectedStateConflict
	expectedStateConflictSeen := errors.As(err, &expectedStateConflict)
	// The Invoker's catch-all is not proof that a nested store refusal came
	// before its Executor may have written. After the producer distinguishes a
	// proven conflict (COMMAND_RESOURCE_CONFLICT / COMMAND_BUSINESS_DENIED)
	// from this wrapper, do not promote a wrapped BusinessRejection back to a
	// no-write rejection here.
	catchAll := len(nodes) > 1 && nodes[0].FailureCode() == "COMMAND_EXECUTION_FAILED"
	wrappedRefusal := false
	conflict := false
	rejected := false
	for i, f := range nodes {
		if f.Kind() != failure.BusinessRejection {
			continue
		}
		if catchAll && i > 0 {
			wrappedRefusal = true
			continue
		}
		rejected = true
		if expectedStateConflictSeen || isConflictCode(f.FailureCode()) {
			conflict = true
		}
	}
	if wrappedRefusal && !rejected {
		return failedResult()
	}
	if conflict {
		return knownConflict()
	}
	if rejected {
		return knownRejectionWithCode()
	}
	// The Invoker's catch-all wraps an executor error that does not satisfy the
	// failure contract as COMMAND_EXECUTION_FAILED, and its Retryable() derives
	// "retryable" from that code alone. A plain cause does not establish that a
	// retry is safe (a deterministic pre-write refusal and an effect that may
	// have landed look the same here), so the display does not offer a blind
	// retry. A typed cause keeps its own axes, handled below.
	if unclassifiedCommandExecutionFailure(nodes) {
		return failedUnclassified()
	}
	retryable := true
	for _, f := range nodes {
		if f.Kind() != failure.TechnicalFailure || f.Retryable() != failure.Retryable {
			retryable = false
			break
		}
	}
	return failedTyped(retryable)
}

func isPreExecutionRefusal(err error) bool {
	return errors.Is(err, submit.ErrIntentRejected) ||
		errors.Is(err, submit.ErrInvalidIntent) ||
		errors.Is(err, submit.ErrGrantUnavailable)
}

// failureNodes returns every failure contract value on the unwrap chain, in
// outer-to-inner order.
func failureNodes(err error) []failure.Failure {
	var nodes []failure.Failure
	for current := err; current != nil; current = errors.Unwrap(current) {
		if f, ok := current.(failure.Failure); ok {
			nodes = append(nodes, f)
		}
	}
	return nodes
}

// unclassifiedCommandExecutionFailure reports the Invoker's catch-all wrapper
// around a cause that does not itself satisfy the failure contract. The wrapper's
// code says "retryable" but cannot have established that from the cause.
func unclassifiedCommandExecutionFailure(nodes []failure.Failure) bool {
	if len(nodes) != 1 {
		return false
	}
	outer := nodes[0]
	if outer.FailureCode() != "COMMAND_EXECUTION_FAILED" {
		return false
	}
	cause := outer.FailureCause()
	if cause == nil {
		return false
	}
	_, classified := failure.AsFailure(cause)
	return !classified
}

// isConflictCode names the existing public codes that establish a conflict.
// This is not a list of all business refusals: an unknown code stays a refusal,
// not a guessed conflict.
func isConflictCode(code string) bool {
	switch code {
	case "COMMAND_RESOURCE_CONFLICT", "SAVE_DETAIL_DIGEST_CONFLICT", "SAVE_EXPECTED_STATE_CONFLICT":
		return true
	default:
		return false
	}
}

// merge combines the typed outcome with an error seen beside it. Unknown is
// the safety floor: an inner unknown may not be erased by an outer clean
// refusal, and a known refusal may explain an otherwise unclassified failure.
func merge(outcomeView, errView View) View {
	if errView.Category == CategoryOutcomeUnknown || outcomeView.Category == CategoryOutcomeUnknown {
		if errView.Category == CategoryOutcomeUnknown {
			return errView
		}
		return outcomeView
	}
	if (errView.Category == CategoryKnownRejection || errView.Category == CategoryKnownConflict) &&
		(outcomeView.Category == CategoryFailed) {
		return errView
	}
	return outcomeView
}

// applySave adds the save-boundary observation. A committed save with an
// otherwise unknown operation result is its own case: the rows are stored but
// the confirmed-result record is unconfirmed. A committed save contradicts a
// known refusal; that is refused as inconsistent evidence rather than hidden.
func applySave(view View, have bool, save *saveunit.SaveResult) (View, error) {
	if !have {
		if !save.Committed {
			return View{}, errors.New("operationresultdisplay: an uncommitted save result needs an error saying why")
		}
		return confirmed(), nil
	}
	if save.Committed {
		switch view.Category {
		case CategoryConfirmed, CategoryReplayed, CategoryConfirmedRereadFailed, CategoryConfirmedRecordUnconfirmed:
			return view, nil
		case CategoryOutcomeUnknown:
			return confirmedRecordUnconfirmed(), nil
		default:
			return View{}, fmt.Errorf("operationresultdisplay: a committed save contradicts a %s result", view.Category)
		}
	}
	switch view.Category {
	case CategoryConfirmed, CategoryReplayed, CategoryConfirmedRereadFailed, CategoryConfirmedRecordUnconfirmed:
		return View{}, fmt.Errorf("operationresultdisplay: an uncommitted save contradicts the confirmed result %s", view.Category)
	}
	return view, nil
}

// --- constructors ----------------------------------------------------------

const (
	displayKnownConflict = "既知の競合: 書込みは行われていません（書込み無しが確認済み）。"
	nextKnownConflict    = "対象キーを権限に従って再読し、現在の内容を確認してから、改めて明示的に操作してください。"

	displayKnownRejection = "拒否: 条件を満たさないため、書込みは行われていません。"
	nextKnownRejection    = "理由を確認し、条件を満たす場合は改めて明示的に操作してください。"

	displayRejectedWithCode = "拒否: 境界が規範化された理由を返しました（書込みは行われていません）。"
	nextRejectedWithCode    = "理由を確認し、条件を満たす場合は改めて明示的に操作してください。"

	displayPreExecutionRejection = "拒否（未実行）: 操作は実行されていません（書込み無し）。"
	nextPreExecutionRejection    = "入力または権限を確認してください。"

	displayOutcomeUnknown = "結果不明: 操作が確定したかどうかを確認できません（書込みの有無は未決です）。"
	nextOutcomeUnknown    = "同じ操作IDの実行結果を照会してください。一覧から消えたことや一覧の再読結果を、確定の根拠にしないでください。"

	displayConfirmed = "確定: 操作は確定しました。"
	nextConfirmed    = "表示を最新にする必要があるときだけ、一覧を読み直してください。操作を再送しないでください。"

	displayConfirmedRereadFailed = "確定済み（再読失敗）: 操作は確定しましたが、一覧の再読に失敗し、表示の更新だけ確認できていません。"
	nextConfirmedRereadFailed    = "「一覧を読み直す」で読み取りだけをやり直してください。操作を再送しないでください。"

	displayReplayed = "確定済み（記録再確認）: この操作は既に確定しています。今回の送信では書き込んでいません。"
	nextReplayed    = "対象キーを再読して表示を最新にしてください。操作を再送しないでください。"

	displayLookupNotRecorded = "記録なし: 同じ操作IDの確定記録は見つかりませんでした（記録の不在だけでは未実施を証明できません）。"
	nextLookupNotRecorded    = "権限に従って対象キーを再読し、業務の照会で現在の状態を確認してください。同じ操作を自動で再送しないでください。"

	displayFailedTyped          = "失敗: 操作は完了しませんでした（結果不明ではありません）。"
	nextFailedTypedRetryable    = "同じ操作を再試行できます。再試行しても失敗する場合は原因を確認してください。"
	nextFailedTypedNotRetryable = "原因を確認し、条件が整ってから改めて明示的に操作してください。"

	displayFailedResult = "失敗: 操作は完了しませんでした。確定したかどうかは確認できません。"
	nextFailedResult    = "同じ操作IDの実行結果を照会してください。一覧の再読結果を確定の根拠にしないでください。"

	displayConfirmedRecordUnconfirmed = "確定済み・記録未確認: 書込みは確定していますが、操作結果の記録を確認できていません。"
	nextConfirmedRecordUnconfirmed    = "同じ操作IDの実行結果を照会し、対象キーを権限に従って再読してください。操作を再送しないでください。"

	displayLookupUnavailableSuffix                  = " 照会不可: 操作IDまたは認可済み照会入口がありません。再送しないでください。"
	nextLookupUnavailable                           = "照会入口が使えないため結果を確認できません。同じ操作を再送しないでください。読み直して期待した値になっていても、この操作が書いた証拠にはなりません。"
	nextConfirmedRecordUnconfirmedLookupUnavailable = "対象キーを権限に従って再読してください。照会入口が使えないため、操作結果の記録は照会できません。操作を再送しないでください。"
)

// lookupUnavailableFor is applied when a result needs a lookup but the caller
// did not establish both an operation ID and an actually usable authorized
// lookup entry. It keeps the result category, but offers no lookup action and
// no resend.
func lookupUnavailableFor(view View) View {
	view.Action = ActionLookupUnavailable
	view.LookupAvailable = false
	view.LookupUnavailable = true
	view.Resend = ResendNever
	view.ResendAllowed = false
	view.Display += displayLookupUnavailableSuffix
	if view.Category == CategoryConfirmedRecordUnconfirmed {
		view.NextAction = nextConfirmedRecordUnconfirmedLookupUnavailable
	} else {
		view.NextAction = nextLookupUnavailable
	}
	return view
}

func knownConflict() View {
	return View{
		Category: CategoryKnownConflict, Write: WriteNotAppliedConfirmed,
		Display: displayKnownConflict, NextAction: nextKnownConflict,
		Action: ActionRereadTargetThenNewOperation,
		Resend: ResendAfterReread, ResendAllowed: false, RereadRequired: true,
	}
}

func knownRejection() View {
	return View{
		Category: CategoryKnownRejection, Write: WriteNotAppliedConfirmed,
		Display: displayKnownRejection, NextAction: nextKnownRejection,
		Action: ActionReviewReason,
		Resend: ResendAfterReread, ResendAllowed: false,
	}
}

func knownRejectionWithCode() View {
	return View{
		Category: CategoryKnownRejection, Write: WriteNotAppliedConfirmed,
		Display: displayRejectedWithCode, NextAction: nextRejectedWithCode,
		Action: ActionReviewReason,
		Resend: ResendAfterReread, ResendAllowed: false,
	}
}

func preExecutionRejection() View {
	return View{
		Category: CategoryKnownRejection, Write: WriteNotAppliedConfirmed,
		Display: displayPreExecutionRejection, NextAction: nextPreExecutionRejection,
		Action: ActionCheckInput,
		Resend: ResendNever, ResendAllowed: false,
	}
}

func outcomeUnknown() View {
	return View{
		Category: CategoryOutcomeUnknown, Write: WriteUnknown,
		Display: displayOutcomeUnknown, NextAction: nextOutcomeUnknown,
		Action: ActionLookupOperation,
		Resend: ResendAfterLookup, ResendAllowed: false, LookupRequired: true,
	}
}

func confirmed() View {
	return View{
		Category: CategoryConfirmed, Write: WriteAppliedConfirmed,
		Display: displayConfirmed, NextAction: nextConfirmed,
		Action: ActionNone,
		Resend: ResendNever, ResendAllowed: false,
	}
}

func confirmedRereadFailed() View {
	return View{
		Category: CategoryConfirmedRereadFailed, Write: WriteAppliedConfirmed,
		Display: displayConfirmedRereadFailed, NextAction: nextConfirmedRereadFailed,
		Action: ActionRereadList,
		Resend: ResendNever, ResendAllowed: false, RereadRequired: true,
	}
}

func replayed() View {
	return View{
		Category: CategoryReplayed, Write: WriteAppliedConfirmed,
		Display: displayReplayed, NextAction: nextReplayed,
		Action: ActionRereadTarget,
		Resend: ResendNever, ResendAllowed: false, RereadRequired: true,
	}
}

func lookupNotRecorded() View {
	return View{
		Category: CategoryLookupNotRecorded, Write: WriteNotEstablished,
		Display: displayLookupNotRecorded, NextAction: nextLookupNotRecorded,
		Action: ActionRereadTarget,
		Resend: ResendAfterReread, ResendAllowed: false, RereadRequired: true,
	}
}

func failedTyped(retryable bool) View {
	view := View{
		Category: CategoryFailed, Write: WriteNotEstablished,
		Display: displayFailedTyped, NextAction: nextFailedTypedNotRetryable,
		Action: ActionReviewReason,
		Resend: ResendNever, ResendAllowed: false,
	}
	if retryable {
		view.NextAction = nextFailedTypedRetryable
		view.Action = ActionRetryOperation
		view.Resend = ResendNow
		view.ResendAllowed = true
	}
	return view
}

// failedResult is for a Failed submit outcome where the display does not have
// the error's axes. It does not say the write was absent.
func failedResult() View {
	return View{
		Category: CategoryFailed, Write: WriteNotEstablished,
		Display: displayFailedResult, NextAction: nextFailedResult,
		Action: ActionLookupOperation,
		Resend: ResendNotEstablished, ResendAllowed: false, LookupRequired: true,
	}
}

// failedUnclassified is for an error that does not satisfy the failure
// contract. The write may or may not have landed.
func failedUnclassified() View {
	return failedResult()
}

func confirmedRecordUnconfirmed() View {
	return View{
		Category: CategoryConfirmedRecordUnconfirmed, Write: WriteAppliedConfirmed,
		Display: displayConfirmedRecordUnconfirmed, NextAction: nextConfirmedRecordUnconfirmed,
		Action: ActionLookupOperation,
		Resend: ResendNever, ResendAllowed: false, LookupRequired: true, RereadRequired: true,
	}
}
