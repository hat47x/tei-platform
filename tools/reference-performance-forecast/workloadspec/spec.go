// Package spec defines the workload profile, measurement receipt, and matrix
// schemas that the rest of perf-forecast consumes.
//
// The schemas are deliberately explicit about what is *declared* (expected at
// design time) versus what is *observed* (measured at run time). Predictions
// are made from declared inputs only; observed inputs exist for calibration
// and for independent verification. Mixing the two silently is the main way a
// performance predictor becomes dishonest.
package workloadspec

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"sort"
	"strings"
)

// SchemaVersion is the version of the JSON documents in this repository.
const SchemaVersion = "perf-forecast/v1"

// Distribution kinds understood by the reference engine.
const (
	DistUniform = "uniform"
	DistNormal  = "normal"
	DistZipf    = "zipf"
)

// Aggregation strategy names.
const (
	StrategyHash = "hash"
	StrategySort = "sort"
)

// Target names used by the model and by receipts.
const (
	TargetWallMS  = "wall_ms"
	TargetCPUMS   = "cpu_ms"
	TargetPeakRSS = "peak_rss_mb"
	TargetReadMB  = "logical_read_mb"
	TargetWriteMB = "logical_write_mb"
	TargetTempMB  = "logical_temp_mb"
)

// AllTargets is the canonical target order.
var AllTargets = []string{TargetWallMS, TargetCPUMS, TargetPeakRSS, TargetReadMB, TargetWriteMB, TargetTempMB}

// TargetMeasurement describes how one target was measured. A target is only
// "measured" when it appears in Outcome.MeasuredTargets and this metadata
// declares a unit, a method, and an observation boundary. Missing metadata or
// an absent MeasuredTargets entry is unknown/unmeasured, never numeric zero.
type TargetMeasurement struct {
	Unit     string `json:"unit"`
	Method   string `json:"method"`
	Boundary string `json:"boundary"`
}

// TargetUnits is the canonical unit for each target. Units are units of the
// recorded value, not of the predicted product decision.
var TargetUnits = map[string]string{
	TargetWallMS:  "ms",
	TargetCPUMS:   "ms",
	TargetPeakRSS: "MB",
	TargetReadMB:  "MB",
	TargetWriteMB: "MB",
	TargetTempMB:  "MB",
}

// AllowedMeasurementMethods lists accepted measurement mechanisms. An empty or
// unlisted method is ineligible for calibration/evaluation even when numeric
// fields happen to be present.
var AllowedMeasurementMethods = map[string]bool{
	"getprocesstimes+psapi-rss":           true,
	"getrusage+proc-status-rss":           true,
	"qpc-cycles+wall-frequency+psapi-rss": true,
	"synthetic-test":                      true,
}

// TargetValue returns the recorded value for a target and whether the value
// was measured. For unmeasured targets it returns (0,false); that false must
// not be read as a measured zero.
func (o Outcome) TargetValue(target string) (float64, bool) {
	for _, measured := range o.MeasuredTargets {
		if measured != target {
			continue
		}
		switch target {
		case TargetWallMS:
			return o.WallMS, true
		case TargetCPUMS:
			return o.CPUMS, true
		case TargetPeakRSS:
			return o.PeakRSSMB, true
		case TargetReadMB:
			return o.ReadMB, true
		case TargetWriteMB:
			return o.WriteMB, true
		case TargetTempMB:
			return o.TempMB, true
		}
	}
	return 0, false
}

// IsMeasured reports whether target is explicitly present in the receipt.
func (o Outcome) IsMeasured(target string) bool {
	_, ok := o.TargetValue(target)
	return ok
}

// DistSpec describes the distribution of one generated column.
type DistSpec struct {
	Kind string `json:"kind"`
	// Uniform: Min..Max inclusive integer population. Normal: Mean/StdDev.
	// Zipf: S over ranks 1..N (heavy skew when S > 1).
	Min    float64 `json:"min,omitempty"`
	Max    float64 `json:"max,omitempty"`
	Mean   float64 `json:"mean,omitempty"`
	StdDev float64 `json:"stddev,omitempty"`
	S      float64 `json:"s,omitempty"`
	N      float64 `json:"n,omitempty"`
}

// Distributions groups the distributions that drive the reference workload.
type Distributions struct {
	// Quantity controls the filtered numeric column.
	Quantity DistSpec `json:"quantity"`
	// Category controls the aggregation key cardinality and its skew.
	Category DistSpec `json:"category"`
	// Region is an auxiliary categorical column; it exists to make the CSV
	// row parsing realistic rather than a single-column microbenchmark.
	Region DistSpec `json:"region"`
}

// ColumnSpec declares one column of the generated CSV file.
type ColumnSpec struct {
	Name         string  `json:"name"`
	Type         string  `json:"type"` // int|text
	WidthBytes   int     `json:"width_bytes"`
	NullFraction float64 `json:"null_fraction,omitempty"`
	Cardinality  int     `json:"cardinality,omitempty"`
}

// DataSpec declares the expected input shape. Rows and RowWidthBytes are the
// primary drivers of the prediction; Columns is carried so the reference
// generator and the documentation stay honest about what is being modelled.
type DataSpec struct {
	Rows          int           `json:"rows"`
	RowWidthBytes int           `json:"row_width_bytes"`
	Columns       []ColumnSpec  `json:"columns,omitempty"`
	Distributions Distributions `json:"distributions"`
	// Seed makes generation deterministic. The seed is part of the data key,
	// so two profiles that claim the same data really are the same bytes.
	Seed int64 `json:"seed"`
}

// FilterSpec declares the filter stage.
type FilterSpec struct {
	Column      string  `json:"column"`
	Threshold   float64 `json:"threshold"`
	Selectivity float64 `json:"selectivity"` // expected, declared at design time
}

// AggregateSpec declares the aggregation stage.
type AggregateSpec struct {
	Strategy   string `json:"strategy"` // hash|sort
	GroupBy    string `json:"group_by"`
	GroupCount int    `json:"group_count"` // expected distinct groups
	BatchSize  int    `json:"batch_size"`
}

// WriteSpec declares the output stage.
type WriteSpec struct {
	Format     string `json:"format"` // csv
	FlushEvery int    `json:"flush_every"`
	OutputRows int    `json:"output_rows"` // expected groups written
}

// PipelineSpec is the ordered reference pipeline.
type PipelineSpec struct {
	Filter    FilterSpec    `json:"filter"`
	Aggregate AggregateSpec `json:"aggregate"`
	Write     WriteSpec     `json:"write"`
}

// Resources declares the compute envelope. CPUCount and Parallelism may
// differ: CPUCount is what the machine has, Parallelism is what the
// implementation is asked to use.
type Resources struct {
	CPUCount    int    `json:"cpu_count"`
	MemLimitMB  int    `json:"mem_limit_mb"`
	Parallelism int    `json:"parallelism"`
	Disk        string `json:"disk,omitempty"`
	CacheState  string `json:"cache_state,omitempty"` // cold|warm|unknown
}

// Workload is one declared design-time scenario. Workloads are still valid
// when no measurement exists for them; the model then relies on its prior and
// reports lower confidence.
type Workload struct {
	Version string `json:"version"`
	ID      string `json:"id"`
	Name    string `json:"name,omitempty"`
	// Join optionally ties this workload to one operation attempt. Performance
	// receipts copy it so they can be read next to concern records without
	// treating those records as measurements.
	Join      *JoinContext `json:"join,omitempty"`
	Data      DataSpec     `json:"data"`
	Pipeline  PipelineSpec `json:"pipeline"`
	Resources Resources    `json:"resources"`
	MachineID string       `json:"machine_id,omitempty"`
	Notes     string       `json:"notes,omitempty"`
	// Identity binds the declared workload to a subject/revision/target.
	// Provider is recorded as an explicit unconnected marker; this reference
	// tool does not measure a provider. Empty fields are reported as unknown,
	// never guessed.
	Identity *WorkloadIdentity `json:"identity,omitempty"`
}

// WorkloadIdentity is the declared subject/revision/target/provider identity of
// a workload. It is not a performance measurement.
type WorkloadIdentity struct {
	Subject  string `json:"subject,omitempty"`
	Revision string `json:"revision,omitempty"`
	Target   string `json:"target,omitempty"`
	Provider string `json:"provider,omitempty"`
}

// MatrixSpec expands into workloads. The cartesian product is expanded in a
// deterministic order, which keeps repeat runs and evidence comparable.
type MatrixSpec struct {
	Version       int      `json:"version"`
	Repeats       int      `json:"repeats"`
	Rows          []int    `json:"rows"`
	RowWidths     []int    `json:"row_widths"`
	Distributions []string `json:"distributions"`
	Strategies    []string `json:"strategies"`
	Parallelism   []int    `json:"parallelism"`
	MemLimitMB    []int    `json:"mem_limit_mb"`
	GroupCounts   []int    `json:"group_counts"`
	Selectivity   float64  `json:"selectivity"`
	CPUMachine    int      `json:"cpu_machine"`
	// Buckets restricts expansion to stable profile buckets, used to split the
	// same matrix into acquisition phases without changing profile identities.
	Buckets []int `json:"buckets,omitempty"`
	// IDPrefix prefixes generated ids so an independent validation matrix can
	// be measured without colliding with earlier profile ids.
	IDPrefix string     `json:"id_prefix,omitempty"`
	Extra    []Workload `json:"extra,omitempty"`
}

// Receipt is one observed run. It embeds the workload it measured so that
// calibration can never silently pair a measurement with the wrong profile.
type Receipt struct {
	Version   string   `json:"version"`
	RunID     string   `json:"run_id"`
	ProfileID string   `json:"profile_id"`
	Profile   Workload `json:"profile"`
	// Join is copied from the profile when present. It is identity only.
	Join *JoinContext `json:"join,omitempty"`
	// Concern optionally carries the cross-cutting concern records observed
	// around this operation attempt. It is provenance/join material; it is
	// never read as a performance outcome.
	Concern       *ConcernBinding `json:"concern,omitempty"`
	Rep           int             `json:"rep"`
	ReceivedIndex int             `json:"received_index"`
	ReceivedAt    string          `json:"received_at"`
	MachineID     string          `json:"machine_id"`
	Outcome       Outcome         `json:"outcome"`
	// DeclaredVSActual makes the gap between the design-time expectation and
	// the run explicit; calibration may use both, evaluation uses declared.
	DeclaredVSActual DeclaredActual `json:"declared_vs_actual"`
}

// DeclaredActual records expected-versus-observed quantities that are useful
// for diagnosing distribution mistakes without hiding them in model error.
type DeclaredActual struct {
	SelectivityDeclared float64 `json:"selectivity_declared"`
	SelectivityActual   float64 `json:"selectivity_actual"`
	GroupCountDeclared  int     `json:"group_count_declared"`
	GroupCountActual    int     `json:"group_count_actual"`
	RowsDeclared        int     `json:"rows_declared"`
	RowsActual          int     `json:"rows_actual"`
}

// Outcome is the measured cost of one run.
type Outcome struct {
	WallMS       float64 `json:"wall_ms"`
	CPUMS        float64 `json:"cpu_ms"`
	PeakRSSMB    float64 `json:"peak_rss_mb"`
	ReadMB       float64 `json:"logical_read_mb"`
	WriteMB      float64 `json:"logical_write_mb"`
	TempMB       float64 `json:"logical_temp_mb"`
	RowsIn       int     `json:"rows_in"`
	FilteredRows int     `json:"filtered_rows"`
	RowsOut      int     `json:"rows_out"`
	Groups       int     `json:"groups"`
	Spilled      bool    `json:"spilled"`
	Checksum     string  `json:"checksum"`
	NumGC        uint32  `json:"num_gc"`
	GoVersion    string  `json:"go_version"`
	Remarks      string  `json:"remarks,omitempty"`
	// MeasuredTargets is the explicit observation set. Absence is unknown,
	// not zero. Logical_temp_mb measured as zero must be listed.
	MeasuredTargets []string            `json:"measured_targets"`
	Measurement     MeasurementMetadata `json:"measurement"`
}

// MeasurementMetadata records how the numbers were obtained; a prediction
// without this context cannot be compared across machines or releases.
type MeasurementMetadata struct {
	Method       string `json:"method"` // process-counters|runtime-only
	OS           string `json:"os"`
	Arch         string `json:"arch"`
	CPUCount     int    `json:"cpu_count"`
	MeasuredAt   string `json:"measured_at"`
	ElapsedNS    int64  `json:"elapsed_ns"`
	TemporaryDir string `json:"temporary_dir,omitempty"`
	// Targets records unit/method/boundary per measured target. Metadata for a
	// target absent from MeasuredTargets does not make it measured.
	Targets map[string]TargetMeasurement `json:"targets,omitempty"`
}

// Validate checks that a receipt carries an observed outcome, not a predicted
// one. Predicted values have no checksum, rows, or measurement metadata; a
// receipt without those is rejected instead of being treated as zero-cost.
func (r *Receipt) Validate() error {
	if r.Version != "" && r.Version != SchemaVersion {
		return fmt.Errorf("receipt version %q, want %q", r.Version, SchemaVersion)
	}
	if r.ProfileID == "" {
		return fmt.Errorf("receipt profile_id is required")
	}
	w := r.Profile
	w.ID = r.ProfileID
	if err := w.Validate(); err != nil {
		return err
	}
	if r.RunID == "" {
		return fmt.Errorf("receipt run_id is required for identity binding")
	}
	if r.Join != nil {
		if err := r.Join.Validate(); err != nil {
			return fmt.Errorf("receipt join: %w", err)
		}
		// The receipt's own run identity must agree with any declared join:
		// a join naming a different run would attach provenance from another
		// execution.
		if r.Join.RunID != "" && r.Join.RunID != r.RunID {
			return fmt.Errorf("receipt run_id %q does not match join run_id %q", r.RunID, r.Join.RunID)
		}
	}
	if r.Concern != nil {
		if err := r.Concern.Validate(); err != nil {
			return fmt.Errorf("receipt concern: %w", err)
		}
		// The concern binding is provenance for this attempt, so it must match
		// the receipt's measured join in every identity field. Comparing only
		// run_id would let a directly-embedded binding smuggle a different
		// request, attempt or operation while sharing the run.
		if err := checkConcernIdentity(r, r.Concern.Join); err != nil {
			return fmt.Errorf("receipt concern: %w", err)
		}
		if r.Concern.Join.Attempt == 0 && len(r.Concern.Records) > 0 {
			return fmt.Errorf("receipt %s carries concern records without an attempt identity", r.RunID)
		}
	}
	if r.Outcome.RowsIn <= 0 {
		return fmt.Errorf("receipt %s has no observed row count", r.RunID)
	}
	if r.Outcome.Checksum == "" {
		return fmt.Errorf("receipt %s has no observed result checksum", r.RunID)
	}
	meta := r.Outcome.Measurement
	if !AllowedMeasurementMethods[meta.Method] {
		return fmt.Errorf("receipt %s has unaccepted measurement method %q", r.RunID, meta.Method)
	}
	if meta.OS == "" || meta.Arch == "" || meta.CPUCount <= 0 || meta.MeasuredAt == "" {
		return fmt.Errorf("receipt %s is missing measurement environment (os/arch/cpu_count/measured_at)", r.RunID)
	}
	if len(r.Outcome.MeasuredTargets) == 0 {
		return fmt.Errorf("receipt %s has no measured_targets; missing is unknown, not zero", r.RunID)
	}
	seen := map[string]bool{}
	for _, target := range r.Outcome.MeasuredTargets {
		if seen[target] {
			return fmt.Errorf("receipt %s repeats measured target %q", r.RunID, target)
		}
		seen[target] = true
		if _, ok := TargetUnits[target]; !ok {
			return fmt.Errorf("receipt %s declares unknown measured target %q", r.RunID, target)
		}
		tm, ok := meta.Targets[target]
		if !ok || tm.Unit == "" || tm.Method == "" || tm.Boundary == "" {
			return fmt.Errorf("receipt %s target %q lacks unit/method/boundary metadata", r.RunID, target)
		}
		if tm.Unit != TargetUnits[target] {
			return fmt.Errorf("receipt %s target %q unit %q, want %q", r.RunID, target, tm.Unit, TargetUnits[target])
		}
		if !AllowedMeasurementMethods[tm.Method] {
			return fmt.Errorf("receipt %s target %q has unaccepted method %q", r.RunID, target, tm.Method)
		}
		value, ok := r.Outcome.TargetValue(target)
		if !ok {
			return fmt.Errorf("receipt %s target %q is declared in measured_targets but its numeric field is absent or null; absence is unknown, not a measured zero", r.RunID, target)
		}
		if value < 0 {
			return fmt.Errorf("receipt %s target %q is negative", r.RunID, target)
		}
	}
	if !seen[TargetWallMS] {
		return fmt.Errorf("receipt %s has no measured wall time; predictions must not be stored as observations", r.RunID)
	}
	if r.Outcome.WallMS <= 0 {
		return fmt.Errorf("receipt %s measured wall time must be positive", r.RunID)
	}
	// Values outside MeasuredTargets must not smuggle in an unverified number.
	unmeasuredValues := map[string]float64{
		TargetCPUMS: r.Outcome.CPUMS, TargetPeakRSS: r.Outcome.PeakRSSMB,
		TargetReadMB: r.Outcome.ReadMB, TargetWriteMB: r.Outcome.WriteMB, TargetTempMB: r.Outcome.TempMB,
	}
	for target, value := range unmeasuredValues {
		if !seen[target] && value != 0 {
			return fmt.Errorf("receipt %s has non-zero %q outside measured_targets", r.RunID, target)
		}
	}
	return nil
}

// checkConcernIdentity is the single identity check shared by Receipt.Validate
// and AttachConcern. A concern binding is evidence about one operation attempt:
// the receipt must carry a measured join with a run identity, and all four
// identity fields (run, request, attempt, operation) must agree. Missing
// identity is not matched by treating empty values as equal.
func checkConcernIdentity(r *Receipt, concernJoin JoinContext) error {
	if r == nil {
		return fmt.Errorf("receipt is required")
	}
	if r.RunID == "" {
		return fmt.Errorf("receipt run_id is required for identity binding")
	}
	if r.Join == nil {
		return fmt.Errorf("receipt has no measured run identity; a concern binding cannot be verified against it (use related-only handling)")
	}
	if err := r.Join.Validate(); err != nil {
		return fmt.Errorf("receipt join: %w", err)
	}
	if r.Join.RunID == "" {
		return fmt.Errorf("receipt join has no run_id; a concern binding cannot be verified against an unnamed attempt")
	}
	if r.Join.RunID != r.RunID {
		return fmt.Errorf("receipt run_id %q does not match join run_id %q", r.RunID, r.Join.RunID)
	}
	if concernJoin.RunID == "" {
		return fmt.Errorf("concern binding has no run_id; it cannot be attached as this receipt's identity (use related-only handling)")
	}
	if !r.Join.SameIdentity(concernJoin) {
		return fmt.Errorf("receipt join %q does not match concern join %q", r.Join.Key(), concernJoin.Key())
	}
	return nil
}

// AttachConcern copies a validated concern binding onto a receipt. The join
// identity must agree in all four fields; a mismatch is rejected rather than
// overwritten, because the receipt would otherwise claim an identity it was
// not measured under. The same identity check as Receipt.Validate is used.
func AttachConcern(r *Receipt, b *ConcernBinding) error {
	if r == nil || b == nil {
		return fmt.Errorf("receipt and concern binding are required")
	}
	if err := b.Validate(); err != nil {
		return err
	}
	if err := checkConcernIdentity(r, b.Join); err != nil {
		return err
	}
	if b.Join.Attempt == 0 {
		return fmt.Errorf("concern binding has no attempt; an operation attempt cannot be inferred from an operation name")
	}
	if r.Concern != nil {
		return fmt.Errorf("receipt already has a concern binding; refusing to overwrite")
	}
	r.Concern = b
	return nil
}

// DecodeReceipt decodes one JSON document into a Receipt and checks that every
// target declared in measured_targets has a numeric field actually present in
// the document (absent and null are unknown, not zero). It is the one entry
// used by both the file loader and the JSONL receipt loader, so a CLI path
// cannot bypass the presence check. Semantic validation (Validate) stays a
// separate step.
func DecodeReceipt(raw []byte) (Receipt, error) {
	var receipt Receipt
	if err := json.Unmarshal(raw, &receipt); err != nil {
		return Receipt{}, err
	}
	if err := checkMeasuredFieldsPresent(raw, receipt); err != nil {
		return Receipt{}, err
	}
	return receipt, nil
}

// LoadJSON decodes a JSON file into out. For Receipts it additionally checks
// that every target declared in measured_targets has a numeric field actually
// present in the JSON document: Go's zero values turn an omitted or null field
// into 0, which would silently turn "unmeasured" into "measured zero".
func LoadJSON(path string, out any) error {
	raw, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}
	if receipt, isReceipt := out.(*Receipt); isReceipt {
		decoded, err := DecodeReceipt(raw)
		if err != nil {
			return fmt.Errorf("%s: %w", path, err)
		}
		*receipt = decoded
		return nil
	}
	if err := json.Unmarshal(raw, out); err != nil {
		return fmt.Errorf("decode %s: %w", path, err)
	}
	return nil
}

// jsonFieldPresent reports whether the JSON document carries the numeric field
// for target with an actual number (not absent, not null). Decoding into
// float64 would accept JSON null without an error and leave zero, so the value
// is decoded through a pointer and nil is rejected.
func jsonFieldPresent(raw []byte, field string) bool {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		return false
	}
	outcomeRaw, ok := doc["outcome"]
	if !ok {
		return false
	}
	var outcome map[string]json.RawMessage
	if err := json.Unmarshal(outcomeRaw, &outcome); err != nil {
		return false
	}
	valueRaw, ok := outcome[field]
	if !ok {
		return false
	}
	var value *float64
	if err := json.Unmarshal(valueRaw, &value); err != nil {
		return false
	}
	return value != nil
}

// outcomeJSONField maps a target to its Outcome JSON field.
var outcomeJSONField = map[string]string{
	TargetWallMS:  "wall_ms",
	TargetCPUMS:   "cpu_ms",
	TargetPeakRSS: "peak_rss_mb",
	TargetReadMB:  "logical_read_mb",
	TargetWriteMB: "logical_write_mb",
	TargetTempMB:  "logical_temp_mb",
}

func checkMeasuredFieldsPresent(raw []byte, r Receipt) error {
	for _, target := range r.Outcome.MeasuredTargets {
		field, ok := outcomeJSONField[target]
		if !ok {
			continue
		}
		if !jsonFieldPresent(raw, field) {
			return fmt.Errorf("receipt %s declares %q as measured but the JSON field %q is absent or null; declare it in measured_targets only when it was measured", r.RunID, target, field)
		}
	}
	return nil
}

// SaveJSON writes out as indented JSON, atomically replaced when possible.
func SaveJSON(path string, out any) error {
	raw, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Validate rejects profiles that cannot be executed or that would make the
// prediction meaningless. It is intentionally strict: a silently accepted
// nonsensical profile is indistinguishable from a model error later.
func (w *Workload) Validate() error {
	if w == nil {
		return fmt.Errorf("workload is nil")
	}
	var problems []string
	if w.ID == "" {
		problems = append(problems, "id is required")
	}
	if w.Version != "" && w.Version != SchemaVersion {
		problems = append(problems, fmt.Sprintf("version %q, want %q", w.Version, SchemaVersion))
	}
	if w.Data.Rows <= 0 {
		problems = append(problems, "data.rows must be > 0")
	}
	if w.Data.RowWidthBytes < 8 {
		problems = append(problems, "data.row_width_bytes must be >= 8")
	}
	if w.Data.Rows > 50_000_000 {
		problems = append(problems, "data.rows above 50M are not supported by the reference engine")
	}
	if err := w.Data.Distributions.Quantity.validate("data.distributions.quantity"); err != nil {
		problems = append(problems, err.Error())
	}
	if err := w.Data.Distributions.Category.validate("data.distributions.category"); err != nil {
		problems = append(problems, err.Error())
	}
	if w.Pipeline.Filter.Selectivity <= 0 || w.Pipeline.Filter.Selectivity > 1 {
		problems = append(problems, "pipeline.filter.selectivity must be in (0,1]")
	}
	if w.Pipeline.Filter.Column == "" {
		problems = append(problems, "pipeline.filter.column is required")
	}
	if w.Pipeline.Aggregate.Strategy != StrategyHash && w.Pipeline.Aggregate.Strategy != StrategySort {
		problems = append(problems, fmt.Sprintf("pipeline.aggregate.strategy %q is not %q or %q", w.Pipeline.Aggregate.Strategy, StrategyHash, StrategySort))
	}
	if w.Pipeline.Aggregate.GroupBy == "" {
		problems = append(problems, "pipeline.aggregate.group_by is required")
	}
	expectedGroups := int(math.Min(float64(w.Data.Rows), float64(w.Pipeline.Aggregate.GroupCount)))
	if expectedGroups <= 0 {
		problems = append(problems, "pipeline.aggregate.group_count must be > 0")
	}
	if w.Pipeline.Write.FlushEvery < 0 {
		problems = append(problems, "pipeline.write.flush_every must be >= 0")
	}
	if w.Resources.Parallelism <= 0 {
		problems = append(problems, "resources.parallelism must be >= 1")
	}
	if w.Resources.MemLimitMB <= 0 {
		problems = append(problems, "resources.mem_limit_mb must be >= 1")
	}
	if w.Resources.CPUCount <= 0 {
		problems = append(problems, "resources.cpu_count must be >= 1")
	}
	if w.Resources.Parallelism > w.Resources.CPUCount {
		problems = append(problems, "resources.parallelism exceeds resources.cpu_count")
	}
	if w.Join != nil {
		if err := w.Join.Validate(); err != nil {
			problems = append(problems, "join: "+err.Error())
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("workload %s invalid: %s", w.ID, strings.Join(problems, "; "))
	}
	return nil
}

func (d DistSpec) validate(field string) error {
	switch d.Kind {
	case DistUniform:
		if d.Min >= d.Max {
			return fmt.Errorf("%s: uniform needs min < max", field)
		}
	case DistNormal:
		if d.StdDev <= 0 {
			return fmt.Errorf("%s: normal needs stddev > 0", field)
		}
	case DistZipf:
		if d.S <= 1 || d.N < 1 {
			return fmt.Errorf("%s: zipf needs s > 1 (math/rand requirement) and n >= 1", field)
		}
	case "":
		return fmt.Errorf("%s: kind is required", field)
	default:
		return fmt.Errorf("%s: unknown kind %q", field, d.Kind)
	}
	return nil
}

// InputBytes is the expected logical size of the source file.
func (w *Workload) InputBytes() int64 {
	if w == nil {
		return 0
	}
	return int64(w.Data.Rows) * int64(w.Data.RowWidthBytes)
}

// OutputRows is the expected number of aggregate rows written.
func (w *Workload) OutputRows() int {
	if w == nil {
		return 0
	}
	if w.Pipeline.Write.OutputRows > 0 {
		return w.Pipeline.Write.OutputRows
	}
	return w.Pipeline.Aggregate.GroupCount
}

// StrategySort reports whether the profile declares the sort-based aggregate.
func (w *Workload) StrategySort() bool {
	return w != nil && w.Pipeline.Aggregate.Strategy == StrategySort
}

// MemoryLimitBytes returns the declared memory envelope in bytes.
func (w *Workload) MemoryLimitBytes() int64 {
	return int64(w.Resources.MemLimitMB) * 1024 * 1024
}

// String renders a single-line profile summary.
func (w *Workload) String() string {
	return fmt.Sprintf("%s rows=%d width=%d strategy=%s p=%d mem=%dMB",
		w.ID, w.Data.Rows, w.Data.RowWidthBytes, w.Pipeline.Aggregate.Strategy,
		w.Resources.Parallelism, w.Resources.MemLimitMB)
}

// StrategyMultiplier is a helper kept here so both the model and the
// recommendation command agree on what a strategy means.
func StrategyMultiplier(strategy string) float64 {
	if strategy == StrategySort {
		return 1.0
	}
	return 0.0
}

// WorkloadFingerprint hashes the declared workload identity. The display ID is
// excluded so that two receipts of the same declared workload can be detected
// even when a producer renames the profile id.
func WorkloadFingerprint(w *Workload) string {
	if w == nil {
		return ""
	}
	canonical := struct {
		Data      DataSpec          `json:"data"`
		Pipeline  PipelineSpec      `json:"pipeline"`
		Resources Resources         `json:"resources"`
		Identity  *WorkloadIdentity `json:"identity,omitempty"`
	}{w.Data, w.Pipeline, w.Resources, w.Identity}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// EnvironmentFingerprint hashes the machine and measurement mechanism. Wall
// load and measurement time are not included: those are covariates, not
// identity. A different fingerprint means calibration and comparison are not
// unconditionally interchangeable.
func EnvironmentFingerprint(r *Receipt) string {
	if r == nil {
		return ""
	}
	// Per-target unit/method/boundary is part of the measurement identity:
	// "process wall clock, minimum over rounds" and "startup-inclusive wall"
	// are different measurements of the same run.
	targets := make([]string, 0, len(r.Outcome.Measurement.Targets))
	for name := range r.Outcome.Measurement.Targets {
		targets = append(targets, name)
	}
	sort.Strings(targets)
	type envBound struct {
		Unit     string `json:"unit"`
		Method   string `json:"method"`
		Boundary string `json:"boundary"`
	}
	perTarget := map[string]envBound{}
	for _, name := range targets {
		tm := r.Outcome.Measurement.Targets[name]
		perTarget[name] = envBound{tm.Unit, tm.Method, tm.Boundary}
	}
	canonical := struct {
		MachineID string              `json:"machine_id"`
		Method    string              `json:"method"`
		OS        string              `json:"os"`
		Arch      string              `json:"arch"`
		CPUCount  int                 `json:"cpu_count"`
		Targets   map[string]envBound `json:"targets"`
	}{r.MachineID, r.Outcome.Measurement.Method, r.Outcome.Measurement.OS,
		r.Outcome.Measurement.Arch, r.Outcome.Measurement.CPUCount, perTarget}
	raw, err := json.Marshal(canonical)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
