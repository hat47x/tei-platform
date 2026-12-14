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
//
// PayloadSHA256 covers the canonical request object with this field set to the
// empty string: the metadata is carried inside the payload, so the digest cannot
// cover itself. The normalization rule is: JSON object decoded with
// json.Decoder.UseNumber (number literals preserved), duplicate keys follow the
// decoder's last-occurrence rule, then encoded by encoding/json (sorted keys,
// compact). PlatformOperation is compared with the request's op by the plugin.
type capabilityDispatch struct {
	Schema              string   `json:"schema"`
	ContractID          string   `json:"contractId"`
	ContractVersion     string   `json:"contractVersion"`
	ContractFingerprint string   `json:"contractFingerprint"`
	ProviderPluginID    string   `json:"providerPluginId"`
	ProviderVersion     string   `json:"providerVersion"`
	Operation           string   `json:"operation"`
	RequestSchema       string   `json:"requestSchema"`
	ResultSchema        string   `json:"resultSchema"`
	PayloadCodec        string   `json:"payloadCodec"`
	PayloadSHA256       string   `json:"payloadSha256"`
	NotAuthority        []string `json:"notAuthority"`
}

// UnmarshalJSON rejects unknown fields: extra metadata is a difference, not
// noise. Without this, an echo could carry fields the host never sent.
func (d *capabilityDispatch) UnmarshalJSON(data []byte) error {
	type alias capabilityDispatch
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var decoded alias
	if err := decoder.Decode(&decoded); err != nil {
		return err
	}
	*d = capabilityDispatch(decoded)
	return nil
}

// capabilityDispatchNotAuthority lists what an echo of this metadata does not
// establish. It is carried with every dispatch so a reader cannot read the
// echo as conformance or runtime authority.
var capabilityDispatchNotAuthority = []string{
	"dispatch-is-not-an-accepted-contract",
	"echo-is-not-conformance-evidence",
	"echo-is-not-runtime-authority",
	"transport-success-does-not-establish-the-effect",
}

// decodeRequestObject decodes one JSON object with UseNumber so integer
// literals larger than float64's exact range survive re-encoding.
func decodeRequestObject(raw []byte) (map[string]any, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var request map[string]any
	if err := decoder.Decode(&request); err != nil {
		return nil, refuse("CAPABILITY_PAYLOAD_UNREADABLE", "decode the request object: %v", err)
	}
	if request == nil {
		return nil, refuse("CAPABILITY_PAYLOAD_UNREADABLE", "the request is not a JSON object")
	}
	return request, nil
}

// payloadDigestOfRequestObject returns the digest of the normalization rule
// above with capability.payloadSha256 cleared.
func payloadDigestOfRequestObject(request map[string]any) (string, error) {
	capability, ok := request["capability"].(map[string]any)
	if !ok {
		return "", refuse("CAPABILITY_PAYLOAD_UNREADABLE", "the request has no capability object")
	}
	capability["payloadSha256"] = ""
	raw, err := json.Marshal(request)
	if err != nil {
		return "", refuse("CAPABILITY_PAYLOAD_UNREADABLE", "encode the request object: %v", err)
	}
	return digestBytes(raw), nil
}

// payloadDigestOfRawRequest is the plugin-side recomputation of the digest
// from the bytes it actually received.
func payloadDigestOfRawRequest(raw []byte) (string, error) {
	request, err := decodeRequestObject(raw)
	if err != nil {
		return "", err
	}
	return payloadDigestOfRequestObject(request)
}

// prepareCapabilityDispatch derives the dispatch metadata and the request bytes
// that carry it. The digest is computed over the canonical request after the
// metadata is inserted, so it covers the bytes that are sent (except for the
// digest field itself). The host self-checks the digest before returning.
func prepareCapabilityDispatch(candidate capabilityCandidate, operation string, raw []byte) (capabilityDispatch, []byte, error) {
	if candidate.Provider.PluginID == "" || candidate.ContractFingerprint == "" {
		return capabilityDispatch{}, nil, refuse("CAPABILITY_DISPATCH_UNPROJECTED",
			"candidate %s has no projected provider identity", candidate.ContractID)
	}
	request, err := decodeRequestObject(raw)
	if err != nil {
		return capabilityDispatch{}, nil, err
	}
	dispatch := capabilityDispatch{
		Schema:              capabilityDispatchSchema,
		ContractID:          candidate.ContractID,
		ContractVersion:     candidate.ContractVersion,
		ContractFingerprint: candidate.ContractFingerprint,
		ProviderPluginID:    candidate.Provider.PluginID,
		ProviderVersion:     candidate.Provider.Version,
		Operation:           operation,
		RequestSchema:       candidate.RequestSchema,
		ResultSchema:        candidate.ResultSchema,
		PayloadCodec:        "application/json",
		NotAuthority:        capabilityDispatchNotAuthority,
	}
	encoded, err := json.Marshal(dispatch)
	if err != nil {
		return capabilityDispatch{}, nil, refuse("CAPABILITY_DISPATCH_ENCODE_FAILED", "encode the dispatch: %v", err)
	}
	var capabilityObject map[string]any
	if err := json.Unmarshal(encoded, &capabilityObject); err != nil {
		return capabilityDispatch{}, nil, refuse("CAPABILITY_DISPATCH_ENCODE_FAILED", "decode the dispatch: %v", err)
	}
	request["capability"] = capabilityObject
	digest, err := payloadDigestOfRequestObject(request)
	if err != nil {
		return capabilityDispatch{}, nil, err
	}
	dispatch.PayloadSHA256 = digest
	capabilityObject["payloadSha256"] = digest
	sent, err := json.Marshal(request)
	if err != nil {
		return capabilityDispatch{}, nil, refuse("CAPABILITY_PAYLOAD_UNREADABLE", "encode the request object: %v", err)
	}
	// The host refuses before sending if its own normalization disagrees.
	recomputed, err := payloadDigestOfRawRequest(sent)
	if err != nil {
		return capabilityDispatch{}, nil, err
	}
	if recomputed != dispatch.PayloadSHA256 {
		return capabilityDispatch{}, nil, refuse("CAPABILITY_PAYLOAD_DIGEST_MISMATCH",
			"the dispatch digest does not cover the request bytes: %s != %s", dispatch.PayloadSHA256, recomputed)
	}
	return dispatch, sent, nil
}

// verifyCapabilityDispatchEcho compares the echo with the dispatch the host
// sent. Every field, including the not-authority list and the operation, is
// identity: a change is drift, not a harmless echo.
func verifyCapabilityDispatchEcho(sent capabilityDispatch, echoed *capabilityDispatch) error {
	if echoed == nil {
		return refuse("CAPABILITY_ECHO_MISSING",
			"plugin did not echo the capability dispatch; the reference transport cannot confirm the identity arrived")
	}
	if !capabilityEchoEqual(sent, *echoed) {
		return refuse("CAPABILITY_ECHO_MISMATCH",
			"the echoed capability dispatch differs from the dispatch the host sent")
	}
	return nil
}

// capabilityEchoEqual is the canonical-JSON comparison of two dispatches.
func capabilityEchoEqual(a, b capabilityDispatch) bool {
	left, errA := canonicalJSON(a)
	right, errB := canonicalJSON(b)
	return errA == nil && errB == nil && string(left) == string(right)
}

// verifyServeCapability is the plugin-side check: the operation in the
// metadata must match the request's op, and the digest must cover the bytes
// this process actually received.
func verifyServeCapability(request serveRequest, raw []byte) error {
	if request.Capability == nil {
		return nil
	}
	if request.Capability.Operation != request.Op {
		return refuse("CAPABILITY_OPERATION_MISMATCH",
			"dispatch operation %q does not match request op %q", request.Capability.Operation, request.Op)
	}
	digest, err := payloadDigestOfRawRequest(raw)
	if err != nil {
		return err
	}
	if digest != request.Capability.PayloadSHA256 {
		return refuse("CAPABILITY_PAYLOAD_DIGEST_MISMATCH",
			"the dispatch payload digest does not cover the received request bytes")
	}
	return nil
}

// sortedStrings is a small deterministic helper used by tests.
func sortedStrings(values []string) []string {
	out := append([]string{}, values...)
	sort.Strings(out)
	return out
}
