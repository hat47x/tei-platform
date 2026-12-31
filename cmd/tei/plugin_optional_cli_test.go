package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// buildOptionalProbe builds the tei binary once and returns it with a disposable
// workspace root.
func buildOptionalProbe(t *testing.T) (binary, repo, root string) {
	t.Helper()
	repo, _ = filepath.Abs("../..")
	binary = filepath.Join(t.TempDir(), "tei-optional-probe.exe")
	build := exec.Command("go", "build", "-o", binary, "./cmd/tei")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v: %s", err, out)
	}
	root = t.TempDir()
	return binary, repo, root
}

func envelopeOf(t *testing.T, raw string) string {
	t.Helper()
	if len(raw) > 3000 {
		return raw[:3000]
	}
	return raw
}

// A workspace with one provider plugin and one needy plugin whose optional
// capability is filled by the provider.
const optionalFixtureModel = "namespace sales\n\ntype OrderId from std.identifier\ndata Order {\n    attribute orderId type sales.order_id\n}\n"
const optionalFixtureProvider = "plugin tei.opt.provider v1.0.0 {\n    runtime builtin\n    provides observation-provider runtime.opt.observed {\n    }\n}\n"
const optionalFixtureNeedy = "plugin tei.opt.needy v1.0.0 {\n    runtime builtin\n    provides deployment-executor runtime.opt.needy {\n        action application-start\n    }\n    requires capability optional observation-provider runtime.opt.observed\n}\n"

func writeOptionalFixture(t *testing.T, root string, withProvider bool) {
	t.Helper()
	writeFile := func(relative, content string) {
		path := filepath.Join(root, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("tei.workspace.yaml", "workspace: optional_probe\nformatVersion: 1\nsources:\n  - semantic\n  - plugins\n  - environments\n")
	writeFile("semantic/sales/order.tei", optionalFixtureModel)
	writeFile("plugins/needy/plugin.tei", optionalFixtureNeedy)
	selected := "    plugin tei.opt.needy ^1\n"
	if withProvider {
		writeFile("plugins/provider/plugin.tei", optionalFixtureProvider)
		selected += "    plugin tei.opt.provider ^1\n"
	}
	writeFile("environments/test/environment.tei", "environment test {\n"+selected+"}\n")
}

func runOptionalCLI(t *testing.T, binary, repo, root string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(binary, args...)
	cmd.Dir = repo
	var out strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	code := 0
	if err != nil {
		if e, ok := err.(*exec.ExitError); ok {
			code = e.ExitCode()
		} else {
			t.Fatal(err)
		}
	}
	return code, out.String()
}

func optionalResultJSON(t *testing.T, raw string) map[string]any {
	t.Helper()
	var envelope struct {
		Result json.RawMessage `json:"result"`
	}
	if err := json.Unmarshal([]byte(raw), &envelope); err != nil {
		t.Fatalf("envelope: %v: %s", err, raw)
	}
	var result map[string]any
	if err := json.Unmarshal(envelope.Result, &result); err != nil {
		t.Fatalf("result: %v: %s", err, envelope.Result)
	}
	return result
}

// The diagnostic resolve path projects each selected plugin's optional
// dependencies: the needy plugin's optional capability is filled here, so the
// report shows satisfied=true and the gain.
func TestOptionalDependenciesAreProjectedInTheDiagnosticResolve(t *testing.T) {
	binary, repo, root := buildOptionalProbe(t)
	writeOptionalFixture(t, root, true)
	code, raw := runOptionalCLI(t, binary, repo, root, "plugin-resolve", "-workspace", root, "-environment", "test", "-diagnostic-candidates")
	if code != 1 {
		t.Fatalf("diagnostic resolve exit=%d: %s", code, raw)
	}
	result := optionalResultJSON(t, raw)
	rawOptional, ok := result["optionalDependencies"]
	if !ok {
		t.Fatalf("optionalDependencies field is missing: %s", envelopeOf(t, raw))
	}
	optional, ok := rawOptional.([]any)
	if !ok || len(optional) != 1 {
		t.Fatalf("one report expected: %s", envelopeOf(t, raw))
	}
	first, _ := optional[0].(map[string]any)
	entries, ok := first["optional"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("one optional dependency entry expected: %s", envelopeOf(t, raw))
	}
	entry, _ := entries[0].(map[string]any)
	if entry["satisfied"] != true {
		t.Fatalf("the optional dependency must be satisfied here: %s", envelopeOf(t, raw))
	}
	if entry["chosen"] != "tei.opt.provider" {
		t.Fatalf("the chosen provider must be named: %s", envelopeOf(t, raw))
	}
	gain, ok := entry["gain"].([]any)
	if !ok || len(gain) == 0 {
		t.Fatalf("the gain must be named: %s", envelopeOf(t, raw))
	}
}

// Without the provider the same optional dependency is unfilled: satisfied=false
// and no chosen. The resolve still succeeds, because an unfilled optional
// dependency is not an error.
func TestOptionalDependenciesAreVisibleWhenUnfilled(t *testing.T) {
	binary, repo, root := buildOptionalProbe(t)
	writeOptionalFixture(t, root, false)
	code, raw := runOptionalCLI(t, binary, repo, root, "plugin-resolve", "-workspace", root, "-environment", "test", "-diagnostic-candidates")
	if code != 1 {
		t.Fatalf("diagnostic resolve exit=%d: %s", code, raw)
	}
	result := optionalResultJSON(t, raw)
	rawOptional, ok := result["optionalDependencies"]
	if !ok {
		t.Fatalf("optionalDependencies field is missing: %s", envelopeOf(t, raw))
	}
	optional, _ := rawOptional.([]any)
	if len(optional) != 1 {
		t.Fatalf("one report expected: %s", envelopeOf(t, raw))
	}
	first, _ := optional[0].(map[string]any)
	entries, ok := first["optional"].([]any)
	if !ok || len(entries) != 1 {
		t.Fatalf("one optional dependency entry expected: %s", envelopeOf(t, raw))
	}
	entry, _ := entries[0].(map[string]any)
	if entry["satisfied"] != false {
		t.Fatalf("the optional dependency must be unfilled here: %s", envelopeOf(t, raw))
	}
	if entry["chosen"] != nil {
		t.Fatalf("no chosen must be named when unfilled: %s", envelopeOf(t, raw))
	}
}
