package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// A parent's own files declare little, so its own change scope reads as
// "nothing here changes anything" while the rules and data sit in its
// children. The subtree scope answers the question the parent was asked:
// what below this unit is read from outside it.
func TestProjectIndexTraceOfAParentShowsWhatTheSubtreeIsReadBy(t *testing.T) {
	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/index.tei.md":                "# 入口\n\n<!-- tei: feature hub -->\n| item | value |\n| --- | --- |\n| title | 入口 |\n| summary | 全体の入口。 |\n",
		"semantic/hub.tei":                     "namespace hub\n\ntype HubId from std.identifier\n",
		"semantic/platform/index.tei.md":       "# 基盤\n\n<!-- tei: feature platform -->\n| item | value |\n| --- | --- |\n| title | 基盤 |\n| summary | 基盤の単位。 |\n| parent | hub |\n",
		"semantic/platform/platform.tei":       "namespace platform\n\ntype PlatformId from std.identifier\n",
		"semantic/platform/rules/index.tei.md": "# 基盤の規則\n\n<!-- tei: feature platform.rules -->\n| item | value |\n| --- | --- |\n| title | 基盤の規則 |\n| summary | 基盤の共有データ。 |\n| parent | platform |\n",
		"semantic/platform/rules/contract.tei": "namespace platform\n\ntype PlatformRef from std.identifier\n\ndata Contract {\n    attribute contract_id type platform.platform_ref\n    attribute label type std.text\n}\n",
		"semantic/watch/index.tei.md":          "# 監視\n\n<!-- tei: feature watch -->\n| item | value |\n| --- | --- |\n| title | 監視 |\n| summary | 基盤の契約を読む外の単位。 |\n| parent | hub |\n",
		"semantic/watch/watch.tei":             "namespace watch\n\ntype WatchId from std.identifier\n",
		"semantic/watch/reader.tei.md":         "# 監視の読み\n\n```tei\nnamespace watch\n\nrule watch.contract_label_stated:\n  platform.contract.label is required if platform.contract.contract_id\n```\n",
	})
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "text", "platform", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"下位を含む変更範囲（この単位の下が宣言する意味を、外から読む箇所）:",
		"下位が宣言する意味:",
		"platform.contract.label <- watch (使用) semantic/watch/reader.tei.md:7",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("subtree scope lacks %q:\n%s", want, out.String())
		}
	}
	// The parent's own scope stays separate: this unit's own files declare only
	// its namespace, so the change scope of its own meaning is not the same
	// answer as the subtree's.
	if !strings.Contains(out.String(), "\n変更範囲（この単位の外から読む箇所）:") {
		t.Fatalf("the own-scope section was replaced by the subtree one:\n%s", out.String())
	}

	var jsonOut bytes.Buffer
	code, err = projectIndexTraceCommand(&jsonOut, root, "", "json", "platform", 0)
	if err != nil || code != 0 {
		t.Fatalf("json code=%d err=%v body=%s", code, err, jsonOut.String())
	}
	var envelope struct {
		Result struct {
			SubtreeDeclares int `json:"subtreeDeclares"`
			SubtreeReaders  []struct {
				Subject      string `json:"subject"`
				Feature      string `json:"feature"`
				ArtifactPath string `json:"artifactPath"`
			} `json:"subtreeReaders"`
		} `json:"result"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v\n%s", err, jsonOut.String())
	}
	if envelope.Result.SubtreeDeclares < 3 {
		t.Fatalf("subtreeDeclares=%d, want the contract's subjects", envelope.Result.SubtreeDeclares)
	}
	if len(envelope.Result.SubtreeReaders) == 0 {
		t.Fatalf("no subtree readers in JSON:\n%s", jsonOut.String())
	}
	for _, reader := range envelope.Result.SubtreeReaders {
		if reader.Feature != "watch" || reader.ArtifactPath != "semantic/watch/reader.tei.md" {
			t.Fatalf("subtreeReader=%+v, want only the outside unit", reader)
		}
	}
}

// A leaf has nothing below it, so the section is absent rather than reporting
// zero as a measurement.
func TestProjectIndexTraceOfALeafHasNoSubtreeScopeSection(t *testing.T) {
	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/index.tei.md":      "# 入口\n\n<!-- tei: feature hub -->\n| item | value |\n| --- | --- |\n| title | 入口 |\n| summary | 全体の入口。 |\n",
		"semantic/leaf/index.tei.md": "# 葉\n\n<!-- tei: feature leaf -->\n| item | value |\n| --- | --- |\n| title | 葉 |\n| summary | 葉の単位。 |\n| parent | hub |\n",
		"semantic/leaf/model.tei":    "namespace leaf\n\ntype LeafId from std.identifier\n",
	})
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, root, "", "text", "leaf", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if strings.Contains(out.String(), "下位を含む変更範囲") {
		t.Fatalf("a leaf reports a subtree scope:\n%s", out.String())
	}
}
