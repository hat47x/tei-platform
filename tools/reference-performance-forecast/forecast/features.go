package forecast

import (
	"math"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// FeatureNames is the canonical order of the learning features. The analytic
// prior is *not* a feature: it enters as an offset in the hybrid model, which
// is what makes the hybrid structural rather than a generic regression.
var FeatureNames = []string{
	"log_rows",            // log10(rows)
	"log_row_width",       // log10(row width bytes)
	"selectivity",         // declared filter selectivity
	"log_group_count",     // log10(expected distinct groups)
	"log_parallelism",     // log10(resources.parallelism)
	"sort_strategy",       // 0 = hash aggregate, 1 = sort aggregate
	"zipf_distribution",   // 0/1
	"normal_distribution", // 0/1
	"log_memory_limit",    // log10(mem_limit_mb / 128)
	"log_output_rows",     // log10(expected output rows)
	// v4 work-proxy features. Wall time is roughly CPU work per unit of
	// parallelism plus waiting; the analytic prior's CPU estimate and the
	// filtered row count expose that structure to the learned correction
	// instead of forcing it to infer work from row count and selectivity
	// separately.
	"log_filtered_rows",   // log10(rows*selectivity)
	"log_cpu_prior",       // log10(analytic prior CPU ms)
	"log_memory_pressure", // log10(filteredBytes / (0.85*memLimitBytes))
}

// DomainPrior returns the analytic prediction for a target. It is used as the
// structural offset by the hybrid model and as the uncalibrated baseline (M0).
func DomainPrior(w *spec.Workload, target string) float64 {
	return DomainPriorWithConstants(w, target, DefaultConstants())
}

// DomainPriorWithConstants evaluates the analytic prior with the constants
// stored in a model artifact, so a prediction cannot silently mix the
// artifact's assumptions with newer package defaults.
func DomainPriorWithConstants(w *spec.Workload, target string, c Constants) float64 {
	p := EstimatePriorWith(w, c)
	switch target {
	case spec.TargetWallMS:
		return p.WallMS
	case spec.TargetCPUMS:
		return p.CPUMS
	case spec.TargetPeakRSS:
		return p.PeakRSSMB
	case spec.TargetReadMB:
		return p.ReadMB
	case spec.TargetWriteMB:
		return p.WriteMB
	case spec.TargetTempMB:
		return p.TempMB
	default:
		return math.NaN()
	}
}

// Features computes the declared-only feature vector. It never reads observed
// values, so a prediction for an unmeasured profile is possible by design.
func Features(w *spec.Workload) []float64 {
	values := make([]float64, len(FeatureNames))
	values[0] = math.Log10(float64(maxInt(w.Data.Rows, 1)))
	values[1] = math.Log10(float64(maxInt(w.Data.RowWidthBytes, 8)))
	values[2] = w.Pipeline.Filter.Selectivity
	values[3] = math.Log10(float64(maxInt(w.Pipeline.Aggregate.GroupCount, 1)))
	values[4] = math.Log10(float64(maxInt(w.Resources.Parallelism, 1)))
	values[5] = spec.StrategyMultiplier(w.Pipeline.Aggregate.Strategy)
	kind := w.Data.Distributions.Quantity.Kind
	if kind == spec.DistZipf {
		values[6] = 1
	}
	if kind == spec.DistNormal {
		values[7] = 1
	}
	values[8] = math.Log10(float64(maxInt(w.Resources.MemLimitMB, 1)) / 128.0)
	values[9] = math.Log10(float64(maxInt(w.OutputRows(), 1)))
	values[10] = math.Log10(math.Max(1, float64(w.Data.Rows)*w.Pipeline.Filter.Selectivity))
	priorCPU := EstimatePrior(w).CPUMS
	values[11] = math.Log10(math.Max(1, priorCPU))
	filteredBytes := float64(w.Data.Rows) * w.Pipeline.Filter.Selectivity * float64(w.Data.RowWidthBytes)
	memBytes := float64(w.Resources.MemLimitMB) * 1024 * 1024 * 0.85
	values[12] = math.Log10(math.Max(1e-6, filteredBytes/math.Max(1, memBytes)))
	return values
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
