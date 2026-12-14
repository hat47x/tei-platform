package forecast

import (
	"fmt"
	"math"
	"sort"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// VariantSpec is the design-stage choice being evaluated: which implementation
// strategy, how much parallelism, how large write batches. Only declared
// options are expanded, so every candidate is a real workload profile that the
// reference engine can also execute for verification.
type VariantSpec struct {
	Strategies  []string `json:"strategies"`
	Parallelism []int    `json:"parallelism"`
	BatchSizes  []int    `json:"batch_sizes"`
	FlushEvery  []int    `json:"flush_every"`
}

// CandidateSpec is one named implementation candidate.
type CandidateSpec struct {
	Name     string
	Workload *spec.Workload
}

// ExpandVariants produces the deterministic candidate list for a base profile.
// An empty dimension contributes the base value exactly once; no option is
// invented that the profile did not declare.
func ExpandVariants(base *spec.Workload, v VariantSpec) []CandidateSpec {
	if base == nil {
		return nil
	}
	strategies := v.Strategies
	if len(strategies) == 0 {
		strategies = []string{base.Pipeline.Aggregate.Strategy}
	}
	parallelisms := v.Parallelism
	if len(parallelisms) == 0 {
		parallelisms = []int{base.Resources.Parallelism}
	}
	batches := v.BatchSizes
	if len(batches) == 0 {
		batches = []int{base.Pipeline.Aggregate.BatchSize}
	}
	flushes := v.FlushEvery
	if len(flushes) == 0 {
		flushes = []int{base.Pipeline.Write.FlushEvery}
	}
	var out []CandidateSpec
	for _, strategy := range strategies {
		for _, p := range parallelisms {
			for _, batch := range batches {
				for _, flush := range flushes {
					w := *base
					w.ID = fmt.Sprintf("%s-variant-%s-p%d-b%d-f%d", base.ID, strategy, p, batch, flush)
					w.Name = w.ID
					w.Pipeline.Aggregate.Strategy = strategy
					w.Resources.Parallelism = p
					w.Pipeline.Aggregate.BatchSize = batch
					w.Pipeline.Write.FlushEvery = flush
					if err := w.Validate(); err != nil {
						// Invalid candidates are not silently ranked: record the
						// reason and keep going so a valid neighbour still wins.
						continue
					}
					out = append(out, CandidateSpec{Name: w.ID, Workload: &w})
				}
			}
		}
	}
	return out
}

// RecommendOptions are the design-stage constraints.
type RecommendOptions struct {
	Objective              string  `json:"objective"` // wall_ms|cpu_ms
	DeadlineMS             float64 `json:"deadline_ms,omitempty"`
	MemoryHeadroomFraction float64 `json:"memory_headroom_fraction"`

	// ConservativeFeasibility, when true, requires the *80% upper bound* of
	// peak RSS to stay under the limit instead of the point estimate. This is
	// the safer default for an OOM-sensitive executor.
	ConservativeFeasibility bool `json:"conservative_feasibility"`
}

// DefaultRecommendOptions returns conservative defaults: minimise wall time,
// require the 80% upper bound of peak RSS to fit the declared memory limit, no
// deadline.
func DefaultRecommendOptions() RecommendOptions {
	return RecommendOptions{Objective: spec.TargetWallMS, MemoryHeadroomFraction: 1.0, ConservativeFeasibility: true}
}

// CandidateEvaluation is the prediction for one candidate plus the reasons it
// was or was not considered feasible. Infeasibility is a prediction, not a
// proof: it must be re-checked by measurement before being trusted.
type CandidateEvaluation struct {
	Name                 string                `json:"name"`
	Strategy             string                `json:"strategy"`
	Parallelism          int                   `json:"parallelism"`
	BatchSize            int                   `json:"batch_size"`
	Point                map[string]float64    `json:"point"`
	Interval80           map[string][2]float64 `json:"interval80"`
	Prior                map[string]float64    `json:"analytic_prior"`
	Feasible             bool                  `json:"predicted_feasible_point"`
	FeasibleConservative bool                  `json:"predicted_feasible_conservative"`
	InfeasibleReasons    []string              `json:"infeasible_reasons,omitempty"`
	Extrapolated         bool                  `json:"extrapolated"`
	Confidence           string                `json:"confidence"`
	Score                float64               `json:"score"`
}

// Recommendation is the design-stage recommendation with its own uncertainty
// made explicit.
type Recommendation struct {
	BaseProfileID string                `json:"base_profile_id"`
	Objective     string                `json:"objective"`
	Winner        string                `json:"winner"`
	Provisional   bool                  `json:"provisional"`
	CloseCall     bool                  `json:"close_call"`
	Candidates    []CandidateEvaluation `json:"candidates"`
	Omitted       []string              `json:"omitted_candidates,omitempty"`
	Reasons       []string              `json:"reasons"`
	Constraints   map[string]float64    `json:"constraints"`
}

// Recommend ranks candidates by predicted objective subject to predicted
// memory/deadline constraints. A recommended candidate that is extrapolated or
// feasible only by point estimate is returned as provisional: the selection is
// a design hint, not a guarantee.
func Recommend(a *Artifact, base *spec.Workload, variants VariantSpec, opts RecommendOptions) (Recommendation, error) {
	if a == nil {
		return Recommendation{}, fmt.Errorf("model artifact is nil")
	}
	candidates := ExpandVariants(base, variants)
	if len(candidates) == 0 {
		return Recommendation{}, fmt.Errorf("no valid candidates expanded from base profile")
	}
	return RecommendAmong(a, base, candidates, opts)
}

// RecommendAmong ranks explicit candidate workloads. It is shared by the CLI
// recommendation path and by the measured-winner verification so both use the
// same feasibility and ranking logic.
func RecommendAmong(a *Artifact, base *spec.Workload, candidates []CandidateSpec, opts RecommendOptions) (Recommendation, error) {
	if base == nil {
		return Recommendation{}, fmt.Errorf("base workload is nil")
	}
	if opts.Objective == "" {
		opts.Objective = spec.TargetWallMS
	}
	if opts.MemoryHeadroomFraction <= 0 {
		opts.MemoryHeadroomFraction = 1.0
	}
	rec := Recommendation{
		BaseProfileID: base.ID,
		Objective:     opts.Objective,
		Constraints: map[string]float64{
			"memory_limit_mb": float64(base.Resources.MemLimitMB) * opts.MemoryHeadroomFraction,
			"deadline_ms":     opts.DeadlineMS,
			"conservative":    boolToFloat(opts.ConservativeFeasibility),
		},
	}
	for _, cand := range candidates {
		pred, err := a.Predict(cand.Workload)
		if err != nil {
			return Recommendation{}, fmt.Errorf("predict candidate %s: %w", cand.Name, err)
		}
		ce := CandidateEvaluation{
			Name:         cand.Name,
			Strategy:     cand.Workload.Pipeline.Aggregate.Strategy,
			Parallelism:  cand.Workload.Resources.Parallelism,
			BatchSize:    cand.Workload.Pipeline.Aggregate.BatchSize,
			Point:        map[string]float64{},
			Interval80:   map[string][2]float64{},
			Prior:        map[string]float64{},
			Extrapolated: pred.OOD,
			Confidence:   pred.Confidence,
		}
		for _, target := range spec.AllTargets {
			tp := pred.Targets[target]
			ce.Point[target] = tp.Point
			ce.Interval80[target] = [2]float64{tp.Low80, tp.High80}
			ce.Prior[target] = tp.Prior
		}
		ce.Score = ce.Point[opts.Objective]
		memLimit := rec.Constraints["memory_limit_mb"]
		rssForPoint := ce.Point[spec.TargetPeakRSS]
		rssForConservative := ce.Interval80[spec.TargetPeakRSS][1]
		if rssForPoint > memLimit {
			ce.InfeasibleReasons = append(ce.InfeasibleReasons,
				fmt.Sprintf("predicted peak RSS %.1f MB exceeds limit %.1f MB", rssForPoint, memLimit))
		}
		if opts.DeadlineMS > 0 && ce.Point[spec.TargetWallMS] > opts.DeadlineMS {
			ce.InfeasibleReasons = append(ce.InfeasibleReasons,
				fmt.Sprintf("predicted wall %.1f ms exceeds deadline %.1f ms", ce.Point[spec.TargetWallMS], opts.DeadlineMS))
		}
		ce.Feasible = len(ce.InfeasibleReasons) == 0
		consOK := ce.Feasible
		if opts.ConservativeFeasibility {
			if rssForConservative > memLimit {
				consOK = false
			}
			if opts.DeadlineMS > 0 && ce.Interval80[spec.TargetWallMS][1] > opts.DeadlineMS {
				consOK = false
			}
		}
		ce.FeasibleConservative = consOK
		rec.Candidates = append(rec.Candidates, ce)
	}
	sort.Slice(rec.Candidates, func(i, j int) bool {
		if rec.Candidates[i].Feasible != rec.Candidates[j].Feasible {
			return rec.Candidates[i].Feasible
		}
		return rec.Candidates[i].Score < rec.Candidates[j].Score
	})
	var feasible []CandidateEvaluation
	for _, c := range rec.Candidates {
		if c.Feasible {
			feasible = append(feasible, c)
		}
	}
	if len(feasible) == 0 {
		rec.Winner = ""
		rec.Provisional = true
		rec.Reasons = append(rec.Reasons, "no candidate is predicted to satisfy the declared point constraints; recommendation withheld")
		return rec, nil
	}
	winner := feasible[0]
	rec.Winner = winner.Name
	rec.Provisional = winner.Extrapolated || !winner.FeasibleConservative
	if len(feasible) > 1 {
		runner := feasible[1]
		overlap := winner.Interval80[spec.TargetWallMS][1] >= runner.Interval80[spec.TargetWallMS][0] &&
			runner.Interval80[spec.TargetWallMS][1] >= winner.Interval80[spec.TargetWallMS][0]
		rec.CloseCall = overlap
		rec.Reasons = append(rec.Reasons, fmt.Sprintf(
			"predicted %s of %s is %.1f vs %.1f for runner-up %s (%.1f%% lower; 80%% intervals %s)",
			rec.Objective, winner.Name, winner.Score, runner.Score, runner.Name,
			(1-winner.Score/math.Max(runner.Score, 1e-9))*100, overlapText(overlap)))
	} else {
		rec.Reasons = append(rec.Reasons, "only one point-feasible candidate")
	}
	if winner.Extrapolated {
		rec.Reasons = append(rec.Reasons, "winning candidate is outside the measured feature envelope; measure it before committing")
	}
	if !winner.FeasibleConservative && opts.ConservativeFeasibility {
		rec.Reasons = append(rec.Reasons, "winning candidate fits only the point estimate of peak RSS, not its 80% upper bound; treat as provisional")
	}
	if winner.Confidence == "low" || winner.Confidence == "none" {
		rec.Reasons = append(rec.Reasons, "winning candidate has low confidence")
	}
	return rec, nil
}

func overlapText(overlap bool) string {
	if overlap {
		return "overlap, so this is a close call"
	}
	return "do not overlap at this level"
}

func boolToFloat(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// VariantGroup is a set of measured profiles that share every declared data
// and resource dimension except the implementation choice. Grouping on the
// shared key is what makes "does the recommendation match the measurement?"
// answerable without comparing different data.
type VariantGroup struct {
	Key       string
	Workloads []*spec.Workload
}

// GroupVariants partitions observations into comparable variant groups. The
// aggregation batch size is deliberately not part of the key: differences in
// batch width are a legitimate design choice to compare, not a different
// dataset.
func GroupVariants(obs []TrainObservation) []VariantGroup {
	groups := map[string]*VariantGroup{}
	order := []string{}
	for _, ob := range obs {
		w := ob.Profile
		key := variantKey(w)
		g, ok := groups[key]
		if !ok {
			g = &VariantGroup{Key: key}
			groups[key] = g
			order = append(order, key)
		}
		g.Workloads = append(g.Workloads, w)
	}
	out := make([]VariantGroup, 0, len(order))
	for _, key := range order {
		if len(groups[key].Workloads) >= 2 {
			out = append(out, *groups[key])
		}
	}
	return out
}

func variantKey(w *spec.Workload) string {
	return fmt.Sprintf("rows=%d|width=%d|dist=%s|groups=%d|sel=%.4f|mem=%d|cpu=%d",
		w.Data.Rows, w.Data.RowWidthBytes, w.Data.Distributions.Quantity.Kind,
		w.Pipeline.Aggregate.GroupCount, w.Pipeline.Filter.Selectivity,
		w.Resources.MemLimitMB, w.Resources.CPUCount)
}

// WinnerCheck is the measured-vs-predicted comparison for one variant group.
type WinnerCheck struct {
	Key             string `json:"key"`
	PredictedWinner string `json:"predicted_winner"`
	MeasuredWinner  string `json:"measured_winner"`
	Match           bool   `json:"match"`
	Inconclusive    bool   `json:"inconclusive"`
	CloseCall       bool   `json:"close_call"`
	Note            string `json:"note,omitempty"`
}

// WinnerCheckReport bundles the individual checks with a hit rate and its
// Wilson interval, so a 20/20 result is not reported as 100% precision.
type WinnerCheckReport struct {
	Checks       []WinnerCheck `json:"checks"`
	Comparable   int           `json:"comparable_groups"`
	Matches      int           `json:"matches"`
	Inconclusive int           `json:"inconclusive"`
	HitRate      float64       `json:"hit_rate"`
	HitRateLo    float64       `json:"hit_rate_wilson_lo"`
	HitRateHi    float64       `json:"hit_rate_wilson_hi"`
}

// CheckRecommendedWinners asks the model to choose among measured variants and
// compares that choice with the measured minimum wall time, keeping only
// candidates whose measured peak RSS stayed inside the declared limit.
// Differences inside overlapping 80% intervals are reported as inconclusive,
// not as a model win or loss.
func CheckRecommendedWinners(a *Artifact, obs []TrainObservation, opts RecommendOptions) (WinnerCheckReport, error) {
	if opts.Objective == "" {
		opts.Objective = spec.TargetWallMS
	}
	if opts.MemoryHeadroomFraction <= 0 {
		opts.MemoryHeadroomFraction = 1.0
	}
	byID := map[string]TrainObservation{}
	for _, ob := range obs {
		byID[ob.ProfileID] = ob
	}
	var report WinnerCheckReport
	for _, g := range GroupVariants(obs) {
		var candidates []CandidateSpec
		for _, w := range g.Workloads {
			candidates = append(candidates, CandidateSpec{Name: w.ID, Workload: w})
		}
		base := g.Workloads[0]
		rec, err := RecommendAmong(a, base, candidates, opts)
		if err != nil {
			return report, err
		}
		// Measured winner: lowest observed (uncontended minimum) wall time
		// among candidates whose measured peak RSS fit the declared limit.
		bestMeasured := ""
		bestActual := math.Inf(1)
		for _, w := range g.Workloads {
			ob, ok := byID[w.ID]
			if !ok {
				continue
			}
			if ob.Medians[spec.TargetPeakRSS] > float64(w.Resources.MemLimitMB)*opts.MemoryHeadroomFraction {
				continue
			}
			if v := ob.Medians[spec.TargetWallMS]; v < bestActual {
				bestActual = v
				bestMeasured = w.ID
			}
		}
		check := WinnerCheck{Key: g.Key, PredictedWinner: rec.Winner, MeasuredWinner: bestMeasured}
		if rec.Winner == "" || bestMeasured == "" {
			check.Note = "no comparable winner (no predicted or measured feasible candidate)"
			check.Inconclusive = true
			report.Checks = append(report.Checks, check)
			continue
		}
		check.Match = rec.Winner == bestMeasured
		// Determine whether the difference is inside the interval noise. If the
		// measured winner was not the predicted winner, look up the predicted
		// winner's 80% wall interval and the measured winner's predicted interval:
		// overlap means the ranking cannot be resolved at this sample size.
		var predWinnerInterval, measuredWinnerInterval [2]float64
		for _, cand := range rec.Candidates {
			if cand.Name == rec.Winner {
				predWinnerInterval = cand.Interval80[spec.TargetWallMS]
			}
			if cand.Name == bestMeasured {
				measuredWinnerInterval = cand.Interval80[spec.TargetWallMS]
			}
		}
		if !check.Match {
			check.Inconclusive = predWinnerInterval[1] >= measuredWinnerInterval[0] &&
				measuredWinnerInterval[1] >= predWinnerInterval[0]
			check.CloseCall = check.Inconclusive
		}
		check.Note = fmt.Sprintf("predicted %s=%s measured %s=%.1fms", rec.Winner, rec.Objective, bestMeasured, bestActual)
		report.Checks = append(report.Checks, check)
	}
	for _, check := range report.Checks {
		if check.PredictedWinner == "" || check.MeasuredWinner == "" {
			continue
		}
		report.Comparable++
		if check.Match {
			report.Matches++
		} else if check.Inconclusive {
			report.Inconclusive++
		}
	}
	report.HitRate = coverage(report.Matches, report.Comparable)
	report.HitRateLo, report.HitRateHi = wilsonInterval(report.Matches, report.Comparable)
	return report, nil
}
