package concern

import (
	"context"
	"errors"
	"testing"
	"time"

	"tei/internal/failure"
)

// fakeUnitOfWork records what the engine asked of the transaction boundary.
type fakeUnitOfWork struct {
	begins      int
	commits     int
	rollbacks   int
	beginErr    error
	commitErr   error
	rollbackErr error
}

func (u *fakeUnitOfWork) Begin(context.Context) (Transaction, error) {
	u.begins++
	if u.beginErr != nil {
		return nil, u.beginErr
	}
	return &fakeTransaction{unit: u}, nil
}

type fakeTransaction struct{ unit *fakeUnitOfWork }

func (t *fakeTransaction) Commit(context.Context) error {
	if t.unit.commitErr != nil {
		return t.unit.commitErr
	}
	t.unit.commits++
	return nil
}

func (t *fakeTransaction) Rollback(context.Context) error {
	if t.unit.rollbackErr != nil {
		return t.unit.rollbackErr
	}
	t.unit.rollbacks++
	return nil
}

// stepClock returns one fixed time per call and advances by step, so a test can
// assert a duration without sleeping.
type stepClock struct {
	current time.Time
	step    time.Duration
}

func newStepClock(step time.Duration) *stepClock {
	return &stepClock{current: time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC), step: step}
}

func (c *stepClock) Now() time.Time {
	now := c.current
	c.current = c.current.Add(c.step)
	return now
}

// baseCounter counts how many times the protected operation ran.
type baseCounter struct {
	calls       int
	outcome     Outcome
	err         error
	onCall      func()
	observation Observation
}

func (b *baseCounter) run(context.Context) (Outcome, error) {
	b.calls++
	if b.onCall != nil {
		b.onCall()
	}
	return b.outcome, b.err
}

// partialFailure is a classified failure that may already have applied an effect.
func partialFailure() error {
	return &failure.PartialError{Code: "PROVIDER_PARTIAL", Message: "half applied"}
}

// classifiedRefusal is a classified clean business refusal.
func classifiedRefusal() error {
	return newError("TEST_REFUSAL", "refused", nil, failure.BusinessRejection, failure.NotRetryable, false)
}

func recordByID(t *testing.T, result Result, ID string) Record {
	t.Helper()
	for _, record := range result.Records {
		if record.Contribution == ID {
			return record
		}
	}
	t.Fatalf("no record for contribution %s", ID)
	return Record{}
}

func TestRequiredGuardRefusalRunsBeforeTheEffectAndTheTransaction(t *testing.T) {
	unit := &fakeUnitOfWork{}
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	guard := &testHandler{err: classifiedRefusal()}
	plan := mustResolve(t,
		contribution("authorization", KindAuthorization, JoinBeforeEffect, RoleGuard, 0, true, guard),
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler()),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit, Now: newStepClock(time.Millisecond).Now}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a guard refusal")
	}
	if got := mustKind(t, err); got != failure.BusinessRejection {
		t.Fatalf("failure kind = %q, want business rejection", got)
	}
	if got := failureCode(t, err); got != "CONCERN_GUARD_REFUSED" {
		t.Fatalf("failure code = %q, want CONCERN_GUARD_REFUSED", got)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times after a refused guard, want 0", base.calls)
	}
	if unit.begins != 0 {
		t.Fatalf("transaction began %d times after a refused guard, want 0", unit.begins)
	}
	if result.Transaction != TransactionNone {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionNone)
	}
	refused := recordByID(t, result, "authorization")
	if refused.Status != StatusRefused {
		t.Fatalf("guard record status = %q, want %q", refused.Status, StatusRefused)
	}
	if metrics := recordByID(t, result, "metrics"); metrics.Status != StatusNotReached {
		t.Fatalf("observer record status = %q, want %q: an observer that never ran must be visible", metrics.Status, StatusNotReached)
	}
	if len(result.Limits) == 0 {
		t.Fatal("Run() returned no authority limits")
	}
}

func TestUnclassifiedGuardErrorIsNeverACleanRejection(t *testing.T) {
	base := &baseCounter{}
	guard := &testHandler{err: errProbe()}
	plan := mustResolve(t, contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, guard))
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a guard failure")
	}
	if got := mustKind(t, err); got != failure.TechnicalFailure {
		t.Fatalf("failure kind = %q, want technical failure: an unclassified error is not a refusal", got)
	}
	if got := failureCode(t, err); got != "CONCERN_HANDLER_ERROR" {
		t.Fatalf("failure code = %q, want CONCERN_HANDLER_ERROR", got)
	}
	if retry := mustRetry(t, err); retry != failure.Retryable && retry != failure.NotRetryable {
		t.Fatalf("retry policy = %q", retry)
	}
}

func TestGuardThatMayHaveAppliedAnEffectBlocksABlindRetry(t *testing.T) {
	base := &baseCounter{}
	guard := &testHandler{err: partialFailure()}
	plan := mustResolve(t, contribution("prepared-audit", KindAudit, JoinBeforeEffect, RoleGuard, 0, true, guard))
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a guard failure")
	}
	if got := failureCode(t, err); got != "CONCERN_EFFECT_UNKNOWN" {
		t.Fatalf("failure code = %q, want CONCERN_EFFECT_UNKNOWN", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true")
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times, want 0", base.calls)
	}
}

func TestAOptionalGuardWithAClassifiedCleanFailureIsWarnedAndTheOperationContinues(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	guard := &testHandler{err: classifiedFailure{code: "ADVISORY_CHECK_FAILED", kind: failure.BusinessRejection, retry: failure.NotRetryable}}
	plan := mustResolve(t,
		contribution("optional-check", KindInspection, JoinBeforeEffect, RoleGuard, 0, false, guard),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler()),
	)
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if base.calls != 1 {
		t.Fatalf("operation ran %d times, want 1", base.calls)
	}
	if warned := recordByID(t, result, "optional-check"); warned.Status != StatusWarned {
		t.Fatalf("optional guard status = %q, want %q", warned.Status, StatusWarned)
	}
	if !result.Outcome.EffectApplied {
		t.Fatal("the operation's own effect report was lost")
	}
}

func TestDeclaredTransactionWithoutAUnitOfWorkIsRefusedBeforeTheEffect(t *testing.T) {
	base := &baseCounter{}
	plan := mustResolve(t, contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()))
	engine := Engine{Plan: plan}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a refusal: a declared transaction must not be left inert")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_UNAVAILABLE" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_UNAVAILABLE", got)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times, want 0", base.calls)
	}
}

func TestTransactionBeginFailureStopsBeforeTheEffect(t *testing.T) {
	unit := &fakeUnitOfWork{beginErr: errors.New("cannot begin")}
	base := &baseCounter{}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler()),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a begin failure")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_BEGIN_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_BEGIN_FAILED", got)
	}
	if retry := mustRetry(t, err); retry != failure.Retryable {
		t.Fatalf("retry policy = %q, want %q", retry, failure.Retryable)
	}
	if base.calls != 0 {
		t.Fatalf("operation ran %d times, want 0", base.calls)
	}
	if result.Transaction != TransactionBeginFailed {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionBeginFailed)
	}
}

func TestOperationFailureRollsBackAndObserversAreNotAsked(t *testing.T) {
	unit := &fakeUnitOfWork{}
	base := &baseCounter{err: errors.New("provider failed")}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
		contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, false, passingHandler()),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the operation failure")
	}
	if unit.rollbacks != 1 {
		t.Fatalf("rollback ran %d times, want 1", unit.rollbacks)
	}
	if unit.commits != 0 {
		t.Fatalf("commit ran %d times after a failed operation, want 0", unit.commits)
	}
	if result.Transaction != TransactionRolledBack {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionRolledBack)
	}
	if notification := recordByID(t, result, "notification"); notification.Status != StatusNotReached {
		t.Fatalf("notification status = %q, want %q", notification.Status, StatusNotReached)
	}
	if notification := recordByID(t, result, "notification"); notification.EffectApplied {
		t.Fatal("an observer that never ran reported an applied effect")
	}
}

func TestOperationFailureThatMayHaveAppliedAEffectMarksTheObserversUnresolved(t *testing.T) {
	unit := &fakeUnitOfWork{}
	base := &baseCounter{err: partialFailure()}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
		contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, passingHandler()),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the operation failure")
	}
	if unit.rollbacks != 1 {
		t.Fatalf("rollback ran %d times, want 1", unit.rollbacks)
	}
	if audit := recordByID(t, result, "outcome-audit"); audit.Status != StatusSkippedUnresolved {
		t.Fatalf("audit status = %q, want %q: an unconfirmed effect is not a clean skip", audit.Status, StatusSkippedUnresolved)
	}
}

func TestRollbackFailureKeepsTheEffectUnknown(t *testing.T) {
	unit := &fakeUnitOfWork{rollbackErr: errors.New("rollback failed")}
	base := &baseCounter{err: errors.New("provider failed")}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler()),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a rollback failure")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_ROLLBACK_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_ROLLBACK_FAILED", got)
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true after a failed rollback")
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	if result.Transaction != TransactionRollbackFailed {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionRollbackFailed)
	}
	if metrics := recordByID(t, result, "metrics"); metrics.Status != StatusSkippedUnresolved {
		t.Fatalf("metrics status = %q, want %q", metrics.Status, StatusSkippedUnresolved)
	}
}

func TestCommitFailureSkipsObserversAndReportsTheEffectUnknown(t *testing.T) {
	unit := &fakeUnitOfWork{commitErr: errors.New("commit failed")}
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
		contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, passingHandler()),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a commit failure")
	}
	if got := failureCode(t, err); got != "CONCERN_TRANSACTION_COMMIT_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_TRANSACTION_COMMIT_FAILED", got)
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true after a commit failure")
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q", retry, failure.LookupFirst)
	}
	if result.Transaction != TransactionCommitFailed {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionCommitFailed)
	}
	if audit := recordByID(t, result, "outcome-audit"); audit.Status != StatusSkippedUnresolved {
		t.Fatalf("audit status = %q, want %q", audit.Status, StatusSkippedUnresolved)
	}
	if base.calls != 1 {
		t.Fatalf("operation ran %d times, want 1", base.calls)
	}
}

func TestObserversRunAfterCommitAndTheirOptionalFailureDoesNotChangeTheOutcome(t *testing.T) {
	unit := &fakeUnitOfWork{}
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	notification := &testHandler{err: classifiedFailure{code: "SMTP_UNAVAILABLE", kind: failure.TechnicalFailure, retry: failure.NotRetryable}, observation: Observation{Delivery: DeliveryUnknown}}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler()),
		contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 1, false, notification),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil: an optional observer failure is not a result change", err)
	}
	if unit.commits != 1 {
		t.Fatalf("commit ran %d times, want 1", unit.commits)
	}
	if unit.rollbacks != 0 {
		t.Fatalf("a committed operation was rolled back %d times after an optional observer failure", unit.rollbacks)
	}
	if result.Transaction != TransactionCommitted {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionCommitted)
	}
	if !result.Outcome.EffectApplied {
		t.Fatal("the committed operation's effect report was rewritten")
	}
	if got := recordByID(t, result, "metrics"); got.Status != StatusApplied {
		t.Fatalf("metrics status = %q, want %q", got.Status, StatusApplied)
	}
	got := recordByID(t, result, "notification")
	if got.Status != StatusWarned {
		t.Fatalf("notification status = %q, want %q", got.Status, StatusWarned)
	}
	if got.Delivery != DeliveryUnknown {
		t.Fatalf("notification delivery = %q, want %q: unknown must not be read as acknowledged", got.Delivery, DeliveryUnknown)
	}
	if got.EffectApplied != true {
		t.Fatal("an observer that ran after a committed operation did not see that report")
	}
}

func TestRequiredObserverFailureSurfacesAfterCommitWithoutClaimingUnknownEffect(t *testing.T) {
	unit := &fakeUnitOfWork{}
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	audit := &testHandler{err: errors.New("audit store unavailable")}
	plan := mustResolve(t,
		contribution("transaction", KindTransaction, JoinTransaction, RoleBoundary, 0, true, passingHandler()),
		contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, audit),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 1, false, passingHandler()),
	)
	engine := Engine{Plan: plan, UnitOfWork: unit}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want the required observer failure")
	}
	if got := failureCode(t, err); got != "CONCERN_OBSERVER_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_OBSERVER_FAILED", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q: a resend would duplicate the committed effect", retry, failure.LookupFirst)
	}
	if failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = true, want false: the commit succeeded and the effect is known")
	}
	if unit.commits != 1 || unit.rollbacks != 0 {
		t.Fatalf("commit=%d rollback=%d, want commit=1 rollback=0", unit.commits, unit.rollbacks)
	}
	if result.Transaction != TransactionCommitted {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionCommitted)
	}
	if audit := recordByID(t, result, "outcome-audit"); audit.Status != StatusFailed {
		t.Fatalf("audit status = %q, want %q", audit.Status, StatusFailed)
	}
	if metrics := recordByID(t, result, "metrics"); metrics.Status != StatusNotReached {
		t.Fatalf("metrics status = %q, want %q", metrics.Status, StatusNotReached)
	}
}

func TestNotificationDeliveryVocabularyIsEnforced(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	bad := &testHandler{observation: Observation{Delivery: "probably-delivered"}}
	plan := mustResolve(t, contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 0, true, bad))
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a delivery vocabulary failure")
	}
	if got := recordByID(t, result, "notification"); got.Status != StatusFailed {
		t.Fatalf("notification status = %q, want %q", got.Status, StatusFailed)
	}
	if got := recordByID(t, result, "notification"); got.Code != "CONCERN_DELIVERY_INVALID" {
		t.Fatalf("notification record code = %q, want CONCERN_DELIVERY_INVALID: an undeclared delivery word is a failure, not an invented state", got.Code)
	}
	if got := recordByID(t, result, "notification"); got.Delivery != "probably-delivered" {
		t.Fatalf("the contribution's own word was not recorded: %q", got.Delivery)
	}
	if !KnownDelivery(DeliverySent) || !KnownDelivery(DeliveryAcknowledged) || !KnownDelivery(DeliveryNotAttempted) || !KnownDelivery(DeliveryUnknown) {
		t.Fatal("a declared delivery state is not KnownDelivery")
	}
	if KnownDelivery("probably-delivered") {
		t.Fatal("KnownDelivery accepted an undeclared state")
	}
}

func TestTheOperationRunsExactlyOnceWhateverThePlanDeclares(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}, onCall: func() {}}
	seenReads := map[string]string{}
	reader := &testHandler{observation: Observation{Code: "read-ok"}}
	readingHandler := concernReader{record: seenReads, inner: reader}
	plan := mustResolve(t,
		contribution("authentication", KindAuthentication, JoinBeforeEffect, RoleGuard, 0, true, readingHandler),
		contribution("authorization", KindAuthorization, JoinBeforeEffect, RoleGuard, 1, true, passingHandler()),
		contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 2, true, passingHandler()),
		contribution("prepared-audit", KindAudit, JoinBeforeEffect, RoleGuard, 3, true, passingHandler()),
		contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, passingHandler()),
		contribution("notification", KindNotification, JoinAfterEffect, RoleObserver, 1, false, passingHandler()),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 2, false, passingHandler()),
	)
	engine := Engine{Plan: plan}
	result, err := engine.Run(context.Background(), Operation{Name: "op", Reads: map[string]string{"customer": "C-1"}}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if base.calls != 1 {
		t.Fatalf("operation ran %d times, want exactly 1", base.calls)
	}
	if len(result.Records) != 7 {
		t.Fatalf("records = %d, want one per declared contribution (7)", len(result.Records))
	}
	if result.Operation.Reads != nil {
		t.Fatalf("the run result carries the declared inputs: %v", result.Operation.Reads)
	}
	if seenReads["customer"] != "C-1" {
		t.Fatal("the contribution did not see the declared read")
	}
}

func TestRequiredAuditRecordFailureIsAFailureNotASilentSuccess(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	sinkErr := errors.New("audit sink unavailable")
	audit := &testHandler{observation: Observation{Code: "audited"}}
	plan := mustResolve(t, contribution("outcome-audit", KindAudit, JoinAfterEffect, RoleObserver, 0, true, audit))
	engine := Engine{Plan: plan, Sink: SinkFunc(func(context.Context, []Record) error { return sinkErr })}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err == nil {
		t.Fatal("Run() error = nil, want a failure: a required audit record could not be stored")
	}
	if got := failureCode(t, err); got != "CONCERN_RECORD_FAILED" {
		t.Fatalf("failure code = %q, want CONCERN_RECORD_FAILED", got)
	}
	if retry := mustRetry(t, err); retry != failure.LookupFirst {
		t.Fatalf("retry policy = %q, want %q: the operation already ran, so a resend must look up first", retry, failure.LookupFirst)
	}
	if !failure.EffectMayBeUnknown(err) {
		t.Fatal("EffectMayBeUnknown = false, want true when no commit and no proof of the effect exists")
	}
	if result.RecordsError == "" {
		t.Fatal("Result.RecordsError is empty, want the sink failure stated")
	}
	if base.calls != 1 {
		t.Fatalf("operation ran %d times, want 1", base.calls)
	}
}

func TestOptionalRecordsSinkFailureIsANoteOnTheResult(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	sinkErr := errors.New("metrics sink unavailable")
	plan := mustResolve(t, contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, passingHandler()))
	engine := Engine{Plan: plan, Sink: SinkFunc(func(context.Context, []Record) error { return sinkErr })}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil when no required record is declared", err)
	}
	if result.RecordsError == "" {
		t.Fatal("Result.RecordsError is empty, want the sink failure noted")
	}
	if base.calls != 1 {
		t.Fatalf("operation ran %d times, want 1", base.calls)
	}
}

func TestRecordsMeasureTheHandlerWithTheInjectedClock(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: true}}
	clock := newStepClock(7 * time.Millisecond)
	plan := mustResolve(t,
		contribution("inspection", KindInspection, JoinBeforeEffect, RoleGuard, 0, true, passingHandler()),
		contribution("metrics", KindMetrics, JoinAfterEffect, RoleObserver, 0, false, &testHandler{
			observation: Observation{Counts: map[string]int64{"decisions": 1}},
		}),
	)
	engine := Engine{Plan: plan, Now: clock.Now}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	guard := recordByID(t, result, "inspection")
	if guard.DurationMS != 7 {
		t.Fatalf("guard duration = %dms, want 7ms from the injected clock", guard.DurationMS)
	}
	metrics := recordByID(t, result, "metrics")
	if metrics.DurationMS != 7 {
		t.Fatalf("observer duration = %dms, want 7ms", metrics.DurationMS)
	}
	if metrics.Counts["decisions"] != 1 {
		t.Fatalf("observer counts = %v, want decisions=1", metrics.Counts)
	}
}

func TestAnEmptyPlanRunsTheOperationOnceAndClaimsNoCoverage(t *testing.T) {
	base := &baseCounter{outcome: Outcome{EffectApplied: false}}
	engine := Engine{}
	result, err := engine.Run(context.Background(), Operation{Name: "op"}, base.run)
	if err != nil {
		t.Fatalf("Run() error = %v, want nil", err)
	}
	if base.calls != 1 {
		t.Fatalf("operation ran %d times, want 1", base.calls)
	}
	if len(result.Records) != 0 {
		t.Fatalf("records = %d, want 0 for an empty plan", len(result.Records))
	}
	if result.Transaction != TransactionNone {
		t.Fatalf("transaction state = %q, want %q", result.Transaction, TransactionNone)
	}
	if len(result.Limits) == 0 {
		t.Fatal("an empty plan claimed no limits")
	}
}

func TestRunRefusesAMissingProtectedOperation(t *testing.T) {
	engine := Engine{}
	_, err := engine.Run(context.Background(), Operation{Name: "op"}, nil)
	if err == nil {
		t.Fatal("Run() error = nil, want a refusal for a missing operation")
	}
	if got := failureCode(t, err); got != "CONCERN_BASE_REQUIRED" {
		t.Fatalf("failure code = %q, want CONCERN_BASE_REQUIRED", got)
	}
}

// mustRetry returns the shared retry policy of err.
func mustRetry(t *testing.T, err error) failure.RetryPolicy {
	t.Helper()
	f, ok := failure.AsFailure(err)
	if !ok {
		t.Fatalf("error %v does not implement failure.Failure", err)
	}
	return f.Retryable()
}

// concernReader is a handler that records the declared reads it was given.
type concernReader struct {
	record map[string]string
	inner  *testHandler
}

func (r concernReader) Handle(ctx context.Context, operation Operation) (Observation, error) {
	for name, value := range operation.Reads {
		r.record[name] = value
	}
	return r.inner.Handle(ctx, operation)
}
