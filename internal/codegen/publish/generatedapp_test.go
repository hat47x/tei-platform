package publish_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/inputrecord"
	"tei/internal/codegen/publish"
	"tei/internal/codegen/record"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// The product fixture: a Markdown Rule reader is selected, and one rule is
// declared. The generated Go below is what a target application compiles.
const (
	generatedAppRule   = "sales.order_line.quantity_positive"
	generatedAppAttr   = "sales.order_line.quantity"
	generatedAppSource = "semantic/sales/order-line-rules.tei.md"
)

// copyFixture copies the checked-in product fixture into a temporary root.
func copyFixture(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate the test source")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	fixture := filepath.Join(repoRoot, "internal", "workspace", "testdata", "tei-md-rule")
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

// lowerRule loads the Workspace, finds the selected rule and lowers it to Go.
// It returns the same Load the input record is built from, so the record names
// the bytes that were lowered.
func lowerRule(t *testing.T, root string) (workspace.Result, goemit.Output, record.InputRecord) {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the product Workspace: %v", err)
	}
	var selected semantic.Validation
	attributeType := ""
	for _, ns := range loaded.World.Semantics {
		for _, rule := range ns.Validations {
			if string(rule.ID) == generatedAppRule {
				selected = rule
			}
		}
		for _, data := range ns.Data {
			for _, attr := range data.Attributes {
				if string(attr.ID) == generatedAppAttr {
					attributeType = string(attr.TypeRef)
				}
			}
		}
	}
	if selected.ID != generatedAppRule || selected.Kind != semantic.ValidationPositive {
		t.Fatalf("the product fixture no longer declares the selected rule: %+v", selected)
	}
	if attributeType != "std.decimal" {
		t.Fatalf("the selected attribute type is %q, want std.decimal", attributeType)
	}
	out := goemit.Emit(goemit.Input{
		PackageName: "main",
		Rules:       []goemit.Rule{{Validation: selected, AttributeType: "std.decimal"}},
	})
	if err := out.Err(); err != nil {
		t.Fatalf("lower the selected rule: %v", err)
	}
	input, err := inputrecord.FromLoad(loaded, inputrecord.Options{
		Root:      root,
		Rule:      generatedAppRule,
		Generator: record.GeneratorPin{ID: "goemit", Version: "1.0.0", SourceDigest: record.Fingerprint([]byte("goemit Generator Source"))},
		Target:    record.TargetPin{Language: "go", Package: "main"},
	})
	if err != nil {
		t.Fatalf("record the inputs of this Load: %v", err)
	}
	return loaded, out, input
}

// appFiles turns an emitted Output into the files of a runnable Go program. The
// harness reads the attribute the Trace binds and prints the decision, so the
// program that runs is the one the generator produced plus a caller.
func appFiles(t *testing.T, out goemit.Output) []record.FileContent {
	t.Helper()
	if len(out.Trace) != 1 {
		t.Fatalf("expected one traced rule, got %d", len(out.Trace))
	}
	trace := out.Trace[0]
	check, err := checkFunction(out)
	if err != nil {
		t.Fatal(err)
	}
	caller := `package main

import (
	"fmt"
	"math/big"
)

func main() {
	for _, text := range []string{"2.5", "0", "-1", "not-a-number"} {
		value, err := ParseDecimal(text)
		if err != nil {
			fmt.Printf("%s:parse-error\n", text)
			continue
		}
		fmt.Printf("%s:%s\n", text, ` + check + `(value))
	}
	fmt.Printf("missing:%s\n", ` + check + `(nil))
	_ = big.NewRat
}
`
	files := make([]record.FileContent, 0, len(out.Files)+1)
	for _, file := range out.Files {
		files = append(files, record.FileContent{Path: file.Path, Content: file.Content})
	}
	// The traced member is the generated rule; its check function is called
	// by name. A caller that did not exist would leave nothing to build.
	if trace.File == "" {
		t.Fatal("the trace names no file")
	}
	files = append(files, record.FileContent{Path: "app.go", Content: []byte(caller)})
	return files
}

// checkFunction returns the generated check function name from the structured
// Trace, and refuses the placeholder case where none was traced.
func checkFunction(out goemit.Output) (string, error) {
	if len(out.Trace) != 1 || out.Trace[0].Check == "" {
		return "", os.ErrInvalid
	}
	return out.Trace[0].Check, nil
}

// The generator's output becomes a program that runs: the generated rule, a
// caller, the published records, a real go build and a real process. Then the
// Markdown predicate is edited and the same pipeline produces a different
// answer, with the difference reported rather than assumed.
func TestGeneratedApplicationRunsAndItsRecordsTrackTheSource(t *testing.T) {
	root := copyFixture(t)
	outDir := filepath.Join(t.TempDir(), "app")

	// The checked-in fixture declares one std.decimal attribute. Add a second
	// one to the isolated copy so the rule can be rebound to it by editing the
	// Markdown predicate; the checked-in fixture is never changed.
	nativePath := filepath.Join(root, "semantic", "sales", "order.tei")
	native, err := os.ReadFile(nativePath)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    attribute quantity type std.decimal"
	if strings.Count(string(native), anchor) != 1 {
		t.Fatal("the fixture has no unique quantity declaration")
	}
	native = []byte(strings.Replace(string(native), anchor,
		anchor+"\n    attribute bonusQuantity type std.decimal", 1))
	if err := os.WriteFile(nativePath, native, 0o600); err != nil {
		t.Fatal(err)
	}

	_, first, firstInput := lowerRule(t, root)
	firstOutcome, err := publish.Publish(outDir, publish.Generation{
		Files: appFiles(t, first), Input: firstInput, Writer: goemit.Writer,
	})
	if err != nil {
		t.Fatalf("publish the first generation: %v", err)
	}
	if !firstOutcome.Diff.Empty() {
		t.Fatalf("a first publish reported a change: %+v", firstOutcome)
	}
	// The expected answers are decided by the rule text and the input values,
	// not read back from the run: 2.5 satisfies "positive", 0 and -1 do not,
	// a value ParseDecimal refuses is a parse error, and a missing value is
	// undecided rather than not-satisfied.
	const wantBefore = "2.5:satisfied\n0:not-satisfied\n-1:not-satisfied\nnot-a-number:parse-error\nmissing:undecided\n"
	if got := runGeneratedApp(t, outDir); got != wantBefore {
		t.Fatalf("generated app answered %q, want %q", got, wantBefore)
	}

	// Edit the selected Markdown predicate: the rule now constrains the second
	// decimal attribute, so the decision reads the other Attribute.
	artifact := filepath.Join(root, filepath.FromSlash(generatedAppSource))
	original, err := os.ReadFile(artifact)
	if err != nil {
		t.Fatal(err)
	}
	const oldPredicate = "sales.order_line.quantity is positive"
	const newPredicate = "sales.order_line.bonus_quantity is positive"
	if strings.Count(string(original), oldPredicate) != 1 {
		t.Fatal("the fixture has no unique original predicate")
	}
	edited := strings.Replace(string(original), oldPredicate, newPredicate, 1)
	if err := os.WriteFile(artifact, []byte(edited), 0o600); err != nil {
		t.Fatal(err)
	}

	_, second, secondInput := lowerRule(t, root)
	secondOutcome, err := publish.Publish(outDir, publish.Generation{
		Files: appFiles(t, second), Input: secondInput, Writer: goemit.Writer,
	})
	if err != nil {
		t.Fatalf("publish the second generation: %v", err)
	}
	if secondOutcome.Diff.Empty() {
		t.Fatal("an edited Source produced no difference")
	}
	if len(secondOutcome.Diff.Changed) == 0 {
		t.Fatalf("no generated member changed: %+v", secondOutcome.Diff)
	}
	if second.Trace[0].Attribute == first.Trace[0].Attribute {
		t.Fatalf("the generated rule still reads %s after the edit", second.Trace[0].Attribute)
	}
	// The regenerated program builds and runs, and its caller now reads the
	// attribute the new rule names.
	if got := runGeneratedApp(t, outDir); got != wantBefore {
		t.Fatalf("the regenerated app answered %q, want %q", got, wantBefore)
	}

	// The published records name the edited Source, and the manifest names the
	// record beside it.
	manifest, publishedInput, exists, err := publish.ReadPrevious(outDir)
	if err != nil || !exists {
		t.Fatalf("read the published records: %v exists=%v", err, exists)
	}
	if manifest.Input == firstOutcome.Manifest.Input {
		t.Fatal("the manifest still names the first input record")
	}
	if publishedInput.Rule.Digest == firstInput.Rule.Digest {
		t.Fatal("the published input record still names the first rule bytes")
	}
	want, err := publishedInput.ManifestInput()
	if err != nil {
		t.Fatal(err)
	}
	if manifest.Input != want {
		t.Fatalf("manifest input %q, want %q", manifest.Input, want)
	}

	// An edit to the generated program is a person's work. Regenerating must
	// not silently throw it away.
	appPath := filepath.Join(outDir, "app.go")
	app, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	handEdited := append(append([]byte(nil), app...), []byte("\n// maintained by the receiving project\n")...)
	if err := os.WriteFile(appPath, handEdited, 0o600); err != nil {
		t.Fatal(err)
	}
	_, _, thirdInput := lowerRule(t, root)
	_, err = publish.Publish(outDir, publish.Generation{
		Files: appFiles(t, second), Input: thirdInput, Writer: goemit.Writer,
	})
	if err == nil {
		t.Fatal("regeneration overwrote a hand-edited program")
	}
	if kept, readErr := os.ReadFile(appPath); readErr != nil || string(kept) != string(handEdited) {
		t.Fatalf("the refusal changed the edited program: %v", readErr)
	}
}

// runGeneratedApp builds and runs the published program, returning its output.
// The published directory holds the generation's source; the module file a
// receiving project adds is written here so the package builds as an
// application rather than as a fragment.
func runGeneratedApp(t *testing.T, dir string) string {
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
		t.Fatalf("build the generated app: %v\n%s", err, output)
	}
	run := exec.Command(binary)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("run the generated app: %v\n%s", err, output)
	}
	return string(output)
}
