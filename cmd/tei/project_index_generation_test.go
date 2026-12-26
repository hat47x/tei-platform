package main

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// generationRecordFixture is a real published generation: the two records a
// `tei target -workspace examples/dispatch-reasons -rule
// dispatch.shipment.hold_reason_required` run wrote. A hand-built record would
// drift from what the generator actually publishes.
func generationRecordFixture(t *testing.T) string {
	t.Helper()
	return filepath.Join(testRepositoryRoot(t), "cmd", "tei", "testdata", "project-index-generation")
}

func TestProjectIndexTraceReportsThePubishedGenerationThatLoweredTheUnit(t *testing.T) {
	generation := generationRecordFixture(t)
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"),
		"", "text", "dispatch.shipment", generation, 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	for _, want := range []string{
		"生成への入力（公開された生成記録から）:",
		"対象: go main",
		"生成物: 5 ファイル",
		"この単位が宣言する意味のうち、生成に入った規則:",
		"dispatch.shipment.hold_reason_required — 規則 dispatch.shipment.hold_reason_required（semantic/dispatch/hold-reason-rules.tei.md:17）",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("generation trace lacks %q:\n%s", want, out.String())
		}
	}
}

func TestProjectIndexTraceSaysWhenTheGenerationLoweredNoneOfTheUnitsMeaning(t *testing.T) {
	// `design` declares the namespace and its type; this generation lowered a
	// rule from another unit. The empty intersection says what it is, and says
	// that it is not proof that no generated file reads the unit.
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, filepath.Join(testRepositoryRoot(t), "examples", "project-index", "nested"),
		"", "text", "customer", generationRecordFixture(t), 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if strings.Contains(out.String(), "この単位が宣言する意味のうち、生成に入った規則:") {
		t.Fatalf("an unrelated unit reports a lowered rule:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "生成物が意味を読まないことの証明ではない") {
		t.Fatalf("the empty case does not say what it is not:\n%s", out.String())
	}
}

func TestProjectIndexTraceCarriesTheGenerationInJSON(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"),
		"", "json", "dispatch.shipment", generationRecordFixture(t), 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	var envelope struct {
		Result struct {
			Generation *struct {
				Directory      string `json:"directory"`
				SourceRevision string `json:"sourceRevision"`
				Files          int    `json:"files"`
				Rules          []struct {
					Subject struct {
						Kind string `json:"kind"`
						ID   string `json:"id"`
					} `json:"subject"`
					Scope string `json:"scope"`
				} `json:"rules"`
			} `json:"generation"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode: %v\n%s", err, out.String())
	}
	generation := envelope.Result.Generation
	if generation == nil {
		t.Fatalf("no generation in the trace JSON:\n%s", out.String())
	}
	if generation.Directory == "" || generation.SourceRevision == "" || generation.Files == 0 {
		t.Fatalf("generation=%+v, want the record identity", generation)
	}
	if len(generation.Rules) != 1 || generation.Rules[0].Subject.ID != "dispatch.shipment.hold_reason_required" ||
		generation.Rules[0].Scope != "unit" {
		t.Fatalf("generation rules=%+v, want the unit's own rule", generation.Rules)
	}
}

func TestProjectIndexTraceWithoutAGenerationOmitsIt(t *testing.T) {
	var out bytes.Buffer
	code, err := projectIndexTraceCommand(&out, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"), "", "json", "dispatch.shipment", 0)
	if err != nil || code != 0 {
		t.Fatalf("code=%d err=%v body=%s", code, err, out.String())
	}
	if strings.Contains(out.String(), "generation") {
		t.Fatalf("a trace without -generation reports one:\n%s", out.String())
	}
}

func TestProjectIndexTraceRefusesAnUnreadableGenerationBeforeAnyProjection(t *testing.T) {
	empty := t.TempDir()
	var out bytes.Buffer
	code, err := projectIndexTraceCommandWithGeneration(&out, filepath.Join(testRepositoryRoot(t), "examples", "dispatch-reasons"),
		"", "text", "dispatch.shipment", empty, 0)
	// The failure is carried in the envelope, which is how the other
	// project-index failures are reported: a written failure is not also returned
	// as a Go error.
	if err != nil {
		t.Fatalf("err=%v, want the failure in the envelope; body=%s", err, out.String())
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2", code)
	}
	var envelope struct {
		Error *struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	if decodeErr := json.Unmarshal([]byte(out.String()), &envelope); decodeErr != nil || envelope.Error == nil {
		t.Fatalf("no failure envelope: %v\n%s", decodeErr, out.String())
	}
	if envelope.Error.Code != "PROJECT_INDEX_GENERATION_FAILED" {
		t.Fatalf("error code=%q", envelope.Error.Code)
	}
	if strings.Contains(out.String(), "変更範囲") {
		t.Fatalf("the projection was written after the record failed to read:\n%s", out.String())
	}
}
