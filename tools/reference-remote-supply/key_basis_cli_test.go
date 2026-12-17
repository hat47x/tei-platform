package remotesupply

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// The example's own published document is what a counterparty reads. These
// tests drive the shipped CLI against that document and fix what it says about
// a resend's identity: the document declares no idempotency header, so the key
// is the caller's assertion. A variant document that declares a different key
// header contradicts the Binding, and the CLI refuses the rerun before sending.

// examplePublished returns the shipped document's path.
func examplePublished(t *testing.T) string {
	t.Helper()
	path, err := filepath.Abs(filepath.Join("..", "..", "examples", "remote-supply", "published", "supply-answers.openapi.json"))
	if err != nil {
		t.Fatalf("resolve the published document: %v", err)
	}
	return path
}

// exampleBinding writes the caller's Binding for the example operation. The
// idempotency header is the caller's choice: the document does not declare one.
func exampleBinding(t *testing.T) string {
	t.Helper()
	binding := `{
  "schemaVersion": "tei.external-binding/v0",
  "baseUrl": "http://127.0.0.1:9",
  "timeoutMs": 2000,
  "credential": {"scheme": "bearer", "env": "TEI_SUPPLY_CREDENTIAL"},
  "idempotency": {"header": "Idempotency-Key"},
  "lookup": {"method": "GET", "path": "/supply/answers/{idempotencyKey}"}
}`
	path := filepath.Join(t.TempDir(), "binding.json")
	if err := os.WriteFile(path, []byte(binding), 0o644); err != nil {
		t.Fatalf("write binding: %v", err)
	}
	return path
}

type externalCallEnvelope struct {
	OK     bool `json:"ok"`
	Result struct {
		Outcome string `json:"outcome"`
		Retry   struct {
			Policy         string `json:"policy"`
			KeyBasis       string `json:"keyBasis"`
			KeyBasisDetail string `json:"keyBasisDetail"`
		} `json:"retry"`
	} `json:"result"`
	Error *struct {
		Code string `json:"code"`
	} `json:"error"`
}

func runExampleExternalCall(t *testing.T, binary string, args ...string) (externalCallEnvelope, int) {
	t.Helper()
	command := exec.Command(binary, args...)
	command.Env = append(os.Environ(), "TEI_SUPPLY_CREDENTIAL="+referenceSupplierToken)
	var stdout, stderr bytes.Buffer
	command.Stdout, command.Stderr = &stdout, &stderr
	err := command.Run()
	code := 0
	if err != nil {
		if exitErr, ok := err.(*exec.ExitError); ok {
			code = exitErr.ExitCode()
		} else {
			t.Fatalf("external-call: %v (stderr=%q)", err, stderr.String())
		}
	}
	var envelope externalCallEnvelope
	if err := json.Unmarshal(stdout.Bytes(), &envelope); err != nil {
		t.Fatalf("stdout is not one JSON envelope: %v\n%s", err, stdout.String())
	}
	return envelope, code
}

// TestTheExampleDocumentLeavesTheKeyToTheCaller runs a dry run against the
// shipped document: nothing is sent, and the answer states that the identity the
// Binding names is not declared by the contract.
func TestTheExampleDocumentLeavesTheKeyToTheCaller(t *testing.T) {
	binary := buildCLIBinary(t)
	envelope, code := runExampleExternalCall(t, binary,
		"external-call",
		"-document", examplePublished(t),
		"-binding", exampleBinding(t),
		"-operation", "remote_supply.create.supply.inquiry",
		"-input", "inquiry_id=Q-1",
		"-input", "item_code=A-100",
		"-input", "requested_quantity=3",
		"-idempotency-key", "attempt-1/supply.answer.request",
		"-dry-run")
	if code != 0 || !envelope.OK {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
	if envelope.Result.Outcome != "not-sent" {
		t.Fatalf("a dry run answered %q", envelope.Result.Outcome)
	}
	if envelope.Result.Retry.KeyBasis != "caller-asserted" {
		t.Fatalf("keyBasis = %q, want caller-asserted", envelope.Result.Retry.KeyBasis)
	}
	detail := envelope.Result.Retry.KeyBasisDetail
	if !strings.Contains(detail, "no header parameters") {
		t.Fatalf("detail = %q does not say the document declares no header parameters", detail)
	}
	if !strings.Contains(detail, "Idempotency-Key") {
		t.Fatalf("detail = %q does not name the caller's header", detail)
	}
}

// TestTheExampleRerunIsRefusedWhenTheContractNamesAnotherKey builds a variant
// of the example document that declares X-Idempotency-Key, so the Binding's
// identity contradicts the document. The refusal comes before anything is sent.
func TestTheExampleRerunIsRefusedWhenTheContractNamesAnotherKey(t *testing.T) {
	binary := buildCLIBinary(t)
	body, err := os.ReadFile(examplePublished(t))
	if err != nil {
		t.Fatalf("read the published document: %v", err)
	}
	// The example declares no parameters; the variant adds the other key header
	// to the create operation, which is where a real counterparty would state it.
	variant := bytes.Replace(body,
		[]byte(`"requestBody": {`),
		[]byte(`"parameters": [{"name": "X-Idempotency-Key", "in": "header"}], "requestBody": {`), 1)
	if bytes.Equal(variant, body) {
		t.Fatal("the variant did not change the document")
	}
	variantPath := filepath.Join(t.TempDir(), "other-key-api.json")
	if err := os.WriteFile(variantPath, variant, 0o644); err != nil {
		t.Fatalf("write the variant: %v", err)
	}
	envelope, code := runExampleExternalCall(t, binary,
		"external-call",
		"-document", variantPath,
		"-binding", exampleBinding(t),
		"-operation", "remote_supply.create.supply.inquiry",
		"-input", "inquiry_id=Q-1",
		"-input", "item_code=A-100",
		"-input", "requested_quantity=3",
		"-idempotency-key", "attempt-1/supply.answer.request",
		"-journal", filepath.Join(t.TempDir(), "journal.jsonl"),
		"-rerun")
	if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != "RERUN_KEY_NOT_DECLARED_BY_CONTRACT" {
		t.Fatalf("code=%d envelope=%+v", code, envelope)
	}
}
