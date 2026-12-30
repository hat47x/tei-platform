package concern

import (
	"context"
	"fmt"
	"time"

	"tei/internal/failure"
)

// Operation is the read-only snapshot a contribution sees.
//
// It carries identity and declared inputs, not a way to run the operation. A
// contribution that needs a provider value must obtain it from its own owner
// with that owner's authority; the chain does not lend the operation out.
type Operation struct {
	// Name identifies the operation, for example
	// "order_entry.pattern#sales.order.submit".
	Name string
	// RequestID is the caller's operation identity, when the caller has one.
	// It is copied into records so a later lookup can join them.
	RequestID string
	// Attempt is the caller's attempt number, when the caller tracks one.
	Attempt int
	// Reads is the snapshot of declared inputs. The engine copies it before the
	// first contribution runs, so a contribution cannot change what the next
	// one sees by editing the map.
	Reads map[string]string
}

// withoutReads returns the identity part of the operation: name, request
// identity and attempt. Input values never leave the run in Result: a result is
// often serialized or stored, and the declared inputs may contain credentials or
// personal data. Contributions still see the values; records and results do not.
func (o Operation) withoutReads() Operation {
	return Operation{Name: o.Name, RequestID: o.RequestID, Attempt: o.Attempt}
}

// copy returns a snapshot that a contribution cannot mutate through the
// engine's own reference.
func (o Operation) copy() Operation {
	copied := o
	if o.Reads != nil {
		copied.Reads = make(map[string]string, len(o.Reads))
		for name, value := range o.Reads {
			copied.Reads[name] = value
		}
	}
	return copied
}

// Outcome is what the operation itself reported when it returned.
//
// EffectApplied is the operation's report, not proof: a provider may report an
// effect that did not land, and a reference execution may report one that never
// left memory. Records copy this report and never upgrade it to an observation.
type Outcome struct {
	// EffectApplied is true when the operation reported that it applied an
	// effect.
	EffectApplied bool
}

// Base is the protected operation. The engine calls it at most once per Run.
//
// A Base that returns an error is not asked to classify it: the engine returns
// the error unchanged (a caller's classified failure keeps its Kind, retry
// policy and effect-unknown marker).
type Base func(ctx context.Context) (Outcome, error)

// UnitOfWork opens the provider transaction the plan declared. It is the
// existing command boundary contract, wrapped so this package does not depend
// on the command package.
type UnitOfWork interface {
	Begin(ctx context.Context) (Transaction, error)
}

// Transaction is one open provider transaction.
type Transaction interface {
	Commit(ctx context.Context) error
	Rollback(ctx context.Context) error
}

// ContextTransaction is a Transaction that can bind itself to a context.
//
// When a transaction implements it, the engine passes the derived context to the
// protected operation, so the operation can run its statements on the same
// transaction the plan declared. A transaction that does not implement it is
// still committed or rolled back; the operation then simply cannot participate,
// which is the existing command boundary's contract too.
type ContextTransaction interface {
	Transaction
	TransactionContext(ctx context.Context) context.Context
}

// Sink stores the run's records. A sink failure is not a business result; when
// the plan declares a required audit contribution it is reported as a failure,
// because an operation whose required record could not be stored is not a clean
// success.
type Sink interface {
	Emit(ctx context.Context, records []Record) error
}

// SinkFunc adapts a function to a Sink.
type SinkFunc func(ctx context.Context, records []Record) error

// Emit calls the function.
func (f SinkFunc) Emit(ctx context.Context, records []Record) error { return f(ctx, records) }

// Record is what one contribution said in one run of one operation.
//
// A record is an answer about the contribution, not a proof about the world:
// StatusApplied says the handler returned no failure, not that the authority,
// record or delivery behind it is correct or current.
type Record struct {
	// Contribution is the declaration's ID.
	Contribution string `json:"contribution"`
	// Kind, Join and Role are the declaration's words, copied so a record can
	// be read without the plan.
	Kind Kind      `json:"kind"`
	Join JoinPoint `json:"join"`
	Role Role      `json:"role"`
	// Required is the declaration's failure policy.
	Required bool `json:"required"`
	// Status is one of the declared record statuses.
	Status string `json:"status"`
	// Code and Message are what the contribution reported. A record with a
	// status but no code means the contribution reported no machine-readable
	// reason.
	Code    string `json:"code,omitempty"`
	Message string `json:"message,omitempty"`
	// Delivery is the notification delivery state the contribution reported.
	// Empty means it reported none, which is not "not-attempted".
	Delivery string `json:"delivery,omitempty"`
	// Counts are the numeric facts the contribution reported for metrics.
	Counts map[string]int64 `json:"counts,omitempty"`
	// DurationMS is how long the handler took, measured with the engine's
	// clock. It is a measurement of the handler, not of the provider effect.
	DurationMS int64 `json:"durationMs"`
	// EffectApplied copies the operation's report at the time the observer ran.
	EffectApplied bool `json:"effectApplied"`
	// EffectUnknown is true when the contribution's failure may already have
	// applied an effect. A record that says a contribution failed without this
	// marker is a clean failure: the failure says nothing was applied.
	EffectUnknown bool `json:"effectUnknown,omitempty"`
}

// Result is what one Run produced.
type Result struct {
	// Operation is the snapshot the contributions saw.
	Operation Operation `json:"operation"`
	// Outcome is the operation's own report. It is the zero value when the
	// operation did not run.
	Outcome Outcome `json:"outcome"`
	// OperationRan is true when the protected operation returned. It says
	// whether an effect could have been applied at all: a guard-refused run
	// never reached the operation.
	OperationRan bool `json:"operationRan"`
	// OperationTransaction is true when the declared transaction was bound to
	// the protected operation's context. It says the operation was GIVEN the
	// transaction, not that it used it: an operation that writes through its own
	// pool instead stays outside the boundary, and this flag cannot detect that.
	OperationTransaction bool `json:"operationTransaction"`
	// Records holds one entry per declared contribution, in applied order.
	// Every contribution is present: one that did not run is recorded as
	// not-reached or skipped-unresolved, so a short list cannot be read as a
	// silent pass.
	Records []Record `json:"records"`
	// Transaction states what happened to the provider transaction.
	Transaction string `json:"transaction"`
	// RecordsError is set when a records sink failed and the plan does not
	// require an audit record. The operation's own answer is not changed by it.
	RecordsError string `json:"recordsError,omitempty"`
	// Limits are the fixed statements this package makes about its own
	// authority.
	Limits []string `json:"authorityLimits"`
}

// Engine applies one resolved plan to one operation invocation.
//
// A zero Engine applies no contribution. UnitOfWork is required only when the
// plan declares a transaction contribution; a required boundary that is missing
// is refused before the operation runs.
type Engine struct {
	// Plan is the resolved contribution set. A plan built by Resolve is
	// validated; a zero Plan is empty.
	Plan Plan
	// UnitOfWork opens the declared transaction. It is not used when the plan
	// declares none.
	UnitOfWork UnitOfWork
	// Sink stores the records. A nil sink means the caller reads Result.Records
	// and nothing is persisted.
	Sink Sink
	// Now measures contribution durations. A nil clock uses time.Now; tests
	// inject a clock so duration assertions are deterministic.
	Now func() time.Time
}

// Run applies the plan to one invocation of base.
//
// Order: contributions attached before the effect run first, in declared order;
// then the declared transaction begins; then base runs exactly once; then the
// transaction commits; then observers run in declared order; then records are
// emitted. A required guard failure stops before the transaction and before
// base. A base failure rolls the transaction back and stops; observers are not
// asked and are recorded as not-reached, or as skipped-unresolved when the
// failure may already have applied an effect. A commit failure records the
// observers as skipped-unresolved and reports the effect as unknown.
func (e Engine) Run(ctx context.Context, operation Operation, base Base) (Result, error) {
	operation = operation.copy()
	clock := e.Now
	if clock == nil {
		clock = time.Now
	}
	contributions := e.Plan.contributions
	records := prepareRecords(contributions)

	// A missing protected operation is refused, but every declaration still gets
	// its not-reached record and the sink sees them: "the chain could not run"
	// must not be reported as "the chain had nothing to do".
	if base == nil {
		result := Result{Operation: operation.withoutReads(), Records: records, Transaction: TransactionNone}
		return e.finish(ctx, result, newError(
			"CONCERN_BASE_REQUIRED",
			"no protected operation was supplied; a chain without an operation would report coverage it does not have",
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		))
	}

	// A declared transaction that the caller cannot open is refused before any
	// contribution runs. The refusal is not hidden behind guards that would
	// otherwise run first: a declaration the engine cannot honour is a
	// configuration gap, not a business refusal.
	if e.Plan.RequiresUnitOfWork() && (e.UnitOfWork == nil || isNilValue(e.UnitOfWork)) {
		result := Result{Operation: operation.withoutReads(), Records: records, Transaction: TransactionNone}
		return e.finish(ctx, result, newError(
			"CONCERN_TRANSACTION_UNAVAILABLE",
			"the plan declares a transaction boundary but no unit of work is configured; refusing before the operation",
			nil, failure.BusinessRejection, failure.NotRetryable, false,
		))
	}
	// A required record with no sink is delivered in Result.Records: the engine
	// always returns one record per declaration to its caller, so the record is
	// not inert. A caller that needs the record persisted configures a Sink, and
	// a sink failure is reported below. The config gap a caller must not ignore
	// is the transaction one above, where the engine itself has to act.

	// Before the effect: guards and prepared audit records.
	for index, contribution := range contributions {
		if contribution.Join != JoinBeforeEffect {
			continue
		}
		start := clock()
		observation, err := e.handle(ctx, contribution, operation)
		record := &records[index]
		record.DurationMS = clock().Sub(start).Milliseconds()
		copyObservation(record, observation)
		if err == nil {
			record.Status = StatusApplied
			continue
		}
		record.Code = codeOf(err)
		record.Message = messageOf(err)
		record.EffectUnknown = failure.EffectMayBeUnknown(err)
		if failure.EffectMayBeUnknown(err) {
			// A contribution whose failure may already have applied an effect is
			// not a warning, however its declaration was written: continuing
			// would invite the same effect to be applied a second time.
			record.Status = StatusFailed
			result := Result{Operation: operation.withoutReads(), Records: records, Transaction: TransactionNone}
			return e.finish(ctx, result, guardFailure(err))
		}
		if contribution.Required || !mayWarn(err) {
			if contribution.Required {
				record.Status = StatusRefused
			} else {
				// An optional guard that failed without a classification is not
				// "the check passed". Continuing would record an unclassified
				// crash as a warning, so the chain stops instead.
				record.Status = StatusFailed
			}
			result := Result{Operation: operation.withoutReads(), Records: records, Transaction: TransactionNone}
			return e.finish(ctx, result, guardFailure(err))
		}
		record.Status = StatusWarned
	}

	// The declared transaction boundary. Its contribution runs here as the
	// boundary precondition: a declaration whose check never runs would be
	// present and inert (D-9). The provider transaction itself is opened by the
	// engine's UnitOfWork, not by a handler.
	var transaction Transaction
	transactionState := TransactionNone
	if e.Plan.RequiresUnitOfWork() {
		for index, contribution := range contributions {
			if contribution.Join != JoinTransaction {
				continue
			}
			start := clock()
			observation, err := e.handle(ctx, contribution, operation)
			record := &records[index]
			record.DurationMS = clock().Sub(start).Milliseconds()
			copyObservation(record, observation)
			if err != nil {
				record.Code = codeOf(err)
				record.Message = messageOf(err)
				record.EffectUnknown = failure.EffectMayBeUnknown(err)
				record.Status = StatusFailed
				result := Result{Operation: operation.withoutReads(), Records: records, Transaction: TransactionBeginFailed}
				return e.finish(ctx, result, guardFailure(err))
			}
			record.Status = StatusApplied
		}
		opened, err := e.UnitOfWork.Begin(ctx)
		if err != nil {
			result := Result{Operation: operation.withoutReads(), Records: records, Transaction: TransactionBeginFailed}
			return e.finish(ctx, result, newError(
				"CONCERN_TRANSACTION_BEGIN_FAILED",
				"the provider transaction could not begin",
				err, failure.TechnicalFailure, failure.Retryable, false,
			))
		}
		// A unit of work that returns no transaction leaves the declared boundary
		// unstarted. Running the operation anyway would report a committed run
		// with no transaction, so the boundary is refused before the effect.
		if opened == nil || isNilValue(opened) {
			result := Result{Operation: operation.withoutReads(), Records: records, Transaction: TransactionBeginFailed}
			return e.finish(ctx, result, newError(
				"CONCERN_TRANSACTION_BEGIN_FAILED",
				"the unit of work returned no transaction; the declared boundary cannot be honoured",
				nil, failure.TechnicalFailure, failure.Retryable, false,
			))
		}
		transaction = opened
	}

	// The protected operation runs exactly once. When the declared transaction
	// can bind itself to a context, the operation receives that context so its
	// statements run on the same transaction.
	baseContext := ctx
	operationTransaction := false
	if transaction != nil {
		if provider, ok := transaction.(ContextTransaction); ok {
			// A typed nil context passes a plain nil check but cannot be used:
			// the body would receive an invalid context while the result
			// claims the operation ran on the transaction. Treat it as no
			// usable context and keep the original context, as for a plain nil.
			if bound := provider.TransactionContext(ctx); bound != nil && !isNilValue(bound) {
				baseContext = bound
				operationTransaction = true
			}
		}
	}
	outcome, baseErr := base(baseContext)
	operationRan := true
	if baseErr != nil {
		if transaction != nil {
			if rollbackErr := transaction.Rollback(ctx); rollbackErr != nil {
				transactionState = TransactionRollbackFailed
				markAfterEffect(records, contributions, StatusSkippedUnresolved)
				result := Result{Operation: operation.withoutReads(), Outcome: outcome, OperationRan: operationRan, OperationTransaction: operationTransaction, Records: records, Transaction: transactionState}
				return e.finish(ctx, result, newError(
					"CONCERN_TRANSACTION_ROLLBACK_FAILED",
					"the operation failed and its rollback also failed; the effect may be applied",
					baseErr, failure.TechnicalFailure, failure.LookupFirst, true,
				))
			}
			transactionState = TransactionRolledBack
		}
		status := StatusNotReached
		if failure.EffectMayBeUnknown(baseErr) {
			// The operation may have applied part of its effect. Observers did
			// not see a confirmed effect, so they are not recorded as clean
			// skips.
			status = StatusSkippedUnresolved
		}
		markAfterEffect(records, contributions, status)
		result := Result{Operation: operation.withoutReads(), Outcome: outcome, OperationRan: operationRan, OperationTransaction: operationTransaction, Records: records, Transaction: transactionState}
		return e.finish(ctx, result, baseErr)
	}

	// Commit. A commit failure leaves the effect existence unknown, so the
	// observers are not asked and are recorded as unresolved.
	if transaction != nil {
		if commitErr := transaction.Commit(ctx); commitErr != nil {
			rollbackErr := transaction.Rollback(ctx)
			transactionState = TransactionCommitFailed
			message := "the operation ran but the provider transaction could not commit; the effect may be applied"
			if rollbackErr != nil {
				// The rollback failure is a separate fact: a reader that only
				// sees "commit failed" would overstate what is known.
				transactionState = TransactionRollbackFailed
				message += fmt.Sprintf("; rollback after the failed commit also failed: %s", rollbackErr.Error())
			}
			markAfterEffect(records, contributions, StatusSkippedUnresolved)
			result := Result{Operation: operation.withoutReads(), Outcome: outcome, OperationRan: operationRan, OperationTransaction: operationTransaction, Records: records, Transaction: transactionState}
			return e.finish(ctx, result, newError(
				"CONCERN_TRANSACTION_COMMIT_FAILED",
				message,
				commitErr, failure.TechnicalFailure, failure.LookupFirst, true,
			))
		}
		transactionState = TransactionCommitted
	}

	// After the effect: observers. They see the operation's report; they never
	// change it.
	var observerErr error
	for index, contribution := range contributions {
		if contribution.Join != JoinAfterEffect {
			continue
		}
		if observerErr != nil {
			continue // left as not-reached: a required observer already stopped the chain
		}
		start := clock()
		observation, err := e.handle(ctx, contribution, operation)
		record := &records[index]
		record.DurationMS = clock().Sub(start).Milliseconds()
		record.EffectApplied = outcome.EffectApplied
		copyObservation(record, observation)
		if err == nil {
			record.Status = StatusApplied
			continue
		}
		record.Code = codeOf(err)
		record.Message = messageOf(err)
		record.EffectUnknown = failure.EffectMayBeUnknown(err)
		if contribution.Required {
			record.Status = StatusFailed
			observerErr = observerFailure(err)
			continue
		}
		if failure.EffectMayBeUnknown(err) {
			// The observation may itself have applied a partial effect (a
			// notification ledger half-written, an audit receipt unconfirmed).
			// Continuing would let the same observation be attempted again as
			// if nothing had happened, so this is not a warning: the chain stops
			// and the caller is told to look the observation up first.
			record.Status = StatusFailed
			observerErr = observerUnresolvedFailure(err)
			continue
		}
		if !mayWarn(err) {
			// An optional observer that failed without a classification is not a
			// warning: the chain cannot say the observation happened, and the
			// remaining observers are not run on top of an unexplained failure.
			record.Status = StatusFailed
			observerErr = observerFailure(err)
			continue
		}
		record.Status = StatusWarned
	}
	result := Result{Operation: operation.withoutReads(), Outcome: outcome, OperationRan: operationRan, OperationTransaction: operationTransaction, Records: records, Transaction: transactionState}
	return e.finish(ctx, result, observerErr)
}

// handle runs one handler and validates the vocabulary of its answer.
//
// A delivery state outside the declared vocabulary is a failure, not an
// invented state: a reader that sees "delivered" must be able to trust that it
// is one of the words this package declares. The vocabulary is checked even
// when the handler returned an error: an error and an undeclared delivery word
// in one answer is still an undeclared word, and the record copies the delivery
// either way.
func (e Engine) handle(ctx context.Context, contribution Contribution, operation Operation) (Observation, error) {
	observation, err := contribution.Handler.Handle(ctx, operation)
	if observation.Delivery != "" && !KnownDelivery(observation.Delivery) {
		// The undeclared word is a failure, but it does not erase what the
		// handler also reported: a failure that may already have applied an
		// effect keeps its marker, so an optional contribution is still stopped
		// instead of being warned through as if nothing had happened.
		deliveryErr := newError(
			"CONCERN_DELIVERY_INVALID",
			"the contribution reported a delivery state this vocabulary does not declare",
			err, failure.TechnicalFailure, failure.LookupFirst, true,
		)
		if classified, ok := failure.AsFailure(err); ok {
			effectUnknown := uncertainFailureMarker(classified)
			retry := classified.Retryable()
			if effectUnknown {
				retry = failure.LookupFirst
			}
			deliveryErr = newError(
				"CONCERN_DELIVERY_INVALID",
				"the contribution reported a delivery state this vocabulary does not declare",
				err, classified.Kind(), retry, effectUnknown,
			)
		}
		return observation, deliveryErr
	}
	if err != nil {
		return observation, err
	}
	return observation, nil
}

// uncertainFailureMarker reports whether a classified failure may already have
// applied an effect, either by its own marker or by requiring a lookup first.
// It reuses the shared failure contract instead of introducing a second
// classifier.
func uncertainFailureMarker(classified failure.Failure) bool {
	return classified.HasEffectUnknown() || classified.Retryable() == failure.LookupFirst
}

// mayWarn reports whether an optional contribution failure may be recorded as a
// warning and the operation continue.
//
// Only a classified, clean failure may warn. An unclassified error is a
// technical failure the chain cannot reason about, and a failure that may
// already have applied an effect must stop: continuing either one would record
// "the check crashed" as "the check passed".
func mayWarn(err error) bool {
	classified, ok := failure.AsFailure(err)
	if !ok {
		return false
	}
	return !uncertainFailureMarker(classified)
}

// finish emits the records and combines the result with the run's failure.
func (e Engine) finish(ctx context.Context, result Result, err error) (Result, error) {
	result.Limits = AuthorityLimits()
	if e.Sink == nil || isNilValue(e.Sink) {
		return result, err
	}
	if sinkErr := e.Sink.Emit(ctx, result.Records); sinkErr != nil {
		result.RecordsError = sinkErr.Error()
		if !e.Plan.requiredRecord() {
			return result, err
		}
		// A required record that could not be stored is not a clean success. The
		// resend policy never falls back to a blind retry here: the caller must
		// look up what landed first. The effect is known only when the operation
		// ran and the transaction committed; otherwise the failure stays
		// effect-unknown.
		retry := failure.LookupFirst
		effectUnknown := result.OperationRan && result.Transaction != TransactionCommitted
		if err != nil {
			// The run already has its own failure; the record failure is a
			// second fact and is reported as one. Keeping the underlying
			// failure's Kind would let a caller that only reads Kind mistake
			// "the required record was not stored" for the original business
			// refusal, and Keeping its NotRetryable policy would contradict the
			// lookup-first instruction above. The original failure stays the
			// cause.
			effectUnknown := effectUnknown || failure.EffectMayBeUnknown(err)
			failed := newError(
				"CONCERN_RECORD_FAILED",
				err.Error()+" (a required record could not be stored)",
				err, failure.TechnicalFailure, retry, effectUnknown,
			)
			failed.Records = result.Records
			return result, failed
		}
		failed := newError(
			"CONCERN_RECORD_FAILED",
			"a required record could not be stored after the operation ran",
			sinkErr, failure.TechnicalFailure, retry, effectUnknown,
		)
		failed.Records = result.Records
		return result, failed
	}
	return result, err
}

// prepareRecords starts one record per contribution as not-reached. Starting
// from "not reached" means an unexecuted declaration is visible, instead of
// being absent from a list a reader would take for a success list.
func prepareRecords(contributions []Contribution) []Record {
	records := make([]Record, len(contributions))
	for index, contribution := range contributions {
		records[index] = Record{
			Contribution: contribution.ID,
			Kind:         contribution.Kind,
			Join:         contribution.Join,
			Role:         contribution.Role,
			Required:     contribution.Required,
			Status:       StatusNotReached,
		}
	}
	return records
}

// markAfterEffect sets the status of every not-yet-recorded observer.
func markAfterEffect(records []Record, contributions []Contribution, status string) {
	for index, contribution := range contributions {
		if contribution.Join != JoinAfterEffect {
			continue
		}
		if records[index].Status == StatusNotReached {
			records[index].Status = status
		}
	}
}

// copyObservation copies the reported words into the record. The counts map is
// copied so a contribution that reuses its observation cannot change a record
// after it was returned.
func copyObservation(record *Record, observation Observation) {
	record.Code = observation.Code
	record.Message = observation.Message
	record.Delivery = observation.Delivery
	if len(observation.Counts) > 0 {
		record.Counts = make(map[string]int64, len(observation.Counts))
		for name, value := range observation.Counts {
			record.Counts[name] = value
		}
	}
}

// codeOf returns the contribution error's machine-readable code when it states
// one, and an empty value otherwise. The chain does not invent a code for an
// error that carries none.
func codeOf(err error) string {
	if classified, ok := failure.AsFailure(err); ok {
		return classified.FailureCode()
	}
	return ""
}

// messageOf returns the contribution error's message. It never adds a
// classification word the error did not carry.
func messageOf(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

// AuthorityLimits returns the fixed statements this package makes about its own
// authority. Each call returns its own copy.
func AuthorityLimits() []string {
	return []string{
		"a record says what a contribution reported, not that the world changed",
		"a guard that ran is not proof that the authority behind it is current",
		"this package does not authenticate, authorize, validate, record, send, measure or transact anything itself",
		"records never carry secrets, credentials or connection strings, and this package does not detect them if a contribution puts them there",
		"an operation the plan did not declare is not covered by the plan",
		"the absence of a contribution is not evidence that the concern was satisfied",
		"the run result never carries the declared input values; contributions see them, results and records do not",
	}
}
