package main

import (
	"bytes"
	"encoding/json"
	"sort"
)

// capabilityDispatchSchema names the reference dispatch metadata. It is not
// an accepted Capability Contract and not a production dispatch plan: it
// carries the projected identity of a group unit so a transport can detect
// whether that identity arrived unchanged.
const capabilityDispatchSchema = "tei.infrastructure.capability-dispatch/v0"

// capabilityDispatch is the identity metadata attached to one plugin request.
// The host derives it from the candidate projection; the plugin echoes it.
type capabilityDispatch struct {
	Schema              string   `json:"schema"`
	ContractID          string   `json:"contractId"`
	ContractVersion     string   `json:"contractVersion"`
	ContractFingerprint string   `json:"contractFingerprint"`
	ProviderPluginID    string   `json:"providerPluginId"`
	ProviderVersion     string   `json:"providerVersion"`
	RequestSchema       string   `json:"requestSchema"`
	ResultSchema        string   `json:"resultSchema"`
	PayloadCodec        string   `json:"payloadCodec"`
	PayloadSHA256       string   `json:"payloadSha256"`
	NotAuthority        []string `json:"notAuthority"`
}

// capabilityDispatchNotAuthority lists what an echo of this metadata does not
// establish. It is carried with every dispatch so a reader cannot read the
// echo as conformance or runtime authority.
var capabilityDispatchNotAuthority = []string{
	"dispatch-is-not-an-accepted-contract",
	"echo-is-not-conformance-evidence",
	"echo-is-not-runtime-authority",
	"transport-success-does-not-establise-the-effect",
}

// newCapabilityDispatch derives the dispatch metadata of one projected
// candidate for one request payload.
func newCapabilityDispatch(candidate capabilityCandidate, payload []byte) (capabilityDispatch, error) {
	if candidate.Provider.PluginID == "" || candidate.ContractFingerprint == "" {
		return capabilityDispatch{}, refuse("CAPABILITY_DISPATCH_UNPROJECTED",
			"candidate %s has no projected provider identity", candidate.ContractID)
	}
	return capabilityDispatch{
		Schema:              capabilityDispatchSchema,
		ContractID:          candidate.ContractID,
		ContractVersion:     candidate.ContractVersion,
		ContractFingerprint: candidate.ContractFingerprint,
		ProviderPluginID:    candidate.Provider.PluginID,
		ProviderVersion:     candidate.Provider.Version,
		RequestSchema:       candidate.RequestSchema,
		ResultSchema:        candidate.ResultSchema,
		PayloadCodec:        "application/json",
		PayloadSHA256:       digestBytes(payload),
		NotAuthority:        capabilityDispatchNotAuthority,
	}, nil
}

// verifyCapabilityDispatchEcho compares the echo with the dispatch the host
// sent. Any difference is identity drift and refused. The verification says the
// metadata arrived unchanged; it says nothing about the plugin's conformance.
func verifyCapabilityDispatchEcho(sent capabilityDispatch, echoed *capabilityDispatch) error {
	if echoed == nil {
		return refuse("CAPABILITY_ECHO_MISSING",
			"plugin did not echo the capability dispatch; the reference transport cannot confirm the identity arrived")
	}
	fields := []struct {
		name string
		sent string
		echo string
	}{
		{"schema", sent.Schema, echoed.Schema},
		{"contractId", sent.ContractID, echoed.ContractID},
		{"contractVersion", sent.ContractVersion, echoed.ContractVersion},
		{"contractFingerprint", sent.ContractFingerprint, echoed.ContractFingerprint},
		{"providerPluginId", sent.ProviderPluginID, echoed.ProviderPluginID},
		{"providerVersion", sent.ProviderVersion, echoed.ProviderVersion},
		{"requestSchema", sent.RequestSchema, echoed.RequestSchema},
		{"resultSchema", sent.ResultSchema, echoed.ResultSchema},
		{"payloadCodec", sent.PayloadCodec, echoed.PayloadCodec},
		{"payloadSha256", sent.PayloadSHA256, echoed.PayloadSHA256},
	}
	for _, field := range fields {
		if field.sent != field.echo {
			return refuse("CAPABILITY_ECHO_MISMATCH",
				"capability dispatch field %s drifted: sent %q, echoed %q", field.name, field.sent, field.echo)
		}
	}
	return nil
}

// capabilityEchoEqual is the pure comparison used by tests that do not want a
// *Refusal wrapper.
func capabilityEchoEqual(a, b capabilityDispatch) bool {
	left, errA := canonicalJSON(a)
	right, errB := canonicalJSON(b)
	return errA == nil && errB == nil && string(left) == string(right)
}

// mergeCapabilityIntoRequest inserts the dispatch metadata into one request
// object. The original fields are preserved; the request stays a JSON object.
func mergeCapabilityIntoRequest(raw []byte, dispatch capabilityDispatch) ([]byte, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	var request map[string]any
	if err := decoder.Decode(&request); err != nil {
		return nil, refuse("INVOKE_REQUEST_UNREADABLE", "decode the request object: %v", err)
	}
	encoded, err := json.Marshal(dispatch)
	if err != nil {
		return nil, refuse("CAPABILITY_DISPATCH_ENCODE_FAILED", "encode the dispatch: %v", err)
	}
	var dispatchObject map[string]any
	if err := json.Unmarshal(encoded, &dispatchObject); err != nil {
		return nil, refuse("CAPABILITY_DISPATCH_ENCODE_FAILED", "decode the dispatch: %v", err)
	}
	request["capability"] = dispatchObject
	merged, err := json.Marshal(request)
	if err != nil {
		return nil, refuse("INVOKE_REQUEST_UNREADABLE", "encode the request object: %v", err)
	}
	return merged, nil
}

// sortedStrings is a small deterministic helper used by dispatch tests.
func sortedStrings(values []string) []string {
	out := append([]string{}, values...)
	sort.Strings(out)
	return out
}
