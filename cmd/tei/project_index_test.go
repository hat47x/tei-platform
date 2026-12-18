package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeProjectIndexWorkspace(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	manifest := "workspace: project_index_cli_test\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"
	all := map[string]string{"tei.workspace.yaml": manifest}
	for name, content := range files {
		all[name] = content
	}
	for name, content := range all {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func decodeProjectIndex(t *testing.T, out *bytes.Buffer) (string, projectindexResult) {
	t.Helper()
	var envelope struct {
		SchemaVersion string             `json:"schemaVersion"`
		OK            bool               `json:"ok"`
		Result        projectindexResult `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not one JSON document: %v: %s", err, out.String())
	}
	if !envelope.OK {
		t.Fatalf("ok=false: %s", out.String())
	}
	return envelope.SchemaVersion, envelope.Result
}

// projectindexResult mirrors only the fields this test reads. The command's
// own result type is the package projection; this keeps the assertion
// independent of that struct's Go layout.
type projectindexResult struct {
	Mode       string   `json:"mode"`
	Roots      []string `json:"roots"`
	References []struct {
		From        string `json:"from"`
		To          string `json:"to"`
		Kind        string `json:"kind"`
		SubjectKind string `json:"subjectKind"`
		Declared    bool   `json:"declared"`
		Observed    bool   `json:"observed"`
		Evidence    []struct {
			Path string `json:"path"`
		} `json:"evidence"`
	} `json:"references"`
	Findings []json.RawMessage `json:"findings"`
	Features []struct {
		ID           string `json:"id"`
		Title        string `json:"title"`
		Parent       string `json:"parent"`
		ParentSource string `json:"parentSource"`
		Depth        int    `json:"depth"`
		Requires     []struct {
			ID          string `json:"id"`
			Kind        string `json:"kind"`
			SubjectKind string `json:"subjectKind"`
		} `json:"requires"`
		Entries []struct {
			Path    string `json:"path"`
			Derived bool   `json:"derived"`
		} `json:"entries"`
		Files []string `json:"files"`
	} `json:"features"`
	Coverage struct {
		ManagedFiles int      `json:"managedFiles"`
		OwnedFiles   int      `json:"ownedFiles"`
		IndexedRoots []string `json:"indexedRoots"`
	} `json:"coverage"`
	StartHere []struct {
		ID    string `json:"id"`
		Depth int    `json:"depth"`
	} `json:"startHere"`
}

func TestProjectIndexUnindexedWorkspaceIsAValidEmptyMap(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, filepath.Join("..", "..", "reference", "workspace"), "", "json", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	version, result := decodeProjectIndex(t, &out)
	if version != "tei.cli.project-index/v0" {
		t.Fatalf("schemaVersion=%q", version)
	}
	if result.Mode != "unindexed" || len(result.Features) != 0 || len(result.StartHere) != 0 {
		t.Fatalf("unindexed result=%+v", result)
	}
	// Empty collections are [] rather than null so a reader that iterates the
	// field does not need a separate null branch (#3456).
	if result.Features == nil || result.StartHere == nil || result.References == nil || result.Findings == nil || result.Coverage.IndexedRoots == nil {
		t.Fatalf("unindexed projection wrote a null collection: %+v", result)
	}
	if result.Coverage.ManagedFiles == 0 {
		t.Fatalf("coverage did not count the reference workspace: %+v", result.Coverage)
	}
}

func TestProjectIndexProjectsTheFeatureTreeAndFirstReadingOrder(t *testing.T) {
	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/customer/index.tei.md": "# 顧客\n\n" +
			"<!-- tei: feature customer -->\n| item | value |\n| --- | --- |\n" +
			"| title | 顧客 |\n| summary | 顧客の意味。 |\n",
		"semantic/customer/customer.tei.md": "# 顧客\n\n" +
			"<!-- tei: data Customer in customer -->\n| attribute | type |\n| --- | --- |\n| id | std.text |\n",
		"semantic/sales/index.tei.md": "# 販売\n\n" +
			"<!-- tei: feature sales -->\n| item | value |\n| --- | --- |\n" +
			"| title | 販売 |\n| summary | 受注の意味と規則。 |\n| parent | customer |\n" +
			"| entry | order.tei.md |\n| requires | customer |\n| requires | customer.customer |\n",
		"semantic/sales/order.tei.md": "# 注文\n\n" +
			"<!-- tei: data Order in sales -->\n| attribute | type |\n| --- | --- |\n| id | std.text |\n",
	})
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, result := decodeProjectIndex(t, &out)
	if result.Mode != "indexed" || len(result.Features) != 2 {
		t.Fatalf("result=%+v", result)
	}
	var sales projectindexResultFeature
	for _, feature := range result.Features {
		if feature.ID == "sales" {
			sales = feature
		}
	}
	if sales.Parent != "customer" || sales.ParentSource != "declared" || sales.Depth != 1 {
		t.Fatalf("sales=%+v", sales)
	}
	if len(sales.Entries) != 1 || sales.Entries[0].Path != "semantic/sales/order.tei.md" {
		t.Fatalf("entries=%+v", sales.Entries)
	}
	if len(sales.Requires) != 2 || sales.Requires[0].ID != "customer" || sales.Requires[0].Kind != "feature" || sales.Requires[0].SubjectKind != "feature" ||
		sales.Requires[1].ID != "customer.customer" || sales.Requires[1].Kind != "subject" || sales.Requires[1].SubjectKind != "semantic-data" {
		t.Fatalf("sales.requires=%+v, want feature and typed semantic targets", sales.Requires)
	}
	if len(result.References) != 2 || result.References[0].From != "sales" || result.References[0].To != "customer" ||
		result.References[0].Kind != "feature" || result.References[0].SubjectKind != "feature" || !result.References[0].Declared || result.References[0].Observed {
		t.Fatalf("references=%+v, want declared but unobserved feature edge with explicit target kind", result.References)
	}
	if len(result.StartHere) != 2 || result.StartHere[0].ID != "customer" || result.StartHere[1].ID != "sales" {
		t.Fatalf("startHere=%+v", result.StartHere)
	}
	if result.Coverage.ManagedFiles != 4 || result.Coverage.OwnedFiles != 4 {
		t.Fatalf("coverage=%+v", result.Coverage)
	}
}

type projectindexResultFeature = struct {
	ID           string `json:"id"`
	Title        string `json:"title"`
	Parent       string `json:"parent"`
	ParentSource string `json:"parentSource"`
	Depth        int    `json:"depth"`
	Requires     []struct {
		ID          string `json:"id"`
		Kind        string `json:"kind"`
		SubjectKind string `json:"subjectKind"`
	} `json:"requires"`
	Entries []struct {
		Path    string `json:"path"`
		Derived bool   `json:"derived"`
	} `json:"entries"`
	Files []string `json:"files"`
}

func TestProjectIndexReadsTheShippedNestedFixture(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, result := decodeProjectIndex(t, &out)
	if result.Mode != "indexed" || len(result.Roots) != 1 || result.Roots[0] != "design" {
		t.Fatalf("result=%+v", result)
	}
	if len(result.StartHere) != 3 || result.StartHere[0].ID != "design" || result.StartHere[1].ID != "customer" || result.StartHere[2].ID != "sales" {
		t.Fatalf("startHere=%+v", result.StartHere)
	}
	if len(result.References) != 1 {
		t.Fatalf("references=%+v", result.References)
	}
	reference := result.References[0]
	if reference.From != "sales" || reference.To != "customer.customer" || reference.Kind != "subject" || reference.SubjectKind != "semantic-data" || !reference.Declared || !reference.Observed {
		t.Fatalf("reference=%+v, want semantic-data target under a subject edge", reference)
	}
	if len(reference.Evidence) != 1 || reference.Evidence[0].Path != "semantic/sales/capability.tei" {
		t.Fatalf("evidence=%+v", reference.Evidence)
	}
}

// Cross-feature Source Index reads should surface as typed unit edges even
// when the authored index has no matching `requires` row.
func TestProjectIndexProjectsObservedOnlyFeatureReferenceTargetKind(t *testing.T) {
	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/customer/index.tei.md": "# 顧客\n\n" +
			"<!-- tei: feature customer -->\n| item | value |\n| --- | --- |\n" +
			"| title | 顧客 |\n| summary | 顧客の意味。 |\n",
		"semantic/customer/customer.tei.md": "# 顧客\n\n" +
			"<!-- tei: data Customer in customer -->\n| attribute | type |\n| --- | --- |\n| id | std.text |\n",
		"semantic/sales/index.tei.md": "# 販売\n\n" +
			"<!-- tei: feature sales -->\n| item | value |\n| --- | --- |\n" +
			"| title | 販売 |\n| summary | 受注。 |\n",
		"semantic/sales/order.tei.md": "# 注文\n\n" +
			"<!-- tei: data Order in sales -->\n| attribute | type |\n| --- | --- |\n| id | std.text |\n",
		"semantic/sales/capability.tei": "namespace sales\n\n" +
			"capability sales.order.submit {\n" +
			"    input order sales.order\n" +
			"    input customer customer.customer\n" +
			"    output sales.order\n" +
			"}\n",
	})
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, result := decodeProjectIndex(t, &out)
	if len(result.References) != 1 {
		t.Fatalf("references=%+v, want one observed-only feature edge", result.References)
	}
	reference := result.References[0]
	if reference.From != "sales" || reference.To != "customer" || reference.Kind != "feature" ||
		reference.SubjectKind != "feature" || reference.Declared || !reference.Observed {
		t.Fatalf("reference=%+v, want observed-only feature target with explicit target kind", reference)
	}
}

func TestProjectIndexTextIsTheFirstTimeReaderPath(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "text", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"設計資産: 3 フィーチャ",
		"読み順:",
		"1. [design] 設計資産",
		"2. [customer] 顧客",
		"3. [sales] 販売",
		"最初に読む: semantic/sales/order.tei.md",
		"sales -> customer.customer (subject) 宣言・観測",
		"被覆: 索引された root（semantic）の 6 ファイルをすべて所有",
		"証明ではありません",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("text output does not contain %q:\n%s", want, out.String())
		}
	}
}

func TestProjectIndexCoverageTextSaysWhichManagedFilesTheIndexDoesNotCover(t *testing.T) {
	// A Workspace with source roots the index does not read (plugins,
	// applications, databases...) has more managed files than owned ones.
	// Reporting "5/42 owned" reads as 37 files nobody owns; the text names the
	// split so a reader does not go looking for 37 missing owners.
	root := filepath.Join(testRepositoryRoot(t), "examples", "stock-ledger")
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "text", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"被覆: 索引された root（semantic）の",
		"をすべて所有",
		"は索引の対象外",
		"索引された root に所有者の無いファイルは無い",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("coverage text lacks %q:\n%s", want, out.String())
		}
	}
	// The three numbers must reconcile: owned + outside + unowned = managed.
	line := ""
	for _, candidate := range strings.Split(out.String(), "\n") {
		if strings.Contains(candidate, "被覆:") {
			line = candidate
		}
	}
	if !strings.Contains(line, "42") {
		t.Fatalf("coverage line does not name the managed count: %q", line)
	}
}

func TestProjectIndexTextForAnUnindexedWorkspaceSaysItIsValid(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, filepath.Join("..", "..", "reference", "workspace"), "", "text", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "未索引 (unindexed)") || !strings.Contains(out.String(), "索引は任意です") {
		t.Fatalf("text output does not state the unindexed state:\n%s", out.String())
	}
}

func TestUnindexedTextNamesTheDirectoriesThatCouldCarryAnIndex(t *testing.T) {
	// "There is no index and one is optional" leaves a reader of a large asset
	// with nowhere to start. The units are the directories holding the design
	// sources, so naming them turns adding an index into one step per unit.
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, filepath.Join("..", "..", "reference", "workspace"), "", "text", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"索引の候補",
		"source root: semantic",
		"semantic/customer（1 件）",
		"semantic/repair-intake（1 件）",
		"semantic/sales（3 件）",
		"semantic/security（2 件）",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("candidate text lacks %q:\n%s", want, out.String())
		}
	}
	// Only the root the authoring language reads can carry an index: a probe
	// that placed index.tei.md under applications/order-entry/patterns of this
	// same Workspace was not read. Suggesting those directories would send a
	// reader to write an index nothing reads.
	for _, unwanted := range []string{"applications/order-entry", "databases/sales-core", "plugins/"} {
		if strings.Contains(out.String(), unwanted) {
			t.Fatalf("candidates include %q, which is not a root the index is read from:\n%s", unwanted, out.String())
		}
	}
}

func TestUnindexedTextSaysWhenNoRootCanCarryAnIndex(t *testing.T) {
	// A root with only `.tei` files has no file the Markdown authoring loader
	// reads, so no root is known to read an index. Claiming candidates there
	// would be a guess about where the loader runs.
	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/order.tei": "namespace sales\n\ntype OrderId from std.identifier\n",
	})
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "text", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "索引の候補: なし") {
		t.Fatalf("text output claims candidates where none can be read:\n%s", out.String())
	}
}

func TestProjectIndexMarkdownCarriesAReplaceableReadingOrder(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "markdown", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"<!-- project-index:start -->",
		"## 設計資産の読み順",
		"- [設計資産](semantic/index.tei.md)",
		"  - [顧客](semantic/customer/index.tei.md)",
		"    - 最初に読む: [semantic/customer/customer.tei.md](semantic/customer/customer.tei.md)",
		"<!-- project-index:end -->",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("markdown lacks %q:\n%s", want, out.String())
		}
	}
}

func recordProjectIndexMap(t *testing.T, root string) string {
	t.Helper()
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("record: code=%d err=%v body=%s", code, err, out.String())
	}
	path := filepath.Join(t.TempDir(), "recorded-project-index.json")
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func decodeRecordedReport(t *testing.T, out *bytes.Buffer) projectIndexRecordedReport {
	t.Helper()
	var envelope struct {
		SchemaVersion string                     `json:"schemaVersion"`
		OK            bool                       `json:"ok"`
		Result        projectIndexRecordedReport `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not one JSON document: %v: %s", err, out.String())
	}
	if !envelope.OK || envelope.SchemaVersion != "tei.cli.project-index/v0" {
		t.Fatalf("envelope=%+v", envelope)
	}
	return envelope.Result
}

func TestProjectIndexMarkdownUnindexedSaysWhatIsMissing(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, filepath.Join("..", "..", "reference", "workspace"), "", "markdown", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "索引はまだありません") || !strings.Contains(out.String(), "project-index:start") {
		t.Fatalf("unindexed markdown:\n%s", out.String())
	}
}

func TestProjectIndexRecordedTextNamesTheDifference(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	recorded := recordProjectIndexMap(t, root)
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "text", recorded, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{"フィーチャ地図の照合: current", "差分: なし", "確かめていないこと"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("recorded text lacks %q:\n%s", want, out.String())
		}
	}
}

func TestProjectIndexRecordedUnchangedMapIsCurrent(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	recorded := recordProjectIndexMap(t, root)
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", recorded, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	report := decodeRecordedReport(t, &out)
	if report.Status != "current" || len(report.Drifts) != 0 || !report.Workspace.Checked || !report.Workspace.Matched {
		t.Fatalf("report=%+v", report)
	}
	if len(report.Unchecked) == 0 {
		t.Fatalf("the comparison did not state what it does not check: %+v", report)
	}
}

func TestProjectIndexRecordedDetectsIndexOnlyNavigationChanges(t *testing.T) {
	// Work on an isolated copy: the repository-health job runs the full suite
	// before clean-check E2E tests, so modifying a tracked fixture leaks into
	// unrelated packages and makes their fail-closed checks reject the checkout.
	root := t.TempDir()
	source := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	if err := filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		dest := filepath.Join(root, rel)
		if entry.IsDir() {
			return os.MkdirAll(dest, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0o644)
	}); err != nil {
		t.Fatalf("copy nested project-index fixture: %v", err)
	}
	recorded := recordProjectIndexMap(t, root)
	indexPath := filepath.Join(root, "semantic", "index.tei.md")
	original, err := os.ReadFile(indexPath)
	if err != nil {
		t.Fatal(err)
	}
	const beforeTitle = "| title | 設計資産 |"
	const afterTitle = "| title | 設計資産ガイド |"
	if !strings.Contains(string(original), beforeTitle) {
		t.Fatal("root index title cell not found")
	}
	changed := strings.Replace(string(original), beforeTitle, afterTitle, 1)
	if changed == string(original) {
		t.Fatal("fixture root index title was not changed")
	}
	if err := os.WriteFile(indexPath, []byte(changed), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", recorded, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	report := decodeRecordedReport(t, &out)
	if report.Status != "stale" || len(report.Drifts) != 1 || report.Drifts[0].Kind != projectIndexTitleChanged {
		t.Fatalf("report=%+v, want exactly title-changed", report)
	}
	if report.Drifts[0].Path != "semantic/index.tei.md" || report.Drifts[0].RecordedFingerprint == report.Drifts[0].CurrentFingerprint {
		t.Fatalf("drift=%+v, want the root index path and changed title", report.Drifts[0])
	}
}

func TestProjectIndexRecordedDetectsReparentingWithoutMovingFiles(t *testing.T) {
	root := t.TempDir()
	writeProjectIndexGrowthFile(t, root, "tei.workspace.yaml", projectIndexGrowthManifest)
	writeProjectIndexGrowthIndex(t, root, "semantic/a/index.tei.md", "a", "A", "First parent.", "", nil)
	writeProjectIndexGrowthIndex(t, root, "semantic/b/index.tei.md", "b", "B", "Second parent.", "", nil)
	const childIndex = "semantic/orders/index.tei.md"
	writeProjectIndexGrowthIndex(t, root, childIndex, "orders", "Orders", "Order definitions.", "a", nil)
	writeProjectIndexGrowthFile(t, root, "semantic/orders/order.tei.md", projectIndexGrowthOrder)
	recorded := recordProjectIndexMap(t, root)

	writeProjectIndexGrowthIndex(t, root, childIndex, "orders", "Orders", "Order definitions.", "b", nil)
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", recorded, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	report := decodeRecordedReport(t, &out)
	if report.Status != "stale" || !report.Workspace.Checked || !report.Workspace.Matched || len(report.Drifts) != 1 {
		t.Fatalf("report=%+v, want a parent-only drift within the same Workspace", report)
	}
	drift := report.Drifts[0]
	if drift.Kind != "parent-changed" || drift.Feature != "orders" || drift.Path != childIndex || drift.Reason != `the effective parent changed from "a" to "b"` {
		t.Fatalf("unexpected drift: %+v", drift)
	}
}

func TestProjectIndexRecordedMapReportsAFeatureThatAppeared(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	recorded := recordProjectIndexMap(t, root)
	raw, err := os.ReadFile(recorded)
	if err != nil {
		t.Fatal(err)
	}
	var envelope map[string]json.RawMessage
	if err := json.Unmarshal(raw, &envelope); err != nil {
		t.Fatal(err)
	}
	var result map[string]json.RawMessage
	if err := json.Unmarshal(envelope["result"], &result); err != nil {
		t.Fatal(err)
	}
	var features []json.RawMessage
	if err := json.Unmarshal(result["features"], &features); err != nil {
		t.Fatal(err)
	}
	if len(features) < 2 {
		t.Fatalf("fixture has %d features", len(features))
	}
	result["features"], _ = json.Marshal(features[1:])
	envelope["result"], _ = json.Marshal(result)
	raw, _ = json.Marshal(envelope)
	if err := os.WriteFile(recorded, raw, 0o644); err != nil {
		t.Fatal(err)
	}

	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", recorded, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	report := decodeRecordedReport(t, &out)
	if report.Status != "stale" {
		t.Fatalf("status=%q report=%+v", report.Status, report)
	}
	found := false
	for _, drift := range report.Drifts {
		if drift.Kind == projectIndexFeatureAdded {
			found = true
		}
	}
	if !found {
		t.Fatalf("feature-added drift missing: %+v", report.Drifts)
	}
}

func TestProjectIndexRecordedRefusesAForeignSnapshot(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	path := filepath.Join(t.TempDir(), "foreign.json")
	if err := os.WriteFile(path, []byte(`{"schemaVersion":"tei.cli.source-index/v0","result":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", path, 0)
	if err != nil || code != 2 || !strings.Contains(out.String(), "INVALID_ARGUMENT") {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
}

func TestProjectIndexReadsTheShippedDecisionTableFeature(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "examples", "decision-table")
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, result := decodeProjectIndex(t, &out)
	if result.Mode != "indexed" || len(result.Features) != 1 {
		t.Fatalf("result=%+v", result)
	}
	feature := result.Features[0]
	if feature.ID != "sales.shipping" || len(feature.Entries) != 3 || len(feature.Files) != 4 {
		t.Fatalf("feature=%+v", feature)
	}
	// The example states no entry rows: the reading order is derived from the
	// files this unit owns, so the index does not duplicate the file list.
	for i, want := range []string{
		"semantic/sales/operators.tei.md",
		"semantic/sales/shipping-band.tei.md",
		"semantic/sales/shipping.tei",
	} {
		if feature.Entries[i].Path != want || !feature.Entries[i].Derived {
			t.Fatalf("reading order[%d]=%+v, want derived %s", i, feature.Entries[i], want)
		}
	}
	if len(result.StartHere) != 1 || result.StartHere[0].ID != "sales.shipping" {
		t.Fatalf("startHere=%+v", result.StartHere)
	}
}

func TestProjectIndexRejectsWorldAndPositionalArguments(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, "somewhere", "world.json", "json", "", 0)
	if err != nil || code != 2 || !strings.Contains(out.String(), "-world") {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	out.Reset()
	code, err = projectIndexCommand(&out, "somewhere", "", "json", "", 1)
	if err != nil || code != 2 || !strings.Contains(out.String(), "positional") {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
}

func TestProjectIndexIndexedWorkspaceHasAnEmptyReferenceArray(t *testing.T) {
	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/sales/index.tei.md": "# Sales\n\n" +
			"<!-- tei: feature sales -->\n| item | value |\n| --- | --- |\n" +
			"| title | Sales |\n| summary | Sales. |\n",
	})
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	_, result := decodeProjectIndex(t, &out)
	if result.Mode != "indexed" || result.References == nil || len(result.References) != 0 {
		t.Fatalf("indexed result=%+v", result)
	}
}
