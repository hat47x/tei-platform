package forecast

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"os"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// FileSHA256 records content hashes for the receipt files that produced
// evidence. A report without input hashes cannot be re-checked later.
func FileSHA256(paths []string) (map[string]string, error) {
	out := map[string]string{}
	for _, path := range paths {
		if path == "" {
			continue
		}
		f, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			f.Close()
			return nil, err
		}
		f.Close()
		out[path] = hex.EncodeToString(h.Sum(nil))
	}
	return out, nil
}

// EnvironmentReport checks whether the acquisition batches are comparable.
// The benchmark machine is shared, so a batch measured under a different
// external load is not a fair "future data" test of the model.
type EnvironmentReport struct {
	Machines        []string  `json:"machines"`
	BatchLoadRatio  []float64 `json:"batch_load_ratio_median_over_min"`
	BatchCPUWall    []float64 `json:"batch_cpu_over_wall_ratio"`
	MaxLoadRatioGap float64   `json:"max_batch_load_ratio_gap"`
	Pass            bool      `json:"pass"`
	Reasons         []string  `json:"reasons"`
}

// CheckEnvironmentConsistency compares the calibration and future batches.
func CheckEnvironmentConsistency(batches [][]spec.Receipt, correction LoadCorrection) EnvironmentReport {
	rep := EnvironmentReport{Pass: true}
	machines := map[string]bool{}
	for _, batch := range batches {
		for _, r := range batch {
			if r.MachineID != "" {
				machines[r.MachineID] = true
			}
		}
	}
	for m := range machines {
		rep.Machines = append(rep.Machines, m)
	}
	if len(rep.Machines) > 1 {
		rep.Pass = false
		rep.Reasons = append(rep.Reasons, fmt.Sprintf("receipts mix %d machine labels: %v", len(rep.Machines), rep.Machines))
	}
	loadOf := func(batch []spec.Receipt) (float64, float64) {
		byProfile := map[string][]float64{}
		for _, r := range batch {
			byProfile[r.ProfileID] = append(byProfile[r.ProfileID], r.Outcome.WallMS)
		}
		var ratios []float64
		for _, values := range byProfile {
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
		var cpuRatios []float64
		for _, r := range batch {
			if r.Outcome.WallMS > 0 {
				cpuRatios = append(cpuRatios, r.Outcome.CPUMS/r.Outcome.WallMS)
			}
		}
		return quantile(ratios, 0.5), quantile(cpuRatios, 0.5)
	}
	for _, batch := range batches {
		lr, cw := loadOf(batch)
		rep.BatchLoadRatio = append(rep.BatchLoadRatio, lr)
		rep.BatchCPUWall = append(rep.BatchCPUWall, cw)
	}
	if len(rep.BatchCPUWall) > 0 {
		last := len(rep.BatchCPUWall) - 1
		rep.BatchCPUWall[last] *= correction.Global
	}
	if len(rep.BatchLoadRatio) >= 2 {
		// Compare the last batch (final holdout) with the calibration batches.
		cal := 0.0
		for _, v := range rep.BatchLoadRatio[:len(rep.BatchLoadRatio)-1] {
			cal += v
		}
		cal /= float64(len(rep.BatchLoadRatio) - 1)
		last := rep.BatchLoadRatio[len(rep.BatchLoadRatio)-1]
		if cal > 0 && last > 0 {
			gap := math.Max(last/cal, cal/last)
			rep.MaxLoadRatioGap = gap
			if gap > 2.0 {
				rep.Pass = false
				rep.Reasons = append(rep.Reasons,
					fmt.Sprintf("final holdout batch load ratio %.2f differs %.1fx from calibration batches %.2f; the comparison is not environment-controlled",
						last, gap, cal))
			}
		}
	}
	if len(rep.BatchCPUWall) >= 2 {
		first := rep.BatchCPUWall[:len(rep.BatchCPUWall)-1]
		cal := 0.0
		for _, v := range first {
			cal += v
		}
		cal /= float64(len(first))
		last := rep.BatchCPUWall[len(rep.BatchCPUWall)-1]
		if cal > 0 && last > 0 {
			gap := math.Max(last/cal, cal/last)
			if gap > 1.5 {
				rep.Pass = false
				rep.Reasons = append(rep.Reasons,
					fmt.Sprintf("final holdout CPU/wall ratio %.2f differs %.1fx from calibration %.2f; the environment likely changed",
						last, gap, cal))
			}
		}
	}
	// CPU-normalised wall time per (strategy, parallelism) group is the most
	// load-sensitive check: the same work has a stable CPU cost but a variable
	// wall time. A matching configuration must show a comparable wall/CPU ratio
	// (after any measured anchor correction) across batches.
	configIndex := func(batch []spec.Receipt, correction LoadCorrection) map[string]float64 {
		byProfile := map[string][]spec.Receipt{}
		for _, r := range batch {
			byProfile[r.ProfileID] = append(byProfile[r.ProfileID], r)
		}
		groups := map[string][]float64{}
		for _, group := range byProfile {
			w := group[0].Profile
			key := fmt.Sprintf("%s|p%d", w.Pipeline.Aggregate.Strategy, w.Resources.Parallelism)
			var walls, cpus []float64
			factor := correction.FactorFor(&w)
			for _, r := range group {
				wall := r.Outcome.WallMS
				if factor > 0 && factor != 1 {
					wall /= factor
				}
				walls = append(walls, wall)
				cpus = append(cpus, r.Outcome.CPUMS)
			}
			lo := minimum(walls)
			cm := median(cpus)
			if lo > 0 && cm > 0 {
				groups[key] = append(groups[key], lo/cm)
			}
		}
		out := map[string]float64{}
		for k, v := range groups {
			out[k] = median(v)
		}
		return out
	}
	if len(batches) >= 2 {
		calGroups := map[string][]float64{}
		for _, batch := range batches[:len(batches)-1] {
			for k, v := range configIndex(batch, LoadCorrection{Global: 1}) {
				calGroups[k] = append(calGroups[k], v)
			}
		}
		last := configIndex(batches[len(batches)-1], correction)
		for key, lastVal := range last {
			if vals, ok := calGroups[key]; ok && len(vals) > 0 {
				calVal := median(vals)
				if calVal > 0 && lastVal > 0 {
					gap := math.Max(lastVal/calVal, calVal/lastVal)
					if gap > 1.5 {
						rep.Pass = false
						rep.Reasons = append(rep.Reasons,
							fmt.Sprintf("CPU-normalised wall for configuration %s differs %.1fx between final batch and calibration (%.3f vs %.3f wall/CPU)",
								key, gap, lastVal, calVal))
					}
				}
			}
		}
	}
	if rep.Pass {
		rep.Reasons = append(rep.Reasons, fmt.Sprintf("batches share machine labels and load ratios (max gap %.2fx)", rep.MaxLoadRatioGap))
	}
	return rep
}
