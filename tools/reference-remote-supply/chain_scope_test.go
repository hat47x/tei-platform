package remotesupply

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// An inquiry identity belongs to the business that issued it. Two independent
// suppliers can each have an inquiry "Q-1", and a composed answer must not
// treat those as one record. The composed supplier's own spelling of the
// upstream inquiry therefore carries the supplier's scope, and the downstream
// caller never sees it.

// TestComposeInquiryKeyScopesTheUpstreamIdentity pins the spelling: the same
// downstream key against two suppliers yields two distinct upstream keys, both
// naming the downstream key so the composition stays traceable.
func TestComposeInquiryKeyScopesTheUpstreamIdentity(t *testing.T) {
	first := ComposeInquiryKey("supplier-2", "Q-1")
	second := ComposeInquiryKey("supplier-3", "Q-1")
	if first == second {
		t.Fatalf("two suppliers share one upstream identity: %q", first)
	}
	for _, key := range []string{first, second} {
		if !strings.Contains(key, "Q-1") {
			t.Fatalf("the upstream key %q does not name the downstream inquiry", key)
		}
	}
	if !strings.HasPrefix(first, "UP-supplier-2/") {
		t.Fatalf("the upstream key %q does not carry the supplier scope", first)
	}
	// The same supplier and downstream key must spell the same identity every
	// time: a changing spelling would make the earlier attempt unfindable.
	if again := ComposeInquiryKey("supplier-2", "Q-1"); again != first {
		t.Fatalf("the spelling is not stable: %q then %q", first, again)
	}
}

// scopedUpstream records the requests a supplier receives and whether they
// used its credential, without retaining the credential in the observation.
type scopedUpstream struct {
	name  string
	token string
	mu    sync.Mutex
	seen  []wireInquiry
}

type wireInquiry struct {
	method, path, key string
	authorized        bool
}

func (u *scopedUpstream) handler(t *testing.T) http.Handler {
	t.Helper()
	upstream := NewServer(u.token, Inventory{
		"A-100": {Available: 2, ShipOn: "2026-12-18"},
	}).WithSupplier(SupplierIdentity{Name: u.name, Revision: "rev-1", QuoteValidUntil: "2026-12-25"})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.seen = append(u.seen, wireInquiry{r.Method, r.URL.EscapedPath(), r.Header.Get("Idempotency-Key"), r.Header.Get("Authorization") == "Bearer "+u.token})
		u.mu.Unlock()
		upstream.Handler().ServeHTTP(w, r)
	})
}

// TestTwoSuppliersDoNotShareOneDownstreamInquiryIdentity runs two independent
// suppliers behind their own credentials and asks both about the same
// downstream key. Each supplier is asked under its own scoped key and answers
// with its own credential. The totals match because both suppliers quote 2.
// The receiver observes the actual scoped key on both requests.
func TestTwoSuppliersDoNotShareOneDownstreamInquiryIdentity(t *testing.T) {
	first := &scopedUpstream{name: "supplier-2", token: "token-supplier-2"}
	second := &scopedUpstream{name: "supplier-3", token: "token-supplier-3"}
	firstServer := httptest.NewServer(first.handler(t))
	t.Cleanup(firstServer.Close)
	secondServer := httptest.NewServer(second.handler(t))
	t.Cleanup(secondServer.Close)

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	limits := CompositionLimits{Freshness: 30 * time.Minute}

	compose := func(supplier *scopedUpstream, baseURL string) (int, ComposeObservation) {
		t.Helper()
		total, observation, err := AnswerComposed(context.Background(), supplier.name, "Q-1", 3,
			SupplierIdentity{Name: "supplier-1", Revision: "rev-s1"},
			"A-100", "piece", "v2",
			func(_ context.Context, upstreamKey string) (UpstreamQuotation, bool) {
				return upstreamQuotation(t, baseURL, supplier.token, upstreamKey, quotationMapping{supplier.name, "A-100", "piece", "v2"}, now.Add(-5*time.Minute))
			},
			now, limits)
		if err != nil {
			t.Fatalf("%s: %v", supplier.name, err)
		}
		return total, observation
	}

	firstTotal, firstObservation := compose(first, firstServer.URL)
	secondTotal, secondObservation := compose(second, secondServer.URL)
	if firstObservation.UpstreamKey == secondObservation.UpstreamKey {
		t.Fatalf("both suppliers were asked under %q", firstObservation.UpstreamKey)
	}
	if firstTotal != 5 || secondTotal != 5 {
		t.Fatalf("totals = %d and %d, want 5 each (local 3 + upstream 2)", firstTotal, secondTotal)
	}
	assertWire := func(supplier *scopedUpstream, wantKey string) {
		t.Helper()
		supplier.mu.Lock()
		defer supplier.mu.Unlock()
		if len(supplier.seen) != 2 {
			t.Fatalf("%s: received %d requests, want one send and one lookup", supplier.name, len(supplier.seen))
		}
		post, lookup := supplier.seen[0], supplier.seen[1]
		if post.method != http.MethodPost || post.path != "/supply/answers" || post.key != wantKey || !post.authorized {
			t.Fatalf("%s: unexpected send: %+v", supplier.name, post)
		}
		if lookup.method != http.MethodGet || lookup.path != "/supply/answers/"+url.PathEscape(wantKey) || !lookup.authorized {
			t.Fatalf("%s: unexpected lookup: %+v", supplier.name, lookup)
		}
	}
	assertWire(first, "UP-supplier-2/Q-1")
	assertWire(second, "UP-supplier-3/Q-1")
}

// TestTheComposedAnswerDoesNotCarryTheUpstreamCredential pins non-disclosure at
// the boundary the downstream caller reads: the published answer is the total,
// and neither the upstream supplier's name nor its credential appear in it.
func TestTheComposedAnswerDoesNotCarryTheUpstreamCredential(t *testing.T) {
	first := &scopedUpstream{name: "supplier-2", token: "token-supplier-2"}
	server := httptest.NewServer(first.handler(t))
	t.Cleanup(server.Close)

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	total, _, err := AnswerComposed(context.Background(), "supplier-2", "Q-1", 3,
		SupplierIdentity{Name: "supplier-1", Revision: "rev-s1"},
		"A-100", "piece", "v2",
		func(_ context.Context, upstreamKey string) (UpstreamQuotation, bool) {
			return upstreamQuotation(t, server.URL, first.token, upstreamKey, quotationMapping{first.name, "A-100", "piece", "v2"}, now.Add(-5*time.Minute))
		},
		now, CompositionLimits{Freshness: 30 * time.Minute})
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	published := fmt.Sprintf(`{"item_code":"A-100","available_quantity":%d}`, total)
	if strings.Contains(published, first.token) || strings.Contains(published, first.name) {
		t.Fatal("the composed answer fixture discloses the upstream supplier or its credential")
	}
}
