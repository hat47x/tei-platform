package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A parent declares little itself, so without a subtree pass tracing a parent
// would report that the generation lowered none of its meaning while its
// children's rules were lowered. Publish from the fixture itself so both
// digests match the current Load and the trace can classify the declaration.
func TestProjectIndexTraceReportsAGenerationLoweringADescendantsRule(t *testing.T) {
	rules, err := os.ReadFile(filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons", "semantic", "dispatch", "hold-reason-rules.tei.md"))
	if err != nil {
		t.Fatalf("read the rule document: %v", err)
	}
	shipment, err := os.ReadFile(filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons", "semantic", "dispatch", "shipment.tei"))
	if err != nil {
		t.Fatalf("read the data document: %v", err)
	}
	root := writeProjectIndexWorkspace(t, map[string]string{
		"semantic/index.tei.md": "# 本社\n\n<!-- tei: feature hq -->\n| item | value |\n| --- | --- |\n| title | 本社 |\n| summary | 全体の入口。 |\n",
		"semantic/hq.tei":       "namespace hq\n\ntype HqId from std.identifier\n",
		"semantic/dispatch/index.tei.md": "# 出荷デスク\n\n<!-- tei: feature hq.desk -->\n| item | value |\n| --- | --- |\n" +
			"| title | 出荷デスク |\n| summary | 出荷の記録と規則。 |\n| parent | hq |\n",
		"semantic/dispatch/shipment.tei":             string(shipment),
		"semantic/dispatch/hold-reason-rules.tei.md": string(rules),
	})
	generation := filepath.Join(t.TempDir(), "generation")
	var publication bytes.Buffer
	code, err := runTargetCommand([]string{"-workspace", root, "-out", generation, "-rule", "dispatch.shipment.hold_reason_required"}, &publication)
	if err != nil || code != 0 {
		t.Fatalf("publish code=%d err=%v body=%s", code, err, publication.String())
	}
	var out bytes.Buffer
	code, err = projectIndexTraceCommandWithGeneration(&out, root, "", "text", "hq", generation, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if !strings.Contains(out.String(), "下位が宣言する意味のうち、生成に入った規則:") {
		t.Fatalf("the parent does not report its child's lowered rule:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "dispatch.shipment.hold_reason_required") {
		t.Fatalf("the lowered rule is not named:\n%s", out.String())
	}
	// The unit itself declares no rule, so its own section must not claim one.
	if strings.Contains(out.String(), "この単位が宣言する意味のうち、生成に入った規則:") {
		t.Fatalf("the parent claims the rule as its own:\n%s", out.String())
	}

	var jsonOut bytes.Buffer
	code, err = projectIndexTraceCommandWithGeneration(&jsonOut, root, "", "json", "hq", generation, 0)
	if err != nil || code != 0 {
		t.Fatalf("json code=%d err=%v body=%s", code, err, jsonOut.String())
	}
	var envelope struct {
		Result struct {
			Generation *struct {
				Rules []struct {
					Subject struct {
						ID string `json:"id"`
					} `json:"subject"`
					Scope string `json:"scope"`
				} `json:"rules"`
			} `json:"generation"`
		} `json:"result"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v\n%s", err, jsonOut.String())
	}
	if envelope.Result.Generation == nil || len(envelope.Result.Generation.Rules) != 1 {
		t.Fatalf("generation=%+v", envelope.Result.Generation)
	}
	if envelope.Result.Generation.Rules[0].Scope != "subtree" {
		t.Fatalf("scope=%q, want subtree", envelope.Result.Generation.Rules[0].Scope)
	}
}
