package reportmedia_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// issuedForDelivery is the issuance whose bytes are delivered in these tests.
func issuedForDelivery(t *testing.T) reportmedia.Issuance {
	t.Helper()
	issuance, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "pdf",
		[]byte("issued bytes"), "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	return issuance
}

// A confirmation that names the bytes the issuance issued is a confirmed
// delivery: the record says who received it, when, and which bytes.
func TestConfirmedDeliveryNamesWhoAndWhat(t *testing.T) {
	issuance := issuedForDelivery(t)
	delivery, err := reportmedia.NewDelivery(
		reportmedia.DeliveryConfirmed, issuance, "billing@example.com",
		"2026-12-06T10:00:00Z", "2026-12-06T11:00:00Z", issuance.ContentDigest)
	if err != nil {
		t.Fatal(err)
	}
	if delivery.Kind != reportmedia.DeliveryConfirmed || delivery.Recipient != "billing@example.com" {
		t.Fatalf("delivery = %+v", delivery)
	}
	if delivery.ReceivedDigest != issuance.ContentDigest {
		t.Fatalf("received = %q, want the issuance's digest", delivery.ReceivedDigest)
	}
}

// A confirmation that names bytes the issuance did not issue is refused. A
// record that quietly accepted it would say the report was delivered when
// something else was.
func TestConfirmationOfOtherBytesIsRefused(t *testing.T) {
	issuance := issuedForDelivery(t)
	_, err := reportmedia.NewDelivery(
		reportmedia.DeliveryConfirmed, issuance, "billing@example.com",
		"2026-12-06T10:00:00Z", "2026-12-06T11:00:00Z", "sha256:different")
	if !errors.Is(err, reportmedia.ErrInvalidDelivery) {
		t.Fatalf("err = %v, want ErrInvalidDelivery", err)
	}
	// The refusal says what was confirmed and what was issued.
	if !strings.Contains(err.Error(), "did not issue") {
		t.Fatalf("the refusal does not name the mismatch: %v", err)
	}
}

// An attempted delivery carries no confirmation: a record that said "handed
// over and confirmed" before anyone confirmed would be a guess.
func TestAttemptedDeliveryCarriesNoConfirmation(t *testing.T) {
	issuance := issuedForDelivery(t)
	if _, err := reportmedia.NewDelivery(
		reportmedia.DeliveryAttempted, issuance, "billing@example.com",
		"2026-12-06T10:00:00Z", "2026-12-06T11:00:00Z", issuance.ContentDigest); !errors.Is(err, reportmedia.ErrInvalidDelivery) {
		t.Fatalf("an attempted delivery with a confirmation was accepted: %v", err)
	}
	delivery, err := reportmedia.NewDelivery(
		reportmedia.DeliveryAttempted, issuance, "billing@example.com",
		"2026-12-06T10:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if delivery.ConfirmedAt != "" || delivery.ReceivedDigest != "" {
		t.Fatalf("delivery = %+v", delivery)
	}
}

// An unknown delivery records that the handover could not be observed. It
// carries no confirmation, and the record says it does not know rather than
// guessing.
func TestUnknownDeliveryRecordsThatItDoesNotKnow(t *testing.T) {
	issuance := issuedForDelivery(t)
	if _, err := reportmedia.NewDelivery(
		reportmedia.DeliveryUnknown, issuance, "billing@example.com",
		"2026-12-06T10:00:00Z", "2026-12-06T11:00:00Z", issuance.ContentDigest); !errors.Is(err, reportmedia.ErrInvalidDelivery) {
		t.Fatalf("an unknown delivery with a confirmation was accepted: %v", err)
	}
	delivery, err := reportmedia.NewDelivery(
		reportmedia.DeliveryUnknown, issuance, "billing@example.com",
		"2026-12-06T10:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if delivery.Kind != reportmedia.DeliveryUnknown {
		t.Fatalf("kind = %q", delivery.Kind)
	}
}

// A delivery names its recipient and its moment. A record without either could
// not be followed up on.
func TestDeliveryNamesItsRecipientAndMoment(t *testing.T) {
	issuance := issuedForDelivery(t)
	if _, err := reportmedia.NewDelivery(
		reportmedia.DeliveryAttempted, issuance, "", "2026-12-06T10:00:00Z", "", ""); !errors.Is(err, reportmedia.ErrInvalidDelivery) {
		t.Fatalf("a delivery without a recipient was accepted: %v", err)
	}
	if _, err := reportmedia.NewDelivery(
		reportmedia.DeliveryAttempted, issuance, "billing@example.com", "", "", ""); !errors.Is(err, reportmedia.ErrInvalidDelivery) {
		t.Fatalf("a delivery without a moment was accepted: %v", err)
	}
}

// The chain answers the two questions a follow-up needs: which handovers were
// confirmed, and which are still unknown.
func TestChainSeparatesConfirmedFromUnknown(t *testing.T) {
	issuance := issuedForDelivery(t)
	var chain reportmedia.DeliveryChain
	attempted, err := reportmedia.NewDelivery(
		reportmedia.DeliveryAttempted, issuance, "a@example.com", "2026-12-06T10:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(attempted); err != nil {
		t.Fatal(err)
	}
	confirmed, err := reportmedia.NewDelivery(
		reportmedia.DeliveryConfirmed, issuance, "b@example.com", "2026-12-06T11:00:00Z", "2026-12-06T12:00:00Z", issuance.ContentDigest)
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(confirmed); err != nil {
		t.Fatal(err)
	}
	unknown, err := reportmedia.NewDelivery(
		reportmedia.DeliveryUnknown, issuance, "c@example.com", "2026-12-06T13:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(unknown); err != nil {
		t.Fatal(err)
	}
	if got := chain.Confirmed(issuance.ID); len(got) != 1 || got[0].Recipient != "b@example.com" {
		t.Fatalf("confirmed = %+v", got)
	}
	if got := chain.Unknown(); len(got) != 1 || got[0].Recipient != "c@example.com" {
		t.Fatalf("unknown = %+v", got)
	}
}

// A chain holds one report. A delivery of another report does not belong in it.
func TestDeliveryChainRefusesAnotherReport(t *testing.T) {
	issuance := issuedForDelivery(t)
	var chain reportmedia.DeliveryChain
	delivery, err := reportmedia.NewDelivery(
		reportmedia.DeliveryAttempted, issuance, "a@example.com", "2026-12-06T10:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(delivery); err != nil {
		t.Fatal(err)
	}
	other, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.daily-invoice", "pdf",
		[]byte("other bytes"), "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	otherDelivery, err := reportmedia.NewDelivery(
		reportmedia.DeliveryAttempted, other, "b@example.com", "2026-12-06T11:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(otherDelivery); !errors.Is(err, reportmedia.ErrInvalidDelivery) {
		t.Fatalf("a delivery of another report was accepted: %v", err)
	}
}
