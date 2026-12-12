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
	"strings"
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
			for _, name := range []string{"go.mod", "go.sum"} {
				content, err := os.ReadFile(filepath.Join(dest, name))
				if err != nil || len(content) == 0 {
					t.Fatalf("published %s: %v", name, err)
				}
				digest := sha256.Sum256(content)
				found := false
				for _, file := range manifest.Files {
					if file.Path == name && file.SHA256 == hex.EncodeToString(digest[:]) {
						found = true
					}
				}
				if !found {
					t.Fatalf("manifest does not identify %s", name)
				}
			}
			// Hand off only the published members, preserving their relative
			// paths and checking their bytes independently. The receiving
			// project is outside both the checkout and the publication.
			received := t.TempDir()
			for _, file := range manifest.Files {
				content := readGenerationFile(t, dest, file.Path)
				digest := sha256.Sum256(content)
				if hex.EncodeToString(digest[:]) != file.SHA256 {
					t.Fatalf("published member %s differs from its manifest", file.Path)
				}
				path := filepath.Join(received, filepath.FromSlash(file.Path))
				if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, content, 0o600); err != nil {
					t.Fatal(err)
				}
			}
			// A successful build does not rule out an unused replace directive.
			// Inspect the published module itself with Go's module parser.
			env := append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
			inspect := exec.Command("go", "mod", "edit", "-json")
			inspect.Dir, inspect.Env = received, env
			moduleJSON, err := inspect.Output()
			if err != nil {
				t.Fatalf("inspect the received module: %v", err)
			}
			var module struct {
				Module struct {
					Path string
				}
				Require []struct {
					Path string
				}
				Replace []json.RawMessage
			}
			if err := json.Unmarshal(moduleJSON, &module); err != nil {
				t.Fatal(err)
			}
			if module.Module.Path != "example.com/generated-reader" || len(module.Replace) != 0 {
				t.Fatalf("unexpected module path or replacement directives: %s", moduleJSON)
			}
			for _, req := range module.Require {
				if req.Path == "tei" || strings.HasPrefix(req.Path, "tei/") {
					t.Fatalf("received module requires TEI: %s", req.Path)
				}
			}
			// Inspect package dependencies separately from module directives
			// and the modules actually linked into the executable.
			list := exec.Command("go", "list", "-mod=readonly", "-deps", ".")
			list.Dir, list.Env = received, env
			deps, err := list.CombinedOutput()
			if err != nil {
				t.Fatalf("list received package dependencies: %v\n%s", err, deps)
			}
			for _, dep := range strings.Fields(string(deps)) {
				if dep == "tei" || strings.HasPrefix(dep, "tei/") {
					t.Fatalf("received application depends on a TEI package: %s", dep)
				}
			}
			// Rebuild without editing the module, using the prepared cache.
			rebuilt := filepath.Join(t.TempDir(), "reader-rebuilt")
			build := exec.Command("go", "build", "-mod=readonly", "-trimpath", "-o", rebuilt, ".")
			build.Dir = received
			build.Env = env
			if output, err := build.CombinedOutput(); err != nil {
				t.Fatalf("rebuild the published Reader: %v\n%s", err, output)
			}
			for _, file := range manifest.Files {
				content := readGenerationFile(t, received, file.Path)
				digest := sha256.Sum256(content)
				if hex.EncodeToString(digest[:]) != file.SHA256 {
					t.Fatalf("rebuild changed the received member %s", file.Path)
				}
			}
			for _, executable := range []string{binaryPath, rebuilt} {
				info, err := buildinfo.ReadFile(executable)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, dep := range info.Deps {
					if dep.Path == "github.com/jackc/pgx/v5" && dep.Version == "v5.9.2" && dep.Replace == nil {
						found = true
					}
				}
				if !found {
					t.Fatalf("%s does not use the expected PostgreSQL driver", executable)
				}
			}
		})
	}
}
