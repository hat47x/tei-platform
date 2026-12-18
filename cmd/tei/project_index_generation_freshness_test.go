package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A generation record answers about the version it read. Without naming the
// difference, a record made from another Workspace file or from an older
// managed Source set reads as an answer about the files now on disk.
func TestProjectIndexTraceSaysWhenTheGenerationIsAnotherVersion(t *testing.T) {
	generation := generationRecordFixture(t)
	source := filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons")

	// Fresh: the fixture was published from this example, so the managed Source
	// set is the same one this Load sees.
	var fresh bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&fresh, source, "", "text", "dispatch.shipment", generation, false, 0)
	if err != nil || code != 0 {
		t.Fatalf("fresh code=%d err=%v body=%s", code, err, fresh.String())
	}
	if !strings.Contains(fresh.String(), "現在の Source と同じ版の生成") {
		t.Fatalf("the matching record does not say it matches:\n%s", fresh.String())
	}

	// Older sources: one managed file differs in a copy whose manifest bytes are
	// the example's own, so the version the record read is not the version
	// this Load sees and the Workspace itself is the same.
	root := copyWorkspaceForVersionTest(t, source, func(shipment string) string {
		return strings.Replace(shipment, "attribute destination type std.code", "attribute destination type std.text", 1)
	})
	var stale bytes.Buffer
	code, err = projectIndexTraceCommandWithGeneration(&stale, root, "", "text", "dispatch.shipment", generation, false, 0)
	if err != nil || code != 0 {
		t.Fatalf("stale code=%d err=%v body=%s", code, err, stale.String())
	}
	if !strings.Contains(stale.String(), "記録は別の版の Source から作られた") {
		t.Fatalf("the older record does not say it is another version:\n%s", stale.String())
	}
	// The manifest is the same file, so this is a version difference, not a
	// different Workspace.
	if strings.Contains(stale.String(), "manifest の一致を確認できない") {
		t.Fatalf("a source change was reported as another Workspace:\n%s", stale.String())
	}

	var jsonOut bytes.Buffer
	code, err = projectIndexTraceCommandWithGeneration(&jsonOut, root, "", "json", "dispatch.shipment", generation, false, 0)
	if err != nil || code != 0 {
		t.Fatalf("json code=%d err=%v body=%s", code, err, jsonOut.String())
	}
	var envelope struct {
		Result struct {
			Generation struct {
				ManifestMatches        bool   `json:"manifestMatches"`
				SourcesMatch           bool   `json:"sourcesMatch"`
				RecordedManifestSHA256 string `json:"recordedManifestSha256"`
				CurrentSourceRevision  string `json:"currentSourceRevision"`
			} `json:"generation"`
		} `json:"result"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v\n%s", err, jsonOut.String())
	}
	got := envelope.Result.Generation
	if !got.ManifestMatches || got.SourcesMatch {
		t.Fatalf("freshness=%+v, want the manifest to match and the sources to differ", got)
	}
	if got.RecordedManifestSHA256 == "" || got.CurrentSourceRevision == "" {
		t.Fatalf("freshness=%+v, want both revisions named", got)
	}
}

func TestProjectIndexTraceGenerationRevisionChangesAfterIndexOnlyEdit(t *testing.T) {
	source := filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons")
	root := copyWorkspaceForVersionTest(t, source, func(document string) string { return document })
	generation := generationRecordFixture(t)
	observe := func() projectIndexTraceValue {
		t.Helper()
		var out bytes.Buffer
		code, err := projectIndexTraceCommandWithGeneration(&out, root, "", "json", "dispatch.shipment", generation, false, 0)
		if err != nil || code != 0 {
			t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
		}
		var envelope struct{ Result projectIndexTraceValue }
		if err := json.Unmarshal(out.Bytes(), &envelope); err != nil || envelope.Result.Generation == nil {
			t.Fatalf("decode generation: %v\n%s", err, out.String())
		}
		return envelope.Result
	}
	before := observe()
	if !before.Generation.ManifestMatches || !before.Generation.SourcesMatch {
		t.Fatalf("baseline must match the generation record: %+v", before.Generation)
	}

	path := filepath.Join(root, "semantic", "dispatch", "index.tei.md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	const summary = "出荷保留の規則を最初に読む。"
	const old = "保留した出荷に理由を要求する規則と、その規則が読む出荷の Data。"
	if !strings.Contains(string(doc), old) {
		t.Fatal("missing original summary")
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(doc), old, summary, 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	after := observe()
	g := after.Generation
	if after.Feature.Summary != summary || !g.ManifestMatches || g.SourcesMatch ||
		g.SourceRevision != before.Generation.SourceRevision || g.CurrentSourceRevision == before.Generation.CurrentSourceRevision {
		t.Fatalf("summary=%q, generation=%+v; want the edited summary and different current Source revision", after.Feature.Summary, g)
	}
	if len(g.Rules) != 1 || g.Rules[0].Subject.ID != "dispatch.shipment.hold_reason_required" || g.Rules[0].Scope != "" {
		t.Fatalf("recorded rule must remain visible without current ownership: %+v", g.Rules)
	}
}

// A record from a different Workspace manifest must not be read as an answer
// about this one.
func TestProjectIndexTraceSaysWhenTheGenerationIsAnotherWorkspace(t *testing.T) {
	root := writeProjectIndexWorkspace(t, map[string]string{
		// A different manifest digest than the fixture's workspace, because the
		// helper's workspace line differs.
		"semantic/dispatch/index.tei.md": "# 出荷\n\n<!-- tei: feature dispatch.shipment -->\n| item | value |\n| --- | --- |\n" +
			"| title | 出荷 |\n| summary | 出荷の単位。 |\n",
	})
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, root, "", "text", "dispatch.shipment", generationRecordFixture(t), false, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "manifest の一致を確認できない") {
		t.Fatalf("a foreign record was not named as one:\n%s", out.String())
	}
}

// copyWorkspaceForVersionTest copies the Workspace with the same manifest bytes
// and rewrites one managed document, so the record's manifest digest still
// matches while the managed Source set does not.
func copyWorkspaceForVersionTest(t *testing.T, source string, rewrite func(string) string) string {
	t.Helper()
	root := t.TempDir()
	for _, name := range []string{"tei.workspace.yaml", "semantic/dispatch/index.tei.md", "semantic/dispatch/hold-reason-rules.tei.md", "semantic/dispatch/shipment.tei"} {
		if _, err := os.Stat(filepath.Join(source, name)); err != nil {
			continue
		}
		document, err := os.ReadFile(filepath.Join(source, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		if name == "semantic/dispatch/shipment.tei" {
			document = []byte(rewrite(string(document)))
		}
		path := filepath.Join(root, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, document, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}
