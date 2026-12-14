package forecast

import (
	"math"

	spec "tei/tools/reference-performance-forecast/workloadspec"
)

// Constants are the design-stage assumptions of the analytic model. Every
// number here is a documented guess, not a measurement: calibration exists to
// correct them. Kept in one struct so an experiment can attribute a change to
// a specific assumption.
type Constants struct {
	ScanBytesPerSec     float64 `json:"scan_bytes_per_sec"`
	ParseSecPerRow      float64 `json:"parse_sec_per_row"`
	FilterSecPerRow     float64 `json:"filter_sec_per_row"`
	HashSecPerRow       float64 `json:"hash_sec_per_row"`
	GroupSecPerGroup    float64 `json:"group_sec_per_group"`
	SortSecPerElement   float64 `json:"sort_sec_per_element"`
	WriteSecPerRow      float64 `json:"write_sec_per_row"`
	FlushSec            float64 `json:"flush_sec"`
	FixedOverheadSec    float64 `json:"fixed_overhead_sec"`
	ParallelEfficiency  float64 `json:"parallel_efficiency"`
	CPUScale            float64 `json:"cpu_scale"`
	HashEntryBytes      float64 `json:"hash_entry_bytes"`
	RowBufferFactor     float64 `json:"row_buffer_factor"`
	BatchBufferRows     float64 `json:"batch_buffer_rows"`
	BaselineRSSMB       float64 `json:"baseline_rss_mb"`
	SpillTempMultiplier float64 `json:"spill_temp_multiplier"`
	SpillSecPerMB       float64 `json:"spill_sec_per_mb"`
	OutputRowWidthBytes float64 `json:"output_row_width_bytes"`
}

// DefaultConstants returns the frozen design-time assumptions. They are
// intentionally not tuned to the machine running the benchmark: tuning them
// with measurements would blur the difference between the structural prior
// and the learned correction, which the design comparison needs to stay
// honest.
func DefaultConstants() Constants {
	return Constants{
		ScanBytesPerSec:     120e6,
		ParseSecPerRow:      0.90e-6,
		FilterSecPerRow:     0.030e-6,
		HashSecPerRow:       0.120e-6,
		GroupSecPerGroup:    0.200e-6,
		SortSecPerElement:   0.060e-6,
		WriteSecPerRow:      0.150e-6,
		FlushSec:            1.5e-3,
		FixedOverheadSec:    0.020,
		ParallelEfficiency:  0.80,
		CPUScale:            1.00,
		HashEntryBytes:      160,
		RowBufferFactor:     1.50,
		BatchBufferRows:     4096,
		BaselineRSSMB:       12,
		SpillTempMultiplier: 2.0,
		SpillSecPerMB:       0.002,
		OutputRowWidthBytes: 48,
	}
}

// PriorEstimate is the structural estimate for every target, plus the
// intermediate quantities that make the estimate explainable.
type PriorEstimate struct {
	RowsIn       int
	FilteredRows float64
	Groups       float64
	InputBytes   float64
	// Per-stage seconds (single-thread work, before parallelism).
	ScanSec    float64
	FilterSec  float64
	AggSec     float64
	WriteSec   float64
	Spilled    bool
	SpillBytes float64
	WallMS     float64
	CPUMS      float64
	PeakRSSMB  float64
	ReadMB     float64
	WriteMB    float64
	TempMB     float64
}

// PriorEstimate evaluates the analytic cost model for a declared workload.
func EstimatePrior(w *spec.Workload) PriorEstimate {
	return EstimatePriorWith(w, DefaultConstants())
}

// EstimatePriorWith is EstimatePrior with explicit constants; exposed for
// tests and for a future sensitivity analysis.
func EstimatePriorWith(w *spec.Workload, c Constants) PriorEstimate {
	out := PriorEstimate{}
	if w == nil {
		return out
	}
	out.RowsIn = w.Data.Rows
	out.FilteredRows = float64(w.Data.Rows) * w.Pipeline.Filter.Selectivity
	out.Groups = math.Max(1, math.Min(out.FilteredRows, float64(w.Pipeline.Aggregate.GroupCount)))
	out.InputBytes = float64(w.Data.Rows) * float64(w.Data.RowWidthBytes)

	parallelism := math.Max(1, float64(w.Resources.Parallelism))
	memoryBytes := float64(w.Resources.MemLimitMB) * 1024 * 1024

	out.ScanSec = out.InputBytes/c.ScanBytesPerSec + float64(w.Data.Rows)*c.ParseSecPerRow
	out.FilterSec = float64(w.Data.Rows) * c.FilterSecPerRow
	if w.StrategySort() {
		n := math.Max(2, out.FilteredRows)
		out.AggSec = n * math.Log2(n) * c.SortSecPerElement
	} else {
		out.AggSec = out.FilteredRows*c.HashSecPerRow + out.Groups*c.GroupSecPerGroup
	}

	filteredBytes := out.FilteredRows * float64(w.Data.RowWidthBytes) * c.RowBufferFactor
	if w.StrategySort() && filteredBytes > memoryBytes*0.85 {
		out.Spilled = true
		out.SpillBytes = filteredBytes - memoryBytes*0.85
		if out.SpillBytes < 0 {
			out.SpillBytes = 0
		}
		out.AggSec += out.SpillBytes / 1e6 * c.SpillSecPerMB
	}

	flushes := float64(0)
	if w.Pipeline.Write.FlushEvery > 0 {
		flushes = float64(w.OutputRows()) / float64(w.Pipeline.Write.FlushEvery)
	}
	out.WriteSec = float64(w.OutputRows())*c.WriteSecPerRow + flushes*c.FlushSec

	workSec := out.ScanSec + out.FilterSec + out.AggSec + out.WriteSec
	wallSec := c.FixedOverheadSec + workSec/math.Pow(parallelism, c.ParallelEfficiency)
	out.WallMS = wallSec * 1000
	out.CPUMS = workSec * c.CPUScale * 1000

	// Peak memory: the hash map is dominated by distinct groups; the sort
	// aggregate is dominated by the buffered rows, capped by the declared
	// memory limit because a correct external sort does not hold more.
	hashMem := c.BaselineRSSMB + out.Groups*c.HashEntryBytes/1e6 +
		math.Min(out.FilteredRows, c.BatchBufferRows)*float64(w.Data.RowWidthBytes)*c.RowBufferFactor/1e6
	sortMem := c.BaselineRSSMB + math.Min(filteredBytes, memoryBytes)/1e6 +
		parallelism*c.BatchBufferRows*float64(w.Data.RowWidthBytes)*c.RowBufferFactor/1e6
	if w.StrategySort() {
		out.PeakRSSMB = sortMem
	} else {
		out.PeakRSSMB = hashMem
	}

	out.ReadMB = out.InputBytes / 1e6
	out.WriteMB = float64(w.OutputRows()) * c.OutputRowWidthBytes / 1e6
	out.TempMB = out.SpillBytes * c.SpillTempMultiplier / 1e6
	return out
}

// ConstantsProvenance describes where the default constants came from. This
// text is embedded in model artifacts so a reader cannot mistake assumptions
// for measurements.
var ConstantsProvenance = "Design-stage order-of-magnitude assumptions for a Go CSV pipeline on a modern x86_64 CPU. " +
	"Not measured on the benchmark machine; the calibrated model records the correction factors that absorb the difference. " +
	"Units: seconds/metabyte/nanoseconds per row as named."
