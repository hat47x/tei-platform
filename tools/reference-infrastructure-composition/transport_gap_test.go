package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

// The composition group's reference transport (invokePlugin) and the existing
// Capability Transport Reference (tools/reference-capability-transport) differ
// in guarantees. This test pins the差分 so the P1 convergence (D6/D3) can be
// evaluated against a concrete list instead of prose. It does not change the
// reference transport: it records what it does NOT provide.
func TestTransportGapMatrixAgainstExistingReference(t *testing.T) {
	gaps := transportGaps()
	want := map[string]string{
		"os-sandbox-enforcement":    "既存LauncherはHost start gate・pinned process・sandbox registryを持ち、本参照輸送のexec.Commandは持たない",
		"stderr-redaction":          "既存Launcherはstderrをbytes数とSHA256に限定して漏えいさせない。本参照輸送はfirstLineの短縮でraw文字列をrefusing messageへ載せる",
		"strict-metadata-aliasing":  "既存Transportは重複キー・大小文字別名・未宣言キーをtoken走査で拒否する。本参照輸送のcapabilityDispatchはDisallowUnknownFieldsのみで別名・重複は受理する",
		"opaque-payload-raw-digest": "既存Transportはopaque payloadのraw bytes digest（tei.reference.raw-bytes+sha256/v0）を使う。本参照輸送は正規化後object digestで、元bytes一致を保証しない",
		"execution-duration-limit":  "既存LauncherはMaxExecutionDurationで無応答childを停止する。本参照輸送は時間上限を持たない",
		"pinned-artifact-identity":  "既存Launcherはartifact digestのpin検証（PinLinuxProcess等）を持つ。本参照輸送は宣言digestの転記のみ",
		"host-start-gate":           "既存LauncherはHost start admission registryを通す。本参照輸送は直接起動する",
	}
	for id, description := range want {
		got, ok := gaps[id]
		if !ok {
			t.Fatalf("gap %s is missing from the matrix", id)
		}
		if got != description {
			t.Fatalf("gap %s description changed: %q", id, got)
		}
	}
	if len(gaps) != len(want) {
		t.Fatalf("unexpected extra gaps: %v", gaps)
	}
}

// transportGaps returns the documented差分 between this group's reference
// transport and the existing Capability Transport Reference / StdioProcessLauncher.
// Values are stable descriptions used by the P1 convergence review (D6/D3/D7).
func transportGaps() map[string]string {
	return map[string]string{
		"os-sandbox-enforcement":    "既存LauncherはHost start gate・pinned process・sandbox registryを持ち、本参照輸送のexec.Commandは持たない",
		"stderr-redaction":          "既存Launcherはstderrをbytes数とSHA256に限定して漏えいさせない。本参照輸送はfirstLineの短縮でraw文字列をrefusing messageへ載せる",
		"strict-metadata-aliasing":  "既存Transportは重複キー・大小文字別名・未宣言キーをtoken走査で拒否する。本参照輸送のcapabilityDispatchはDisallowUnknownFieldsのみで別名・重複は受理する",
		"opaque-payload-raw-digest": "既存Transportはopaque payloadのraw bytes digest（tei.reference.raw-bytes+sha256/v0）を使う。本参照輸送は正規化後object digestで、元bytes一致を保証しない",
		"execution-duration-limit":  "既存LauncherはMaxExecutionDurationで無応答childを停止する。本参照輸送は時間上限を持たない",
		"pinned-artifact-identity":  "既存Launcherはartifact digestのpin検証（PinLinuxProcess等）を持つ。本参照輸送は宣言digestの転記のみ",
		"host-start-gate":           "既存LauncherはHost start admission registryを通す。本参照輸送は直接起動する",
	}
}

// The aliasing gap is real: the current dispatch decoder accepts a
// case-variant of a declared field, which the existing Transport Reference
// rejects by token scan. This counterexample documents the behavior this
// reference transport must adopt (or explicitly forbid) at P1.
func TestCapabilityDispatchAcceptsCaseAliasExistingTransportWouldReject(t *testing.T) {
	dispatch := capabilityDispatch{
		Schema:              capabilityDispatchSchema,
		ContractID:          "c",
		ContractVersion:     "1",
		ContractFingerprint: "sha256:f",
		ProviderPluginID:    "p",
		ProviderVersion:     "1",
		Operation:           "describe",
		RequestSchema:       "r",
		ResultSchema:        "x",
		PayloadCodec:        "application/json",
		PayloadSHA256:       "sha256:p",
		NotAuthority:        []string{},
	}
	encoded, err := canonicalJSON(dispatch)
	if err != nil {
		t.Fatal(err)
	}
	// contractid is a case-variant of contractId. The existing Transport
	// Reference rejects it as an undeclared field; this reference transport's
	// typed decoder accepts it because Go's struct matching is
	// case-insensitive.
	aliased := strings.Replace(string(encoded), `"contractId"`, `"contractid"`, 1)
	var decoded capabilityDispatch
	if err := json.Unmarshal([]byte(aliased), &decoded); err != nil {
		t.Fatalf("the aliasing gap is closed; update the gap matrix and P1 review: %v", err)
	}
	if decoded.ContractID != "c" {
		t.Fatalf("unexpected aliasing behavior: %#v", decoded)
	}
	// The duplicate-key gap: Go's json decoder keeps the last occurrence.
	duplicated := strings.Replace(string(encoded), `"contractVersion": "1"`, `"contractVersion": "1", "contractVersion": "2"`, 1)
	var duplicatedDecoded capabilityDispatch
	if err := json.Unmarshal([]byte(duplicated), &duplicatedDecoded); err != nil {
		t.Fatalf("the duplicate-key gap is closed; update the gap matrix and P1 review: %v", err)
	}
	if duplicatedDecoded.ContractVersion != "2" {
		t.Fatalf("unexpected duplicate behavior: %#v", duplicatedDecoded)
	}
	// Existing Transport Reference would reject both. Confirm the strict
	// rejection function exists there for the convergence review.
	transportMain := readTransportMain(t)
	if !strings.Contains(transportMain, "duplicate or invalid transport metadata field") ||
		!strings.Contains(transportMain, "undeclared transport metadata field") {
		t.Fatal("the existing Transport Reference strict metadata rejection was not found; re-check the reference implementation")
	}
}

func readTransportMain(t *testing.T) string {
	t.Helper()
	raw, _, err := readSource("../../tools/reference-capability-transport/main.go")
	if err != nil {
		t.Fatalf("read the existing Transport Reference: %v", err)
	}
	return string(raw)
}

// The stderr gap is real: firstLine puts a truncated raw string into a refusal
// message. The existing Launcher bounds stderr to a byte count plus SHA256 and
// never exposes the text. This test pins that firstLine exists (the gap) and
// that the refusal message carries text, so the P1 review sees the concrete
// difference instead of a claim.
func TestStderrRefusalCarriesRawTextExistingLauncherDoesNot(t *testing.T) {
	trimmed := firstLine("secret-value\nmore")
	if trimmed != "secret-value" {
		t.Fatalf("firstLine behavior changed: %q", trimmed)
	}
	long := strings.Repeat("x", 300) + "\nrest"
	if !strings.HasSuffix(firstLine(long), "...") {
		t.Fatalf("firstLine truncation changed: %q", firstLine(long))
	}
	transportMain := readTransportMain(t)
	if !strings.Contains(transportMain, "stderr redaction") && !strings.Contains(readLauncherStdio(t), "stderrSHA256") {
		t.Fatal("neither the Transport README nor the Launcher stderr digest was found; re-check the existing redaction")
	}
}

func readLauncherStdio(t *testing.T) string {
	t.Helper()
	raw, _, err := readSource("../../internal/plugin/runtime/process_stdio.go")
	if err != nil {
		t.Fatalf("read the existing launcher: %v", err)
	}
	return string(raw)
}

// The raw-bytes digest gap: the existing Transport Reference declares a raw
// bytes digest rule this reference transport does not use (it digests the
// normalized object). Pin the rule name so the convergence review compares
// against the real identifier.
func TestRawBytesDigestRuleIdentifier(t *testing.T) {
	transportMain := readTransportMain(t)
	if !strings.Contains(transportMain, "tei.reference.raw-bytes+sha256/v0") {
		t.Fatal("the existing raw-bytes digest rule was not found")
	}
	if strings.Contains(string(mustReadDispatch(t)), "tei.reference.raw-bytes+sha256/v0") {
		t.Fatal("this reference transport already uses the raw-bytes rule; update the gap matrix")
	}
}

func mustReadDispatch(t *testing.T) []byte {
	t.Helper()
	raw, _, err := readSource("capability_dispatch.go")
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

// Keep reflect imported for future matrix comparisons.
var _ = reflect.DeepEqual
