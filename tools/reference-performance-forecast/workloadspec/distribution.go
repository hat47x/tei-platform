package workloadspec

import (
	"fmt"
	"hash/fnv"
	"math"
)

// DefaultDistributions returns the three distributions used by the benchmark
// matrix. The quantity distribution changes how many rows survive the filter
// and how expensive the per-row work is; the category distribution controls
// aggregation-key skew.
func DefaultDistributions(kind string) Distributions {
	quantity := DistSpec{Kind: DistUniform, Min: 1, Max: 10}
	switch kind {
	case DistNormal:
		quantity = DistSpec{Kind: DistNormal, Mean: 5, StdDev: 2}
	case DistZipf:
		quantity = DistSpec{Kind: DistZipf, S: 1.2, N: 50}
	}
	return Distributions{
		Quantity: quantity,
		Category: DistSpec{Kind: DistZipf, S: 1.2, N: 1000},
		Region:   DistSpec{Kind: DistUniform, Min: 0, Max: 11},
	}
}

// Selectivity returns the analytic probability that a value from dist is >=
// threshold. It is used to declare an expected filter rate before measuring;
// the receipt records the actual rate so a wrong declaration is visible.
func Selectivity(dist DistSpec, threshold float64) float64 {
	switch dist.Kind {
	case DistUniform:
		if dist.Max < dist.Min {
			return 0
		}
		lo := math.Max(dist.Min, threshold)
		if lo > dist.Max {
			return 0
		}
		return (dist.Max - lo + 1) / (dist.Max - dist.Min + 1)
	case DistNormal:
		if dist.StdDev == 0 {
			if dist.Mean >= threshold {
				return 1
			}
			return 0
		}
		z := (threshold - dist.Mean) / dist.StdDev
		return 0.5 * math.Erfc(z/math.Sqrt2)
	case DistZipf:
		if dist.N < 1 || dist.S <= 0 {
			return 0
		}
		harmonic := 0.0
		for k := 1.0; k <= dist.N; k++ {
			harmonic += math.Pow(k, -dist.S)
		}
		above := 0.0
		for k := math.Max(1, math.Ceil(threshold)); k <= dist.N; k++ {
			above += math.Pow(k, -dist.S)
		}
		return above / harmonic
	}
	return 0
}

// ThresholdForTarget finds the filter threshold whose analytic selectivity is
// closest to target for this distribution. Only integer thresholds are used
// for uniform/zipf; normal scans 0.1 steps so the target is reachable even
// though the distribution is continuous.
func ThresholdForTarget(dist DistSpec, target float64) (threshold float64, selectivity float64) {
	bestDiff := math.Inf(1)
	consider := func(t float64) {
		p := Selectivity(dist, t)
		diff := math.Abs(p - target)
		if diff < bestDiff {
			bestDiff = diff
			threshold = t
			selectivity = p
		}
	}
	switch dist.Kind {
	case DistUniform:
		for t := dist.Min; t <= dist.Max+1; t++ {
			consider(t)
		}
	case DistNormal:
		lo := dist.Mean - 4*dist.StdDev
		hi := dist.Mean + 4*dist.StdDev
		for t := lo; t <= hi+1e-9; t += 0.1 {
			consider(t)
		}
	case DistZipf:
		for t := 1.0; t <= dist.N+1; t++ {
			consider(t)
		}
	}
	if threshold == 0 && selectivity == 0 {
		return 1, 1
	}
	return threshold, selectivity
}

// ExpandMatrix expands a MatrixSpec into workloads. Profile ids are
// deterministic: the same matrix always yields the same ids, so receipts from
// different sessions are interchangeable. When Buckets is non-empty only
// profiles whose stable bucket belongs to the set are emitted; this is how the
// experiment is split into acquisition phases without changing the profiles.
func ExpandMatrix(m *MatrixSpec) ([]Workload, error) {
	if m == nil {
		return nil, fmt.Errorf("matrix is nil")
	}
	if len(m.Rows) == 0 || len(m.RowWidths) == 0 || len(m.Distributions) == 0 ||
		len(m.Strategies) == 0 || len(m.Parallelism) == 0 {
		return nil, fmt.Errorf("matrix dimensions must not be empty")
	}
	if m.Repeats < 1 {
		return nil, fmt.Errorf("matrix repeats must be >= 1")
	}
	memLimits := m.MemLimitMB
	if len(memLimits) == 0 {
		memLimits = []int{128}
	}
	groupCounts := m.GroupCounts
	if len(groupCounts) == 0 {
		groupCounts = []int{1000}
	}
	selectivity := m.Selectivity
	if selectivity <= 0 || selectivity >= 1 {
		selectivity = 0.40
	}
	cpu := m.CPUMachine
	if cpu <= 0 {
		cpu = 8
	}
	var out []Workload
	index := 0
	for _, rows := range m.Rows {
		for _, width := range m.RowWidths {
			for _, distKind := range m.Distributions {
				dist := DefaultDistributions(distKind)
				thr, sel := ThresholdForTarget(dist.Quantity, selectivity)
				for _, strategy := range m.Strategies {
					for _, p := range m.Parallelism {
						for _, mem := range memLimits {
							for _, groups := range groupCounts {
								dist.Category.N = float64(groups)
								w := Workload{
									Version: SchemaVersion,
									Data: DataSpec{
										Rows:          rows,
										RowWidthBytes: width,
										Distributions: dist,
										Seed:          dataSeed(rows, width, distKind),
										Columns: []ColumnSpec{
											{Name: "id", Type: "int"},
											{Name: "region", Type: "text", Cardinality: 12},
											{Name: "category", Type: "text", Cardinality: groups},
											{Name: "quantity", Type: "int"},
											{Name: "unit_price", Type: "int"},
											{Name: "note", Type: "text"},
										},
									},
									Pipeline: PipelineSpec{
										Filter: FilterSpec{Column: "quantity", Threshold: thr, Selectivity: sel},
										Aggregate: AggregateSpec{
											Strategy:   strategy,
											GroupBy:    "category",
											GroupCount: groups,
											BatchSize:  4096,
										},
										Write: WriteSpec{Format: "csv", FlushEvery: 500, OutputRows: groups},
									},
									Resources: Resources{
										CPUCount:    cpu,
										MemLimitMB:  mem,
										Parallelism: p,
										Disk:        "os-file",
										CacheState:  "uncontrolled",
									},
									MachineID: "bench",
								}
								w.ID = fmt.Sprintf("%s%03d", idPrefix(m.IDPrefix, "w-"), index)
								index++
								if len(m.Buckets) > 0 && !bucketAllowed(w.ID, m.Buckets) {
									continue
								}
								out = append(out, w)
							}
						}
					}
				}
			}
		}
	}
	for _, extra := range m.Extra {
		w := extra
		if w.Version == "" {
			w.Version = SchemaVersion
		}
		if w.ID == "" {
			w.ID = fmt.Sprintf("%s%03d", idPrefix(m.IDPrefix, "x-"), index)
		}
		index++
		if len(m.Buckets) > 0 && !bucketAllowed(w.ID, m.Buckets) {
			continue
		}
		if err := w.Validate(); err != nil {
			return nil, fmt.Errorf("extra workload: %w", err)
		}
		out = append(out, w)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("matrix expanded to no workloads")
	}
	return out, nil
}

// idPrefix returns the explicit matrix prefix or the fallback family prefix.
func idPrefix(prefix, fallback string) string {
	if prefix == "" {
		return fallback
	}
	return prefix
}

// Bucket returns the stable phase bucket of a profile id.
func Bucket(profileID string) int {
	h := fnv.New32a()
	_, _ = h.Write([]byte(profileID))
	return int(h.Sum32() % 5)
}

func bucketAllowed(profileID string, allowed []int) bool {
	b := Bucket(profileID)
	for _, a := range allowed {
		if a == b {
			return true
		}
	}
	return false
}

// DataSeed derives a deterministic seed from the data dimensions that define
// the generated file. Strategy, parallelism, and memory limit deliberately do
// not change the seed: comparing strategies on different bytes would make the
// checksum comparison meaningless.
func dataSeed(rows, width int, distKind string) int64 {
	h := fnv.New64a()
	_, _ = fmt.Fprintf(h, "%d/%d/%s", rows, width, distKind)
	return int64(h.Sum64() & math.MaxInt64)
}
