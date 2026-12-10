package forecast

import (
	"encoding/json"
	"math"
	"math/rand"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

func testWorkload(id string, rows int, strategy string, parallelism int) *spec.Workload {
	w := &spec.Workload{
		Version: spec.SchemaVersion,
		ID:      id,
		Data: spec.DataSpec{
			Rows: rows, RowWidthBytes: 32, Seed: 7,
			Distributions: spec.DefaultDistributions(spec.DistUniform),
		},
		Pipeline: spec.PipelineSpec{
			Filter:    spec.FilterSpec{Column: "quantity", Threshold: 6, Selectivity: 0.4},
			Aggregate: spec.AggregateSpec{Strategy: strategy, GroupBy: "category", GroupCount: 500, BatchSize: 4096},
			Write:     spec.WriteSpec{Format: "csv", FlushEvery: 500, OutputRows: 500},
		},
		Resources: spec.Resources{CPUCount: 12, MemLimitMB: 256, Parallelism: parallelism},
	}
	return w
}

func TestPriorHandComputed(t *testing.T) {
	w := testWorkload("w", 100000, spec.StrategyHash, 1)
	p := EstimatePrior(w)
	// Hand calculation from DefaultConstants:
	// scan = 100000*32/120e6 + 100000*0.90e-6 = 0.1166667
	// filter = 0.003, agg = 0.0049, write = 0.001575
	// work = 0.1261417; wall = 0.02 + work/1^0.8 = 146.1417ms
	if math.Abs(p.ScanSec-0.1166666667) > 1e-9 {
		t.Fatalf("scan = %v", p.ScanSec)
	}
	if math.Abs(p.WallMS-146.1416667) > 1e-6 {
		t.Fatalf("wall = %v, want 146.14167", p.WallMS)
	}
	if math.Abs(p.CPUMS-126.1416667) > 1e-6 {
		t.Fatalf("cpu = %v, want 126.14167", p.CPUMS)
	}
	if math.Abs(p.PeakRSSMB-12.276608) > 1e-9 {
		t.Fatalf("rss = %v, want 12.276608", p.PeakRSSMB)
	}
}

func TestRidgeRecoversKnownCoefficients(t *testing.T) {
	p := len(FeatureNames)
	n := 120
	rng := rand.New(rand.NewSource(42))
	zs := make([][]float64, n)
	ys := make([]float64, n)
	trueBeta := make([]float64, p)
	for j := range trueBeta {
		trueBeta[j] = float64(j+1) / 10.0
	}
	for i := 0; i < n; i++ {
		z := make([]float64, p)
		for j := 0; j < p; j++ {
			z[j] = rng.NormFloat64() + 0.1*float64(j)
		}
		zs[i] = z
		y := 2.5
		for j := range z {
			y += trueBeta[j] * z[j]
		}
		ys[i] = y
	}
	for j := 0; j < p; j++ {
		var sum float64
		for i := 0; i < n; i++ {
			sum += zs[i][j]
		}
		meanJ := sum / float64(n)
		for i := 0; i < n; i++ {
			zs[i][j] -= meanJ
		}
	}
	yMean := 0.0
	for _, y := range ys {
		yMean += y
	}
	yMean /= float64(n)
	beta, err := ridgeSolve(zs, ys, yMean, 1e-9)
	if err != nil {
		t.Fatal(err)
	}
	for j := range beta {
		if math.Abs(beta[j]-trueBeta[j]) > 1e-5 {
			t.Fatalf("beta[%d] = %v, want %v", j, beta[j], trueBeta[j])
		}
	}
}

func TestConformalQuantileFiniteSample(t *testing.T) {
	values := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	if got := conformalQuantile(values, 0.90); got != 10 {
		t.Fatalf("q90 = %v, want 10 (finite-sample rank)", got)
	}
	if got := conformalQuantile(values, 0.025); got != 1 {
		t.Fatalf("q025 = %v, want 1", got)
	}
}

func syntheticObservation(w *spec.Workload) TrainObservation {
	p := EstimatePrior(w)
	factor := 2.0 * math.Pow(float64(w.Data.Rows)/100000, 0.10)
	return TrainObservation{
		ProfileID: w.ID, Profile: w, Reps: 3,
		WorkloadFingerprint:    spec.WorkloadFingerprint(w),
		EnvironmentFingerprint: "env-synthetic-test",
		RunIDs:                 []string{"run-" + w.ID},
		Medians: map[string]float64{
			spec.TargetWallMS:  p.WallMS * factor,
			spec.TargetCPUMS:   p.CPUMS * factor,
			spec.TargetPeakRSS: p.PeakRSSMB,
			spec.TargetReadMB:  p.ReadMB,
			spec.TargetWriteMB: p.WriteMB,
			spec.TargetTempMB:  p.TempMB,
		},
	}
}

func TestCalibrateAndPredict(t *testing.T) {
	var obs []TrainObservation
	for i := 0; i < 24; i++ {
		w := testWorkload("w", 100000+i*5000, spec.StrategyHash, 1+i%4)
		obs = append(obs, syntheticObservation(w))
	}
	a, err := Calibrate(obs, FitConfig{Lambda: 1.0, OffsetPrior: true, Method: MethodHybrid})
	if err != nil {
		t.Fatal(err)
	}
	ev, err := Evaluate(a, obs)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Targets[spec.TargetWallMS].MedAPE > 0.05 {
		t.Fatalf("hybrid in-sample wall MedAPE = %.1f%%", ev.Targets[spec.TargetWallMS].MedAPE*100)
	}
	pred, err := a.Predict(obs[0].Profile)
	if err != nil {
		t.Fatal(err)
	}
	if pred.Targets[spec.TargetWallMS].Point <= 0 {
		t.Fatalf("prediction point = %v", pred.Targets[spec.TargetWallMS].Point)
	}
	if pred.Targets[spec.TargetWallMS].Low80 > pred.Targets[spec.TargetWallMS].Point {
		t.Fatalf("interval inverted: %+v", pred.Targets[spec.TargetWallMS])
	}
}

func TestAggregateReceiptsRejectsPredictionOnly(t *testing.T) {
	w := testWorkload("w", 1000, spec.StrategyHash, 1)
	receipt := spec.Receipt{
		Version: spec.SchemaVersion, RunID: "r", ProfileID: w.ID, Profile: *w,
		Outcome: spec.Outcome{WallMS: 10, CPUMS: 5, PeakRSSMB: 12, RowsIn: 1000},
	}
	if _, err := AggregateReceipts([]spec.Receipt{receipt}); err == nil {
		t.Fatal("prediction-only receipt was accepted as observed")
	}
	receipt = validReceipt(w, "r", 0, spec.AllTargets)
	if _, err := AggregateReceipts([]spec.Receipt{receipt}); err != nil {
		t.Fatalf("observed receipt rejected: %v", err)
	}
}

func TestActualConcernOutputCannotBecomeMeasurement(t *testing.T) {
	out, err := spec.LoadConcernToolOutput("../testdata/concern/read.json")
	if err != nil {
		t.Fatal(err)
	}
	binding, err := out.Binding()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := binding.AsMeasuredOutcome(); err == nil {
		t.Fatal("actual concern output became a measured outcome")
	}
	if binding.Join.OperationName == "" {
		t.Fatal("join operation missing")
	}
}

func validReceipt(w *spec.Workload, runID string, rep int, measured []string) spec.Receipt {
	method := "synthetic-test"
	units := map[string]string{
		"wall_ms": "ms", "cpu_ms": "ms", "peak_rss_mb": "MB",
		"logical_read_mb": "MB", "logical_write_mb": "MB", "logical_temp_mb": "MB",
	}
	boundaries := map[string]string{
		"wall_ms": "process wall", "cpu_ms": "process cpu", "peak_rss_mb": "process rss",
		"logical_read_mb": "logical read", "logical_write_mb": "logical write", "logical_temp_mb": "logical temp",
	}
	meta := map[string]spec.TargetMeasurement{}
	values := map[string]float64{"wall_ms": 10, "cpu_ms": 5, "peak_rss_mb": 12, "logical_read_mb": 1, "logical_write_mb": 0.2, "logical_temp_mb": 0}
	for _, target := range measured {
		meta[target] = spec.TargetMeasurement{Unit: units[target], Method: method, Boundary: boundaries[target]}
	}
	chosen := map[string]float64{}
	for _, target := range measured {
		chosen[target] = values[target]
	}
	r := spec.Receipt{
		Version: spec.SchemaVersion, RunID: runID, ProfileID: w.ID, Profile: *w, Rep: rep,
		MachineID: "machine-test",
		Outcome: spec.Outcome{
			WallMS: chosen["wall_ms"], CPUMS: chosen["cpu_ms"], PeakRSSMB: chosen["peak_rss_mb"],
			ReadMB: chosen["logical_read_mb"], WriteMB: chosen["logical_write_mb"], TempMB: chosen["logical_temp_mb"],
			MeasuredTargets: measured,
			RowsIn:          w.Data.Rows, RowsOut: w.OutputRows(), Groups: w.OutputRows(), Checksum: "observed",
			Measurement: spec.MeasurementMetadata{Method: method, OS: "test", Arch: "test", CPUCount: 8,
				MeasuredAt: "2026-12-10T00:00:00Z", Targets: meta},
		},
	}
	return r
}

func TestB1MissingIsNotZero(t *testing.T) {
	workloads := workloadSet(t, 12)
	var receipts []spec.Receipt
	for _, w := range workloads {
		receipts = append(receipts, validReceipt(w, "run-wall-"+w.ID, 0, []string{spec.TargetWallMS}))
	}
	obs, err := AggregateReceipts(receipts)
	if err != nil {
		t.Fatal(err)
	}
	for _, ob := range obs {
		if _, ok := ob.Medians[spec.TargetCPUMS]; ok {
			t.Fatalf("missing cpu became a median for %s", ob.ProfileID)
		}
		if ob.Measured[spec.TargetCPUMS] {
			t.Fatalf("missing cpu marked measured for %s", ob.ProfileID)
		}
		if !ob.Measured[spec.TargetWallMS] {
			t.Fatalf("wall not marked measured for %s", ob.ProfileID)
		}
	}
	a, err := Calibrate(obs, FitConfig{Lambda: 1, OffsetPrior: true, Method: MethodHybrid})
	if err != nil {
		t.Fatalf("wall-only calibration: %v", err)
	}
	if a.Targets[spec.TargetWallMS].TrainN == 0 {
		t.Fatal("wall model has no training rows")
	}
	pred, err := a.Predict(workloads[0])
	if err != nil {
		t.Fatal(err)
	}
	if pred.Targets[spec.TargetCPUMS].Point <= 0 {
		t.Fatalf("cpu prior fallback missing: %+v", pred.Targets[spec.TargetCPUMS])
	}
	// A measured logical zero must remain a measured zero, not disappear.
	r := validReceipt(workloads[0], "run-zero", 1, []string{spec.TargetWallMS, spec.TargetTempMB})
	r.Outcome.WallMS = 10
	obsZero, err := AggregateReceipts([]spec.Receipt{r})
	if err != nil {
		t.Fatal(err)
	}
	if !obsZero[0].Measured[spec.TargetTempMB] {
		t.Fatal("measured temp=0 was dropped as missing")
	}
	if v, ok := obsZero[0].Medians[spec.TargetTempMB]; !ok || v != 0 {
		t.Fatalf("measured temp zero = %v/%v", v, ok)
	}
	// Negative measured values and unlisted non-zero values are rejected.
	bad := validReceipt(workloads[0], "run-bad", 0, []string{spec.TargetWallMS, spec.TargetCPUMS})
	bad.Outcome.CPUMS = -1
	if _, err := AggregateReceipts([]spec.Receipt{bad}); err == nil {
		t.Fatal("negative measured CPU accepted")
	}
	unlisted := validReceipt(workloads[0], "run-unlisted", 0, []string{spec.TargetWallMS})
	unlisted.Outcome.CPUMS = 99
	if _, err := AggregateReceipts([]spec.Receipt{unlisted}); err == nil {
		t.Fatal("unmeasured non-zero CPU accepted")
	}
}

func TestB2HoldoutIndependence(t *testing.T) {
	workloads := workloadSet(t, 54)
	var obs []TrainObservation
	for _, w := range workloads {
		obs = append(obs, syntheticObservation(w))
	}
	a, err := Calibrate(obs, FitConfig{Lambda: 1, OffsetPrior: true, Method: MethodHybrid})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := EvaluateHoldout(a, obs, EvaluateOptions{}); err == nil {
		t.Fatal("same training observations were accepted as independent holdout")
	}
	if _, err := EvaluateHoldout(a, obs, EvaluateOptions{InSample: true}); err != nil {
		t.Fatalf("explicit in-sample diagnostic rejected: %v", err)
	}
	// Renamed profile id but identical declared workload is still overlap.
	renamed := obs[:3]
	for i := range renamed {
		renamed[i].ProfileID = "same-workload-renamed-" + renamed[i].ProfileID
	}
	if _, err := EvaluateHoldout(a, renamed, EvaluateOptions{}); err == nil {
		t.Fatal("same workload fingerprint under another id was accepted as independent")
	}
	// A disjoint workload and run passes but is labelled comparable only when
	// the measurement environment matches.
	disjoint := []TrainObservation{syntheticObservation(testWorkload("disjoint", 123456, spec.StrategyHash, 1))}
	disjoint[0].RunIDs = []string{"run-disjoint"}
	disjoint[0].EnvironmentFingerprint = a.EnvironmentFingerprint
	if _, err := EvaluateHoldout(a, disjoint, EvaluateOptions{}); err != nil {
		t.Fatalf("disjoint holdout rejected: %v", err)
	}
	disjoint[0].EnvironmentFingerprint = "different-environment"
	if _, err := EvaluateHoldout(a, disjoint, EvaluateOptions{}); err == nil {
		t.Fatal("different measurement environment was silently treated as comparable")
	}
	if _, err := EvaluateHoldout(a, disjoint, EvaluateOptions{AllowEnvironmentMismatch: true}); err != nil {
		t.Fatalf("explicit non-comparable environment rejected: %v", err)
	}
}

func TestB4WorkloadAndEnvironmentIdentity(t *testing.T) {
	workloads := workloadSet(t, 12)
	r1 := validReceipt(workloads[0], "run-a", 0, spec.AllTargets)
	r2 := validReceipt(workloads[0], "run-b", 1, spec.AllTargets)
	if _, err := AggregateReceipts([]spec.Receipt{r1, r2}); err != nil {
		t.Fatal(err)
	}
	// Duplicate run identity is rejected.
	r3 := validReceipt(workloads[1], "run-a", 0, spec.AllTargets)
	if _, err := AggregateReceipts([]spec.Receipt{r1, r3}); err == nil {
		t.Fatal("duplicate run_id accepted")
	}
	// Same profile id with a declaration change that is not a feature must be
	// detected by the workload fingerprint.
	r4 := r2
	r4.RunID = "run-c"
	r4.Profile.Pipeline.Aggregate.BatchSize = 8192
	if _, err := AggregateReceipts([]spec.Receipt{r1, r4}); err == nil {
		t.Fatal("declared workload change hidden by profile id was accepted")
	}
	// Different machine/environment is rejected within one calibration set.
	r5 := r2
	r5.RunID = "run-env"
	r5.MachineID = "machine-other"
	if _, err := AggregateReceipts([]spec.Receipt{r1, r5}); err == nil {
		t.Fatal("mixed measurement environments accepted for one calibration")
	}
}

func workloadSet(t *testing.T, count int) []*spec.Workload {
	t.Helper()
	out := make([]*spec.Workload, 0, count)
	for i := 0; i < count; i++ {
		out = append(out, testWorkload("w-"+strconv.Itoa(i), 8000+i*700, spec.StrategyHash, 1+i%4))
	}
	return out
}

func TestPMB1PerTargetProvenance(t *testing.T) {
	workloads := workloadSet(t, 54)
	var obs []TrainObservation
	for _, w := range workloads {
		obs = append(obs, syntheticObservation(w))
	}
	a, _, err := CalibratePerTarget(obs, 1.0)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.TrainProfileIDs) == 0 || len(a.TrainWorkloadFingerprints) == 0 || len(a.TrainRunIDs) == 0 {
		t.Fatal("per-target artifact lacks calibration provenance")
	}
	if a.EnvironmentFingerprint == "" {
		t.Fatal("per-target artifact lacks environment fingerprint")
	}
	// Same training observations must be refused as a holdout.
	if _, err := EvaluateHoldout(a, obs, EvaluateOptions{}); err == nil {
		t.Fatal("per-target artifact accepted the training set as an independent holdout")
	}
	// Stripping provenance must also be refused (not silently independent).
	stripped := *a
	stripped.TrainProfileIDs = nil
	stripped.TrainWorkloadFingerprints = nil
	stripped.TrainRunIDs = nil
	disjoint := []TrainObservation{syntheticObservation(testWorkload("disjoint-pmb1", 987654, spec.StrategyHash, 1))}
	disjoint[0].RunIDs = []string{"run-disjoint-pmb1"}
	disjoint[0].EnvironmentFingerprint = a.EnvironmentFingerprint
	if _, err := EvaluateHoldout(&stripped, disjoint, EvaluateOptions{}); err == nil {
		t.Fatal("artifact without provenance was treated as an independent holdout")
	}
}

func TestPMB2DeclaredFieldsMustExist(t *testing.T) {
	dir := t.TempDir()
	workloads := workloadSet(t, 12)
	var receipts []spec.Receipt
	for _, w := range workloads {
		receipts = append(receipts, validReceipt(w, "run-"+w.ID, 0, spec.AllTargets))
	}
	// Declared but absent numeric field is refused by the JSON loader.
	declared := receipts[0]
	declared.Outcome.MeasuredTargets = []string{spec.TargetWallMS, spec.TargetCPUMS}
	path := filepath.Join(dir, "missing-field.json")
	raw, _ := json.Marshal(declared)
	// Strip cpu_ms from the JSON while keeping the declaration.
	var doc map[string]any
	json.Unmarshal(raw, &doc)
	outcome := doc["outcome"].(map[string]any)
	delete(outcome, "cpu_ms")
	raw, _ = json.MarshalIndent(doc, "", " ")
	os.WriteFile(path, raw, 0o644)
	var loaded spec.Receipt
	if err := spec.LoadJSON(path, &loaded); err == nil {
		t.Fatal("declared cpu_ms with absent JSON field was accepted")
	}
	// Explicit zero stays accepted when declared and present.
	zero := receipts[1]
	zero.Outcome.MeasuredTargets = []string{spec.TargetWallMS, spec.TargetTempMB}
	zeroPath := filepath.Join(dir, "explicit-zero.json")
	raw, _ = json.Marshal(zero)
	os.WriteFile(zeroPath, raw, 0o644)
	var loadedZero spec.Receipt
	if err := spec.LoadJSON(zeroPath, &loadedZero); err != nil {
		t.Fatalf("explicit measured zero rejected: %v", err)
	}
	// RunID/Join.RunID mismatch is refused.
	mismatch := receipts[2]
	mismatch.Join = &spec.JoinContext{OperationName: "op", RunID: "other-run", RequestID: "req", Attempt: 1}
	if err := mismatch.Validate(); err == nil {
		t.Fatal("receipt with join run_id differing from run_id accepted")
	}
	// Embedded concern with a different run identity is refused.
	embedded := receipts[3]
	embedded.Join = &spec.JoinContext{OperationName: "op", RunID: embedded.RunID, RequestID: "req", Attempt: 1}
	embedded.Concern = &spec.ConcernBinding{Join: spec.JoinContext{OperationName: "op", RunID: "another-run", RequestID: "req", Attempt: 1}}
	if err := embedded.Validate(); err == nil {
		t.Fatal("receipt embedding a concern from another run accepted")
	}
}

func TestPMB4FingerprintAndBoundary(t *testing.T) {
	workloads := workloadSet(t, 12)
	r1 := validReceipt(workloads[0], "run-a", 0, spec.AllTargets)
	// Same workload under a different profile id: refused, not a new group.
	r2 := validReceipt(workloads[0], "run-b", 1, spec.AllTargets)
	r2.ProfileID = "renamed-same-workload"
	r2.Profile.ID = "renamed-same-workload"
	if _, err := AggregateReceipts([]spec.Receipt{r1, r2}); err == nil {
		t.Fatal("same workload fingerprint under two profile ids was accepted as separate groups")
	}
	// Different per-target boundary changes the environment fingerprint.
	b1 := validReceipt(workloads[1], "run-bnd-1", 0, spec.AllTargets)
	b2 := validReceipt(workloads[1], "run-bnd-2", 1, spec.AllTargets)
	b2.Outcome.Measurement.Targets[spec.TargetWallMS] = spec.TargetMeasurement{
		Unit: "ms", Method: "synthetic-test", Boundary: "startup-inclusive wall clock"}
	env1 := spec.EnvironmentFingerprint(&b1)
	env2 := spec.EnvironmentFingerprint(&b2)
	if env1 == env2 {
		t.Fatal("per-target boundary change did not change the environment fingerprint")
	}
	if _, err := AggregateReceipts([]spec.Receipt{b1, b2}); err == nil {
		t.Fatal("mixed per-target measurement boundaries accepted for one calibration")
	}
}

func TestPMB5PartialPrimaryCannotDecide(t *testing.T) {
	workloads := workloadSet(t, 54)
	var obs []TrainObservation
	for _, w := range workloads {
		obs = append(obs, syntheticObservation(w))
	}
	full, err := Calibrate(obs, FitConfig{Lambda: 1, OffsetPrior: true, Method: MethodHybrid})
	if err != nil {
		t.Fatal(err)
	}
	// Build evaluations where RSS is missing from the test set: the primary
	// metric becomes unqualified and family selection must refuse. Copies, so
	// the calibration observations stay complete.
	wallOnly := make([]TrainObservation, 0, 20)
	for _, ob := range obs[:20] {
		ob.Measured = map[string]bool{spec.TargetWallMS: true}
		ob.Medians = map[string]float64{spec.TargetWallMS: ob.Medians[spec.TargetWallMS]}
		wallOnly = append(wallOnly, ob)
	}
	a := full
	a.TrainProfileIDs = []string{"train-a"}
	a.TrainWorkloadFingerprints = []string{"fp-train-a"}
	a.TrainRunIDs = []string{"run-train-a"}
	ev, err := EvaluateHoldout(a, wallOnly, EvaluateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if ev.PrimaryQualified {
		t.Fatal("wall-only evaluation qualified the primary metric")
	}
	results := []FamilyResult{
		{Family: "M0", Evaluation: ev},
		{Family: "M1", Evaluation: ev},
	}
	decision := DecideSelection(results, PreregCriteria{PrimaryTargets: []string{spec.TargetWallMS, spec.TargetPeakRSS}})
	if decision.SelectedFamily != "none" || decision.FinalPass {
		t.Fatalf("partial evaluation decided a family: %+v", decision)
	}
}
