package remotesupply

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"

	"tei/internal/composition"
	"tei/internal/externalcall"
	"tei/internal/operations"
)

// The inquiry the consumer sends and the answer it observes. The types are the
// CONSUMER's own: they are not the supplier's model and not the published
// document's, because the binding between them is a meaning decision, not a
// wire type.
type supplyInquiry struct {
	InquiryID         string `json:"inquiry_id"`
	ItemCode          string `json:"item_code"`
	RequestedQuantity int    `json:"requested_quantity"`
}

type supplyAnswer struct {
	ItemCode          string `json:"item_code"`
	AvailableQuantity int    `json:"available_quantity"`
	ShipOn            string `json:"ship_on"`
}

// contractShape is a hand-written fingerprint of the typed request/result
// contract both realizations serve. Independent expected: it is written here
// once, and both providers declare exactly this Contract.
var contractShape = func() string {
	canonical := "supply.answer.request/v1 request{inquiry_id:string,item_code:string,requested_quantity:integer}" +
		" result{item_code:string,available_quantity:integer,ship_on:string}"
	sum := sha256.Sum256([]byte(canonical))
	return "sha256:" + hex.EncodeToString(sum[:])
}()

func supplyContract() composition.Contract {
	return composition.Contract{ID: "supply.answer.request", Version: "1", Shape: contractShape}
}

// localRealization computes the answer from its own inventory table — the same
// private knowledge the HTTP server keeps, expressed as an in-process function.
func localRealization(inventory Inventory) func(context.Context, supplyInquiry) (supplyAnswer, error) {
	return func(_ context.Context, inquiry supplyInquiry) (supplyAnswer, error) {
		item, known := inventory[inquiry.ItemCode]
		if !known {
			return supplyAnswer{}, fmt.Errorf("item %s is not in the assortment", inquiry.ItemCode)
		}
		return supplyAnswer{
			ItemCode:          inquiry.ItemCode,
			AvailableQuantity: item.Available,
			ShipOn:            item.ShipOn,
		}, nil
	}
}

// remoteRealization calls the published contract through the merged external
// path: acceptance send, result inquiry, and the answer body the caller reads.
// The result observations carry status and digests; the business body is the
// caller's own reading, because externalcall reports what was observed, not
// what the receiver meant.
func remoteRealization(t *testing.T, baseURL, token string) func(context.Context, supplyInquiry) (supplyAnswer, error) {
	t.Helper()
	document := publishedDisclosurePath(t)
	binding := externalcall.Binding{
		SchemaVersion: externalcall.BindingSchemaVersion,
		BaseURL:       baseURL,
		Credential:    &externalcall.Credential{Scheme: "bearer", Env: callerCredentialEnv},
		TimeoutMS:     5000,
		Idempotency:   &externalcall.Idempotency{Header: "Idempotency-Key"},
		Lookup:        &externalcall.LookupBinding{Method: "GET", Path: "/supply/answers/{idempotencyKey}"},
	}
	if err := binding.Validate(); err != nil {
		t.Fatalf("binding: %v", err)
	}
	var attempt int64
	var mu sync.Mutex
	return func(ctx context.Context, inquiry supplyInquiry) (supplyAnswer, error) {
		mu.Lock()
		attempt++
		key := fmt.Sprintf("COMP-%d", attempt)
		mu.Unlock()

		documentBytes, err := os.ReadFile(document)
		if err != nil {
			return supplyAnswer{}, fmt.Errorf("read the published document: %w", err)
		}
		contract, err := operations.ReadExternalContract(documentBytes)
		if err != nil {
			return supplyAnswer{}, fmt.Errorf("import the published document: %w", err)
		}
		if token == "" {
			return supplyAnswer{}, errors.New("the credential environment is empty")
		}
		plan, err := externalcall.BuildPlan(contract, binding, "POST:/supply/answers",
			[]string{
				"inquiry_id=" + inquiry.InquiryID,
				"item_code=" + inquiry.ItemCode,
				"requested_quantity=" + fmt.Sprintf("%d", inquiry.RequestedQuantity),
			},
			nil, nil, nil, key)
		if err != nil {
			return supplyAnswer{}, fmt.Errorf("plan the inquiry: %w", err)
		}
		result, err := externalcall.Execute(ctx, contract, binding, plan,
			externalcall.ExecuteOptions{Secret: token, Mode: "send"})
		if err != nil {
			return supplyAnswer{}, fmt.Errorf("send the inquiry: %w", err)
		}
		// The acceptance is observed, not the answer.
		if result.Outcome != externalcall.OutcomeAcceptedPending {
			detail := result.TransportError
			if detail == "" && result.Response != nil {
				detail = fmt.Sprintf("status %d", result.Response.Status)
			}
			return supplyAnswer{}, fmt.Errorf("inquiry outcome %s (%s); effect is %s",
				result.Outcome, detail, result.ExternalEffect)
		}
		lookupPlan, err := externalcall.BuildLookupPlan(contract, binding, "POST:/supply/answers", key)
		if err != nil {
			return supplyAnswer{}, fmt.Errorf("plan the inquiry result: %w", err)
		}
		observed, err := externalcall.PerformLookup(ctx, contract, binding, lookupPlan, token, nil)
		if err != nil {
			return supplyAnswer{}, fmt.Errorf("inquire the result: %w", err)
		}
		if observed.Outcome != externalcall.OutcomeLookupObserved || observed.Lookup == nil {
			return supplyAnswer{}, fmt.Errorf("result inquiry outcome %s", observed.Outcome)
		}
		// The answer body is the receiver's business result. Reading it is the
		// caller's own act against the disclosed endpoint; the observation
		// above (status, digest, conformance) is what externalcall reports.
		answerURL, err := url.Parse(strings.ReplaceAll(baseURL, "PLACEHOLDER", "") + strings.ReplaceAll(binding.Lookup.Path, "{idempotencyKey}", key))
		if err != nil {
			return supplyAnswer{}, fmt.Errorf("answer url: %w", err)
		}
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, answerURL.String(), nil)
		if err != nil {
			return supplyAnswer{}, err
		}
		request.Header.Set("Authorization", "Bearer "+token)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			return supplyAnswer{}, fmt.Errorf("read the answer: %w", err)
		}
		defer response.Body.Close()
		if response.StatusCode != http.StatusOK {
			return supplyAnswer{}, fmt.Errorf("answer status %d", response.StatusCode)
		}
		var answer supplyAnswer
		if err := json.NewDecoder(response.Body).Decode(&answer); err != nil {
			return supplyAnswer{}, fmt.Errorf("decode the answer: %w", err)
		}
		return answer, nil
	}
}

// TestTheSameContractIsServedLocallyAndRemotely pins the realization choice:
// one consumer wiring requirement (the Contract), two realizations. The
// business answer is the same; what differs is only what the remote path
// reports about availability, unknown outcomes and latency.
func TestTheSameContractIsServedLocallyAndRemotely(t *testing.T) {
	inventory := Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
		"B-200": {Available: 2, ShipOn: "2026-12-19"},
	}
	// Independent expected, decided here before any call.
	expected := map[string]supplyAnswer{
		"A-100": {ItemCode: "A-100", AvailableQuantity: 5, ShipOn: "2026-12-18"},
		"B-200": {ItemCode: "B-200", AvailableQuantity: 2, ShipOn: "2026-12-19"},
	}

	server := NewServer(testToken, Inventory{
		"A-100": {Available: 5, ShipOn: "2026-12-18"},
		"B-200": {Available: 2, ShipOn: "2026-12-19"},
	})
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	t.Setenv(callerCredentialEnv, testToken)

	registry := composition.NewRegistry()
	if _, err := registry.Apply(0, []composition.Provider{
		{ID: "supply-local", Scope: "remote-supply-demo", Offers: supplyContract()},
		{ID: "supply-remote", Scope: "remote-supply-demo", Offers: supplyContract()},
	}, nil); err != nil {
		t.Fatalf("declare the providers: %v", err)
	}
	// One consumer requirement, no provider pinned: two realizations of one
	// Contract are an ambiguity the registry refuses to decide. The consumer
	// (or its owner) names the realization; that choice is the realization
	// decision, not a meaning change.
	unpinned := registry.InspectWiring(composition.WiringRequirement{
		Contract: supplyContract(),
		Scope:    "remote-supply-demo",
	})
	if unpinned.Verdict != composition.ProposalConflict || unpinned.Reason != composition.ReasonAmbiguousProviders {
		t.Fatalf("unpinned wiring = %+v, want an ambiguity the consumer must decide", unpinned)
	}
	for _, providerID := range []string{"supply-local", "supply-remote"} {
		pinned := registry.InspectWiring(composition.WiringRequirement{
			Contract:   supplyContract(),
			Scope:      "remote-supply-demo",
			ProviderID: providerID,
		})
		if pinned.Verdict != composition.ProposalCandidate ||
			pinned.Reason != composition.ReasonStructurallyEligible ||
			len(pinned.VerificationTargets) != 1 ||
			pinned.VerificationTargets[0].ProviderID != providerID {
			t.Fatalf("pinned wiring for %s = %+v", providerID, pinned)
		}
	}

	guard := func(composition.Binding) error { return nil }
	lifecycle := composition.Lifecycle{
		Prepare: func(context.Context, *composition.Scope) error { return nil },
		Ready:   func(context.Context, composition.Binding) error { return nil },
	}
	newService := func(providerID string, invoke func(context.Context, supplyInquiry) (supplyAnswer, error)) *composition.Service[supplyInquiry, supplyAnswer] {
		t.Helper()
		selected, err := registry.Select(providerID, "remote-supply-demo")
		if err != nil {
			t.Fatalf("select %s: %v", providerID, err)
		}
		binding := composition.Binding{
			ContractID:      supplyContract().ID,
			ContractVersion: supplyContract().Version,
			ProviderID:      providerID,
			ArtifactDigest:  "sha256:" + strings.Repeat("a", 64),
			Generation:      1,
		}
		service, err := composition.NewService(context.Background(), registry, selected, binding,
			guard, invoke, lifecycle)
		if err != nil {
			t.Fatalf("start %s: %v", providerID, err)
		}
		return service
	}

	local := newService("supply-local", localRealization(inventory))
	remote := newService("supply-remote", remoteRealization(t, httpServer.URL, testToken))

	for item, want := range expected {
		inquiry := supplyInquiry{InquiryID: "Q-" + item, ItemCode: item, RequestedQuantity: 3}
		localAnswer, localBinding, err := local.Invoke(context.Background(), inquiry)
		if err != nil {
			t.Fatalf("local %s: %v", item, err)
		}
		if localAnswer != want {
			t.Fatalf("local answer = %+v, want %+v", localAnswer, want)
		}
		if localBinding.ProviderID != "supply-local" {
			t.Fatalf("local binding = %+v", localBinding)
		}
		remoteAnswer, remoteBinding, err := remote.Invoke(context.Background(), inquiry)
		if err != nil {
			t.Fatalf("remote %s: %v", item, err)
		}
		if remoteAnswer != want {
			t.Fatalf("remote answer = %+v, want the same business answer as local", remoteAnswer)
		}
		if remoteBinding.ProviderID != "supply-remote" {
			t.Fatalf("remote binding = %+v", remoteBinding)
		}
	}
}

// TestRemoteFailureIsVisibleToTheConsumer pins the boundary the realization
// difference makes: the remote path can report acceptance failure and result
// unknown, and the composition layer returns the error instead of retrying or
// falling back to the local provider.
func TestRemoteFailureIsVisibleToTheConsumer(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusInternalServerError)
		fmt.Fprint(w, `{"code":"failed","message":"transient"}`)
	}))
	t.Cleanup(dead.Close)

	registry := composition.NewRegistry()
	if _, err := registry.Apply(0, []composition.Provider{
		{ID: "supply-local", Scope: "remote-supply-demo", Offers: supplyContract()},
		{ID: "supply-remote", Scope: "remote-supply-demo", Offers: supplyContract()},
	}, nil); err != nil {
		t.Fatalf("declare the providers: %v", err)
	}
	lifecycle := composition.Lifecycle{
		Prepare: func(context.Context, *composition.Scope) error { return nil },
		Ready:   func(context.Context, composition.Binding) error { return nil },
	}
	binding := composition.Binding{
		ContractID:      supplyContract().ID,
		ContractVersion: supplyContract().Version,
		ProviderID:      "supply-remote",
		ArtifactDigest:  "sha256:" + strings.Repeat("a", 64),
		Generation:      1,
	}
	t.Setenv(callerCredentialEnv, testToken)
	// A dead endpoint yields a transport error: the outcome of the send is
	// unknown, and the answer is not invented.
	remote := newFailingRemote(t, dead.URL, testToken, binding, lifecycle, registry)
	inquiry := supplyInquiry{InquiryID: "Q-DEAD", ItemCode: "A-100", RequestedQuantity: 3}
	if _, _, err := remote.Invoke(context.Background(), inquiry); err == nil {
		t.Fatal("a failed remote realization answered the consumer")
	}
}

// newFailingRemote starts a remote realization against an endpoint that never
// accepts the inquiry, so the consumer observes the unknown outcome.
func newFailingRemote(t *testing.T, baseURL, token string, binding composition.Binding,
	lifecycle composition.Lifecycle, registry *composition.Registry) *composition.Service[supplyInquiry, supplyAnswer] {
	t.Helper()
	selected, err := registry.Select("supply-remote", "remote-supply-demo")
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	remote, err := composition.NewService(context.Background(), registry, selected,
		binding, func(composition.Binding) error { return nil },
		remoteRealization(t, baseURL, token), lifecycle)
	if err != nil {
		t.Fatalf("start remote: %v", err)
	}
	return remote
}
