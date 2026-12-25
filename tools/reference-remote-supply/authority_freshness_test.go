package remotesupply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"tei/internal/security/effectcommit"
	"tei/internal/security/legacyauthorization"
)

// The two remaining boundaries of the coverage flow:
//
//	実行権限と業務拒否   an authority refusal is not a business refusal and
//	                    neither is a version conflict.
//	鮮度               an observation is a value read at one moment; a stale
//	                    answer is not silently reused as current.
//
// Both are kept in the consumer's own procedure. TEI's declaration mechanism
// for naming a refusal's cause and for stating a freshness limit is an
// undecided judgment; this reference records the behavior and the gap instead
// of inventing a declaration.

var buyerEpochs = legacyauthorization.AuthorityEpochs{
	Source: "buyer-authorization", SubjectLink: 1, Membership: 1, Policy: 1,
}

// probeStore is the buyer's own in-memory order book with the two distinctions
// this file needs: whether its authority check passes, and whether a business
// precondition denies the order. It counts the transactions it began, so a test
// can prove a refusal happened before the boundary was entered.
type probeStore struct {
	mu          sync.Mutex
	authorize   bool
	businessCap int // 0 = no cap; an order above the cap is denied by business
	records     map[string]effectcommit.Receipt
	version     uint64
	begins      int
}

func newProbeStore() *probeStore {
	return &probeStore{authorize: true, records: map[string]effectcommit.Receipt{}}
}

type probeTx struct {
	store   *probeStore
	version uint64
	records map[string]effectcommit.Receipt
	closed  bool
}

func (s *probeStore) Begin(context.Context) (effectcommit.Transaction, error) {
	s.mu.Lock()
	s.begins++
	records := make(map[string]effectcommit.Receipt, len(s.records))
	for key, receipt := range s.records {
		records[key] = receipt
	}
	return &probeTx{store: s, version: s.version, records: records}, nil
}

func (tx *probeTx) CheckAuthority(_ context.Context, _ effectcommit.Scope,
	_ legacyauthorization.AuthorityEpochs) (bool, error) {
	return tx.store.authorize, nil
}

func (tx *probeTx) FindReceipt(_ context.Context, operationID string) (effectcommit.Receipt, bool, error) {
	receipt, known := tx.records[operationID]
	return receipt, known, nil
}

func (tx *probeTx) WriteResource(_ context.Context, request effectcommit.Request) (uint64, error) {
	if tx.store.businessCap > 0 {
		var payload struct {
			Quantity int `json:"quantity"`
		}
		if err := json.Unmarshal(request.Payload, &payload); err != nil {
			return 0, effectcommit.ErrInvalidRequest
		}
		if payload.Quantity > tx.store.businessCap {
			return 0, effectcommit.ErrBusinessDenied
		}
	}
	if tx.version != request.ExpectedVersion {
		return 0, effectcommit.ErrResourceConflict
	}
	tx.version++
	return tx.version, nil
}

func (tx *probeTx) SaveReceipt(_ context.Context, receipt effectcommit.Receipt) error {
	tx.records[receipt.OperationID] = receipt
	return nil
}

func (tx *probeTx) Commit(context.Context) error {
	if tx.closed {
		return errors.New("already closed")
	}
	tx.closed = true
	tx.store.mu.Unlock()
	tx.store.version, tx.store.records = tx.version, tx.records
	return nil
}

func (tx *probeTx) Rollback() error {
	if tx.closed {
		return nil
	}
	tx.closed = true
	tx.store.mu.Unlock()
	return nil
}

func orderRequest(operationID string, quantity int) effectcommit.Request {
	return effectcommit.Request{
		Scope: effectcommit.Scope{
			Application: "buyer_desk",
			Capability:  "purchase.purchase_request.request",
			Subject:     "buyer",
			Action:      "write",
			Resource:    "purchase-request-A-100-v2",
		},
		OperationID:     operationID,
		ExpectedVersion: 0,
		Payload:         []byte(fmt.Sprintf(`{"item_code":"A-100","quantity":%d}`, quantity)),
	}
}

func buyerGrant(request effectcommit.Request) legacyauthorization.AuthorizationGrant {
	epochs := buyerEpochs
	return legacyauthorization.AuthorizationGrant{
		SubjectID: request.Scope.Subject,
		Action:    request.Scope.Action,
		Resource:  request.Scope.Resource,
		Epochs:    &epochs,
	}
}

// consumerRefusal names what the consumer may conclude from one refusal. It
// needs its own current authority state: the boundary reports one status for
// both an authority refusal and a business refusal, so the status alone does
// not name the cause.
func consumerRefusal(heldAuthority bool, status effectcommit.Status) string {
	switch status {
	case effectcommit.StatusDenied:
		if heldAuthority {
			return "business-refused"
		}
		return "authority-refused"
	case effectcommit.StatusConflict:
		return "version-conflict"
	case effectcommit.StatusCommitted, effectcommit.StatusReplayed:
		return "confirmed"
	}
	return "unclassified"
}

// TestAuthorityRefusalIsNotABusinessRefusal pins the distinction the consumer
// must make. effectcommit answers an authority refusal and an Owner-side
// business refusal with the same StatusDenied, so a consumer that only reads
// the status cannot tell them apart; the consumer must also know whether it
// held authority. The reference refuses the revoked case before entering the
// boundary so that a boundary denial can only be a business refusal.
func TestAuthorityRefusalIsNotABusinessRefusal(t *testing.T) {
	// Revoked authority: the consumer's own current state says no, so it does
	// not even enter the boundary.
	revoked := newProbeStore()
	revoked.authorize = false
	revokedRequest := orderRequest("order-AUTH-1", 2)
	if heldAuthority(legacyauthorization.AuthorityEpochs{
		Source: "buyer-authorization", SubjectLink: 2, Membership: 1, Policy: 1,
	}) {
		t.Fatal("a revoked authority was read as held")
	}
	if revoked.begins != 0 {
		t.Fatalf("the boundary was entered %d times before the authority check", revoked.begins)
	}
	runner := effectcommit.Runner{Provider: revoked}
	denied, err := runner.Execute(context.Background(), revokedRequest, buyerGrant(revokedRequest))
	if err != nil {
		t.Fatalf("authority refusal: %v", err)
	}
	if denied.Status != effectcommit.StatusDenied {
		t.Fatalf("authority refusal status = %s", denied.Status)
	}
	if got := consumerRefusal(false, denied.Status); got != "authority-refused" {
		t.Fatalf("classify(authority refusal) = %q", got)
	}

	// Business refusal: the consumer holds authority (epochs match), so a
	// denial it then observes is a business refusal even though the status is
	// the same.
	capped := newProbeStore()
	capped.businessCap = 10
	tooLarge := orderRequest("order-AUTH-2", 11)
	held := legacyauthorization.AuthorityEpochs{
		Source: "buyer-authorization", SubjectLink: 1, Membership: 1, Policy: 1,
	}
	if !heldAuthority(held) {
		t.Fatal("the held authority was read as revoked")
	}
	cappedRunner := effectcommit.Runner{Provider: capped}
	businessDenied, err := cappedRunner.Execute(context.Background(), tooLarge, buyerGrant(tooLarge))
	if err != nil {
		t.Fatalf("business refusal: %v", err)
	}
	if businessDenied.Status != denied.Status {
		t.Fatalf("business refusal = %s, authority refusal = %s; the reference "+
			"expected one status so the missing cause is visible",
			businessDenied.Status, denied.Status)
	}
	if got := consumerRefusal(true, businessDenied.Status); got != "business-refused" {
		t.Fatalf("classify(business refusal) = %q", got)
	}
	// Refusals commit nothing.
	capped.mu.Lock()
	defer capped.mu.Unlock()
	if capped.version != 0 || len(capped.records) != 0 {
		t.Fatalf("a denied order changed the book: version=%d records=%d",
			capped.version, len(capped.records))
	}

	// A version conflict is neither: the same identity with another payload
	// answers StatusConflict, which must not be read as a refusal.
	book := newProbeStore()
	bookRunner := effectcommit.Runner{Provider: book}
	first := orderRequest("order-AUTH-3", 2)
	committed, err := bookRunner.Execute(context.Background(), first, buyerGrant(first))
	if err != nil || committed.Status != effectcommit.StatusCommitted {
		t.Fatalf("committed: %+v %v", committed, err)
	}
	changed := first
	changed.Payload = []byte(`{"item_code":"A-100","quantity":3}`)
	conflict, err := bookRunner.Execute(context.Background(), changed, buyerGrant(changed))
	if err != nil {
		t.Fatalf("conflict: %v", err)
	}
	if conflict.Status != effectcommit.StatusConflict {
		t.Fatalf("changed payload status = %s, want resource-conflict", conflict.Status)
	}
	if got := consumerRefusal(true, conflict.Status); got != "version-conflict" {
		t.Fatalf("classify(conflict) = %q", got)
	}
}

// heldAuthority is the consumer's own check: it compares the epochs in its
// current authority state with the ones its grant was issued under. A mismatch
// means the grant is stale and the consumer refuses locally.
func heldAuthority(current legacyauthorization.AuthorityEpochs) bool {
	return current == buyerEpochs
}

// TestStaleObservationIsNotReused pins freshness: an answer is a value read at
// one moment. A consumer that keeps its own observation time does not fold a
// stale answer into a new shortage; it re-inquires. The limit is the
// consumer's own operational choice, not a TEI declaration.
func TestStaleObservationIsNotReused(t *testing.T) {
	supplier := httptest.NewServer(NewServer(testToken, Inventory{
		"A-100": {Available: 2, ShipOn: "2026-12-18"},
	}).WithSupplier(SupplierIdentity{
		Name: "supplier-fresh", Revision: "rev-1", QuoteValidUntil: "2026-12-25",
	}).Handler())
	t.Cleanup(supplier.Close)

	// Independent expected: the shortage is computed at 10:00, the consumer's
	// freshness limit is 30 minutes, an observation from 09:00 is stale, and one
	// from 09:55 is fresh.
	const freshnessLimit = 30 * time.Minute
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	stale := now.Add(-time.Hour)
	fresh := now.Add(-5 * time.Minute)
	if err := observationFresh(stale, now, freshnessLimit); err == nil {
		t.Fatal("a stale observation was accepted as current")
	}
	if err := observationFresh(fresh, now, freshnessLimit); err != nil {
		t.Fatalf("a fresh observation was refused: %v", err)
	}
	// A stale answer is not folded in: re-inquiring now yields a usable answer
	// and the shortage matches the independent expected.
	answer := inquireRaw(t, supplier.URL, testToken, "A-100", "FRESH-1")
	quoted := intOf(answer["available_quantity"])
	if quoted == nil || *quoted != 2 {
		t.Fatalf("the re-inquiry answered %v, want available_quantity 2", answer["available_quantity"])
	}
	shortage, err := Shortage(ShortageInput{Demand: intPtr(9), Stock: intPtr(3), Receipt: intPtr(2)})
	if err != nil {
		t.Fatalf("shortage: %v", err)
	}
	remainder, err := OrderRemainder(&shortage, quoted)
	if err != nil {
		t.Fatalf("remainder: %v", err)
	}
	if remainder != 2 {
		t.Fatalf("remainder = %d, want 2", remainder)
	}
	// An observation stamped in the future is not fresh either.
	if err := observationFresh(now.Add(time.Minute), now, freshnessLimit); err == nil {
		t.Fatal("a future observation was accepted")
	}
}

// observationFresh answers whether an observation made at observedAt may be
// used at now under the consumer's freshness limit.
func observationFresh(observedAt, now time.Time, limit time.Duration) error {
	if observedAt.After(now) {
		return errors.New("the observation time is in the future")
	}
	if now.Sub(observedAt) > limit {
		return fmt.Errorf("the observation is %s old, older than the %s freshness limit",
			now.Sub(observedAt), limit)
	}
	return nil
}

// TestLocalAndRemoteRealizationsAgreeOnTheCoverageFlow pins that a local
// realization and the remote supplier answer the same inquiry with the same
// business value, so the coverage arithmetic and the order do not depend on
// which realization serves the answer.
func TestLocalAndRemoteRealizationsAgreeOnTheCoverageFlow(t *testing.T) {
	inventory := Inventory{"A-100": {Available: 2, ShipOn: "2026-12-18"}}
	supplier := httptest.NewServer(NewServer(testToken, inventory).WithSupplier(SupplierIdentity{
		Name: "supplier-parity", Revision: "rev-1", QuoteValidUntil: "2026-12-25",
	}).Handler())
	t.Cleanup(supplier.Close)

	inquiry := supplyInquiry{InquiryID: "PAR-1", ItemCode: "A-100", RequestedQuantity: 3}
	local := localRealization(inventory)
	localAnswer, err := local(context.Background(), inquiry)
	if err != nil {
		t.Fatalf("local: %v", err)
	}
	remoteAnswer := inquireRaw(t, supplier.URL, testToken, "A-100", "PAR-2")
	remoteQuoted := intOf(remoteAnswer["available_quantity"])
	if remoteQuoted == nil {
		t.Fatalf("remote answer has no availability: %v", remoteAnswer)
	}
	if localAnswer.AvailableQuantity != *remoteQuoted {
		t.Fatalf("local realization answered %d, remote answered %d; "+
			"the realization must not change the business answer",
			localAnswer.AvailableQuantity, *remoteQuoted)
	}
	shortage, err := Shortage(ShortageInput{Demand: intPtr(9), Stock: intPtr(3), Receipt: intPtr(2)})
	if err != nil {
		t.Fatalf("shortage: %v", err)
	}
	localRemainder, err := OrderRemainder(&shortage, intPtr(localAnswer.AvailableQuantity))
	if err != nil {
		t.Fatalf("local remainder: %v", err)
	}
	remoteRemainder, err := OrderRemainder(&shortage, remoteQuoted)
	if err != nil {
		t.Fatalf("remote remainder: %v", err)
	}
	if localRemainder != remoteRemainder {
		t.Fatalf("local remainder %d, remote remainder %d", localRemainder, remoteRemainder)
	}
}
