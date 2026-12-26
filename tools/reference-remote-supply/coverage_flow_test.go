package remotesupply

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"tei/internal/externalcall"
	"tei/internal/operations"
	"tei/internal/security/effectcommit"
	"tei/internal/security/legacyauthorization"
)

// The coverage flow pins the distinctions of the demand/stock/receipt/supply
// answer combination:
//
//	供給回答と発注      the quotation is an observation; the order is a separate
//	                    operation with its own identity.
//	計算と外部作用      the shortage arithmetic is the caller's own computation
//	                    over typed inputs; only the order is a confirmed effect.
//	受付と確定          the inquiry's 202 is an acceptance; the order's receipt
//	                    is the confirmation, and a replay never duplicates it.
//	見積期限・識別      the quotation's expiry and identity live in the
//	                    supplier's own vocabulary; the consumer's explicit
//	                    mapping refuses an expired or non-matching quotation.

func publishedFilePath(t *testing.T) string {
	t.Helper()
	absolute, err := filepath.Abs(filepath.Join("..", "..", "examples", "remote-supply", "published", "supply-answers.openapi.json"))
	if err != nil {
		t.Fatalf("resolve published document: %v", err)
	}
	return absolute
}

func importedContract(t *testing.T) operations.ExternalContract {
	t.Helper()
	body, err := os.ReadFile(publishedFilePath(t))
	if err != nil {
		t.Fatalf("read the published document: %v", err)
	}
	contract, err := operations.ReadExternalContract(body)
	if err != nil {
		t.Fatalf("import the published document: %v", err)
	}
	return contract
}

func coverageBinding(baseURL string) externalcall.Binding {
	binding := externalcall.Binding{
		SchemaVersion: externalcall.BindingSchemaVersion,
		BaseURL:       baseURL,
		Credential:    &externalcall.Credential{Scheme: "bearer", Env: callerCredentialEnv},
		TimeoutMS:     5000,
		Idempotency:   &externalcall.Idempotency{Header: "Idempotency-Key"},
		Lookup:        &externalcall.LookupBinding{Method: "GET", Path: "/supply/answers/{idempotencyKey}"},
	}
	if err := binding.Validate(); err != nil {
		panic(err)
	}
	return binding
}

// inquireRaw sends one inquiry and returns the raw observed answer. The quote
// fields ride in the supplier's own vocabulary; the published document does
// not declare them, so the consumer reads them as its own local contract.
func inquireRaw(t *testing.T, baseURL, token, item, key string) map[string]any {
	t.Helper()
	contract := importedContract(t)
	binding := coverageBinding(baseURL)
	plan, err := externalcall.BuildPlan(contract, binding, "POST:/supply/answers",
		[]string{
			"inquiry_id=" + key,
			"item_code=" + item,
			"requested_quantity=3",
		},
		nil, nil, nil, key)
	if err != nil {
		t.Fatalf("plan the inquiry: %v", err)
	}
	result, err := externalcall.Execute(context.Background(), contract, binding, plan,
		externalcall.ExecuteOptions{Secret: token, Mode: "send"})
	if err != nil {
		t.Fatalf("send the inquiry: %v", err)
	}
	if result.Outcome != externalcall.OutcomeAcceptedPending {
		t.Fatalf("inquiry outcome = %s", result.Outcome)
	}
	lookupPlan, err := externalcall.BuildLookupPlan(contract, binding, "POST:/supply/answers", key)
	if err != nil {
		t.Fatalf("plan the result inquiry: %v", err)
	}
	capture := &captureLookupTransport{}
	client := &http.Client{Transport: capture, Timeout: time.Duration(binding.TimeoutMS) * time.Millisecond}
	observed, err := externalcall.PerformLookup(context.Background(), contract, binding, lookupPlan, token, client)
	if err != nil {
		t.Fatalf("inquire the result: %v", err)
	}
	if observed.Outcome != externalcall.OutcomeLookupObserved || observed.Lookup == nil {
		t.Fatalf("result inquiry outcome = %s", observed.Outcome)
	}
	var answer map[string]any
	if err := json.Unmarshal(capture.body.Bytes(), &answer); err != nil {
		t.Fatalf("decode the raw answer: %v", err)
	}
	return answer
}

// demandIdentity is the buyer's own identification triple for one demand row.
type demandIdentity struct {
	Item             string
	Unit             string
	RequestedVersion string
}

// quotationIdentity is what the consumer states about the answer it received.
// The published contract carries only the item code; the unit and the
// requested version are the consumer's own mapping decision.
type quotationIdentity struct {
	Item             string
	Unit             string
	RequestedVersion string
}

func matchQuotationIdentity(demand demandIdentity, quotation quotationIdentity) error {
	if quotation.Item != demand.Item {
		return fmt.Errorf("quotation item %q differs from demand %q", quotation.Item, demand.Item)
	}
	if quotation.Unit != demand.Unit {
		return fmt.Errorf("quotation unit %q differs from demand %q", quotation.Unit, demand.Unit)
	}
	if quotation.RequestedVersion != demand.RequestedVersion {
		return fmt.Errorf("quotation requested version %q differs from demand %q",
			quotation.RequestedVersion, demand.RequestedVersion)
	}
	return nil
}

// quotationValidity is the consumer's own quotation-expiry check. TEI's
// mechanism for carrying a quotation's validity is an undecided judgment
// (U15 territory); this reference records the behavior instead of inventing a
// declaration.
func quotationValidity(validUntil string, now time.Time) error {
	deadline, err := time.Parse(time.DateOnly, validUntil)
	if err != nil {
		return fmt.Errorf("the quotation states no readable validity: %w", err)
	}
	if deadline.Before(now) {
		return fmt.Errorf("the quotation expired on %s", validUntil)
	}
	return nil
}

func intOf(value any) *int {
	if number, ok := value.(float64); ok && number == float64(int(number)) {
		converted := int(number)
		return &converted
	}
	return nil
}

// orderStore is the buyer's own in-memory order book behind the commit
// boundary. It is a reference test local, not a TEI component.
type orderStore struct {
	mu      sync.Mutex
	records map[string]effectcommit.Receipt
	version uint64
	value   string
}

type orderTx struct {
	store   *orderStore
	version uint64
	value   string
	records map[string]effectcommit.Receipt
	closed  bool
}

func newOrderStore() *orderStore {
	return &orderStore{records: map[string]effectcommit.Receipt{}}
}

func (s *orderStore) Begin(context.Context) (effectcommit.Transaction, error) {
	s.mu.Lock()
	records := make(map[string]effectcommit.Receipt, len(s.records))
	for key, receipt := range s.records {
		records[key] = receipt
	}
	return &orderTx{store: s, version: s.version, value: s.value, records: records}, nil
}

func (tx *orderTx) CheckAuthority(_ context.Context, _ effectcommit.Scope,
	_ legacyauthorization.AuthorityEpochs) (bool, error) {
	return true, nil
}

func (tx *orderTx) FindReceipt(_ context.Context, operationID string) (effectcommit.Receipt, bool, error) {
	receipt, known := tx.records[operationID]
	return receipt, known, nil
}

func (tx *orderTx) WriteResource(_ context.Context, request effectcommit.Request) (uint64, error) {
	if tx.version != request.ExpectedVersion {
		return 0, effectcommit.ErrResourceConflict
	}
	tx.version++
	tx.value = string(request.Payload)
	return tx.version, nil
}

func (tx *orderTx) SaveReceipt(_ context.Context, receipt effectcommit.Receipt) error {
	tx.records[receipt.OperationID] = receipt
	return nil
}

func (tx *orderTx) Commit(context.Context) error {
	if tx.closed {
		return errors.New("already closed")
	}
	defer func() { tx.closed = true; tx.store.mu.Unlock() }()
	tx.store.version, tx.store.value, tx.store.records = tx.version, tx.value, tx.records
	return nil
}

func (tx *orderTx) Rollback() error {
	if tx.closed {
		return nil
	}
	tx.closed = true
	tx.store.mu.Unlock()
	return nil
}

func orderGrant(request effectcommit.Request) legacyauthorization.AuthorizationGrant {
	epochs := legacyauthorization.AuthorityEpochs{Source: "buyer-authorization", SubjectLink: 1, Membership: 1, Policy: 1}
	return legacyauthorization.AuthorizationGrant{
		SubjectID: request.Scope.Subject,
		Action:    request.Scope.Action,
		Resource:  request.Scope.Resource,
		Epochs:    &epochs,
	}
}

// TestExpiredQuotationIsRefusedByTheConsumer pins the quotation-expiry
// boundary: the supplier states until when its quotation holds, and the
// CONSUMER refuses to order from an expired one. The reference keeps this
// check in the caller's own procedure — TEI's mechanism for carrying a
// quotation's validity is an undecided judgment (U15 territory), and this test
// records the behavior instead of inventing a declaration.
func TestExpiredQuotationIsRefusedByTheConsumer(t *testing.T) {
	expired := httptest.NewServer(NewServer(testToken, Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
	}).WithSupplier(SupplierIdentity{
		Name: "supplier-expired", Revision: "rev-1", QuoteValidUntil: "2026-12-01",
	}).Handler())
	t.Cleanup(expired.Close)

	answer := inquireRaw(t, expired.URL, testToken, "A-100", "EXP-1")
	validUntil, _ := answer["quote_valid_until"].(string)
	if validUntil != "2026-12-01" {
		t.Fatalf("quote_valid_until = %v", answer["quote_valid_until"])
	}
	now := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC)
	if err := quotationValidity(validUntil, now); err == nil {
		t.Fatal("an expired quotation was accepted by the consumer")
	}
	// A live quotation passes the same check — the refusal is about expiry,
	// not about the mechanism.
	live := httptest.NewServer(NewServer(testToken, Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
	}).WithSupplier(SupplierIdentity{
		Name: "supplier-live", Revision: "rev-1", QuoteValidUntil: "2026-12-25",
	}).Handler())
	t.Cleanup(live.Close)
	liveAnswer := inquireRaw(t, live.URL, testToken, "A-100", "EXP-2")
	if err := quotationValidity(liveAnswer["quote_valid_until"].(string), now); err != nil {
		t.Fatalf("a live quotation was refused: %v", err)
	}
}

// TestQuotationIdentityMismatchIsRefused pins the explicit mapping: an answer
// whose item, unit or requested version differs from the demand row is not
// this demand's quotation. The published contract carries only the item code,
// so the unit and the requested version are the consumer's own mapping — and
// the reference refuses a mismatch instead of matching by position.
func TestQuotationIdentityMismatchIsRefused(t *testing.T) {
	matching := httptest.NewServer(NewServer(testToken, Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
	}).WithSupplier(SupplierIdentity{
		Name: "supplier-mismatch", Revision: "rev-9", QuoteValidUntil: "2026-12-25",
	}).Handler())
	t.Cleanup(matching.Close)

	answer := inquireRaw(t, matching.URL, testToken, "A-100", "MIS-1")
	answeredItem, _ := answer["item_code"].(string)
	if answeredItem != "A-100" {
		t.Fatalf("answered item = %q", answeredItem)
	}
	// The buyer's demand row: item A-100, unit piece, requested version v2.
	demand := demandIdentity{Item: "A-100", Unit: "piece", RequestedVersion: "v2"}
	if err := matchQuotationIdentity(demand, quotationIdentity{Item: "A-100", Unit: "piece", RequestedVersion: "v2"}); err != nil {
		t.Fatalf("matching identity was refused: %v", err)
	}
	if err := matchQuotationIdentity(demand, quotationIdentity{Item: "A-100", Unit: "box", RequestedVersion: "v2"}); err == nil {
		t.Fatal("a different unit was accepted as this demand's quotation")
	}
	if err := matchQuotationIdentity(demand, quotationIdentity{Item: "B-200", Unit: "piece", RequestedVersion: "v2"}); err == nil {
		t.Fatal("a different item was accepted as this demand's quotation")
	}
	if err := matchQuotationIdentity(demand, quotationIdentity{Item: "A-100", Unit: "piece", RequestedVersion: "v3"}); err == nil {
		t.Fatal("a different requested version was accepted")
	}
}

// TestCoverageFlowFromQuotationToConfirmedOrder checks the buyer's recorded
// additional request, assuming the observed quotation will cover part of the
// shortage. It does not establish supplier acceptance or physical coverage.
func TestCoverageFlowFromQuotationToConfirmedOrder(t *testing.T) {
	// Expected quantities are fixed independently of the calculation and payload.
	for _, tc := range []struct {
		name                                      string
		receipt, quoted, wantShortage, wantRequest int
	}{
		{"baseline", 2, 2, 4, 2},
		{"smaller quotation", 2, 1, 4, 3},
		{"larger quotation", 2, 3, 4, 1},
		{"smaller receipt", 1, 1, 5, 4},
	} {
		t.Run(tc.name, func(t *testing.T) {
			supplier := httptest.NewServer(NewServer(testToken, Inventory{
				"A-100": {Available: tc.quoted, ShipOn: "2026-12-18"},
			}).WithSupplier(SupplierIdentity{
				Name: "supplier-flow", Revision: "rev-1", QuoteValidUntil: "2026-12-25",
			}).Handler())
			t.Cleanup(supplier.Close)

			answer := inquireRaw(t, supplier.URL, testToken, "A-100", "FLOW-1")
			shortage, err := Shortage(ShortageInput{Demand: intPtr(9), Stock: intPtr(3), Receipt: intPtr(tc.receipt)})
			if err != nil || shortage != tc.wantShortage {
				t.Fatalf("shortage = %d, err = %v, want %d", shortage, err, tc.wantShortage)
			}
			quoted := intOf(answer["available_quantity"])
			if quoted == nil || *quoted != tc.quoted {
				t.Fatalf("supplier answered %v, want %d", answer["available_quantity"], tc.quoted)
			}
			remainder, err := OrderRemainder(&shortage, quoted)
			if err != nil || remainder != tc.wantRequest {
				t.Fatalf("additional request = %d, err = %v, want %d", remainder, err, tc.wantRequest)
			}

			store := newOrderStore()
			runner := effectcommit.Runner{Provider: store}
			request := effectcommit.Request{
				Scope: effectcommit.Scope{
					Application: "buyer_desk",
					Capability:  "purchase.purchase_request.request",
					Subject:     "buyer",
					Action:      "write",
					Resource:    "purchase-request-A-100-v2",
				},
				OperationID:     "order-FLOW-1",
				ExpectedVersion: 0,
				Payload:         []byte(fmt.Sprintf(`{"item_code":"A-100","quantity":%d}`, remainder)),
			}
			// Read the buyer's stored state, not the request or runner result.
			assertRecorded := func(stage string) {
				t.Helper()
				store.mu.Lock()
				defer store.mu.Unlock()
				var got struct {
					ItemCode string `json:"item_code"`
					Quantity int    `json:"quantity"`
				}
				if err := json.Unmarshal([]byte(store.value), &got); err != nil {
					t.Fatalf("%s: decode stored request: %v", stage, err)
				}
				if got.ItemCode != "A-100" || got.Quantity != tc.wantRequest {
					t.Fatalf("%s: stored item/quantity = %q/%d, want A-100/%d", stage, got.ItemCode, got.Quantity, tc.wantRequest)
				}
				if _, ok := store.records["order-FLOW-1"]; !ok || len(store.records) != 1 || store.version != 1 {
					t.Fatalf("%s: stored version = %d, receipt count = %d, expected one receipt and version 1", stage, store.version, len(store.records))
				}
			}
			first, err := runner.Execute(context.Background(), request, orderGrant(request))
			if err != nil || first.Status != effectcommit.StatusCommitted {
				t.Fatalf("order status = %s, err = %v, want committed", first.Status, err)
			}
			assertRecorded("commit")
			replay, err := runner.Execute(context.Background(), request, orderGrant(request))
			if err != nil || replay.Status != effectcommit.StatusReplayed {
				t.Fatalf("replay status = %s, err = %v, want replayed", replay.Status, err)
			}
			assertRecorded("replay")
			changed := request
			changed.Payload = []byte(`{"item_code":"A-100","quantity":5}`)
			conflict, err := runner.Execute(context.Background(), changed, orderGrant(changed))
			if err != nil || conflict.Status != effectcommit.StatusConflict {
				t.Fatalf("changed order status = %s, err = %v, want resource-conflict", conflict.Status, err)
			}
			assertRecorded("conflict")
		})
	}
}
