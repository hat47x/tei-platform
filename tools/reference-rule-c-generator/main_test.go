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
	// A rule whose kind cemit cannot generate is refused. Every kind in the
	// closed vocabulary (positive, relation-unique, operator, not-after,
	// no-overlap, required-if) is generated now, so the negative case has to
	// reach the unsupported branch another way: `operator` is generated only
	// when the rule names a Within binding, so an operator rule without one
	// falls through to the unsupported-kind report.
	refusedInput := strings.Replace(generatedInput, `"Kind": "positive"`, `"Kind": "operator"`, 1)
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

func TestReceiptCannotReplaceGeneratedSource(t *testing.T) {
	for _, name := range []string{"same destination", "linked directory", "hard linked file"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			inputPath := filepath.Join(dir, "input.json")
			if err := os.WriteFile(inputPath, []byte(generatedInput), 0o600); err != nil {
				t.Fatal(err)
			}
			out := filepath.Join(dir, "bundle")
			generated := filepath.Join(out, "sensor_rules.c")
			receipt := generated

			switch name {
			case "linked directory":
				alias := filepath.Join(dir, "alias")
				if err := os.Symlink(dir, alias); err != nil {
					t.Skipf("directory links are unavailable: %v", err)
				}
				receipt = filepath.Join(alias, "bundle", "sensor_rules.c")
			case "hard linked file":
				if err := os.Mkdir(out, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(generated, []byte("existing generated source"), 0o600); err != nil {
					t.Fatal(err)
				}
				receipt = filepath.Join(dir, "receipt.json")
				if err := os.Link(generated, receipt); err != nil {
					t.Skipf("hard links are unavailable: %v", err)
				}
			}

			var stdout, stderr bytes.Buffer
			code := run([]string{"-input", inputPath, "-out", out, "-artifact-out", receipt}, &stdout, &stderr)
			if code != 1 || stdout.Len() != 0 || !strings.Contains(stderr.String(), "receipt path overlaps generated file") {
				t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
			}
			if _, err := os.Stat(filepath.Join(out, "sensor_rules.h")); !os.IsNotExist(err) {
				t.Fatalf("header was written during a refused publication: %v", err)
			}
			if name == "hard linked file" {
				raw, err := os.ReadFile(generated)
				if err != nil || string(raw) != "existing generated source" {
					t.Fatalf("existing source changed: %q (%v)", raw, err)
				}
			} else if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("bundle directory was created during a refused publication: %v", err)
			}
		})
	}
}

func TestReceiptCanBeNewFileInOutputDirectory(t *testing.T) {
	dir := t.TempDir()
	input := filepath.Join(dir, "input.json")
	if err := os.WriteFile(input, []byte(generatedInput), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.ToSlash(filepath.Join(dir, "new", "bundle"))
	receipt := out + "/receipt.json"
	var stdout, stderr bytes.Buffer
	code := run([]string{"-input", input, "-out", out, "-artifact-out", receipt}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit=%d stderr=%q", code, stderr.String())
	}
	raw, err := os.ReadFile(receipt)
	if err != nil || !json.Valid(raw) {
		t.Fatalf("invalid receipt: %q (%v)", raw, err)
	}
}
