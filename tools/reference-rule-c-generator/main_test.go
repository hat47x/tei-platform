package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The input is written by hand here, not read from cemit: a caller outside TEI
// writes this JSON, and the expectations are written from the authored
// example, not computed by the generator.
const generatedInput = `{
  "Prefix": "sensor",
  "Rules": [
    {
      "Validation": {
        "ID": "sales.order_line.quantity_positive",
        "Kind": "positive",
        "Attribute": "sales.order_line.quantity"
      },
      "AttributeType": "std.decimal"
    }
  ]
}`

func receiptFor(t *testing.T, inputBody, outDir string) (Receipt, string) {
	t.Helper()
	dir := t.TempDir()
	inputPath := filepath.Join(dir, "input.json")
	if err := os.WriteFile(inputPath, []byte(inputBody), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "receipt.json")
	var stdout, stderr bytes.Buffer
	args := []string{"-input", inputPath, "-artifact-out", out}
	if outDir != "" {
		args = append(args, "-out", outDir)
	}
	if code := run(args, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var report struct {
		SchemaVersion  string `json:"schemaVersion"`
		ArtifactDigest string `json:"artifactDigest"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	if report.SchemaVersion != ReceiptSchema || report.ArtifactDigest != "sha256:"+hex.EncodeToString(sum[:]) {
		t.Fatalf("the printed report %+v does not name the receipt on disk", report)
	}
	var receipt Receipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Schema != ReceiptSchema || !strings.HasPrefix(receipt.InputDigest, "sha256:") {
		t.Fatalf("receipt header = %+v", receipt)
	}
	// The files go where -out names, which is the caller's choice.
	where := dir
	if outDir != "" {
		where = outDir
	}
	return receipt, where
}

func TestARuleIsGeneratedAndWritten(t *testing.T) {
	outDir := t.TempDir()
	receipt, dir := receiptFor(t, generatedInput, outDir)
	if receipt.Outcome != "generated" || len(receipt.Diagnostics) != 0 {
		t.Fatalf("receipt = %+v", receipt)
	}
	for _, want := range []string{"sensor_rules.h", "sensor_rules.c"} {
		if !strings.HasPrefix(receipt.Files[want], "sha256:") {
			t.Fatalf("%s is not in the receipt: %v", want, receipt.Files)
		}
	}
	// The files the receipt names are on disk with the digests it records.
	for path, want := range receipt.Files {
		raw, err := os.ReadFile(filepath.Join(dir, path))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		sum := sha256.Sum256(raw)
		if got := "sha256:" + hex.EncodeToString(sum[:]); got != want {
			t.Errorf("%s on disk is %s, the receipt says %s", path, got, want)
		}
	}
	// The trace ties the C symbol to the Rule it came from, so a reader of
	// the receipt holds the binding without trusting a comment.
	if len(receipt.Trace) != 2 || receipt.Trace[0].Element != "sales.order_line.quantity_positive" {
		t.Fatalf("trace = %+v", receipt.Trace)
	}
	if len(receipt.Bindings) != 1 || receipt.Bindings[0].ValueAttr != "sales.order_line.quantity" {
		t.Fatalf("bindings = %+v", receipt.Bindings)
	}
	if len(receipt.Attributes) != 1 || receipt.Attributes[0].ID != "sales.order_line.quantity" {
		t.Fatalf("attributes = %+v", receipt.Attributes)
	}
	if receipt.Scale != 0 {
		t.Fatalf("scale = %d, want the zero that means the default", receipt.Scale)
	}
}

func TestADiagnosticIsReportedAndNoFileIsWritten(t *testing.T) {
	// A rule whose kind cemit cannot generate is refused.
	//
	// Every ValidationKind is generated now: the earlier negative case used
	// no-overlap because it was unsupported, then relation-unique, and both were
	// added later. The remaining unsupported shape is an operator rule with no
	// within or presence binding: cemit generates an operator only through those
	// bindings, so the rule falls to the default branch and is refused.
	refusedInput := strings.Replace(generatedInput, `"Kind": "positive",`, `"Kind": "operator",`, 1)
	receipt, dir := receiptFor(t, refusedInput, filepath.Join(t.TempDir(), "out"))
	if receipt.Outcome != "refused" || len(receipt.Files) != 0 || len(receipt.Diagnostics) != 1 {
		t.Fatalf("receipt = %+v", receipt)
	}
	d := receipt.Diagnostics[0]
	if d.Code != "cemit/UNSUPPORTED_KIND" || !strings.Contains(d.Message, "operator") {
		t.Fatalf("diagnostic = %+v", d)
	}
	entries, err := os.ReadDir(filepath.Join(dir, "out"))
	if err == nil && len(entries) != 0 {
		t.Errorf("a refused generation wrote files: %v", entries)
	}
}

func TestAnUnreadableInputIsNotADecision(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"unknown-field.json": `{"Prefix":"sensor","Rules":[],"Extra":1}`,
		"not-json.json":      `rules`,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, name+".receipt")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-input", path, "-out", filepath.Join(dir, "out"), "-artifact-out", out}, &stdout, &stderr); code != 1 {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("%s: a receipt was written for an input that was not read", name)
		}
	}
	var stdout, stderr bytes.Buffer
	input := filepath.Join(dir, "input.json")
	if err := os.WriteFile(input, []byte(generatedInput), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"-input", input, "-artifact-out", filepath.Join(dir, "r.json")}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing -out: exit %d, want 2", code)
	}
}
