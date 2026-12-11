package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// `loadPluginTrustMaterial` writes a refused-material envelope itself and
// returns that envelope's exit code with a nil error. The verify and plan
// callers branch on the code (`if code != 0`); adoption branched on the error
// instead, so the refusal envelope was followed by a successful report and the
// process exited 0. A caller reading stdout got two JSON documents and a
// success status for a refused question.
//
// These tests pin the three observable facts that bug broke: one document,
// a non-zero exit, and the argument error in the envelope.
func TestAdoptionWithTrustMaterialButNoSignatureRefusesOnce(t *testing.T) {
	binary := sharedCLIBinary(t)
	packagePath := materializeFirstPluginExample(t)

	run := func(args ...string) (stdout string, code int) {
		t.Helper()
		cmd := exec.Command(binary, args...)
		var out, errOut bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errOut
		err := cmd.Run()
		exit := 0
		if err != nil {
			var exitErr *exec.ExitError
			if !errors.As(err, &exitErr) {
				t.Fatalf("%v: %v", args, err)
			}
			exit = exitErr.ExitCode()
		}
		return out.String(), exit
	}

	trustedKey := "publisher.example=" + strings.Repeat("11", 32)
	// All three trust materials share the same guard, so all three must refuse
	// once in the same shape. The measured runs before the fix showed two
	// documents and exit 0 for -trusted-key; the other two are pinned here so a
	// later guard change cannot regress just one of them.
	for _, test := range []struct {
		name string
		args []string
	}{
		{"trusted-key", []string{"-trusted-key", trustedKey}},
		{"trusted-keys", []string{"-trusted-keys", "missing-trust-directory.json"}},
		{"revocations", []string{"-revocations", "missing-revocation-list.json"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := []string{"plugin-package-adoption",
				"-package", packagePath,
				"-workspace", filepath.Join("..", "..", "reference", "workspace"),
				"-environment", "development"}
			args = append(args, test.args...)
			stdout, code := run(args...)

			if code == 0 {
				t.Fatalf("a refused trust material must not exit 0; stdout=%q", stdout)
			}
			if code != 2 {
				t.Fatalf("exit=%d, want 2 (argument error): stdout=%q", code, stdout)
			}

			// Exactly one JSON document: a second Decode must report EOF, not
			// another envelope. Before the fix adoption printed the refusal and
			// then the report.
			dec := json.NewDecoder(strings.NewReader(stdout))
			var first map[string]any
			if err := dec.Decode(&first); err != nil {
				t.Fatalf("decode first document: %v: %q", err, stdout)
			}
			var second map[string]any
			if err := dec.Decode(&second); !errors.Is(err, io.EOF) {
				t.Fatalf("stdout holds more than one document (second decode err=%v): %q", err, stdout)
			}

			if first["ok"] != false {
				t.Fatalf("ok=%v, want false: %q", first["ok"], stdout)
			}
			errs, _ := first["error"].(map[string]any)
			if errs["code"] != "INVALID_ARGUMENT" {
				t.Fatalf("code=%v, want INVALID_ARGUMENT: %q", errs["code"], stdout)
			}
			message, _ := errs["message"].(string)
			if !strings.Contains(message, "requires -signature") {
				t.Fatalf("message=%q, want the -signature requirement", message)
			}
		})
	}
}

// The fix must not touch the path where nothing was asked: adoption without
// trust material still reports and exits 0.
func TestAdoptionWithoutTrustMaterialStillReports(t *testing.T) {
	binary := sharedCLIBinary(t)
	packagePath := materializeFirstPluginExample(t)

	cmd := exec.Command(binary, "plugin-package-adoption",
		"-package", packagePath,
		"-workspace", filepath.Join("..", "..", "reference", "workspace"),
		"-environment", "development")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		t.Fatalf("adoption without trust material: %v: %q", err, out.String())
	}
	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v: %q", err, out.String())
	}
	if envelope["ok"] != true {
		t.Fatalf("ok=%v, want true: %q", envelope["ok"], out.String())
	}
}

// materializeFirstPluginExample builds one SB-1 package the way the example
// README does, so the trust-material guard has a real package to read.
func materializeFirstPluginExample(t *testing.T) string {
	t.Helper()
	binary := sharedCLIBinary(t)
	example := filepath.Join("..", "..", "examples", "first-plugin")
	out := filepath.Join(t.TempDir(), "tei-memo-store-package.json")
	cmd := exec.Command(binary, "plugin-package-materialize",
		"-build-intent", filepath.Join(example, "build-intent.json"),
		"-build-catalog", filepath.Join(example, "build-catalog.json"),
		"-out", out)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("materialize: %v: stderr=%q stdout=%q", err, stderr.String(), stdout.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("materialized package: %v", err)
	}
	return out
}
