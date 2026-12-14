package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/syntax"
)

// The DSL surface projects a one-concept Workspace (type values, a macro-made
// Data, a Relation with a qualified key, an selected operator and a rule). The
// projection must pass the product's own validate, not only load back. This test
// runs the product validate entry on the checked-in projection so a product-side
// change that would reject the projection fails in the product suite itself,
// rather than only at the reference boundary.
func TestProjectedOneConceptWorkspaceValidates(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "workspace-one-concept")
	var report bytes.Buffer
	code, err := validateWorkspace(&report, root)
	if err != nil {
		t.Fatalf("validate returned an error: %v", err)
	}
	if code != 0 {
		t.Fatalf("tei validate refused the projected Workspace (exit %d):\n%s", code, report.String())
	}
}

// The read-only CLI observation path also answers from the projected Workspace:
// the same fixture the product validate accepts decides through tei dsl.
func TestDslWorkspaceDecidesProjectedOneConcept(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")
	out := &bytes.Buffer{}
	code, err := runDslCommand([]string{
		"-workspace", filepath.Join(fixtureDir, "workspace-one-concept"),
		"-namespace", "demo",
		"-rows", filepath.Join(fixtureDir, "one-concept.rows.json"),
		"-decide", "demo.pair.qty_positive",
		"-json",
	}, out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	var decision struct {
		Rule  string `json:"rule"`
		State string `json:"state"`
	}
	if err := json.Unmarshal(out.Bytes(), &decision); err != nil {
		t.Fatalf("output is not JSON: %v", err)
	}
	if decision.Rule != "demo.pair.qty_positive" || decision.State != "satisfied" {
		t.Fatalf("decision = %+v", decision)
	}
}

// The product CLI can also print the projection it uses: -project-native and
// -project write the same native and authoring surfaces the reference projects,
// and the printed native text must be readable by the product parser.
func TestDslProjectNativeIsReadableByTheProductParser(t *testing.T) {
	out := &bytes.Buffer{}
	code, err := runDslCommand([]string{
		"-file", filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "integration.demo.dsl"),
		"-project-native",
	}, out)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v out=%s", code, err, out.String())
	}
	parsed, parseErr := syntax.NewParser(out.String()).ParseSemanticFile()
	if parseErr != nil {
		t.Fatalf("product parser refused the printed native surface: %v\n%s", parseErr, out.String())
	}
	names := map[string]bool{}
	for _, data := range parsed.Data {
		names[string(data.ID)] = true
	}
	for _, want := range []string{"demo.line", "demo.ticket"} {
		if !names[want] {
			t.Fatalf("parsed data missing %q; got %v", want, names)
		}
	}
}

// The CLI prints both halves of the projection (-project-native and -project).
// Writing them into one Workspace and validating it is the end-to-end check that
// the two printed surfaces form a Workspace the product accepts.
func TestDslPrintedProjectionFormsAValidWorkspace(t *testing.T) {
	dslPath := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "integration.demo.dsl")

	native := &bytes.Buffer{}
	code, err := runDslCommand([]string{"-file", dslPath, "-project-native"}, native)
	if err != nil || code != 0 {
		t.Fatalf("native: code=%d err=%v out=%s", code, err, native.String())
	}
	authoring := &bytes.Buffer{}
	code, err = runDslCommand([]string{"-file", dslPath, "-project"}, authoring)
	if err != nil || code != 0 {
		t.Fatalf("authoring: code=%d err=%v out=%s", code, err, authoring.String())
	}

	dir := t.TempDir()
	manifest := "workspace: p04_cli_projection\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n  - operator: demo.at_most\n    use: tei.number.at-most\n  - operator: demo.note_at_most\n    use: tei.text.at-most-length\n  - operator: demo.flag_false\n    use: tei.truth.is-false\n  - operator: demo.shipped_not_after\n    use: tei.day.not-after\n  - operator: demo.lines_present\n    use: tei.presence.every-present\n  - operator: demo.lines_at_most\n    use: tei.number.every-at-most\n"
	if err := os.WriteFile(filepath.Join(dir, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dataDir := filepath.Join(dir, "semantic", "demo")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "definitions.tei"), native.Bytes(), 0o644); err != nil {
		t.Fatalf("native: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "rules.tei.md"), []byte("# rules\n\n```tei\n"+authoring.String()+"```\n"), 0o644); err != nil {
		t.Fatalf("authoring: %v", err)
	}
	var report bytes.Buffer
	code, err = validateWorkspace(&report, dir)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if code != 0 {
		t.Fatalf("tei validate refused the CLI-printed projection (exit %d):\n%s", code, report.String())
	}
}

// The positive validate tests above are only evidence if a broken projection is
// actually refused. This negative case takes the same fixture, replaces one
// attribute type with a type the product does not know, and requires the
// validate path to report it.
func TestProjectedWorkspaceValidationRefusesABrokenProjection(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "workspace-one-concept")
	native, err := os.ReadFile(filepath.Join(root, "semantic", "demo", "definitions.tei"))
	if err != nil {
		t.Fatalf("read definitions: %v", err)
	}
	broken := strings.Replace(string(native), "type demo.code", "type std.unknown", 1)
	if broken == string(native) {
		t.Fatalf("the fixture no longer carries the type this exercise replaces")
	}
	dir := t.TempDir()
	manifest, err := os.ReadFile(filepath.Join(root, "tei.workspace.yaml"))
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "tei.workspace.yaml"), manifest, 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dataDir := filepath.Join(dir, "semantic", "demo")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "definitions.tei"), []byte(broken), 0o644); err != nil {
		t.Fatalf("write broken definitions: %v", err)
	}
	rules, err := os.ReadFile(filepath.Join(root, "semantic", "demo", "rules.tei.md"))
	if err != nil {
		t.Fatalf("read rules: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "rules.tei.md"), rules, 0o644); err != nil {
		t.Fatalf("write rules: %v", err)
	}
	var report bytes.Buffer
	code, err := validateWorkspace(&report, dir)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if code == 0 {
		t.Fatalf("tei validate accepted a projection with an unknown type:\n%s", report.String())
	}
	if !strings.Contains(report.String(), "UNKNOWN_SEMANTIC_ATTRIBUTE_TYPE") {
		t.Fatalf("the refusal does not name the unknown type:\n%s", report.String())
	}
}

// The product-boundary observation is available from the CLI too: a clean source
// prints ok and exits 0, while a source the product would refuse prints the
// boundary code and exits 1.
func TestDslCheckProjectabilityFromTheCLI(t *testing.T) {
	fixtureDir := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures")

	out := &bytes.Buffer{}
	code, err := runDslCommand([]string{
		"-file", filepath.Join(fixtureDir, "concepts.demo.dsl"),
		"-check-projectability",
	}, out)
	if err != nil || code != 0 {
		t.Fatalf("clean source: code=%d err=%v out=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "ok projectability") {
		t.Fatalf("clean source did not report ok: %s", out.String())
	}

	out.Reset()
	code, err = runDslCommand([]string{
		"-file", filepath.Join(fixtureDir, "sales.partial.dsl"),
		"-check-projectability",
	}, out)
	if err != nil {
		t.Fatalf("boundary source: err=%v", err)
	}
	if code != 1 {
		t.Fatalf("boundary source: code=%d want 1, out=%s", code, out.String())
	}
	if !strings.Contains(out.String(), "product boundary E_PRODUCT_RULE_ROW_FLAG") {
		t.Fatalf("boundary source did not name the boundary: %s", out.String())
	}
}

// The usage text names the flag, so a reader can find it without the source.
func TestDslUsageListsTheProjectabilityFlag(t *testing.T) {
	if !strings.Contains(dslUsageText(), "-check-projectability") {
		t.Fatalf("usage text does not list -check-projectability")
	}
}

// The product splits authoring sources: `*.tei` carries semantic declarations and
// `semantic/*.tei.md` carries rules only. The single Markdown page the reference
// accepts (definitions + rules + examples) is therefore REFUSED by the product,
// and the refusal names the reason. This fixes the boundary instead of hiding it.
func TestSingleMarkdownHomePageIsARefusedProductLayout(t *testing.T) {
	page := filepath.Join("..", "..", "reference", "tei-dsl-surface", "fixtures", "integration.tei.md")
	raw, err := os.ReadFile(page)
	if err != nil {
		t.Fatalf("read page: %v", err)
	}
	dir := t.TempDir()
	manifest := "workspace: p04_md_home\nformatVersion: 1\nsources:\n  - semantic\n\nlanguages:\n  - tei.authoring/v1\n\nimplementations:\n  - operator: demo.at_most\n    use: tei.number.at-most\n"
	if err := os.WriteFile(filepath.Join(dir, "tei.workspace.yaml"), []byte(manifest), 0o644); err != nil {
		t.Fatalf("manifest: %v", err)
	}
	dataDir := filepath.Join(dir, "semantic", "demo")
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dataDir, "home.tei.md"), raw, 0o644); err != nil {
		t.Fatalf("write page: %v", err)
	}
	var report bytes.Buffer
	code, err := validateWorkspace(&report, dir)
	if err != nil {
		t.Fatalf("validate: %v", err)
	}
	if code == 0 {
		t.Fatalf("tei validate accepted definitions inside a rule authoring source:\n%s", report.String())
	}
	if !strings.Contains(report.String(), "cannot be declared in a rule authoring source") {
		t.Fatalf("the refusal does not name the authoring split:\n%s", report.String())
	}
}
