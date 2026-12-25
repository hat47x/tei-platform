package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/workspace"
)

const projectIndexGrowthManifest = "workspace: project_index_growth\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n"

const projectIndexGrowthOrder = "# Order\n\n<!-- tei: data Order in sales -->\n| attribute | type |\n| --- | --- |\n| id | std.text |\n"

func writeProjectIndexGrowthFile(t *testing.T, root, name, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeProjectIndexGrowthIndex(t *testing.T, root, name, id, title, summary, parent string, entries []string) {
	t.Helper()
	body := fmt.Sprintf("# %s\n\n<!-- tei: feature %s -->\n| item | value |\n| --- | --- |\n| title | %s |\n| summary | %s |\n", title, id, title, summary)
	if parent != "" {
		body += fmt.Sprintf("| parent | %s |\n", parent)
	}
	for _, entry := range entries {
		body += fmt.Sprintf("| entry | %s |\n", entry)
	}
	writeProjectIndexGrowthFile(t, root, name, body)
}

type projectIndexGrowthView struct {
	Mode     string `json:"mode"`
	Features []struct {
		ID           string   `json:"id"`
		Parent       string   `json:"parent"`
		ParentSource string   `json:"parentSource"`
		Depth        int      `json:"depth"`
		Files        []string `json:"files"`
		Entries      []struct {
			Path string `json:"path"`
		} `json:"entries"`
	} `json:"features"`
	StartHere []struct {
		ID string `json:"id"`
	} `json:"startHere"`
}

func projectIndexGrowthBuild(t *testing.T, root string) projectIndexGrowthView {
	t.Helper()
	var out bytes.Buffer
	code, err := projectIndexCommand(&out, root, "", "json", "", 0)
	if err != nil || code != 0 {
		t.Fatalf("project-index code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		OK     bool                   `json:"ok"`
		Result projectIndexGrowthView `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil || !envelope.OK {
		t.Fatalf("decode: %v %s", err, out.String())
	}
	return envelope.Result
}

// TestProjectIndexGrowsOneFileIntoAFeatureTree is the growth case rather than a
// pair of fixed fixtures: it starts from one *.tei.md with no index, then adds
// one index, a child directory, and a nested child, checking after every step
// that the previous units remain and the new one appears only where added.
func TestProjectIndexGrowsOneFileIntoAFeatureTree(t *testing.T) {
	root := t.TempDir()
	writeProjectIndexGrowthFile(t, root, "tei.workspace.yaml", projectIndexGrowthManifest)
	writeProjectIndexGrowthFile(t, root, "semantic/order.tei.md", projectIndexGrowthOrder)
	if _, err := workspace.Load(root); err != nil {
		t.Fatalf("single *.tei.md does not load: %v", err)
	}

	// S0: no index is a valid state, not a broken workspace.
	view := projectIndexGrowthBuild(t, root)
	if view.Mode != "unindexed" || len(view.Features) != 0 || len(view.StartHere) != 0 {
		t.Fatalf("S0 view=%+v", view)
	}

	// S1: one index owns the one document and its own index file.
	writeProjectIndexGrowthIndex(t, root, "semantic/index.tei.md", "design", "設計", "全体の入口。", "", []string{"order.tei.md"})
	if _, err := workspace.Load(root); err != nil {
		t.Fatalf("one index does not load: %v", err)
	}
	view = projectIndexGrowthBuild(t, root)
	if view.Mode != "indexed" || len(view.Features) != 1 || len(view.StartHere) != 1 {
		t.Fatalf("S1 view=%+v", view)
	}
	if view.Features[0].ID != "design" || len(view.Features[0].Files) != 2 {
		t.Fatalf("S1 feature=%+v", view.Features[0])
	}
	if len(view.Features[0].Entries) != 1 || view.Features[0].Entries[0].Path != "semantic/order.tei.md" {
		t.Fatalf("S1 entries=%+v", view.Features[0].Entries)
	}

	// S2: a nested feature takes ownership of the files under its directory
	// without changing the root feature.
	writeProjectIndexGrowthFile(t, root, "semantic/rules/rule.tei.md", "# Rule\n\n<!-- tei: data Rule in rules -->\n| attribute | type |\n| --- | --- |\n| id | std.text |\n")
	writeProjectIndexGrowthIndex(t, root, "semantic/rules/index.tei.md", "rules", "規則", "規則の単位。", "", []string{"rule.tei.md"})
	if _, err := workspace.Load(root); err != nil {
		t.Fatalf("nested index does not load: %v", err)
	}
	view = projectIndexGrowthBuild(t, root)
	if len(view.Features) != 2 || len(view.StartHere) != 2 {
		t.Fatalf("S2 view=%+v", view)
	}
	byID := map[string]int{}
	for i, feature := range view.Features {
		byID[feature.ID] = i
	}
	rules := view.Features[byID["rules"]]
	if rules.Parent != "design" || rules.ParentSource != "directory" || rules.Depth != 1 {
		t.Fatalf("S2 rules=%+v", rules)
	}
	if len(rules.Files) != 2 || len(rules.Entries) != 1 || rules.Entries[0].Path != "semantic/rules/rule.tei.md" {
		t.Fatalf("S2 rules files/entries=%+v", rules)
	}
	design := view.Features[byID["design"]]
	for _, file := range design.Files {
		if file == "semantic/rules/rule.tei.md" {
			t.Fatalf("S2 root still owns the child's file: %+v", design)
		}
	}

	// S3: a deeper child under the same unit; the root and rules answers do
	// not move, and the new child owns only its own directory.
	writeProjectIndexGrowthFile(t, root, "semantic/rules/checks/check.tei.md", "# Check\n\n<!-- tei: data Check in rules -->\n| attribute | type |\n| --- | --- |\n| id | std.text |\n")
	writeProjectIndexGrowthIndex(t, root, "semantic/rules/checks/index.tei.md", "checks", "検査", "規則の検査。", "", []string{"check.tei.md"})
	if _, err := workspace.Load(root); err != nil {
		t.Fatalf("deep nested index does not load: %v", err)
	}
	view = projectIndexGrowthBuild(t, root)
	if len(view.Features) != 3 || len(view.StartHere) != 3 {
		t.Fatalf("S3 view=%+v", view)
	}
	for i := range view.Features {
		byID[view.Features[i].ID] = i
	}
	checks := view.Features[byID["checks"]]
	if checks.Parent != "rules" || checks.Depth != 2 || len(checks.Files) != 2 {
		t.Fatalf("S3 checks=%+v", checks)
	}
	if view.StartHere[0].ID != "design" || view.StartHere[1].ID != "rules" || view.StartHere[2].ID != "checks" {
		t.Fatalf("S3 reading order=%+v", view.StartHere)
	}
}
