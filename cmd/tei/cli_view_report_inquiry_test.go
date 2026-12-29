package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// recordedInquiryFixture builds the two chain files an inquiry reads, and
// returns their paths plus the delivery identity to ask about.
func recordedInquiryFixture(t *testing.T) (chainPath, issuancePath, deliveryID string) {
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
	unknown, err := reportmedia.NewDelivery(
		reportmedia.DeliveryUnknown, issuance, "[EMAIL_15]",
		"2026-12-06T13:00:00Z", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(unknown); err != nil {
		t.Fatal(err)
	}
	chainPath = writeChainFile(t, "chain.json", chain)
	issuancePath = writeChainFile(t, "issuances.json", issuances)
	return chainPath, issuancePath, unknown.ID
}

// writeChainFile serialises a record the way the chain's own shape does and
// writes it where the CLI will read it.
func writeChainFile(t *testing.T, name string, value interface{}) string {
	t.Helper()
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	path := t.TempDir() + string(filepath.Separator) + name
	if err := os.WriteFile(path, encoded, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// The inquiry is a print-out the CLI answers from the recorded chains: it
// names what is known and what should happen next.
func TestViewReportInquiryAnswersFromTheRecordedChains(t *testing.T) {
	chainPath, issuancePath, deliveryID := recordedInquiryFixture(t)
	var out bytes.Buffer
	code, err := runViewCommand([]string{
		"-report-inquiry",
		"-report-delivery-id", deliveryID,
		"-report-delivery-chain", chainPath,
		"-report-issuance-chain", issuancePath,
	}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if code != 0 {
		t.Fatalf("exit = %d, stderr = %s", code, out.String())
	}
	var inquiry reportmedia.DeliveryInquiry
	if err := json.Unmarshal(out.Bytes(), &inquiry); err != nil {
		t.Fatalf("stdout is not an inquiry: %v\n%s", err, out.String())
	}
	if inquiry.Outcome != "unknown" || inquiry.Next != "re-deliver" {
		t.Fatalf("inquiry = %+v", inquiry)
	}
	if inquiry.Delivery.Recipient != "[EMAIL_15]" {
		t.Fatalf("delivery = %+v", inquiry.Delivery)
	}
}

// An inquiry about a delivery nobody recorded is refused by the CLI with a
// message that names the delivery.
func TestViewReportInquiryRefusesAnUnrecordedDelivery(t *testing.T) {
	chainPath, issuancePath, _ := recordedInquiryFixture(t)
	var out bytes.Buffer
	code, err := runViewCommand([]string{
		"-report-inquiry",
		"-report-delivery-id", "no-such-delivery",
		"-report-delivery-chain", chainPath,
		"-report-issuance-chain", issuancePath,
	}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if code == 0 {
		t.Fatalf("an unrecorded delivery was answered: %s", out.String())
	}
	if !strings.Contains(out.String(), "no delivery no-such-delivery is recorded") {
		t.Fatalf("the refusal does not name the delivery:\n%s", out.String())
	}
}

// The inquiry without the chains it reads is an input error.
func TestViewReportInquiryRequiresTheChainFiles(t *testing.T) {
	var out bytes.Buffer
	code, err := runViewCommand([]string{
		"-report-inquiry",
		"-report-delivery-id", "some-delivery",
	}, &out)
	if err != nil {
		t.Fatal(err)
	}
	if code != 2 {
		t.Fatalf("exit = %d, want 2", code)
	}
	if !strings.Contains(out.String(), "-report-delivery-chain") {
		t.Fatalf("the refusal does not name the flag:\n%s", out.String())
	}
}

// The delivery identity covers only the recipient and the moment. When it names
// deliveries of two issuances, the inquiry does not answer with whichever of
// them is recorded first.
func TestViewReportInquiryDoesNotPickBetweenTwoIssuances(t *testing.T) {
	var issuances reportmedia.IssuanceChain
	var deliveries []reportmedia.Delivery
	for _, content := range []string{"first issue", "second issue"} {
		issuance, err := reportmedia.NewIssuance(reportmedia.IssuanceInitial, "sales.monthly-invoice", "pdf",
			[]byte(content), "2026-12-06T09:00:00Z", nil)
		if err != nil {
			t.Fatal(err)
		}
		if err := issuances.Append(issuance); err != nil {
			t.Fatal(err)
		}
		delivery, err := reportmedia.NewDelivery(reportmedia.DeliveryUnknown, issuance, "recipient-a",
			"2026-12-06T13:00:00Z", "", "")
		if err != nil {
			t.Fatal(err)
		}
		deliveries = append(deliveries, delivery)
	}
	issuancePath := writeChainFile(t, "issuances.json", issuances)
	run := func(records ...reportmedia.Delivery) (int, string) {
		t.Helper()
		chain := reportmedia.DeliveryChain{Report: "sales.monthly-invoice", Deliveries: records}
		var out bytes.Buffer
		code, err := runViewCommand([]string{"-report-inquiry", "-report-delivery-id", records[0].ID,
			"-report-delivery-chain", writeChainFile(t, "chain.json", chain),
			"-report-issuance-chain", issuancePath}, &out)
		if err != nil {
			t.Fatal(err)
		}
		return code, out.String()
	}
	for _, order := range [][]reportmedia.Delivery{{deliveries[0], deliveries[1]}, {deliveries[1], deliveries[0]}} {
		code, out := run(order...)
		if code != 1 || !strings.Contains(out, "more than one issuance") ||
			!strings.Contains(out, deliveries[0].IssuanceID) || !strings.Contains(out, deliveries[1].IssuanceID) {
			t.Fatalf("exit = %d:\n%s", code, out)
		}
	}
	// The same record twice is one delivery.
	if code, out := run(deliveries[0], deliveries[0]); code != 0 {
		t.Fatalf("exit = %d:\n%s", code, out)
	}
}
