package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

func syntheticTargets(method string) map[string]spec.TargetMeasurement {
	units := map[string]string{
		spec.TargetWallMS: "ms", spec.TargetCPUMS: "ms", spec.TargetPeakRSS: "MB",
		spec.TargetReadMB: "MB", spec.TargetWriteMB: "MB", spec.TargetTempMB: "MB",
	}
	boundaries := map[string]string{
		spec.TargetWallMS:  "process wall clock, minimum over interleaved rounds",
		spec.TargetCPUMS:   "process CPU, median over rounds",
		spec.TargetPeakRSS: "process peak working set, median over rounds",
		spec.TargetReadMB:  "logical bytes read by pipeline, median",
		spec.TargetWriteMB: "logical bytes written by pipeline, median",
		spec.TargetTempMB:  "logical spill bytes, median",
	}
	out := map[string]spec.TargetMeasurement{}
	for target, unit := range units {
		out[target] = spec.TargetMeasurement{Unit: unit, Method: method, Boundary: boundaries[target]}
	}
	return out
}

func writeReceiptSet(t *testing.T, dir, name string, start, count int, join *spec.JoinContext) (string, *spec.Workload) {
	t.Helper()
	path := filepath.Join(dir, name+".jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var first *spec.Workload
	for i := 0; i < count; i++ {
		id := start + i
		w := spec.Workload{
			Version: spec.SchemaVersion, ID: "w-" + name + "-" + strconv.Itoa(id),
			Data: spec.DataSpec{Rows: 5000 + id*700, RowWidthBytes: 32, Seed: int64(id + 1),
				Distributions: spec.DefaultDistributions(spec.DistUniform)},
			Pipeline: spec.PipelineSpec{
				Filter:    spec.FilterSpec{Column: "quantity", Threshold: 6, Selectivity: 0.4},
				Aggregate: spec.AggregateSpec{Strategy: spec.StrategyHash, GroupBy: "category", GroupCount: 100, BatchSize: 2048},
				Write:     spec.WriteSpec{Format: "csv", FlushEvery: 50, OutputRows: 100},
			},
			Resources: spec.Resources{CPUCount: 8, MemLimitMB: 256, Parallelism: 1},
		}
		if first == nil {
			copied := w
			first = &copied
		}
		for rep := 0; rep < 3; rep++ {
			method := "synthetic-test"
			receipt := spec.Receipt{
				Version: spec.SchemaVersion, RunID: w.ID + "-r" + strconv.Itoa(rep), ProfileID: w.ID, Profile: w,
				Join: join, Rep: rep,
				Outcome: spec.Outcome{
					WallMS: 100 + float64(id)*5 + float64(rep)*10, CPUMS: 50, PeakRSSMB: 12,
					ReadMB: 1, WriteMB: 0.2, TempMB: 0,
					MeasuredTargets: []string{spec.TargetWallMS, spec.TargetCPUMS, spec.TargetPeakRSS, spec.TargetReadMB, spec.TargetWriteMB, spec.TargetTempMB},
					RowsIn:          w.Data.Rows, RowsOut: w.OutputRows(), Groups: w.OutputRows(),
					Checksum: "observed-" + w.ID,
					Measurement: spec.MeasurementMetadata{
						Method: method, OS: runtime.GOOS, Arch: runtime.GOARCH, CPUCount: 8,
						MeasuredAt: "2026-12-10T00:00:00Z", Targets: syntheticTargets(method),
					},
				},
			}
			raw, err := json.Marshal(receipt)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.WriteString(string(raw) + "\n"); err != nil {
				t.Fatal(err)
			}
		}
	}
	return path, first
}

func TestCLICalibratePredictEvaluateJoin(t *testing.T) {
	dir := t.TempDir()
	trainPath, workload := writeReceiptSet(t, dir, "train", 0, 24, nil)
	holdoutPath, _ := writeReceiptSet(t, dir, "holdout", 1000, 16, nil)
	artifactPath := filepath.Join(dir, "artifact.json")
	var out bytes.Buffer
	if code := run([]string{"calibrate", "-receipts", trainPath, "-out", artifactPath, "-method", "hybrid"}, &out, &out); code != 0 {
		t.Fatalf("calibrate exited %d: %s", code, out.String())
	}

	profilePath := filepath.Join(dir, "profile.json")
	if err := spec.SaveJSON(profilePath, workload); err != nil {
		t.Fatal(err)
	}
	predPath := filepath.Join(dir, "prediction.json")
	out.Reset()
	if code := run([]string{"predict", "-profile", profilePath, "-model", artifactPath, "-out", predPath}, &out, &out); code != 0 {
		t.Fatalf("predict exited %d: %s", code, out.String())
	}
	var prediction forecastPrediction
	raw, err := os.ReadFile(predPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &prediction); err != nil {
		t.Fatal(err)
	}
	if prediction.Confidence == "" || len(prediction.Targets) == 0 {
		t.Fatalf("prediction has no provenance/targets: %+v", prediction)
	}
	if prediction.Targets[spec.TargetWallMS].Point <= 0 {
		t.Fatalf("wall point = %v", prediction.Targets[spec.TargetWallMS].Point)
	}

	// Independent holdout must be accepted; reusing the training file must not.
	out.Reset()
	if code := run([]string{"evaluate", "-receipts", holdoutPath, "-model", artifactPath}, &out, &out); code != 0 {
		t.Fatalf("independent evaluate exited %d: %s", code, out.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("independent holdout")) {
		t.Fatalf("evaluation did not report independent holdout: %s", out.String())
	}
	out.Reset()
	if code := run([]string{"evaluate", "-receipts", trainPath, "-model", artifactPath}, &out, &out); code == 0 {
		t.Fatalf("re-evaluating the training receipts must be refused; output: %s", out.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("not independent")) {
		t.Fatalf("refusal did not name independence: %s", out.String())
	}
	out.Reset()
	if code := run([]string{"evaluate", "-receipts", trainPath, "-model", artifactPath, "-in-sample"}, &out, &out); code != 0 {
		t.Fatalf("explicit in-sample diagnostic exited %d: %s", code, out.String())
	}
	if !bytes.Contains(out.Bytes(), []byte("in-sample")) || !bytes.Contains(out.Bytes(), []byte("NOT COMPARABLE")) {
		t.Fatalf("in-sample diagnostic label missing: %s", out.String())
	}

	// Actual concern output has no run identity: verified attachment must be
	// refused, and related material must not create receipt identity.
	concernPath := filepath.Join("testdata", "concern", "read.json")
	out.Reset()
	if code := run([]string{"join-concern", "-receipts", holdoutPath, "-concern", concernPath, "-out", filepath.Join(dir, "joined.jsonl")}, &out, &out); code == 0 {
		t.Fatal("actual concern output without run identity was attached")
	}
	if !bytes.Contains(out.Bytes(), []byte("run_id")) && !bytes.Contains(out.Bytes(), []byte("identity")) {
		t.Fatalf("refusal did not name missing identity: %s", out.String())
	}
	relatedPath := filepath.Join(dir, "related.json")
	out.Reset()
	if code := run([]string{"join-concern", "-concern", concernPath, "-related-only", "-out", relatedPath}, &out, &out); code != 0 {
		t.Fatalf("related-only exited %d: %s", code, out.String())
	}
	var related struct {
		Verified bool                 `json:"verified"`
		Records  []spec.ConcernRecord `json:"records"`
	}
	relatedRaw, err := os.ReadFile(relatedPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(relatedRaw, &related); err != nil {
		t.Fatal(err)
	}
	if related.Verified {
		t.Fatal("related-only material claimed verification")
	}
	if len(related.Records) == 0 {
		t.Fatal("related material lost concern records")
	}

	// Verified attachment needs a same-run identity and exactly one matching
	// receipt. Operation name alone is not identity.
	join := &spec.JoinContext{OperationName: "read/order_entry.recent_orders", RunID: "w-verified-2000-r0", RequestID: "req-verified", Attempt: 1}
	singlePath, _ := writeReceiptSet(t, dir, "verified", 2000, 1, join)
	// Keep exactly one receipt: repetitions are separate run identities and a
	// single concern attempt must not be copied to all of them.
	allRaw, err := os.ReadFile(singlePath)
	if err != nil {
		t.Fatal(err)
	}
	firstLine := allRaw[:bytes.IndexByte(allRaw, '\n')]
	if err := os.WriteFile(singlePath, append(firstLine, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	identityPath := filepath.Join(dir, "identity.json")
	if err := spec.SaveJSON(identityPath, join); err != nil {
		t.Fatal(err)
	}
	joinedPath := filepath.Join(dir, "verified-joined.jsonl")
	out.Reset()
	if code := run([]string{"join-concern", "-receipts", singlePath, "-concern", concernPath, "-identity", identityPath, "-out", joinedPath}, &out, &out); code != 0 {
		t.Fatalf("verified join exited %d: %s", code, out.String())
	}
	joinedRaw, err := os.ReadFile(joinedPath)
	if err != nil {
		t.Fatal(err)
	}
	var joined spec.Receipt
	if err := json.Unmarshal(joinedRaw[:bytes.IndexByte(joinedRaw, '\n')], &joined); err != nil {
		t.Fatal(err)
	}
	if joined.Concern == nil || joined.Join == nil || joined.Join.RunID != "w-verified-2000-r0" {
		t.Fatalf("verified concern/join missing: %+v", joined.Join)
	}
	if _, err := joined.Concern.AsMeasuredOutcome(); err == nil {
		t.Fatal("concern became a measured outcome")
	}
}

func TestCLIJoinConcernRefusesAmbiguousIdentity(t *testing.T) {
	dir := t.TempDir()
	join := &spec.JoinContext{OperationName: "read/order_entry.recent_orders", RunID: "w-dup-3000-r0", RequestID: "req-dup", Attempt: 1}
	receiptsPath, _ := writeReceiptSet(t, dir, "dup", 3000, 2, join)
	identityPath := filepath.Join(dir, "identity.json")
	if err := spec.SaveJSON(identityPath, join); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := run([]string{"join-concern", "-receipts", receiptsPath, "-concern", filepath.Join("testdata", "concern", "read.json"), "-identity", identityPath, "-out", filepath.Join(dir, "out.jsonl")}, &out, &out); code == 0 {
		t.Fatal("one identity was attached to multiple receipts")
	}
}

// mutateReceiptOutcome edits one raw receipt document's outcome using
// json.RawMessage so the workload seed keeps its exact integer value.
func mutateReceiptOutcome(t *testing.T, raw []byte, field string, null bool) []byte {
	t.Helper()
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("decode receipt: %v", err)
	}
	var outcome map[string]json.RawMessage
	if err := json.Unmarshal(doc["outcome"], &outcome); err != nil {
		t.Fatalf("decode outcome: %v", err)
	}
	if null {
		outcome[field] = json.RawMessage("null")
	} else {
		delete(outcome, field)
	}
	outcomeRaw, err := json.Marshal(outcome)
	if err != nil {
		t.Fatalf("encode outcome: %v", err)
	}
	doc["outcome"] = outcomeRaw
	raw, err = json.Marshal(doc)
	if err != nil {
		t.Fatalf("encode receipt: %v", err)
	}
	return raw
}

// R2-B1 (#8340): the JSONL entry point must go through the same declared-field
// presence check as LoadJSON. Absent and null fields are refused, not read as a
// measured zero, before calibration starts.
func TestR2B1CLIRejectsAbsentAndNullDeclaredFields(t *testing.T) {
	dir := t.TempDir()
	path, _ := writeReceiptSet(t, dir, "r2b1", 0, 1, nil)
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(original), "\n"), "\n")
	if len(lines) < 2 {
		t.Fatalf("fixture has %d receipt lines, want at least 2", len(lines))
	}
	for _, testCase := range []struct {
		name string
		null bool
	}{
		{name: "absent", null: false},
		{name: "null", null: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			broken := filepath.Join(dir, "broken-"+testCase.name+".jsonl")
			mutated := mutateReceiptOutcome(t, []byte(lines[0]), "cpu_ms", testCase.null)
			contents := string(mutated) + "\n" + strings.Join(lines[1:], "\n") + "\n"
			if err := os.WriteFile(broken, []byte(contents), 0o644); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			code := run([]string{"calibrate", "-receipts", broken, "-out", filepath.Join(dir, "artifact.json")}, &out, &out)
			if code == 0 {
				t.Fatalf("calibrate accepted declared cpu_ms with %s JSON field: %s", testCase.name, out.String())
			}
			if !bytes.Contains(out.Bytes(), []byte("cpu_ms")) {
				t.Fatalf("refusal did not name cpu_ms: %s", out.String())
			}
		})
	}
}

// forecastPrediction mirrors only the JSON fields the CLI must expose.
type forecastPrediction struct {
	ProfileID  string `json:"profile_id"`
	ModelID    string `json:"model_id"`
	Confidence string `json:"confidence"`
	OOD        bool   `json:"extrapolated"`
	Targets    map[string]struct {
		Point  float64 `json:"point"`
		Low80  float64 `json:"low80"`
		High80 float64 `json:"high80"`
	} `json:"targets"`
}
