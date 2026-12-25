package procgenerator_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/conformance"
	"tei/internal/codegen/conformance/procgenerator"
)

// fixtureRoot is this package's testdata directory, which holds the customer
// generator sources. They are copied into a temporary module and built there;
// nothing in the repository compiles them as part of the product.
func fixtureRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	return filepath.Join(filepath.Dir(thisFile), "..", "testdata")
}

// casesRoot is the repository's customer-generator case tree.
func casesRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	return filepath.Join(filepath.Dir(thisFile), "..", "..", "..", "..", "conformance", "customer-generator", "cases")
}

// buildCustomerGenerator copies one fixture into a temporary module, writes its
// own go.mod, and builds the generator there. The module path is the customer's
// and the build does not import TEI.
func buildCustomerGenerator(t *testing.T, fixture string) string {
	t.Helper()
	source := filepath.Join(fixtureRoot(t), fixture)
	dir := t.TempDir()
	for _, name := range []string{"main.go", "generator.json"} {
		raw, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatalf("read the fixture's %s: %v", name, err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	goMod := "module example.org/customer-generator\n\ngo 1.26.12\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "generator")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-o", binary, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=-mod=readonly")
	output, err := build.CombinedOutput()
	if err != nil {
		t.Fatalf("the customer's generator did not build: %v\n%s", err, output)
	}
	return binary
}

// describe renders one case per line so a failure names every case.
func describe(report conformance.Report) string {
	var lines []string
	for _, one := range report.Cases {
		var statuses []string
		for name, result := range one.Checks {
			statuses = append(statuses, name+"="+result.Status+": "+result.Detail)
		}
		lines = append(lines, fmt.Sprintf("%s pass=%v %s", one.Dir, one.Pass, strings.Join(statuses, " | ")))
	}
	return strings.Join(lines, "\n")
}

// TestTheCustomerGeneratorIsItsOwnModule pins the independence the plugin
// contract needs: the generator is built in a module of its own and its
// dependency list holds no TEI package.
func TestTheCustomerGeneratorIsItsOwnModule(t *testing.T) {
	binary := buildCustomerGenerator(t, "customer-generator")
	manifest, err := procgenerator.ReadManifest(binary)
	if err != nil {
		t.Fatalf("read the generator manifest: %v", err)
	}
	if manifest.ID != "customer-line-amount" || manifest.Protocol != procgenerator.ProtocolProcess {
		t.Fatalf("manifest=%+v", manifest)
	}
	list := exec.Command("go", "list", "-mod=readonly", "-deps", ".")
	list.Dir = filepath.Dir(binary)
	list.Env = append(os.Environ(), "GOFLAGS=-mod=readonly")
	deps, err := list.CombinedOutput()
	if err != nil {
		t.Fatalf("list the customer's dependencies: %v\n%s", err, deps)
	}
	for _, line := range strings.Split(string(deps), "\n") {
		line = strings.TrimSpace(line)
		if line == "tei" || strings.HasPrefix(line, "tei/") {
			t.Fatalf("the customer's generator depends on the product module: %s", line)
		}
	}
	module := exec.Command("go", "list", "-m")
	module.Dir = filepath.Dir(binary)
	if out, err := module.CombinedOutput(); err != nil || strings.TrimSpace(string(out)) != "example.org/customer-generator" {
		t.Fatalf("module=%q err=%v", out, err)
	}
}

// TestTheKitKeepsCaseInputsWhenTheGeneratorEditsItsCopy proves the boundary the
// other way: the generator appends to the design file it receives, the adapter
// handed it a copy, and the case's own design bytes are unchanged after the run.
// The run still passes because the generator's actual output agrees; the
// property under test is that the case files were not reachable through the
// process protocol.
func TestTheKitKeepsCaseInputsWhenTheGeneratorEditsItsCopy(t *testing.T) {
	binary := buildCustomerGenerator(t, "customer-generator-intruding")
	manifest, err := procgenerator.ReadManifest(binary)
	if err != nil {
		t.Fatalf("read the manifest: %v", err)
	}
	adapter, err := procgenerator.New(binary, manifest)
	if err != nil {
		t.Fatalf("open the adapter: %v", err)
	}
	designPath := filepath.Join(casesRoot(t), "001-line-amount", "design.json")
	before, err := os.ReadFile(designPath)
	if err != nil {
		t.Fatal(err)
	}
	report, err := conformance.RunDir(casesRoot(t), adapter)
	if err != nil {
		t.Fatalf("run the cases: %v", err)
	}
	if !report.Pass {
		t.Fatalf("the hostile generator's cases did not pass, so this fixture does not show the copy:\n%s", describe(report))
	}
	after, err := os.ReadFile(designPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Fatalf("the generator changed the case's own design file")
	}
}

// TestTheKitRunsACustomerOwnedGenerator is the point of the plugin contract:
// the kit executes a generator it does not own, judges its cases, and records
// that the formatting check did not apply because the output is not Go.
func TestTheKitRunsACustomerOwnedGenerator(t *testing.T) {
	binary := buildCustomerGenerator(t, "customer-generator")
	manifest, err := procgenerator.ReadManifest(binary)
	if err != nil {
		t.Fatalf("read the manifest: %v", err)
	}
	adapter, err := procgenerator.New(binary, manifest)
	if err != nil {
		t.Fatalf("open the adapter: %v", err)
	}
	if got, want := adapter.ID(), manifest.ID; got != want {
		t.Fatalf("adapter ID=%q, want %q", got, want)
	}
	report, err := conformance.RunDir(casesRoot(t), adapter)
	if err != nil {
		t.Fatalf("run the cases: %v", err)
	}
	if len(report.Cases) != 2 {
		t.Fatalf("ran %d cases, want 2:\n%s", len(report.Cases), describe(report))
	}
	if !report.Pass {
		t.Fatalf("the customer generator's cases did not pass:\n%s", describe(report))
	}
	for _, one := range report.Cases {
		for check, result := range one.Checks {
			if check == conformance.CheckFormatting {
				if result.Status != conformance.StatusNotApplicable {
					t.Fatalf("%s formatting=%s, want not-applicable: %s", one.Dir, result.Status, result.Detail)
				}
				continue
			}
			if result.Status != conformance.StatusPass {
				t.Fatalf("%s reports %s=%s: %s", one.Dir, check, result.Status, result.Detail)
			}
		}
	}
}

// TestTheKitRefusesADisagreeingCustomerGenerator is the negative control for
// the output check: the same design, different bytes.
func TestTheKitRefusesADisagreeingCustomerGenerator(t *testing.T) {
	binary := buildCustomerGenerator(t, "customer-generator-disagreeing")
	manifest, err := procgenerator.ReadManifest(binary)
	if err != nil {
		t.Fatalf("read the manifest: %v", err)
	}
	adapter, err := procgenerator.New(binary, manifest)
	if err != nil {
		t.Fatalf("open the adapter: %v", err)
	}
	report, err := conformance.RunDir(casesRoot(t), adapter)
	if err != nil {
		t.Fatalf("run the cases: %v", err)
	}
	if report.Pass {
		t.Fatalf("a generator whose bytes disagree with the case passed:\n%s", describe(report))
	}
	failed := false
	for _, one := range report.Cases {
		if result, ok := one.Checks[conformance.CheckOutput]; ok && result.Status == conformance.StatusFail {
			failed = true
			if !strings.Contains(result.Detail, "customer_rules.txt") {
				t.Fatalf("the output failure does not name the file: %s", result.Detail)
			}
		}
	}
	if !failed {
		t.Fatalf("no case reported an output failure:\n%s", describe(report))
	}
}

// TestTheAdapterRefusesAReceiptThatDoesNotNameEveryFile pins the receipt
// boundary: the directory and the receipt must agree, so a generator cannot
// write files a caller never sees named.
func TestTheAdapterRefusesAReceiptThatDoesNotNameEveryFile(t *testing.T) {
	binary := buildCustomerGenerator(t, "customer-generator-extra-file")
	manifest, err := procgenerator.ReadManifest(binary)
	if err != nil {
		t.Fatalf("read the manifest: %v", err)
	}
	adapter, err := procgenerator.New(binary, manifest)
	if err != nil {
		t.Fatalf("open the adapter: %v", err)
	}
	design, err := os.ReadFile(filepath.Join(casesRoot(t), "001-line-amount", "design.json"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = adapter.Generate(design)
	if err == nil || !strings.Contains(err.Error(), "receipt does not name") {
		t.Fatalf("an unnamed file was accepted: %v", err)
	}
}
