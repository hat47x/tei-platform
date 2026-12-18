package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// conformanceReport decodes a conformance envelope's stage list and ceiling.
type conformanceReport struct {
	Conformant   bool   `json:"conformant"`
	FirstFailure string `json:"firstFailure"`
	Stages       []struct {
		Stage   string   `json:"stage"`
		Verdict string   `json:"verdict"`
		Codes   []string `json:"codes"`
		Summary string   `json:"summary"`
	} `json:"stages"`
	Checked        []string `json:"checked"`
	NotChecked     []string `json:"notChecked"`
	NotEstablished []string `json:"notEstablished"`
}

func decodeConformance(t *testing.T, raw string) conformanceReport {
	t.Helper()
	var envelope struct {
		Result conformanceReport `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("conformance envelope: %v: %s", err, raw)
	}
	return envelope.Result
}

func conformanceStageOf(report conformanceReport, stage string) (int, bool) {
	for i, check := range report.Stages {
		if check.Stage == stage {
			return i, true
		}
	}
	return 0, false
}

// Without trust material the aggregate report names the signature stage as not
// attempted and stays conformant: skipping the question is not a refusal.
func TestConformanceCLIWithoutMaterialReportsNotAttempted(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := packageCLIFixture(t, root)
	raw, code := runPluginCLI(t, binary, repo, "plugin-package-conformance",
		"-package", packagePath, "-workspace", root, "-environment", "development")
	if code != 0 {
		t.Fatalf("conformance: code=%d %s", code, raw)
	}
	report := decodeConformance(t, raw)
	index, ok := conformanceStageOf(report, "signature")
	if !ok {
		t.Fatalf("the signature stage must be present: %s", raw)
	}
	if report.Stages[index].Verdict != "not-attempted" {
		t.Fatalf("an unasked signature must be not-attempted: %s", raw)
	}
	if len(report.Stages[index].Codes) != 0 {
		t.Fatalf("an unasked signature reports no codes: %s", raw)
	}
	// The fixture environment does not select the incoming package, so the
	// report is non-conformant for that reason. What must not happen is the
	// unasked signature being named as the failure.
	if report.FirstFailure == "signature" {
		t.Fatalf("an unasked signature must not be named as the first failure: %s", raw)
	}
	named := false
	for _, name := range report.NotChecked {
		if name == "signature" {
			named = true
		}
	}
	if !named {
		t.Fatalf("the unasked signature must be named as not checked: %s", raw)
	}
	// The ceiling carries the signature questions whether or not they were asked.
	for _, want := range []string{"publisher-signature", "publisher-key-binding", "revocation"} {
		found := false
		for _, name := range report.NotEstablished {
			if name == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("%s missing from the ceiling: %s", want, raw)
		}
	}
}

// A withdrawn signing key fails the signature stage, is the first failure, and
// reuses the signature vocabulary rather than a conformance code.
func TestConformanceCLIWithAWithdrawnKeyFailsTheSignatureStage(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := packageCLIFixture(t, root)
	sidecarPath, key := signedIncoming(t, root, packagePath)
	listPath := writeRevocations(t, filepath.Join(root, "revocations.json"), key)
	raw, code := runPluginCLI(t, binary, repo, "plugin-package-conformance",
		"-package", packagePath, "-workspace", root, "-environment", "development",
		"-signature", sidecarPath, "-revocations", listPath)
	if code != 0 {
		t.Fatalf("a refused signature is a completed observation: code=%d %s", code, raw)
	}
	report := decodeConformance(t, raw)
	index, ok := conformanceStageOf(report, "signature")
	if !ok {
		t.Fatalf("the signature stage must be present: %s", raw)
	}
	if report.Stages[index].Verdict != "failed" {
		t.Fatalf("a refused signature must fail the stage: %s", raw)
	}
	found := false
	for _, code := range report.Stages[index].Codes {
		if code == "SIGNATURE_KEY_REVOKED" {
			found = true
		}
	}
	if !found {
		t.Fatalf("the stage must reuse the signature refusal code: %s", raw)
	}
	if report.FirstFailure != "signature" {
		t.Fatalf("firstFailure=%q, want the signature stage: %s", report.FirstFailure, raw)
	}
	if report.Conformant {
		t.Fatalf("a refused signature must not be conformant: %s", raw)
	}
}

// A verified signature with a directory-vouched key passes the stage and its
// summary names the signer and the binding.
func TestConformanceCLIPassesAVerifiedBoundSignature(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := packageCLIFixture(t, root)
	sidecarPath, key := signedIncoming(t, root, packagePath)
	directoryPath := writeTrustDirectory(t, filepath.Join(root, "trust-directory.json"), key)
	raw, code := runPluginCLI(t, binary, repo, "plugin-package-conformance",
		"-package", packagePath, "-workspace", root, "-environment", "development",
		"-signature", sidecarPath, "-trusted-keys", directoryPath)
	if code != 0 {
		t.Fatalf("conformance: code=%d %s", code, raw)
	}
	report := decodeConformance(t, raw)
	index, ok := conformanceStageOf(report, "signature")
	if !ok {
		t.Fatalf("the signature stage must be present: %s", raw)
	}
	if report.Stages[index].Verdict != "passed" {
		t.Fatalf("a verified signature must pass: %s", raw)
	}
	if !containsStr(report.Stages[index].Summary, "publisher.plan.cli") || !containsStr(report.Stages[index].Summary, "bound") {
		t.Fatalf("the summary must name the signer and the binding: %q", report.Stages[index].Summary)
	}
}

// The switch reports the target's trust facts beside the answer and never lets a
// refused signature move switchable.
func TestSwitchCLIReportsTargetTrustWithoutMovingSwitchable(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := packageCLIFixture(t, root)
	plainRaw, code := runPluginCLI(t, binary, repo, "plugin-package-switch",
		"-current", packagePath, "-target", packagePath, "-workspace", root, "-environment", "development")
	if code != 0 {
		t.Fatalf("switch: code=%d %s", code, plainRaw)
	}
	var plain struct {
		Result struct {
			Switch struct {
				Switchable  bool            `json:"switchable"`
				TargetTrust json.RawMessage `json:"targetTrust"`
			} `json:"switch"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(plainRaw), &plain); err != nil {
		t.Fatalf("switch envelope: %v: %s", err, plainRaw)
	}
	if len(plain.Result.Switch.TargetTrust) != 0 {
		t.Fatalf("an unasked target must report no trust facts: %s", plainRaw)
	}

	sidecarPath, key := signedIncoming(t, root, packagePath)
	listPath := writeRevocations(t, filepath.Join(root, "revocations.json"), key)
	askedRaw, code := runPluginCLI(t, binary, repo, "plugin-package-switch",
		"-current", packagePath, "-target", packagePath, "-workspace", root, "-environment", "development",
		"-signature", sidecarPath, "-revocations", listPath)
	if code != 0 {
		t.Fatalf("switch with material: code=%d %s", code, askedRaw)
	}
	var asked struct {
		Result struct {
			Switch struct {
				Switchable  bool `json:"switchable"`
				TargetTrust struct {
					Signature string `json:"signature"`
				} `json:"targetTrust"`
			} `json:"switch"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(askedRaw), &asked); err != nil {
		t.Fatalf("switch envelope: %v: %s", err, askedRaw)
	}
	if asked.Result.Switch.TargetTrust.Signature != "refused" {
		t.Fatalf("the refused target signature must be reported: %s", askedRaw)
	}
	if asked.Result.Switch.Switchable != plain.Result.Switch.Switchable {
		t.Fatalf("the trust facts must not move switchable: %s", askedRaw)
	}
}

// Trust material without a signature is an argument error at both entries: the
// keys would be read nowhere.
func TestConformanceAndSwitchRequireASignatureForTrustMaterial(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath := packageCLIFixture(t, root)
	sidecarPath, key := signedIncoming(t, root, packagePath)
	directoryPath := writeTrustDirectory(t, filepath.Join(root, "trust-directory.json"), key)
	if _, present := os.Stat(directoryPath); present != nil {
		t.Fatal(present)
	}
	raw, code := runPluginCLI(t, binary, repo, "plugin-package-conformance",
		"-package", packagePath, "-workspace", root, "-environment", "development",
		"-signature", sidecarPath, "-trusted-keys", directoryPath)
	if code != 0 {
		t.Fatalf("conformance with a signature must succeed: code=%d %s", code, raw)
	}
	raw, code = runPluginCLI(t, binary, repo, "plugin-package-conformance",
		"-package", packagePath, "-workspace", root, "-environment", "development",
		"-trusted-keys", directoryPath)
	if code != 2 {
		t.Fatalf("trust material without a signature must be an argument error: code=%d %s", code, raw)
	}
	raw, code = runPluginCLI(t, binary, repo, "plugin-package-switch",
		"-current", packagePath, "-target", packagePath, "-workspace", root, "-environment", "development",
		"-trusted-keys", directoryPath)
	if code != 2 {
		t.Fatalf("switch trust material without a signature must be an argument error: code=%d %s", code, raw)
	}
}
