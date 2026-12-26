package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectIndexTraceOfAParentNamesTheUnitsBelowEachChild(t *testing.T) {
	root := filepath.Join(testRepositoryRoot(t), "testdata", "project-index", "nested")
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "text", "design", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"下位フィーチャ:",
		"この単位の下に 2 単位（最大深さ 1）、直下 2",
		"最初に読む: semantic/customer/customer.tei.md",
		"最初に読む: semantic/sales/order.tei.md",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("parent trace lacks %q:\n%s", want, out.String())
		}
	}
}

func TestProjectIndexTraceOfAParentStopsALongChildList(t *testing.T) {
	// A root with a dozen children is a reading plan the reader has to navigate;
	// a flat list of names does not say which child holds how much. The list
	// stops after ten and names the rest, so the answer stays one screen.
	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/design.tei": "namespace design\n\ntype DesignId from std.identifier\n",
		"semantic/index.tei.md": "# 設計資産\n\n<!-- tei: feature design -->\n| item | value |\n| --- | --- |\n" +
			"| title | 設計資産 |\n| summary | 見本。 |\n",
		"semantic/unit00/index.tei.md": leafIndex("unit00", "design"),
		"semantic/unit01/index.tei.md": leafIndex("unit01", "design"),
		"semantic/unit02/index.tei.md": leafIndex("unit02", "design"),
		"semantic/unit03/index.tei.md": leafIndex("unit03", "design"),
		"semantic/unit04/index.tei.md": leafIndex("unit04", "design"),
		"semantic/unit05/index.tei.md": leafIndex("unit05", "design"),
		"semantic/unit06/index.tei.md": leafIndex("unit06", "design"),
		"semantic/unit07/index.tei.md": leafIndex("unit07", "design"),
		"semantic/unit08/index.tei.md": leafIndex("unit08", "design"),
		"semantic/unit09/index.tei.md": leafIndex("unit09", "design"),
		"semantic/unit10/index.tei.md": leafIndex("unit10", "design"),
		"semantic/unit11/index.tei.md": leafIndex("unit11", "design"),
		"semantic/unit00/model.tei":    "namespace unit00\n\ntype UnitId from std.identifier\n",
	})
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "text", "design", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"この単位の下に 12 単位（最大深さ 1）、直下 12",
		"…他 2",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("trace lacks %q:\n%s", want, out.String())
		}
	}
}

func leafIndex(id, parent string) string {
	return "# " + id + "\n\n<!-- tei: feature " + id + " -->\n| item | value |\n| --- | --- |\n" +
		"| title | " + id + " |\n| summary | 単位。 |\n| parent | " + parent + " |\n"
}
