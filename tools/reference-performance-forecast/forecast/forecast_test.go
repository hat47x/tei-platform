package forecast

import (
	"math"
	"math/rand"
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
	receipt.Outcome.Checksum = "x"
	receipt.Outcome.Measurement = spec.MeasurementMetadata{Method: "test", OS: "test", Arch: "test", CPUCount: 4}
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
