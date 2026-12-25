package jobflow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fanoutSpec(t *testing.T, directory, itemsPath, logPath string, parallel int, timeout string) string {
	t.Helper()
	args := []string{"-test.run=TestJobflowFanoutHelper"}
	body := map[string]any{
		"schemaVersion": SchemaVersion,
		"id":            "fanout-probe",
		"revision":      "1",
		"runKey":        map[string]any{"source": "fixed", "value": "fanout-one"},
		"steps": []any{map[string]any{
			"id":            "items",
			"kind":          KindFanout,
			"program":       os.Args[0],
			"args":          args,
			"itemsFile":     itemsPath,
			"itemsParallel": parallel,
			"timeout":       timeout,
			"env": map[string]string{
				"JOBFLOW_FANOUT_HELPER": "1",
				"JOBFLOW_FANOUT_LOG":    logPath,
			},
		}},
	}
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "spec.json")
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func writeFanoutItems(t *testing.T, path string, payloads []string) {
	t.Helper()
	items := make([]map[string]any, 0, len(payloads))
	for _, payload := range payloads {
		items = append(items, map[string]any{"payload": payload})
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestJobflowFanoutHelper is the child process of the fan-out tests. It records
// the item it ran and can fail once to exercise recovery.
func TestJobflowFanoutHelper(t *testing.T) {
	if os.Getenv("JOBFLOW_FANOUT_HELPER") != "1" {
		t.Skip("helper process")
	}
	logPath := os.Getenv("JOBFLOW_FANOUT_LOG")
	line := os.Getenv("JOBFLOW_ITEM_INDEX") + ":" + os.Getenv("JOBFLOW_ITEM_JSON") + "\n"
	appendTo := func() error {
		file, err := os.OpenFile(logPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, writeErr := file.WriteString(line)
		closeErr := file.Close()
		if writeErr != nil {
			return writeErr
		}
		return closeErr
	}
	if err := appendTo(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
	if strings.Contains(line, `"fail":"once"`) {
		sentinel := logPath + ".sentinel"
		if _, err := os.Stat(sentinel); err == nil {
			os.Exit(0)
		}
		if err := os.WriteFile(sentinel, []byte("seen"), 0o600); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		os.Exit(1)
	}
	os.Exit(0)
}

func readFanoutLog(t *testing.T, path string) []string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return nil
	}
	return strings.Split(trimmed, "\n")
}

func TestFanoutRunsEveryItemAndRecordsAnAggregate(t *testing.T) {
	directory := t.TempDir()
	itemsPath := filepath.Join(directory, "items.json")
	logPath := filepath.Join(directory, "items.log")
	writeFanoutItems(t, itemsPath, []string{"p1", "p2", "p3", "p4", "p5"})
	specPath := fanoutSpec(t, directory, itemsPath, logPath, 3, "")
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	report, err := Run(context.Background(), options)
	if err != nil {
		t.Fatalf("fanout run: %v", err)
	}
	if report.Verdict != VerdictComplete || len(report.Steps) != 1 || report.Steps[0].Status != StepSucceeded {
		t.Fatalf("verdict=%s steps=%+v", report.Verdict, report.Steps)
	}
	joined := strings.Join(report.Steps[0].Diagnostics, " ")
	for _, expected := range []string{"items-total:5", "items-succeeded:5", "items-unknown:0", "items-not-run:0", "items-parallel:3", "items-are-not-a-business-result:true"} {
		if !strings.Contains(joined, expected) {
			t.Fatalf("diagnostics %q do not contain %q", joined, expected)
		}
	}
	aggregatePath := filepath.Join(report.RunDir, "steps", "items", "items.json")
	raw, err := os.ReadFile(aggregatePath)
	if err != nil {
		t.Fatal(err)
	}
	var aggregate FanoutItemsReport
	if err := json.Unmarshal(raw, &aggregate); err != nil {
		t.Fatal(err)
	}
	if aggregate.Total != 5 || aggregate.Executed != 5 || aggregate.Succeeded != 5 || len(aggregate.Items) != 5 {
		t.Fatalf("aggregate=%+v", aggregate)
	}
	if len(report.Steps[0].Outputs) != 1 || report.Steps[0].Outputs[0].Path != aggregatePath {
		t.Fatalf("the step did not observe its aggregate record: %+v", report.Steps[0].Outputs)
	}
	logLines := readFanoutLog(t, logPath)
	if len(logLines) != 5 {
		t.Fatalf("helper log=%v; want one line per item", logLines)
	}
	for _, payload := range []string{"p1", "p2", "p3", "p4", "p5"} {
		found := false
		for _, line := range logLines {
			if strings.Contains(line, `"payload":"`+payload+`"`) {
				found = true
			}
		}
		if !found {
			t.Fatalf("payload %q was not observed in %v", payload, logLines)
		}
	}
	verified, verifyErr := Verify(VerifyOptions{SpecPath: specPath, JournalPath: options.JournalPath, RunKey: "fanout-one", BaseDir: directory})
	if verifyErr != nil {
		t.Fatalf("verify: %v", verifyErr)
	}
	if !verified.OK {
		t.Fatalf("a complete fanout run did not verify: %+v / %v", verified.Checks, verified.Problems)
	}
}

func TestFanoutUnknownItemNeedsLookupAndResumeReruns(t *testing.T) {
	directory := t.TempDir()
	itemsPath := filepath.Join(directory, "items.json")
	logPath := filepath.Join(directory, "items.log")
	items := []map[string]any{
		{"payload": "p1"},
		{"payload": "bad", "fail": "once"},
		{"payload": "p3"},
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(itemsPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := fanoutSpec(t, directory, itemsPath, logPath, 2, "")
	options := Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	}
	first, err := Run(context.Background(), options)
	if err != nil {
		t.Fatalf("first fanout run: %v", err)
	}
	if first.Verdict != VerdictFailed || first.Steps[0].Status != StepUnknown {
		t.Fatalf("first run verdict=%s step=%+v; want an unknown item", first.Verdict, first.Steps[0])
	}
	joined := strings.Join(first.Steps[0].Diagnostics, " ")
	if !strings.Contains(joined, "items-unknown:1") || !strings.Contains(joined, "items-not-run:1") {
		t.Fatalf("diagnostics do not record the unknown and not-run items: %s", joined)
	}

	// The aggregate is not per-item proof, so "applied" is refused.
	applied := options
	applied.Resolutions = map[string]string{"items": "applied"}
	if _, appliedErr := PreviewResume(applied); appliedErr == nil || !strings.Contains(appliedErr.Error(), "per-item") {
		t.Fatalf("fanout applied preview was not refused: %v", appliedErr)
	}
	preview, previewErr := PreviewResume(options)
	if previewErr == nil || len(preview.Pending) != 1 || preview.Pending[0] != "items" {
		t.Fatalf("pending preview=%+v err=%v", preview, previewErr)
	}
	if len(preview.PendingDetail) != 1 || preview.PendingDetail[0].StepID != "items" || preview.PendingDetail[0].Status != StepUnknown {
		t.Fatalf("pending detail=%+v; want the unknown fanout step addressable", preview.PendingDetail)
	}
	resumed := options
	resumed.Resume = true
	resumed.Resolutions = map[string]string{"items": "not-applied"}
	second, err := Run(context.Background(), resumed)
	if err != nil {
		t.Fatalf("resume fanout: %v", err)
	}
	if second.Verdict != VerdictComplete || second.Steps[0].Status != StepSucceeded {
		t.Fatalf("resume verdict=%s step=%+v; want the rerun to succeed", second.Verdict, second.Steps[0])
	}
	joined = strings.Join(second.Steps[0].Diagnostics, " ")
	if !strings.Contains(joined, "items-succeeded:3") {
		t.Fatalf("resume diagnostics=%s; want every item rerun and succeeded", joined)
	}
}

func TestFanoutRefusesInvalidDeclarations(t *testing.T) {
	cases := map[string]string{
		"no-program": `{"itemsFile":"items.json"}`,
		"outputs":    `{"program":"go","itemsFile":"items.json","outputs":[{"name":"x","path":"x"}]}`,
		"too-wide":   `{"program":"go","itemsFile":"items.json","itemsParallel":33}`,
		"shell":      `{"program":"go","itemsFile":"items.json","shell":true,"args":["echo hi"]}`,
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			spec := fmt.Sprintf(`{"schemaVersion":%q,"id":"fanout-bad","revision":"1","runKey":{"source":"fixed","value":"one"},"steps":[{"id":"items","kind":%q,%s}]}`, SchemaVersion, KindFanout, body)
			path := writeSpec(t, t.TempDir(), "spec.json", spec)
			if _, _, err := LoadSpec(path); err == nil {
				t.Fatalf("invalid fanout declaration %q was accepted", name)
			}
		})
	}
}

func TestFanoutRefusesAnEmptyItemSetAtRunTime(t *testing.T) {
	directory := t.TempDir()
	itemsPath := filepath.Join(directory, "items.json")
	logPath := filepath.Join(directory, "items.log")
	if err := os.WriteFile(itemsPath, []byte("[]"), 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := fanoutSpec(t, directory, itemsPath, logPath, 2, "")
	report, err := Run(context.Background(), Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	})
	if err != nil {
		t.Fatalf("an empty item set was refused as a definition error instead of a failed step: %v", err)
	}
	if report.Verdict != VerdictFailed || len(report.Steps) != 1 || report.Steps[0].Status != StepFailed {
		t.Fatalf("verdict=%s steps=%+v", report.Verdict, report.Steps)
	}
	if detail := report.Steps[0].Detail; !strings.Contains(detail, "want 1..100") {
		t.Fatalf("empty item set detail=%q", detail)
	}
}

func TestFanoutRefusesMoreThanOneHundredItems(t *testing.T) {
	directory := t.TempDir()
	itemsPath := filepath.Join(directory, "items.json")
	logPath := filepath.Join(directory, "items.log")
	items := make([]map[string]any, 0, 101)
	for index := 0; index < 101; index++ {
		items = append(items, map[string]any{"payload": fmt.Sprintf("p%d", index)})
	}
	encoded, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(itemsPath, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	specPath := fanoutSpec(t, directory, itemsPath, logPath, 4, "")
	report, err := Run(context.Background(), Options{
		SpecPath: specPath, BaseDir: directory,
		JournalPath: filepath.Join(t.TempDir(), "journal.jsonl"),
		RunDirRoot:  filepath.Join(t.TempDir(), "runs"),
	})
	if err != nil {
		t.Fatalf("101 items were refused as a definition error instead of a failed step: %v", err)
	}
	if report.Verdict != VerdictFailed || report.Steps[0].Status != StepFailed {
		t.Fatalf("verdict=%s step=%+v", report.Verdict, report.Steps[0])
	}
	if detail := report.Steps[0].Detail; !strings.Contains(detail, "want 1..100") {
		t.Fatalf("101-item detail=%q", detail)
	}

}

func TestFanoutRefusesARunnerOwnedItemEnvName(t *testing.T) {
	spec := fmt.Sprintf(`{"schemaVersion":%q,"id":"fanout-env","revision":"1","runKey":{"source":"fixed","value":"one"},"steps":[{"id":"items","kind":%q,"program":"go","itemsFile":"items.json","env":{"JOBFLOW_ITEM_JSON":"override"}}]}`, SchemaVersion, KindFanout)
	path := writeSpec(t, t.TempDir(), "spec.json", spec)
	if _, _, err := LoadSpec(path); err == nil {
		t.Fatal("a step env that overrides JOBFLOW_ITEM_JSON was accepted")
	}
}
