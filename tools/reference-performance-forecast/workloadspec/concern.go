package workloadspec

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// This file defines the boundary between the cross-cutting concern engine
// (internal/concern, TEI) and performance prediction. The concern engine
// reports what each contribution said in one run; it does not measure the
// provider, the database, or the business effect. Prediction may reuse the
// join identity and explicitly declared numeric facts, and must not turn
// handler duration or reported counts into provider performance, end-to-end
// latency, CPU/RSS/IO evidence, or business success.

// ErrConcernHasNoPerformanceMeasurement is returned whenever a caller tries to
// treat a concern binding as an observed performance measurement.
var ErrConcernHasNoPerformanceMeasurement = fmt.Errorf(
	"concern records contain contribution handler facts, not an observed operation/provider performance measurement; measure the operation independently and keep predicted and observed values in separate fields")

// JoinContext is the correlation identity shared by one operation attempt.
// It is the only concern-derived identity that performance receipts may copy.
type JoinContext struct {
	OperationName string `json:"operation_name,omitempty"`
	RequestID     string `json:"request_id,omitempty"`
	Attempt       int    `json:"attempt,omitempty"`
	RunID         string `json:"run_id,omitempty"`
}

// Validate rejects negative attempts. All other fields are optional because a
// caller may not track them; the point is not to invent them.
func (j JoinContext) Validate() error {
	if j.Attempt < 0 {
		return fmt.Errorf("join attempt must be >= 0")
	}
	return nil
}

// SameIdentity reports whether both values name the same operation attempt in
// all four identity fields. Empty fields are not wildcards: a binding that
// omits a field does not match a receipt that declares it. This is the one
// comparison used by Receipt.Validate and AttachConcern, so a directly
// embedded binding cannot be verified by run_id alone.
func (j JoinContext) SameIdentity(other JoinContext) bool {
	return j.OperationName == other.OperationName &&
		j.RequestID == other.RequestID &&
		j.Attempt == other.Attempt &&
		j.RunID == other.RunID
}

// Key returns a stable identity string for grouping receipts. It never
// contains values derived from concern measurements.
func (j JoinContext) Key() string {
	parts := []string{}
	if j.OperationName != "" {
		parts = append(parts, "op="+j.OperationName)
	}
	if j.RequestID != "" {
		parts = append(parts, "request="+j.RequestID)
	}
	if j.RunID != "" {
		parts = append(parts, "run="+j.RunID)
	}
	if j.Attempt != 0 {
		parts = append(parts, fmt.Sprintf("attempt=%d", j.Attempt))
	}
	return strings.Join(parts, "|")
}

// Concern kind/join/role/status/delivery vocabularies copied from the concern
// contract. Unknown values are rejected rather than mapped by guesswork.
var (
	knownConcernKinds = map[string]bool{
		"authentication": true, "authorization": true, "inspection": true,
		"audit": true, "notification": true, "metrics": true, "transaction": true,
	}
	knownConcernJoins = map[string]bool{
		"before-effect": true, "transaction": true, "after-effect": true,
	}
	knownConcernRoles = map[string]bool{
		"guard": true, "observer": true, "boundary": true,
	}
	knownConcernStatuses = map[string]bool{
		"applied": true, "warned": true, "refused": true, "failed": true,
		"skipped-unresolved": true, "not-reached": true,
	}
	knownConcernDeliveries = map[string]bool{
		"": true, "not-attempted": true, "sent": true, "acknowledged": true, "unknown": true,
	}
)

// ConcernRecord mirrors internal/concern.Record. Only fields that concern
// actually reports are present; in particular there is no provider latency,
// row count, or CPU field, and this schema does not invent one.
type ConcernRecord struct {
	Contribution  string           `json:"contribution"`
	Kind          string           `json:"kind"`
	Join          string           `json:"join"`
	Role          string           `json:"role"`
	Required      bool             `json:"required"`
	Status        string           `json:"status"`
	Code          string           `json:"code,omitempty"`
	Message       string           `json:"message,omitempty"`
	Delivery      string           `json:"delivery,omitempty"`
	Counts        map[string]int64 `json:"counts,omitempty"`
	DurationMS    int64            `json:"durationMs"`
	EffectApplied bool             `json:"effectApplied"`
	EffectUnknown bool             `json:"effectUnknown,omitempty"`
}

// Validate checks that the record uses declared vocabulary and non-negative
// handler duration. It does not certify what the contribution reported.
func (r ConcernRecord) Validate() error {
	var problems []string
	if r.Contribution == "" {
		problems = append(problems, "contribution is required")
	}
	if !knownConcernKinds[r.Kind] {
		problems = append(problems, fmt.Sprintf("unknown kind %q", r.Kind))
	}
	if !knownConcernJoins[r.Join] {
		problems = append(problems, fmt.Sprintf("unknown join %q", r.Join))
	}
	if !knownConcernRoles[r.Role] {
		problems = append(problems, fmt.Sprintf("unknown role %q", r.Role))
	}
	if !knownConcernStatuses[r.Status] {
		problems = append(problems, fmt.Sprintf("unknown status %q", r.Status))
	}
	if !knownConcernDeliveries[r.Delivery] {
		problems = append(problems, fmt.Sprintf("unknown delivery %q", r.Delivery))
	}
	if r.DurationMS < 0 {
		problems = append(problems, "durationMs must be >= 0")
	}
	if len(problems) > 0 {
		return fmt.Errorf("concern record %q invalid: %s", r.Contribution, strings.Join(problems, "; "))
	}
	return nil
}

// ConcernCountDeclaration gives a reported count a unit and a source. The
// prediction may use only counts whose unit and source were declared; an
// undeclared number is treated as an opaque fact and rejected as a feature.
type ConcernCountDeclaration struct {
	Name   string `json:"name"`
	Unit   string `json:"unit"`
	Source string `json:"source"`
}

// ConcernBinding is what one operation attempt contributes to a receipt:
// correlation identity plus records and count declarations. It deliberately
// has no measured Outcome, wall time, RSS, or CPU field.
type ConcernBinding struct {
	Join              JoinContext               `json:"join"`
	Records           []ConcernRecord           `json:"records"`
	CountDeclarations []ConcernCountDeclaration `json:"count_declarations,omitempty"`
}

// Validate checks the vocabulary and requires every reported count to have a
// declared unit and source before it can be used as a feature.
func (b *ConcernBinding) Validate() error {
	if err := b.Join.Validate(); err != nil {
		return err
	}
	declared := map[string]ConcernCountDeclaration{}
	for _, d := range b.CountDeclarations {
		if d.Name == "" || d.Unit == "" || d.Source == "" {
			return fmt.Errorf("count declaration %q needs name, unit and source", d.Name)
		}
		if _, dup := declared[d.Name]; dup {
			return fmt.Errorf("duplicate count declaration %q", d.Name)
		}
		declared[d.Name] = d
	}
	for _, r := range b.Records {
		if err := r.Validate(); err != nil {
			return err
		}
	}
	// Reported counts may be recorded without declarations: the concern tool
	// reports numbers it observed, and the binding must be able to carry them.
	// FeatureCounts() is where the declaration requirement is enforced, because
	// only declared counts may influence a prediction.
	_ = declared
	return nil
}

// DeclaredCountValue is a numeric fact with its unit and source, suitable for
// using as a declared feature. It is not a measured performance value.
type DeclaredCountValue struct {
	Name   string `json:"name"`
	Unit   string `json:"unit"`
	Source string `json:"source"`
	Value  int64  `json:"value"`
	From   string `json:"from_contribution"`
}

// FeatureCounts returns only counts that are declared with unit and source.
// It never returns handler duration or status as a performance value.
func (b *ConcernBinding) FeatureCounts() ([]DeclaredCountValue, error) {
	if err := b.Validate(); err != nil {
		return nil, err
	}
	declared := map[string]ConcernCountDeclaration{}
	for _, d := range b.CountDeclarations {
		declared[d.Name] = d
	}
	for _, r := range b.Records {
		for name := range r.Counts {
			if _, ok := declared[name]; !ok {
				return nil, fmt.Errorf("count %q in contribution %q has no declaration (unit/source); it cannot be used as a feature", name, r.Contribution)
			}
		}
	}
	var out []DeclaredCountValue
	for _, r := range b.Records {
		for name, value := range r.Counts {
			d := declared[name]
			out = append(out, DeclaredCountValue{Name: name, Unit: d.Unit, Source: d.Source, Value: value, From: r.Contribution})
		}
	}
	return out, nil
}

// HandlerDurationMS returns the engine-clock duration of one contribution's
// handler. The name states the boundary: it is handler time, not operation
// latency, provider time, CPU, or effect duration.
func (b *ConcernBinding) HandlerDurationMS(contribution string) (int64, bool) {
	for _, r := range b.Records {
		if r.Contribution == contribution {
			return r.DurationMS, true
		}
	}
	return 0, false
}

// AsMeasuredOutcome always fails. A concern binding cannot become an observed
// Outcome; a caller that needs performance must measure the operation at its
// own boundary and keep the result separate from this binding.
func (b *ConcernBinding) AsMeasuredOutcome() (Outcome, error) {
	return Outcome{}, ErrConcernHasNoPerformanceMeasurement
}

// LoadConcernFixture reads a concern fixture JSON from disk. Used by tests and
// by tools that ingest already-recorded concern JSONL; it never fabricates a
// missing field.
func LoadConcernFixture(path string) (*ConcernBinding, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var binding ConcernBinding
	if err := json.Unmarshal(raw, &binding); err != nil {
		return nil, err
	}
	if err := binding.Validate(); err != nil {
		return nil, err
	}
	return &binding, nil
}
