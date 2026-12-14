package workloadspec

import (
	"encoding/json"
	"fmt"
	"os"
)

// ConcernToolOutput is the JSON printed by the reference concern tool
// (tools/reference-concern-chain). It is not a measurement of provider or
// business performance; it records what the contributions reported for one
// operation attempt.
//
// Only the fields the tool actually emits are modelled. In particular there is
// no observed wall/CPU/RSS field and no provider latency field; this loader does
// not invent one.
type ConcernToolOutput struct {
	Mode            string          `json:"mode"`
	Operation       string          `json:"operation"`
	Records         []ConcernRecord `json:"records"`
	Failure         json.RawMessage `json:"failure,omitempty"`
	AuthorityLimits []string        `json:"authorityLimits,omitempty"`
}

// LoadConcernToolOutput reads an actual concern tool output file and validates
// the closed vocabulary of every record.
func LoadConcernToolOutput(path string) (*ConcernToolOutput, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out ConcernToolOutput
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, fmt.Errorf("decode concern tool output %s: %w", path, err)
	}
	if out.Operation == "" {
		return nil, fmt.Errorf("concern tool output has no operation")
	}
	if len(out.Records) == 0 {
		return nil, fmt.Errorf("concern tool output has no records")
	}
	for _, record := range out.Records {
		if err := record.Validate(); err != nil {
			return nil, fmt.Errorf("concern tool output: %w", err)
		}
	}
	return &out, nil
}

// Binding converts the tool output into the concern binding that may be
// attached to a performance receipt. RequestID/Attempt are not emitted by the
// reference tool, so they remain empty rather than being guessed.
func (o *ConcernToolOutput) Binding() (*ConcernBinding, error) {
	if o == nil {
		return nil, fmt.Errorf("concern tool output is nil")
	}
	binding := &ConcernBinding{
		Join:    JoinContext{OperationName: o.Operation},
		Records: o.Records,
	}
	if err := binding.Validate(); err != nil {
		return nil, err
	}
	return binding, nil
}

// HasCounts reports whether any recorded contribution reported numeric counts.
// The reference tool currently reports none; a future version that does must
// declare unit/source before the count can be used as a feature.
func (o *ConcernToolOutput) HasCounts() bool {
	for _, record := range o.Records {
		if len(record.Counts) > 0 {
			return true
		}
	}
	return false
}
