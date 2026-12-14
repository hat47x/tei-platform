package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/plugin"
)

// TestPluginCatalogSearchCLI pins the CLI boundary of `plugin-catalog-search`:
// the envelope, the selectors, the dropped-count accounting and the guarantee
// that a match is a declaration rather than a selection.
func TestPluginCatalogSearchCLI(t *testing.T) {
	binary := sharedCLIBinary(t)

	run := func(expectedCode int, args ...string) ([]byte, []byte) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		got := 0
		if err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			got = exit.ExitCode()
		}
		if got != expectedCode {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q", args, got, expectedCode, stdout.String(), stderr.String())
		}
		return stdout.Bytes(), stderr.Bytes()
	}

	// A Workspace with three plugins that differ in capability kind, provider and
	// runtime, so each selector has something to include and something to exclude.
	workspaceDir := filepath.Join(t.TempDir(), "workspace")
	write := func(relative, content string) {
		path := filepath.Join(workspaceDir, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: plugin_catalog_search\nformatVersion: 1\nsources:\n  - plugins\n  - environments\n")
	write("plugins/postgres/1.4.0/plugin.tei", `plugin tei.database.postgres v1.4.0 {
    runtime builtin

    provides database-provider database.postgres {
        provider postgres
        feature editor.sql_analysis
    }
}
`)
	write("plugins/oracle/2.0.0/plugin.tei", `plugin tei.database.oracle v2.0.0 {
    runtime process "oracle-provider"

    provides database-provider database.oracle {
        provider oracle
    }
}
`)
	write("plugins/executor/1.0.0/plugin.tei", `plugin tei.deployment.executor v1.0.0 {
    runtime builtin
    requires plugin tei.database.postgres ^1

    provides deployment-executor deployment.executor {
        action application-start
    }
}
`)
	write("environments/development/environment.tei", "environment development {\n}\n")

	decode := func(raw []byte) (cliResultEnvelope, plugin.CatalogSearch) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(raw, &envelope); err != nil {
			t.Fatalf("did not return envelope JSON: %v\n%s", err, raw)
		}
		if envelope.SchemaVersion != "tei.cli.plugin-catalog-search/v0" {
			t.Fatalf("schemaVersion=%q", envelope.SchemaVersion)
		}
		var report plugin.CatalogSearch
		if envelope.Result != nil {
			payload, err := json.Marshal(envelope.Result)
			if err != nil {
				t.Fatalf("re-encode result: %v", err)
			}
			if err := json.Unmarshal(payload, &report); err != nil {
				t.Fatalf("result is not a catalog search: %v", err)
			}
		}
		return envelope, report
	}

	// Unfiltered: the whole catalog.
	stdout, stderr := run(0, "plugin-catalog-search", "-workspace", workspaceDir)
	if len(stderr) != 0 {
		t.Fatalf("stderr in the envelope path: %q", stderr)
	}
	envelope, report := decode(stdout)
	if !envelope.OK {
		t.Fatalf("unexpected envelope: %+v", envelope)
	}
	if report.TotalMatched != 3 || report.CatalogSize != 3 {
		t.Fatalf("totalMatched=%d catalogSize=%d, want 3 and 3", report.TotalMatched, report.CatalogSize)
	}
	if len(report.NotEstablished) == 0 {
		t.Fatal("a catalog search must name what it does not claim")
	}

	// Filtered by capability kind: the two database providers.
	stdout, _ = run(0, "plugin-catalog-search", "-workspace", workspaceDir,
		"-capability-kind", string(plugin.CapabilityDatabaseProvider))
	_, byKind := decode(stdout)
	if byKind.TotalMatched != 2 {
		t.Fatalf("capability-kind matched %d, want 2", byKind.TotalMatched)
	}

	// Filtered by provider: one plugin, and its entry carries the declaration.
	stdout, _ = run(0, "plugin-catalog-search", "-workspace", workspaceDir,
		"-database-provider", "oracle")
	_, byProvider := decode(stdout)
	if byProvider.TotalMatched != 1 || byProvider.Matches[0].ID != "tei.database.oracle" {
		t.Fatalf("database-provider matched %+v", byProvider.Matches)
	}
	if byProvider.Matches[0].Runtime != string(plugin.RuntimeProcess) {
		t.Fatalf("runtime=%q", byProvider.Matches[0].Runtime)
	}

	// Filtered by dependency: the executor.
	stdout, _ = run(0, "plugin-catalog-search", "-workspace", workspaceDir,
		"-requires-plugin", "tei.database.postgres")
	_, byRequires := decode(stdout)
	if byRequires.TotalMatched != 1 || byRequires.Matches[0].ID != "tei.deployment.executor" {
		t.Fatalf("requires-plugin matched %+v", byRequires.Matches)
	}

	// A capped page keeps the real count and names what it dropped.
	stdout, _ = run(0, "plugin-catalog-search", "-workspace", workspaceDir, "-catalog-limit", "1")
	_, capped := decode(stdout)
	if len(capped.Matches) != 1 || capped.TotalMatched != 3 || capped.Omitted != 2 {
		t.Fatalf("capped page: matches=%d totalMatched=%d omitted=%d",
			len(capped.Matches), capped.TotalMatched, capped.Omitted)
	}

	// A selector that matches nothing is an empty successful result, not a
	// failure: the catalog did not move. The kind must be one the contract
	// accepts and this fixture simply does not declare — `evidence-provider` is
	// accepted and absent here. Using an unknown word for this case would
	// conflate "nothing declares it" with "that word is not a kind" (P0-3, #951).
	stdout, _ = run(0, "plugin-catalog-search", "-workspace", workspaceDir,
		"-capability-kind", string(plugin.CapabilityEvidenceProvider))
	envelope, none := decode(stdout)
	if !envelope.OK {
		t.Fatalf("an empty result must stay ok: %+v", envelope)
	}
	if none.TotalMatched != 0 || len(none.Matches) != 0 {
		t.Fatalf("unmatched selector returned %+v", none.Matches)
	}

	// A word outside the closed vocabulary is the other case: an input problem,
	// not an empty answer. Keeping the two apart is what lets a reader ask about
	// `operator` and learn that it is not a CapabilityKind, rather than concluding
	// that no operator plugin is declared.
	stdout, _ = run(2, "plugin-catalog-search", "-workspace", workspaceDir,
		"-capability-kind", "no-such-kind")
	envelope, _ = decode(stdout)
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("an unknown capability kind must be refused: %+v", envelope)
	}

	// Argument failures keep INVALID_ARGUMENT and exit 2.
	stdout, _ = run(2, "plugin-catalog-search")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("missing -workspace: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-catalog-search", "-workspace", workspaceDir, "extra")
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
		t.Fatalf("positional argument: %+v", envelope)
	}
	stdout, _ = run(2, "plugin-catalog-search", "-workspace", filepath.Join(t.TempDir(), "absent"))
	envelope, _ = decode(stdout)
	if envelope.Error == nil || envelope.Error.Code != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("missing workspace: %+v", envelope)
	}

	// `tei commands` advertises the command with the flags this test exercises.
	stdout, _ = run(0, "commands")
	var discovery struct {
		Commands []cliCommandRecord `json:"commands"`
	}
	if err := json.Unmarshal(stdout, &discovery); err != nil {
		t.Fatalf("commands JSON: %v", err)
	}
	found := false
	for _, record := range discovery.Commands {
		if record.Name != "plugin-catalog-search" {
			continue
		}
		found = true
		if record.SchemaVersion != "tei.cli.plugin-catalog-search/v0" {
			t.Fatalf("advertised schemaVersion=%q", record.SchemaVersion)
		}
		want := map[string]bool{
			"workspace": true, "world": true, "capability-kind": true,
			"database-provider": true, "requires-plugin": true, "catalog-limit": true,
		}
		for _, name := range append(append([]string{}, record.RequiredFlags...), record.OptionalFlags...) {
			delete(want, name)
		}
		if len(want) != 0 {
			t.Fatalf("advertised flags are missing %v (required=%v optional=%v)",
				want, record.RequiredFlags, record.OptionalFlags)
		}
	}
	if !found {
		t.Fatal("tei commands does not advertise plugin-catalog-search")
	}
	_ = strings.TrimSpace
}
