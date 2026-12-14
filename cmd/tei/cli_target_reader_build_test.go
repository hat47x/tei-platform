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

func TestTargetBuildsAtMostWithDeclaredReader(t *testing.T) {
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"),
		"implementations:\n  - operator: sales.at_most_price\n    use: tei.number.at-most\n")
	const rule = "sales.order_line.quantity_at_most_price"
	const doc = "```tei\nnamespace sales\n\n" +
		"operator sales.at_most_price:\n  takes value: number\n  takes limit: number\n\n" +
		"rule " + rule + ":\n" +
		"  sales.order_line.quantity is sales.at_most_price limit: sales.order_line.unit_price\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "at-most.tei.md"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "app")
	cmd := exec.Command(sharedCLIBinary(t), "target", "-workspace", root, "-out", dest,
		"-rule", rule, "-reader", declarationReaderID, "-module", "example.com/at-most-reader", "-build", "-no-checkout")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK ||
		envelope.Result.Reader != declarationReaderID || envelope.Result.BinaryPath != "target-app" {
		t.Fatalf("unexpected target result: %s (%v)", output, err)
	}
	const columns = `var screenAttributes = []string{"sales.order_line.quantity", "sales.order_line.unit_price"}`
	if app := readGenerationFile(t, dest, "app.go"); !strings.Contains(string(app), columns) {
		t.Fatalf("generated screen does not declare columns %s", columns)
	}
}

func TestTargetBuildsAtLeastWithDeclaredReader(t *testing.T) {
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"),
		"implementations:\n  - operator: sales.at_least_price\n    use: tei.number.at-least\n")
	const rule = "sales.order_line.quantity_at_least_price"
	const doc = "```tei\nnamespace sales\n\n" +
		"operator sales.at_least_price:\n  takes value: number\n  takes floor: number\n\n" +
		"rule " + rule + ":\n" +
		"  sales.order_line.quantity is sales.at_least_price floor: sales.order_line.unit_price\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "at-least.tei.md"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "app")
	cmd := exec.Command(sharedCLIBinary(t), "target", "-workspace", root, "-out", dest,
		"-rule", rule, "-reader", declarationReaderID, "-module", "example.com/at-least-reader", "-build", "-no-checkout")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK ||
		envelope.Result.Reader != declarationReaderID || envelope.Result.BinaryPath != "target-app" {
		t.Fatalf("unexpected target result: %s (%v)", output, err)
	}
	const columns = `var screenAttributes = []string{"sales.order_line.quantity", "sales.order_line.unit_price"}`
	if app := readGenerationFile(t, dest, "app.go"); !strings.Contains(string(app), columns) {
		t.Fatalf("generated screen does not declare columns %s", columns)
	}
}

// A distributed CLI must not depend on the source checkout or on another
// project's go.mod/go.sum two directories above its working directory.
func TestTargetBuildsPresenceWithDeclaredReader(t *testing.T) {
	root := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), root)
	addAuthoringManifestSections(t, filepath.Join(root, "tei.workspace.yaml"),
		"implementations:\n  - operator: sales.is_present\n    use: tei.presence.is-present\n")
	const rule = "sales.order_line.unit_price_present"
	const doc = "```tei\nnamespace sales\n\n" +
		"operator sales.is_present:\n  takes value: presence\n\n" +
		"rule " + rule + ":\n" +
		"  sales.order_line.unit_price is sales.is_present\n```\n"
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "presence.tei.md"), []byte(doc), 0o600); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(t.TempDir(), "app")
	cmd := exec.Command(sharedCLIBinary(t), "target", "-workspace", root, "-out", dest,
		"-rule", rule, "-reader", declarationReaderID, "-module", "example.com/presence-reader", "-build", "-no-checkout")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK ||
		envelope.Result.Reader != declarationReaderID || envelope.Result.BinaryPath != "target-app" {
		t.Fatalf("unexpected target result: %s (%v)", output, err)
	}
	const columns = `var screenAttributes = []string{"sales.order_line.unit_price"}`
	if app := readGenerationFile(t, dest, "app.go"); !strings.Contains(string(app), columns) {
		t.Fatalf("generated screen does not declare columns %s", columns)
	}
}

func TestTargetBuildsRequiredIfApplication(t *testing.T) {
	// The example Workspace is a real business model with one required-if rule
	// and no database, so the generated application runs in record mode.
	root := filepath.Join("..", "..", "examples", "dispatch-reasons")
	const rule = "dispatch.shipment.hold_reason_required"
	dest := filepath.Join(t.TempDir(), "app")
	cmd := exec.Command(sharedCLIBinary(t), "target", "-workspace", root, "-out", dest,
		"-rule", rule, "-module", "example.com/required-if-run", "-build", "-no-checkout")
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(output, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath != "target-app" {
		t.Fatalf("unexpected target result: %s (%v)", output, err)
	}
	if len(envelope.Result.Rules) != 1 || envelope.Result.Rules[0].ID != rule {
		t.Fatalf("unexpected lowered rules: %s", output)
	}
	if file := readGenerationFile(t, dest, "hold_reason_required_required_if.go"); len(file) == 0 {
		t.Fatal("the required-if rule file was not generated")
	}
}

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
			if envelope.Result.Closure == nil {
				t.Fatal("reader build did not record its verified closure")
			}
			closureRaw, err := os.ReadFile(filepath.Join(dest, "build-closure.json"))
			if err != nil {
				t.Fatalf("reader build published no closure: %v", err)
			}
			var recorded struct {
				Modules []struct {
					Path    string `json:"path"`
					Version string `json:"version"`
					Sum     string `json:"sum"`
					GoMod   string `json:"goMod"`
				} `json:"modules"`
				ModuleVerification string `json:"moduleVerification"`
			}
			if err := json.Unmarshal(closureRaw, &recorded); err != nil {
				t.Fatal(err)
			}
			if len(recorded.Modules) == 0 || recorded.ModuleVerification == "" {
				t.Fatalf("the reader closure names no verified module: %s", closureRaw)
			}
			for _, module := range recorded.Modules {
				if module.Path == "" || module.Version == "" || (module.Sum == "" && module.GoMod == "") {
					t.Fatalf("module %+v has no identity: %s", module, closureRaw)
				}
			}
			if slices.Contains(envelope.Result.Warnings, "build closure not recorded for the generated reader; external module closure is not verified") {
				t.Fatal("reader build still reports its closure as unverified")
			}
			if envelope.Result.ClosureStatus != "recorded" {
				t.Fatalf("closureStatus=%q", envelope.Result.ClosureStatus)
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
