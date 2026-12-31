package operations

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/realization"
)

// DBRealizationMeasurementSchemaVersion identifies the declared observation
// record that a caller may supply to the realization plan.
const DBRealizationMeasurementSchemaVersion = "tei.db-realization.measurement/v0"

// DBRealizationRevisionMeasurementSchemaVersion adds declaration attribution.
// v0 remains readable; an old observation is never treated as version-matched.
const DBRealizationRevisionMeasurementSchemaVersion = "tei.db-realization.measurement/v1"

// DBRealizationMeasurementEffect states what such a record is: an observation
// made elsewhere and declared here. This projection reads and attaches it; it
// does not measure, verify the measurement, or average several of them.
const DBRealizationMeasurementEffect = "declared-observation"

// DBRealizationMeasurement is one declared performance observation, bound to a
// realization by its full identity (target, provider, form and callable object).
//
// The identity fields are explicit so a measurement cannot drift onto a form the
// caller did not measure. datasetDigest, workloadDigest and expectedDigest keep
// the comparison conditions with the numbers: a p50 without them is not a
// comparable measurement.
type DBRealizationMeasurement struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`

	Database core.CanonicalID             `json:"database"`
	Contract core.CanonicalID             `json:"contract"`
	Query    core.LocalName               `json:"query"`
	Provider environment.DatabaseProvider `json:"provider"`
	Form     realization.DBExecutionForm  `json:"form"`
	// Callable is the database object identity for a callable form and empty
	// for the native SQL form.
	Callable string `json:"callable,omitempty"`

	DatasetDigest  string `json:"datasetDigest"`
	WorkloadDigest string `json:"workloadDigest"`
	// ExpectedDigest identifies the independent Expected the measured run was
	// compared with. A measurement without it is refused.
	ExpectedDigest string `json:"expectedDigest"`

	// These v1 fields identify the declarations used, not the observed body of
	// an external routine or its dependencies.
	ContractSignature      string `json:"contractSignature,omitempty"`
	DeclarationFingerprint string `json:"declarationFingerprint,omitempty"`
	// InputFingerprint identifies the typed inputs bound to the measured run.
	// Empty means they were not identified, and such a record compares with none.
	InputFingerprint string `json:"inputFingerprint,omitempty"`

	SampleCount     int    `json:"sampleCount"`
	P50Microseconds int64  `json:"p50Microseconds"`
	P95Microseconds int64  `json:"p95Microseconds"`
	MeasuredAt      string `json:"measuredAt"`
	Host            string `json:"host"`
	ProviderVersion string `json:"providerVersion,omitempty"`
	Notes           string `json:"notes,omitempty"`
}

// DBRealizationMeasurementBinding is the identity a measurement and a candidate
// must share. It is derived from the measurement's fields and from a candidate.
type DBRealizationMeasurementBinding struct {
	Target   realization.ContractQueryTarget
	Provider environment.DatabaseProvider
	Form     realization.DBExecutionForm
	Callable string
}

func (m DBRealizationMeasurement) Binding() DBRealizationMeasurementBinding {
	return DBRealizationMeasurementBinding{
		Target: realization.ContractQueryTarget{
			Database: m.Database,
			Contract: m.Contract,
			Query:    m.Query,
		},
		Provider: m.Provider,
		Form:     m.Form,
		Callable: m.Callable,
	}
}

func (b DBRealizationMeasurementBinding) Identity() string {
	callable := ""
	if b.Form.Callable() {
		callable = "/" + b.Callable
	}
	return b.Target.Identity() + "/" + string(b.Form) + "/" + string(b.Provider) + callable
}

// DBRealizationPerformanceState is the candidate's measured performance state.
//
// Measured is false when no supplied record matches the candidate. When it is
// true, every matching record is listed; records from different datasets or
// workloads are different questions and are never averaged into one number.
type DBRealizationPerformanceState struct {
	Measured     bool                       `json:"measured"`
	Measurements []DBRealizationMeasuredRun `json:"measurements,omitempty"`
	// Reason explains an unmeasured candidate. It is absent when Measured is
	// true, so "no reason" is not read as "unmeasured".
	Reason string `json:"reason,omitempty"`
}

// DBRealizationMeasuredRun is one attached measurement without its identity
// fields (the candidate carries the identity).
type DBRealizationMeasuredRun struct {
	ContractSignature      string `json:"contractSignature,omitempty"`
	DeclarationFingerprint string `json:"declarationFingerprint,omitempty"`
	DeclarationMatch       string `json:"declarationMatch"`

	DatasetDigest   string `json:"datasetDigest"`
	WorkloadDigest  string `json:"workloadDigest"`
	ExpectedDigest  string `json:"expectedDigest"`
	SampleCount     int    `json:"sampleCount"`
	P50Microseconds int64  `json:"p50Microseconds"`
	P95Microseconds int64  `json:"p95Microseconds"`
	MeasuredAt      string `json:"measuredAt"`
	Host            string `json:"host"`
	ProviderVersion string `json:"providerVersion,omitempty"`
	Notes           string `json:"notes,omitempty"`
}

// DBRealizationUnmatchedMeasurement names a supplied measurement that no
// declared candidate matched, with the identity the matching used. It is
// reported rather than dropped: a typo in the form or callable name must be
// visible.
type DBRealizationUnmatchedMeasurement struct {
	Identity string `json:"identity"`
	Reason   string `json:"reason"`
}

// ReadDBRealizationMeasurements reads and validates measurement records from
// the given files. It fails closed: an unreadable, unknown-field, missing or
// inconsistent record is an error naming the file, not a measurement dropped.
func ReadDBRealizationMeasurements(paths []string) ([]DBRealizationMeasurement, error) {
	var blobs [][]byte
	var sources []string
	for _, path := range paths {
		encoded, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("cannot read measurement file %s: %w", path, err)
		}
		blobs = append(blobs, encoded)
		sources = append(sources, path)
	}
	return readDBRealizationMeasurements(blobs, sources)
}

// ReadDBRealizationMeasurementsFromBytes reads measurement records from
// already-read bytes. A producer uses it so the bytes it built are accepted by
// exactly the intake the plan uses, without writing a file first.
func ReadDBRealizationMeasurementsFromBytes(blobs [][]byte) ([]DBRealizationMeasurement, error) {
	sources := make([]string, len(blobs))
	for i := range sources {
		sources[i] = fmt.Sprintf("measurement record %d", i+1)
	}
	return readDBRealizationMeasurements(blobs, sources)
}

func readDBRealizationMeasurements(blobs [][]byte, sources []string) ([]DBRealizationMeasurement, error) {
	var out []DBRealizationMeasurement
	seen := map[[4]string]string{}
	for i, encoded := range blobs {
		source := sources[i]
		decoder := json.NewDecoder(bytes.NewReader(encoded))
		decoder.DisallowUnknownFields()
		var measurement DBRealizationMeasurement
		// A missing or null percentile is not a measured zero. Preserve
		// the existing value fields for typed producers and consumers, and
		// check presence at the JSON intake shared by both schema versions.
		wire := struct {
			*DBRealizationMeasurement
			P50 *int64 `json:"p50Microseconds"`
			P95 *int64 `json:"p95Microseconds"`
		}{DBRealizationMeasurement: &measurement}
		if err := decoder.Decode(&wire); err != nil {
			return nil, fmt.Errorf("measurement %s is not a valid measurement record: %w", source, err)
		}
		if err := decoder.Decode(new(json.RawMessage)); err != io.EOF {
			return nil, fmt.Errorf("measurement %s must contain exactly one JSON record", source)
		}
		if wire.P50 == nil || wire.P95 == nil {
			return nil, fmt.Errorf("measurement %s requires non-null p50Microseconds and p95Microseconds", source)
		}
		measurement.P50Microseconds = *wire.P50
		measurement.P95Microseconds = *wire.P95
		if err := ValidateDBRealizationMeasurement(measurement); err != nil {
			return nil, fmt.Errorf("measurement %s: %w", source, err)
		}
		identity := measurement.Binding().Identity()
		// An array, not a joined string: a digest may contain any separator.
		condition := [4]string{identity, measurement.DatasetDigest, measurement.WorkloadDigest, measurement.ExpectedDigest}
		if previous, exists := seen[condition]; exists {
			return nil, fmt.Errorf(
				"measurement %s and %s declare the same identity and the same dataset/workload/Expected for %s; two identical conditions are ambiguous",
				previous, source, identity,
			)
		}
		seen[condition] = source
		out = append(out, measurement)
	}
	return out, nil
}

// ValidateDBRealizationMeasurement checks the fields a comparable measurement
// needs. It does not check the numbers against anything: a measurement is an
// observation declared by the caller, and this projection cannot re-run it.
func ValidateDBRealizationMeasurement(m DBRealizationMeasurement) error {
	switch m.SchemaVersion {
	case DBRealizationMeasurementSchemaVersion:
		if m.ContractSignature != "" || m.DeclarationFingerprint != "" || m.InputFingerprint != "" {
			return fmt.Errorf("v0 measurement cannot carry declaration attribution")
		}
	case DBRealizationRevisionMeasurementSchemaVersion:
		if !validMeasurementFingerprint(m.ContractSignature) || !validMeasurementFingerprint(m.DeclarationFingerprint) {
			return fmt.Errorf("v1 measurement requires sha256 contractSignature and declarationFingerprint")
		}
		if m.InputFingerprint != "" && !validMeasurementFingerprint(m.InputFingerprint) {
			return fmt.Errorf("inputFingerprint must be sha256 when present")
		}
	default:
		return fmt.Errorf("unsupported measurement schemaVersion %q", m.SchemaVersion)
	}
	if m.Effect != DBRealizationMeasurementEffect {
		return fmt.Errorf("effect must be %s, not %q", DBRealizationMeasurementEffect, m.Effect)
	}
	if m.Database == "" || m.Contract == "" || m.Query == "" {
		return fmt.Errorf("database, contract and query must all be declared")
	}
	if !m.Provider.Known() {
		return fmt.Errorf("provider %q is not defined", m.Provider)
	}
	if !m.Form.Known() {
		return fmt.Errorf("form %q is not defined", m.Form)
	}
	if m.Form.Callable() {
		callable, err := realization.ParseContractQueryCallable(m.Callable)
		if err != nil {
			return fmt.Errorf("a callable form needs a callable object identity: %w", err)
		}
		m.Callable = callable.Identity()
	} else if m.Callable != "" {
		return fmt.Errorf("the native SQL form does not name a callable object, not %q", m.Callable)
	}
	if strings.TrimSpace(m.DatasetDigest) == "" {
		return fmt.Errorf("datasetDigest is required: a measurement without its dataset is not comparable")
	}
	if strings.TrimSpace(m.WorkloadDigest) == "" {
		return fmt.Errorf("workloadDigest is required: a measurement without its workload is not comparable")
	}
	if strings.TrimSpace(m.ExpectedDigest) == "" {
		return fmt.Errorf("expectedDigest is required: a measurement without the independent Expected it was compared with is not acceptable")
	}
	if m.SampleCount <= 0 {
		return fmt.Errorf("sampleCount must be positive, not %d", m.SampleCount)
	}
	if m.P50Microseconds < 0 || m.P95Microseconds < 0 {
		return fmt.Errorf("percentiles must not be negative")
	}
	if m.P50Microseconds > m.P95Microseconds {
		return fmt.Errorf("p50Microseconds %d is larger than p95Microseconds %d", m.P50Microseconds, m.P95Microseconds)
	}
	if _, err := time.Parse(time.RFC3339, m.MeasuredAt); err != nil {
		return fmt.Errorf("measuredAt must be RFC3339: %w", err)
	}
	if strings.TrimSpace(m.Host) == "" {
		return fmt.Errorf("host is required: where the measurement was taken is part of its qualification")
	}
	return nil
}

// validMeasurementFingerprint checks the representation, not its provenance.
func validMeasurementFingerprint(value string) bool {
	if !strings.HasPrefix(value, "sha256:") || len(value) != len("sha256:")+64 {
		return false
	}
	_, err := hex.DecodeString(strings.TrimPrefix(value, "sha256:"))
	return err == nil && value == strings.ToLower(value)
}
