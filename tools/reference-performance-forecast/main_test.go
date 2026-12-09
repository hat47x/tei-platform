package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

func writeReceipts(t *testing.T, dir string, count int) (string, *spec.Workload) {
	t.Helper()
	path := filepath.Join(dir, "receipts.jsonl")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	var first *spec.Workload
	for i := 0; i < count; i++ {
		w := spec.Workload{
			Version: spec.SchemaVersion, ID: "w-" + strconv.Itoa(i),
			Data: spec.DataSpec{Rows: 5000 + i*700, RowWidthBytes: 32, Seed: int64(i + 1),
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
			receipt := spec.Receipt{
				Version: spec.SchemaVersion, RunID: w.ID + "-r" + string(rune('0'+rep)), ProfileID: w.ID, Profile: w,
				Rep: rep,
				Outcome: spec.Outcome{
					WallMS: 100 + float64(i)*5 + float64(rep)*10, CPUMS: 50, PeakRSSMB: 12,
					RowsIn: w.Data.Rows, RowsOut: w.OutputRows(), Groups: w.OutputRows(),
					Checksum:    "observed-" + w.ID,
					Measurement: spec.MeasurementMetadata{Method: "test", OS: runtime.GOOS, Arch: runtime.GOARCH, CPUCount: 8},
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
	f.Close()
	return path, first
}

func TestCLICalibratePredictEvaluateJoin(t *testing.T) {
	dir := t.TempDir()
	receiptsPath, workload := writeReceipts(t, dir, 40)
	artifactPath := filepath.Join(dir, "artifact.json")
	var out bytes.Buffer
	if code := run([]string{"calibrate", "-receipts", receiptsPath, "-out", artifactPath, "-method", "hybrid"}, &out, &out); code != 0 {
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
	out.Reset()
	if code := run([]string{"evaluate", "-receipts", receiptsPath, "-model", artifactPath}, &out, &out); code != 0 {
		t.Fatalf("evaluate exited %d: %s", code, out.String())
	}
	// Join an actual concern-tool output to the observed receipts. The
	// observation must remain unchanged and the concern must not become one.
	concernPath := filepath.Join("testdata", "concern", "refuse.json")
	joinedPath := filepath.Join(dir, "joined.jsonl")
	out.Reset()
	if code := run([]string{"join-concern", "-receipts", receiptsPath, "-concern", concernPath, "-out", joinedPath}, &out, &out); code != 0 {
		t.Fatalf("join-concern exited %d: %s", code, out.String())
	}
	joinedRaw, err := os.ReadFile(joinedPath)
	if err != nil {
		t.Fatal(err)
	}
	var joined spec.Receipt
	if err := json.Unmarshal(joinedRaw[:bytes.IndexByte(joinedRaw, '\n')], &joined); err != nil {
		t.Fatal(err)
	}
	if err := joined.Validate(); err != nil {
		t.Fatalf("joined receipt invalid: %v", err)
	}
	if joined.Concern == nil || joined.Join == nil {
		t.Fatalf("concern/join missing")
	}
	if _, err := joined.Concern.AsMeasuredOutcome(); err == nil {
		t.Fatal("concern became a measured outcome")
	}
}

// forecastPrediction mirrors only the JSON fields the CLI must expose; it is a
// local envelope so a misplaced "measured" field would not compile into it.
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
