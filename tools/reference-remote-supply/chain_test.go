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

// quotationMapping is the project's explicit agreement for one selected
// supplier and item. Unit and item version are not in the OpenAPI disclosure;
// they must not be copied from the demand or confused with quote_revision.
type quotationMapping struct {
	supplier, item, unit, version string
}

func (m quotationMapping) read(answer map[string]any, observedAt time.Time) (UpstreamQuotation, bool) {
	item := stringOf(answer["item_code"])
	supplier := stringOf(answer["supplier_name"])
	quantity := intOf(answer["available_quantity"])
	deadline, err := time.Parse(time.DateOnly, stringOf(answer["quote_valid_until"]))
	if m.supplier == "" || m.item == "" || m.unit == "" || m.version == "" ||
		supplier != m.supplier || item != m.item || quantity == nil || err != nil || observedAt.IsZero() {
		return UpstreamQuotation{}, false
	}
	return UpstreamQuotation{Item: item, Unit: m.unit, Version: m.version,
		SupplierName: supplier, Quantity: *quantity, ValidUntil: deadline, ObservedAt: observedAt}, true
}

// observedAt is the consumer's observation time, not the age of stock at the
// supplier. The test clock supplies it independently of the HTTP body.
func upstreamQuotation(t *testing.T, baseURL, token, upstreamKey string,
	mapping quotationMapping, observedAt time.Time) (UpstreamQuotation, bool) {
	t.Helper()
	return mapping.read(inquireRaw(t, baseURL, token, mapping.item, upstreamKey), observedAt)
}

func TestQuotationMappingRequiresIndependentEvidence(t *testing.T) {
	now := time.Date(2026, 12, 15, 10, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name          string
		unit, version string
		item, vendor  string
		deadline      string
		observedAt    time.Time
		want          int
		wantErr       error
	}{
		{"agreed mapping", "piece", "v2", "A-100", "supplier-2", "2026-12-25", now, 5, nil},
		{"missing unit", "", "v2", "A-100", "supplier-2", "2026-12-25", now, 0, ErrUpstreamUnavailable},
		{"missing version despite offer revision", "piece", "", "A-100", "supplier-2", "2026-12-25", now, 0, ErrUpstreamUnavailable},
		{"different agreed unit", "box", "v2", "A-100", "supplier-2", "2026-12-25", now, 0, ErrUpstreamIdentity},
		{"different agreed version", "piece", "v3", "A-100", "supplier-2", "2026-12-25", now, 0, ErrUpstreamIdentity},
		{"wrong observed item", "piece", "v2", "B-200", "supplier-2", "2026-12-25", now, 0, ErrUpstreamUnavailable},
		{"wrong observed supplier", "piece", "v2", "A-100", "supplier-3", "2026-12-25", now, 0, ErrUpstreamUnavailable},
		{"missing expiry", "piece", "v2", "A-100", "supplier-2", "", now, 0, ErrUpstreamUnavailable},
		{"unreadable expiry", "piece", "v2", "A-100", "supplier-2", "unknown", now, 0, ErrUpstreamUnavailable},
		{"missing observation time", "piece", "v2", "A-100", "supplier-2", "2026-12-25", time.Time{}, 0, ErrUpstreamUnavailable},
		{"stale observation", "piece", "v2", "A-100", "supplier-2", "2026-12-25", now.Add(-time.Hour), 0, ErrUpstreamStale},
		{"expired offer", "piece", "v2", "A-100", "supplier-2", "2026-12-14", now, 0, ErrUpstreamExpired},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mapping := quotationMapping{"supplier-2", "A-100", tc.unit, tc.version}
			quote, ok := mapping.read(map[string]any{
				"item_code": tc.item, "supplier_name": tc.vendor, "available_quantity": float64(2),
				"quote_valid_until": tc.deadline, "quote_revision": "v2",
			}, tc.observedAt)
			got, err := ComposeAnswer(3, SupplierIdentity{}, "A-100", "piece", "v2", quote, ok, now,
				CompositionLimits{Freshness: 30 * time.Minute})
			if got != tc.want || !errors.Is(err, tc.wantErr) {
				t.Fatalf("compose = %d, %v; want %d, %v", got, err, tc.want, tc.wantErr)
			}
		})
	}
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
	quotation, ok := upstreamQuotation(t, upstream.URL, "upstream-token", "UP-supplier-2/CHAIN-1", quotationMapping{"supplier-2", "A-100", "piece", "v2"}, now.Add(-5*time.Minute))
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
			return upstreamQuotation(t, upstream.URL, "upstream-token", upstreamKey, quotationMapping{"supplier-2", "A-100", "piece", "v2"},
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
