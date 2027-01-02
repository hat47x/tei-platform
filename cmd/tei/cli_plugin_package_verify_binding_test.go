package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"flag"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/deployment"
	"tei/internal/plugin"
)

// bindingCLIFixture signs one package with a fresh key and returns the hex
// encoded public key the caller would vouch for, alongside the fixture paths.
func bindingCLIFixture(t *testing.T, root string) (packagePath, sidecarPath, hexKey string) {
	t.Helper()
	source := plugin.Definition{
		ID:      core.MustCanonicalID("tei.runtime.sig.bind"),
		Version: "1.0.0",
		Runtime: plugin.Runtime{Kind: plugin.RuntimeBuiltin},
		Provides: []plugin.Capability{{
			Kind:    plugin.CapabilityDeploymentExecutor,
			ID:      core.MustCanonicalID("runtime.sig.bind"),
			Actions: []deployment.ActionKind{"application-start"},
		}},
	}
	raw, err := plugin.MaterializePluginPackage(source, signatureCLIPlan(source))
	if err != nil {
		t.Fatalf("materialize: %v", err)
	}
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	sig, err := plugin.SignPluginPackage(raw, "publisher.bind", priv, time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	sidecar, err := plugin.EncodePluginSignature(sig)
	if err != nil {
		t.Fatal(err)
	}
	packagePath = root + "/bind.sb1"
	if err := os.WriteFile(packagePath, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	sidecarPath = root + "/bind.sig.json"
	if err := os.WriteFile(sidecarPath, sidecar, 0o644); err != nil {
		t.Fatal(err)
	}
	return packagePath, sidecarPath, hex.EncodeToString(pub)
}

func runVerifyCLI(t *testing.T, binary, repo string, args ...string) (int, map[string]any, string) {
	t.Helper()
	run := exec.Command(binary, args...)
	run.Dir = repo
	raw, err := run.CombinedOutput()
	code := 0
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if jsonErr := json.Unmarshal([]byte(raw), &envelope); jsonErr != nil {
		t.Fatalf("envelope: %v: %s", jsonErr, raw)
	}
	var result map[string]any
	if len(envelope.Result) > 0 {
		if jsonErr := json.Unmarshal(envelope.Result, &result); jsonErr != nil {
			t.Fatalf("result: %v: %s", jsonErr, envelope.Result)
		}
	}
	return code, result, string(raw)
}

// With -trusted-key the signature evidence carries the key binding: a key the
// caller vouched for is bound, and the trust ceiling of the binding is its own.
func TestVerifyCLIReportsABoundKeyBinding(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, key := bindingCLIFixture(t, root)
	code, result, raw := runVerifyCLI(t, binary, repo,
		"plugin-package-verify", "-package", packagePath, "-signature", sidecarPath,
		"-trusted-key", "publisher.bind="+key)
	if code != 0 {
		t.Fatalf("exit=%d: %s", code, raw)
	}
	signature, ok := result["signature"].(map[string]any)
	if !ok {
		t.Fatalf("the signature field is missing: %s", raw)
	}
	binding, ok := signature["keyBinding"].(map[string]any)
	if !ok {
		t.Fatalf("the keyBinding field is missing: %s", raw)
	}
	if binding["status"] != "bound" {
		t.Fatalf("the key must be bound: %s", raw)
	}
	if binding["trustedCount"] != float64(1) {
		t.Fatalf("the trusted count must be reported: %s", raw)
	}
	boundTo, ok := binding["boundTo"].(map[string]any)
	if !ok || boundTo["publisher"] != "publisher.bind" {
		t.Fatalf("the bound entry must be named: %s", raw)
	}
	bindingCeiling := toStrings(t, binding["notEstablished"])
	found := false
	for _, name := range bindingCeiling {
		if name == "trust-directory" {
			found = true
		}
	}
	if !found {
		t.Fatalf("trust-directory must stay in the binding notEstablished: %s", raw)
	}
}

// A key the caller did not vouch for is unbound, reported as a completed
// observation with exit 0: unbound is an answer, not an error.
func TestVerifyCLIReportsAnUnboundKeyBinding(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, _ := bindingCLIFixture(t, root)
	otherPub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	code, result, raw := runVerifyCLI(t, binary, repo,
		"plugin-package-verify", "-package", packagePath, "-signature", sidecarPath,
		"-trusted-key", "publisher.other="+hex.EncodeToString(otherPub))
	if code != 0 {
		t.Fatalf("exit=%d: %s", code, raw)
	}
	signature := result["signature"].(map[string]any)
	binding := signature["keyBinding"].(map[string]any)
	if binding["status"] != "unbound" {
		t.Fatalf("an unknown key must be unbound: %s", raw)
	}
	if binding["boundTo"] != nil {
		t.Fatalf("an unbound report names no entry: %s", raw)
	}
}

// A malformed trusted key is refused before any observation: a trust set
// holding an unusable key would make the binding answer unverifiable.
func TestVerifyCLIRefusesAMalformedTrustedKey(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, _ := bindingCLIFixture(t, root)
	code, _, raw := runVerifyCLI(t, binary, repo,
		"plugin-package-verify", "-package", packagePath, "-signature", sidecarPath,
		"-trusted-key", "publisher.bind=zz-not-hex")
	if code != 2 {
		t.Fatalf("a malformed key must be an input failure: exit=%d: %s", code, raw)
	}
}

// Without -trusted-key no binding question is asked, so no binding is answered.
func TestVerifyCLIWithoutTrustedKeysAnswersNoBinding(t *testing.T) {
	binary, repo, root := buildSignatureProbe(t)
	packagePath, sidecarPath, _ := bindingCLIFixture(t, root)
	code, result, raw := runVerifyCLI(t, binary, repo,
		"plugin-package-verify", "-package", packagePath, "-signature", sidecarPath)
	if code != 0 {
		t.Fatalf("exit=%d: %s", code, raw)
	}
	signature := result["signature"].(map[string]any)
	if _, present := signature["keyBinding"]; present {
		t.Fatalf("no keyBinding field without -trusted-key: %s", raw)
	}
}

// An empty value for trust material must stop the command, not drop the
// question; and -trusted-key repeats on every command that declares it so.
func TestPluginTrustMaterialFlagsAreNotDroppedSilently(t *testing.T) {
	for _, command := range []string{"plugin-package-verify", "plugin-package-adoption", "plugin-package-switch", "plugin-package-conformance"} {
		for _, name := range []string{"signature", "trusted-keys", "revocations"} {
			fs := flag.NewFlagSet(command, flag.ContinueOnError)
			fs.String(name, "", "")
			if err := fs.Parse([]string{"-" + name, ""}); err != nil {
				t.Fatal(err)
			}
			if err := validateSelectedReadOnlyFlags(fs, command); err == nil || !strings.Contains(err.Error(), name) {
				t.Fatalf("%s must refuse an empty -%s, got %v", command, name, err)
			}
		}
		if err := validateRepeatableArguments(command, []string{"-trusted-key", "a=1", "-trusted-key", "b=2"}); err != nil {
			t.Fatalf("%s declares -trusted-key repeatable: %v", command, err)
		}
		// Through the built CLI: these commands dispatch early, so calling the
		// check above directly does not show that it is reached.
		got := runCLIProcessWithStreams(t, sharedCLIBinary(t), command, "-revocations", "a", "-revocations", "b")
		if got.code != 2 || !strings.Contains(declExecutionCombined(got), "more than once") {
			t.Fatalf("%s must refuse a second -revocations: exit=%d stdout=%q stderr=%q", command, got.code, got.stdout, got.stderr)
		}
	}
}

// The commands that write trust material take one -from: a second or an empty
// one would leave the existing entries out of the new document (#7155).
func TestPluginTrustAuthoringDoesNotDropTheExistingList(t *testing.T) {
	binary := sharedCLIBinary(t)
	for command, repeated := range map[string]string{"plugin-trust-directory": "-entry", "plugin-revocation-list": "-revoked-key"} {
		for _, args := range [][]string{{"-from", "a", "-from", "b"}, {"-from", "a", "-from", ""}, {"-from", ""}} {
			out := t.TempDir() + "/out.json"
			got := runCLIProcessWithStreams(t, binary, append([]string{command, "-out", out}, args...)...)
			if got.code != 2 || !strings.Contains(declExecutionCombined(got), "-from") {
				t.Fatalf("%s %q must be refused: exit=%d stdout=%q stderr=%q", command, args, got.code, got.stdout, got.stderr)
			}
			if _, err := os.Stat(out); !os.IsNotExist(err) {
				t.Fatalf("%s %q wrote a document: %v", command, args, err)
			}
		}
		var args []string
		for i := 0; i < 2; i++ {
			pub, _, err := ed25519.GenerateKey(rand.Reader)
			if err != nil {
				t.Fatal(err)
			}
			value := hex.EncodeToString(pub)
			if repeated == "-entry" {
				value = "publisher.example=" + value
			}
			args = append(args, repeated, value)
		}
		got := runCLIProcessWithStreams(t, binary, append([]string{command, "-out", t.TempDir() + "/out.json"}, args...)...)
		if got.code != 0 {
			t.Fatalf("%s must keep repeating %s: exit=%d stdout=%q stderr=%q", command, repeated, got.code, got.stdout, got.stderr)
		}
	}
}
