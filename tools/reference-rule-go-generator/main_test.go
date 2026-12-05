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

// The probes are the inputs the Stage1→Stage2 observation drives this
// generator with (tools/reference-rule-shape-stage-reentry). Against the
// committed rule-shape definition, the rule without a Relation is generated
// and the rule with one is refused by the relation rule. Both expectations are
// written here, not read from goemit.
const probes = "../reference-rule-shape-stage-reentry/probes"

func receiptFor(t *testing.T, probe string) Receipt {
	t.Helper()
	out := filepath.Join(t.TempDir(), "receipt.json")
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-input", filepath.Join(probes, probe), "-artifact-out", out}, &stdout, &stderr); code != 0 {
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
	if report.SchemaVersion != "tei.reference.rule-go-generation/v0" || report.ArtifactDigest != "sha256:"+hex.EncodeToString(sum[:]) {
		t.Fatalf("the printed report %+v does not name the receipt on disk", report)
	}
	var receipt Receipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.Schema != "tei.reference.rule-go-generation/v0" || !strings.HasPrefix(receipt.InputDigest, "sha256:") {
		t.Fatalf("receipt header = %+v", receipt)
	}
	return receipt
}

func TestARuleWithoutARelationIsGenerated(t *testing.T) {
	receipt := receiptFor(t, "without-relation.json")
	if receipt.Outcome != "generated" || len(receipt.Diagnostics) != 0 {
		t.Fatalf("receipt = %+v", receipt)
	}
	for _, want := range []string{"quantity_is_positive.go", "result.go", "decimal.go"} {
		if !strings.HasPrefix(receipt.Files[want], "sha256:") {
			t.Fatalf("%s is not in the receipt: %v", want, receipt.Files)
		}
	}
}

func TestARuleWithARelationIsRefusedByTheRelationRule(t *testing.T) {
	receipt := receiptFor(t, "with-relation.json")
	if receipt.Outcome != "refused" || len(receipt.Files) != 0 || len(receipt.Diagnostics) != 1 {
		t.Fatalf("receipt = %+v", receipt)
	}
	d := receipt.Diagnostics[0]
	if d.Code != "INVALID_RULE_SHAPE" || d.Element != "sales.order_line.quantity_positive" ||
		!strings.Contains(d.Message, "fails tei.positive_validation.relation_id_is_not_stated)") {
		t.Fatalf("diagnostic = %+v", d)
	}
}

func TestAnUnreadableInputIsNotADecision(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{
		"unknown-field.json": `{"PackageName":"rules","Rules":[],"Extra":1}`,
		"no-rule.json":       `{"PackageName":"rules","Rules":[]}`,
		"not-json.json":      `rules`,
	} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, name+".receipt")
		var stdout, stderr bytes.Buffer
		if code := run([]string{"-input", path, "-artifact-out", out}, &stdout, &stderr); code != 1 {
			t.Errorf("%s: exit %d, want 1", name, code)
		}
		if _, err := os.Stat(out); err == nil {
			t.Errorf("%s: a receipt was written for an input that was not read", name)
		}
	}
	var stdout, stderr bytes.Buffer
	if code := run([]string{"-input", filepath.Join(probes, "with-relation.json")}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing -artifact-out: exit %d, want 2", code)
	}
}
