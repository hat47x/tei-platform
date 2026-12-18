package main

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/projectindex"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

func TestProjectIndexOperationsIncludeStandardFunctionsOnlyOnApplicationSide(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "examples", "standard-component-composition")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	// The application declaration normally lives outside a feature's semantic
	// directory. Supply the scope here to exercise the projection, not loading.
	projection, err := projectIndexOperationsFor(loaded, map[sourceindex.Subject]string{
		{Kind: "application", ID: "case_workbench"}:  "subtree",
		{Kind: "semantic-data", ID: "tei.std.login"}: "unit",
	})
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, op := range projection.FromApplication {
		if op.ID == "auth.login" && op.Application == "case_workbench" {
			found = true
			if op.Kind != "standard-function" || op.Origin != operations.OriginStandardComponent || op.Target != "tei.std.login" || op.Scope != "subtree" {
				t.Fatalf("standard function lost its origin, target or scope: %+v", op)
			}
		}
	}
	if !found {
		t.Fatalf("missing auth.login from the Application projection: %+v", projection.FromApplication)
	}
	for _, op := range projection.Targeting {
		if op.Origin == operations.OriginStandardComponent {
			t.Fatalf("component target mistaken for same-named Data: %+v", op)
		}
	}
}

func TestProjectIndexOperationsUseStandardDeclarationsFromTheSameLoad(t *testing.T) {
	source := filepath.Join(testRepositoryRoot(t), "examples", "standard-component-composition")
	root := copyWorkspaceTree(t, source, "semantic/auth", "# Auth\n\n<!-- tei: feature auth -->\n| item | value |\n| --- | --- |\n| title | Auth |\n| summary | Authentication. |\n")
	workspaceManifest, err := os.ReadFile(filepath.Join(root, "tei.workspace.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	writeWorkspaceFile(t, root, "tei.workspace.yaml", string(workspaceManifest)+"\nlanguages:\n  - tei.authoring/v1\n")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	componentPath := filepath.Join(root, "standard-components", "login.tei")
	componentBytes, err := os.ReadFile(componentPath)
	if err != nil {
		t.Fatal(err)
	}
	bindingPath := filepath.Join(root, "standard-bindings", "case-workbench-login.tei")
	bindingBytes, err := os.ReadFile(bindingPath)
	if err != nil {
		t.Fatal(err)
	}
	// Replace the binding after Load. The projection must use exactly the
	// snapshot Load validated and pinned, not re-scan these files.
	changedBinding := strings.Replace(string(bindingBytes), "application case_workbench", "application other_app", 1)
	if err := os.WriteFile(componentPath, componentBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(bindingPath, []byte(changedBinding), 0o600); err != nil {
		t.Fatal(err)
	}

	projection, err := projectIndexOperationsFor(loaded, map[sourceindex.Subject]string{
		{Kind: "application", ID: "case_workbench"}: "unit",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, op := range projection.FromApplication {
		if op.ID == "auth.login" && op.Application == "case_workbench" {
			if op.Kind != "standard-function" || op.Target != "tei.std.login" || op.Scope != "unit" {
				t.Fatalf("projected operation does not use the loaded declaration and binding: %+v", op)
			}
			return
		}
	}
	t.Fatalf("loaded standard function auth.login is missing: %+v", projection)
}

func TestProjectIndexScopeKeepsSubjectsWithTheSameIDSeparate(t *testing.T) {
	parent := core.CanonicalID("root")
	unit := projectindex.Feature{ID: parent, Files: []string{"semantic/data.tei"}}
	child := projectindex.Feature{ID: "child", Parent: &parent, Files: []string{"semantic/child/rules.tei.md"}}
	index := projectindex.Index{Features: []projectindex.Feature{unit, child}}
	data := sourceindex.Subject{Kind: "semantic-data", ID: "sales.order"}
	rule := sourceindex.Subject{Kind: "semantic-validation", ID: data.ID}
	other := sourceindex.Subject{Kind: "application", ID: data.ID}
	sources := sourceindex.Index{References: []sourceindex.Reference{
		{Subject: data, ArtifactPath: unit.Files[0], Role: sourceindex.RoleDefinition},
		{Subject: rule, ArtifactPath: child.Files[0], Role: sourceindex.RoleDefinition},
		{Subject: other, ArtifactPath: "semantic/unowned.tei", Role: sourceindex.RoleDefinition},
	}}
	declared := declaredSubjectsByScope(index, sources, unit)
	if len(declared) != 2 || declared[data] != "unit" || declared[rule] != "subtree" || declared[other] != "" {
		t.Fatalf("typed declarations=%v, want unit Data and subtree validation only", declared)
	}
	generation := projectIndexGeneration{Rules: []projectIndexLowered{{Subject: rule}, {Subject: other}}}
	generation.markScopes(declared)
	if generation.Rules[0].Scope != "subtree" || generation.Rules[1].Scope != "" {
		t.Fatalf("recorded elements=%+v, want exact typed matches only", generation.Rules)
	}
}

// copyWorkspaceTree copies a shipped example and writes a feature index for one
// of its directories, so the trace has a map to project from. The example itself
// is the fixture: a hand-built Workspace would drift from what the product
// ships and from the Operation Surface the trace reads.
func copyWorkspaceTree(t *testing.T, source, indexDir, indexBody string) string {
	t.Helper()
	root := t.TempDir()
	err := filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return os.MkdirAll(filepath.Join(root, rel), 0o755)
		}
		in, err := os.Open(path)
		if err != nil {
			return err
		}
		defer in.Close()
		out, err := os.Create(filepath.Join(root, rel))
		if err != nil {
			return err
		}
		defer out.Close()
		if _, err := io.Copy(out, in); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		t.Fatalf("copy %s: %v", source, err)
	}
	target := filepath.Join(root, filepath.FromSlash(indexDir), "index.tei.md")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(indexBody), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// The Operation Surface is derived from the Workspace, so its targets are the
// Workspace's own canonical Data IDs. That is the crossing the three-element
// model cannot do (its IDs are model-local), and it is the reverse direction a
// newcomer asks first: "who reads or writes this Data".
func TestProjectIndexTraceShowsOperationsThatTargetTheUnitsData(t *testing.T) {
	root := copyWorkspaceTree(t, filepath.Join(testRepositoryRoot(t), "examples", "regulation-governance"),
		"semantic/governance", "# 規程ガバナンス\n\n<!-- tei: feature governance -->\n| item | value |\n| --- | --- |\n"+
			"| title | 規程ガバナンス |\n| summary | 規程の意味と決定表。 |\n")

	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "text", "governance", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"CRUDと操作（Operation Surface から導出）:",
		"対象の Application: exception_register・governance_administration",
		"この単位（またはその下位）が宣言する Data を対象にする操作（逆方向）:",
		"list governance.approval ← exception_register",
		"この単位（またはその下位）が宣言する Application の操作（順方向）:",
		"この投影は Operation Surface の導出であり、実装・実行・自律・Owner受理の証明ではない",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("operations text lacks %q:\n%s", want, out.String())
		}
	}
	// The example declares its Application in applications/, which this index
	// does not own, so the forward list is empty rather than invented.
	if !strings.Contains(out.String(), "順方向）:\n    なし（この面の導出が対象を名指していない") {
		t.Fatalf("the forward direction does not say it is empty:\n%s", out.String())
	}

	var jsonOut bytes.Buffer
	code, err = projectIndexTraceCommand(&jsonOut, root, "", "json", "governance", 0)
	if err != nil || code != 0 {
		t.Fatalf("json code=%d err=%v body=%s", code, err, jsonOut.String())
	}
	var envelope struct {
		Result struct {
			Operations *struct {
				Applications []string `json:"applications"`
				Targeting    []struct {
					Application string `json:"application"`
					Kind        string `json:"kind"`
					Target      string `json:"target"`
					Origin      string `json:"origin"`
					Scope       string `json:"scope"`
				} `json:"targeting"`
				FromApplication []json.RawMessage `json:"fromApplication"`
				AuthorityLimits []string          `json:"authorityLimits"`
				NotCovered      []string          `json:"notCovered"`
			} `json:"operations"`
		} `json:"result"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v\n%s", err, jsonOut.String())
	}
	ops := envelope.Result.Operations
	if ops == nil {
		t.Fatalf("no operations projection in the trace JSON:\n%s", jsonOut.String())
	}
	if len(ops.Applications) != 2 {
		t.Fatalf("applications=%v", ops.Applications)
	}
	if len(ops.Targeting) == 0 {
		t.Fatalf("no targeting operations:\n%s", jsonOut.String())
	}
	found := false
	for _, op := range ops.Targeting {
		if op.Target == "governance.approval" && op.Application == "exception_register" {
			found = true
			if op.Scope != "unit" {
				t.Fatalf("scope=%q, want unit: %+v", op.Scope, op)
			}
		}
	}
	if !found {
		t.Fatalf("targeting=%+v", ops.Targeting)
	}
	if len(ops.AuthorityLimits) == 0 || len(ops.NotCovered) == 0 {
		t.Fatalf("the projection omits its own limits: %+v", ops)
	}
}

// A Workspace that declares no Application has no operation surface to project.
// Saying so is different from inventing an empty CRUD matrix.
func TestProjectIndexTraceSaysWhenTheWorkspaceDeclaresNoApplication(t *testing.T) {
	root := copyWorkspaceTree(t, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"),
		"semantic/dispatch", "# 出荷保留の理由\n\n<!-- tei: feature dispatch.shipment -->\n| item | value |\n| --- | --- |\n"+
			"| title | 出荷保留の理由 |\n| summary | 保留の理由の規則。 |\n")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "text", "dispatch.shipment", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "この Workspace は Application を宣言していないので、操作の面は空である") {
		t.Fatalf("an ungoverned Workspace does not say why the surface is empty:\n%s", out.String())
	}
	if strings.Contains(out.String(), "← ") {
		t.Fatalf("an empty surface lists operations:\n%s", out.String())
	}
}
