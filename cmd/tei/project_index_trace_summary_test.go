package main

import (
	"bytes"
	"strings"
	"testing"
)

// Above a handful, one line per position becomes a wall: a root can be read
// from one file at scores of positions. The sections name who reaches in and
// how much instead, and leave the positions to the JSON.
func TestProjectIndexTraceSummarisesManyChangeScopePositions(t *testing.T) {
	var rules []string
	for i := 0; i < 6; i++ {
		rules = append(rules, "rule watch.contract_label_stated_"+string(rune('a'+i))+":\n"+
			"  platform.contract.label is required if platform.contract.contract_id")
	}
	reader := "# 監視の読み\n\n```tei\nnamespace watch\n\n" + strings.Join(rules, "\n\n") + "\n```\n"

	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/index.tei.md":                "# 入口\n\n<!-- tei: feature hub -->\n| item | value |\n| --- | --- |\n| title | 入口 |\n| summary | 全体の入口。 |\n",
		"semantic/hub.tei":                     "namespace hub\n\ntype HubId from std.identifier\n",
		"semantic/platform/index.tei.md":       "# 基盤\n\n<!-- tei: feature platform -->\n| item | value |\n| --- | --- |\n| title | 基盤 |\n| summary | 基盤の単位。 |\n| parent | hub |\n",
		"semantic/platform/platform.tei":       "namespace platform\n\ntype PlatformId from std.identifier\n",
		"semantic/platform/rules/index.tei.md": "# 基盤の規則\n\n<!-- tei: feature platform.rules -->\n| item | value |\n| --- | --- |\n| title | 基盤の規則 |\n| summary | 基盤の共有データ。 |\n| parent | platform |\n",
		"semantic/platform/rules/contract.tei": "namespace platform\n\ntype PlatformRef from std.identifier\n\ndata Contract {\n    attribute contract_id type platform.platform_ref\n    attribute label type std.text\n}\n",
		"semantic/watch/index.tei.md":          "# 監視\n\n<!-- tei: feature watch -->\n| item | value |\n| --- | --- |\n| title | 監視 |\n| summary | 基盤の契約を読む外の単位。 |\n| parent | hub |\n",
		"semantic/watch/watch.tei":             "namespace watch\n\ntype WatchId from std.identifier\n",
		"semantic/watch/reader.tei.md":         reader,
	})
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "text", "platform", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"件（1 単位・1 ファイルから。位置は JSON の subtreeReaders にある）",
		"watch から",
		"semantic/watch/reader.tei.md から",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("summary lacks %q:\n%s", want, out.String())
		}
	}
	// The positions stay in the JSON; the text stops repeating them.
	if strings.Contains(out.String(), "subtreeReaders") == false {
		t.Fatalf("the summary does not say where the positions are:\n%s", out.String())
	}
	if strings.Count(out.String(), "platform.contract.label <- watch") > 0 {
		t.Fatalf("the summary still lists every position:\n%s", out.String())
	}
}
