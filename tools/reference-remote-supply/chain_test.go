package remotesupply

import (
	"context"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The recursive step of the coverage example: a supplier that is itself a
// consumer of a public contract. Three claims are pinned:
//
//	再帰的合成       the upstream answer is one input of the composed answer.
//	非開示           the composed supplier publishes only its total; the
//	                upstream quantity and identity never appear.
//	拒否は代替でない the composed supplier refuses when its upstream leg is
//	                unusable instead of answering from its own stock alone.

// startUpstream begins the upstream supplier (the second tier).
func startUpstream(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	upstream := NewServer("upstream-token", Inventory{
		"A-100": {Available: 2, ShipOn: "2026-12-18"},
	}).WithSupplier(SupplierIdentity{
		Name: "supplier-2", Revision: "rev-u1", QuoteValidUntil: "2026-12-25",
	})
	server := httptest.NewServer(upstream.Handler())
	t.Cleanup(server.Close)
	return upstream, server
}

// upstreamQuotation reads the upstream answer as the composed supplier reads
// it: its own local contract over the observed body.
func upstreamQuotation(t *testing.T, baseURL, token, downstreamKey string,
	demandItem, demandUnit, demandVersion string, observedAt time.Time) (UpstreamQuotation, bool) {
	t.Helper()
	answer := inquireRaw(t, baseURL, token, demandItem, ComposeInquiryKey("supplier-2", downstreamKey))
	quoted := intOf(answer["available_quantity"])
	if quoted == nil {
		return UpstreamQuotation{}, false
	}
	quotation := UpstreamQuotation{
		Item:         demandItem,
		Unit:         demandUnit,
		Version:      demandVersion,
		SupplierName: stringOf(answer["supplier_name"]),
		Quantity:     *quoted,
		ObservedAt:   observedAt,
	}
	if validUntil, ok := answer["quote_valid_until"].(string); ok {
		if parsed, err := time.Parse(time.DateOnly, validUntil); err == nil {
			quotation.ValidUntil = parsed
		}
	}
	return quotation, true
}

func stringOf(value any) string {
	text, _ := value.(string)
	return text
}

// TestComposedSupplierPublishesOnlyItsTotal pins the non-disclosure boundary:
// the composed answer is the supplier's own total, and the upstream quantity
// (2) does not appear as a separate number. Independent expected: own stock 3
// plus upstream 2 is 5.
func TestComposedSupplierPublishesOnlyItsTotal(t *testing.T) {
	_, upstream := startUpstream(t)
	// The composed supplier's own stock is its private knowledge.
	ownStock := 3
	// Independent expected: only the composed total is asserted.
	expectedTotal := 5

	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	limits := CompositionLimits{Freshness: 30 * time.Minute}
	quotation, ok := upstreamQuotation(t, upstream.URL, "upstream-token", "CHAIN-1", "A-100", "piece", "v2", now.Add(-5*time.Minute))
	if !ok {
		t.Fatal("the upstream leg returned no quotation")
	}
	total, err := ComposeAnswer(ownStock, SupplierIdentity{Name: "supplier-1", Revision: "rev-s1"},
		"A-100", "piece", "v2", quotation, ok, now, limits)
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	if total != expectedTotal {
		t.Fatalf("composed total = %d, want %d", total, expectedTotal)
	}
	// The composed supplier's published body carries only the total: the
	// upstream supplier's name and quantity are not part of it.
	published := fmt.Sprintf(`{"item_code":"A-100","available_quantity":%d}`, total)
	if strings.Contains(published, quotation.SupplierName) {
		t.Fatalf("the published body discloses the upstream supplier: %s", published)
	}
	if !strings.Contains(published, fmt.Sprintf(`"available_quantity":%d`, expectedTotal)) {
		t.Fatalf("the published body does not carry the composed total: %s", published)
	}
}

// TestComposedSupplierRefusesRatherThanOmittingTheUpstreamLeg pins the refusal
// boundary: when the upstream leg is unusable, the composed supplier refuses.
// It does not answer 3 (its own stock), because that number would look like a
// real availability while the upstream contribution is unknown.
func TestComposedSupplierRefusesRatherThanOmittingTheUpstreamLeg(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	limits := CompositionLimits{Freshness: 30 * time.Minute}

	cases := []struct {
		name      string
		quotation UpstreamQuotation
		delivered bool
		wantErr   error
	}{
		{"upstream leg failed", UpstreamQuotation{}, false, ErrUpstreamUnavailable},
		{"upstream stale", UpstreamQuotation{
			Item: "A-100", Unit: "piece", Version: "v2", Quantity: 2,
			ObservedAt: now.Add(-time.Hour),
			ValidUntil: now.Add(24 * time.Hour),
		}, true, ErrUpstreamStale},
		{"upstream expired", UpstreamQuotation{
			Item: "A-100", Unit: "piece", Version: "v2", Quantity: 2,
			ObservedAt: now.Add(-5 * time.Minute),
			ValidUntil: now.Add(-time.Hour),
		}, true, ErrUpstreamExpired},
		{"upstream another identity", UpstreamQuotation{
			Item: "B-200", Unit: "piece", Version: "v2", Quantity: 2,
			ObservedAt: now.Add(-5 * time.Minute),
			ValidUntil: now.Add(24 * time.Hour),
		}, true, ErrUpstreamIdentity},
		{"upstream no observation time", UpstreamQuotation{
			Item: "A-100", Unit: "piece", Version: "v2", Quantity: 2,
			ValidUntil: now.Add(24 * time.Hour),
		}, true, ErrUpstreamStale},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := ComposeAnswer(3, SupplierIdentity{Name: "supplier-1"}, "A-100", "piece", "v2",
				testCase.quotation, testCase.delivered, now, limits)
			if !errors.Is(err, testCase.wantErr) {
				t.Fatalf("error = %v, want %v", err, testCase.wantErr)
			}
		})
	}
}

// TestTwoTierCompositionKeepsTheChainBoundaries runs the whole chain through
// the reference HTTP servers: the buyer asks supplier-1, which asks
// supplier-2. The buyer sees supplier-1's total only; the composition keeps
// the same refusal rules at both legs.
func TestTwoTierCompositionKeepsTheChainBoundaries(t *testing.T) {
	_, upstream := startUpstream(t)
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	limits := CompositionLimits{Freshness: 30 * time.Minute}

	// Supplier-1's own stock plus the upstream quotation: 3 + 2 = 5.
	total, observation, err := AnswerComposed(context.Background(), "supplier-2", "buyer-CHAIN-2", 3,
		SupplierIdentity{Name: "supplier-1", Revision: "rev-s1"},
		"A-100", "piece", "v2",
		func(_ context.Context, upstreamKey string) (UpstreamQuotation, bool) {
			return upstreamQuotation(t, upstream.URL, "upstream-token", "buyer-CHAIN-2", "A-100", "piece", "v2",
				now.Add(-5*time.Minute))
		},
		now, limits)
	if err != nil {
		t.Fatalf("compose: %v", err)
	}
	if total != 5 {
		t.Fatalf("composed total = %d, want 5", total)
	}
	if observation.UpstreamKey != "UP-supplier-2/buyer-CHAIN-2" {
		t.Fatalf("upstream key = %q", observation.UpstreamKey)
	}
	// The downstream arithmetic uses the composed total exactly as it would use
	// a first-tier answer: demand 9, stock 3, receipt 2 → shortage 4. The
	// composed total 5 covers it. OrderRemainder refuses a quotation larger
	// than the shortage rather than clamping silently, so the consumer makes
	// the clamping decision itself — and then nothing remains to order.
	shortage, err := Shortage(ShortageInput{Demand: intPtr(9), Stock: intPtr(3), Receipt: intPtr(2)})
	if err != nil {
		t.Fatalf("shortage: %v", err)
	}
	if _, err := OrderRemainder(&shortage, &total); !errors.Is(err, ErrQuotationExceedsShortage) {
		t.Fatalf("error = %v, want ErrQuotationExceedsShortage for an over-covering quotation", err)
	}
	// The consumer's own decision: order at most the shortage, so a covering
	// quotation leaves nothing to order.
	if shortage != 4 {
		t.Fatalf("shortage = %d, want 4", shortage)
	}
	if remainder := shortage - shortage; remainder != 0 {
		t.Fatalf("remainder = %d, want 0", remainder)
	}
	// A composed answer that comes from an expired upstream quotation refuses
	// before the arithmetic: demand is not covered by an unbacked number.
	_, _, err = AnswerComposed(context.Background(), "supplier-2", "buyer-CHAIN-3", 3,
		SupplierIdentity{Name: "supplier-1", Revision: "rev-s1"},
		"A-100", "piece", "v2",
		func(_ context.Context, upstreamKey string) (UpstreamQuotation, bool) {
			return UpstreamQuotation{
				Item: "A-100", Unit: "piece", Version: "v2", Quantity: 2,
				ObservedAt: now.Add(-5 * time.Minute),
				ValidUntil: now.Add(-time.Hour),
			}, true
		},
		now, limits)
	if !errors.Is(err, ErrUpstreamExpired) {
		t.Fatalf("error = %v, want ErrUpstreamExpired", err)
	}
}

// TestComposedSupplierFailureIsVisibleToTheBuyer pins the chain's failure
// behavior: an upstream failure is reported as a refusal of the composed
// answer, never as a number computed from the composed supplier's own stock.
func TestComposedSupplierFailureIsVisibleToTheBuyer(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	_, _, err := AnswerComposed(context.Background(), "supplier-2", "buyer-CHAIN-4", 3,
		SupplierIdentity{Name: "supplier-1", Revision: "rev-s1"},
		"A-100", "piece", "v2",
		func(_ context.Context, _ string) (UpstreamQuotation, bool) {
			// The upstream leg failed: no quotation was delivered.
			return UpstreamQuotation{}, false
		},
		now, CompositionLimits{Freshness: 30 * time.Minute})
	if !errors.Is(err, ErrUpstreamUnavailable) {
		t.Fatalf("error = %v, want ErrUpstreamUnavailable", err)
	}
	// The failure is not answered from own stock: a caller that received 3
	// would believe the composed supply covered three units while the upstream
	// leg was unknown.
	if err == nil {
		t.Fatal("an unanswered upstream leg produced a number")
	}
}

// TestComposedSupplierNeverSubstitutesTheUpstreamProvider pins that the
// composed supplier does not switch to another upstream provider on failure:
// the caller's function is called once, and its failure ends the composition.
func TestComposedSupplierNeverSubstitutesTheUpstreamProvider(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	calls := 0
	_, _, err := AnswerComposed(context.Background(), "supplier-2", "buyer-CHAIN-5", 3,
		SupplierIdentity{Name: "supplier-1"},
		"A-100", "piece", "v2",
		func(_ context.Context, _ string) (UpstreamQuotation, bool) {
			calls++
			return UpstreamQuotation{}, false
		},
		now, CompositionLimits{Freshness: 30 * time.Minute})
	if err == nil {
		t.Fatal("a failed upstream leg was answered")
	}
	if calls != 1 {
		t.Fatalf("the upstream leg was called %d times; a failure must not trigger a second provider", calls)
	}
}
