package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func artifactGenerationCandidate(t *testing.T) capabilityCandidate {
	t.Helper()
	set := projectExampleCandidates(t)
	for _, candidate := range set.Candidates {
		if candidate.ContractID == "tei.tool.infrastructure-composition/artifact-generation" {
			return candidate
		}
	}
	t.Fatal("the artifact-generation candidate is missing")
	return capabilityCandidate{}
}

// The dispatch carries the projected identity and the payload digest; the echo
// is accepted only when every identity field survives the transport unchanged.
func TestCapabilityDispatchEchoVerification(t *testing.T) {
	payload := []byte(`{"op":"describe"}`)
	candidate := artifactGenerationCandidate(t)
	dispatch, err := newCapabilityDispatch(candidate, payload)
	if err != nil {
		t.Fatalf("build dispatch: %v", err)
	}
	if dispatch.Schema != capabilityDispatchSchema || dispatch.ContractID != candidate.ContractID ||
		dispatch.ContractFingerprint != candidate.ContractFingerprint || dispatch.PayloadSHA256 == "" {
		t.Fatalf("dispatch identity: %#v", dispatch)
	}
	var hasEchoLimit, hasAuthorityLimit bool
	for _, item := range dispatch.NotAuthority {
		if item == "echo-is-not-conformance-evidence" {
			hasEchoLimit = true
		}
		if item == "echo-is-not-runtime-authority" {
			hasAuthorityLimit = true
		}
	}
	if !hasEchoLimit || !hasAuthorityLimit {
		t.Fatalf("dispatch non-claims = %v", dispatch.NotAuthority)
	}
	if err := verifyCapabilityDispatchEcho(dispatch, &dispatch); err != nil {
		t.Fatalf("an identical echo was refused: %v", err)
	}
	drifted := dispatch
	drifted.ContractFingerprint = "sha256:other"
	if err := verifyCapabilityDispatchEcho(dispatch, &drifted); err == nil {
		t.Fatal("a drifted echo was accepted")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "CAPABILITY_ECHO_MISMATCH" {
		t.Fatalf("refusal = %#v", err)
	}
	if err := verifyCapabilityDispatchEcho(dispatch, nil); err == nil {
		t.Fatal("a missing echo was accepted")
	} else if refusal, ok := err.(*Refusal); !ok || refusal.Code != "CAPABILITY_ECHO_MISSING" {
		t.Fatalf("refusal = %#v", err)
	}
}

// The host inserts the dispatch into the request without changing the op or
// other fields; the payload digest follows the request bytes.
func TestMergeCapabilityIntoRequestKeepsTheRequest(t *testing.T) {
	payload := []byte(`{"op":"describe","format":"mermaid"}`)
	candidate := artifactGenerationCandidate(t)
	dispatch, err := newCapabilityDispatch(candidate, payload)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := mergeCapabilityIntoRequest(payload, dispatch)
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(merged, &decoded); err != nil {
		t.Fatalf("merged request is not JSON: %v", err)
	}
	if decoded["op"] != "describe" || decoded["format"] != "mermaid" {
		t.Fatalf("merge lost request fields: %#v", decoded)
	}
	if _, ok := decoded["capability"]; !ok {
		t.Fatalf("merge did not attach the dispatch: %#v", decoded)
	}
	// A different payload gets a different digest.
	other, err := newCapabilityDispatch(candidate, []byte(`{"op":"plan"}`))
	if err != nil {
		t.Fatal(err)
	}
	if other.PayloadSHA256 == dispatch.PayloadSHA256 {
		t.Fatal("payload digest did not follow the request bytes")
	}
}

// The process echoes the dispatch verbatim; without a dispatch it echoes
// nothing.
func TestServeEchoesCapabilityDispatch(t *testing.T) {
	payload := []byte(`{"op":"describe"}`)
	candidate := artifactGenerationCandidate(t)
	dispatch, err := newCapabilityDispatch(candidate, payload)
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := canonicalJSON(dispatch)
	if err != nil {
		t.Fatal(err)
	}
	line := []byte(`{"op":"describe","capability":` + string(encoded) + `}`)
	response := handleServeLine(line)
	if !response.OK || response.Capability == nil {
		t.Fatalf("serve response: %#v", response)
	}
	if !capabilityEchoEqual(dispatch, *response.Capability) {
		t.Fatalf("serve did not echo the dispatch: %#v", response.Capability)
	}
	if response := handleServeLine([]byte(`{"op":"describe"}`)); response.Capability != nil {
		t.Fatalf("serve invented a capability echo: %#v", response.Capability)
	}
}

// The CLI invoke attaches the dispatch, the process echoes it, and the result
// records that the echo matched. This is identity transport, not authority.
func TestRunInvokeCarriesCapabilityEcho(t *testing.T) {
	envelope := runInvoke([]string{
		"-workspace", exampleWorkspace(), "-environment", "development",
		"-plugin", "tei.infra.composition.generators",
		"-request", exampleWorkspace() + "/requests/describe.json",
		"-workdir", moduleRoot(t),
	})
	if !envelope.OK {
		t.Fatalf("invoke refused: %#v", envelope.Error)
	}
	result, ok := envelope.Result.(invokeResult)
	if !ok {
		t.Fatalf("result is %T", envelope.Result)
	}
	if !result.CapabilityEchoed || result.Capability == nil {
		t.Fatalf("capability echo was not recorded: %#v", result)
	}
	if result.Capability.ProviderPluginID != "tei.infra.composition.generators" ||
		result.Capability.PayloadSHA256 == "" {
		t.Fatalf("dispatch identity: %#v", result.Capability)
	}
	if joined := strings.Join(result.Capability.NotAuthority, ","); !strings.Contains(joined, "echo-is-not-runtime-authority") {
		t.Fatalf("dispatch non-claims = %v", result.Capability.NotAuthority)
	}
}
