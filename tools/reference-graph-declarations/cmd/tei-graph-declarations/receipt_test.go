package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/tools/reference-graph-declarations"
)

// The rows the command reads and the receipt it records are two documents about
// one run. These tests cover the command's side: writing the receipt beside the
// document, and verifying a receipt against the same inputs on a later run.

const receiptPositionsTSV = "scope\tkind\tid\tx\ty\ndefault\tapplication\twarehouse\t10\t10\ndefault\tapplication\torder_entry\t0\t0\n"

func runReceiptCLI(t *testing.T, args []string) (string, string, int) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(&stdout, &stderr, args)
	return stdout.String(), stderr.String(), code
}

// TestTheCommandWritesAReceiptBesideTheDocument is the write path. The receipt
// records the declared values, so a later reader does not have to trust a memory
// of which flags were passed.
func TestTheCommandWritesAReceiptBesideTheDocument(t *testing.T) {
	positionsPath := filepath.Join(t.TempDir(), "positions.tsv")
	if err := os.WriteFile(positionsPath, []byte(receiptPositionsTSV), 0o600); err != nil {
		t.Fatalf("write the positions: %v", err)
	}
	receiptPath := filepath.Join(t.TempDir(), "receipt.json")
	stdout, stderr, code := runReceiptCLI(t, []string{
		"-positions-tsv", positionsPath,
		"-crs", "EPSG:4326",
		"-axis-order", "lat-lon",
		"-receipt-out", receiptPath,
	})
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr: %s", code, stderr)
	}
	raw, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatalf("the command wrote no receipt: %v", err)
	}
	var receipt graphdecls.Receipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatalf("the receipt is not JSON: %v\n%s", err, raw)
	}
	if receipt.SchemaVersion != graphdecls.ReceiptVersion {
		t.Fatalf("schemaVersion = %q, want %q", receipt.SchemaVersion, graphdecls.ReceiptVersion)
	}
	if receipt.Declarations.CRS != "EPSG:4326" || receipt.Declarations.AxisOrder != "lat-lon" {
		t.Fatalf("the receipt did not record the declared values: %+v", receipt.Declarations)
	}
	if receipt.Counts.Positions != 2 {
		t.Fatalf("the receipt recorded %d positions, want 2", receipt.Counts.Positions)
	}
	if receipt.Source.Kind != graphdecls.SourceTSV {
		t.Fatalf("source kind = %q, want tsv", receipt.Source.Kind)
	}
	// The document is still the command's answer on stdout.
	var document graphdecls.Document
	if err := json.Unmarshal([]byte(stdout), &document); err != nil {
		t.Fatalf("the command did not write the document: %v\n%s", err, stdout)
	}
	if len(document.Positions) != 2 {
		t.Fatalf("the document carries %d positions, want 2", len(document.Positions))
	}
}

// TestTheCommandVerifiesTheReceiptItWrote is the read-back path: a later run with
// the same inputs accepts the receipt.
func TestTheCommandVerifiesTheReceiptItWrote(t *testing.T) {
	positionsPath := filepath.Join(t.TempDir(), "positions.tsv")
	if err := os.WriteFile(positionsPath, []byte(receiptPositionsTSV), 0o600); err != nil {
		t.Fatalf("write the positions: %v", err)
	}
	receiptPath := filepath.Join(t.TempDir(), "receipt.json")
	if _, stderr, code := runReceiptCLI(t, []string{
		"-positions-tsv", positionsPath,
		"-crs", "EPSG:4326",
		"-axis-order", "lat-lon",
		"-receipt-out", receiptPath,
	}); code != 0 {
		t.Fatalf("writing the receipt failed: %s", stderr)
	}
	stdout, stderr, code := runReceiptCLI(t, []string{
		"-positions-tsv", positionsPath,
		"-crs", "EPSG:4326",
		"-axis-order", "lat-lon",
		"-verify-receipt", receiptPath,
	})
	if code != 0 {
		t.Fatalf("the receipt did not verify against its own inputs: %s", stderr)
	}
	if !strings.Contains(stdout, "matches") {
		t.Fatalf("the verification wrote no answer: %s", stdout)
	}
	// Verification does not write a document: its answer is the verdict.
	if strings.Contains(stdout, "{") {
		t.Fatalf("verification wrote a document:\n%s", stdout)
	}
}

// A receipt verified against a changed declaration is refused, and the refusal
// names what changed rather than saying "mismatch".
func TestTheCommandRefusesAReceiptAgainstAChangedDeclaration(t *testing.T) {
	positionsPath := filepath.Join(t.TempDir(), "positions.tsv")
	if err := os.WriteFile(positionsPath, []byte(receiptPositionsTSV), 0o600); err != nil {
		t.Fatalf("write the positions: %v", err)
	}
	receiptPath := filepath.Join(t.TempDir(), "receipt.json")
	if _, stderr, code := runReceiptCLI(t, []string{
		"-positions-tsv", positionsPath,
		"-crs", "EPSG:4326",
		"-axis-order", "lat-lon",
		"-receipt-out", receiptPath,
	}); code != 0 {
		t.Fatalf("writing the receipt failed: %s", stderr)
	}
	_, stderr, code := runReceiptCLI(t, []string{
		"-positions-tsv", positionsPath,
		"-crs", "EPSG:3857", // a different coordinate reference system
		"-axis-order", "lat-lon",
		"-verify-receipt", receiptPath,
	})
	if code == 0 {
		t.Fatal("a receipt was accepted against a different declared CRS")
	}
	if !strings.Contains(stderr, "EPSG:3857") && !strings.Contains(stderr, "CRS") {
		t.Fatalf("the refusal does not name the changed declaration: %s", stderr)
	}
}

// A malformed receipt file is refused, not read as "no receipt".
func TestTheCommandRefusesAMalformedReceipt(t *testing.T) {
	positionsPath := filepath.Join(t.TempDir(), "positions.tsv")
	if err := os.WriteFile(positionsPath, []byte(receiptPositionsTSV), 0o600); err != nil {
		t.Fatalf("write the positions: %v", err)
	}
	brokenPath := filepath.Join(t.TempDir(), "receipt.json")
	if err := os.WriteFile(brokenPath, []byte("{ not json"), 0o600); err != nil {
		t.Fatalf("write the broken receipt: %v", err)
	}
	_, stderr, code := runReceiptCLI(t, []string{
		"-positions-tsv", positionsPath,
		"-crs", "EPSG:4326",
		"-axis-order", "lat-lon",
		"-verify-receipt", brokenPath,
	})
	if code == 0 {
		t.Fatal("a malformed receipt was accepted")
	}
	if !strings.Contains(stderr, "receipt") {
		t.Fatalf("the refusal does not say the receipt was unreadable: %s", stderr)
	}
}
