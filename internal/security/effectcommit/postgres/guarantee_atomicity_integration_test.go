package postgres

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"tei/internal/security/effectcommit"
	"tei/internal/security/legacyauthorization"
)

// Real PostgreSQL tests that back the provisional D10 declaration: a Runner
// built through effectcommit.NewRequiredRunner(AtomicWithCommit) on a
// NewWithTrustedOwnerRoutine Provider keeps authority check, owner effects and
// receipt in one commit under lost acknowledgement and concurrency. They SKIP
// without TEI_EFFECT_POSTGRES_DSN, and a skip is not evidence. Passing them
// does not prove the declaration for a real deployment (see README.md).

type collectingSink struct {
	mu  sync.Mutex
	got []effectcommit.Evidence
}

func (c *collectingSink) Record(e effectcommit.Evidence) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.got = append(c.got, e)
}

func (c *collectingSink) all() []effectcommit.Evidence {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]effectcommit.Evidence(nil), c.got...)
}

func requiredRunner(t *testing.T, p effectcommit.Provider, sink effectcommit.EvidenceSink) effectcommit.Runner {
	t.Helper()
	r, err := effectcommit.NewRequiredRunner(p, effectcommit.GuaranteeAtomicWithCommit,
		effectcommit.AuditConfig{Sink: sink, Provenance: effectcommit.ProvenanceRealPG})
	if err != nil {
		t.Fatalf("declared provider refused: %v", err)
	}
	return r
}

// declaredUncertain loses the commit acknowledgement AND states its own level
// explicitly (a wrapper must not rely on promotion), copying the inner
// declaration so the Required Runner accepts it.
type declaredUncertain struct{ uncertainProvider }

func (d declaredUncertain) Guarantee() effectcommit.Guarantee {
	return effectcommit.DeclaredGuarantee(d.inner)
}

func assertEvidenceDeclaresProvisional(t *testing.T, evs []effectcommit.Evidence) {
	t.Helper()
	if len(evs) == 0 {
		t.Fatal("no evidence recorded")
	}
	for i, ev := range evs {
		if ev.Guarantee != effectcommit.GuaranteeAtomicWithCommit || ev.GuaranteeReason != ReasonProvisionalD10 ||
			ev.Provenance != effectcommit.ProvenanceRealPG {
			t.Fatalf("evidence[%d] guarantee=%q reason=%q provenance=%q", i, ev.Guarantee, ev.GuaranteeReason, ev.Provenance)
		}
	}
}

func TestDeclaredProviderRequiredRunnerAckLossThenReplay(t *testing.T) {
	f := openFixture(t)
	installTrustedOwnerFixture(t, f)
	ctx := context.Background()
	req := f.req
	req.Payload = []byte("3")
	grant := f.grant(t)
	owner, err := NewWithTrustedOwnerRoutine(f.pool, f.schema)
	if err != nil {
		t.Fatal(err)
	}
	// The plain ack-loss wrapper declares nothing, so a Required Runner refuses it.
	if _, err := effectcommit.NewRequiredRunner(uncertainProvider{inner: owner}, effectcommit.GuaranteeAtomicWithCommit,
		effectcommit.AuditConfig{}); !errors.Is(err, effectcommit.ErrGuaranteeUndeclared) {
		t.Fatalf("undeclaring wrapper was not refused: %v", err)
	}

	sink := &collectingSink{}
	lossy := requiredRunner(t, declaredUncertain{uncertainProvider{inner: owner}}, sink)
	got, err := lossy.Execute(ctx, req, grant)
	var uncertain *effectcommit.CommitUncertainError
	if got != (effectcommit.Result{}) || !errors.As(err, &uncertain) {
		t.Fatalf("lost acknowledgement was not uncertain: %+v err=%v", got, err)
	}
	a, reservations, history, outbox, receipts := ownerCounts(t, f)
	value, version := f.readObject(t)
	if a != 0 || reservations != 1 || history != 1 || outbox != 1 || receipts != 1 || value != "3" || version != 1 {
		t.Fatalf("effects and receipt not committed together: %d %d %d %d %d %q %d", a, reservations, history, outbox, receipts, value, version)
	}

	retry, err := requiredRunner(t, owner, sink).Execute(ctx, req, grant)
	if err != nil || retry.Status != effectcommit.StatusReplayed || retry.Receipt.ResourceVersion != 1 {
		t.Fatalf("retry after ack loss: %+v err=%v", retry, err)
	}
	a, reservations, history, outbox, receipts = ownerCounts(t, f)
	if a != 0 || reservations != 1 || history != 1 || outbox != 1 || receipts != 1 {
		t.Fatalf("retry duplicated effects: %d %d %d %d %d", a, reservations, history, outbox, receipts)
	}
	evs := sink.all()
	if len(evs) != 2 || evs[0].ErrorClass != effectcommit.ErrorClassCommitUncertain || evs[1].Status != effectcommit.StatusReplayed {
		t.Fatalf("evidence=%+v", evs)
	}
	assertEvidenceDeclaresProvisional(t, evs)
}

func TestDeclaredProviderRequiredRunnerConcurrentSameOperationCommitsOnce(t *testing.T) {
	f := openFixture(t)
	installTrustedOwnerFixture(t, f)
	ctx := context.Background()
	req := f.req
	req.Payload = []byte("3")
	grant := f.grant(t)
	owner, err := NewWithTrustedOwnerRoutine(f.pool, f.schema)
	if err != nil {
		t.Fatal(err)
	}
	sink := &collectingSink{}
	runner := requiredRunner(t, owner, sink)
	const workers = 6
	type attempt struct {
		res effectcommit.Result
		err error
	}
	out := make(chan attempt, workers)
	begin := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-begin
			r, err := runner.Execute(ctx, req, grant)
			out <- attempt{r, err}
		}()
	}
	close(begin)
	wg.Wait()
	close(out)
	committed, replayed := 0, 0
	for x := range out {
		if x.err != nil {
			t.Fatalf("concurrent execute error: %v", x.err)
		}
		switch x.res.Status {
		case effectcommit.StatusCommitted:
			committed++
		case effectcommit.StatusReplayed:
			replayed++
		default:
			t.Fatalf("unexpected status: %+v", x.res)
		}
	}
	if committed != 1 || replayed != workers-1 {
		t.Fatalf("committed=%d replayed=%d", committed, replayed)
	}
	a, reservations, history, outbox, receipts := ownerCounts(t, f)
	if a != 0 || reservations != 1 || history != 1 || outbox != 1 || receipts != 1 {
		t.Fatalf("duplicate owner effects: %d %d %d %d %d", a, reservations, history, outbox, receipts)
	}
	assertEvidenceDeclaresProvisional(t, sink.all())
}

func TestDeclaredProviderRequiredRunnerConcurrentRevokeIsAllOrNothing(t *testing.T) {
	for iteration := 0; iteration < 8; iteration++ {
		f := openFixture(t)
		installTrustedOwnerFixture(t, f)
		ctx := context.Background()
		req := f.req
		req.Payload = []byte("3")
		grant := f.grant(t)
		owner, err := NewWithTrustedOwnerRoutine(f.pool, f.schema)
		if err != nil {
			t.Fatal(err)
		}
		runner := requiredRunner(t, owner, nil)
		begin := make(chan struct{})
		var wg sync.WaitGroup
		var result effectcommit.Result
		var writeErr, revokeErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-begin
			result, writeErr = runner.Execute(ctx, req, grant)
		}()
		go func() {
			defer wg.Done()
			<-begin
			_, revokeErr = f.pool.Exec(ctx, "UPDATE "+f.schema+".subjects SET role='VIEWER' WHERE subject=$1", req.Scope.Subject)
		}()
		close(begin)
		wg.Wait()
		if writeErr != nil || revokeErr != nil {
			t.Fatalf("concurrent database failure: %v / %v", writeErr, revokeErr)
		}
		a, reservations, history, outbox, receipts := ownerCounts(t, f)
		_, version := f.readObject(t)
		switch result.Status {
		case effectcommit.StatusCommitted:
			if a != 0 || reservations != 1 || history != 1 || outbox != 1 || receipts != 1 || version != 1 {
				t.Fatalf("committed but partial: %d %d %d %d %d v%d", a, reservations, history, outbox, receipts, version)
			}
		case effectcommit.StatusDenied:
			if a != 3 || reservations != 0 || history != 0 || outbox != 0 || receipts != 0 || version != 0 {
				t.Fatalf("denied but effects remain: %d %d %d %d %d v%d", a, reservations, history, outbox, receipts, version)
			}
		default:
			t.Fatalf("unexpected status: %+v", result)
		}
	}
}

// TestDeclaredProviderRequiredRunnerBlocksOnUncommittedRevocation is the
// deterministic check of the authority row lock. Another transaction revokes
// (UPDATE, uncommitted) and holds the authority row; the declared Runner's
// CheckAuthority must wait on that row lock, and after the revocation commits it
// must see the changed version and Deny with no effect and no receipt. If the
// lock is not taken (FOR UPDATE removed, or CheckAuthority not calling the lock
// function) Execute returns while the revocation is still uncommitted.
func TestDeclaredProviderRequiredRunnerBlocksOnUncommittedRevocation(t *testing.T) {
	f := openFixture(t)
	installTrustedOwnerFixture(t, f)
	ctx := context.Background()
	req := f.req
	req.Payload = []byte("3")
	grant := f.grant(t)
	owner, err := NewWithTrustedOwnerRoutine(f.pool, f.schema)
	if err != nil {
		t.Fatal(err)
	}
	runner := requiredRunner(t, owner, nil)

	revoker, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = revoker.Rollback(context.Background()) }()
	if _, err := revoker.Exec(ctx, "UPDATE "+f.schema+".subjects SET role='VIEWER' WHERE subject=$1", req.Scope.Subject); err != nil {
		t.Fatal(err)
	}

	type outcome struct {
		res effectcommit.Result
		err error
	}
	done := make(chan outcome, 1)
	go func() {
		r, err := runner.Execute(ctx, req, grant)
		done <- outcome{r, err}
	}()
	select {
	case o := <-done:
		t.Fatalf("Execute did not wait for the uncommitted revocation (authority row not locked): %+v err=%v", o.res, o.err)
	case <-time.After(500 * time.Millisecond):
	}
	if err := revoker.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	select {
	case o := <-done:
		if o.err != nil || o.res.Status != effectcommit.StatusDenied || o.res.Receipt != (effectcommit.Receipt{}) {
			t.Fatalf("after revocation commit: %+v err=%v", o.res, o.err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Execute stayed blocked after the revocation committed")
	}
	a, reservations, history, outbox, receipts := ownerCounts(t, f)
	value, version := f.readObject(t)
	if a != 3 || reservations != 0 || history != 0 || outbox != 0 || receipts != 0 || value != "original" || version != 0 {
		t.Fatalf("denied but state changed: %d %d %d %d %d %q %d", a, reservations, history, outbox, receipts, value, version)
	}
}

// authorityLockPauseProvider pauses the executor immediately after its real
// PostgreSQL CheckAuthority has acquired the authority row lock. This controls
// the lock order without relying on scheduler timing. It pauses once more
// immediately before the real Commit, where the lock must still be held.
type authorityLockPauseProvider struct {
	inner         Provider
	checkReturned chan<- int32
	resume        <-chan struct{}
	commitReached chan<- struct{}
	resumeCommit  <-chan struct{}
}

func (p authorityLockPauseProvider) Guarantee() effectcommit.Guarantee {
	return effectcommit.DeclaredGuarantee(p.inner)
}

func (p authorityLockPauseProvider) Begin(ctx context.Context) (effectcommit.Transaction, error) {
	tx, err := p.inner.Begin(ctx)
	if err != nil {
		return nil, err
	}
	postgresTx, ok := tx.(*transaction)
	if !ok {
		_ = tx.Rollback()
		return nil, fmt.Errorf("expected PostgreSQL transaction, got %T", tx)
	}
	var backendPID int32
	if err := postgresTx.tx.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&backendPID); err != nil {
		_ = tx.Rollback()
		return nil, fmt.Errorf("read executor backend PID: %w", err)
	}
	return authorityLockPauseTransaction{
		Transaction:   tx,
		checkReturned: p.checkReturned,
		resume:        p.resume,
		commitReached: p.commitReached,
		resumeCommit:  p.resumeCommit,
		backendPID:    backendPID,
	}, nil
}

type authorityLockPauseTransaction struct {
	effectcommit.Transaction
	checkReturned chan<- int32
	resume        <-chan struct{}
	commitReached chan<- struct{}
	resumeCommit  <-chan struct{}
	backendPID    int32
}

func (t authorityLockPauseTransaction) Commit(ctx context.Context) error {
	select {
	case t.commitReached <- struct{}{}:
	case <-ctx.Done():
		_ = t.Transaction.Rollback()
		return ctx.Err()
	}
	select {
	case <-t.resumeCommit:
		return t.Transaction.Commit(ctx)
	case <-ctx.Done():
		_ = t.Transaction.Rollback()
		return ctx.Err()
	}
}

func (t authorityLockPauseTransaction) CheckAuthority(ctx context.Context, scope effectcommit.Scope, epochs legacyauthorization.AuthorityEpochs) (bool, error) {
	allowed, err := t.Transaction.CheckAuthority(ctx, scope, epochs)
	if err != nil || !allowed {
		return allowed, err
	}
	select {
	case t.checkReturned <- t.backendPID:
	case <-ctx.Done():
		return false, ctx.Err()
	}
	select {
	case <-t.resume:
		return true, nil
	case <-ctx.Done():
		return false, ctx.Err()
	}
}

// TestDeclaredProviderRequiredRunnerExecutorLocksBeforeRevocation covers the
// inverse order to TestDeclaredProviderRequiredRunnerBlocksOnUncommittedRevocation:
// after the executor has acquired the authority lock, PostgreSQL blocks the
// revoker until the authorized effect+receipt commit; the later revocation is
// then visible to subsequent requests using the stale Grant.
func TestDeclaredProviderRequiredRunnerExecutorLocksBeforeRevocation(t *testing.T) {
	f := openFixture(t)
	installTrustedOwnerFixture(t, f)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	req := f.req
	req.Payload = []byte("3")
	grant := f.grant(t)
	owner, err := NewWithTrustedOwnerRoutine(f.pool, f.schema)
	if err != nil {
		t.Fatal(err)
	}

	authorityChecked := make(chan int32, 1)
	resumeExecutor := make(chan struct{})
	commitReached := make(chan struct{}, 1)
	resumeCommit := make(chan struct{})
	var releaseOnce sync.Once
	releaseExecutor := func() { releaseOnce.Do(func() { close(resumeExecutor) }) }
	var commitOnce sync.Once
	releaseCommit := func() { commitOnce.Do(func() { close(resumeCommit) }) }
	type executeResult struct {
		result effectcommit.Result
		err    error
	}
	type revokeResult struct {
		rowsAffected int64
		err          error
	}
	executed := make(chan executeResult, 1)
	var revoked chan revokeResult
	var rollbackRevoker func()
	executorStarted, executorJoined := false, false
	revokerStarted, revokerJoined := false, false
	t.Cleanup(func() {
		cancel()
		releaseExecutor()
		releaseCommit()
		if executorStarted && !executorJoined {
			select {
			case <-executed:
			case <-time.After(5 * time.Second):
				t.Errorf("executor goroutine did not stop during cleanup")
			}
		}
		if revokerStarted && !revokerJoined {
			select {
			case <-revoked:
			case <-time.After(5 * time.Second):
				t.Errorf("revoker goroutine did not stop during cleanup")
			}
		}
		if rollbackRevoker != nil {
			rollbackRevoker()
		}
	})

	provider := authorityLockPauseProvider{inner: owner, checkReturned: authorityChecked, resume: resumeExecutor, commitReached: commitReached, resumeCommit: resumeCommit}
	runner := requiredRunner(t, provider, nil)
	executorStarted = true
	go func() {
		result, err := runner.Execute(ctx, req, grant)
		executed <- executeResult{result: result, err: err}
	}()

	// This signal is emitted only after the actual CheckAuthority call has
	// returned allowed=true; the underlying lock remains held by the transaction.
	var executorPID int32
	select {
	case executorPID = <-authorityChecked:
	case <-ctx.Done():
		t.Fatalf("executor did not acquire the authority lock: %v", ctx.Err())
	}

	revoker, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatalf("begin revocation: %v", err)
	}
	rollbackRevoker = func() { _ = revoker.Rollback(context.Background()) }
	var revokerPID int32
	if err := revoker.QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&revokerPID); err != nil {
		t.Fatalf("read revoker backend PID: %v", err)
	}

	revoked = make(chan revokeResult, 1)
	revokerStarted = true
	go func() {
		tag, err := revoker.Exec(ctx, "UPDATE "+f.schema+".subjects SET role='VIEWER' WHERE subject=$1", req.Scope.Subject)
		if err != nil {
			revoked <- revokeResult{err: err}
			return
		}
		if err := revoker.Commit(ctx); err != nil {
			revoked <- revokeResult{err: err}
			return
		}
		revoked <- revokeResult{rowsAffected: tag.RowsAffected()}
	}()

	// Observe the lock manager directly rather than inferring a block from a
	// fixed sleep. The executor pause is controlled by the test barrier above.
	deadline := time.NewTimer(5 * time.Second)
	defer deadline.Stop()
	poll := time.NewTicker(10 * time.Millisecond)
	defer poll.Stop()
	blockedByExecutor := false
	for !blockedByExecutor {
		if err := f.pool.QueryRow(ctx,
			"SELECT $1::integer = ANY(pg_blocking_pids($2::integer))", executorPID, revokerPID,
		).Scan(&blockedByExecutor); err != nil {
			t.Fatalf("inspect PostgreSQL lock wait: %v", err)
		}
		if blockedByExecutor {
			break
		}
		select {
		case result := <-revoked:
			revokerJoined = true
			t.Fatalf("revocation finished without waiting: rows=%d err=%v", result.rowsAffected, result.err)
		case <-deadline.C:
			t.Fatalf("revoker backend %d was not waiting on executor backend %d", revokerPID, executorPID)
		case <-ctx.Done():
			t.Fatalf("context expired while observing lock order: %v", ctx.Err())
		case <-poll.C:
		}
	}

	releaseExecutor()
	// The effect and receipt are written but not committed. The revoker must
	// still wait here: a lock released any earlier than Commit fails this check.
	select {
	case <-commitReached:
	case result := <-executed:
		executorJoined = true
		t.Fatalf("executor finished without reaching commit: %+v err=%v", result.result, result.err)
	case <-ctx.Done():
		t.Fatalf("executor did not reach commit: %v", ctx.Err())
	}
	var stillBlocked bool
	if err := f.pool.QueryRow(ctx,
		"SELECT $1::integer = ANY(pg_blocking_pids($2::integer))", executorPID, revokerPID,
	).Scan(&stillBlocked); err != nil {
		t.Fatalf("inspect PostgreSQL lock wait before commit: %v", err)
	}
	if !stillBlocked {
		t.Fatalf("revoker backend %d no longer waits on executor backend %d before commit; the authority lock was released early", revokerPID, executorPID)
	}

	releaseCommit()
	select {
	case result := <-executed:
		executorJoined = true
		if result.err != nil || result.result.Status != effectcommit.StatusCommitted || result.result.Receipt.ResourceVersion != 1 {
			t.Fatalf("executor should commit before revocation: %+v err=%v", result.result, result.err)
		}
	case <-ctx.Done():
		t.Fatalf("executor did not finish after releasing authority lock: %v", ctx.Err())
	}
	select {
	case result := <-revoked:
		revokerJoined = true
		if result.err != nil || result.rowsAffected != 1 {
			t.Fatalf("revocation should commit after executor: rows=%d err=%v", result.rowsAffected, result.err)
		}
	case <-ctx.Done():
		t.Fatalf("revocation did not complete after executor committed: %v", ctx.Err())
	}

	available, reservations, history, outbox, receipts := ownerCounts(t, f)
	value, version := f.readObject(t)
	if available != 0 || reservations != 1 || history != 1 || outbox != 1 || receipts != 1 || value != "3" || version != 1 {
		t.Fatalf("executor effect was not atomic before revocation: inventory=%d reservations=%d history=%d outbox=%d receipts=%d value=%q version=%d",
			available, reservations, history, outbox, receipts, value, version)
	}
	var role string
	var membershipEpoch int64
	if err := f.pool.QueryRow(ctx, "SELECT s.role, a.membership FROM "+f.schema+".subjects s JOIN "+f.schema+
		".authority a USING (subject) WHERE s.subject=$1", req.Scope.Subject).Scan(&role, &membershipEpoch); err != nil {
		t.Fatalf("read final authority state: %v", err)
	}
	if role != "VIEWER" || membershipEpoch != int64(grant.Epochs.Membership+1) {
		t.Fatalf("revocation state: role=%q membership epoch=%d; want VIEWER / %d", role, membershipEpoch, grant.Epochs.Membership+1)
	}

	// The committed receipt is not disclosed on a later request carrying the
	// now-revoked Grant.
	replay, err := requiredRunner(t, owner, nil).Execute(ctx, req, grant)
	if err != nil || replay.Status != effectcommit.StatusDenied || replay.Receipt != (effectcommit.Receipt{}) {
		t.Fatalf("revoked Grant must not replay the receipt: %+v err=%v", replay, err)
	}
	available, reservations, history, outbox, receipts = ownerCounts(t, f)
	value, version = f.readObject(t)
	if available != 0 || reservations != 1 || history != 1 || outbox != 1 || receipts != 1 || value != "3" || version != 1 {
		t.Fatalf("denied replay changed committed state: inventory=%d reservations=%d history=%d outbox=%d receipts=%d value=%q version=%d",
			available, reservations, history, outbox, receipts, value, version)
	}
}

// failBeforeCommit rolls back and returns an error instead of committing, and
// declares its own level explicitly. Authority check, owner effect and receipt
// have all been executed on the transaction by then; none may survive. This is
// what detects a receipt INSERT or an owner effect that ran outside the commit.
type failBeforeCommit struct{ inner Provider }

func (failBeforeCommit) Guarantee() effectcommit.Guarantee {
	return effectcommit.Guarantee{Level: effectcommit.GuaranteeAtomicWithCommit, Reason: "test wrapper"}
}

func (w failBeforeCommit) Begin(ctx context.Context) (effectcommit.Transaction, error) {
	tx, err := w.inner.Begin(ctx)
	if err != nil {
		return nil, err
	}
	return failBeforeCommitTx{Transaction: tx}, nil
}

type failBeforeCommitTx struct{ effectcommit.Transaction }

func (t failBeforeCommitTx) Commit(context.Context) error {
	_ = t.Transaction.Rollback()
	return errors.New("commit not reached")
}

func TestDeclaredProviderRequiredRunnerPreCommitFailureLeavesNoReceiptNorOwnerEffect(t *testing.T) {
	f := openFixture(t)
	installTrustedOwnerFixture(t, f)
	ctx := context.Background()
	req := f.req
	req.Payload = []byte("3")
	grant := f.grant(t)
	owner, err := NewWithTrustedOwnerRoutine(f.pool, f.schema)
	if err != nil {
		t.Fatal(err)
	}
	runner := requiredRunner(t, failBeforeCommit{inner: owner}, nil)
	got, err := runner.Execute(ctx, req, grant)
	if err == nil || got.Status == effectcommit.StatusCommitted {
		t.Fatalf("pre-commit failure reported as success: %+v err=%v", got, err)
	}
	a, reservations, history, outbox, receipts := ownerCounts(t, f)
	value, version := f.readObject(t)
	if a != 3 || reservations != 0 || history != 0 || outbox != 0 || receipts != 0 || value != "original" || version != 0 {
		t.Fatalf("effect or receipt survived without commit: stock=%d reservations=%d history=%d outbox=%d receipts=%d object=%q v%d",
			a, reservations, history, outbox, receipts, value, version)
	}
}
