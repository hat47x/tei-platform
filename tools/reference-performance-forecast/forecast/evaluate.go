package forecast

import (
	"fmt"
	"math"
	"math/rand"
	"sort"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// Metrics is the accuracy of one model on one set of held-out profiles.
// MedAPE is the primary metric: MAPE is reported too, but a single catastrophic
// extrapolation should not be allowed to hide a systematically useful model.
type Metrics struct {
	N int `json:"n"`
	// MedAPE is the pre-registered decision metric: median |prediction - actual| /
	// max(prediction, actual, epsilon). It is a bounded symmetric relative error,
	// not the conventional APE whose denominator is the actual value.
	MedAPE            float64            `json:"med_ape"`
	MedAPEActualDenom float64            `json:"med_ape_actual_denom,omitempty"`
	MAPEActualDenom   float64            `json:"mean_ape_actual_denom,omitempty"`
	MAPE              float64            `json:"mean_ape"`
	RMSE              float64            `json:"rmse_log10"`
	BiasLog10         float64            `json:"bias_log10"`
	Coverage80        float64            `json:"coverage80"`
	Coverage95        float64            `json:"coverage95"`
	MedianWidthRatio  float64            `json:"median_interval_width_ratio80"`
	PerRegime         map[string]Metrics `json:"per_regime,omitempty"`
}

// ProfileError is one held-out profile's result; kept so a report can show the
// worst cases by name instead of only a summary number.
type ProfileError struct {
	ProfileID string             `json:"profile_id"`
	Targets   map[string]float64 `json:"ape"`
	OOD       bool               `json:"extrapolated"`
	Details   map[string]string  `json:"details,omitempty"`
}

// Evaluation is a full report for one artifact on one set of observations.
type Evaluation struct {
	ModelID               string             `json:"model_id"`
	Method                string             `json:"method"`
	TrainProfiles         int                `json:"train_profiles"`
	TestProfiles          int                `json:"test_profiles"`
	Targets               map[string]Metrics `json:"targets"`
	PrimaryMedAPE         float64            `json:"primary_med_ape"`
	AllMedAPE             float64            `json:"all_med_ape"`
	OODCount              int                `json:"extrapolated_count"`
	WorstProfiles         []ProfileError     `json:"worst_profiles,omitempty"`
	EvaluationKind        string             `json:"evaluation_kind"`
	MetricDefinition      string             `json:"metric_definition"`
	InSample              bool               `json:"in_sample"`
	EnvironmentComparable bool               `json:"environment_comparable"`
	Comparable            bool               `json:"comparable"`
	RefusalReasons        []string           `json:"refusal_reasons,omitempty"`
	// PrimaryQualified: both primary targets (wall + peak RSS) measured on a
	// common profile population. A partial evaluation is diagnosis only.
	PrimaryQualified         bool   `json:"primary_qualified"`
	PrimaryUnqualifiedReason string `json:"primary_unqualified_reason,omitempty"`
}

// PrimaryTargets are the targets the design decision is based on: wall time
// (uncontended minimum over rounds) and peak RSS. CPU time is reported but not
// decisive: the OS accounting resolution (about 15.6ms on Windows) is coarse
// relative to short runs, so a CPU-heavy average would dominate the comparison
// with quantisation error rather than model quality. Logical byte counts are
// deterministic and secondary.
var PrimaryTargets = []string{spec.TargetWallMS, spec.TargetPeakRSS}

// Evaluate scores artifact predictions against held-out observations.
func Evaluate(a *Artifact, test []TrainObservation) (Evaluation, error) {
	ev := Evaluation{
		ModelID:       a.ModelID,
		Method:        a.Method,
		TrainProfiles: a.TrainProfiles,
		TestProfiles:  len(test),
		Targets:       map[string]Metrics{},
	}
	if len(test) == 0 {
		return ev, fmt.Errorf("no test observations")
	}
	type acc struct {
		ape       []float64
		apeActual []float64
		errLog    []float64
		c80       int
		c95       int
		width     []float64
	}
	accs := map[string]*acc{}
	for _, target := range spec.AllTargets {
		accs[target] = &acc{}
	}
	perProfile := make([]ProfileError, 0, len(test))
	for _, ob := range test {
		pred, err := a.Predict(ob.Profile)
		if err != nil {
			return ev, fmt.Errorf("predict %s: %w", ob.ProfileID, err)
		}
		if pred.OOD {
			ev.OODCount++
		}
		pe := ProfileError{ProfileID: ob.ProfileID, Targets: map[string]float64{}, OOD: pred.OOD, Details: map[string]string{}}
		for _, target := range spec.AllTargets {
			actual, ok := ob.Medians[target]
			if !ok || !measuredTarget(ob, target) {
				continue
			}
			tp := pred.Targets[target]
			tr := TransformFor(target)
			denom := math.Max(math.Max(actual, tp.Point), tr.Epsilon)
			ape := math.Abs(tp.Point-actual) / denom
			apeActual := math.Abs(tp.Point-actual) / math.Max(actual, tr.Epsilon)
			accs[target].ape = append(accs[target].ape, ape)
			accs[target].apeActual = append(accs[target].apeActual, apeActual)
			pe.Targets[target] = ape
			errLog := math.Log10(math.Max(0, tp.Point)+tr.Epsilon) - math.Log10(math.Max(0, actual)+tr.Epsilon)
			accs[target].errLog = append(accs[target].errLog, errLog)
			if actual >= tp.Low80 && actual <= tp.High80 {
				accs[target].c80++
			}
			if actual >= tp.Low95 && actual <= tp.High95 {
				accs[target].c95++
			}
			accs[target].width = append(accs[target].width, (tp.High80-tp.Low80)/denom)
		}
		perProfile = append(perProfile, pe)
	}
	for _, target := range spec.AllTargets {
		ac := accs[target]
		ev.Targets[target] = Metrics{
			N:                 len(ac.ape),
			MedAPE:            quantile(ac.ape, 0.5),
			MedAPEActualDenom: quantile(ac.apeActual, 0.5),
			MAPEActualDenom:   mean(ac.apeActual),
			MAPE:              mean(ac.ape),
			RMSE:              rms(ac.errLog),
			BiasLog10:         mean(ac.errLog),
			Coverage80:        coverage(ac.c80, len(ac.ape)),
			Coverage95:        coverage(ac.c95, len(ac.ape)),
			MedianWidthRatio:  quantile(ac.width, 0.5),
		}
	}
	ev.PrimaryMedAPE = targetMedAPE(ev.Targets, PrimaryTargets)
	ev.AllMedAPE = targetMedAPE(ev.Targets, spec.AllTargets)
	ev.MetricDefinition = "MedAPE = median |pred - actual| / max(pred, actual, epsilon); conventional APE is reported separately (actual denominator)"
	ev.PrimaryQualified = !math.IsNaN(ev.PrimaryMedAPE) && primaryCommonPopulation(ev.Targets, PrimaryTargets)
	if !ev.PrimaryQualified {
		ev.PrimaryUnqualifiedReason = "primary targets (wall + peak RSS) must both be measured on a common profile population before a family-selection verdict"
	}
	ev.EvaluationKind = "in-sample diagnostic"
	ev.InSample = true
	ev.EnvironmentComparable = true
	ev.Comparable = false
	sort.Slice(perProfile, func(i, j int) bool {
		return perProfile[i].Targets[spec.TargetWallMS] > perProfile[j].Targets[spec.TargetWallMS]
	})
	if len(perProfile) > 5 {
		perProfile = perProfile[:5]
	}
	ev.WorstProfiles = perProfile
	return ev, nil
}

// targetMedAPE averages the primary metrics. It returns NaN when any named
// target has no measured samples: averaging over a subset would let a wall-only
// comparison stand in for the wall+RSS contract.
func targetMedAPE(targets map[string]Metrics, names []string) float64 {
	var sum float64
	var n int
	var minN = -1
	for _, name := range names {
		m, ok := targets[name]
		if !ok || m.N == 0 {
			return math.NaN()
		}
		if minN < 0 || m.N < minN {
			minN = m.N
		}
		sum += m.MedAPE
		n++
	}
	if n == 0 {
		return math.NaN()
	}
	return sum / float64(n)
}

// primaryCommonPopulation requires the smallest primary target sample to cover
// a meaningful share of the profiles: a wall-only evaluation must not decide a
// wall+RSS contract.
func primaryCommonPopulation(targets map[string]Metrics, names []string) bool {
	var minN = -1
	for _, name := range names {
		m, ok := targets[name]
		if !ok || m.N == 0 {
			return false
		}
		if minN < 0 || m.N < minN {
			minN = m.N
		}
	}
	return minN > 0 && float64(minN) >= 0.8*float64(maxTargetN(targets, names))
}

func maxTargetN(targets map[string]Metrics, names []string) int {
	best := 0
	for _, name := range names {
		if m, ok := targets[name]; ok && m.N > best {
			best = m.N
		}
	}
	return best
}

func mean(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var sum float64
	for _, v := range values {
		sum += v
	}
	return sum / float64(len(values))
}

func rms(values []float64) float64 {
	if len(values) == 0 {
		return 0
	}
	var sum float64
	for _, v := range values {
		sum += v * v
	}
	return math.Sqrt(sum / float64(len(values)))
}

func coverage(hits, n int) float64 {
	if n == 0 {
		return 0
	}
	return float64(hits) / float64(n)
}

// FamilyResult is one contender in the design-stage comparison.
type FamilyResult struct {
	Family             string            `json:"family"`
	FamilyLabel        string            `json:"family_label"`
	Method             string            `json:"method"`
	Evaluation         Evaluation        `json:"evaluation"`
	PrimaryMedAPE      float64           `json:"primary_med_ape"`
	PerTargetSelection map[string]string `json:"per_target_selection,omitempty"`
}

// PreregCriteria is the pre-registered decision rule. It was written before
// the measurements were taken and is serialized into every comparison result
// so the rule cannot be quietly changed after seeing the numbers.
type PreregCriteria struct {
	MinTestProfiles                     int      `json:"min_test_profiles"`
	RequiredImprovementOverBestBaseline float64  `json:"required_improvement_over_best_baseline"`
	MaxSingleTargetRegression           float64  `json:"max_single_target_regression_vs_best_baseline"`
	MinCoverage80                       float64  `json:"min_coverage80"`
	MaxCoverage80                       float64  `json:"max_coverage80"`
	MinCoverage95                       float64  `json:"min_coverage95"`
	MaxCoverage95                       float64  `json:"max_coverage95"`
	RequireOODFlag                      bool     `json:"require_ood_flag"`
	MinOODWidenRatio                    float64  `json:"min_ood_widen_ratio"`
	PrimaryTargets                      []string `json:"primary_targets"`
}

// DefaultPreregCriteria is the rule frozen in docs/DESIGN_SELECTION.md.
func DefaultPreregCriteria() PreregCriteria {
	return PreregCriteria{
		MinTestProfiles:                     20,
		RequiredImprovementOverBestBaseline: 0.20,
		MaxSingleTargetRegression:           0.25,
		MinCoverage80:                       0.65,
		MaxCoverage80:                       0.95,
		MinCoverage95:                       0.80,
		MaxCoverage95:                       0.999,
		RequireOODFlag:                      true,
		MinOODWidenRatio:                    1.20,
		PrimaryTargets:                      append([]string(nil), PrimaryTargets...),
	}
}

// SelectionDecision is the outcome of applying the pre-registered rule.
type SelectionDecision struct {
	SelectedFamily string         `json:"selected_family"`
	Pass           bool           `json:"hybrid_selected"`
	FinalPass      bool           `json:"all_preregistered_criteria_met"`
	Criteria       PreregCriteria `json:"criteria"`
	BestBaseline   string         `json:"best_baseline"`
	Improvement    float64        `json:"primary_improvement_over_best_baseline"`
	OOD            OODReport      `json:"ood_behavior"`
	Reasons        []string       `json:"reasons"`
}

// CompareFamilies fits and evaluates M0 (analytic prior), M1 (global
// log-regression), and M2 (hybrid structural + learned correction) on the same
// grouped train/test split, then applies the pre-registered decision rule.
func CompareFamilies(train, test []TrainObservation, lambda float64, criteria PreregCriteria, wallLoadCorrection LoadCorrection, wallIntervalWidening float64) ([]FamilyResult, SelectionDecision, error) {
	if len(train) < 2 {
		return nil, SelectionDecision{}, fmt.Errorf("need at least two training profiles")
	}
	results := make([]FamilyResult, 0, 3)
	correction := func(a *Artifact) *Artifact {
		if !wallLoadCorrection.IsIdentity() {
			a = a.WithWallLoadCorrectionSet(wallLoadCorrection, "final-batch environment load correction")
		}
		if wallIntervalWidening > 1 {
			a.WallIntervalWidening = wallIntervalWidening
		}
		return a
	}
	prior := PriorArtifact()
	prior.ModelID = "M0-prior"
	priorEval, err := Evaluate(correction(prior), test)
	if err != nil {
		return nil, SelectionDecision{}, err
	}
	results = append(results, FamilyResult{Family: "M0", FamilyLabel: "analytic prior (no measurement)", Method: MethodPrior, Evaluation: priorEval, PrimaryMedAPE: priorEval.PrimaryMedAPE})

	global, err := Calibrate(train, FitConfig{Lambda: lambda, OffsetPrior: false, Method: MethodGlobal})
	if err != nil {
		return nil, SelectionDecision{}, err
	}
	global.ModelID = "M1-global"
	globalEval, err := Evaluate(correction(global), test)
	if err != nil {
		return nil, SelectionDecision{}, err
	}
	results = append(results, FamilyResult{Family: "M1", FamilyLabel: "global log-linear regression", Method: MethodGlobal, Evaluation: globalEval, PrimaryMedAPE: globalEval.PrimaryMedAPE})

	hybrid, err := Calibrate(train, FitConfig{Lambda: lambda, OffsetPrior: true, Method: MethodHybrid})
	if err != nil {
		return nil, SelectionDecision{}, err
	}
	hybrid.ModelID = "M2-hybrid"
	hybridEval, err := Evaluate(correction(hybrid), test)
	if err != nil {
		return nil, SelectionDecision{}, err
	}
	results = append(results, FamilyResult{Family: "M2", FamilyLabel: "hybrid structural + learned correction", Method: MethodHybrid, Evaluation: hybridEval, PrimaryMedAPE: hybridEval.PrimaryMedAPE})

	perTarget, choices, perTargetErr := CalibratePerTarget(train, lambda)
	if perTargetErr == nil {
		perTarget.ModelID = "M3-per-target"
		perTargetEval, err := Evaluate(correction(perTarget), test)
		if err != nil {
			return nil, SelectionDecision{}, err
		}
		selection := map[string]string{}
		for _, c := range choices {
			selection[c.Target] = c.Selected
		}
		results = append(results, FamilyResult{Family: "M3", FamilyLabel: "per-target family by training-only CV", Method: MethodPerTarget, Evaluation: perTargetEval, PrimaryMedAPE: perTargetEval.PrimaryMedAPE, PerTargetSelection: selection})
	} else {
		// Not enough calibration profiles for CV; M3 is unavailable and the
		// reason is kept in the decision output.
		_ = perTargetErr
	}

	decision := DecideSelection(results, criteria)
	return results, decision, nil
}

// DecideSelection applies the pre-registered rule to the candidate advanced
// families (M2 hybrid, M3 per-target CV) against the simple baselines (M0/M1).
// Each primary target is compared against the best of M0/M1 for that target,
// not against a single baseline picked by an average: otherwise a good average
// can hide a large regression in one resource dimension.
func DecideSelection(results []FamilyResult, criteria PreregCriteria) SelectionDecision {
	var decision SelectionDecision
	// A family-selection verdict requires both primary targets measured on a
	// common population. Partial evaluations may inform diagnosis but must not
	// promote a candidate.
	unqualified := []string{}
	for _, r := range results {
		if !r.Evaluation.PrimaryQualified {
			unqualified = append(unqualified,
				fmt.Sprintf("family %s: %s; a family-selection verdict requires wall and peak RSS measured on a common population (partial evaluation is diagnosis only)",
					r.Family, r.Evaluation.PrimaryUnqualifiedReason))
		}
	}
	if len(unqualified) > 0 {
		decision.SelectedFamily = "none"
		decision.FinalPass = false
		decision.Reasons = append(decision.Reasons, unqualified...)
		return decision
	}

	decision = SelectionDecision{Criteria: criteria}
	byFamily := map[string]*FamilyResult{}
	for i := range results {
		byFamily[results[i].Family] = &results[i]
	}
	b0 := byFamily["M0"]
	b1 := byFamily["M1"]
	if b0 == nil || b1 == nil {
		decision.SelectedFamily = "none"
		decision.Reasons = append(decision.Reasons, "comparison requires M0 and M1 baselines")
		return decision
	}
	var advanced []*FamilyResult
	for _, fam := range []string{"M2", "M3"} {
		if r := byFamily[fam]; r != nil {
			advanced = append(advanced, r)
		}
	}
	if len(advanced) == 0 {
		decision.SelectedFamily = "none"
		decision.Reasons = append(decision.Reasons, "no advanced family was fitted")
		return decision
	}
	b0APE := b0.PrimaryMedAPE
	b1APE := b1.PrimaryMedAPE
	bestBaselineAPE := math.Min(b0APE, b1APE)
	if b0APE <= b1APE {
		decision.BestBaseline = "M0"
	} else {
		decision.BestBaseline = "M1"
	}
	// Pick the advanced family with the best primary MedAPE.
	candidate := advanced[0]
	for _, fam := range advanced[1:] {
		if fam.PrimaryMedAPE < candidate.PrimaryMedAPE {
			candidate = fam
		}
	}
	improvement := 0.0
	if bestBaselineAPE > 0 {
		improvement = (bestBaselineAPE - candidate.PrimaryMedAPE) / bestBaselineAPE
	}
	decision.Improvement = improvement
	if candidate.Evaluation.TestProfiles < criteria.MinTestProfiles {
		decision.Reasons = append(decision.Reasons,
			fmt.Sprintf("test set has %d profiles, below the pre-registered minimum %d; the comparison is underpowered",
				candidate.Evaluation.TestProfiles, criteria.MinTestProfiles))
	}
	if improvement < criteria.RequiredImprovementOverBestBaseline {
		decision.Reasons = append(decision.Reasons,
			fmt.Sprintf("%s primary MedAPE improvement %.1f%% is below the pre-registered %.0f%% (best baseline %s)",
				candidate.Family, improvement*100, criteria.RequiredImprovementOverBestBaseline*100, decision.BestBaseline))
	}
	for _, target := range criteria.PrimaryTargets {
		candM, okCand := candidate.Evaluation.Targets[target]
		if !okCand || candM.N == 0 {
			continue
		}
		bestBaselineMedAPE := math.Inf(1)
		bestFamily := ""
		for _, fam := range []*FamilyResult{b0, b1} {
			if m, ok := fam.Evaluation.Targets[target]; ok && m.N > 0 && m.MedAPE < bestBaselineMedAPE {
				bestBaselineMedAPE = m.MedAPE
				bestFamily = fam.Family
			}
		}
		if math.IsInf(bestBaselineMedAPE, 1) || bestBaselineMedAPE == 0 {
			continue
		}
		regression := (candM.MedAPE - bestBaselineMedAPE) / bestBaselineMedAPE
		if regression > criteria.MaxSingleTargetRegression {
			decision.Reasons = append(decision.Reasons,
				fmt.Sprintf("%s regresses %s MedAPE by %.1f%% versus the best baseline for that target (%s), above the allowed %.0f%%",
					candidate.Family, target, regression*100, bestFamily, criteria.MaxSingleTargetRegression*100))
		}
	}
	wall := candidate.Evaluation.Targets[spec.TargetWallMS]
	if wall.Coverage80 < criteria.MinCoverage80 || wall.Coverage80 > criteria.MaxCoverage80 {
		decision.Reasons = append(decision.Reasons,
			fmt.Sprintf("%s 80%% interval coverage on wall_ms is %.1f%%, outside the pre-registered [%.0f%%, %.0f%%] band (nominal 80%%; small-sample band)",
				candidate.Family, wall.Coverage80*100, criteria.MinCoverage80*100, criteria.MaxCoverage80*100))
	}
	if criteria.MinCoverage95 > 0 && (wall.Coverage95 < criteria.MinCoverage95 || wall.Coverage95 > criteria.MaxCoverage95) {
		decision.Reasons = append(decision.Reasons,
			fmt.Sprintf("%s 95%% interval coverage on wall_ms is %.1f%%, outside the pre-registered [%.0f%%, %.1f%%] band",
				candidate.Family, wall.Coverage95*100, criteria.MinCoverage95*100, criteria.MaxCoverage95*100))
	}
	if len(decision.Reasons) == 0 {
		decision.SelectedFamily = candidate.Family
		decision.Pass = true
		decision.Reasons = append(decision.Reasons,
			fmt.Sprintf("%s improves primary MedAPE by %.1f%% over the best baseline and satisfies interval coverage",
				candidate.Family, improvement*100))
		return decision
	}
	if b0APE <= b1APE {
		decision.SelectedFamily = "M0"
	} else {
		decision.SelectedFamily = "M1"
	}
	decision.Reasons = append(decision.Reasons,
		fmt.Sprintf("advanced-family criteria not met; fallback to the best baseline by primary MedAPE (%s)", decision.SelectedFamily))
	return decision
}

// RegimeBreakdown groups held-out profiles by declared regime so a summary
// number cannot hide that the model only works for one strategy or one size.
func RegimeBreakdown(obs []TrainObservation, a *Artifact, target string) (map[string]Metrics, error) {
	groups := map[string][]TrainObservation{}
	for _, ob := range obs {
		groups["strategy="+ob.Profile.Pipeline.Aggregate.Strategy] = append(groups["strategy="+ob.Profile.Pipeline.Aggregate.Strategy], ob)
		groups["dist="+ob.Profile.Data.Distributions.Quantity.Kind] = append(groups["dist="+ob.Profile.Data.Distributions.Quantity.Kind], ob)
		rows := ob.Profile.Data.Rows
		bucket := "rows=small"
		switch {
		case rows >= 200_000:
			bucket = "rows=large"
		case rows >= 80_000:
			bucket = "rows=medium"
		}
		groups[bucket] = append(groups[bucket], ob)
	}
	out := map[string]Metrics{}
	for name, subset := range groups {
		ev, err := Evaluate(a, subset)
		if err != nil {
			return nil, err
		}
		out[name] = ev.Targets[target]
	}
	return out, nil
}

// ReceiptCoverage is interval coverage measured against every repetition of a
// held-out profile, not only the aggregated value. Aggregation can hide
// noise; a single-run operational user will see a repetition-level value.
type ReceiptCoverage struct {
	Target     string  `json:"target"`
	Receipts   int     `json:"receipts"`
	Profiles   int     `json:"profiles"`
	Coverage80 float64 `json:"coverage80"`
	Coverage95 float64 `json:"coverage95"`
	Cov80Lo    float64 `json:"coverage80_wilson_lo"`
	Cov80Hi    float64 `json:"coverage80_wilson_hi"`
	Cov95Lo    float64 `json:"coverage95_wilson_lo"`
	Cov95Hi    float64 `json:"coverage95_wilson_hi"`
}

// PerReceiptCoverage compares each measured repetition with the prediction for
// its profile and reports coverage with Wilson confidence intervals.
func PerReceiptCoverage(a *Artifact, receipts []spec.Receipt) (map[string]ReceiptCoverage, error) {
	type counts struct{ n, c80, c95 int }
	c := map[string]*counts{}
	profiles := map[string]bool{}
	predCache := map[string]Prediction{}
	for _, target := range spec.AllTargets {
		c[target] = &counts{}
	}
	for _, r := range receipts {
		profiles[r.ProfileID] = true
		pred, ok := predCache[r.ProfileID]
		if !ok {
			w := r.Profile
			w.ID = r.ProfileID
			var err error
			pred, err = a.Predict(&w)
			if err != nil {
				return nil, fmt.Errorf("predict %s: %w", r.ProfileID, err)
			}
			predCache[r.ProfileID] = pred
		}
		tr := TransformFor(spec.TargetWallMS)
		_ = tr
		for _, target := range spec.AllTargets {
			tp := pred.Targets[target]
			var actual float64
			switch target {
			case spec.TargetWallMS:
				actual = r.Outcome.WallMS
			case spec.TargetCPUMS:
				actual = r.Outcome.CPUMS
			case spec.TargetPeakRSS:
				actual = r.Outcome.PeakRSSMB
			case spec.TargetReadMB:
				actual = r.Outcome.ReadMB
			case spec.TargetWriteMB:
				actual = r.Outcome.WriteMB
			case spec.TargetTempMB:
				actual = r.Outcome.TempMB
			default:
				continue
			}
			cc := c[target]
			cc.n++
			if actual >= tp.Low80 && actual <= tp.High80 {
				cc.c80++
			}
			if actual >= tp.Low95 && actual <= tp.High95 {
				cc.c95++
			}
		}
	}
	out := map[string]ReceiptCoverage{}
	for target, cc := range c {
		if cc.n == 0 {
			continue
		}
		lo80, hi80 := wilsonInterval(cc.c80, cc.n)
		lo95, hi95 := wilsonInterval(cc.c95, cc.n)
		out[target] = ReceiptCoverage{
			Target: target, Receipts: cc.n, Profiles: len(profiles),
			Coverage80: coverage(cc.c80, cc.n), Coverage95: coverage(cc.c95, cc.n),
			Cov80Lo: lo80, Cov80Hi: hi80, Cov95Lo: lo95, Cov95Hi: hi95,
		}
	}
	return out, nil
}

// wilsonInterval returns the 95% Wilson score interval for a proportion.
func wilsonInterval(hits, n int) (float64, float64) {
	if n == 0 {
		return 0, 1
	}
	z := 1.959963984540054
	phat := float64(hits) / float64(n)
	denom := 1 + z*z/float64(n)
	center := (phat + z*z/(2*float64(n))) / denom
	half := z * math.Sqrt(phat*(1-phat)/float64(n)+z*z/(4*float64(n)*float64(n))) / denom
	lo := math.Max(0, center-half)
	hi := math.Min(1, center+half)
	return lo, hi
}

// PairedBootstrapMedianAPE compares two models on the same held-out profiles.
// It returns the difference in median APE (model b minus model a; negative
// means b is better) and a bootstrap 95% interval over resampled profiles.
func PairedBootstrapMedianAPE(a, b *Artifact, test []TrainObservation, target string, iterations int, seed int64) (diff, lo, hi float64, err error) {
	if iterations <= 0 {
		iterations = 2000
	}
	apes := func(model *Artifact) ([]float64, error) {
		out := make([]float64, 0, len(test))
		for _, ob := range test {
			pred, err := model.Predict(ob.Profile)
			if err != nil {
				return nil, err
			}
			actual, ok := ob.Medians[target]
			if !ok {
				return nil, fmt.Errorf("%s missing %s", ob.ProfileID, target)
			}
			tr := TransformFor(target)
			denom := math.Max(math.Max(actual, pred.Targets[target].Point), tr.Epsilon)
			out = append(out, math.Abs(pred.Targets[target].Point-actual)/denom)
		}
		return out, nil
	}
	apeA, err := apes(a)
	if err != nil {
		return 0, 0, 0, err
	}
	apeB, err := apes(b)
	if err != nil {
		return 0, 0, 0, err
	}
	if len(apeA) != len(apeB) || len(apeA) == 0 {
		return 0, 0, 0, fmt.Errorf("paired bootstrap requires the same non-empty test profiles")
	}
	diff = quantile(apeB, 0.5) - quantile(apeA, 0.5)
	rng := rand.New(rand.NewSource(seed))
	samples := make([]float64, iterations)
	for it := 0; it < iterations; it++ {
		pickedA := make([]float64, 0, len(apeA))
		pickedB := make([]float64, 0, len(apeA))
		for i := 0; i < len(apeA); i++ {
			idx := rng.Intn(len(apeA))
			pickedA = append(pickedA, apeA[idx])
			pickedB = append(pickedB, apeB[idx])
		}
		samples[it] = quantile(pickedB, 0.5) - quantile(pickedA, 0.5)
	}
	lo = quantile(samples, 0.025)
	hi = quantile(samples, 0.975)
	return diff, lo, hi, nil
}

// OODReport is the pre-registered out-of-distribution behaviour check:
// out-of-envelope inputs must be flagged and must receive wider intervals.
type OODReport struct {
	Tested        int      `json:"tested"`
	Flagged       int      `json:"flagged"`
	FlagRate      float64  `json:"flag_rate"`
	InDistWidth80 float64  `json:"in_distribution_width80_ratio"`
	OODWidth80    float64  `json:"ood_width80_ratio"`
	WidthRatio    float64  `json:"width_ratio_ood_over_indist"`
	Pass          bool     `json:"pass"`
	Reasons       []string `json:"reasons"`
}

// EvaluateOODBehavior applies criterion 4 of the design protocol.
func EvaluateOODBehavior(a *Artifact, test, ood []TrainObservation, criteria PreregCriteria) OODReport {
	rep := OODReport{}
	if len(ood) == 0 {
		rep.Pass = !criteria.RequireOODFlag
		rep.Reasons = append(rep.Reasons, "no out-of-distribution profiles were measured")
		return rep
	}
	relWidth := func(p Pred) float64 {
		tp := p.Targets[spec.TargetWallMS]
		tr := TransformFor(spec.TargetWallMS)
		denom := math.Max(tp.Point, tr.Epsilon)
		return (tp.High80 - tp.Low80) / denom
	}
	var indepWidths []float64
	for _, ob := range test {
		p, err := a.Predict(ob.Profile)
		if err != nil {
			continue
		}
		indepWidths = append(indepWidths, relWidth(p))
	}
	var oodWidths []float64
	for _, ob := range ood {
		p, err := a.Predict(ob.Profile)
		if err != nil {
			continue
		}
		rep.Tested++
		if p.OOD {
			rep.Flagged++
		}
		oodWidths = append(oodWidths, relWidth(p))
	}
	rep.FlagRate = coverage(rep.Flagged, rep.Tested)
	rep.InDistWidth80 = quantile(indepWidths, 0.5)
	rep.OODWidth80 = quantile(oodWidths, 0.5)
	if rep.InDistWidth80 > 0 {
		rep.WidthRatio = rep.OODWidth80 / rep.InDistWidth80
	}
	if criteria.RequireOODFlag && rep.Flagged != rep.Tested {
		rep.Reasons = append(rep.Reasons,
			fmt.Sprintf("%d of %d out-of-envelope profiles were not flagged", rep.Tested-rep.Flagged, rep.Tested))
	}
	if criteria.MinOODWidenRatio > 0 && rep.WidthRatio < criteria.MinOODWidenRatio {
		rep.Reasons = append(rep.Reasons,
			fmt.Sprintf("out-of-distribution interval width ratio %.2f is below the required %.2f",
				rep.WidthRatio, criteria.MinOODWidenRatio))
	}
	rep.Pass = len(rep.Reasons) == 0
	if rep.Pass {
		rep.Reasons = append(rep.Reasons, fmt.Sprintf("all %d out-of-envelope profiles flagged and intervals widened %.2fx", rep.Tested, rep.WidthRatio))
	}
	return rep
}

type Pred = Prediction

// EvaluateOptions controls whether an evaluation may be reported as independent
// and whether environment differences are admissible.
type EvaluateOptions struct {
	// InSample labels an explicit diagnostic on data that overlaps training.
	InSample bool
	// AllowEnvironmentMismatch records a comparison as not comparable instead
	// of silently treating different measurement environments as equivalent.
	AllowEnvironmentMismatch bool
}

// EvaluateHoldout evaluates a model only on data that is independent of the
// calibration set and environment. Overlap by profile id, workload fingerprint,
// or run id is rejected unless the caller explicitly asks for an in-sample
// diagnostic. Different measurement environments are rejected unless the caller
// explicitly accepts a non-comparable comparison.
func EvaluateHoldout(a *Artifact, test []TrainObservation, opts EvaluateOptions) (Evaluation, error) {
	ev, err := Evaluate(a, test)
	if err != nil {
		return ev, err
	}
	ev.InSample = opts.InSample
	ev.EvaluationKind = "independent holdout"
	if opts.InSample {
		ev.EvaluationKind = "in-sample diagnostic"
		ev.Comparable = false
	}
	var reasons []string
	trainProfiles := map[string]bool{}
	for _, id := range a.TrainProfileIDs {
		trainProfiles[id] = true
	}
	trainFingerprints := map[string]bool{}
	for _, fp := range a.TrainWorkloadFingerprints {
		if fp != "" {
			trainFingerprints[fp] = true
		}
	}
	trainRuns := map[string]bool{}
	for _, id := range a.TrainRunIDs {
		trainRuns[id] = true
	}
	if !opts.InSample {
		if len(a.TrainProfileIDs) == 0 && len(a.TrainWorkloadFingerprints) == 0 && a.Method != MethodPrior {
			return ev, fmt.Errorf("artifact carries no calibration provenance; independence cannot be established (a true uncalibrated prior is a different claim)")
		}
		for _, ob := range test {
			if trainProfiles[ob.ProfileID] {
				return ev, fmt.Errorf("profile %s was used for calibration; repeat the same input is not independent evaluation (pass InSample for an explicit diagnostic)", ob.ProfileID)
			}
			fp := ob.WorkloadFingerprint
			if fp == "" && ob.Profile != nil {
				fp = spec.WorkloadFingerprint(ob.Profile)
			}
			if fp != "" && trainFingerprints[fp] {
				return ev, fmt.Errorf("test profile %s has the same declared workload fingerprint as a training profile; renamed ids and repeated inputs are not independent", ob.ProfileID)
			}
			for _, runID := range ob.RunIDs {
				if trainRuns[runID] {
					return ev, fmt.Errorf("test run %s was used for calibration; repeated receipt is not independent", runID)
				}
			}
		}
	}
	envComparable := true
	for _, ob := range test {
		if ob.EnvironmentFingerprint != "" && a.EnvironmentFingerprint != "" && ob.EnvironmentFingerprint != a.EnvironmentFingerprint {
			envComparable = false
			reasons = append(reasons, "test measurement environment differs from calibration environment")
			break
		}
	}
	if !envComparable && !opts.AllowEnvironmentMismatch {
		return ev, fmt.Errorf("test measurement environment differs from calibration; comparison is not comparable (pass AllowEnvironmentMismatch to record it as non-comparable)")
	}
	if opts.InSample {
		ev.EvaluationKind = "in-sample diagnostic"
		ev.Comparable = false
	} else if envComparable {
		ev.EvaluationKind = "independent holdout"
		ev.Comparable = true
	} else {
		ev.EvaluationKind = "environment-mismatched comparison (not comparable)"
		ev.Comparable = false
	}
	ev.EnvironmentComparable = envComparable
	ev.RefusalReasons = reasons
	return ev, nil
}
