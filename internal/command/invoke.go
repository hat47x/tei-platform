package command

import (
	"context"
	"errors"
	"fmt"

	"tei/internal/applicationview"
	"tei/internal/core"
	"tei/internal/failure"
	"tei/internal/ir"
	"tei/internal/saveunit"
	"tei/internal/semantic"
)

// Requestは、Commandを実行する呼出しの入力である。
type Request struct {
	Application core.CanonicalID  `json:"application"`
	Pattern     core.CanonicalID  `json:"pattern"`
	Capability  core.CanonicalID  `json:"capability"`
	Inputs      map[string]string `json:"inputs,omitempty"`
	// ExpectedStateは、変更の前提として呼出し側が読んだ属性値である。
	// キーは属性の完全IDまたは一意な局所名、値は読んだ値で、nilはSQL NULLを
	// 期待する。変更欄（Inputs・Rows）とは別に持ち、書込みと同じUPDATEまたは
	// DELETEの条件へ運ぶ。マップがnilなら前提を述べていない。空文字は値でありNULLではない。
	ExpectedState map[string]*string `json:"expectedState,omitempty"`
	// ExpectedVersionは、呼出し側が読んだ業務版である。対応する永続化
	// マッピングが版列を宣言している更新で必須であり、ストアは旧版の比較と
	// 次版の書込みを同じUPDATE文で行う。nilは「版を述べていない」であり、
	// 版列を持つDataでは任意一致として扱わず、更新も削除も拒否する。
	ExpectedVersion *string `json:"expectedVersion,omitempty"`
	// DetailDigestは、呼出し側が見出しと一緒に読んだ明細の集合の要約値である。
	// 能力が `detailGuard digest` を宣言しているときに必須で、保存と同じ取引で
	// 照合する。宣言のない能力に渡すと、黙って捨てずに拒否する。
	DetailDigest string `json:"detailDigest,omitempty"`
	// Rowsは、親1件に明細行が付く保存（save_collection）の明細行である。
	// 一つの map が一行を表し、キーは属性の局所名（"line_no" など）、値は
	// 文字列の属性値である。予約名 "_kind" は行の操作を表し、create・update・
	// delete のいずれかを取る。親の属性値は Inputs に置き、明細の属性値は
	// ここに置くので、同じ名前の属性が両方に現れても混同されない。
	//
	// 行の適用の意味は差分である。明示した削除操作（_kind=delete）だけが
	// 行を消し、渡さなかった行を勝手に消さない。
	Rows []map[string]string `json:"rows,omitempty"`
	// periodDate names the ExpectedState entry the Invoker added so that the
	// period is judged on the stored row. ReferenceDataExecutor compares only it.
	periodDate core.CanonicalID
}

// Resultは、Commandの正常終了で得られる業務上の結末と効果である。
// 実行そのものの失敗はResultではなくerrorで返す。
type Result struct {
	Outcome *semantic.Outcome    `json:"outcome,omitempty"`
	Effect  *semantic.DataEffect `json:"effect,omitempty"`
	// OutcomeUndetermined states why the executor did not return an outcome
	// although the capability declares some. A capability may declare several
	// outcomes, and no declared rule selects one of them; an executor that
	// picked one anyway would report a decision nobody made. Nil Outcome with
	// this set means "not determined", which is different from "the capability
	// declares no outcome".
	OutcomeUndetermined string `json:"outcomeUndetermined,omitempty"`
	// AuthorizationMode names the authorization decision that let this
	// execution run. It is set by the Invoker, never by an Executor.
	AuthorizationMode AuthorizationMode `json:"authorizationMode,omitempty"`
	// Applied lists the data operations the executor actually applied. An
	// executor that cannot enumerate them leaves it nil, and the record then
	// holds only the declared and reported effects.
	Applied []AppliedOperation `json:"applied,omitempty"`
	// Persistence reports whether an independent observer saw the declared
	// effect after Commit. The Invoker sets it after a successful execution;
	// an Executor must leave it empty.
	Persistence PersistenceState `json:"persistence,omitempty"`
}

// Executorは、宣言されたCommandを実際に実行する側の契約である。
// 実装はL4（Plugin・Provider）に置き、このパッケージは境界だけを持つ。
//
// 取引への参加は契約に含まない。InvokerはUnitOfWorkがある場合にBegin・
// Commit・Rollbackを呼ぶが、Executorが同じ取引へ参加することは要求しない。
// そのため、Executorが成功した後にdeclaredEffectと異なる効果・結末・適用
// 操作を返した場合、巻き戻し済みとは断定できない。Invokerはそのような
// 契約違反をEffectUnknownの付いたExecutionErrorとして返し、
// LifecycleInvokerはunknownとして記録する（rejectedとしては記録しない）。
// 適用の有無を確定させるには、Executor側が同じ取引へ参加するか、実行後に
// 独立した観測で確かめる必要がある。参照実装の`ReferenceExecutor`は
// プロセス内のStoreを書き換えるだけで、外部の永続化を持たない。
type Executor interface {
	Execute(ctx context.Context, request Request) (Result, error)
}

// Authorizerは、Commandの実行前に呼出しの可否を決める契約である。
// 認可の正本や権限の付与は提供せず、L4の実装へ委ねる。
type Authorizer interface {
	Authorize(ctx context.Context, request Request) error
}

// ReferenceAuthorizer is an explicit "allow every request" authorizer. A
// reference execution that has no real identity or grant source must still say
// that it chose to run without authorization; a nil Authorizer is refused.
type ReferenceAuthorizer struct{}

// Authorize allows the request. It records no grant and evaluates no rule.
func (ReferenceAuthorizer) Authorize(context.Context, Request) error { return nil }

// ExecutionErrorは、業務上の結末ではなく、呼出しの前提・実行環境・契約の不備を表す。
type ExecutionError struct {
	Code    string
	Message string
	Cause   error
	// EffectUnknownは、呼出しが失敗してもデータ効果が適用された可能性がある
	// ことを示す。Commit失敗やRollback失敗など、適用有無を確定できない場合に
	// 立てる。Lifecycleはこの印を見てunknownとして記録し、再送を拒否する。
	EffectUnknown bool
}

func (e *ExecutionError) Error() string { return e.Code + ": " + e.Message }

// ReportedFailure returns the machine-readable failure an entrance should
// report for err, and whether it has one.
//
// Every entrance answers the same way, because the answer is a property of the
// error, not of the entrance: an ExecutionError already carries the reason the
// caller branches on, and the remedy differs by code (supply an input, open the
// period, obtain authority, retry after a commit failure). A per-entrance
// allow-list is therefore wrong twice over — it hides reasons the core already
// made machine-readable, and the lists drift apart (#3807: the CLI flattened 15
// of 21 codes and knew seven, the Studio knew one).
//
// The second return value is the message without the "CODE: " prefix, so a
// caller that reads code and message separately does not see the code twice.
func ReportedFailure(err error) (string, string, bool) {
	// "Only part of the work was applied" is checked before "the effect may be
	// unknown", because it says more: unknown means nothing is known, while a
	// partial success means some effects certainly landed. A caller that reads
	// unknown alone has to ask the provider anyway; a caller that reads partial
	// knows the remaining work is what is left, not the whole request.
	//
	// The retry policy is unchanged: a partial result is still looked up before it
	// is sent again (Failure.Retryable), so this ordering does not invite a blind
	// resend. X-TEA's bulk update had no way to say "partly done" at all (knowledge
	// inventory F-14), so this is the meaning it lacked, expressed at the boundary.
	if isPartialSuccess(err) {
		return "COMMAND_PARTIAL_SUCCESS", err.Error(), true
	}
	// "The effect may already be applied" dominates the specific code, because
	// it changes what the caller must do: a blind retry can apply the change
	// twice. Any ExecutionError can carry the flag, and so can a wrapped error
	// whose cause does, so this is checked before the code is reported.
	// A known effect is answered the same way: a caller that reads only the code
	// would otherwise resend a committed save, or call it refused.
	if EffectMayBeUnknown(err) || knownEffect(err) {
		return "COMMAND_EFFECT_UNKNOWN", err.Error(), true
	}
	var execution *ExecutionError
	if errors.As(err, &execution) {
		return execution.Code, execution.Message, true
	}
	return "", "", false
}
func (e *ExecutionError) Unwrap() error { return e.Cause }

// FailureCode returns the machine-readable failure code.
func (e *ExecutionError) FailureCode() string { return e.Code }

// FailureMessage returns the human-readable failure message.
func (e *ExecutionError) FailureMessage() string { return e.Message }

// FailureCause returns the underlying error, if any.
func (e *ExecutionError) FailureCause() error { return e.Cause }

// Kind classifies the business meaning of the failure.
func (e *ExecutionError) Kind() failure.Kind {
	switch e.Code {
	case "COMMAND_NOT_DECLARED",
		"INVALID_COMMAND_INPUT",
		"COMMAND_EXECUTOR_UNAVAILABLE",
		"COMMAND_AUTHORIZER_UNAVAILABLE",
		"COMMAND_UNAUTHORIZED",
		"COMMAND_PERIOD_CLOSED",
		"COMMAND_BUSINESS_DENIED",
		"COMMAND_RESOURCE_CONFLICT":
		return failure.BusinessRejection
	case "COMMAND_TRANSACTION_BEGIN_FAILED",
		"COMMAND_ROLLBACK_FAILED",
		"COMMAND_COMMIT_FAILED",
		"COMMAND_PERIOD_STATE_UNAVAILABLE",
		"COMMAND_PERIOD_SCOPE_UNKNOWN",
		"COMMAND_PERIOD_STATE_FAILED",
		"COMMAND_PERIOD_SCOPE_UNAVAILABLE",
		"COMMAND_EXECUTION_FAILED",
		"COMMAND_RECORD_FAILED",
		"UNDECLARED_COMMAND_EFFECT",
		"UNDECLARED_COMMAND_OUTCOME",
		"TIMEOUT":
		return failure.TechnicalFailure
	default:
		return failure.TechnicalFailure
	}
}

// Retryable reports whether the caller may safely retry the same operation
// identity after this failure.
func (e *ExecutionError) Retryable() failure.RetryPolicy {
	base := failure.NotRetryable
	switch e.Code {
	case "COMMAND_NOT_DECLARED",
		"INVALID_COMMAND_INPUT",
		"COMMAND_AUTHORIZER_UNAVAILABLE",
		"COMMAND_UNAUTHORIZED",
		"COMMAND_PERIOD_CLOSED",
		"COMMAND_PERIOD_STATE_UNAVAILABLE",
		"COMMAND_PERIOD_SCOPE_UNKNOWN",
		"COMMAND_PERIOD_STATE_FAILED",
		"COMMAND_PERIOD_SCOPE_UNAVAILABLE",
		"UNDECLARED_COMMAND_EFFECT",
		"UNDECLARED_COMMAND_OUTCOME",
		"COMMAND_BUSINESS_DENIED",
		"COMMAND_RESOURCE_CONFLICT":
		base = failure.NotRetryable
	case "COMMAND_EXECUTOR_UNAVAILABLE",
		"COMMAND_TRANSACTION_BEGIN_FAILED",
		"COMMAND_ROLLBACK_FAILED",
		"COMMAND_COMMIT_FAILED",
		"COMMAND_EXECUTION_FAILED",
		"COMMAND_RECORD_FAILED",
		"PROVIDER_PARTIAL",
		"TIMEOUT":
		base = failure.Retryable
	default:
		base = failure.NotRetryable
	}
	if e.EffectUnknown || knownEffect(e.Cause) {
		return failure.LookupFirst
	}
	return base
}

// HasEffectUnknown reports whether the failure may have left partial effects
// applied.
func (e *ExecutionError) HasEffectUnknown() bool { return e.EffectUnknown }

// NewUnknownExecutionErrorは、適用有無が確定しない実行失敗を作る。
// L4（Plugin・Provider）が部分適用の可能性を報告するために使う。
func NewUnknownExecutionError(code, message string, cause error) *ExecutionError {
	return &ExecutionError{Code: code, Message: message, Cause: cause, EffectUnknown: true}
}

// EffectMayBeUnknownは、失敗した呼出しのデータ効果が適用された可能性があるかを
// 返す。未知のerrorは「適用されていない」と決めつけない。
//
// 外側のExecutionErrorがEffectUnknown=falseでも、そのCauseに効果不明を告げる
// Store失敗が入っていることがある。外側の印だけを読むと、実際には適用された
// 可能性がある呼出しを確定した拒否として扱ってしまうため、原因を辿って
// どれか一つでも不明を告げるならtrueにする。
func EffectMayBeUnknown(err error) bool {
	return errorChainMayHaveUnknownEffect(err, 0)
}

// knownEffect reports whether err asks for a lookup although its effect is known,
// such as a required record that could not be stored after the commit. It is not
// an unknown effect, and it must not be sent again either.
func knownEffect(err error) bool {
	classified, ok := failure.AsFailure(err)
	return ok && classified.Retryable() == failure.LookupFirst && !EffectMayBeUnknown(err)
}

func errorChainMayHaveUnknownEffect(err error, depth int) bool {
	if err == nil || depth > 100 {
		return false
	}
	if unknown, ok := err.(interface{ HasEffectUnknown() bool }); ok && unknown.HasEffectUnknown() {
		return true
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			if errorChainMayHaveUnknownEffect(cause, depth+1) {
				return true
			}
		}
	}
	return errorChainMayHaveUnknownEffect(errors.Unwrap(err), depth+1)
}

// effectContractViolationは、Executorが実行された後に宣言から外れた結果を
// 返したことを表す。データ効果が適用された可能性があるため、常にunknownの印を
// 立てる。Executor契約はUnitOfWorkへの取引参加を要求していないので、参照用の
// UnitOfWorkがあっても巻き戻し済みとは断定できない。
func effectContractViolation(code, message string) *ExecutionError {
	return &ExecutionError{Code: code, Message: message, EffectUnknown: true}
}

// wrapTimeout wraps an ExecutionError with a TIMEOUT code if the underlying
// cause is a context deadline exceeded. It preserves the EffectUnknown flag.
func wrapTimeout(err error) error {
	var executionError *ExecutionError
	if errors.As(err, &executionError) {
		if errors.Is(executionError.Cause, context.DeadlineExceeded) {
			executionError.Code = "TIMEOUT"
			executionError.Message = "operation timed out: " + executionError.Message
			return executionError
		}
	}
	return err
}

// Invokerは、宣言とExecutorの間に立ち、入力の検証・実行・結末の照合・取引を行う。
type Invoker struct {
	World      ir.World
	Executor   Executor
	UnitOfWork UnitOfWork
	Periods    PeriodState
	Authorizer Authorizer
	Recorder   Recorder
	// PersistenceObserver, when set, performs an independent read after a
	// successful Commit. A nil observer leaves persistence as not-observed;
	// it never means "not persisted".
	PersistenceObserver PersistenceObserver
	// DurableStore is the composition's claim that this boundary has a durable
	// store behind it. The Invoker does not verify it. false makes persistence
	// not-applicable (a reference run), so "not observed" is not printed when
	// there is nothing that could have stored the effect.
	DurableStore bool
}

// Invokeは、Commandを実行する。入力の不備、Executorの不在、実行の失敗、
// 宣言されていない結末、取引の失敗は、いずれもExecutionErrorとして返す。
func (i Invoker) Invoke(ctx context.Context, request Request) (Result, error) {
	// The plan reads preconditions under their reserved names, so one stated
	// only in the typed field is handed over under the same name.
	planInputs := make(map[string]string, len(request.Inputs)+len(request.ExpectedState))
	for attribute, value := range request.ExpectedState {
		if value != nil {
			planInputs[ExpectedStateInputPrefix+attribute] = *value
		}
	}
	for name, value := range request.Inputs {
		planInputs[name] = value
	}
	plan, err := applicationview.BuildCommandPlan(i.World, request.Application, request.Pattern, request.Capability, planInputs)
	if err != nil {
		return Result{}, &ExecutionError{Code: "COMMAND_NOT_DECLARED", Message: err.Error(), Cause: err}
	}
	writeInputs, expectedState, expectedVersion, err := extractCheckInputs(plan, request.Inputs)
	if err != nil {
		return Result{}, &ExecutionError{Code: "INVALID_COMMAND_INPUT", Message: err.Error(), Cause: err}
	}
	// The contract has two spellings for a precondition: the typed Request
	// fields and the reserved input names. When both name the same field,
	// verify that they agree; a duplicate of the same value is not an
	// overwrite, while a mismatch is refused. An explicitly empty state map is
	// not silently filled from a second source either.
	if expectedVersion != nil {
		if request.ExpectedVersion == nil {
			request.ExpectedVersion = expectedVersion
		} else if *request.ExpectedVersion != *expectedVersion {
			return Result{}, &ExecutionError{
				Code:    "INVALID_COMMAND_INPUT",
				Message: "the business version is stated with different values in Request.ExpectedVersion and as a reserved input name; the mismatch is refused",
			}
		}
	}
	if len(expectedState) > 0 {
		if request.ExpectedState == nil {
			request.ExpectedState = expectedState
		} else {
			if len(request.ExpectedState) == 0 {
				return Result{}, &ExecutionError{
					Code:    "INVALID_COMMAND_INPUT",
					Message: "expected state is an explicit empty map and also stated as reserved input names; the second source is refused",
				}
			}
			merged := make(map[string]*string, len(request.ExpectedState)+len(expectedState))
			for attribute, value := range request.ExpectedState {
				merged[attribute] = value
			}
			for attribute, value := range expectedState {
				if prior, duplicate := merged[attribute]; duplicate {
					if prior == nil || value == nil || *prior != *value {
						return Result{}, &ExecutionError{
							Code:    "INVALID_COMMAND_INPUT",
							Message: fmt.Sprintf("expected state for %s is stated both in Request.ExpectedState and as a reserved input name with different values; the mismatch is refused", attribute),
						}
					}
					continue
				}
				merged[attribute] = value
			}
			request.ExpectedState = merged
		}
	}
	request.Inputs = writeInputs
	if !plan.Ready {
		message := "command input is not ready"
		if len(plan.Missing) > 0 {
			message = fmt.Sprintf("missing inputs: %v", plan.Missing)
		} else if len(plan.Invalid) > 0 {
			message = fmt.Sprintf("invalid input %s: %s", plan.Invalid[0].Input, plan.Invalid[0].Message)
		}
		return Result{}, &ExecutionError{Code: "INVALID_COMMAND_INPUT", Message: message}
	}
	if i.Executor == nil {
		return Result{}, &ExecutionError{Code: "COMMAND_EXECUTOR_UNAVAILABLE", Message: "no executor is configured for this command boundary"}
	}
	// Authorization is an explicit decision, not an optional decoration. A
	// reference execution must pass ReferenceAuthorizer and say so, so an
	// unconfigured Host cannot silently execute without a decision. Authorization
	// precedes the period check because the period state can disclose business
	// facts (whether a period is closed) to a caller that is not permitted to run
	// the command at all.
	if i.Authorizer == nil {
		return Result{}, &ExecutionError{Code: "COMMAND_AUTHORIZER_UNAVAILABLE", Message: "no authorizer is configured; command execution requires an explicit authorization decision"}
	}
	if err := i.Authorizer.Authorize(ctx, request); err != nil {
		return Result{}, &ExecutionError{Code: "COMMAND_UNAUTHORIZED", Message: err.Error(), Cause: err}
	}
	mode := authorizationModeOf(i.Authorizer)
	var plannedEffect *semantic.DataEffect
	if plan.Effect != nil {
		plannedEffect = &semantic.DataEffect{Kind: semantic.DataEffectKind(plan.Effect.Kind), Data: plan.Effect.Data}
	}
	if err := checkDatasourceAccess(i.World, request, plannedEffect); err != nil {
		return Result{}, err
	}
	if err := i.checkPeriod(ctx, plan, businessDate(plan)); err != nil {
		return Result{}, err
	}
	if err := i.requireStoredDate(ctx, &request, plan); err != nil {
		return Result{}, err
	}
	if i.UnitOfWork == nil {
		result, err := i.execute(ctx, request, plan)
		if err != nil {
			return result, wrapTimeout(err)
		}
		result.Persistence = i.observePersistence(ctx, request, declaredEffect(plan))
		result.AuthorizationMode = mode
		return result, nil
	}
	transaction, err := i.UnitOfWork.Begin(ctx)
	if err != nil {
		return Result{}, wrapTimeout(&ExecutionError{Code: "COMMAND_TRANSACTION_BEGIN_FAILED", Message: err.Error(), Cause: err})
	}
	result, err := i.execute(ctx, request, plan)
	if err != nil {
		if rollbackErr := transaction.Rollback(ctx); rollbackErr != nil {
			return Result{}, wrapTimeout(&ExecutionError{
				Code:          "COMMAND_ROLLBACK_FAILED",
				Message:       fmt.Sprintf("%s (rollback also failed: %s)", err.Error(), rollbackErr.Error()),
				Cause:         err,
				EffectUnknown: true,
			})
		}
		return Result{}, wrapTimeout(err)
	}
	if err := transaction.Commit(ctx); err != nil {
		_ = transaction.Rollback(ctx)
		return Result{}, wrapTimeout(&ExecutionError{
			Code:          "COMMAND_COMMIT_FAILED",
			Message:       err.Error(),
			Cause:         err,
			EffectUnknown: true,
		})
	}
	result.Persistence = i.observePersistence(ctx, request, declaredEffect(plan))
	result.AuthorizationMode = mode
	return result, nil
}

// declaredEffect projects the plan's declared effect for the persistence
// observer. It returns nil when the capability declares no effect.
func declaredEffect(plan applicationview.CommandPlan) *semantic.DataEffect {
	if plan.Effect == nil {
		return nil
	}
	return &semantic.DataEffect{Kind: semantic.DataEffectKind(plan.Effect.Kind), Data: plan.Effect.Data}
}

func (i Invoker) checkPeriod(ctx context.Context, plan applicationview.CommandPlan, date string) error {
	if plan.Period == nil {
		return nil
	}
	if i.Periods == nil {
		return &ExecutionError{Code: "COMMAND_PERIOD_STATE_UNAVAILABLE", Message: fmt.Sprintf("period %s is declared but no period state is configured", plan.Period.ID)}
	}
	if plan.Effect == nil {
		return nil
	}
	scope, scopeErr := applicationview.ScopeFor(*plan.Period, date)
	if scopeErr != nil {
		return &ExecutionError{Code: "COMMAND_PERIOD_SCOPE_UNKNOWN", Message: scopeErr.Error(), Cause: scopeErr}
	}
	closed, answered, err := scopeClosed(ctx, i.Periods, scope)
	if err != nil {
		return &ExecutionError{Code: "COMMAND_PERIOD_STATE_FAILED", Message: err.Error(), Cause: err}
	}
	if !answered {
		// A period split by a closing day cannot be answered by a state that only
		// knows whole months: reading the month's closure as the half's closure
		// would refuse or allow the wrong half.
		return &ExecutionError{Code: "COMMAND_PERIOD_SCOPE_UNAVAILABLE", Message: fmt.Sprintf("period %s is split by a closing day but the period state cannot answer for a half month", plan.Period.ID)}
	}
	if !closed {
		return nil
	}
	// A closed period that declares `correction via <capability>` allows a change
	// only through that capability. The declaration was validated but never read
	// here, so any capability could change a closed period (D-9).
	if err := CorrectionCheck(plan, plan.Capability); err != nil {
		return err
	}
	// The declared correction capability is the one way through the closure. If
	// closed-rejects also refused it, the two declarations would contradict each
	// other: the period says "this capability may correct" and "no change of this
	// kind", and the correction could never run. The exemption is narrow: only the
	// capability the period itself names.
	if plan.Period.Correction != "" && plan.Capability == plan.Period.Correction {
		return nil
	}
	for _, rejected := range plan.Period.ClosedRejects {
		if rejected == plan.Effect.Kind {
			return &ExecutionError{Code: "COMMAND_PERIOD_CLOSED", Message: fmt.Sprintf("period %s is closed for %s", plan.Period.ID, plan.Effect.Kind)}
		}
	}
	return nil
}

// requireStoredDate ties a period split by a closing day to the stored row. The
// date chooses the half, so a date the caller merely supplies could name an open
// half for a row of a closed one. An update or a delete therefore writes only
// while the row still has that date: the one stated as read, or else the input.
// The added date guards the row; it is not a value the caller read, so an update
// of a Data without a version still has to state it (applyPostgresExpectations).
func (i Invoker) requireStoredDate(ctx context.Context, request *Request, plan applicationview.CommandPlan) error {
	period := plan.Period
	if period == nil || period.ClosingDay == 0 || plan.Effect == nil {
		return nil
	}
	kind := semantic.DataEffectKind(plan.Effect.Kind)
	if kind != semantic.DataEffectUpdate && kind != semantic.DataEffectDelete {
		return nil
	}
	// A closure that cannot refuse this change needs no date from the row.
	refusable := period.Correction != "" && plan.Capability != period.Correction
	for _, rejected := range period.ClosedRejects {
		refusable = refusable || (rejected == plan.Effect.Kind && plan.Capability != period.Correction)
	}
	if !refusable {
		return nil
	}
	attribute := period.BusinessDate
	// The same attribute may be stated under its ID and its local name. Resolve
	// both as the save does, so the answer does not depend on which is read first.
	attributes := dataAttributes(i.World, plan.Effect.Data)
	var stated []*string
	for name, value := range request.ExpectedState {
		if resolved, ok := expectedAttribute(attributes, name); ok && resolved == attribute {
			stated = append(stated, value)
		}
	}
	if len(stated) > 0 {
		for _, other := range stated[1:] {
			if (other == nil) != (stated[0] == nil) || (other != nil && *other != *stated[0]) {
				return &ExecutionError{Code: "INVALID_COMMAND_INPUT", Message: fmt.Sprintf("expected state names %s more than once with different values", attribute)}
			}
		}
		if stated[0] == nil {
			return i.checkPeriod(ctx, plan, "")
		}
		return i.checkPeriod(ctx, plan, *stated[0])
	}
	date := businessDate(plan)
	expected := map[string]*string{string(attribute): &date}
	for name, value := range request.ExpectedState {
		expected[name] = value
	}
	request.ExpectedState = expected
	request.periodDate = attribute
	return nil
}

func businessDate(plan applicationview.CommandPlan) string {
	if plan.Period == nil {
		return ""
	}
	return businessDateOf(plan, *plan.Period)
}

// businessDateOf finds the input that fills the period's business date, so the
// scope follows the date the caller actually supplied rather than the plan's
// declaration.
func businessDateOf(plan applicationview.CommandPlan, period applicationview.CommandPeriodRef) string {
	for _, input := range plan.Inputs {
		if input.Attribute == period.BusinessDate {
			return input.Value
		}
	}
	return ""
}

// receiptExecutor is an Executor that writes each operation and its receipt in one
// transaction of its own. A type that embeds one inherits these methods and may
// write before it, so both take the Executor the Invoker holds, and must answer
// only for their own type.
type receiptExecutor interface {
	// RefusalCode names the refusal err stands for, or "" when err does not
	// prove that the transaction was rolled back.
	RefusalCode(held Executor, err error) string
	// AnswersRepeat reports whether running a recorded operation again returns
	// its receipt instead of writing again.
	AnswersRepeat(held Executor) bool
}

// receiptRefusalCode is the refusal the Executor's own transaction proves.
func (i Invoker) receiptRefusalCode(err error) string {
	if executor, ok := i.Executor.(receiptExecutor); ok {
		return executor.RefusalCode(i.Executor, err)
	}
	return ""
}

// mayRepeat reports whether running an operation whose outcome is unknown settles
// it without applying it twice. An Executor that writes nothing does not: its
// success says nothing about the earlier attempt.
func (i Invoker) mayRepeat() bool {
	executor, ok := i.Executor.(receiptExecutor)
	return ok && executor.AnswersRepeat(i.Executor)
}

// provesNothingWritten reports whether a failed Execute left nothing written. It
// asks which Executor failed, not what the error says: PostgresDataExecutor with
// its own Saver writes one transaction, which has not reached COMMIT unless the
// error says the effect is unknown. An Executor that wraps it may have written
// first, and a replaced Saver may run hooks with outside effects.
func (i Invoker) provesNothingWritten(err error) bool {
	if EffectMayBeUnknown(err) {
		return false
	}
	switch executor := i.Executor.(type) {
	case PostgresDataExecutor:
		return executor.Saver == nil
	case ReferenceDataExecutor:
		// It checks before it writes, and a refused delete restores the store.
		return true
	case ReferenceExecutor:
		// It never writes.
		return true
	}
	return i.receiptRefusalCode(err) != ""
}

// saveRefusalCode names the refusal a save returned for the stored state, or ""
// when the failure is not one.
func saveRefusalCode(err error) string {
	var conflict *saveunit.ExpectedStateConflict
	var save *saveunit.SaveError
	var reference *ReferenceFailure
	switch {
	case errors.As(err, &conflict), errors.As(err, &save) && (save.Code == "SAVE_DETAIL_DIGEST_CONFLICT" || save.Code == "SAVE_PG_PARENT_MISSING"),
		saveunit.IsConcurrentAbort(err):
		return "COMMAND_RESOURCE_CONFLICT"
	case errors.Is(err, saveunit.ErrIsolationPrerequisite):
		return "COMMAND_TRANSACTION_BEGIN_FAILED"
	case errors.As(err, &reference), failure.IsBusinessRejection(err):
		return "COMMAND_BUSINESS_DENIED"
	}
	return ""
}

func (i Invoker) execute(ctx context.Context, request Request, plan applicationview.CommandPlan) (Result, error) {
	result, err := i.Executor.Execute(ctx, request)
	if err != nil {
		// A refusal of the expected-state or business-version input is a
		// deterministic precondition error, not an uncertain Provider write.
		// Keep it a non-retryable INVALID_COMMAND_INPUT instead of the
		// technical, retryable COMMAND_EXECUTION_FAILED wrapper below.
		// An Executor that wraps the save may have written before it.
		nothingWritten := i.provesNothingWritten(err)
		var inputErr *expectedInputError
		if nothingWritten && errors.As(err, &inputErr) {
			return Result{}, &ExecutionError{
				Code:    "INVALID_COMMAND_INPUT",
				Message: inputErr.Error(),
				Cause:   err,
			}
		}
		// What ConfirmInTransaction answered came before anything was
		// written, so it stays that answer. An Executor's own
		// COMMAND_UNAUTHORIZED proves no such thing: it may follow a write.
		if nothingWritten {
			var refused confirmRefusal
			if errors.As(err, &refused) {
				return Result{}, refused.answer
			}
			code := saveRefusalCode(err)
			if code == "" {
				code = i.receiptRefusalCode(err)
			}
			if code != "" {
				return Result{}, &ExecutionError{Code: code, Message: err.Error(), Cause: err}
			}
		}
		// The executor cannot do what the capability declares. Sending the same
		// request again cannot help, and the request is not at fault.
		var config *saveunit.ConfigError
		if errors.As(err, &config) && !EffectMayBeUnknown(err) {
			return Result{}, &ExecutionError{Code: "UNDECLARED_COMMAND_EFFECT", Message: err.Error(), Cause: err, EffectUnknown: !nothingWritten}
		}
		// A failure nobody can show to have left nothing written is unknown,
		// also when the Executor did not say so: it may have forgotten to, and
		// a resend would then write twice.
		return Result{}, &ExecutionError{
			Code:          "COMMAND_EXECUTION_FAILED",
			Message:       err.Error(),
			Cause:         err,
			EffectUnknown: !nothingWritten && !knownEffect(err),
		}
	}
	if result.Effect != nil {
		if plan.Effect == nil || string(result.Effect.Kind) != plan.Effect.Kind || result.Effect.Data != plan.Effect.Data {
			return Result{}, effectContractViolation(
				"UNDECLARED_COMMAND_EFFECT",
				fmt.Sprintf("executor returned effect %s on %s that the capability does not declare", result.Effect.Kind, result.Effect.Data),
			)
		}
	}
	// The executor has already run when applied operations are checked. Even
	// with a UnitOfWork, the Executor contract does not require it to join that
	// transaction, so a mismatch cannot be recorded as a clean rejection.
	differences, err := checkAppliedOperations(plan, result)
	if err != nil {
		var contractError *ExecutionError
		if errors.As(err, &contractError) {
			return Result{}, effectContractViolation(contractError.Code, contractError.Message)
		}
		return Result{}, effectContractViolation("UNDECLARED_COMMAND_EFFECT", err.Error())
	}
	if result.Outcome != nil {
		declared := false
		for _, outcome := range plan.Outcomes {
			if outcome.Name == string(result.Outcome.Name) {
				declared = true
				break
			}
		}
		if !declared {
			return Result{}, effectContractViolation(
				"UNDECLARED_COMMAND_OUTCOME",
				fmt.Sprintf("executor returned outcome %s that the capability does not declare", result.Outcome.Name),
			)
		}
	}
	if i.Recorder != nil {
		record := OperationRecord{
			Request:               request,
			Reported:              result.Effect,
			Outcome:               result.Outcome,
			OutcomeUndetermined:   result.OutcomeUndetermined,
			Applied:               result.Applied,
			Differences:           differences,
			ReportedEffectMissing: plan.Effect != nil && result.Effect == nil,
			// A command that declares no effect has nothing to compare, so an
			// empty Applied list is not an unobserved difference check. Only a
			// declared effect makes the empty list "the executor could not say".
			AppliedUnobserved: plan.Effect != nil && len(result.Applied) == 0,
		}
		if plan.Effect != nil {
			record.Declared = &semantic.DataEffect{Kind: semantic.DataEffectKind(plan.Effect.Kind), Data: plan.Effect.Data}
		}
		if err := i.Recorder.Record(ctx, record); err != nil {
			// The executor has already returned. Its effects need not share our
			// UnitOfWork transaction; a failed operation record cannot prove
			// the provider did nothing, even when rollback returns nil.
			return Result{}, NewUnknownExecutionError("COMMAND_RECORD_FAILED", err.Error(), err)
		}
	}
	return result, nil
}

// isPartialSuccess reports whether err, or a cause it wraps, says that only part of
// the work was applied.
//
// failure.AsFailure stops at the first Failure, which for an ExecutionError is the
// ExecutionError itself. Its Kind is derived from its own code and is never
// PartialSuccess, so a PartialError underneath it is invisible to
// failure.IsPartialSuccess. This walks the chain for the specific type instead,
// because "partly applied" is exactly the case where hiding the cause costs a blind
// resend.
func isPartialSuccess(err error) bool {
	var partial *failure.PartialError
	return errors.As(err, &partial)
}
