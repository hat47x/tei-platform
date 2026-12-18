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
)

// #8509: the accepted-flag table is the one source of "which flags this
// command reads", so it is checked right after Parse for every command. The
// plugin commands carry a row but dispatch before the shared guard further
// down, so a recognized flag outside their row used to be dropped instead of
// refused: measured on main 47616f87b3, `plugin-catalog-search -workspace ws
// -signature x` and `-out x` both exited 0 and read nothing.
//
// The expected list is derived from the table, not hand written: every plugin
// command whose row accepts -workspace is exercised, and `-out` is refused
// because no plugin row accepts it although the shared FlagSet defines it.
func TestPluginCommandsRefuseFlagsOutsideTheirAcceptedRow(t *testing.T) {
	binary := sharedCLIBinary(t)
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: cli_flags\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/empty.tei", "namespace sales\n")

	const unrelated = "out"
	var commands []string
	for command, allowed := range selectedReadOnlyFlagAllowlist {
		if !strings.HasPrefix(command, "plugin-") {
			continue
		}
		hasWorkspace, hasUnrelated := false, false
		for _, name := range allowed {
			switch name {
			case "workspace":
				hasWorkspace = true
			case unrelated:
				hasUnrelated = true
			}
		}
		if hasWorkspace && !hasUnrelated {
			commands = append(commands, command)
		}
	}
	if len(commands) == 0 {
		t.Fatal("no plugin command row accepts -workspace; the probe lost its subject")
	}

	run := func(args ...string) (int, string, string) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		code := 0
		if err := cmd.Run(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) {
				t.Fatalf("CLI execution: %v", err)
			}
			code = exit.ExitCode()
		}
		return code, stdout.String(), stderr.String()
	}

	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			outPath := filepath.Join(t.TempDir(), "refused.json")
			code, stdout, stderr := run(command, "-workspace", root, "-"+unrelated, outPath)
			if code != 2 {
				t.Fatalf("%s accepted -%s: exit=%d stdout=%q stderr=%q", command, unrelated, code, stdout, stderr)
			}
			combined := stdout + stderr
			if !strings.Contains(combined, "-"+unrelated) {
				t.Fatalf("%s refused without naming -%s: stdout=%q stderr=%q", command, unrelated, stdout, stderr)
			}
			// A refusal must not create the file the caller asked for.
			if _, err := os.Stat(outPath); err == nil {
				t.Fatalf("%s wrote %s although it refused the flag", command, outPath)
			}
			// An envelope command reports the same code every other argument
			// error carries; a text command keeps stdout empty (#4165).
			if strings.TrimSpace(stdout) == "" {
				return
			}
			var envelope struct {
				OK    bool `json:"ok"`
				Error *struct {
					Code string `json:"code"`
				} `json:"error"`
			}
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatalf("%s stdout is neither empty nor one envelope: %v (%q)", command, err, stdout)
			}
			if envelope.OK {
				t.Fatalf("%s reported ok despite refusing -%s: %q", command, unrelated, stdout)
			}
			if envelope.Error == nil || envelope.Error.Code != "INVALID_ARGUMENT" {
				t.Fatalf("%s refusal code=%+v, want INVALID_ARGUMENT: %q", command, envelope.Error, stdout)
			}
		})
	}
}

// The check runs before an early dispatch reads its input, so an unreadable
// file cannot replace the argument error with a load error (#8509 acceptance).
func TestEarlyDispatchReportsTheUnacceptedFlagBeforeReadingItsInput(t *testing.T) {
	binary := sharedCLIBinary(t)
	root := t.TempDir()
	writeWorkspaceFile(t, root, "tei.workspace.yaml", "workspace: cli_flags\nformatVersion: 1\nsources:\n  - semantic\n")
	writeWorkspaceFile(t, root, "semantic/sales/empty.tei", "namespace sales\n")

	missing := filepath.Join(t.TempDir(), "absent-package.json")
	outPath := filepath.Join(t.TempDir(), "refused.json")
	cmd := exec.Command(binary,
		"plugin-package-switch",
		"-current", missing, "-target", missing,
		"-workspace", root, "-environment", "development",
		"-out", outPath,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	code := 0
	if err := cmd.Run(); err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatalf("CLI execution: %v", err)
		}
		code = exit.ExitCode()
	}
	if code != 2 {
		t.Fatalf("exit=%d, want the argument refusal (2): stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	// The argument error must win, not INPUT_LOAD_FAILED for the absent file.
	if strings.Contains(stdout.String()+stderr.String(), "-current") {
		t.Fatalf("the absent input file was reported before the unaccepted flag: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if !strings.Contains(stdout.String()+stderr.String(), "-out") {
		t.Fatalf("the refusal did not name -out: stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if _, err := os.Stat(outPath); err == nil {
		t.Fatalf("wrote %s although it refused the flag", outPath)
	}
}
