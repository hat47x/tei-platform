package forecast

import (
	"fmt"
	"math"
	"sort"
	"time"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// LoadAnchor records a repeated measurement of one fixed calibration workload.
// Re-measuring the same workload on the same machine is the cheapest way to
// observe that the shared machine's effective load has changed since the model
// was calibrated.
type LoadAnchor struct {
	Version     string        `json:"version"`
	ProfileID   string        `json:"profile_id"`
	Profile     spec.Workload `json:"profile"`
	Rounds      int           `json:"rounds"`
	WallMinMS   float64       `json:"wall_min_ms"`
	CPUMedianMS float64       `json:"cpu_median_ms"`
	LoadIndex   float64       `json:"load_index"` // wall_min / cpu_median (higher = more waiting)
	MachineID   string        `json:"machine_id"`
	CapturedAt  string        `json:"captured_at"`
	Source      string        `json:"source"`
}

// LoadIndex computes the anchor's CPU-normalised wall time from receipts.
// CPU time is the load-stable reference: wall time grows when the machine is
// busy, CPU time for the same work does not.
func LoadIndex(receipts []spec.Receipt, target *spec.Workload) (LoadAnchor, bool) {
	if target == nil || len(receipts) == 0 {
		return LoadAnchor{}, false
	}
	byProfile := map[string][]spec.Receipt{}
	for _, r := range receipts {
		if r.ProfileID == "" {
			continue
		}
		byProfile[r.ProfileID] = append(byProfile[r.ProfileID], r)
	}
	bestID := ""
	var bestAnchor LoadAnchor
	for id, group := range byProfile {
		w := group[0].Profile
		w.ID = id
		if !sameDeclaredFeatures(&w, target) {
			continue
		}
		var walls, cpus []float64
		for _, r := range group {
			walls = append(walls, r.Outcome.WallMS)
			cpus = append(cpus, r.Outcome.CPUMS)
		}
		wallMin := minimum(walls)
		cpuMed := median(cpus)
		if wallMin <= 0 || cpuMed <= 0 {
			continue
		}
		a := LoadAnchor{
			Version: "perf-forecast/load-anchor/v1", ProfileID: id, Profile: w,
			Rounds: len(group), WallMinMS: wallMin, CPUMedianMS: cpuMed,
			LoadIndex: wallMin / cpuMed, MachineID: group[0].MachineID,
			CapturedAt: group[0].ReceivedAt, Source: "receipts",
		}
		if bestID == "" || a.Rounds > bestAnchor.Rounds {
			bestID = id
			bestAnchor = a
		}
	}
	if bestID == "" {
		return LoadAnchor{}, false
	}
	return bestAnchor, true
}

func sameDeclaredFeatures(a, b *spec.Workload) bool {
	fa, fb := Features(a), Features(b)
	if len(fa) != len(fb) {
		return false
	}
	for i := range fa {
		if math.Abs(fa[i]-fb[i]) > 1e-9 {
			return false
		}
	}
	return true
}

// WallLoadFactor returns the multiplier to apply to wall predictions so they
// reflect the current machine load relative to calibration time.
func WallLoadFactor(calibration, current LoadAnchor) (float64, error) {
	if calibration.LoadIndex <= 0 || current.LoadIndex <= 0 {
		return 0, fmt.Errorf("both anchors need a positive load index")
	}
	return current.LoadIndex / calibration.LoadIndex, nil
}

// LoadCorrection is the measured wall-load correction. ByConfig holds one
// factor per (strategy, parallelism) configuration; Global is the fallback for
// configurations absent from the map. It is estimated from measurements of the
// environment, not from the target outcomes.
type LoadCorrection struct {
	Global    float64            `json:"global"`
	ByConfig  map[string]float64 `json:"by_config,omitempty"`
	Rationale string             `json:"rationale,omitempty"`
}

// FactorFor returns the factor to apply to a workload's wall prediction.
func (c LoadCorrection) FactorFor(w *spec.Workload) float64 {
	if len(c.ByConfig) > 0 {
		if factor, ok := c.ByConfig[configKey(w)]; ok && factor > 0 {
			return factor
		}
	}
	if c.Global > 0 {
		return c.Global
	}
	return 1
}

// IsIdentity reports whether no correction is requested.
func (c LoadCorrection) IsIdentity() bool {
	if c.Global != 0 && c.Global != 1 {
		return false
	}
	for _, factor := range c.ByConfig {
		if factor != 1 {
			return false
		}
	}
	return true
}

// WithWallLoadCorrection returns a copy of the artifact whose wall-time
// predictions are scaled by the measured load ratio. Only wall time is
// corrected: CPU, RSS and logical I/O are not expected to grow with queueing
// wait on this reference pipeline.
func (a *Artifact) WithWallLoadCorrection(factor float64, provenance string) *Artifact {
	return a.WithWallLoadCorrectionSet(LoadCorrection{Global: factor}, provenance)
}

// WithWallLoadCorrectionSet applies a per-configuration load correction. Wall
// intervals are widened because the load factor itself is estimated.
func (a *Artifact) WithWallLoadCorrectionSet(correction LoadCorrection, provenance string) *Artifact {
	if a == nil {
		return nil
	}
	copied := *a
	copied.WallLoadCorrection = correction.Global
	if len(correction.ByConfig) > 0 {
		copied.WallLoadCorrections = map[string]float64{}
		for k, v := range correction.ByConfig {
			copied.WallLoadCorrections[k] = v
		}
	}
	copied.WallLoadCorrectionProvenance = provenance
	if !correction.IsIdentity() {
		copied.WallIntervalWidening = 1.5
	}
	if a.Targets != nil {
		copied.Targets = map[string]*TargetModel{}
		for k, v := range a.Targets {
			copied.Targets[k] = v
		}
	}
	return &copied
}

// NewLoadAnchorFromReceipts is a convenience for the anchor command.
func NewLoadAnchorFromReceipts(id string, receipts []spec.Receipt) LoadAnchor {
	if len(receipts) == 0 {
		return LoadAnchor{}
	}
	var walls, cpus []float64
	machine := ""
	for _, r := range receipts {
		walls = append(walls, r.Outcome.WallMS)
		cpus = append(cpus, r.Outcome.CPUMS)
		if machine == "" {
			machine = r.MachineID
		}
	}
	w := receipts[0].Profile
	wallMin := minimum(walls)
	cpuMed := median(cpus)
	return LoadAnchor{
		Version: "perf-forecast/load-anchor/v1", ProfileID: id, Profile: w, Rounds: len(receipts),
		WallMinMS: wallMin, CPUMedianMS: cpuMed, LoadIndex: wallMin / math.Max(cpuMed, 1e-9),
		MachineID: machine, CapturedAt: time.Now().UTC().Format(time.RFC3339), Source: "anchor-command",
	}
}

// ConfigLoadIndex returns, per (strategy, parallelism) configuration, the
// median CPU-normalised wall time observed in the receipts. CPU time is the
// load-stable reference; wall/CPU grows when the machine waits.
func ConfigLoadIndex(receipts []spec.Receipt) map[string]float64 {
	byProfile := map[string][]spec.Receipt{}
	for _, r := range receipts {
		byProfile[r.ProfileID] = append(byProfile[r.ProfileID], r)
	}
	groups := map[string][]float64{}
	for _, group := range byProfile {
		w := group[0].Profile
		key := configKey(&w)
		var walls, cpus []float64
		for _, r := range group {
			walls = append(walls, r.Outcome.WallMS)
			cpus = append(cpus, r.Outcome.CPUMS)
		}
		wallMin := minimum(walls)
		cpuMed := median(cpus)
		if wallMin > 0 && cpuMed > 0 {
			groups[key] = append(groups[key], wallMin/cpuMed)
		}
	}
	out := map[string]float64{}
	for k, v := range groups {
		out[k] = median(v)
	}
	return out
}

func configKey(w *spec.Workload) string {
	if w == nil {
		return "unknown"
	}
	return fmt.Sprintf("%s|p%d", w.Pipeline.Aggregate.Strategy, w.Resources.Parallelism)
}

// EstimateLoadFactor compares the CPU-normalised wall time of the current
// environment with the calibration environment for matching configurations.
// It returns the median multiplier and the per-configuration ratios. A single
// fixed anchor is not used as the only source because different configurations
// wait differently under load; the configuration-matched median is the more
// stable estimator.
func EstimateLoadFactor(calibrationReceipts, currentReceipts []spec.Receipt) (float64, map[string]float64, map[string]int, map[string]int, error) {
	cal := ConfigLoadIndex(calibrationReceipts)
	cur := ConfigLoadIndex(currentReceipts)
	calCounts := ConfigCounts(calibrationReceipts)
	curCounts := ConfigCounts(currentReceipts)
	ratios := map[string]float64{}
	var values []float64
	for key, cv := range cal {
		uv, ok := cur[key]
		if !ok || cv <= 0 || uv <= 0 {
			continue
		}
		ratios[key] = uv / cv
		values = append(values, ratios[key])
	}
	if len(values) == 0 {
		return 0, nil, calCounts, curCounts, fmt.Errorf("no matching configuration between calibration and current receipts")
	}
	return median(values), ratios, calCounts, curCounts, nil
}

// ConfigCounts returns the number of measured profiles per configuration.
func ConfigCounts(receipts []spec.Receipt) map[string]int {
	byProfile := map[string][]spec.Receipt{}
	for _, r := range receipts {
		byProfile[r.ProfileID] = append(byProfile[r.ProfileID], r)
	}
	out := map[string]int{}
	for _, group := range byProfile {
		w := group[0].Profile
		w.ID = group[0].ProfileID
		out[configKey(&w)]++
	}
	return out
}

// IntervalWideningFromBatch estimates how much wider the wall interval must be
// than the training residual width to cover a previously measured independent
// batch (after that batch's own load correction). It uses only already-measured
// batches; the final holdout is not consulted.
func IntervalWideningFromBatch(a *Artifact, obs []TrainObservation, target string) (float64, error) {
	tm := a.Targets[target]
	if tm == nil {
		return 1, fmt.Errorf("no target model for %s", target)
	}
	trainWidth := tm.ResidualQuantiles["q90"] - tm.ResidualQuantiles["q10"]
	if trainWidth <= 0 {
		return 1, nil
	}
	tr := TransformFor(target)
	var residuals []float64
	for _, ob := range obs {
		actual, ok := ob.Medians[target]
		if !ok {
			continue
		}
		pred, err := a.Predict(ob.Profile)
		if err != nil {
			return 1, err
		}
		point := pred.Targets[target].Point
		residuals = append(residuals, math.Log10(math.Max(0, actual)+tr.Epsilon)-math.Log10(math.Max(0, point)+tr.Epsilon))
	}
	if len(residuals) < 5 {
		return 1, nil
	}
	width := conformalQuantile(residuals, 0.90) - conformalQuantile(residuals, 0.10)
	ratio := width / trainWidth
	if math.IsNaN(ratio) || math.IsInf(ratio, 0) || ratio < 1 {
		ratio = 1
	}
	if ratio > 3 {
		ratio = 3
	}
	return ratio, nil
}

// RunWallRatioQuantilesFromReceipts computes conformal quantiles of
// log10(rep wall / profile minimum wall) from measured repetitions. The
// profile minimum is the non-contended estimate the main model predicts; the
// ratio distribution describes how a single repetition may wait on a shared
// machine. The final holdout must not be included.
func RunWallRatioQuantilesFromReceipts(receipts []spec.Receipt) (map[string]float64, int, string, error) {
	byProfile := map[string][]spec.Receipt{}
	for _, r := range receipts {
		byProfile[r.ProfileID] = append(byProfile[r.ProfileID], r)
	}
	var ratios []float64
	var sources []string
	for pid, group := range byProfile {
		if len(group) < 2 {
			continue
		}
		minWall := math.Inf(1)
		for _, r := range group {
			if r.Outcome.WallMS > 0 && r.Outcome.WallMS < minWall {
				minWall = r.Outcome.WallMS
			}
		}
		if math.IsInf(minWall, 1) || minWall <= 0 {
			continue
		}
		for _, r := range group {
			if r.Outcome.WallMS <= 0 {
				continue
			}
			ratios = append(ratios, math.Log10(r.Outcome.WallMS/minWall))
		}
		if len(group) > 0 {
			sources = append(sources, pid)
		}
	}
	if len(ratios) < 12 {
		return nil, len(ratios), "", fmt.Errorf("need at least 12 repetition ratios, got %d", len(ratios))
	}
	sorted := append([]float64(nil), ratios...)
	sort.Float64s(sorted)
	return map[string]float64{
		"q025": conformalQuantile(sorted, 0.025),
		"q10":  conformalQuantile(sorted, 0.10),
		"q50":  conformalQuantile(sorted, 0.50),
		"q90":  conformalQuantile(sorted, 0.90),
		"q975": conformalQuantile(sorted, 0.975),
	}, len(sources), fmt.Sprintf("repetition wall/profile-min from %d measured profiles", len(sources)), nil
}

// WithRunWallRatios returns a copy of the artifact carrying single-run
// calibration. The final holdout is not used to compute these quantiles.
func (a *Artifact) WithRunWallRatios(quantiles map[string]float64, profiles int, source string) *Artifact {
	if a == nil {
		return nil
	}
	copied := *a
	copied.RunWallRatioQuantiles = map[string]float64{}
	for k, v := range quantiles {
		copied.RunWallRatioQuantiles[k] = v
	}
	copied.RunWallRatioSamples = profiles
	copied.RunWallRatioSource = source
	if a.Targets != nil {
		copied.Targets = map[string]*TargetModel{}
		for k, v := range a.Targets {
			copied.Targets[k] = v
		}
	}
	return &copied
}

// RunReceiptCoverage evaluates the single-run wall interval against every
// measured repetition. It is separate from PerReceiptCoverage's profile-level
// interval so a valid profile interval is not mistaken for a single-run promise.
func RunReceiptCoverage(a *Artifact, receipts []spec.Receipt) (ReceiptCoverage, error) {
	if len(a.RunWallRatioQuantiles) == 0 {
		return ReceiptCoverage{Target: spec.TargetWallMS}, fmt.Errorf("artifact has no run-wall ratio calibration")
	}
	predCache := map[string]Prediction{}
	hits80, hits95, n := 0, 0, 0
	profiles := map[string]bool{}
	for _, r := range receipts {
		points, ok := predCache[r.ProfileID]
		if !ok {
			w := r.Profile
			w.ID = r.ProfileID
			var err error
			points, err = a.Predict(&w)
			if err != nil {
				return ReceiptCoverage{}, err
			}
			predCache[r.ProfileID] = points
		}
		if points.RunWall == nil {
			continue
		}
		profiles[r.ProfileID] = true
		actual := r.Outcome.WallMS
		n++
		if actual >= points.RunWall.Low80 && actual <= points.RunWall.High80 {
			hits80++
		}
		if actual >= points.RunWall.Low95 && actual <= points.RunWall.High95 {
			hits95++
		}
	}
	lo80, hi80 := wilsonInterval(hits80, n)
	lo95, hi95 := wilsonInterval(hits95, n)
	return ReceiptCoverage{
		Target: spec.TargetWallMS, Receipts: n, Profiles: len(profiles),
		Coverage80: coverage(hits80, n), Coverage95: coverage(hits95, n),
		Cov80Lo: lo80, Cov80Hi: hi80, Cov95Lo: lo95, Cov95Hi: hi95,
	}, nil
}
