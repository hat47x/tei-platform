package forecast

import (
	"fmt"
	"math"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// StepEval is one evaluation step in the continuous-improvement chain.
type StepEval struct {
	ModelLabel     string         `json:"model_label"`
	TrainProfiles  int            `json:"train_profiles"`
	TestBatch      string         `json:"test_batch"`
	LoadCorrection LoadCorrection `json:"wall_load_correction"`
	Evaluation     Evaluation     `json:"evaluation"`
}

// ImprovementReport records the effect of measuring more profiles and
// re-calibrating between batches. It deliberately evaluates only future
// batches, never the batch a model was trained on.
type ImprovementReport struct {
	Lambda               float64          `json:"lambda"`
	SelectedFamily       string           `json:"selected_family"`
	BatchLoadCorrections []LoadCorrection `json:"batch_load_corrections,omitempty"`
	Steps                []StepEval       `json:"steps"`
	Claims               []Claim          `json:"claims"`
	Caveats              []string         `json:"caveats"`
	BatchSizes           map[string]int   `json:"batch_sizes"`
}

// Claim is a sentence that the report is willing to defend. A claim is only
// emitted when the paired bootstrap interval excludes "no improvement" and the
// relevant interval coverage is inside the pre-registered band.
type Claim struct {
	Text          string     `json:"text"`
	Value         float64    `json:"improvement_fraction_of_primary_med_ape"`
	DeltaAPE      float64    `json:"wall_median_ape_delta_negative_is_better"`
	DeltaCI       [2]float64 `json:"wall_median_ape_delta_ci95"`
	Coverage80    float64    `json:"test_batch_wall_coverage80"`
	Support       string     `json:"support"`
	StatisticalOK bool       `json:"paired_bootstrap_excludes_zero_improvement"`
}

// ImprovementChain trains on the first batch with the selected model family,
// evaluates on the next batch, then adds that batch to the calibration set and
// evaluates on the following one, and so on. A batch is never used to evaluate
// the model that was fit after seeing it.
func ImprovementChain(batches [][]TrainObservation, cfg FitConfig, criteria PreregCriteria, noiseWallCV float64, batchLoadCorrections []LoadCorrection) (*ImprovementReport, error) {
	if len(batches) < 2 {
		return nil, fmt.Errorf("at least two batches are required")
	}
	for i := 0; i < len(batches); i++ {
		if len(batches[i]) == 0 {
			return nil, fmt.Errorf("batch %d is empty", i+1)
		}
		for j := i + 1; j < len(batches); j++ {
			if overlap(batches[i], batches[j]) {
				return nil, fmt.Errorf("batches %d and %d overlap on profile ids; future-batch evaluation would leak", i+1, j+1)
			}
		}
	}
	familyLabel := "M2-hybrid"
	switch {
	case cfg.Method == MethodPerTarget:
		familyLabel = "M3-per-target"
	case !cfg.OffsetPrior:
		familyLabel = "M1-global"
	}
	report := &ImprovementReport{Lambda: cfg.Lambda, SelectedFamily: familyLabel}
	report.BatchSizes = map[string]int{}
	for i, batch := range batches {
		report.BatchSizes[fmt.Sprintf("batch%d", i+1)] = len(batch)
	}
	report.Caveats = append(report.Caveats,
		fmt.Sprintf("within-profile wall-time coefficient of variation during measurement was %.1f%%; improvements smaller than the noise floor cannot be distinguished from measurement noise", noiseWallCV*100))
	prior := PriorArtifact()
	prior.ModelID = "M0-prior"

	fits := map[int]*Artifact{}
	var cumulative []TrainObservation
	for i, batch := range batches {
		cumulative = append(cumulative, batch...)
		if i == len(batches)-1 {
			break // the last batch is evaluation-only
		}
		var a *Artifact
		var err error
		if cfg.Method == MethodPerTarget {
			a, _, err = CalibratePerTarget(cumulative, cfg.Lambda)
		} else {
			a, err = Calibrate(cumulative, cfg)
		}
		if err != nil {
			return nil, err
		}
		a.ModelID = fmt.Sprintf("v%d-%s-%dbatches", i+1, familyLabel, i+1)
		a.TrainProfiles = len(cumulative)
		fits[i+1] = a
	}
	correctionFor := func(batchIndex int) LoadCorrection {
		if batchIndex < len(batchLoadCorrections) {
			return batchLoadCorrections[batchIndex]
		}
		return LoadCorrection{Global: 1}
	}
	for i := 0; i < len(batches); i++ {
		report.BatchLoadCorrections = append(report.BatchLoadCorrections, correctionFor(i))
	}
	corrected := func(model *Artifact, batchIndex int) *Artifact {
		correction := correctionFor(batchIndex)
		if correction.IsIdentity() {
			return model
		}
		return model.WithWallLoadCorrectionSet(correction, fmt.Sprintf("measured environment load correction for batch%d", batchIndex+1))
	}
	add := func(label string, model *Artifact, batchIndex int) Evaluation {
		target := corrected(model, batchIndex)
		ev, err := Evaluate(target, batches[batchIndex])
		if err != nil {
			return Evaluation{}
		}
		correction := correctionFor(batchIndex)
		report.Steps = append(report.Steps, StepEval{
			ModelLabel: label, TrainProfiles: model.TrainProfiles,
			TestBatch: fmt.Sprintf("batch%d", batchIndex+1), LoadCorrection: correction, Evaluation: ev,
		})
		return ev
	}
	priorEvals := map[int]Evaluation{}
	fittedEvals := map[int]Evaluation{}
	for i := 1; i < len(batches); i++ {
		priorEvals[i] = add("M0-prior", prior, i)
		fittedEvals[i] = add(fmt.Sprintf("v%d-%s-%dbatches", i, familyLabel, i), fits[i], i)
	}

	makeClaim := func(prefix string, before FamilyResultLike, after Evaluation, modelA, modelB *Artifact, batchIndex int) {
		improvement := improvementPercent(before.PrimaryMedAPE(), after.PrimaryMedAPE)
		modelACorrected := corrected(modelA, batchIndex)
		modelBCorrected := corrected(modelB, batchIndex)
		delta, lo, hi, bootErr := PairedBootstrapMedianAPE(modelACorrected, modelBCorrected, batches[batchIndex], spec.TargetWallMS, 2000, 20261209)
		statOK := bootErr == nil && hi < 0
		wallCov := after.Targets[spec.TargetWallMS].Coverage80
		covOK := wallCov >= criteria.MinCoverage80 && wallCov <= criteria.MaxCoverage80
		claimText := fmt.Sprintf(prefix, before.PrimaryMedAPE()*100, after.PrimaryMedAPE*100)
		if improvement > 0 && statOK && covOK {
			report.Claims = append(report.Claims, Claim{
				Text: claimText, Value: improvement / 100, DeltaAPE: delta,
				DeltaCI: [2]float64{lo, hi}, Coverage80: wallCov,
				Support: fmt.Sprintf("future-batch evaluation: batch%d", batchIndex+1), StatisticalOK: statOK,
			})
			return
		}
		reasons := []string{}
		if improvement <= 0 {
			reasons = append(reasons, "no primary MedAPE improvement")
		}
		if !statOK {
			reasons = append(reasons, "paired-bootstrap CI includes zero improvement")
		}
		if !covOK {
			reasons = append(reasons, fmt.Sprintf("wall coverage %.1f%% outside [%.0f%%, %.0f%%]", wallCov*100, criteria.MinCoverage80*100, criteria.MaxCoverage80*100))
		}
		report.Caveats = append(report.Caveats,
			fmt.Sprintf("batch%d claim not supported (%s); observed primary MedAPE %.1f%% -> %.1f%%", batchIndex+1, joinReasons(reasons), before.PrimaryMedAPE()*100, after.PrimaryMedAPE*100))
	}
	for i := 1; i < len(batches); i++ {
		p := priorEvals[i]
		before := priorEvalLike{p}
		makeClaim(fmt.Sprintf("batch%d: prior changes primary MedAPE from %%.1f%%%% to %%.1f%%%%", i+1), before, fittedEvals[i], prior, fits[i], i)
		if i >= 2 {
			vPrev := fittedEvals[i-1]
			beforePrev := priorEvalLike{vPrev}
			makeClaim(fmt.Sprintf("batch%d: adding one calibration batch changes primary MedAPE from %%.1f%%%% to %%.1f%%%%", i+1), beforePrev, fittedEvals[i], fits[i-1], fits[i], i)
		}
	}

	report.Caveats = append(report.Caveats,
		"batches are held-out *profile groups*, not repetitions of the training profiles; repetitions are not independent evidence",
		"interval coverage is estimated from a small number of profiles; report it, do not treat nominal levels as exact",
		"the same physical machine and pipeline generated every batch; changing either invalidates the artifact until re-measured",
	)
	return report, nil
}

// FamilyResultLike and priorEvalLike exist only to let the claim helper accept
// both a prior evaluation and a fitted model's evaluation uniformly.
type FamilyResultLike interface{ PrimaryMedAPE() float64 }

type priorEvalLike struct{ ev Evaluation }

func (p priorEvalLike) PrimaryMedAPE() float64 { return p.ev.PrimaryMedAPE }

func (p priorEvalLike) evaluation() Evaluation { return p.ev }

func overlap(a, b []TrainObservation) bool {
	seen := map[string]bool{}
	for _, ob := range a {
		seen[ob.ProfileID] = true
	}
	for _, ob := range b {
		if seen[ob.ProfileID] {
			return true
		}
	}
	return false
}

func joinReasons(reasons []string) string {
	out := ""
	for i, r := range reasons {
		if i > 0 {
			out += "; "
		}
		out += r
	}
	return out
}

func improvementPercent(before, after float64) float64 {
	if before <= 0 || math.IsNaN(before) || math.IsNaN(after) {
		return 0
	}
	return (before - after) / before * 100
}

// ObservedLoadRatios summarises how much larger the median wall time was than
// the minimum wall time for each profile during calibration. It is reported
// next to predictions so an uncontended estimate is not mistaken for a
// promise about wall time on a busy machine.
func ObservedLoadRatios(receipts []spec.Receipt) map[string]float64 {
	byProfile := map[string][]float64{}
	for _, r := range receipts {
		byProfile[r.ProfileID] = append(byProfile[r.ProfileID], r.Outcome.WallMS)
	}
	var ratios []float64
	for _, values := range byProfile {
		if len(values) == 0 {
			continue
		}
		lo := values[0]
		for _, v := range values[1:] {
			if v < lo {
				lo = v
			}
		}
		if lo > 0 {
			ratios = append(ratios, median(values)/lo)
		}
	}
	if len(ratios) == 0 {
		return nil
	}
	return map[string]float64{
		"p50_median_over_min": quantile(ratios, 0.50),
		"p95_median_over_min": quantile(ratios, 0.95),
	}
}

// NoiseFloor estimates the within-profile coefficient of variation from
// repeated receipts. Improvements below this scale cannot be distinguished
// from measurement noise on this machine.
type NoiseFloor struct {
	Profiles       int                `json:"profiles"`
	WallCVMedian   float64            `json:"wall_cv_median"`
	RSSMedianRange float64            `json:"rss_median_range"`
	PerProfile     map[string]float64 `json:"wall_cv_per_profile"`
}

// EstimateNoiseFloor computes the median across profiles of the coefficient of
// variation of repeated wall-time measurements.
func EstimateNoiseFloor(receipts []spec.Receipt) NoiseFloor {
	nf := NoiseFloor{PerProfile: map[string]float64{}}
	values := map[string][]float64{}
	rssValues := map[string][]float64{}
	for _, r := range receipts {
		values[r.ProfileID] = append(values[r.ProfileID], r.Outcome.WallMS)
		rssValues[r.ProfileID] = append(rssValues[r.ProfileID], r.Outcome.PeakRSSMB)
	}
	var cvs []float64
	var ranges []float64
	for id, v := range values {
		if len(v) < 2 {
			continue
		}
		avg := mean(v)
		if avg <= 0 {
			continue
		}
		sd := stddev(v, avg)
		nf.PerProfile[id] = sd / avg
		cvs = append(cvs, sd/avg)
		rv := rssValues[id]
		if len(rv) >= 2 {
			ranges = append(ranges, quantile(rv, 0.95)-quantile(rv, 0.05))
		}
	}
	nf.Profiles = len(cvs)
	nf.WallCVMedian = quantile(cvs, 0.5)
	nf.RSSMedianRange = quantile(ranges, 0.5)
	return nf
}

func stddev(values []float64, avg float64) float64 {
	if len(values) < 2 {
		return 0
	}
	var sum float64
	for _, v := range values {
		d := v - avg
		sum += d * d
	}
	return math.Sqrt(sum / float64(len(values)-1))
}
