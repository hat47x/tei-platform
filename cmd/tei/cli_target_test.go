package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// targetEnvelope is the command's result, read back from the JSON it writes.
type targetEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Mode          string `json:"mode"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		Workspace string `json:"workspace"`
		Rules     []struct {
			ID        string `json:"id"`
			Kind      string `json:"kind"`
			Attribute string `json:"attribute"`
			Type      string `json:"type"`
			File      string `json:"file"`
		} `json:"rules"`
		SkippedRules []struct {
			ID     string `json:"id"`
			Code   string `json:"code"`
			Reason string `json:"reason"`
		} `json:"skippedRules"`
		Files []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
		InputRecordDigest string `json:"inputRecordDigest"`
		Diff              struct {
			Added   []string `json:"added"`
			Removed []string `json:"removed"`
			Changed []string `json:"changed"`
			Kept    []string `json:"kept"`
		} `json:"diff"`
		Closure *struct {
			Schema string `json:"schema"`
			Module struct {
				Path   string `json:"path"`
				Digest string `json:"digest"`
			} `json:"module"`
			Requirements []struct {
				Path string `json:"path"`
			} `json:"requirements"`
			Sources []struct {
				Path string `json:"path"`
			} `json:"sources"`
			StandardLibrary string `json:"standardLibraryNotFixed"`
		} `json:"closure"`
		BinaryDigest  string `json:"binaryDigest"`
		BinaryPath    string `json:"binaryPath"`
		Reader        string `json:"reader"`
		ClosureStatus string `json:"closureStatus"`
		Verification  *struct {
			File          string `json:"file"`
			SchemaVersion string `json:"schemaVersion"`
			Cases         []struct {
				Name    string `json:"name"`
				Agrees  bool   `json:"agrees"`
				Failure string `json:"failure"`
				Answers []struct {
					Rule     string `json:"rule"`
					Expected string `json:"expected"`
					Actual   string `json:"actual"`
					Agrees   bool   `json:"agrees"`
				} `json:"answers"`
			} `json:"cases"`
			Agreeing    int    `json:"agreeing"`
			NotAgreeing int    `json:"notAgreeing"`
			Boundary    string `json:"boundary"`
		} `json:"verification"`
		Warnings []string `json:"warnings"`
		Plan     *struct {
			ReadOnly bool `json:"readOnly"`
			Previous bool `json:"previous"`
			Replace  bool `json:"replace"`
			Atomic   bool `json:"atomic"`
			Place    bool `json:"place"`
			Stages   []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
				Detail string `json:"detail"`
			} `json:"stages"`
		} `json:"plan"`
		Conformance *struct {
			Schema string `json:"schema"`
			Checks []struct {
				Name   string `json:"name"`
				Status string `json:"status"`
				Detail string `json:"detail"`
			} `json:"checks"`
			Pass     bool   `json:"pass"`
			Boundary string `json:"boundary"`
		} `json:"conformance"`
		Examples *struct {
			Cases []struct {
				Name    string `json:"name"`
				Agrees  bool   `json:"agrees"`
				Failure string `json:"failure"`
				Answers []struct {
					Rule     string `json:"rule"`
					Expected string `json:"expected"`
					Actual   string `json:"actual"`
					Agrees   bool   `json:"agrees"`
				} `json:"answers"`
			} `json:"cases"`
			Agreeing    int `json:"agreeing"`
			NotAgreeing int `json:"notAgreeing"`
			NotChecked  []struct {
				File   string `json:"file"`
				Rule   string `json:"rule"`
				Reason string `json:"reason"`
			} `json:"notChecked"`
			Boundary string `json:"boundary"`
		} `json:"examples"`
		Placement *struct {
			HostAware bool   `json:"hostAware"`
			Previous  bool   `json:"previous"`
			Boundary  string `json:"boundary"`
		} `json:"placement"`
		Boundary string `json:"boundary"`
	} `json:"result"`
}

// runTarget runs the command in process and reads its envelope back.
func runTarget(t *testing.T, args ...string) (int, targetEnvelope) {
	t.Helper()
	var out bytes.Buffer
	code, err := runTargetCommand(args, &out)
	if err != nil {
		t.Fatalf("the command reported an error: %v (%s)", err, out.String())
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("the command did not write one JSON envelope: %v\n%s", err, out.String())
	}
	return code, envelope
}

// runTargetFailure runs the command in process and returns the envelope even
// when the command failed. A refusal is an answer, not a test failure.
func runTargetFailure(t *testing.T, args ...string) (int, targetEnvelope) {
	t.Helper()
	var out bytes.Buffer
	code, err := runTargetCommand(args, &out)
	if err != nil {
		t.Fatalf("the command reported an error instead of an envelope: %v (%s)", err, out.String())
	}
	var envelope targetEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("the command did not write one JSON envelope: %v\n%s", err, out.String())
	}
	return code, envelope
}

// The command generates an application from the shipped reference Workspace
// and writes it with its input record and manifest. The result names the
// rules it lowered and the files it wrote, and says what it does not claim.
func TestTargetGeneratesAnApplicationFromTheShippedWorkspace(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the command did not succeed: code=%d envelope=%+v", code, envelope)
	}
	if envelope.SchemaVersion != "tei.cli.target/v0" || envelope.Mode != "generate" {
		t.Fatalf("unexpected envelope shape: %+v", envelope)
	}
	if len(envelope.Result.Rules) != 1 ||
		envelope.Result.Rules[0].ID != "sales.order_line.quantity_positive" ||
		envelope.Result.Rules[0].Type != "std.decimal" {
		t.Fatalf("the result does not name the lowered rule: %+v", envelope.Result.Rules)
	}
	// The files it wrote are on disk, with the input record and the manifest
	// beside them.
	for _, name := range []string{"codegen-manifest.json", "input-record.json", "quantity_is_positive.go", "app.go"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("%s was not written: %v", name, err)
		}
	}
	if envelope.Result.InputRecordDigest == "" {
		t.Fatal("the result names no input record")
	}
	// The result states its limit, so a reader cannot mistake a generation
	// for an accepted meaning or a deployed application.
	if !strings.Contains(envelope.Result.Boundary, "not Owner acceptance") {
		t.Fatalf("the result does not state its boundary: %q", envelope.Result.Boundary)
	}
}

// With -build the command compiles the generated application and records its
// dependency closure beside it.
func TestTargetBuildsAndRecordsTheClosure(t *testing.T) {
	workspaceRoot, err := filepath.Abs(filepath.Join("..", "..", "reference", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	parent := t.TempDir()
	outDir := filepath.Join(parent, "app")
	existing := filepath.Join(parent, ".tei-target-build")
	if err := os.Mkdir(existing, 0o700); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(existing, "keep.txt")
	if err := os.WriteFile(marker, []byte("existing sibling"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(parent)
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", "app",
		"-rule", "sales.order_line.line_number_positive",
		"-module", "example.com/generated-app",
		"-build",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the command did not succeed: code=%d envelope=%+v error=%v", code, envelope, envelope.Error)
	}
	if content, err := os.ReadFile(marker); err != nil || string(content) != "existing sibling" {
		t.Fatalf("build changed the existing sibling: content=%q err=%v", content, err)
	}
	entries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".tei-target-build-") {
			t.Fatalf("build left a working directory: %s", entry.Name())
		}
	}
	if envelope.Result.Closure == nil {
		t.Fatal("the result carries no closure")
	}
	if envelope.Result.Closure.Module.Path != "example.com/generated-app" {
		t.Fatalf("the closure names module %q", envelope.Result.Closure.Module.Path)
	}
	if len(envelope.Result.Closure.Requirements) != 0 {
		t.Fatalf("the generated application required modules: %+v", envelope.Result.Closure.Requirements)
	}
	if envelope.Result.Closure.StandardLibrary == "" {
		t.Fatal("the closure does not state what it leaves unfixed")
	}
	if envelope.Result.BinaryDigest == "" {
		t.Fatal("the result names no binary")
	}
	if _, err := os.Stat(filepath.Join(outDir, "build-closure.json")); err != nil {
		t.Fatalf("the closure was not written beside the generation: %v", err)
	}
}

func TestTargetInputRecordBindsTheSelectedReader(t *testing.T) {
	const reader = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	root := t.TempDir()
	generate := func(dir, selected string) (targetEnvelope, []byte) {
		t.Helper()
		args := []string{"-target", "go", "-workspace", workspaceRoot, "-rule", "sales.order_line.quantity_positive",
			"-no-checkout", "-out", dir}
		if selected != "" {
			args = append(args, "-reader", selected)
		}
		code, envelope := runTarget(t, args...)
		if code != 0 || !envelope.OK {
			t.Fatalf("generation with reader %q: exit=%d error=%+v", selected, code, envelope.Error)
		}
		return envelope, readGenerationFile(t, dir, "input-record.json")
	}
	withoutDir := filepath.Join(root, "without-reader")
	without, withoutRecord := generate(withoutDir, "")
	if _, err := os.Lstat(filepath.Join(withoutDir, "reader.go")); !os.IsNotExist(err) {
		t.Fatalf("ambiguous reader selection should leave reader.go absent: %v", err)
	}
	withDir := filepath.Join(root, "with-reader")
	with, withRecord := generate(withDir, reader)
	readGenerationFile(t, withDir, "reader.go")

	var input struct {
		Schema string `json:"schema"`
		Target struct {
			Reader string `json:"reader"`
		} `json:"target"`
	}
	if err := json.Unmarshal(withRecord, &input); err != nil {
		t.Fatal(err)
	}
	if input.Target.Reader != reader || with.Result.Reader != reader {
		t.Fatalf("selected reader = %q in input record and %q in result, want %q", input.Target.Reader, with.Result.Reader, reader)
	}
	if input.Schema != "tei.codegen.input-record/draft.3" {
		t.Fatalf("reader input record schema = %q, want draft.3", input.Schema)
	}
	if bytes.Contains(withoutRecord, []byte(`"reader":`)) || without.Result.Reader != "" {
		t.Fatal("the record for generation without a reader should omit that field")
	}
	if with.Result.InputRecordDigest == without.Result.InputRecordDigest {
		t.Fatal("selecting a reader did not change the recorded input digest")
	}
	repeated, repeatedRecord := generate(withDir, reader)
	if repeated.Result.InputRecordDigest != with.Result.InputRecordDigest || !bytes.Equal(repeatedRecord, withRecord) {
		t.Fatal("reading and republishing the same reader generation changed its input record")
	}
}

// A second generation of the same Workspace changes nothing, and the result
// says so: the diff names the files that stayed.
func TestTargetReportsAnUnchangedGeneration(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	args := []string{
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
	}
	if code, _ := runTarget(t, args...); code != 0 {
		t.Fatal("the first generation failed")
	}
	code, envelope := runTarget(t, args...)
	if code != 0 || !envelope.OK {
		t.Fatalf("the second generation failed: code=%d envelope=%+v", code, envelope)
	}
	if len(envelope.Result.Diff.Changed) != 0 || len(envelope.Result.Diff.Added) != 0 ||
		len(envelope.Result.Diff.Removed) != 0 {
		t.Fatalf("an unchanged generation reported a change: %+v", envelope.Result.Diff)
	}
	if len(envelope.Result.Diff.Kept) == 0 {
		t.Fatal("an unchanged generation reported no kept file")
	}
}

// A published generation whose files a person changed is not replaced without
// -replace. The refusal is a named failure, not a silent overwrite.
func TestTargetRefusesToOverwriteAnEditedGeneration(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	args := []string{
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
	}
	if code, _ := runTarget(t, args...); code != 0 {
		t.Fatal("the first generation failed")
	}
	generated := filepath.Join(outDir, "quantity_is_positive.go")
	raw, err := os.ReadFile(generated)
	if err != nil {
		t.Fatal(err)
	}
	edited := append(append([]byte(nil), raw...), []byte("\n// maintained by the receiving project\n")...)
	if err := os.WriteFile(generated, edited, 0o600); err != nil {
		t.Fatal(err)
	}
	code, envelope := runTargetFailure(t, args...)
	if code == 0 || envelope.OK {
		t.Fatal("an edited generation was replaced without -replace")
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeTargetPublishFailed {
		t.Fatalf("the refusal did not name the publish failure: %+v", envelope.Error)
	}
	kept, err := os.ReadFile(generated)
	if err != nil || string(kept) != string(edited) {
		t.Fatalf("the refusal changed the edited file: %v", err)
	}
	// With -replace the caller says it means to overwrite the edit.
	replaced, envelope := runTarget(t, append(args, "-replace")...)
	if replaced != 0 || !envelope.OK {
		t.Fatalf("-replace did not overwrite: code=%d envelope=%+v", replaced, envelope)
	}
	after, err := os.ReadFile(generated)
	if err != nil || strings.Contains(string(after), "maintained by the receiving project") {
		t.Fatalf("-replace did not replace the edit: %v", err)
	}
}

// A missing or unknown flag is reported as such, before the command tries to
// read a Workspace.
func TestTargetRejectsBadArguments(t *testing.T) {
	for _, trial := range []struct {
		why  string
		args []string
	}{
		{"no workspace", []string{"-out", t.TempDir()}},
		{"no out", []string{"-workspace", "reference/workspace"}},
		{"build without a module", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "-build"}},
		{"unknown flag", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "-no-such-option", "x"}},
		{"a positional argument", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "extra"}},
		{"detail reader without a primary reader", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "-detail-reader", "sales_core/sales_core.order/find_open/sql/postgres"}},
		{"detail input without a detail reader", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres", "-detail-input", "order_id=sales.order.order_id"}},
		{"malformed detail input", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres", "-detail-reader", "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres", "-detail-input", "order_id"}},
		{"duplicate detail input", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres", "-detail-reader", "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres", "-detail-input", "order_id=sales.order.order_id", "-detail-input", "order_id=sales.order.ordered_on"}},
		{"initial filter pattern without primary reader", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "-initial-filter-pattern", "order_entry.find_open"}},
		{"initial filter pattern for C", []string{"-workspace", "reference/workspace", "-out", t.TempDir(), "-target", "c", "-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres", "-initial-filter-pattern", "order_entry.find_open"}},
	} {
		t.Run(trial.why, func(t *testing.T) {
			code, envelope := runTargetFailure(t, trial.args...)
			if code != 2 || envelope.OK {
				t.Fatalf("the bad arguments were accepted: code=%d envelope=%+v", code, envelope)
			}
			if envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument {
				t.Fatalf("the refusal did not name the argument problem: %+v", envelope.Error)
			}
		})
	}
}

// With -atomic the published directory is replaced as a whole, so a member
// the new generation no longer writes does not survive.
func TestTargetAtomicallyReplacesThePublishedDirectory(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	// The first generation writes two rules; the second writes one.
	if code, _ := runTarget(t,
		"-workspace", workspaceRoot, "-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-rule", "sales.order_line.line_number_positive",
	); code != 0 {
		t.Fatal("the first generation failed")
	}
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot, "-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-atomic", "-build", "-module", "example.com/tei-atomic-target",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the atomic generation failed: code=%d error=%v", code, envelope.Error)
	}
	if envelope.Result.Closure == nil {
		t.Fatal("atomic publication omitted the build closure")
	}
	if _, err := os.Stat(filepath.Join(outDir, "build-closure.json")); err != nil {
		t.Fatalf("atomic publication did not write the build closure: %v", err)
	}
	// The retired rule's file is gone: the whole set was replaced.
	entries, err := os.ReadDir(outDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if strings.Contains(entry.Name(), "line_number") {
			t.Fatalf("an atomic publish kept the retired member %s", entry.Name())
		}
	}
	// No staging directory was left in the parent.
	parent := filepath.Dir(outDir)
	parentEntries, err := os.ReadDir(parent)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range parentEntries {
		if strings.HasPrefix(entry.Name(), ".tei-publish-") {
			t.Fatalf("an atomic publish left %s behind", entry.Name())
		}
	}
}

// Self-build witness: TEI's own shipped reference Workspace declares two
// positive rules over two numeric types (a decimal and an integer). The
// command lowers both through the product CLI, builds the application, and
// the built executable answers for both rules. This is the generator running
// on TEI's own rules, not on a fixture.
func TestTargetSelfBuildsTheShippedRulesIntoOneApplication(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-rule", "sales.order_line.line_number_positive",
		"-module", "example.com/tei-self-build",
		"-build",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the self-build generation failed: code=%d error=%v", code, envelope.Error)
	}
	// Both rules were lowered, each with the type its Attribute declares.
	types := map[string]string{}
	for _, rule := range envelope.Result.Rules {
		types[rule.ID] = rule.Type
	}
	if types["sales.order_line.quantity_positive"] != "std.decimal" ||
		types["sales.order_line.line_number_positive"] != "std.integer" {
		t.Fatalf("the lowered rules do not name their types: %v", types)
	}
	if envelope.Result.Closure == nil || len(envelope.Result.Closure.Requirements) != 0 {
		t.Fatalf("the self-build closure is not standard-library only: %+v", envelope.Result.Closure)
	}
	// The closure names both generated rule files among the sources it read.
	named := map[string]bool{}
	for _, source := range envelope.Result.Closure.Sources {
		named[source.Path] = true
	}
	if !named["quantity_is_positive.go"] || !named["line_number_is_positive.go"] {
		t.Fatalf("the closure does not name both rule files: %v", named)
	}

	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, []byte{}, 0o700); err != nil {
		t.Fatal(err)
	}
	// Rebuild from the actual published module, without supplying missing
	// files in the test. Copy the named members to a separate project.
	moduleRaw := readGenerationFile(t, outDir, "go.mod")
	sum := sha256.Sum256(moduleRaw)
	digest := hex.EncodeToString(sum[:])
	if envelope.Result.Closure.Module.Digest != "sha256:"+digest {
		t.Fatal("published go.mod differs from the observed build module")
	}
	rebuildDir := t.TempDir()
	found := false
	for _, file := range envelope.Result.Files {
		raw := readGenerationFile(t, outDir, file.Path)
		if file.Path == "go.mod" && file.SHA256 == digest {
			found = true
		}
		if file.Path != "target-app" && file.Path != "build-closure.json" {
			if err := os.WriteFile(filepath.Join(rebuildDir, file.Path), raw, 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	if !found {
		t.Fatal("manifest does not identify the published module")
	}
	if _, err := os.Stat(filepath.Join(outDir, "go.sum")); !os.IsNotExist(err) {
		t.Fatalf("standard-library application published checksums: %v", err)
	}
	build := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	build.Dir = rebuildDir
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the self-build application did not build: %v\n%s", err, output)
	}
	// One record holds both attributes; the application answers for both rules.
	recordPath := filepath.Join(t.TempDir(), "record.json")
	row := `{"sales.order_line.quantity":"5","sales.order_line.line_number":"3"}`
	if err := os.WriteFile(recordPath, []byte(row), 0o600); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(binary, recordPath)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("the self-build application did not run: %v\n%s", err, output)
	}
	const want = "sales.order_line.line_number_positive:satisfied\nsales.order_line.quantity_positive:satisfied\n"
	if string(output) != want {
		t.Fatalf("the self-build application answered %q, want %q", output, want)
	}
}

// The command is dispatched by name and explained by -h, like every other
// command this CLI offers.
func TestTargetIsDispatchedAndExplained(t *testing.T) {
	if !isAcceptedCommand(targetCommand) {
		t.Fatalf("%q is not an accepted command", targetCommand)
	}
	if !isResultEnvelopeCommand(targetCommand) {
		t.Fatalf("%q does not use the result envelope", targetCommand)
	}
	var out bytes.Buffer
	code, err := runTargetCommand([]string{"-h"}, &out)
	if err != nil || code != 0 {
		t.Fatalf("-h did not answer: code=%d err=%v", code, err)
	}
	text := out.String()
	for _, flag := range []string{"-workspace", "-out", "-rule", "-module", "-build", "-replace"} {
		if !strings.Contains(text, flag) {
			t.Fatalf("the help does not name %s:\n%s", flag, text)
		}
	}
}

// With -build the executable is published beside the sources, so the caller
// can run what the command built. Reporting only a digest of bytes the command
// discarded would leave the caller to build the application itself.
func TestTargetPublishesTheBuiltExecutable(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-module", "example.com/published",
		"-build",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the build failed: code=%d error=%v", code, envelope.Error)
	}
	if envelope.Result.BinaryPath == "" {
		t.Fatal("the result names no published executable")
	}
	// The named file is in the output directory, and it is the bytes whose
	// digest the result reports.
	published := filepath.Join(outDir, envelope.Result.BinaryPath)
	raw, err := os.ReadFile(published)
	if err != nil {
		t.Fatalf("the named executable was not published: %v", err)
	}
	if len(raw) == 0 {
		t.Fatal("the published executable is empty")
	}
	sum := sha256.Sum256(raw)
	if got := "sha256:" + hex.EncodeToString(sum[:]); got != envelope.Result.BinaryDigest {
		t.Fatalf("the published bytes have digest %q, the result names %q", got, envelope.Result.BinaryDigest)
	}
	// The manifest describes the executable, so a later publish verifies it
	// rather than treating it as a file the generation did not write.
	found := false
	for _, file := range envelope.Result.Files {
		if file.Path == envelope.Result.BinaryPath {
			found = true
		}
	}
	if !found {
		t.Fatalf("the manifest does not name the executable %q", envelope.Result.BinaryPath)
	}
}

// Without -build the result names no executable, because none was made.
func TestTargetWithoutBuildNamesNoExecutable(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", filepath.Join(t.TempDir(), "app"),
		"-rule", "sales.order_line.quantity_positive",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the generation failed: code=%d error=%v", code, envelope.Error)
	}
	if envelope.Result.BinaryPath != "" || envelope.Result.BinaryDigest != "" {
		t.Fatalf("a generation without -build named an executable: %q %q",
			envelope.Result.BinaryPath, envelope.Result.BinaryDigest)
	}
}

// The generated application really runs: the command's output is a program
// that answers from the rule it was generated from.
func TestTheGeneratedApplicationRuns(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	outDir := filepath.Join(t.TempDir(), "app")
	code, _ := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
	)
	if code != 0 {
		t.Fatal("the generation failed")
	}
	goMod := "module example.com/generated-app\n\ngo 1.23\n"
	if err := os.WriteFile(filepath.Join(outDir, "go.mod"), []byte(goMod), 0o600); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	build := exec.Command("go", "build", "-trimpath", "-o", binary, ".")
	build.Dir = outDir
	build.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOPROXY=off", "GOSUMDB=off", "GOTOOLCHAIN=local")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the generated application did not build: %v\n%s", err, output)
	}
	recordPath := filepath.Join(t.TempDir(), "record.json")
	if err := os.WriteFile(recordPath, []byte(`{"sales.order_line.quantity":"5"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	run := exec.Command(binary, recordPath)
	output, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("the generated application did not run: %v\n%s", err, output)
	}
	const want = "sales.order_line.quantity_positive:satisfied\n"
	if string(output) != want {
		t.Fatalf("the generated application answered %q, want %q", output, want)
	}
}

// An older publication can contain a module supplied by the receiving project.
// Publishing a built module must not silently take ownership of it.
func TestTargetBuildPreservesUnmanagedModuleFiles(t *testing.T) {
	workspace := filepath.Join("..", "..", "reference", "workspace")
	for _, tc := range []struct {
		name   string
		member string
		atomic bool
		build  bool
	}{
		{"module", "go.mod", false, true},
		{"checksums", "go.sum", true, true},
		{"source-only-module", "go.mod", true, false},
		{"source-only-checksums", "go.sum", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), "app")
			args := []string{"-workspace", workspace, "-out", dir, "-no-checkout",
				"-rule", "sales.order_line.line_number_positive"}
			if code, envelope := runTarget(t, args...); code != 0 || !envelope.OK {
				t.Fatalf("source publication: %d %+v", code, envelope.Error)
			}
			before := readGenerationFile(t, dir, "codegen-manifest.json")
			marker := []byte("receiving project file\n")
			path := filepath.Join(dir, tc.member)
			if err := os.WriteFile(path, marker, 0o600); err != nil {
				t.Fatal(err)
			}
			// Also keep a generated member as an independent witness that
			// neither the directory nor the old record was replaced.
			previousSource := readGenerationFile(t, dir, "app.go")
			if tc.build {
				args = append(args, "-module", "example.com/generated", "-build", "-replace")
			}
			if tc.atomic {
				args = append(args, "-atomic")
			}
			code, envelope := runTargetFailure(t, args...)
			if code == 0 || envelope.OK || envelope.Error == nil ||
				!strings.Contains(envelope.Error.Message, "unmanaged "+tc.member) {
				t.Fatalf("expected refusal, got %d %+v", code, envelope)
			}
			if !bytes.Equal(readGenerationFile(t, dir, tc.member), marker) ||
				!bytes.Equal(readGenerationFile(t, dir, "codegen-manifest.json"), before) ||
				!bytes.Equal(readGenerationFile(t, dir, "app.go"), previousSource) {
				t.Fatal("refusal changed the previous publication or its project file")
			}
		})
	}
}
