package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

// TestDeclaredModeAgreesAcrossWorkspaceAndWorld pins that the declared
// (-plugin) mode reads the same declaration whichever catalog input is used.
//
// The three commands accept exactly one of -workspace and -world. The workspace
// path loads the sources; the world path reads a normalized M0 IR JSON that was
// produced from a workspace earlier. If the two disagreed on the declaration's
// identity, a reader could get different closures for the same plugin depending
// on which flag they happened to pass. This test measured that they agree, and
// keeps it that way (P0-3, #951).
//
// The Expected is independent of the implementation: it compares the two runs
// against each other, so a change that makes either path pick a different
// declaration, version or fingerprint fails here even if each path is
// internally consistent.
func TestDeclaredModeAgreesAcrossWorkspaceAndWorld(t *testing.T) {
	binary := sharedCLIBinary(t)
	workspaceDir := filepath.Join(t.TempDir(), "workspace")
	write := func(relative, content string) {
		t.Helper()
		path := filepath.Join(workspaceDir, relative)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("tei.workspace.yaml", "workspace: world_agreement\nformatVersion: 1\nsources:\n  - plugins\n")
	write("plugins/provider/1.4.0/plugin.tei", `plugin tei.clock.provider v1.4.0 {
    runtime builtin

    provides database-provider database.clock {
        provider clock
    }
}
`)
	write("plugins/consumer/1.0.0/plugin.tei", `plugin tei.clock.consumer v1.0.0 {
    runtime builtin
    requires plugin tei.clock.provider ^1

    provides evidence-provider clock.consumer {
        evidence clock-health
    }
}
`)

	run := func(wantExit int, args ...string) []byte {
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
		if got != wantExit {
			t.Fatalf("argv=%q exit=%d want=%d stdout=%q stderr=%q",
				args, got, wantExit, stdout.String(), stderr.String())
		}
		if stderr.Len() > 0 {
			t.Fatalf("argv=%q wrote stderr on the envelope path: %q", args, stderr.String())
		}
		return stdout.Bytes()
	}

	// Produce the normalized world JSON from the same workspace.
	worldPath := filepath.Join(t.TempDir(), "world.json")
	worldRaw := run(0, "world", "-workspace", workspaceDir)
	if err := os.WriteFile(worldPath, worldRaw, 0o644); err != nil {
		t.Fatal(err)
	}

	// declaredIdentity reads the identity fields a declared-mode answer reports.
	declaredIdentity := func(envelopeBytes []byte) (source, id, version, fingerprint string) {
		t.Helper()
		var envelope cliResultEnvelope
		if err := json.Unmarshal(envelopeBytes, &envelope); err != nil {
			t.Fatalf("not envelope JSON: %v", err)
		}
		if !envelope.OK || envelope.Result == nil {
			t.Fatalf("declared mode must answer: %+v", envelope)
		}
		var shape struct {
			Source         string `json:"source"`
			DeclaredPlugin *struct {
				ID          string `json:"id"`
				Version     string `json:"version"`
				Fingerprint string `json:"fingerprint"`
			} `json:"declaredPlugin"`
		}
		if err := reMarshal(envelope.Result, &shape); err != nil {
			t.Fatal(err)
		}
		if shape.Source != "declared-plugin" {
			t.Fatalf("source=%q want declared-plugin", shape.Source)
		}
		if shape.DeclaredPlugin == nil {
			t.Fatal("declared mode must name the declaration it walked")
		}
		return shape.Source, shape.DeclaredPlugin.ID, shape.DeclaredPlugin.Version, shape.DeclaredPlugin.Fingerprint
	}

	for _, command := range []string{
		"plugin-dependency-closure",
		"plugin-dependency-coupling",
		"plugin-candidate-set",
	} {
		fromWorkspace := run(0, command, "-workspace", workspaceDir, "-plugin", "tei.clock.consumer")
		fromWorld := run(0, command, "-world", worldPath, "-plugin", "tei.clock.consumer")

		sourceWS, idWS, versionWS, fpWS := declaredIdentity(fromWorkspace)
		sourceW, idW, versionW, fpW := declaredIdentity(fromWorld)

		if sourceWS != sourceW || idWS != idW || versionWS != versionW || fpWS != fpW {
			t.Errorf("%s disagrees between -workspace and -world: workspace=(%s,%s,%s,%s) world=(%s,%s,%s,%s)",
				command, sourceWS, idWS, versionWS, fpWS, sourceW, idW, versionW, fpW)
		}
		// The identity must be the plugin actually asked for, not merely equal
		// across the two paths.
		if idWS != "tei.clock.consumer" || versionWS != "1.0.0" {
			t.Errorf("%s identity=(%s@%s) want tei.clock.consumer@1.0.0", command, idWS, versionWS)
		}
		if fpWS == "" {
			t.Errorf("%s must report a fingerprint so a reader can recompute it", command)
		}
	}

	// Both inputs cannot be given at once: they are alternatives, and passing
	// both must be refused rather than silently preferred.
	run(2, "plugin-dependency-closure", "-workspace", workspaceDir, "-world", worldPath, "-plugin", "tei.clock.consumer")
}
