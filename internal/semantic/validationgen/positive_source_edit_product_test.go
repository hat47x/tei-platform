package validationgen_test

import (
	"bytes"
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/codegen/inputrecord"
	"tei/internal/codegen/record"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// A selected Markdown Rule must determine generated Go. Updating its actual
// predicate (not a hand-built semantic.Validation) must change the generated
// read target and the decision of an independent Go process.
func TestPositiveGoLoweringTracksSelectedMarkdownSourceEdit(t *testing.T) {
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot locate test source")
	}
	repoRoot := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	fixture := filepath.Join(repoRoot, "internal", "workspace", "testdata", "tei-md-rule")
	root := t.TempDir()

	const nativePath = "semantic/sales/order.tei"
	const rulePath = "semantic/sales/order-line-rules.tei.md"
	for _, name := range []string{"tei.workspace.yaml", nativePath, rulePath} {
		original, err := os.ReadFile(filepath.Join(fixture, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		target := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(target), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, original, 0600); err != nil {
			t.Fatal(err)
		}
	}

	// The existing fixture's line_number has type std.integer, which this
	// deliberately narrow lowering must reject. Add a second std.decimal
	// attribute only to the isolated test workspace; never alter the fixture.
	nativeFile := filepath.Join(root, filepath.FromSlash(nativePath))
	native, err := os.ReadFile(nativeFile)
	if err != nil {
		t.Fatal(err)
	}
	const anchor = "    attribute quantity type std.decimal"
	if strings.Count(string(native), anchor) != 1 {
		t.Fatal("expected one quantity declaration in product fixture")
	}
	native = []byte(strings.Replace(string(native), anchor,
		anchor+"\n    attribute bonusQuantity type std.decimal", 1))
	if err := os.WriteFile(nativeFile, native, 0600); err != nil {
		t.Fatal(err)
	}

	const ruleID = "sales.order_line.quantity_positive"
	const firstAttribute = "sales.order_line.quantity"
	const secondAttribute = "sales.order_line.bonus_quantity"
	subject := sourceindex.Subject{Kind: "semantic-validation", ID: ruleID}

	// The input record is the product one (#5774), built from the same Load
	// that supplies the Rule. Nothing here re-reads the Workspace after
	// generation, so the record names the bytes that were lowered.
	type generation struct {
		out      goemit.Output
		index    sourceindex.Index
		input    []byte
		manifest record.Manifest
	}
	generatorPin := record.GeneratorPin{
		ID:           "goemit",
		Version:      "1.0.0",
		SourceDigest: record.Fingerprint([]byte("goemit Generator Source")),
	}
	loadAndLower := func(expectedPath string) generation {
		t.Helper()
		loaded, err := workspace.Load(root)
		if err != nil {
			t.Fatalf("selected product Workspace.Load: %v", err)
		}
		if len(loaded.AuthoringSources) != 1 ||
			loaded.AuthoringSources[0].Language.LanguageID != "tei.rule-authoring" ||
			loaded.AuthoringSources[0].Language.ContractVersion != "v0" {
			t.Fatalf("wrong selected language: %+v", loaded.AuthoringSources)
		}
		index, readSource, err := workspace.IndexedLoadedSnapshot(root, loaded)
		if err != nil {
			t.Fatalf("build same-load index: %v", err)
		}
		refs := index.ReferencesFor(subject)
		if len(refs) != 1 || refs[0].ArtifactPath != expectedPath ||
			refs[0].Role != sourceindex.RoleDefinition {
			t.Fatalf("selected rule source not uniquely indexed: %+v", refs)
		}
		source, err := readSource(refs[0].ArtifactPath)
		if err != nil {
			t.Fatal(err)
		}
		start, end := refs[0].Range.Start.Offset, refs[0].Range.End.Offset
		if start < 0 || end > len(source) || start >= end ||
			string(source[start:end]) != ruleID {
			t.Fatalf("rule ID range not backed by the selected original bytes: %+v", refs[0])
		}

		var selected semantic.Validation
		var attributeType core.CanonicalID
		for _, ns := range loaded.World.Semantics {
			for _, rule := range ns.Validations {
				if string(rule.ID) == ruleID {
					if selected.ID != "" {
						t.Fatal("ambiguous Rule ID")
					}
					selected = rule
				}
			}
		}
		if selected.ID != ruleID || selected.Kind != semantic.ValidationPositive {
			t.Fatalf("unexpected Rule after actual Load: %+v", selected)
		}
		for _, ns := range loaded.World.Semantics {
			for _, data := range ns.Data {
				for _, attr := range data.Attributes {
					if attr.ID == selected.Attribute {
						if attributeType != "" {
							t.Fatalf("ambiguous Attribute %s", selected.Attribute)
						}
						attributeType = attr.TypeRef
					}
				}
			}
		}
		if attributeType != "std.decimal" {
			t.Fatalf("unresolved or changed type for %s: %s", selected.Attribute, attributeType)
		}
		out := goemit.Emit(goemit.Input{PackageName: "main", Rules: []goemit.Rule{{Validation: selected, AttributeType: attributeType}}})
		if err := out.Err(); err != nil {
			t.Fatalf("lower actual selected Rule: %v", err)
		}
		// The record comes out of this Load, not a later read of root.
		inputRecord, err := inputrecord.FromLoad(loaded, inputrecord.Options{
			Root:      root,
			Rule:      ruleID,
			Generator: generatorPin,
			Target:    record.TargetPin{Language: "go", Package: "main"},
		})
		if err != nil {
			t.Fatalf("build the input record of this Load: %v", err)
		}
		input, err := inputRecord.Bytes()
		if err != nil {
			t.Fatalf("serialize the input record: %v", err)
		}
		manifest, err := out.ManifestFor(inputRecord, goemit.Writer)
		if err != nil {
			t.Fatalf("bind the manifest to the input record: %v", err)
		}
		if err := manifest.Validate(); err != nil {
			t.Fatalf("bound manifest: %v", err)
		}
		return generation{out: out, index: index, input: input, manifest: manifest}
	}
	ruleGo := func(out goemit.Output) []byte { return out.File(out.Trace[0].File) }
	binding := func(out goemit.Output) goemittest.Binding { return goemittest.SingleBinding(t, out) }

	// Inputs remain identical across both processes: quantity=0 and bonus=2.
	// Only the Markdown predicate selects which field the generated Go is
	// bound to; the harness reads the field the Trace binds to the check
	// function and reports what it read.
	inputs := []goemittest.Case{
		{Name: "fixed", Row: map[string]goemittest.Cell{
			firstAttribute:  {Text: "0"},
			secondAttribute: {Text: "2"},
		}},
		{Name: "missing"},
		{Name: "null", Row: map[string]goemittest.Cell{
			firstAttribute:  {Null: true},
			secondAttribute: {Null: true},
		}},
	}
	runGenerated := func(gen generation, want, attr string) [sha256.Size]byte {
		t.Helper()
		files := goemittest.Program(t, gen.out, inputs)
		files["input-record.json"] = gen.input
		files["input_evidence.go"] = []byte(inputEvidenceProgram)
		module := goemittest.WriteModule(t, files)
		storedInput, err := os.ReadFile(filepath.Join(module, "input-record.json"))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%x", sha256.Sum256(storedInput)); got != gen.manifest.Input {
			t.Fatalf("input bytes do not match Manifest.Input: %s", got)
		}
		emitted := make(map[string][]byte)
		for _, member := range gen.manifest.Files {
			content, err := os.ReadFile(filepath.Join(module, member.Path))
			if err != nil {
				t.Fatal(err)
			}
			if got := fmt.Sprintf("%x", sha256.Sum256(content)); got != member.SHA256 {
				t.Fatalf("bytes of %s used by the standalone module differ from the manifest", member.Path)
			}
			emitted[member.Path] = content
		}
		traces, err := gen.out.TraceLines(goemit.Writer)
		if err != nil || len(traces) != 2 {
			t.Fatalf("expected one decision and one check: %+v, %v", traces, err)
		}
		for _, trace := range traces {
			lines := strings.Split(string(emitted[trace.File]), "\n")
			first, last := trace.Lines[0], trace.Lines[1]
			if trace.Element != ruleID || first < 1 || last > len(lines) || first > last ||
				!strings.Contains(strings.Join(lines[first-1:last], "\n"), "func "+trace.Symbol+"(") {
				t.Fatalf("trace does not locate the selected rule in the built module: %+v", trace)
			}
		}
		executable := filepath.Join(t.TempDir(), "positive")
		if runtime.GOOS == "windows" {
			executable += ".exe"
		}
		goemittest.RunGo(t, module, "build", "-trimpath", "-o", executable, ".")
		binary, err := os.ReadFile(executable)
		if err != nil {
			t.Fatal(err)
		}
		info, err := buildinfo.Read(bytes.NewReader(binary))
		if err != nil {
			t.Fatal(err)
		}
		goVersion := strings.TrimSpace(string(goemittest.RunGo(t, module, "env", "GOVERSION")))
		if info.Path != goemittest.ModulePath || info.GoVersion != goVersion {
			t.Fatalf("unexpected binary build info: %s, %s (build Go %s)", info.Path, info.GoVersion, goVersion)
		}
		binaryDigest := sha256.Sum256(binary)
		response, err := exec.CommandContext(t.Context(), executable).CombinedOutput()
		if err != nil {
			t.Fatalf("run built artifact: %v\n%s", err, response)
		}
		wantResponse := "input:" + gen.manifest.Input + "\n" + want +
			"missing:undecided:1:" + attr + "\nnull:undecided:1:" + attr + "\n"
		if string(response) != wantResponse {
			t.Fatalf("built artifact response=%q, want=%q", response, wantResponse)
		}
		retained, err := os.ReadFile(executable)
		if err != nil || binaryDigest != sha256.Sum256(retained) {
			t.Fatalf("built artifact changed during observation: %v", err)
		}
		return binaryDigest
	}

	before := loadAndLower(rulePath)
	if binding(before.out) != (goemittest.Binding{Check: "CheckQuantityIsPositive", Parameter: "quantity", Attribute: firstAttribute}) {
		t.Fatal("initial generated Go is not bound to the selected quantity Attribute")
	}
	runGenerated(before, "fixed:not-satisfied:1:"+firstAttribute+"\n", firstAttribute)

	ruleFile := filepath.Join(root, filepath.FromSlash(rulePath))
	original, err := os.ReadFile(ruleFile)
	if err != nil {
		t.Fatal(err)
	}
	const oldPredicate = "sales.order_line.quantity is positive"
	const newPredicate = "sales.order_line.bonus_quantity is positive"
	if strings.Count(string(original), oldPredicate) != 1 {
		t.Fatal("fixture has no unique original quantity predicate")
	}
	edited := []byte(strings.Replace(string(original), oldPredicate, newPredicate, 1))
	if err := os.WriteFile(ruleFile, edited, 0600); err != nil {
		t.Fatal(err)
	}
	if err := before.index.Validate(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	}); err == nil {
		t.Fatal("old Source Index remained valid after actual Markdown edit")
	}

	after := loadAndLower(rulePath)
	if bytes.Equal(ruleGo(before.out), ruleGo(after.out)) ||
		binding(after.out) != (goemittest.Binding{Check: "CheckBonusQuantityIsPositive", Parameter: "bonusQuantity", Attribute: secondAttribute}) ||
		bytes.Contains(ruleGo(after.out), []byte("func CheckQuantityIsPositive(")) {
		t.Fatal("edited selected Rule did not change the generated Go binding")
	}
	if before.manifest.Input == after.manifest.Input {
		t.Fatal("edited Source retained the input digest")
	}
	if err := after.index.Validate(func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
	}); err != nil {
		t.Fatalf("fresh Load Index is invalid: %v", err)
	}
	afterBinary := runGenerated(after, "fixed:satisfied:1:"+secondAttribute+"\n", secondAttribute)

	const movedPath = "semantic/sales/moved-rules.tei.md"
	if err := os.Rename(ruleFile, filepath.Join(root, filepath.FromSlash(movedPath))); err != nil {
		t.Fatal(err)
	}
	moved := loadAndLower(movedPath)
	if !bytes.Equal(ruleGo(after.out), ruleGo(moved.out)) ||
		!reflect.DeepEqual(after.manifest.Files, moved.manifest.Files) {
		t.Fatal("moving identical Source changed the generated files")
	}
	if after.manifest.Input == moved.manifest.Input {
		t.Fatal("moving identical Source retained the input digest")
	}
	movedBinary := runGenerated(moved, "fixed:satisfied:1:"+secondAttribute+"\n", secondAttribute)
	if afterBinary == movedBinary {
		t.Fatal("binary digest did not change when the embedded input changed")
	}
}

// Reporting the digest of embedded bytes avoids injecting an unchecked
// manifest digest into the response.
const inputEvidenceProgram = `package main

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
)

//go:embed input-record.json
var consumedInput []byte

func init() {
	fmt.Printf("input:%x\n", sha256.Sum256(consumedInput))
}
`

// A completed generated module must remain editable with ordinary Go tooling
// after the TEI generator has left the workflow. This is an E3 reference
// characterization, not proof that the full product or every Provider can exit.
func TestGeneratedPositiveGoCanBeMaintainedWithoutRegeneration(t *testing.T) {
	const attribute = "sales.order_line.quantity"
	rule := semantic.Validation{
		ID:        "sales.order_line.quantity_positive",
		Kind:      semantic.ValidationPositive,
		Attribute: attribute,
	}
	out := goemit.Emit(goemit.Input{
		PackageName: "main",
		Rules:       []goemit.Rule{{Validation: rule, AttributeType: "std.decimal"}},
	})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	files := goemittest.Program(t, out, []goemittest.Case{
		{Name: "zero", Row: map[string]goemittest.Cell{attribute: {Text: "0"}}},
	})
	if imports, err := goemittest.TEIImports(files); err != nil || len(imports) != 0 {
		t.Fatalf("standalone generated source imports TEI: %v, %v", imports, err)
	}
	module := goemittest.WriteModule(t, files)

	// Keep generation evidence as history, not as a declaration that all
	// future native changes still came from the emitter. This rule is
	// supplied directly to Emit, so no Workspace input record is claimed.
	originalManifest := out.Manifest(goemit.Writer)
	if err := originalManifest.Validate(); err != nil {
		t.Fatal(err)
	}
	if originalManifest.Input != "" || len(originalManifest.Files) < 2 {
		t.Fatal("expected emitted members without a bound Workspace input record")
	}
	history, err := json.MarshalIndent(originalManifest, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	const historyPath = "generation-history.json"
	if err := os.WriteFile(filepath.Join(module, historyPath), history, 0600); err != nil {
		t.Fatal(err)
	}
	// Validate checks the record's shape, not the bytes on disk. Observe
	// the actual members separately, using the original digests.
	changedMembers := func(dir string) []string {
		t.Helper()
		var changed []string
		for _, member := range originalManifest.Files {
			content, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(member.Path)))
			if err != nil {
				t.Fatal(err)
			}
			if fmt.Sprintf("%x", sha256.Sum256(content)) != member.SHA256 {
				changed = append(changed, member.Path)
			}
		}
		return changed
	}
	if changed := changedMembers(module); len(changed) != 0 {
		t.Fatalf("initial generated members differ: %v", changed)
	}

	before := string(goemittest.RunGo(t, module, "run", "."))
	wantBefore := "zero:not-satisfied:1:" + attribute + "\n"
	if before != wantBefore {
		t.Fatalf("baseline result=%q, want=%q", before, wantBefore)
	}

	const originalDesign = "# Quantity check\n\nOnly positive quantities satisfy the rule. Zero and negative quantities are invalid. Missing values remain undecided.\n"
	if err := os.WriteFile(filepath.Join(module, "DESIGN.md"), []byte(originalDesign), 0600); err != nil {
		t.Fatal(err)
	}

	// Copy the last successful generated Go project into a second clean
	// directory, then remove the generation workspace. The recipient must
	// build and test from retained native sources, not from a live TEI export
	// directory or a link to its files.
	handoff := t.TempDir()
	if err := filepath.Walk(module, func(path string, info os.FileInfo, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(module, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		destination := filepath.Join(handoff, rel)
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("handoff includes a symlink: %s", path)
		}
		if info.IsDir() {
			return os.MkdirAll(destination, 0700)
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("handoff includes an unsupported file: %s", path)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(destination, data, 0600)
	}); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(module); err != nil {
		t.Fatal(err)
	}
	module = handoff
	if changed := changedMembers(module); len(changed) != 0 {
		t.Fatalf("copied generated members differ: %v", changed)
	}
	if got := string(goemittest.RunGo(t, module, "run", ".")); got != wantBefore {
		t.Fatalf("copied project result=%q, want=%q", got, wantBefore)
	}

	// Maintain the rule and its callers as ordinary Go code. Do not reload
	// *.tei.md, call the emitter, or depend on TEI APIs.
	generated := filepath.Join(module, filepath.FromSlash(out.Trace[0].File))
	source, err := os.ReadFile(generated)
	if err != nil {
		t.Fatal(err)
	}
	const previous = "return quantity.Sign() > 0"
	const revised = "return quantity.Sign() >= 0"
	if bytes.Count(source, []byte(previous)) != 1 {
		t.Fatalf("expected exactly one editable decision in %s", generated)
	}
	// The handoff changes the business meaning. Rename both functions and
	// update their prose rather than preserving a misleading positive rule.
	maintained := strings.NewReplacer(
		previous, revised,
		"QuantityIsPositive", "QuantityIsNonNegative",
		"0 より大きい", "0 以上",
		"sales.order_line.quantity_positive", "sales.order_line.quantity_non_negative",
		"Code generated by TEI from sales.order_line.quantity_positive; DO NOT EDIT.", "Originally generated by TEI from sales.order_line.quantity_positive; now maintained by the receiving Go project.",
	).Replace(string(source))
	if !strings.Contains(maintained, revised) ||
		!strings.Contains(maintained, "CheckQuantityIsNonNegative") ||
		!strings.Contains(maintained, "0 以上") ||
		strings.Contains(maintained, "0 より大きい") ||
		strings.Contains(maintained, "QuantityIsPositive") ||
		strings.Contains(maintained, "DO NOT EDIT") {
		t.Fatal("maintained rule still describes the old generated behavior")
	}
	if err := os.WriteFile(generated, []byte(maintained), 0600); err != nil {
		t.Fatal(err)
	}
	// The old trace is historical: it names the original symbol and
	// bytes, not the new native implementation.
	if bytes.Equal(source, []byte(maintained)) || out.Trace[0].Check != "CheckQuantityIsPositive" {
		t.Fatal("expected historical trace and changed native source")
	}

	bindingPath := filepath.Join(module, "binding.go")
	bindingSource, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	const oldBinding = "var boundCheck = CheckQuantityIsPositive"
	if strings.Count(string(bindingSource), oldBinding) != 1 {
		t.Fatal("expected the original generated caller")
	}
	updatedBinding := strings.NewReplacer(
		oldBinding, "var boundCheck = CheckQuantityIsNonNegative",
		"The attribute and function below come from the Trace of goemit.Emit.", "The attribute and function below are maintained by the receiving Go project.",
	).Replace(string(bindingSource))
	if err := os.WriteFile(bindingPath, []byte(updatedBinding), 0600); err != nil {
		t.Fatal(err)
	}

	// The receiving Go project owns both its new test and its Markdown
	// description. No TEI-only export command is involved in maintenance.
	wantAfter := "zero:satisfied:1:" + attribute + "\n"
	nativeTest := `package main
import "testing"

func TestHandoffRule(t *testing.T) {
	for _, tc := range []struct{ input, want string }{
		{"-1", "not-satisfied"},
		{"0", "satisfied"},
		{"1", "satisfied"},
	} {
		value, err := ParseDecimal(tc.input)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(CheckQuantityIsNonNegative(value)); got != tc.want {
			t.Fatalf("input %q: got %q, want %q", tc.input, got, tc.want)
		}
	}
	if got := string(CheckQuantityIsNonNegative(nil)); got != "undecided" {
		t.Fatalf("missing value: got %q, want undecided", got)
	}
}
`
	if err := os.WriteFile(filepath.Join(module, "handoff_test.go"), []byte(nativeTest), 0600); err != nil {
		t.Fatal(err)
	}
	designPath := filepath.Join(module, "DESIGN.md")
	if original, err := os.ReadFile(designPath); err != nil || string(original) != originalDesign {
		t.Fatalf("original design did not survive handoff: %v", err)
	}
	const design = "# Quantity check after handoff\n\nCheckQuantityIsNonNegative accepts zero and positive quantities. Negative values remain invalid. Missing values remain undecided. This is a post-TEI maintenance change, not a TEI model revision.\n"
	if err := os.WriteFile(designPath, []byte(design), 0600); err != nil {
		t.Fatal(err)
	}
	if got := string(goemittest.RunGo(t, module, "run", ".")); got != wantAfter {
		t.Fatalf("maintained Go result=%q, want=%q", got, wantAfter)
	}
	goemittest.RunGo(t, module, "test", "./...")

	// The old record is still well formed and retained byte-for-byte,
	// but it no longer describes the current rule file. Other emitted
	// members remain unchanged; the receiver's files are not retroactively
	// included in the original generator's evidence.
	retainedHistory, err := os.ReadFile(filepath.Join(module, historyPath))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(retainedHistory, history) {
		t.Fatal("native maintenance rewrote the historical manifest")
	}
	var retainedManifest record.Manifest
	if err := json.Unmarshal(retainedHistory, &retainedManifest); err != nil {
		t.Fatal(err)
	}
	if err := retainedManifest.Validate(); err != nil {
		t.Fatal(err)
	}
	if changed := changedMembers(module); !reflect.DeepEqual(changed, []string{out.Trace[0].File}) {
		t.Fatalf("changed generated members=%v, want only %s", changed, out.Trace[0].File)
	}
}

// Leaving TEI for one rule must not require leaving it for every rule.
// This is a native-package reference, not a product regeneration or
// ownership-policy implementation. Shared generated files may be reused
// only when the candidate bytes agree with the retained files.
func TestNativeRuleAndGeneratedRuleCanCoexist(t *testing.T) {
	retired := goemit.Rule{
		Validation: semantic.Validation{
			ID:        "sales.order_line.quantity_positive",
			Kind:      semantic.ValidationPositive,
			Attribute: "sales.order_line.quantity",
		},
		AttributeType: "std.decimal",
	}
	managed := goemit.Rule{
		Validation: semantic.Validation{
			ID:        "sales.order_line.bonus_quantity_positive",
			Kind:      semantic.ValidationPositive,
			Attribute: "sales.order_line.bonus_quantity",
		},
		AttributeType: "std.decimal",
	}
	original := goemit.Emit(goemit.Input{
		PackageName: "rules",
		Rules:       []goemit.Rule{retired, managed},
	})
	if err := original.Err(); err != nil {
		t.Fatal(err)
	}
	var retiredFile, managedFile string
	for _, trace := range original.Trace {
		switch trace.Element {
		case retired.Validation.ID:
			retiredFile = trace.File
		case managed.Validation.ID:
			managedFile = trace.File
		}
	}
	if retiredFile == "" || managedFile == "" || retiredFile == managedFile {
		t.Fatal("expected distinct rule files")
	}
	module := goemittest.WriteModule(t, goemittest.Files(original))
	retiredPath := filepath.Join(module, filepath.FromSlash(retiredFile))
	source, err := os.ReadFile(retiredPath)
	if err != nil {
		t.Fatal(err)
	}
	const oldDecision = "return quantity.Sign() > 0"
	if bytes.Count(source, []byte(oldDecision)) != 1 {
		t.Fatal("expected one native decision to edit")
	}
	native := strings.NewReplacer(
		oldDecision, "return quantity.Sign() >= 0",
		"QuantityIsPositive", "QuantityIsNonNegative",
		"0 より大きい", "0 以上",
		"Code generated by TEI from sales.order_line.quantity_positive; DO NOT EDIT.", "Originally generated by TEI; maintained by the receiving Go project.",
	).Replace(string(source))
	if err := os.WriteFile(retiredPath, []byte(native), 0600); err != nil {
		t.Fatal(err)
	}

	// Regenerate only the rule that is still managed. A display-name
	// change makes the regeneration observable without changing its
	// numeric meaning. Do not pass the retired rule back to Emit.
	managed.DisplayName = "追加数量は正の数"
	candidate := goemit.Emit(goemit.Input{
		PackageName: "rules",
		Rules:       []goemit.Rule{managed},
	})
	if err := candidate.Err(); err != nil {
		t.Fatal(err)
	}
	if len(candidate.Trace) != 1 || candidate.Trace[0].File != managedFile {
		t.Fatal("regeneration did not select only the managed rule")
	}
	if bytes.Equal(original.File(managedFile), candidate.File(managedFile)) {
		t.Fatal("managed rule regeneration had no observable change")
	}

	// This explicit reference-only publication checks every destination
	// before writing the selected file. It does not define a product
	// ownership manifest or a general partial regeneration protocol.
	checkCandidate := func() error {
		for _, file := range candidate.Files {
			if file.Path == retiredFile {
				return fmt.Errorf("candidate targets retired rule %s", file.Path)
			}
			if file.Path == managedFile {
				continue
			}
			retained, err := os.ReadFile(filepath.Join(module, filepath.FromSlash(file.Path)))
			if err != nil {
				return err
			}
			if !bytes.Equal(retained, file.Content) {
				return fmt.Errorf("shared file %s differs", file.Path)
			}
		}
		return nil
	}
	sharedPath := filepath.Join(module, "result.go")
	shared, err := os.ReadFile(sharedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sharedPath, append(append([]byte(nil), shared...), []byte("\n// local native change\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkCandidate(); err == nil {
		t.Fatal("changed shared dependency was accepted")
	}
	managedPath := filepath.Join(module, filepath.FromSlash(managedFile))
	if unchanged, err := os.ReadFile(managedPath); err != nil || !bytes.Equal(unchanged, original.File(managedFile)) {
		t.Fatalf("rejected candidate changed the managed rule: %v", err)
	}
	if err := os.WriteFile(sharedPath, shared, 0600); err != nil {
		t.Fatal(err)
	}
	if err := checkCandidate(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(managedPath, candidate.File(managedFile), 0600); err != nil {
		t.Fatal(err)
	}
	if retained, err := os.ReadFile(retiredPath); err != nil || string(retained) != native {
		t.Fatalf("managed regeneration changed the retired rule: %v", err)
	}

	// Ordinary Go tests of both rules in the same package use independent
	// expectations. In particular, the same zero input now has different
	// results because the retired rule was intentionally changed.
	const nativeTest = `package rules

import "testing"

func TestCoexistence(t *testing.T) {
	for _, tc := range []struct{ text, native, managed string }{
		{"-1", "not-satisfied", "not-satisfied"},
		{"0", "satisfied", "not-satisfied"},
		{"1", "satisfied", "satisfied"},
	} {
		value, err := ParseDecimal(tc.text)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(CheckQuantityIsNonNegative(value)); got != tc.native {
			t.Fatalf("native %s: %s, want %s", tc.text, got, tc.native)
		}
		if got := string(CheckBonusQuantityIsPositive(value)); got != tc.managed {
			t.Fatalf("managed %s: %s, want %s", tc.text, got, tc.managed)
		}
	}
	if string(CheckQuantityIsNonNegative(nil)) != "undecided" ||
		string(CheckBonusQuantityIsPositive(nil)) != "undecided" {
		t.Fatal("missing values must remain undecided")
	}
}
`
	if err := os.WriteFile(filepath.Join(module, "coexistence_test.go"), []byte(nativeTest), 0600); err != nil {
		t.Fatal(err)
	}
	goemittest.RunGo(t, module, "test", "./...")

	// Change the attribute of the managed rule, retaining its semantic ID.
	// Both its Go file and symbols must now change. The retired rule and
	// its documentation remain native-owned.
	managed.Validation.Attribute = "sales.order_line.adjusted_quantity"
	renamed := goemit.Emit(goemit.Input{
		PackageName: "rules",
		Rules:       []goemit.Rule{managed},
	})
	if err := renamed.Err(); err != nil {
		t.Fatal(err)
	}
	const oldManagedFile = "bonus_quantity_is_positive.go"
	const newManagedFile = "adjusted_quantity_is_positive.go"
	if managedFile != oldManagedFile || len(renamed.Trace) != 1 {
		t.Fatal("unexpected managed rule selection")
	}
	trace := renamed.Trace[0]
	if trace.Element != managed.Validation.ID ||
		trace.Attribute != managed.Validation.Attribute ||
		trace.File != newManagedFile ||
		trace.Decision != "AdjustedQuantityIsPositive" ||
		trace.Check != "CheckAdjustedQuantityIsPositive" {
		t.Fatalf("unexpected renamed trace: %+v", trace)
	}
	const nativeDesign = "# Native quantity rule\n\nZero and positive quantities satisfy the native rule. Missing values remain undecided.\n"
	if err := os.WriteFile(filepath.Join(module, "DESIGN.md"), []byte(nativeDesign), 0600); err != nil {
		t.Fatal(err)
	}

	// Snapshot the accepted old package before constructing the next one.
	// The expected members in this fixture are explicit; do not infer
	// ownership from a file's absence in the new generator manifest.
	readMembers := func(dir string) map[string][]byte {
		t.Helper()
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		members := make(map[string][]byte, len(entries))
		for _, entry := range entries {
			if !entry.Type().IsRegular() {
				t.Fatalf("unexpected package member: %s", entry.Name())
			}
			content, err := os.ReadFile(filepath.Join(dir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			members[entry.Name()] = content
		}
		return members
	}
	oldMembers := readMembers(module)
	if len(oldMembers) != 7 || retiredFile != "quantity_is_positive.go" {
		t.Fatal("unexpected accepted package membership")
	}
	nextFiles := map[string][]byte{}
	for _, name := range []string{"go.mod", retiredFile, "result.go", "decimal.go", "DESIGN.md"} {
		content, ok := oldMembers[name]
		if !ok {
			t.Fatalf("missing retained member %s", name)
		}
		nextFiles[name] = content
	}
	for _, file := range renamed.Files {
		if file.Path == newManagedFile {
			nextFiles[file.Path] = file.Content
			continue
		}
		if file.Path != "result.go" && file.Path != "decimal.go" {
			t.Fatalf("unexpected generated destination %s", file.Path)
		}
		if !bytes.Equal(nextFiles[file.Path], file.Content) {
			t.Fatalf("shared member %s changed", file.Path)
		}
	}
	nextFiles["coexistence_test.go"] = []byte(strings.ReplaceAll(nativeTest, "CheckBonusQuantityIsPositive", "CheckAdjustedQuantityIsPositive"))
	if len(nextFiles) != 7 || len(nextFiles[newManagedFile]) == 0 {
		t.Fatal("new package is incomplete")
	}

	// A stale rule with different Go symbols still compiles and passes
	// the updated tests. Exact package membership must be checked too.
	staleFiles := make(map[string][]byte, len(nextFiles)+1)
	for name, content := range nextFiles {
		staleFiles[name] = content
	}
	staleFiles[oldManagedFile] = oldMembers[oldManagedFile]
	stale := goemittest.WriteModule(t, staleFiles)
	goemittest.RunGo(t, stale, "test", "./...")
	if reflect.DeepEqual(readMembers(stale), nextFiles) {
		t.Fatal("accepted a package with an obsolete generated member")
	}

	// Build and test the clean candidate, without deleting anything from
	// the old accepted package. The old rule remains in that package only.
	next := goemittest.WriteModule(t, nextFiles)
	goemittest.RunGo(t, next, "test", "./...")
	if got := readMembers(next); !reflect.DeepEqual(got, nextFiles) {
		t.Fatalf("new package differs from its expected file set: %d members", len(got))
	}
	if got := readMembers(module); !reflect.DeepEqual(got, oldMembers) {
		t.Fatal("constructing the next package modified the accepted old package")
	}
}
