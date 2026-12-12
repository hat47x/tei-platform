package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/plugin"
)

// signedIncoming signs the install fixture's package in place and returns the
// sidecar and key paths. The fixture wrote the bytes, so the signature is over
// exactly what the CLI will read.
func signedIncoming(t *testing.T, root, packagePath string) (sidecarPath, key string) {
	t.Helper()
	raw, err := os.ReadFile(packagePath)
	if err != nil {
		t.Fatal(err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.plan.cli", priv, time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	sidecarPath = filepath.Join(root, "incoming.sig.json")
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	return sidecarPath, hex.EncodeToString(pub)
}

// writeRevocations writes a revocation list containing the given keys.
func writeRevocations(t *testing.T, path string, keys ...string) string {
	t.Helper()
	list := plugin.PluginRevocationList{
		SchemaVersion: plugin.RevocationListSchemaVersion,
		FormatVersion: plugin.RevocationListFormatVersion,
	}
	for _, key := range keys {
		list.Entries = append(list.Entries, plugin.RevocationEntry{PublicKey: key, RevokedAt: "2026-12-11T00:00:00Z"})
	}
	raw, err := plugin.EncodePluginRevocationList(list)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// writeTrustDirectory writes a trust directory containing the given keys.
func writeTrustDirectory(t *testing.T, path string, keys ...string) string {
	t.Helper()
	dir := plugin.PluginTrustDirectory{
		SchemaVersion: plugin.TrustDirectorySchemaVersion,
		FormatVersion: plugin.TrustDirectoryFormatVersion,
	}
	for _, key := range keys {
		dir.Entries = append(dir.Entries, plugin.TrustDirectoryEntry{Publisher: "publisher.plan.cli", PublicKey: key, AddedAt: "2026-12-11T00:00:00Z"})
	}
	raw, err := plugin.EncodePluginTrustDirectory(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runPlanCLI(t *testing.T, binary, repo string, args ...string) (string, int) {
	t.Helper()
	run := exec.Command(binary, args...)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	code := 0
	if err != nil {
		var exit *exec.ExitError
		if !asExit(err, &exit) {
			t.Fatalf("run: %v: %s", err, raw)
		}
		code = exit.ExitCode()
	}
	return string(raw), code
}

func asExit(err error, target **exec.ExitError) bool {
	exit, ok := err.(*exec.ExitError)
	if ok {
		*target = exit
	}
	return ok
}

func decodePlanEnvelope(t *testing.T, raw string) map[string]any {
	t.Helper()
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("plan envelope: %v: %s", err, raw)
	}
	var result map[string]any
	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		t.Fatalf("plan result: %v: %s", err, envelope.Result)
	}
	return result
}

// planReasonCodes collects the reason codes a plan carries.
func planReasonCodes(result map[string]any) []string {
	raw, _ := result["reasons"].([]any)
	codes := make([]string, 0, len(raw))
	for _, item := range raw {
		reason, _ := item.(map[string]any)
		if code, ok := reason["code"].(string); ok {
			codes = append(codes, code)
		}
	}
	return codes
}

// A signature asked about and refused stops the install plan: the CLI reports
// the refusal as a completed observation with the plan reason, not as a process
// failure, and the package contributes nothing to the join.
func TestPlanCLIRefusesAnInstallUnderARefusedSignature(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := installCLIFixture(t, root)
	sidecarPath, key := signedIncoming(t, root, packagePath)
	listPath := writeRevocations(t, filepath.Join(root, "revocations.json"), key)

	raw, code := runPlanCLI(t, binary, repo, "plugin-plan", "-workspace", root,
		"-environment", "development", "-action", "install", "-package", packagePath,
		"-signature", sidecarPath, "-revocations", listPath)
	if code != 0 {
		t.Fatalf("a refused signature is a completed observation, not a failure: code=%d %s", code, raw)
	}
	result := decodePlanEnvelope(t, raw)
	found := false
	for _, reason := range planReasonCodes(result) {
		if reason == "incoming-signature-refused" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the plan must name the refused signature: %s", raw)
	}
	additional, _ := result["additional"].([]any)
	if len(additional) != 0 {
		t.Fatalf("a refused signature must not contribute to the join: %s", raw)
	}
}

// An install plan made with no trust material records the signature question as
// not-asked: the plan is still produced, and nothing makes it look signed.
func TestPlanCLIRecordsAnUnaskedSignature(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := installCLIFixture(t, root)

	raw, code := runPlanCLI(t, binary, repo, "plugin-plan", "-workspace", root,
		"-environment", "development", "-action", "install", "-package", packagePath)
	if code != 0 {
		t.Fatalf("install plan: code=%d %s", code, raw)
	}
	result := decodePlanEnvelope(t, raw)
	snapshot, ok := result["snapshot"].(map[string]any)
	if !ok {
		t.Fatalf("the snapshot is missing: %s", raw)
	}
	incoming, ok := snapshot["incoming"].(map[string]any)
	if !ok {
		t.Fatalf("the snapshot must record the incoming package: %s", raw)
	}
	trust := incoming["trust"].(map[string]any)
	if trust["signature"] != "not-asked" {
		t.Fatalf("an unasked signature must be recorded as not-asked: %s", raw)
	}
	if _, present := trust["publisher"]; present {
		t.Fatalf("an unasked plan must not name a signer: %s", raw)
	}
	if _, present := trust["keyBinding"]; present {
		t.Fatalf("an unasked binding must stay absent: %s", raw)
	}
}

// A verified signature with a directory-vouched key rides in the snapshot with
// what the plan was made from, so an applier can recheck both.
func TestPlanCLIRecordsTheTrustFacts(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := installCLIFixture(t, root)
	sidecarPath, key := signedIncoming(t, root, packagePath)
	directoryPath := writeTrustDirectory(t, filepath.Join(root, "trust-directory.json"), key)

	raw, code := runPlanCLI(t, binary, repo, "plugin-plan", "-workspace", root,
		"-environment", "development", "-action", "install", "-package", packagePath,
		"-signature", sidecarPath, "-trusted-keys", directoryPath)
	if code != 0 {
		t.Fatalf("install plan: code=%d %s", code, raw)
	}
	result := decodePlanEnvelope(t, raw)
	incoming := result["snapshot"].(map[string]any)["incoming"].(map[string]any)
	trust := incoming["trust"].(map[string]any)
	if trust["signature"] != "verified" {
		t.Fatalf("the verified signature must be recorded: %s", raw)
	}
	if trust["publisher"] != "publisher.plan.cli" {
		t.Fatalf("the signer must be recorded: %s", raw)
	}
	if trust["keyBinding"] != "bound" {
		t.Fatalf("the bound key must be recorded: %s", raw)
	}
	if incoming["artifactDigest"] == "" || incoming["definitionFingerprint"] == "" {
		t.Fatalf("the snapshot must record what the plan was made from: %s", raw)
	}
}

// Trust material outside -action install is an argument error: no other action
// reads an incoming package to check.
func TestPlanCLIRejectsTrustMaterialOutsideInstall(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := installCLIFixture(t, root)
	sidecarPath, _ := signedIncoming(t, root, packagePath)

	raw, code := runPlanCLI(t, binary, repo, "plugin-plan", "-workspace", root,
		"-environment", "development", "-action", "disable", "-plugin", "tei.plan.cli.root",
		"-signature", sidecarPath)
	if code != 2 {
		t.Fatalf("trust material outside install must be an argument error: code=%d %s", code, raw)
	}
}

// The adoption entry accepts the same trust material: the verification half
// carries the refused signature while the adoption answer stays its own
// question (same blockers with or without the material).
func TestAdoptionCLICarriesTheTrustAnswerWithoutChangingTheDecision(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := installCLIFixture(t, root)
	sidecarPath, key := signedIncoming(t, root, packagePath)
	listPath := writeRevocations(t, filepath.Join(root, "revocations.json"), key)

	base, code := runPlanCLI(t, binary, repo, "plugin-package-adoption", "-workspace", root,
		"-environment", "development", "-package", packagePath)
	if code != 0 {
		t.Fatalf("adoption: code=%d %s", code, base)
	}
	withTrust, code := runPlanCLI(t, binary, repo, "plugin-package-adoption", "-workspace", root,
		"-environment", "development", "-package", packagePath,
		"-signature", sidecarPath, "-revocations", listPath)
	if code != 0 {
		t.Fatalf("adoption with trust material: code=%d %s", code, withTrust)
	}
	var baseReport, trustReport struct {
		Result struct {
			Verification struct {
				Signature map[string]any `json:"signature"`
			} `json:"verification"`
			Adoption struct {
				Blockers []any `json:"blockers"`
			} `json:"adoption"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(base), &baseReport); err != nil {
		t.Fatalf("base envelope: %v: %s", err, base)
	}
	if err := json.Unmarshal([]byte(withTrust), &trustReport); err != nil {
		t.Fatalf("trust envelope: %v: %s", err, withTrust)
	}
	if baseReport.Result.Verification.Signature != nil {
		t.Fatalf("adoption without trust material must not answer the signature question: %s", base)
	}
	if trustReport.Result.Verification.Signature["status"] != "refused" {
		t.Fatalf("the refused signature must be reported in the verification half: %s", withTrust)
	}
	if len(baseReport.Result.Adoption.Blockers) != len(trustReport.Result.Adoption.Blockers) {
		t.Fatalf("the adoption answer must not change with trust material: base=%d with=%d",
			len(baseReport.Result.Adoption.Blockers), len(trustReport.Result.Adoption.Blockers))
	}
}
