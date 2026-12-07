package targetgen_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/targetgen"
)

// The shipped reference Workspace is not a fixture: it is the Workspace the
// product's own examples and documentation use. Generating an application from
// it exercises the parts a test fixture does not — files no domain loader
// parses (a README beside a database), several source roots, and a Workspace
// that also declares Rules this generator does not lower.
//
// The answer table is derived from the rule text ("positive" means greater than
// zero) and from the record, not read back from the run.
func TestShippedReferenceWorkspaceBecomesARunnableApplication(t *testing.T) {
	repoRoot := repositoryRoot(t)
	workspaceRoot := filepath.Join(repoRoot, "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	const ruleID = "sales.order_line.quantity_positive"
	app, err := targetgen.Generate(targetgen.Options{Root: workspaceRoot, Rules: []string{ruleID}})
	if err != nil {
		t.Fatalf("generate from the shipped reference Workspace: %v", err)
	}
	if len(app.Rules) != 1 || app.Rules[0].ID != ruleID || app.Rules[0].Attribute != "sales.order_line.quantity" {
		t.Fatalf("selected rules %+v", app.Rules)
	}
	// The record names the artifact that actually declares the rule.
	if len(app.Input.Rules) != 1 {
		t.Fatalf("the input record has %d rules, want one", len(app.Input.Rules))
	}
	if pin := app.Input.Rules[0]; !strings.HasSuffix(pin.ArtifactPath, "semantic/sales/validation.tei") || pin.Subject.ID != ruleID {
		t.Fatalf("the input record names %+v", pin)
	}

	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/reference-app",
	})
	if err != nil {
		t.Fatalf("build the generated application: %v", err)
	}
	// The reference Workspace's generated application needs nothing outside the
	// standard library, and the closure says so.
	if len(built.Closure.Requirements) != 0 {
		t.Fatalf("the generated application required modules: %+v", built.Closure.Requirements)
	}
	if err := built.Closure.Validate(); err != nil {
		t.Fatalf("the build closure does not validate: %v", err)
	}

	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, trial := range []struct {
		why   string
		value string
		want  string
	}{
		{why: "a positive quantity satisfies the rule", value: "5", want: "satisfied"},
		{why: "zero does not satisfy a positive rule", value: "0", want: "not-satisfied"},
		{why: "a negative quantity does not satisfy it", value: "-3", want: "not-satisfied"},
		{why: "a value the record does not hold is undecided", value: "", want: "undecided"},
	} {
		t.Run(trial.why, func(t *testing.T) {
			got := runBuiltApplication(t, binary, trial.value)
			want := ruleID + ":" + trial.want + "\n"
			if got != want {
				t.Fatalf("the application answered %q, want %q", got, want)
			}
		})
	}
}

// The shipped reference Workspace also declares a rule about an integer. It
// used to be refused because the generator accepted only decimals, even
// though the semantic validator accepts every numeric type. The generated
// application must read the integer with the integer parser, so a value the
// type cannot carry is refused rather than rounded into the rule.
func TestTheShippedIntegerRuleBecomesARunnableApplication(t *testing.T) {
	repoRoot := repositoryRoot(t)
	workspaceRoot := filepath.Join(repoRoot, "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	const ruleID = "sales.order_line.line_number_positive"
	app, err := targetgen.Generate(targetgen.Options{Root: workspaceRoot, Rules: []string{ruleID}})
	if err != nil {
		t.Fatalf("generate the integer rule of the shipped reference Workspace: %v", err)
	}
	if len(app.Rules) != 1 || app.Rules[0].AttributeType != "std.integer" {
		t.Fatalf("selected rules %+v", app.Rules)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/reference-integer-app",
	})
	if err != nil {
		t.Fatalf("build the generated application: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, trial := range []struct {
		why   string
		value string
		want  string
	}{
		{why: "a positive line number satisfies the rule", value: "7", want: "satisfied"},
		{why: "zero does not satisfy a positive rule", value: "0", want: "not-satisfied"},
		{why: "a negative line number does not satisfy it", value: "-2", want: "not-satisfied"},
		{why: "a value the record does not hold is undecided", value: "", want: "undecided"},
		{why: "a fraction is not a line number", value: "1.5", want: "undecided"},
	} {
		t.Run(trial.why, func(t *testing.T) {
			got := runBuiltApplicationFor(t, binary, "sales.order_line.line_number", trial.value)
			want := ruleID + ":" + trial.want + "\n"
			if got != want {
				t.Fatalf("the application answered %q, want %q", got, want)
			}
		})
	}
}

// runBuiltApplicationFor runs the built application on a record holding value
// for the given attribute.
func runBuiltApplicationFor(t *testing.T, binary, attribute, value string) string {
	t.Helper()
	row := map[string]string{}
	if value != "" {
		row[attribute] = value
	}
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
	recordPath := filepath.Join(t.TempDir(), "record.json")
	// Write without a byte order mark: encoding/json does not accept one.
	if err := os.WriteFile(recordPath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(binary, recordPath)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("run the generated application: %v\n%s", err, output)
	}
	return string(output)
}

// runBuiltApplication runs the built application on a record holding value for
// the rule's attribute. An empty value means the record holds no such
// attribute, which the application must report as undecided rather than as
// zero.
func runBuiltApplication(t *testing.T, binary, value string) string {
	t.Helper()
	return runBuiltApplicationFor(t, binary, "sales.order_line.quantity", value)
}

// repositoryRoot returns the checkout root the test runs inside.
func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", ".."))
}
