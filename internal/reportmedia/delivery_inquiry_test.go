package reportmedia_test

import (
	"errors"
	"testing"

	"tei/internal/reportmedia"
)

// inquiryFixture builds the records one report's deliveries leave: one
// issuance and three deliveries, one confirmed, one attempted, one unknown.
func inquiryFixture(t *testing.T) (reportmedia.IssuanceChain, reportmedia.DeliveryChain, string) {
	t.Helper()
	issuance, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "pdf",
		[]byte("issued bytes"), "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	var issuances reportmedia.IssuanceChain
	if err := issuances.Append(issuance); err != nil {
		t.Fatal(err)
	}
	var chain reportmedia.DeliveryChain
	confirmed, err := reportmedia.NewDelivery(
		reportmedia.DeliveryConfirmed, issuance, "billing@example.test",
		"2026-12-06T10:00:00Z", "2026-12-06T11:00:00Z", issuance.ContentDigest)
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(confirmed); err != nil {
		t.Fatal(err)
	}
	attempted, err := reportmedia.NewDelivery(
		reportmedia.DeliveryAttempted, issuance, "archive@example.test",
		"2026-12-06T12:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(attempted); err != nil {
		t.Fatal(err)
	}
	unknown, err := reportmedia.NewDelivery(
		reportmedia.DeliveryUnknown, issuance, "print@example.test",
		"2026-12-06T13:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(unknown); err != nil {
		t.Fatal(err)
	}
	return issuances, chain, issuance.ID
}

// The inquiry says what is known about an unconfirmed delivery: the same
// issuance was confirmed elsewhere, so the next step is to ask, not to
// re-deliver.
func TestInquireDeliverySaysWhatIsKnown(t *testing.T) {
	issuances, chain, id := inquiryFixture(t)
	inquiry, err := reportmedia.InquireDelivery(chain, id, chain.Unknown()[0].ID, issuances)
	if err != nil {
		t.Fatal(err)
	}
	if inquiry.Outcome != "confirmed" {
		t.Fatalf("outcome = %q", inquiry.Outcome)
	}
	if inquiry.ConfirmedElsewhere != 1 {
		t.Fatalf("confirmedElsewhere = %d, want 1", inquiry.ConfirmedElsewhere)
	}
	if inquiry.Next != "ask the recipient what they received" {
		t.Fatalf("next = %q", inquiry.Next)
	}
}

// An inquiry about bytes nobody issued is refused: it would invent a handover.
func TestInquireDeliveryRefusesAnUnrecordedIssuance(t *testing.T) {
	issuances, chain, _ := inquiryFixture(t)
	_, err := reportmedia.InquireDelivery(chain, "no-such-issuance", "no-such-delivery", issuances)
	if !errors.Is(err, reportmedia.ErrInvalidDelivery) {
		t.Fatalf("err = %v, want ErrInvalidDelivery", err)
	}
}

// An inquiry about a delivery nobody recorded is refused for the same reason.
func TestInquireDeliveryRefusesAnUnrecordedDelivery(t *testing.T) {
	issuance, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "pdf",
		[]byte("issued bytes"), "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	var issuances reportmedia.IssuanceChain
	if err := issuances.Append(issuance); err != nil {
		t.Fatal(err)
	}
	var chain reportmedia.DeliveryChain
	_, err = reportmedia.InquireDelivery(chain, issuance.ID, "no-such-delivery", issuances)
	if !errors.Is(err, reportmedia.ErrInvalidDelivery) {
		t.Fatalf("err = %v, want ErrInvalidDelivery", err)
	}
}

// The report gathers every delivery the chain does not know the outcome of,
// ordered by the moment they were attempted.
func TestInquiryReportGathersTheUnknownDeliveries(t *testing.T) {
	issuances, chain, id := inquiryFixture(t)
	inquiries, err := reportmedia.InquiryReport(chain, issuances)
	if err != nil {
		t.Fatal(err)
	}
	if len(inquiries) != 1 {
		t.Fatalf("inquiries = %d, want 1", len(inquiries))
	}
	if inquiries[0].Delivery.IssuanceID != id {
		t.Fatalf("inquiry names another issuance: %+v", inquiries[0].Delivery)
	}
	if inquiries[0].Delivery.Recipient != "print@example.test" {
		t.Fatalf("inquiry names the wrong delivery: %+v", inquiries[0].Delivery)
	}
}
