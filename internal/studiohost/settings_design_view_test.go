package studiohost_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/studiohost"
	"tei/internal/workspace"
)

// designViewWorkspace writes a Workspace with the three owners in one
// settings document, so the view tests can name real marks.
func designViewWorkspace(t *testing.T) workspace.Result {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: design_view_test\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
		"semantic/sales/settings.tei.md": "# 設定\n\n" +
			"<!-- tei: settings sales.tax_rate -->\n" +
			"| setting | type | required | initial | note |\n" +
			"| --- | --- | --- | --- | --- |\n" +
			"| standard | std.decimal | yes | 0.10 | 標準税率 |\n" +
			"\n" +
			"<!-- tei: settings sales.stock_message owner=operation refresh=1m -->\n" +
			"| setting | type | required | initial | secret | note |\n" +
			"| --- | --- | --- | --- | --- | --- |\n" +
			"| short | std.text | no | 在庫が足りません | no | 運用担当が本文を直せる |\n" +
			"| api_key | std.text | yes |  | yes | 秘密は初期値を持てない |\n" +
			"\n" +
			"<!-- tei: settings order_entry.connection owner=environment refresh=restart -->\n" +
			"| setting | type | required | initial | secret |\n" +
			"| --- | --- | --- | --- | --- |\n" +
			"| db.url | std.text | yes |  | no |\n" +
			"| db.password | std.text | yes |  | yes |\n",
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the Workspace did not load: %v", err)
	}
	return loaded
}

// The design view shows all three tables with their owner marks, in
// declaration order.
func TestSettingsDesignViewShowsAllThreeOwners(t *testing.T) {
	view := studiohost.BuildSettingsDesignView(designViewWorkspace(t))
	if len(view.Tables) != 3 {
		t.Fatalf("tables=%d, want 3", len(view.Tables))
	}
	if view.Tables[0].Owner != studiohost.OwnerMarkDesign {
		t.Fatalf("table[0] owner=%q, want design", view.Tables[0].Owner)
	}
	if view.Tables[1].Owner != studiohost.OwnerMarkOperation {
		t.Fatalf("table[1] owner=%q, want operation", view.Tables[1].Owner)
	}
	if view.Tables[2].Owner != studiohost.OwnerMarkEnvironment {
		t.Fatalf("table[2] owner=%q, want environment", view.Tables[2].Owner)
	}
	// The delegated mark follows the owner: only the design's values are the
	// design's to fix.
	if view.Tables[0].Delegated || !view.Tables[1].Delegated || !view.Tables[2].Delegated {
		t.Fatalf("delegated marks: %v %v %v",
			view.Tables[0].Delegated, view.Tables[1].Delegated, view.Tables[2].Delegated)
	}
}

// The design and operation rows carry the initial values; the environment
// sheet declares none, because the deployment supplies its values.
func TestSettingsDesignViewCarriesTheInitialValues(t *testing.T) {
	view := studiohost.BuildSettingsDesignView(designViewWorkspace(t))
	design := view.Tables[0]
	if len(design.Rows) != 1 || design.Rows[0].Initial != "0.10" || !design.Rows[0].HasInitial {
		t.Fatalf("design rows=%+v", design.Rows)
	}
	if design.InitialCount != 1 {
		t.Fatalf("design initialCount=%d", design.InitialCount)
	}
	operation := view.Tables[1]
	if len(operation.Rows) != 2 {
		t.Fatalf("operation rows=%d, want 2", len(operation.Rows))
	}
	if operation.Rows[0].Initial != "在庫が足りません" || !operation.Rows[0].HasInitial {
		t.Fatalf("operation row[0]=%+v", operation.Rows[0])
	}
	// The secret row states no initial value: the design forbids it, and the
	// row distinguishes that from an empty initial value.
	if operation.Rows[1].HasInitial {
		t.Fatalf("a secret row carried an initial value: %+v", operation.Rows[1])
	}
	if operation.InitialCount != 1 {
		t.Fatalf("operation initialCount=%d, want 1 (the secret row states none)", operation.InitialCount)
	}
	environment := view.Tables[2]
	if environment.InitialCount != 0 {
		t.Fatalf("environment initialCount=%d, want 0", environment.InitialCount)
	}
}

// The counters summarize what the screen would otherwise recount: required and
// secret marks travel as counts, and the rows carry them too.
func TestSettingsDesignViewCountsTheMarks(t *testing.T) {
	view := studiohost.BuildSettingsDesignView(designViewWorkspace(t))
	operation := view.Tables[1]
	if operation.RequiredCount != 1 {
		t.Fatalf("requiredCount=%d, want 1", operation.RequiredCount)
	}
	if operation.SecretCount != 1 {
		t.Fatalf("secretCount=%d, want 1", operation.SecretCount)
	}
	environment := view.Tables[2]
	if environment.SecretCount != 1 || environment.RequiredCount != 2 {
		t.Fatalf("environment counts: required=%d secret=%d", environment.RequiredCount, environment.SecretCount)
	}
	if !environment.Rows[1].Secret {
		t.Fatal("the environment's secret row lost its mark")
	}
}

// The authority limits state that no current operational value is read, and
// that the initial value is design data shown for reading.
func TestSettingsDesignViewStatesItsLimits(t *testing.T) {
	view := studiohost.BuildSettingsDesignView(designViewWorkspace(t))
	joined := strings.Join(view.AuthorityLimits, "\n")
	if !strings.Contains(joined, "no current operational value") {
		t.Fatalf("limits=%q do not state the read boundary", joined)
	}
	if !strings.Contains(joined, "the initial value is design data") {
		t.Fatalf("limits=%q do not state the initial value's standing", joined)
	}
	if !strings.Contains(joined, "read-only") {
		t.Fatalf("limits=%q do not state the write boundary", joined)
	}
}

// An empty Workspace projects to no tables: "no settings" stays distinguishable
// from "a table with nothing in it".
func TestSettingsDesignViewOfAnEmptyWorkspaceIsEmpty(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "tei.workspace.yaml"),
		[]byte("workspace: empty_view\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("the empty Workspace did not load: %v", err)
	}
	view := studiohost.BuildSettingsDesignView(loaded)
	if len(view.Tables) != 0 {
		t.Fatalf("tables=%d, want 0", len(view.Tables))
	}
	// The Workbench requires an array. A nil slice also has length zero,
	// but encodes as null and would make a successful empty view look invalid.
	raw, err := json.Marshal(studiohost.SettingsDesignViewResponse{OK: true, Value: &view})
	if err != nil {
		t.Fatal(err)
	}
	var wire struct {
		OK    bool `json:"ok"`
		Value struct {
			Tables json.RawMessage `json:"tables"`
		} `json:"value"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil {
		t.Fatal(err)
	}
	if !wire.OK || string(wire.Value.Tables) != "[]" {
		t.Fatalf("empty design view must be a successful empty array, got %s", raw)
	}
}
