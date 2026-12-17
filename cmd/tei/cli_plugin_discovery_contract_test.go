package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func runPluginDiscovery(t *testing.T, wantExit int, args ...string) cliResultEnvelope {
	t.Helper()
	got := runCLIProcessWithStreams(t, sharedCLIBinary(t), args...)
	if got.code != wantExit || got.stderr != "" {
		t.Fatalf("%q: exit=%d want=%d stdout=%q stderr=%q", args, got.code, wantExit, got.stdout, got.stderr)
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil {
		t.Fatalf("%q: invalid envelope: %v\n%s", args, err, got.stdout)
	}
	return envelope
}

func TestPluginDiscoveryRejectsUnknownVocabulary(t *testing.T) {
	example := filepath.Join("..", "..", "examples", "first-plugin")
	packagePath := filepath.Join(t.TempDir(), "memo.sb1")
	if report := runPluginDiscovery(t, 0, "plugin-package-materialize", "-out", packagePath,
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json")); !report.OK {
		t.Fatalf("materialize fixture: %+v", report)
	}
	// Use the public contract's literal vocabularies, not the implementation's
	// constants. Unsupported input is different from a valid empty result.
	kinds := "deployment-executor, observation-provider, evidence-provider, database-provider, contract-query-executor, migration-provider, editor-intelligence"
	for _, tc := range []struct {
		name     string
		args     []string
		rejected string
		accepted string
	}{
		{"search capability", []string{"plugin-catalog-search", "-capability-kind", "operator"}, "operator", kinds},
		{"search runtime", []string{"plugin-catalog-search", "-runtime", "wasm"}, "wasm", "builtin, process"},
		{"search permission", []string{"plugin-catalog-search", "-permission-kind", "x"}, "x", "filesystem, network, secret"},
		{"candidate capability", []string{"plugin-candidate-set", "-package", packagePath, "-capability-kind", "operator", "-capability-id", "database.memo"}, "operator", kinds},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := runPluginDiscovery(t, 2, append(tc.args, "-workspace", example)...)
			if got.OK || got.Result != nil || got.Error == nil || got.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("wanted INVALID_ARGUMENT without a result, got %+v", got)
			}
			if !strings.Contains(got.Error.Message, `"`+tc.rejected+`"`) || !strings.HasSuffix(got.Error.Message, tc.accepted) {
				t.Fatalf("diagnostic must name the unknown input and the accepted words: %q", got.Error.Message)
			}
		})
	}
	valid := runPluginDiscovery(t, 0, "plugin-catalog-search", "-workspace", example,
		"-capability-kind", "database-provider", "-plugin", "tei.absent")
	var search struct {
		Matches      json.RawMessage `json:"matches"`
		TotalMatched *int            `json:"totalMatched"`
	}
	if err := reMarshal(valid.Result, &search); err != nil || !valid.OK || string(search.Matches) != "[]" || search.TotalMatched == nil || *search.TotalMatched != 0 {
		t.Fatalf("valid empty search: %+v (%v)", valid, err)
	}
	candidate := runPluginDiscovery(t, 0, "plugin-candidate-set", "-workspace", example,
		"-package", packagePath, "-capability-kind", "database-provider", "-capability-id", "database.absent")
	var report struct {
		Missing []string `json:"missingRequirements"`
	}
	if err := reMarshal(candidate.Result, &report); err != nil || !candidate.OK || len(report.Missing) != 1 || report.Missing[0] != "database-provider database.absent" {
		t.Fatalf("valid unprovided capability: %+v (%v)", candidate, err)
	}
}

func TestPluginResolveEmptySelectionIsACompleteAnswer(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"), []byte("workspace: empty_selection\nformatVersion: 1\nsources:\n  - environments\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, "environments", "minimal")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "environment.tei"), []byte("environment minimal {\n}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// The environment selects nothing. This is a successful, observed empty set,
	// not an incomplete inventory scan or a failed resolver.
	lockPath := filepath.Join(root, "empty-lock.json")
	if err := os.WriteFile(lockPath, []byte(`{"formatVersion":2,"environments":[{"environment":"minimal","plugins":[]}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		args []string
	}{
		{name: "current declarations"},
		{name: "supplied lock", args: []string{"-plugin-lock", lockPath}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			args := []string{"plugin-resolve", "-workspace", root, "-environment", "minimal"}
			got := runPluginDiscovery(t, 0, append(args, tc.args...)...)
			var payload struct {
				Environment string          `json:"environment"`
				Plugins     json.RawMessage `json:"plugins"`
				Resolver    json.RawMessage `json:"resolver"`
			}
			if err := reMarshal(got.Result, &payload); err != nil || !got.OK || payload.Environment != "minimal" ||
				string(payload.Plugins) != "[]" || string(payload.Resolver) != `{"resolved":true}` {
				t.Fatalf("empty resolution must be plugins:[] with no refusal or unobserved facts: %+v (%v)", got, err)
			}
		})
	}
}
