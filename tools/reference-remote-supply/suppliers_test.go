package remotesupply

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"tei/internal/composition"
)

// Two suppliers answer the SAME published contract with their own private
// inventories. The consumer's business description does not change; which
// supplier answers is a realization decision, and a failed supplier is not
// silently replaced by the other one.

type supplierFixture struct {
	name      string
	token     string
	inventory Inventory
	identity  SupplierIdentity
}

func startSupplier(t *testing.T, fixture supplierFixture) (*Server, *httptest.Server) {
	t.Helper()
	server := NewServer(fixture.token, fixture.inventory).WithSupplier(fixture.identity)
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	return server, httpServer
}

var supplierA = supplierFixture{
	name:  "supplier-A",
	token: "token-supplier-a",
	inventory: Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
		"B-200": {Available: 2, ShipOn: "2026-12-19"},
	},
	identity: SupplierIdentity{Name: "supplier-A", Revision: "rev-7", QuoteValidUntil: "2026-12-20"},
}

var supplierB = supplierFixture{
	name:  "supplier-B",
	token: "token-supplier-b",
	inventory: Inventory{
		// Independent expected: supplier-B quotes a DIFFERENT availability for
		// the same item. The consumer must observe whose quotation it holds.
		"A-100": {Available: 3, ShipOn: "2026-12-22"},
	},
	identity: SupplierIdentity{Name: "supplier-B", Revision: "rev-2", QuoteValidUntil: "2026-12-19"},
}

func observeAnswer(t *testing.T, httpServer *httptest.Server, token, key string) map[string]any {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, httpServer.URL+"/supply/answers",
		strings.NewReader(`{"inquiry_id":"`+key+`","item_code":"A-100","requested_quantity":3}`))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Idempotency-Key", key)
	request.Header.Set("Authorization", "Bearer "+token)
	response, err := httpServer.Client().Do(request)
	if err != nil {
		t.Fatalf("POST: %v", err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("accept status = %d", response.StatusCode)
	}
	lookup, err := authenticatedGet(httpServer, token, "/supply/answers/"+key)
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	defer lookup.Body.Close()
	if lookup.StatusCode != http.StatusOK {
		t.Fatalf("lookup status = %d", lookup.StatusCode)
	}
	var answer map[string]any
	if err := json.NewDecoder(lookup.Body).Decode(&answer); err != nil {
		t.Fatalf("decode answer: %v", err)
	}
	return answer
}

// TestSuppliersAnswerTheSameContractDifferently pins whose quotation the
// consumer holds: the published contract is one, the answers are the
// suppliers' own.
func TestSuppliersAnswerTheSameContractDifferently(t *testing.T) {
	_, serverAHTTP := startSupplier(t, supplierA)
	_, serverBHTTP := startSupplier(t, supplierB)

	answerA := observeAnswer(t, serverAHTTP, supplierA.token, "COMP-A")
	if answerA["available_quantity"] != float64(5) || answerA["ship_on"] != "2026-12-18" ||
		answerA["supplier_name"] != "supplier-A" || answerA["quote_revision"] != "rev-7" ||
		answerA["quote_valid_until"] != "2026-12-20" {
		t.Fatalf("supplier-A answer = %v", answerA)
	}
	answerB := observeAnswer(t, serverBHTTP, supplierB.token, "COMP-B")
	if answerB["available_quantity"] != float64(3) || answerB["ship_on"] != "2026-12-22" ||
		answerB["supplier_name"] != "supplier-B" || answerB["quote_valid_until"] != "2026-12-19" {
		t.Fatalf("supplier-B answer = %v", answerB)
	}
}

// TestCompositionPicksOneSupplierAndKeepsIt pins the realization decision:
// two providers offer one Contract; an unpinned requirement is an ambiguity
// the consumer must decide, and the pinned decision keeps answering with the
// chosen supplier.
func TestCompositionPicksOneSupplierAndKeepsIt(t *testing.T) {
	_, serverAHTTP := startSupplier(t, supplierA)
	registry := composition.NewRegistry()
	if _, err := registry.Apply(0, []composition.Provider{
		{ID: "supply-A", Scope: "supply-coverage-demo", Offers: supplyContract()},
		{ID: "supply-B", Scope: "supply-coverage-demo", Offers: supplyContract()},
	}, nil); err != nil {
		t.Fatalf("declare the suppliers: %v", err)
	}
	unpinned := registry.InspectWiring(composition.WiringRequirement{
		Contract: supplyContract(), Scope: "supply-coverage-demo",
	})
	if unpinned.Verdict != composition.ProposalConflict || unpinned.Reason != composition.ReasonAmbiguousProviders {
		t.Fatalf("unpinned = %+v, want an ambiguity the consumer decides", unpinned)
	}
	for _, providerID := range []string{"supply-A", "supply-B"} {
		pinned := registry.InspectWiring(composition.WiringRequirement{
			Contract: supplyContract(), Scope: "supply-coverage-demo", ProviderID: providerID,
		})
		if pinned.Verdict != composition.ProposalCandidate || len(pinned.VerificationTargets) != 1 {
			t.Fatalf("pinned %s = %+v", providerID, pinned)
		}
	}
	// The pinned decision keeps answering: supplier-A's adapter answers with
	// supplier-A's quotation, not a mixture.
	inquiry := supplyInquiry{InquiryID: "Q-PIN", ItemCode: "A-100", RequestedQuantity: 3}
	remoteA := remoteRealization(t, serverAHTTP.URL, supplierA.token)
	answerA, err := remoteA(context.Background(), inquiry)
	if err != nil {
		t.Fatalf("supplier-A: %v", err)
	}
	if answerA.AvailableQuantity != 5 || answerA.ShipOn != "2026-12-18" {
		t.Fatalf("supplier-A answer = %+v", answerA)
	}
}

// TestAFailedSupplierIsNotSilentlyReplaced pins the failover boundary:
// supplier-A failing does NOT route the inquiry to supplier-B. The consumer
// observes A's failure and decides; the reference adapter does not choose.
func TestAFailedSupplierIsNotSilentlyReplaced(t *testing.T) {
	failing := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"code":"failed","message":"transient"}`)
	}))
	t.Cleanup(failing.Close)
	bServer := NewServer(supplierB.token, supplierB.inventory).WithSupplier(supplierB.identity)
	countingB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		countingBHits.Add(1)
		bServer.Handler().ServeHTTP(w, r)
	}))
	t.Cleanup(countingB.Close)

	remoteA := remoteRealization(t, failing.URL, supplierA.token)
	_, err := remoteA(context.Background(), supplyInquiry{
		InquiryID: "Q-FAILOVER", ItemCode: "A-100", RequestedQuantity: 3,
	})
	if err == nil {
		t.Fatal("supplier-A's failure reached the consumer as an answer")
	}
	if hits := countingBHits.Load(); hits != 0 {
		t.Fatalf("supplier-B was contacted %d times after supplier-A failed; "+
			"switching suppliers is the consumer's decision, not the adapter's", hits)
	}
	// The consumer MAY decide to ask supplier-B explicitly — as its own choice.
	remoteB := remoteRealization(t, countingB.URL, supplierB.token)
	answer, err := remoteB(context.Background(), supplyInquiry{
		InquiryID: "Q-FAILOVER-B", ItemCode: "A-100", RequestedQuantity: 3,
	})
	if err != nil {
		t.Fatalf("supplier-B: %v", err)
	}
	if answer.AvailableQuantity != 3 {
		t.Fatalf("supplier-B answer = %+v", answer)
	}
}

var countingBHits atomic.Int32
