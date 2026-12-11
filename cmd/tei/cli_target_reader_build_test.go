package main

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

// A distributed CLI must not depend on the source checkout or on another
// project's go.mod/go.sum two directories above its working directory.
func TestTargetReaderBuildDoesNotReadTheWorkingDirectoryModule(t *testing.T) {
	workspace, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	binary := sharedCLIBinary(t)
	root := t.TempDir()
	for _, tc := range []struct {
		name    string
		foreign bool
	}{
		{name: "no-module"},
		{name: "foreign-module", foreign: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			project := filepath.Join(root, tc.name)
			cwd := filepath.Join(project, "one", "two")
			if err := os.MkdirAll(cwd, 0o700); err != nil {
				t.Fatal(err)
			}
			if tc.foreign {
				if err := os.WriteFile(filepath.Join(project, "go.mod"), []byte("module example.com/unrelated\n"), 0o600); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(project, "go.sum"), []byte("unrelated checksums\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			dest := filepath.Join(project, "published")
			cmd := exec.Command(binary, "target", "-workspace", workspace, "-out", dest,
				"-rule", "sales.order_line.quantity_positive", "-reader", declarationReaderID,
				"-module", "example.com/generated-reader", "-build", "-no-checkout")
			cmd.Dir = cwd
			output, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("build from %s: %v\n%s", tc.name, err, output)
			}
			var envelope targetEnvelope
			if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK || envelope.Result.Reader != declarationReaderID || envelope.Result.BinaryPath != "target-app" {
				t.Fatalf("unexpected target result: %s (%v)", output, err)
			}
			if envelope.Result.Closure != nil {
				t.Fatal("reader build claimed an external module closure")
			}
			if _, err := os.Stat(filepath.Join(dest, "build-closure.json")); !os.IsNotExist(err) {
				t.Fatalf("reader build published an unverified closure: %v", err)
			}
			if !slices.Contains(envelope.Result.Warnings, "build closure not recorded for the generated reader; external module closure is not verified") {
				t.Fatal("reader build did not report its unverified closure")
			}
			binaryPath := filepath.Join(dest, "target-app")
			raw, err := os.ReadFile(binaryPath)
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256(raw)
			wantDigest := hex.EncodeToString(sum[:])
			var manifest struct {
				Files []struct {
					Path   string `json:"path"`
					SHA256 string `json:"sha256"`
				} `json:"files"`
			}
			manifestRaw, err := os.ReadFile(filepath.Join(dest, "codegen-manifest.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(manifestRaw, &manifest); err != nil {
				t.Fatal(err)
			}
			found := false
			for _, file := range manifest.Files {
				if file.Path == "target-app" && file.SHA256 == wantDigest {
					found = true
				}
			}
			if !found || envelope.Result.BinaryDigest != "sha256:"+wantDigest {
				t.Fatal("manifest or CLI result does not identify the published executable")
			}
			info, err := buildinfo.ReadFile(binaryPath)
			if err != nil {
				t.Fatal(err)
			}
			for _, dep := range info.Deps {
				if dep.Path == "github.com/jackc/pgx/v5" && dep.Version == "v5.9.2" && dep.Replace == nil {
					return
				}
			}
			t.Fatal("generated reader does not use the expected PostgreSQL driver")
		})
	}
}
