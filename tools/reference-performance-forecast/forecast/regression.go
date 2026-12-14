package forecast

import (
	"fmt"
	"hash/fnv"
	"math"
	"sort"
	"strings"
	"time"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// TargetTransform documents how a target is mapped into the regression space.
// A log10 transform is used for positive, heavy-tailed costs; the epsilon
// shift keeps an exact zero representable (notably logical_temp_mb when no
// spill happened) without pretending it is a small positive cost.
type TargetTransform struct {
	Epsilon float64 `json:"epsilon"`
}

// TransformFor returns the transform used for a target.
func TransformFor(target string) TargetTransform {
	switch target {
	case spec.TargetTempMB:
		return TargetTransform{Epsilon: 0.5}
	case spec.TargetWriteMB:
		return TargetTransform{Epsilon: 1e-3}
	default:
		return TargetTransform{Epsilon: 1e-3}
	}
}

// FitConfig is deliberately a value, not hidden state: every number that can
// influence the fit is serialized in the artifact and printed by `compare`.
type FitConfig struct {
	Lambda      float64 `json:"lambda"`
	OffsetPrior bool    `json:"offset_prior"`
	Method      string  `json:"method"` // prior|global|hybrid
}

// TargetModel is the serialized form of one fitted target.
type TargetModel struct {
	Target            string             `json:"target"`
	Method            string             `json:"method"`
	FeatureNames      []string           `json:"feature_names"`
	Means             []float64          `json:"means"`
	Stds              []float64          `json:"stds"`
	Beta              []float64          `json:"beta"`
	Intercept         float64            `json:"intercept"`
	Transform         TargetTransform    `json:"transform"`
	ResidualQuantiles map[string]float64 `json:"residual_quantiles"`
	// ResidualQuantilesByConfig holds finite-sample conformal interval
	// quantiles per (strategy, paralellism) configuration when that stratum had
	// enough out-of-fold residuals. Predictions use the matching stratum and
	// fall back to the global quantiles for unseen configurations.
	ResidualQuantilesByConfig map[string]map[string]float64 `json:"residual_quantiles_by_config,omitempty"`
	ResidualCountByConfig     map[string]int                `json:"residual_count_by_config,omitempty"`
	// ResidualSource is "out-of-fold" when interval quantiles were estimated
	// from held-out folds of the calibration set, "in-sample" otherwise. The
	// distinction matters: in-sample residuals make intervals optimistic.
	ResidualSource string      `json:"residual_source"`
	OOFResiduals   int         `json:"oof_residuals,omitempty"`
	TrainN         int         `json:"train_n"`
	TrainProfiles  int         `json:"train_profiles"`
	OODNNQ95       float64     `json:"ood_nn_q95"`
	FeatureMin     []float64   `json:"feature_min"`
	FeatureMax     []float64   `json:"feature_max"`
	TrainPoints    [][]float64 `json:"train_points"`
}

// Artifact is the calibrated model. It records enough provenance to answer
// "what was this prediction based on?" without reading the training logs.
type Artifact struct {
	Version                   string                  `json:"version"`
	ModelID                   string                  `json:"model_id"`
	Method                    string                  `json:"method"` // prior|global|hybrid
	CreatedAt                 string                  `json:"created_at"`
	MachineID                 string                  `json:"machine_id"`
	TrainReceipts             int                     `json:"train_receipts"`
	TrainProfiles             int                     `json:"train_profiles"`
	TrainProfileIDs           []string                `json:"train_profile_ids,omitempty"`
	TrainWorkloadFingerprints []string                `json:"train_workload_fingerprints,omitempty"`
	TrainRunIDs               []string                `json:"train_run_ids,omitempty"`
	EnvironmentFingerprint    string                  `json:"environment_fingerprint,omitempty"`
	Fit                       FitConfig               `json:"fit"`
	Constants                 Constants               `json:"constants"`
	ConstantsProvenance       string                  `json:"constants_provenance"`
	Targets                   map[string]*TargetModel `json:"targets"`
	// ObservedLoadRatio records how much larger the median wall time was than
	// the minimum during calibration. It is metadata about the measurement
	// environment, not a design-time input and not part of the regression.
	ObservedLoadRatio map[string]float64 `json:"observed_load_ratio,omitempty"`
	// Validation is the holdout evaluation attached by the evidence command.
	// Predictions use it to avoid reporting "high" confidence for a model whose
	// measured MedAPE is large.
	Validation *Evaluation `json:"validation,omitempty"`
	// WallLoadCorrection is the measured current/calibration load-index ratio
	// applied to wall predictions. It is 0 or 1 when no anchor was measured.
	WallLoadCorrection           float64            `json:"wall_load_correction,omitempty"`
	WallLoadCorrections          map[string]float64 `json:"wall_load_corrections,omitempty"`
	WallLoadCorrectionProvenance string             `json:"wall_load_correction_provenance,omitempty"`
	// WallIntervalWidening scales the wall residual quantiles when a load
	// correction is applied: the load factor itself is estimated, so the
	// interval must include that estimation uncertainty.
	WallIntervalWidening float64 `json:"wall_interval_widening,omitempty"`
	// RunWallRatioQuantiles are conformal quantiles of log10(repetition wall /
	// profile minimum wall), measured before any final holdout. They describe a
	// single run around the non-contended estimate; they are not a promise for
	// a loaded machine.
	RunWallRatioQuantiles map[string]float64 `json:"run_wall_ratio_quantiles,omitempty"`
	RunWallRatioSamples   int                `json:"run_wall_ratio_samples,omitempty"`
	RunWallRatioSource    string             `json:"run_wall_ratio_source,omitempty"`
	// CalibrationAnchor is the load index measured during calibration for the
	// fixed anchor workload. predict -anchor uses it to derive a current load
	// factor; without it a current anchor cannot be interpreted.
	CalibrationAnchor *LoadAnchor `json:"calibration_anchor,omitempty"`
	// PerTargetSelection records the family selected for each target when
	// Method is "per-target".
	PerTargetSelection map[string]string `json:"per_target_selection,omitempty"`
	Warnings           []string          `json:"warnings,omitempty"`
}

// ArtifactVersion is the schema version of a model artifact.
const ArtifactVersion = "perf-forecast/model/v1"

const (
	MethodPrior  = "prior"
	MethodGlobal = "global"
	MethodHybrid = "hybrid"
	// MethodPerTarget means each target independently chose its family
	// (prior/global/hybrid) using grouped cross-validation on training data.
	MethodPerTarget = "per-target"
)

// TrainObservation is one profile's aggregated measurement. Repetitions of the
// same profile are not independent: using every repetition as a separate
// training row would understate noise and leak profile identity between train
// and test. The aggregation rule is deliberately target-specific:
//   - wall_ms uses the minimum over interleaved rounds. The benchmark machine
//     is shared, so the minimum is the closest observable to uncontended cost;
//     the median of a few rounds mostly measures whatever external load
//     happened during the acquisition window.
//   - cpu_ms, peak_rss_mb, and logical I/O use the median, which is stable
//     under external load and avoids the OS tick quantisation that a minimum
//     would amplify for short runs.
//
// The choice is recorded in the receipt/report and must not be read as
// "prediction of every observed run": typical wall time on a loaded machine is
// larger by an observed load ratio reported separately.
type TrainObservation struct {
	ProfileID string
	Profile   *spec.Workload
	Medians   map[string]float64
	// Measured is the explicit target observation set. It is independent of
	// the numeric zero values: a target absent from this map is unknown, not a
	// measured zero. Nil is not accepted for receipts (AggregateReceipts sets
	// it); hand-authored test observations may use nil only to mean all listed
	// Medians.
	Measured               map[string]bool
	Reps                   int
	FirstSeen              string
	WorkloadFingerprint    string
	EnvironmentFingerprint string
	RunIDs                 []string
}

func measuredCount(obs []TrainObservation, target string) int {
	n := 0
	for _, ob := range obs {
		if measuredTarget(ob, target) {
			n++
		}
	}
	return n
}

func measuredTarget(ob TrainObservation, target string) bool {
	if ob.Measured == nil {
		_, ok := ob.Medians[target]
		return ok
	}
	return ob.Measured[target]
}

// AggregateReceipts groups receipts by declared workload identity and computes
// per-target medians. It rejects mixed declarations, duplicate runs, mixed
// measurement environments, and receipts whose measured-target sets disagree
// within one profile. Missing targets are omitted from Medians/Measured instead
// of becoming numeric zero.
func AggregateReceipts(receipts []spec.Receipt) ([]TrainObservation, error) {
	type group struct {
		workload    *spec.Workload
		fingerprint string
		measured    map[string]bool
		values      map[string][]float64
		reps        int
		first       string
		runIDs      []string
	}
	groups := map[string]*group{}
	groupByFingerprint := map[string]string{}
	order := []string{}
	runIDs := map[string]bool{}
	var environment string
	for i, r := range receipts {
		if r.ProfileID == "" {
			return nil, fmt.Errorf("receipt %d has empty profile_id", i)
		}
		if err := r.Validate(); err != nil {
			return nil, fmt.Errorf("receipt %d: %w", i, err)
		}
		if r.RunID == "" {
			return nil, fmt.Errorf("receipt %d has empty run_id", i)
		}
		if runIDs[r.RunID] {
			return nil, fmt.Errorf("duplicate run_id %q; repetitions must have distinct run identities", r.RunID)
		}
		runIDs[r.RunID] = true
		env := spec.EnvironmentFingerprint(&r)
		if environment == "" {
			environment = env
		} else if environment != env {
			return nil, fmt.Errorf("receipts mix measurement environments (%s vs %s); calibrate one environment at a time", environment[:12], env[:12])
		}
		w := r.Profile
		w.ID = r.ProfileID
		fingerprint := spec.WorkloadFingerprint(&w)
		if fingerprint == "" {
			return nil, fmt.Errorf("receipt %s has no workload fingerprint", r.RunID)
		}
		measured := map[string]bool{}
		for _, target := range r.Outcome.MeasuredTargets {
			measured[target] = true
		}
		g, ok := groups[r.ProfileID]
		if !ok {
			// A differently-named profile with the same declared workload
			// fingerprint is the same workload: merge instead of treating it
			// as a fresh group (which would let CV folds leak copies).
			if existing, same := groupByFingerprint[fingerprint]; same && existing != r.ProfileID {
				return nil, fmt.Errorf("profiles %s and %s declare the same workload fingerprint; use one profile id per workload (fold leakage otherwise)", existing, r.ProfileID)
			}
			groupByFingerprint[fingerprint] = r.ProfileID
			g = &group{workload: &w, fingerprint: fingerprint, measured: measured, values: map[string][]float64{}, first: r.ReceivedAt}
			groups[r.ProfileID] = g
			order = append(order, r.ProfileID)
		} else {
			if g.fingerprint != fingerprint {
				return nil, fmt.Errorf("receipts for profile %s disagree on declared workload identity (fingerprint mismatch)", r.ProfileID)
			}
			if len(g.measured) != len(measured) {
				return nil, fmt.Errorf("receipts for profile %s disagree on measured targets", r.ProfileID)
			}
			for target := range measured {
				if !g.measured[target] {
					return nil, fmt.Errorf("receipts for profile %s disagree on measured targets", r.ProfileID)
				}
			}
		}
		g.reps++
		g.runIDs = append(g.runIDs, r.RunID)
		for target := range measured {
			value, _ := r.Outcome.TargetValue(target)
			g.values[target] = append(g.values[target], value)
		}
	}
	obs := make([]TrainObservation, 0, len(order))
	for _, id := range order {
		g := groups[id]
		medians := map[string]float64{}
		for target, values := range g.values {
			medians[target] = median(values)
			if target == spec.TargetWallMS {
				medians[target] = minimum(values)
			}
		}
		obs = append(obs, TrainObservation{
			ProfileID:              id,
			Profile:                g.workload,
			Medians:                medians,
			Measured:               g.measured,
			Reps:                   g.reps,
			FirstSeen:              g.first,
			WorkloadFingerprint:    g.fingerprint,
			EnvironmentFingerprint: environment,
			RunIDs:                 g.runIDs,
		})
	}
	return obs, nil
}

func minimum(values []float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	best := values[0]
	for _, v := range values[1:] {
		if v < best {
			best = v
		}
	}
	return best
}

func median(values []float64) float64 {
	if len(values) == 0 {
		return math.NaN()
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	if len(sorted)%2 == 1 {
		return sorted[len(sorted)/2]
	}
	return 0.5 * (sorted[len(sorted)/2-1] + sorted[len(sorted)/2])
}

// Calibrate fits the requested family over aggregated observations.
// Missing targets are not converted to zero: they are excluded from the fit and
// a target with fewer than two measured observations keeps the analytic prior
// with an explicit warning (n=0). A receipt with an invalid declared profile or
// an unaccepted measurement method aborts before this point.
func Calibrate(obs []TrainObservation, cfg FitConfig) (*Artifact, error) {
	if len(obs) < 2 {
		return nil, fmt.Errorf("need at least two observations to fit a calibrated model")
	}
	if cfg.Lambda < 0 {
		return nil, fmt.Errorf("lambda must be >= 0")
	}
	if cfg.Method == "" {
		if cfg.OffsetPrior {
			cfg.Method = MethodHybrid
		} else {
			cfg.Method = MethodGlobal
		}
	}
	artifact := &Artifact{
		Version:             ArtifactVersion,
		Method:              cfg.Method,
		CreatedAt:           time.Now().UTC().Format(time.RFC3339),
		Fit:                 cfg,
		Constants:           DefaultConstants(),
		ConstantsProvenance: ConstantsProvenance,
		Targets:             map[string]*TargetModel{},
	}
	if len(obs) < 12 {
		artifact.Warnings = append(artifact.Warnings,
			fmt.Sprintf("only %d training profiles: interval coverage and family comparison have low power", len(obs)))
	}
	prior := PriorArtifact()
	for _, target := range spec.AllTargets {
		if measuredCount(obs, target) < 2 {
			artifact.Targets[target] = prior.Targets[target]
			artifact.Warnings = append(artifact.Warnings,
				fmt.Sprintf("target %s has fewer than two measured observations; unmeasured targets keep the analytic prior and are reported with n=0", target))
			continue
		}
		tm, err := fitTarget(obs, target, cfg)
		if err != nil {
			return nil, fmt.Errorf("fit %s: %w", target, err)
		}
		artifact.Targets[target] = tm
	}
	artifact.TrainProfiles = len(obs)
	artifact.TrainProfileIDs = make([]string, 0, len(obs))
	artifact.TrainWorkloadFingerprints = make([]string, 0, len(obs))
	artifact.TrainRunIDs = make([]string, 0)
	artifact.EnvironmentFingerprint = obs[0].EnvironmentFingerprint
	for _, ob := range obs {
		artifact.TrainProfileIDs = append(artifact.TrainProfileIDs, ob.ProfileID)
		artifact.TrainWorkloadFingerprints = append(artifact.TrainWorkloadFingerprints, ob.WorkloadFingerprint)
		artifact.TrainRunIDs = append(artifact.TrainRunIDs, ob.RunIDs...)
		if artifact.EnvironmentFingerprint == "" {
			artifact.EnvironmentFingerprint = ob.EnvironmentFingerprint
		} else if ob.EnvironmentFingerprint != "" && ob.EnvironmentFingerprint != artifact.EnvironmentFingerprint {
			return nil, fmt.Errorf("calibration observations mix measurement environments")
		}
	}
	return artifact, nil
}

// PriorArtifact builds the uncalibrated baseline (M0). It has no coefficients,
// which is exactly the point: its predictions come only from the structural
// assumptions.
func PriorArtifact() *Artifact {
	a := &Artifact{
		Version:             ArtifactVersion,
		ModelID:             "prior",
		Method:              MethodPrior,
		CreatedAt:           time.Now().UTC().Format(time.RFC3339),
		Constants:           DefaultConstants(),
		ConstantsProvenance: ConstantsProvenance,
		Fit:                 FitConfig{Method: MethodPrior},
		Targets:             map[string]*TargetModel{},
		Warnings:            []string{"prior model: no measured data was used"},
	}
	for _, target := range spec.AllTargets {
		a.Targets[target] = &TargetModel{
			Target:            target,
			Method:            MethodPrior,
			Transform:         TransformFor(target),
			ResidualQuantiles: map[string]float64{"q05": 0, "q50": 0, "q95": 0, "q025": 0, "q975": 0},
		}
	}
	return a
}

func fitTarget(obs []TrainObservation, target string, cfg FitConfig) (*TargetModel, error) {
	tm, err := fitTargetCore(obs, target, cfg)
	if err != nil {
		return nil, err
	}
	// Empirical intervals must not be estimated from the same rows that fitted
	// the coefficients. With enough calibration profiles we collect out-of-fold
	// residuals by fitting on four fifths and predicting the held fifth.
	var samples []residualSample
	if len(obs) >= 15 {
		oof, oofErr := oofResiduals(obs, target, cfg)
		if oofErr == nil && len(oof) >= 12 {
			samples = oof
			tm.ResidualSource = "out-of-fold"
			tm.OOFResiduals = len(oof)
		}
	}
	if samples == nil {
		// Fall back to in-sample residuals, labelled as such.
		for i := range obs {
			actual, ok := obs[i].Medians[target]
			if !ok {
				return nil, fmt.Errorf("profile %s has no %s", obs[i].ProfileID, target)
			}
			tr := TransformFor(target)
			y := math.Log10(math.Max(0, actual) + tr.Epsilon)
			pred := predictLogFromModel(tm, obs[i].Profile, target, tr)
			samples = append(samples, residualSample{Config: configKey(obs[i].Profile), Residual: y - pred})
		}
		tm.ResidualSource = "in-sample"
	}
	global, perConfig, counts := intervalQuantiles(samples)
	tm.ResidualQuantiles = global
	tm.ResidualQuantilesByConfig = perConfig
	tm.ResidualCountByConfig = counts
	return tm, nil
}

type residualSample struct {
	Config   string
	Residual float64
}

// conformalQuantile returns the finite-sample conformal order statistic for a
// target cumulative probability q: sorted[ceil((n+1)q)-1]. Using the plain
// empirical quantile understates the interval at small n.
func conformalQuantile(values []float64, q float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	if q <= 0 {
		return sorted[0]
	}
	if q >= 1 {
		return sorted[len(sorted)-1]
	}
	rank := int(math.Ceil(float64(len(sorted)+1) * q))
	if rank < 1 {
		rank = 1
	}
	if rank > len(sorted) {
		rank = len(sorted)
	}
	return sorted[rank-1]
}

// intervalQuantiles builds the quantile map used by TargetPrediction:
//
//	80% two-sided -> 10th / 90th conformal order statistics
//	95% two-sided -> 2.5th / 97.5th
func intervalQuantiles(samples []residualSample) (map[string]float64, map[string]map[string]float64, map[string]int) {
	var values []float64
	byConfig := map[string][]float64{}
	for _, sample := range samples {
		values = append(values, sample.Residual)
		byConfig[sample.Config] = append(byConfig[sample.Config], sample.Residual)
	}
	global := map[string]float64{
		"q025": conformalQuantile(values, 0.025),
		"q10":  conformalQuantile(values, 0.10),
		"q50":  conformalQuantile(values, 0.50),
		"q90":  conformalQuantile(values, 0.90),
		"q975": conformalQuantile(values, 0.975),
	}
	perConfig := map[string]map[string]float64{}
	counts := map[string]int{}
	for config, residuals := range byConfig {
		counts[config] = len(residuals)
		if len(residuals) < 12 {
			continue // not enough to make a stratum-specific claim
		}
		perConfig[config] = map[string]float64{
			"q025": conformalQuantile(residuals, 0.025),
			"q10":  conformalQuantile(residuals, 0.10),
			"q50":  conformalQuantile(residuals, 0.50),
			"q90":  conformalQuantile(residuals, 0.90),
			"q975": conformalQuantile(residuals, 0.975),
		}
	}
	return global, perConfig, counts
}

func foldOf(profileID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(profileID))
	return int(h.Sum32() % 5)
}

func oofResiduals(obs []TrainObservation, target string, cfg FitConfig) ([]residualSample, error) {
	var residuals []residualSample
	for fold := 0; fold < 5; fold++ {
		var train, held []TrainObservation
		for _, ob := range obs {
			if foldOf(ob.ProfileID) == fold {
				held = append(held, ob)
			} else {
				train = append(train, ob)
			}
		}
		if len(train) < 12 || len(held) == 0 {
			continue
		}
		tm, err := fitTargetCore(train, target, cfg)
		if err != nil {
			return nil, err
		}
		tr := TransformFor(target)
		for i := range held {
			actual, ok := held[i].Medians[target]
			if !ok {
				return nil, fmt.Errorf("held profile %s has no %s", held[i].ProfileID, target)
			}
			y := math.Log10(math.Max(0, actual) + tr.Epsilon)
			pred := predictLogFromModel(tm, held[i].Profile, target, tr)
			residuals = append(residuals, residualSample{
				Config: configKey(held[i].Profile), Residual: y - pred,
			})
		}
	}
	if len(residuals) == 0 {
		return nil, fmt.Errorf("no out-of-fold residuals")
	}
	return residuals, nil
}

func predictLogFromModel(tm *TargetModel, w *spec.Workload, target string, tr TargetTransform) float64 {
	raw := Features(w)
	pred := tm.Intercept
	for j := range tm.Beta {
		if j >= len(raw) || j >= len(tm.Means) || j >= len(tm.Stds) {
			break
		}
		z := (raw[j] - tm.Means[j]) / tm.Stds[j]
		pred += tm.Beta[j] * z
	}
	if tm.Method == MethodHybrid {
		prior := DomainPriorWithConstants(w, target, DefaultConstants())
		pred += math.Log10(math.Max(0, prior) + tr.Epsilon)
	}
	return pred
}

func fitTargetCore(obs []TrainObservation, target string, cfg FitConfig) (*TargetModel, error) {
	tr := TransformFor(target)
	var used []TrainObservation
	for _, ob := range obs {
		if measuredTarget(ob, target) {
			used = append(used, ob)
		}
	}
	if len(used) < 2 {
		return nil, fmt.Errorf("need at least two %s observations with explicit measurement, got %d", target, len(used))
	}
	obs = used
	n := len(obs)
	xs := make([][]float64, n)
	ys := make([]float64, n)
	priors := make([]float64, n)
	for i, ob := range obs {
		x := Features(ob.Profile)
		if len(x) != len(FeatureNames) {
			return nil, fmt.Errorf("unexpected feature length %d", len(x))
		}
		xs[i] = x
		actual, ok := ob.Medians[target]
		if !ok || math.IsNaN(actual) {
			return nil, fmt.Errorf("profile %s has no %s measurement", ob.ProfileID, target)
		}
		ys[i] = math.Log10(math.Max(0, actual) + tr.Epsilon)
		priors[i] = math.Log10(math.Max(0, DomainPrior(ob.Profile, target)) + tr.Epsilon)
		if cfg.OffsetPrior {
			ys[i] -= priors[i]
		}
	}

	means := make([]float64, len(FeatureNames))
	stds := make([]float64, len(FeatureNames))
	for j := range FeatureNames {
		var sum float64
		for i := range xs {
			sum += xs[i][j]
		}
		means[j] = sum / float64(n)
		var sq float64
		for i := range xs {
			d := xs[i][j] - means[j]
			sq += d * d
		}
		stds[j] = math.Sqrt(sq / float64(n))
		if stds[j] < 1e-12 {
			stds[j] = 1
		}
	}
	zs := make([][]float64, n)
	var yMean float64
	for i := range xs {
		zs[i] = make([]float64, len(FeatureNames))
		for j := range FeatureNames {
			zs[i][j] = (xs[i][j] - means[j]) / stds[j]
		}
		yMean += ys[i]
	}
	yMean /= float64(n)

	beta, err := ridgeSolve(zs, ys, yMean, cfg.Lambda)
	if err != nil {
		return nil, err
	}
	residuals := make([]float64, n)
	for i := range zs {
		pred := yMean
		for j := range beta {
			pred += beta[j] * zs[i][j]
		}
		residuals[i] = ys[i] - pred
	}
	minF, maxF := featureEnvelope(xs)
	nnQ := nnDistanceQuantile(zs, 0.95)
	samples := make([]residualSample, n)
	for i := range obs {
		samples[i] = residualSample{Config: configKey(obs[i].Profile), Residual: residuals[i]}
	}
	global, perConfig, counts := intervalQuantiles(samples)
	return &TargetModel{
		Target:                    target,
		Method:                    cfg.Method,
		FeatureNames:              append([]string(nil), FeatureNames...),
		Means:                     means,
		Stds:                      stds,
		Beta:                      beta,
		Intercept:                 yMean,
		Transform:                 tr,
		ResidualQuantiles:         global,
		ResidualQuantilesByConfig: perConfig,
		ResidualCountByConfig:     counts,
		ResidualSource:            "in-sample",
		TrainN:                    n,
		TrainProfiles:             n,
		OODNNQ95:                  nnQ,
		FeatureMin:                minF,
		FeatureMax:                maxF,
		TrainPoints:               zs,
	}, nil
}

// ridgeSolve solves (Z'Z + lambda I) beta = Z'(y - mean) with the intercept
// handled outside the penalty. p is at most ten, so Gaussian elimination with
// partial pivoting is deliberately preferred over adding a linear-algebra
// dependency.
func ridgeSolve(zs [][]float64, ys []float64, yMean, lambda float64) ([]float64, error) {
	p := len(FeatureNames)
	a := make([][]float64, p)
	for j := 0; j < p; j++ {
		a[j] = make([]float64, p+1)
		for k := 0; k < p; k++ {
			var sum float64
			for i := range zs {
				sum += zs[i][j] * zs[i][k]
			}
			a[j][k] = sum
			if j == k {
				a[j][k] += lambda
			}
		}
	}
	for j := 0; j < p; j++ {
		var sum float64
		for i := range zs {
			sum += zs[i][j] * (ys[i] - yMean)
		}
		a[j][p] = sum
	}
	// Forward elimination with partial pivot.
	for col := 0; col < p; col++ {
		pivot := col
		for row := col + 1; row < p; row++ {
			if math.Abs(a[row][col]) > math.Abs(a[pivot][col]) {
				pivot = row
			}
		}
		if math.Abs(a[pivot][col]) < 1e-12 {
			return nil, fmt.Errorf("singular normal matrix at column %d", col)
		}
		a[col], a[pivot] = a[pivot], a[col]
		for row := col + 1; row < p; row++ {
			factor := a[row][col] / a[col][col]
			for k := col; k <= p; k++ {
				a[row][k] -= factor * a[col][k]
			}
		}
	}
	beta := make([]float64, p)
	for row := p - 1; row >= 0; row-- {
		val := a[row][p]
		for k := row + 1; k < p; k++ {
			val -= a[row][k] * beta[k]
		}
		beta[row] = val / a[row][row]
	}
	return beta, nil
}

func quantile(values []float64, q float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	if q <= 0 {
		return sorted[0]
	}
	if q >= 1 {
		return sorted[len(sorted)-1]
	}
	pos := q * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	hi := int(math.Ceil(pos))
	if lo == hi {
		return sorted[lo]
	}
	frac := pos - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}

func featureEnvelope(xs [][]float64) ([]float64, []float64) {
	if len(xs) == 0 {
		return make([]float64, len(FeatureNames)), make([]float64, len(FeatureNames))
	}
	minF := append([]float64(nil), xs[0]...)
	maxF := append([]float64(nil), xs[0]...)
	for _, x := range xs[1:] {
		for j := range x {
			if x[j] < minF[j] {
				minF[j] = x[j]
			}
			if x[j] > maxF[j] {
				maxF[j] = x[j]
			}
		}
	}
	return minF, maxF
}

// nnDistanceQuantile returns the q-quantile of the nearest-neighbour
// distances among training points, used as the in-distribution scale.
func nnDistanceQuantile(zs [][]float64, q float64) float64 {
	if len(zs) < 2 {
		return 0
	}
	nn := make([]float64, len(zs))
	for i := range zs {
		best := math.Inf(1)
		for j := range zs {
			if i == j {
				continue
			}
			var d float64
			for k := range zs[i] {
				diff := zs[i][k] - zs[j][k]
				d += diff * diff
			}
			d = math.Sqrt(d)
			if d < best {
				best = d
			}
		}
		nn[i] = best
	}
	return quantile(nn, q)
}

// intervalFor returns the quantile map to use for a workload and the stratum
// name. A config-specific stratum is used only when it has at least 12
// out-of-fold residuals; otherwise the global quantiles are used and labelled
// as global.
func intervalFor(tm *TargetModel, w *spec.Workload) (map[string]float64, string) {
	if tm == nil {
		return map[string]float64{}, "global"
	}
	config := configKey(w)
	if q, ok := tm.ResidualQuantilesByConfig[config]; ok && tm.ResidualCountByConfig[config] >= 12 {
		return q, config
	}
	return tm.ResidualQuantiles, "global"
}

// wallLoadFactorFor returns the measured load correction for the workload's
// configuration, falling back to the artifact-level estimate.
func wallLoadFactorFor(a *Artifact, w *spec.Workload) float64 {
	if len(a.WallLoadCorrections) > 0 {
		if factor, ok := a.WallLoadCorrections[configKey(w)]; ok && factor > 0 {
			return factor
		}
	}
	if a.WallLoadCorrection > 0 {
		return a.WallLoadCorrection
	}
	return 1
}

func quantileValue(q map[string]float64, key, fallbackKey string) float64 {
	if v, ok := q[key]; ok {
		return v
	}
	return q[fallbackKey]
}

// Predict produces a prediction for a declared workload. Targets for which a
// target model has no coefficients fall back to the analytic prior and are
// marked as such.
func (a *Artifact) Predict(w *spec.Workload) (Prediction, error) {
	if w == nil {
		return Prediction{}, fmt.Errorf("workload is nil")
	}
	if err := w.Validate(); err != nil {
		return Prediction{}, err
	}
	raw := Features(w)
	pred := Prediction{
		ProfileID:         w.ID,
		ModelID:           a.ModelID,
		ModelVer:          a.Version,
		Method:            a.Method,
		Targets:           map[string]TargetPrediction{},
		ObservedLoadRatio: a.ObservedLoadRatio,
	}
	if w.Join != nil {
		joined := *w.Join
		pred.Join = &joined
	}
	if a.Method == MethodPrior {
		pred.Confidence = "none"
		pred.Notes = append(pred.Notes, "no calibration: interval is not empirical")
	}
	if a.MachineID != "" && w.MachineID != "" &&
		!machineLabelPlaceholder(a.MachineID) && !machineLabelPlaceholder(w.MachineID) &&
		a.MachineID != w.MachineID {
		pred.MachineMismatch = true
		pred.Notes = append(pred.Notes, fmt.Sprintf("artifact was calibrated on %q but the workload names %q; re-measure before trusting the numbers", a.MachineID, w.MachineID))
	}
	for _, target := range spec.AllTargets {
		tm := a.Targets[target]
		tr := TransformFor(target)
		if tm != nil && tm.Transform.Epsilon > 0 {
			tr = tm.Transform
		}
		prior := DomainPriorWithConstants(w, target, a.Constants)
		priorLog := math.Log10(math.Max(0, prior) + tr.Epsilon)
		var out TargetPrediction
		var z []float64
		var dist float64
		if tm == nil || tm.Method == MethodPrior {
			out = TargetPrediction{
				Point:     prior,
				Prior:     prior,
				Low80:     prior,
				High80:    prior,
				Low95:     prior,
				High95:    prior,
				Explain:   []FeatureFactor{{Feature: "(analytic prior, no coefficients)", Factor: 1}},
				FromPrior: true,
			}
			if tm != nil {
				// A per-target prior can carry empirical residual quantiles from
				// measured data; use them as the interval even though the point
				// estimate itself stays analytic.
				q, stratum := intervalFor(tm, w)
				out.IntervalStratum = stratum
				if _, ok := q["q10"]; ok {
					out.Low80 = math.Max(0, math.Pow(10, priorLog+quantileValue(q, "q10", "q05"))-tr.Epsilon)
					out.High80 = math.Max(out.Point, math.Pow(10, priorLog+quantileValue(q, "q90", "q95"))-tr.Epsilon)
					out.Low95 = math.Max(0, math.Pow(10, priorLog+q["q025"])-tr.Epsilon)
					out.High95 = math.Max(out.Point, math.Pow(10, priorLog+q["q975"])-tr.Epsilon)
				}
			}
		} else {
			qScale := 1.0
			if target == spec.TargetWallMS && wallLoadFactorFor(a, w) != 1 && a.WallIntervalWidening > 1 {
				qScale = a.WallIntervalWidening
			}
			quantiles, stratum := intervalFor(tm, w)
			z, _ = standardize(raw, tm)
			var centered float64
			for j := range tm.Beta {
				centered += tm.Beta[j] * z[j]
			}
			predLog := tm.Intercept + centered
			if tm.Method == MethodHybrid || a.Method == MethodHybrid {
				predLog += priorLog
			}
			point := math.Max(0, math.Pow(10, predLog)-tr.Epsilon)
			out = TargetPrediction{
				Point:           point,
				Prior:           prior,
				Low80:           math.Max(0, math.Pow(10, predLog+quantileValue(quantiles, "q10", "q05")*qScale)-tr.Epsilon),
				High80:          math.Max(point, math.Pow(10, predLog+quantileValue(quantiles, "q90", "q95")*qScale)-tr.Epsilon),
				Low95:           math.Max(0, math.Pow(10, predLog+quantiles["q025"]*qScale)-tr.Epsilon),
				High95:          math.Max(point, math.Pow(10, predLog+quantiles["q975"]*qScale)-tr.Epsilon),
				Explain:         explain(tm, z),
				FromPrior:       false,
				IntervalStratum: stratum,
			}
		}
		// Out-of-distribution detection combines a nearest-neighbour distance
		// criterion with a per-feature envelope check. Both routes widen the
		// interval and append their reason; they must not overwrite each other.
		// Prior-only models built without training geometry skip this check.
		widen := func(tp *TargetPrediction) {
			tp.Low80 = math.Max(0, tp.Low80-math.Abs(tp.Point-tp.Low80)*0.5)
			tp.High80 = math.Max(tp.Point, tp.High80+math.Abs(tp.High80-tp.Point)*0.5)
			tp.Low95 = math.Max(0, tp.Low95-math.Abs(tp.Point-tp.Low95)*0.5)
			tp.High95 = math.Max(tp.Point, tp.High95+math.Abs(tp.High95-tp.Point)*0.5)
		}
		var reasons []string
		if tm != nil && len(tm.Means) == len(raw) && len(tm.TrainPoints) > 0 {
			z, dist = standardize(raw, tm)
			if dist > math.Max(tm.OODNNQ95*1.5, 2.5) {
				reasons = append(reasons, fmt.Sprintf("nearest-neighbour distance %.2f exceeds training p95 %.2f", dist, tm.OODNNQ95))
				widen(&out)
			}
		}
		if tm != nil && len(tm.FeatureMin) > 0 {
			if env := envelopeViolation(raw, tm); len(env) > 0 {
				reasons = append(reasons, "outside training feature envelope: "+joinStrings(env, ", "))
				widen(&out)
			}
		}
		if len(reasons) > 0 {
			out.Extrapolated = true
			out.OODReason = joinStrings(reasons, " / ")
		}
		if target == spec.TargetWallMS {
			factor := wallLoadFactorFor(a, w)
			if factor > 0 && factor != 1 {
				out.Point *= factor
				out.Low80 *= factor
				out.High80 *= factor
				out.Low95 *= factor
				out.High95 *= factor
				out.Prior *= factor
			}
		}
		_ = z
		pred.Targets[target] = out
	}
	if len(a.RunWallRatioQuantiles) > 0 {
		wall := pred.Targets[spec.TargetWallMS]
		if wall.Point > 0 {
			run := &RunWallPrediction{
				Point:  wall.Point,
				Low80:  wall.Point * math.Pow(10, a.RunWallRatioQuantiles["q10"]),
				High80: wall.Point * math.Pow(10, a.RunWallRatioQuantiles["q90"]),
				Low95:  wall.Point * math.Pow(10, a.RunWallRatioQuantiles["q025"]),
				High95: wall.Point * math.Pow(10, a.RunWallRatioQuantiles["q975"]),
				Source: a.RunWallRatioSource,
			}
			run.WidthRatio80 = (run.High80 - run.Low80) / math.Max(run.Point, 1e-9)
			pred.RunWall = run
		}
	}
	for target, tp := range pred.Targets {
		if tp.Extrapolated {
			pred.OOD = true
			pred.OODReasons = append(pred.OODReasons, target+": "+tp.OODReason)
		}
	}
	pred.Confidence = confidence(a, pred)
	for j := range raw {
		if raw[j] < 0 || math.IsNaN(raw[j]) || math.IsInf(raw[j], 0) {
			pred.Notes = append(pred.Notes, fmt.Sprintf("feature %s has non-finite value", FeatureNames[j]))
		}
	}
	return pred, nil
}

func standardize(raw []float64, tm *TargetModel) ([]float64, float64) {
	z := make([]float64, len(raw))
	for j := range raw {
		z[j] = (raw[j] - tm.Means[j]) / tm.Stds[j]
	}
	if len(tm.TrainPoints) == 0 {
		return z, 0
	}
	best := math.Inf(1)
	for _, point := range tm.TrainPoints {
		var d float64
		for j := range point {
			diff := z[j] - point[j]
			d += diff * diff
		}
		d = math.Sqrt(d)
		if d < best {
			best = d
		}
	}
	return z, best
}

func envelopeViolation(raw []float64, tm *TargetModel) []string {
	var violations []string
	for j := range raw {
		if len(tm.FeatureMin) == 0 || len(tm.FeatureMax) == 0 {
			continue
		}
		span := tm.FeatureMax[j] - tm.FeatureMin[j]
		if span < 1e-12 {
			span = 1e-12
		}
		low := tm.FeatureMin[j] - 0.10*span
		high := tm.FeatureMax[j] + 0.10*span
		if raw[j] < low || raw[j] > high {
			violations = append(violations, FeatureNames[j])
		}
	}
	return violations
}

func explain(tm *TargetModel, z []float64) []FeatureFactor {
	factors := make([]FeatureFactor, 0, len(tm.Beta))
	for j := range tm.Beta {
		v := math.Pow(10, tm.Beta[j]*z[j])
		factors = append(factors, FeatureFactor{Feature: tm.FeatureNames[j], Factor: v})
	}
	// Show the three largest log-space contributions (|log10 factor|).
	sort.Slice(factors, func(a, b int) bool {
		return math.Abs(math.Log10(factors[a].Factor)) > math.Abs(math.Log10(factors[b].Factor))
	})
	if len(factors) > 3 {
		factors = factors[:3]
	}
	return factors
}

func machineLabelPlaceholder(label string) bool {
	return label == "" || label == "bench" || strings.HasPrefix(label, "synthetic")
}

func confidence(a *Artifact, pred Prediction) string {
	if a.Method == MethodPrior {
		return "none"
	}
	n := a.TrainProfiles
	if pred.MachineMismatch {
		return "low"
	}
	if pred.OOD || n < 12 {
		return "low"
	}
	// If the artifact carries a holdout evaluation, its measured error and
	// interval coverage bound how confident a point prediction may be. A
	// large-n model with 40% wall error must not report "high".
	if a.Validation != nil {
		wall, ok := a.Validation.Targets[spec.TargetWallMS]
		if ok && wall.N > 0 {
			if wall.MedAPE > 0.30 || wall.Coverage80 < 0.65 {
				return "low"
			}
			if wall.MedAPE > 0.15 {
				return "medium"
			}
		}
	} else if tm := a.Targets[spec.TargetWallMS]; tm != nil {
		ratio := math.Pow(10, tm.ResidualQuantiles["q95"]) - math.Pow(10, tm.ResidualQuantiles["q05"])
		if ratio > 1.6 {
			return "low"
		}
		if ratio > 0.7 {
			return "medium"
		}
	}
	if n < 30 {
		return "medium"
	}
	return "high"
}

func joinStrings(values []string, sep string) string {
	out := ""
	for i, v := range values {
		if i > 0 {
			out += sep
		}
		out += v
	}
	return out
}

// Prediction is the external result of predicting one workload.
type Prediction struct {
	ProfileID  string   `json:"profile_id"`
	ModelID    string   `json:"model_id"`
	ModelVer   string   `json:"model_version"`
	Method     string   `json:"method"`
	Confidence string   `json:"confidence"`
	OOD        bool     `json:"extrapolated"`
	OODReasons []string `json:"extrapolated_reasons,omitempty"`
	// ObservedLoadRatio is copied from the artifact: the wall-time point is an
	// uncontended estimate, and typical wall on a shared machine is this much
	// larger (p50/p95 of median/min per calibration profile).
	ObservedLoadRatio map[string]float64 `json:"observed_load_ratio,omitempty"`
	// MachineMismatch is true when the workload names a concrete target
	// machine and the artifact was calibrated on a different one.
	MachineMismatch bool `json:"machine_mismatch"`
	// Join echoes the declared operation identity; it is never inferred from
	// concern records.
	Join *spec.JoinContext `json:"join,omitempty"`
	// RunWall is the single-run wall interval around the non-contended point.
	// It is present only when the artifact carries run-ratio calibration.
	RunWall *RunWallPrediction          `json:"run_wall,omitempty"`
	Targets map[string]TargetPrediction `json:"targets"`
	Notes   []string                    `json:"notes,omitempty"`
}

// TargetPrediction is one target estimate with intervals in the target unit.
type TargetPrediction struct {
	Point           float64         `json:"point"`
	Prior           float64         `json:"analytic_prior"`
	Low80           float64         `json:"low80"`
	High80          float64         `json:"high80"`
	Low95           float64         `json:"low95"`
	High95          float64         `json:"high95"`
	FromPrior       bool            `json:"from_prior,omitempty"`
	IntervalStratum string          `json:"interval_stratum,omitempty"`
	Extrapolated    bool            `json:"extrapolated,omitempty"`
	OODReason       string          `json:"extrapolated_reason,omitempty"`
	Explain         []FeatureFactor `json:"explain,omitempty"`
}

// RunWallPrediction describes the expected wall time of one repetition around
// the non-contended point estimate. Handlers waiting on a shared machine are
// the source of this width; it is not an SLO guarantee.
type RunWallPrediction struct {
	Point        float64 `json:"point"`
	Low80        float64 `json:"low80"`
	High80       float64 `json:"high80"`
	Low95        float64 `json:"low95"`
	High95       float64 `json:"high95"`
	WidthRatio80 float64 `json:"width_ratio80"`
	Source       string  `json:"source"`
}

// FeatureFactor is a multiplicative contribution to the prediction.
type FeatureFactor struct {
	Feature string  `json:"feature"`
	Factor  float64 `json:"factor"`
}
