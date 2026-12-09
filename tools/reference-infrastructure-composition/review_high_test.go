package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// H-01: the dispatch payload digest must cover the bytes the plugin actually
// receives, not the bytes the host decoded. This counterexample appends a field
// after the digest is computed; the old echo-only check cannot see it.
func TestH01ServeRejectsPayloadDigestNotCoveringSentBytes(t *testing.T) {
	payload := []byte(`{"op":"describe"}`)
	candidate := artifactGenerationCandidate(t)
	dispatch, _, err := prepareCapabilityDispatch(candidate, "describe", payload)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := canonicalJSON(dispatch)
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(`{"op":"describe","unexpected":1,"capability":` + string(encoded) + `}`)
	response := handleServeLine(line)
	if response.OK {
		t.Fatalf("serve accepted a digest that does not cover the sent payload: %#v", response)
	}
	var code string
	switch refusal := response.Error.(type) {
	case Refusal:
		code = refusal.Code
	case *Refusal:
		code = refusal.Code
	default:
		t.Fatalf("refusal type = %T", response.Error)
	}
	if code != "CAPABILITY_PAYLOAD_DIGEST_MISMATCH" {
		t.Fatalf("refusal code = %q (%#v)", code, response.Error)
	}
}

// H-02: every dispatch field is identity. A changed notAuthority list is a
// drift, not a harmless echo.
func TestH02VerifyRejectsNotAuthorityDrift(t *testing.T) {
	payload := []byte(`{"op":"describe"}`)
	candidate := artifactGenerationCandidate(t)
	dispatch, _, err := prepareCapabilityDispatch(candidate, "describe", payload)
	if err != nil {
		t.Fatal(err)
	}
	echo := dispatch
	echo.NotAuthority = []string{"nothing-to-see"}
	if err := verifyCapabilityDispatchEcho(dispatch, &echo); err == nil {
		t.Fatal("a changed notAuthority list was accepted as an echo")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "CAPABILITY_ECHO_MISMATCH" {
		t.Fatalf("refusal = %#v", err)
	}
}

// H-03: the candidate family and the operation must be bound. An asset-import
// provider must not accept a generate request just because the plugin echoes the
// identity metadata.
func TestH03InvokeRefusesOperationOutsideProjectedUnit(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	planRaw, err := canonicalJSON(plan)
	if err != nil {
		t.Fatal(err)
	}
	requestRaw, err := canonicalJSON(map[string]any{
		"op": "generate", "plan": json.RawMessage(planRaw), "target": "aws", "generator": "terraform",
	})
	if err != nil {
		t.Fatal(err)
	}
	requestPath := t.TempDir() + "/generate-request.json"
	if err := writeText(requestPath, string(requestRaw)); err != nil {
		t.Fatal(err)
	}
	envelope := runInvoke([]string{
		"-workspace", exampleWorkspace(), "-environment", "development",
		"-plugin", "tei.infra.composition.importers", "-request", requestPath,
		"-workdir", moduleRoot(t),
	})
	if envelope.OK {
		t.Fatalf("an operation outside the projected unit family was accepted: %#v", envelope.Result)
	}
	refusal, ok := envelope.Error.(*Refusal)
	if !ok || refusal.Code != "CAPABILITY_OPERATION_NOT_PROJECTED" {
		t.Fatalf("refusal = %#v", envelope.Error)
	}
}

// H-04: a synth run of one fixture is not evidence for every generated CDK
// record. The generation record must keep its per-artifact ceiling until that
// exact artifact is synthesized.
func TestH04CDKGenerationKeepsPerArtifactSynthCeiling(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, _ := generate(t, plan, "aws", "cdk")
	if !strings.Contains(strings.Join(record.NotEstablished, ","), "app-is-not-synthesized") {
		t.Fatalf("a CDK record dropped the per-artifact synth ceiling: %v", record.NotEstablished)
	}
}

// H-01 continued: the normalization rule preserves integer literals larger
// than float64's exact range. Without UseNumber, re-encoding would silently
// change the bytes while the digest still matched the old bytes.
func TestH01PayloadDigestPreservesLargeNumbers(t *testing.T) {
	payload := []byte(`{"op":"describe","n":9007199254740993}`)
	candidate := artifactGenerationCandidate(t)
	dispatch, sent, err := prepareCapabilityDispatch(candidate, "describe", payload)
	if err != nil {
		t.Fatalf("prepare dispatch: %v", err)
	}
	if !strings.Contains(string(sent), "9007199254740993") {
		t.Fatalf("the sent payload lost the large integer literal:\n%s", sent)
	}
	response := handleServeLine(sent)
	if !response.OK || response.Capability == nil {
		t.Fatalf("serve rejected a payload whose digest covers the sent bytes: %#v", response)
	}
	if !capabilityEchoEqual(dispatch, *response.Capability) {
		t.Fatalf("serve echo differs: %#v", response.Capability)
	}
}

// H-02 continued: the plugin rejects an echoed capability object that carries
// a field the host never sent.
func TestH02RejectsUnknownCapabilityField(t *testing.T) {
	dispatch := capabilityDispatch{
		Schema: capabilityDispatchSchema, ContractID: "c", ContractVersion: "1",
		ContractFingerprint: "sha256:f", ProviderPluginID: "p", ProviderVersion: "1",
		Operation: "describe", RequestSchema: "r", ResultSchema: "x",
		PayloadCodec: "application/json", PayloadSHA256: "sha256:p",
		NotAuthority: []string{},
	}
	encoded, err := canonicalJSON(dispatch)
	if err != nil {
		t.Fatal(err)
	}
	tampered := strings.Replace(string(encoded), `"notAuthority": []`, `"notAuthority": [], "unexpected": 1`, 1)
	var decoded capabilityDispatch
	if err := json.Unmarshal([]byte(tampered), &decoded); err == nil {
		t.Fatal("an unknown capability field was accepted")
	}
}

// H-03 continued: the plugin refuses a dispatch whose operation does not match
// the request's op, even when the payload digest itself is coherent.
func TestH03ServeRejectsOperationMismatch(t *testing.T) {
	candidate := artifactGenerationCandidate(t)
	dispatch, _, err := prepareCapabilityDispatch(candidate, "describe", []byte(`{"op":"describe"}`))
	if err != nil {
		t.Fatal(err)
	}
	dispatch.Operation = "generate"
	encoded, err := canonicalJSON(dispatch)
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(`{"op":"describe","capability":` + string(encoded) + `}`)
	response := handleServeLine(line)
	if response.OK {
		t.Fatalf("serve accepted a mismatched operation: %#v", response)
	}
	var code string
	switch refusal := response.Error.(type) {
	case Refusal:
		code = refusal.Code
	case *Refusal:
		code = refusal.Code
	}
	if code != "CAPABILITY_OPERATION_MISMATCH" {
		t.Fatalf("refusal = %#v", response.Error)
	}
}
