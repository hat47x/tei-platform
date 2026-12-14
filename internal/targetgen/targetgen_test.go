package targetgen_test

import (
	"bytes"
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
	if _, err := app.Publish(outDir, false); err != nil {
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

// Selecting another integer rule must not change how a within bound is read.
func TestWithinIntegerBoundDoesNotDependOnOtherRules(t *testing.T) {
	root := fixtureRoot(t, "within")
	path := filepath.Join(root, "semantic", "order.tei")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	source := strings.Replace(string(raw), "attribute maxQuantity type std.decimal",
		"attribute maxQuantity type std.integer\n    attribute count type std.integer", 1)
	source += "\nvalidation sales.order_line.count_positive positive {\n    attribute sales.order_line.count\n}\n"
	if err := os.WriteFile(path, []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	const rule = "sales.order_line.quantity_within_limit"
	for _, rules := range [][]string{{rule}, {rule, "sales.order_line.count_positive"}} {
		t.Run(strings.Join(rules, "+"), func(t *testing.T) {
			app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: rules})
			if err != nil {
				t.Fatal(err)
			}
			built, err := targetgen.Build(targetgen.BuildOptions{
				Generation: app, Dir: filepath.Join(t.TempDir(), "build"), ModulePath: "example.com/integer-bound",
			})
			if err != nil {
				t.Fatal(err)
			}
			binary := filepath.Join(t.TempDir(), "app.exe")
			if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
				t.Fatal(err)
			}
			for _, tc := range []struct{ high, want string }{
				{"2", "satisfied"}, {"1", "not-satisfied"}, {"2.5", "undecided"}, {"2.0", "undecided"},
			} {
				record := filepath.Join(t.TempDir(), "record.json")
				input := `{"sales.order_line.quantity":"1.5","sales.order_line.max_quantity":"` + tc.high + `","sales.order_line.count":"1"}`
				if err := os.WriteFile(record, []byte(input), 0o600); err != nil {
					t.Fatal(err)
				}
				out, err := exec.Command(binary, record).CombinedOutput()
				want := rule + ":" + tc.want + "\n"
				if len(rules) == 2 {
					want = "sales.order_line.count_positive:satisfied\n" + want
				}
				if err != nil || string(out) != want {
					t.Errorf("high %q: got %q (%v), want %q", tc.high, out, err, want)
				}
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

func TestPublishedInputRecordsEveryGeneratedRule(t *testing.T) {
	root := fixtureRoot(t, "within")
	const first = "sales.order_line.quantity_within_limit"
	const second = "sales.order_line.quantity_within_limit_strict"
	generate := func(rules ...string) targetgen.Application {
		t.Helper()
		app, err := targetgen.Generate(targetgen.Options{Root: root, Rules: rules})
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	app := generate(second, first)
	if app.Input.Schema != record.InputRecordSchemaV2 || len(app.Input.Rules) != 2 ||
		app.Input.Rules[0].Subject.ID != first || app.Input.Rules[1].Subject.ID != second {
		t.Fatalf("input does not name the two rules in order: %+v", app.Input)
	}
	reordered := generate(first, second)
	digest, err := app.Input.ManifestInput()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := reordered.Input.ManifestInput(); err != nil || got != digest {
		t.Fatalf("request order changed the input digest: %q, %v", got, err)
	}
	for _, rule := range app.Input.Rules {
		raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rule.ArtifactPath)))
		if err != nil {
			t.Fatal(err)
		}
		if rule.Digest != record.Fingerprint(raw) ||
			string(raw[rule.Range.Start.Offset:rule.Range.End.Offset]) != rule.Subject.ID {
			t.Fatalf("bad Source pin for %s", rule.Subject.ID)
		}
	}
	dir := filepath.Join(t.TempDir(), "published")
	if _, err := app.Publish(dir, false); err != nil {
		t.Fatal(err)
	}
	m, input, exists, err := publish.ReadPrevious(dir)
	if err != nil || !exists || len(input.Rules) != 2 || m.Input != digest {
		t.Fatalf("read back: exists=%t input=%+v manifest=%+v err=%v", exists, input, m, err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, publish.InputRecordName))
	if err != nil {
		t.Fatal(err)
	}
	if record.DigestHex(raw) != m.Input {
		t.Fatal("manifest does not bind the exact published input record")
	}
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(raw, &wire); err != nil || wire["rule"] != nil {
		t.Fatalf("multi-rule wire format has a singular rule or is invalid: %s", raw)
	}
	var generator map[string]json.RawMessage
	if err := json.Unmarshal(wire["generator"], &generator); err != nil || generator["sourceDigest"] != nil {
		t.Fatalf("built-in generator must omit its unobserved Source digest: %s", wire["generator"])
	}
	// Use the actual publication entry point and verify that a refused update
	// leaves every previously published byte in place.
	original := make(map[string][]byte, len(m.Files)+1)
	for _, file := range m.Files {
		original[file.Path], err = os.ReadFile(filepath.Join(dir, file.Path))
		if err != nil {
			t.Fatal(err)
		}
	}
	original[publish.InputRecordName] = raw
	original[publish.ManifestName], err = os.ReadFile(filepath.Join(dir, publish.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		edit func(*targetgen.Application)
	}{
		{"missing input rule", func(a *targetgen.Application) { a.Input.Rules = a.Input.Rules[:1] }},
		{"additional input rule", func(a *targetgen.Application) {
			extra := a.Input.Rules[1]
			extra.Subject.ID += "_unexpected"
			a.Input.Rules = append(a.Input.Rules, extra)
		}},
		{"same ID with another subject kind", func(a *targetgen.Application) {
			a.Input.Rules[1].Subject.Kind = "semantic-data"
		}},
		{"missing trace", func(a *targetgen.Application) { a.Emitted.Trace = a.Emitted.Trace[:1] }},
		{"duplicate trace", func(a *targetgen.Application) { a.Emitted.Trace[1] = a.Emitted.Trace[0] }},
		{"unselected rule", func(a *targetgen.Application) { a.Rules = a.Rules[:1] }},
		{"missing generated file", func(a *targetgen.Application) { a.Files = a.Files[1:] }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			modified := generate(first, second)
			tc.edit(&modified)
			if _, err := modified.Publish(dir, true); err == nil {
				t.Fatal("inconsistent application was republished")
			}
			for name, before := range original {
				after, err := os.ReadFile(filepath.Join(dir, name))
				if err != nil || !bytes.Equal(before, after) {
					t.Fatalf("refusal changed %s: %v", name, err)
				}
			}
			files, err := os.ReadDir(dir)
			if err != nil || len(files) != len(original) {
				t.Fatalf("refusal changed the file set: %v, %v", files, err)
			}
		})
	}

	t.Run("atomic publication refuses a foreign build record", func(t *testing.T) {
		other := generate(first)
		built, err := targetgen.Build(targetgen.BuildOptions{
			Generation: other, Dir: t.TempDir(), ModulePath: "example.com/tei-other-application",
		})
		if err != nil {
			t.Fatal(err)
		}
		_, err = app.PublishWithOptions(dir, targetgen.PublicationOptions{
			Replace: true, Atomic: true, Closure: &built.Closure,
		})
		if err == nil || !strings.Contains(err.Error(), "build closure does not match") {
			t.Fatalf("publishing with another application's closure returned %v", err)
		}
		for name, before := range original {
			after, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("refusal changed %s: %v", name, err)
			}
		}
	})

	pinned := input.Rules[1]
	path := filepath.Join(root, filepath.FromSlash(pinned.ArtifactPath))
	source, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	strictBody := string(source[pinned.Range.End.Offset:])
	if !strings.Contains(strictBody, "low: 0") {
		t.Fatal("strict rule fixture has no lower bound to edit")
	}
	changedSource := string(source[:pinned.Range.End.Offset]) + strings.Replace(strictBody, "low: 0", "low: 1", 1)
	if err := os.WriteFile(path, []byte(changedSource), 0o600); err != nil {
		t.Fatal(err)
	}
	changed := generate(first, second)
	if got, err := changed.Input.ManifestInput(); err != nil || got == digest || changed.Input.Rules[1].Digest == pinned.Digest {
		t.Fatalf("edit to the second rule was not recorded: digest=%s err=%v", got, err)
	}

	row := map[string]any{"sales.order_line.quantity": "2", "sales.order_line.max_quantity": "3"}
	if got := runApp(t, dir, row); got != first+":satisfied\n"+second+":satisfied\n" {
		t.Fatalf("two-rule application reported %q", got)
	}
	prefix, _, ok := strings.Cut(changedSource, "rule "+second+":")
	if !ok {
		t.Fatal("strict rule fixture has no declaration to remove")
	}
	if err := os.WriteFile(path, []byte(prefix+"```\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	remaining := generate()
	fresh := filepath.Join(t.TempDir(), "after-removal")
	if _, err := remaining.Publish(fresh, false); err != nil {
		t.Fatal(err)
	}
	if got := runApp(t, fresh, row); got != first+":satisfied\n" {
		t.Fatalf("application after deleting the second rule reported %q", got)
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
	opts := targetgen.Options{Root: root, Rules: []string{"sales.order_line.quantity_within_limit"}}
	first, err := targetgen.Generate(opts)
	if err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	firstOutcome, err := first.Publish(outDir, false)
	if err != nil {
		t.Fatal(err)
	}
	if firstOutcome.Manifest.Input == "" {
		t.Fatal("the manifest names no input record")
	}

	second, err := targetgen.Generate(opts)
	if err != nil {
		t.Fatal(err)
	}
	secondOutcome, err := second.Publish(outDir, false)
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
	third, err := targetgen.Generate(opts)
	if err != nil {
		t.Fatal(err)
	}
	if len(first.Input.Rules) != 1 || len(third.Input.Rules) != 1 ||
		third.Input.Rules[0].Digest == first.Input.Rules[0].Digest {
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
	if _, err := third.Publish(filepath.Join(t.TempDir(), "app"), false); err != nil {
		t.Fatal(err)
	}
	manifest, input, exists, err := publish.ReadPrevious(outDir)
	if err != nil || !exists {
		t.Fatal(err)
	}
	if manifest.Input != firstOutcome.Manifest.Input || input.Schema != record.InputRecordSchemaV2 ||
		len(input.Rules) != 1 || input.Rules[0].Digest != first.Input.Rules[0].Digest || input.Generator.SourceDigest != "" {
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
	if _, err := app.Publish(outDir, false); err != nil {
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
	_, err = again.Publish(outDir, false)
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
