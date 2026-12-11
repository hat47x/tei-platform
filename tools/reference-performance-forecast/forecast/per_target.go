package forecast

import (
	"fmt"
	"math"
	"time"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// PerTargetChoice records how each target's model family was chosen by grouped
// cross-validation on the calibration profiles. The choice never looks at the
// final holdout batch.
type PerTargetChoice struct {
	Target        string             `json:"target"`
	Selected      string             `json:"selected_family"`
	CVMedAPE      map[string]float64 `json:"cv_med_ape_per_family"`
	CVProfiles    int                `json:"cv_profiles"`
	SelectionRule string             `json:"selection_rule"`
}

// CalibratePerTarget builds the M3 family: for every target, prior, global
// regression and hybrid regression are compared with grouped 5-fold
// cross-validation on the calibration profiles, and the target model comes
// from the winning family. The rule avoids averaging families with different
// error characters: a resource whose structural prior is already accurate
// keeps the prior instead of being degraded by a learned correction fitted to
// measurement noise.
func CalibratePerTarget(obs []TrainObservation, lambda float64) (*Artifact, []PerTargetChoice, error) {
	if len(obs) < 10 {
		return nil, nil, fmt.Errorf("per-target selection needs at least 10 calibration profiles, got %d", len(obs))
	}
	artifact := &Artifact{
		Version:             ArtifactVersion,
		Method:              MethodPerTarget,
		CreatedAt:           time.Now().UTC().Format(time.RFC3339),
		Fit:                 FitConfig{Lambda: lambda, Method: MethodPerTarget},
		Constants:           DefaultConstants(),
		ConstantsProvenance: ConstantsProvenance,
		Targets:             map[string]*TargetModel{},
		PerTargetSelection:  map[string]string{},
	}
	var choices []PerTargetChoice
	for _, target := range spec.AllTargets {
		cvMed, err := candidateCVMedAPE(obs, target, lambda)
		if err != nil {
			return nil, nil, fmt.Errorf("cross-validate %s: %w", target, err)
		}
		selected := selectFamilyByCV(cvMed)
		var tm *TargetModel
		switch selected {
		case MethodPrior:
			tm, err = priorTargetModel(obs, target)
		case MethodGlobal:
			tm, err = calibratedTargetModel(obs, target, FitConfig{Lambda: lambda, OffsetPrior: false, Method: MethodGlobal})
		case MethodHybrid:
			tm, err = calibratedTargetModel(obs, target, FitConfig{Lambda: lambda, OffsetPrior: true, Method: MethodHybrid})
		default:
			err = fmt.Errorf("unknown selected family %q", selected)
		}
		if err != nil {
			return nil, nil, err
		}
		tm.Method = selected
		artifact.Targets[target] = tm
		artifact.PerTargetSelection[target] = selected
		choices = append(choices, PerTargetChoice{
			Target: target, Selected: selected, CVMedAPE: cvMed, CVProfiles: len(obs),
			SelectionRule: "minimum grouped 5-fold CV MedAPE; within 5% prefer prior, then global, then hybrid (lower complexity first)",
		})
	}
	// Bind the same calibration provenance as Calibrate: per-target selection
	// must be judged by the same independence and comparability rules, and an
	// artifact with no provenance must not pass EvaluateHoldout.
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
			return nil, nil, fmt.Errorf("per-target calibration observations mix measurement environments")
		}
	}
	return artifact, choices, nil
}

// selectFamilyByCV applies the pre-registered tie rule: simple families win
// when the more complex family is not clearly better.
func selectFamilyByCV(cv map[string]float64) string {
	best := ""
	bestVal := math.Inf(1)
	for _, family := range []string{MethodPrior, MethodGlobal, MethodHybrid} {
		if v, ok := cv[family]; ok && v < bestVal {
			bestVal = v
			best = family
		}
	}
	if best == "" {
		return MethodPrior
	}
	for _, simpler := range []string{MethodPrior, MethodGlobal} {
		if simpler == best {
			return best
		}
		if v, ok := cv[simpler]; ok && v <= bestVal*1.05 {
			return simpler
		}
	}
	return best
}

func candidateCVMedAPE(obs []TrainObservation, target string, lambda float64) (map[string]float64, error) {
	families := []string{MethodPrior, MethodGlobal, MethodHybrid}
	out := map[string]float64{}
	for _, family := range families {
		var apes []float64
		for fold := 0; fold < 5; fold++ {
			var train, held []TrainObservation
			for _, ob := range obs {
				if foldOf(ob.ProfileID) == fold {
					held = append(held, ob)
				} else {
					train = append(train, ob)
				}
			}
			if len(train) < 10 || len(held) == 0 {
				continue
			}
			tr := TransformFor(target)
			for i := range held {
				actual, ok := held[i].Medians[target]
				if !ok {
					return nil, fmt.Errorf("held profile %s missing %s", held[i].ProfileID, target)
				}
				var pred float64
				switch family {
				case MethodPrior:
					pred = DomainPrior(held[i].Profile, target)
				case MethodGlobal, MethodHybrid:
					tm, err := fitTargetCore(train, target, FitConfig{Lambda: lambda, OffsetPrior: family == MethodHybrid, Method: family})
					if err != nil {
						return nil, err
					}
					predLog := predictLogFromModel(tm, held[i].Profile, target, tr)
					pred = math.Max(0, math.Pow(10, predLog)-tr.Epsilon)
				}
				denom := math.Max(math.Max(actual, pred), tr.Epsilon)
				apes = append(apes, math.Abs(pred-actual)/denom)
			}
		}
		if len(apes) == 0 {
			return nil, fmt.Errorf("no cross-validation samples for %s/%s", target, family)
		}
		out[family] = quantile(apes, 0.5)
	}
	return out, nil
}

func calibrationGeometry(obs []TrainObservation) (means, stds []float64, points [][]float64, minF, maxF []float64, nnQ float64) {
	n := len(obs)
	xs := make([][]float64, n)
	for i := range obs {
		xs[i] = Features(obs[i].Profile)
	}
	means = make([]float64, len(FeatureNames))
	stds = make([]float64, len(FeatureNames))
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
	points = make([][]float64, n)
	for i := range xs {
		points[i] = make([]float64, len(FeatureNames))
		for j := range FeatureNames {
			points[i][j] = (xs[i][j] - means[j]) / stds[j]
		}
	}
	minF, maxF = featureEnvelope(xs)
	nnQ = nnDistanceQuantile(points, 0.95)
	return means, stds, points, minF, maxF, nnQ
}

func priorTargetModel(obs []TrainObservation, target string) (*TargetModel, error) {
	tr := TransformFor(target)
	means, stds, points, minF, maxF, nnQ := calibrationGeometry(obs)
	var samples []residualSample
	for i := range obs {
		actual, ok := obs[i].Medians[target]
		if !ok {
			return nil, fmt.Errorf("profile %s missing %s", obs[i].ProfileID, target)
		}
		y := math.Log10(math.Max(0, actual) + tr.Epsilon)
		priorLog := math.Log10(math.Max(0, DomainPrior(obs[i].Profile, target)) + tr.Epsilon)
		samples = append(samples, residualSample{Config: configKey(obs[i].Profile), Residual: y - priorLog})
	}
	global, perConfig, counts := intervalQuantiles(samples)
	return &TargetModel{
		Target:                    target,
		Method:                    MethodPrior,
		FeatureNames:              append([]string(nil), FeatureNames...),
		Means:                     means,
		Stds:                      stds,
		Transform:                 tr,
		ResidualQuantiles:         global,
		ResidualQuantilesByConfig: perConfig,
		ResidualCountByConfig:     counts,
		ResidualSource:            "empirical-prior-residuals",
		TrainN:                    len(obs),
		TrainProfiles:             len(obs),
		OODNNQ95:                  nnQ,
		FeatureMin:                minF,
		FeatureMax:                maxF,
		TrainPoints:               points,
	}, nil
}

func calibratedTargetModel(obs []TrainObservation, target string, cfg FitConfig) (*TargetModel, error) {
	tm, err := fitTargetCore(obs, target, cfg)
	if err != nil {
		return nil, err
	}
	if len(obs) >= 15 {
		if oof, oofErr := oofResiduals(obs, target, cfg); oofErr == nil && len(oof) >= 12 {
			global, perConfig, counts := intervalQuantiles(oof)
			tm.ResidualQuantiles = global
			tm.ResidualQuantilesByConfig = perConfig
			tm.ResidualCountByConfig = counts
			tm.ResidualSource = "out-of-fold"
			tm.OOFResiduals = len(oof)
		}
	}
	return tm, nil
}
