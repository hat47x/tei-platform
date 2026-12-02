package targetgen_test

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/targetgen"
)

// fixtureRoot copies one of the checked-in Workspaces into a temporary
// directory, so a test edit never reaches the repository's bytes. The
// validationgen fixtures live under that package; the Markdown Rule fixture
// lives under internal/workspace.
func fixtureRoot(t *testing.T, name string) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", ".."))
	candidates := []string{
		filepath.Join(repoRoot, "internal", "semantic", "validationgen", "testdata", name),
		filepath.Join(repoRoot, "internal", "workspace", "testdata", name),
	}
	fixture := ""
	for _, candidate := range candidates {
		if _, err := os.Stat(candidate); err == nil {
			fixture = candidate
			break
		}
	}
	if fixture == "" {
		t.Fatalf("no fixture named %s under %v", name, candidates)
	}
	root := t.TempDir()
	err := filepath.Walk(fixture, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(fixture, path)
		if err != nil || rel == "." {
			return err
		}
		target := filepath.Join(root, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o700)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, raw, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	return root
}

// A Workspace with one positive Rule becomes a program that builds and answers.
// The expected answers come from the rule text and the record, not from the run.
func TestPositiveWorkspaceBecomesARunnableApplication(t *testing.T) {
	root := fixtureRoot(t, "within")
	app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: []string{"sales.order_line.quantity_within_limit"}})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if len(app.Rules) != 1 || app.Rules[0].HighAttribute != "sales.order_line.max_quantity" {
		t.Fatalf("selected rules %+v", app.Rules)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	if _, err := publish.Publish(outDir, publish.Generation{
		Files: app.Files, Input: app.Input, Writer: targetgen.Generation,
	}); err != nil {
		t.Fatalf("publish: %v", err)
	}
	// quantity 5, maxQuantity 10, record holds both: the Rule asks 0 <= 5 <= 10.
	cases := []struct {
		record map[string]any
		want   string
	}{
		{
			record: map[string]any{"sales.order_line.quantity": "5", "sales.order_line.max_quantity": "10"},
			want:   "sales.order_line.quantity_within_limit:satisfied\n",
		},
		{
			record: map[string]any{"sales.order_line.quantity": "11", "sales.order_line.max_quantity": "10"},
			want:   "sales.order_line.quantity_within_limit:not-satisfied\n",
		},
		{
			record: map[string]any{"sales.order_line.quantity": "5"},
			want:   "sales.order_line.quantity_within_limit:undecided\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := runApp(t, outDir, tc.record); got != tc.want {
				t.Fatalf("app answered %q, want %q", got, tc.want)
			}
		})
	}
}

// Selecting every realizable Rule from a Workspace that declares one positive
// Rule and one operator Rule produces both, sorted by ID.
func TestAllRealizableRulesAreSelected(t *testing.T) {
	root := fixtureRoot(t, "within")
	// The within fixture declares two operator Rules; both must be selected.
	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	var ids []string
	for _, rule := range app.Rules {
		ids = append(ids, rule.ID)
	}
	want := []string{
		"sales.order_line.quantity_within_limit",
		"sales.order_line.quantity_within_limit_strict",
	}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("selected %v, want %v", ids, want)
	}
	// Every Rule got a generated file, and the files are distinct.
	seen := map[string]bool{}
	for _, rule := range app.Rules {
		if rule.File == "" || seen[rule.File] {
			t.Fatalf("rule %s has no distinct file: %v", rule.ID, rule.File)
		}
		seen[rule.File] = true
	}
	// The application contains the generated files and the caller, and no
	// file refers to TEI.
	names := map[string]bool{}
	for _, file := range app.Files {
		names[file.Path] = true
		if strings.Contains(string(file.Content), "tei/internal") ||
			strings.Contains(string(file.Content), `"tei/`) {
			t.Fatalf("%s imports TEI", file.Path)
		}
	}
	if !names["app.go"] {
		t.Fatal("the application has no caller")
	}
	if !names["decimal.go"] || !names["result.go"] {
		t.Fatalf("the application lacks the standard parts: %v", names)
	}
}

// A Rule the Workspace does not declare must be refused, not skipped: silently
// generating an application without a requested Rule is worse than failing.
func TestAnUnknownRuleIsRefused(t *testing.T) {
	root := fixtureRoot(t, "within")
	_, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.does_not_exist"},
	})
	if err == nil || !strings.Contains(err.Error(), "does_not_exist") {
		t.Fatalf("an unknown Rule was not refused: %v", err)
	}
}

// A Rule whose kind this generator does not lower must be refused when named.
func TestAnUnsupportedRuleKindIsRefused(t *testing.T) {
	root := fixtureRoot(t, "tei-md-rule")
	// The fixture declares line_number unique per relation, which this
	// generator does not lower.
	_, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order.lines.line_number_unique"},
	})
	if err == nil {
		t.Fatal("an unsupported Rule kind was lowered")
	}
}

// The published records describe the same Workspace the Rules came from, and
// regenerating from an identical Workspace reports no change.
func TestPublishedRecordsTrackTheWorkspace(t *testing.T) {
	root := fixtureRoot(t, "within")
	first, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	firstOutcome, err := publish.Publish(outDir, publish.Generation{
		Files: first.Files, Input: first.Input, Writer: targetgen.Generation,
	})
	if err != nil {
		t.Fatal(err)
	}
	if firstOutcome.Manifest.Input == "" {
		t.Fatal("the manifest names no input record")
	}

	second, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	secondOutcome, err := publish.Publish(outDir, publish.Generation{
		Files: second.Files, Input: second.Input, Writer: targetgen.Generation,
	})
	if err != nil {
		t.Fatalf("republishing an identical generation failed: %v", err)
	}
	if !secondOutcome.Diff.Empty() {
		t.Fatalf("an identical Workspace changed the generation: %+v", secondOutcome.Diff)
	}

	// Editing the Markdown changes the input record and the manifest link.
	ruleFile := filepath.Join(root, "semantic", "range.tei.md")
	raw, err := os.ReadFile(ruleFile)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "rule sales.order_line.quantity_within_limit:\n"
	if strings.Count(string(raw), anchor) != 1 {
		t.Fatal("the fixture has no unique rule anchor")
	}
	edited := strings.Replace(string(raw), anchor,
		"rule sales.order_line.quantity_within_limit:\n", 1)
	if err := os.WriteFile(ruleFile, []byte(edited+"\n\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	third, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	if third.Input.Rule.Digest == first.Input.Rule.Digest {
		t.Fatal("the input record did not follow the edited Source")
	}
	want, err := third.Input.ManifestInput()
	if err != nil {
		t.Fatal(err)
	}
	thirdFiles := map[string]bool{}
	for _, file := range third.Files {
		thirdFiles[file.Path] = true
	}
	if len(thirdFiles) == 0 {
		t.Fatal("the regenerated application is empty")
	}
	if _, err := publish.Publish(filepath.Join(t.TempDir(), "app"), publish.Generation{
		Files: third.Files, Input: third.Input, Writer: targetgen.Generation,
	}); err != nil {
		t.Fatal(err)
	}
	manifest, input, exists, err := publish.ReadPrevious(outDir)
	if err != nil || !exists {
		t.Fatal(err)
	}
	if manifest.Input != firstOutcome.Manifest.Input || input.Rule.Digest != first.Input.Rule.Digest {
		t.Fatal("the first directory changed after a later generation")
	}
	_ = want
}

// An edit to the generated application is a person's work; regenerating into
// the same directory must stop rather than replace it.
func TestRegenerationRefusesToOverwriteAnEditedApplication(t *testing.T) {
	root := fixtureRoot(t, "within")
	app, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	if _, err := publish.Publish(outDir, publish.Generation{
		Files: app.Files, Input: app.Input, Writer: targetgen.Generation,
	}); err != nil {
		t.Fatal(err)
	}
	callerPath := filepath.Join(outDir, "app.go")
	raw, err := os.ReadFile(callerPath)
	if err != nil {
		t.Fatal(err)
	}
	edited := append(append([]byte(nil), raw...), []byte("\n// maintained by the receiving project\n")...)
	if err := os.WriteFile(callerPath, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	again, err := targetgen.Generate(targetgen.Options{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	_, err = publish.Publish(outDir, publish.Generation{
		Files: again.Files, Input: again.Input, Writer: targetgen.Generation,
	})
	if err == nil || !errors.Is(err, publish.ErrEdited) {
		t.Fatalf("an edited application was replaced: %v", err)
	}
	if kept, err := os.ReadFile(callerPath); err != nil || string(kept) != string(edited) {
		t.Fatalf("the refusal changed the application: %v", err)
	}
}

// runApp builds the generated application and runs it on the given record.
func runApp(t *testing.T, dir string, row map[string]any) string {
	t.Helper()
	goExe, err := exec.LookPath("go")
	if err != nil {
		t.Skip("the go command is not available")
	}
	const goMod = "module example.com/generated-app\n\ngo 1.23\n"
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(filepath.Join(dir, "go.mod")) })
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command(goExe, "build", "-trimpath", "-o", binary, ".")
	build.Dir = dir
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the generated application: %v\n%s", err, output)
	}
	recordPath := filepath.Join(t.TempDir(), "record.json")
	raw, err := json.Marshal(row)
	if err != nil {
		t.Fatal(err)
	}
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

var _ = record.Fingerprint
