package validationgen_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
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

	// This record is local to the pilot. The full input schema and generator
	// lock are owned by #5774.
	type inputRecord struct {
		Workspace      workspace.ManifestIdentity `json:"workspace"`
		SourceRevision string                     `json:"sourceRevision"`
		Rule           sourceindex.Reference      `json:"rule"`
		RuleDigest     string                     `json:"ruleDigest"`
		Package        string                     `json:"package"`
	}
	type generation struct {
		out      goemit.Output
		index    sourceindex.Index
		input    []byte
		manifest record.Manifest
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
		input, err := json.Marshal(inputRecord{
			Workspace:      loaded.ManifestIdentity(),
			SourceRevision: sourceindex.ModelRevision(index),
			Rule:           refs[0],
			RuleDigest:     fmt.Sprintf("%x", sha256.Sum256(source)),
			Package:        "main",
		})
		if err != nil {
			t.Fatal(err)
		}
		manifest := out.Manifest(goemit.Writer)
		manifest.Input = fmt.Sprintf("%x", sha256.Sum256(input))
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
	inputs := []goemittest.Case{{Name: "fixed", Row: map[string]goemittest.Cell{
		firstAttribute:  {Text: "0"},
		secondAttribute: {Text: "2"},
	}}}
	runGenerated := func(gen generation, want string) {
		t.Helper()
		module := goemittest.WriteModule(t, goemittest.Program(t, gen.out, inputs))
		inputFile := filepath.Join(t.TempDir(), "input.json")
		if err := os.WriteFile(inputFile, gen.input, 0600); err != nil {
			t.Fatal(err)
		}
		storedInput, err := os.ReadFile(inputFile)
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
		if got := string(goemittest.RunGo(t, module, "run", ".")); got != want {
			t.Fatalf("generated Go run output=%q, want=%q", got, want)
		}
	}

	before := loadAndLower(rulePath)
	if binding(before.out) != (goemittest.Binding{Check: "CheckQuantityIsPositive", Parameter: "quantity", Attribute: firstAttribute}) {
		t.Fatal("initial generated Go is not bound to the selected quantity Attribute")
	}
	runGenerated(before, "fixed:not-satisfied:1:"+firstAttribute+"\n")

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
	runGenerated(after, "fixed:satisfied:1:"+secondAttribute+"\n")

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
	runGenerated(moved, "fixed:satisfied:1:"+secondAttribute+"\n")
}
