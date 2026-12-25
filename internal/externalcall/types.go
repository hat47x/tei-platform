// Package externalcall turns one imported external API document into one real
// HTTP call, without pretending that a received response is a completed
// external effect.
//
// The package sits after the two read-only projections that already exist:
// `tei external-contract` says what a document declares, and
// `tei external-utilization` says what a call would still need. This package
// supplies the second half  Ea caller-chosen Binding for the things a document
// does not carry (base URL, credential, timeout, idempotency key, lookup)  Eand
// performs the call.
//
// Three boundaries shape every type here:
//
//   - The document is not accepted meaning. The call uses the document's own
//     declared request/response schemas and reports any field it did not
//     validate instead of narrowing the contract silently.
//   - A 2xx response is not proof the external effect happened. `externalEffect`
//     is always `unknown`; result inquiry and replay are separate operations.
//   - A secret is never part of a result. Bindings name an environment variable,
//     never a value, and the result carries header names and a presence flag
//     only.
package externalcall

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/textproto"
	"net/url"
	"strings"

	"tei/internal/failure"
)

// SchemaVersion identifies the call result record.
const SchemaVersion = "tei.external-call/v0"

// BindingSchemaVersion identifies the caller-supplied Binding document.
const BindingSchemaVersion = "tei.external-binding/v0"

// Binding is what the caller supplies and the external document does not.
//
// It deliberately contains no secret value: Credential.Env names the
// environment variable the value is read from at send time. A binding that
// carried the secret itself would put it in a file a caller shares, which is the
// failure this shape avoids.
type Binding struct {
	SchemaVersion string `json:"schemaVersion"`
	// BaseURL is the origin the caller selected. A document's `servers` list
	// is not a selected base URL, so it is never used here.
	BaseURL string `json:"baseUrl"`
	// Credential is the authentication the caller selected. `nil` is not a
	// statement that the endpoint needs no authentication; it is the caller's
	// choice to send none.
	Credential *Credential `json:"credential,omitempty"`
	// TimeoutMS is the whole-request timeout in milliseconds.
	TimeoutMS int `json:"timeoutMs,omitempty"`
	// Idempotency names the header an idempotency key travels in.
	Idempotency *Idempotency `json:"idempotency,omitempty"`
	// Lookup describes the result-inquiry request. A document may declare a
	// lookup operation; this binding names the one the caller chose.
	Lookup *LookupBinding `json:"lookup,omitempty"`
	// ReplaySignalHeader names the response header a receiver uses to say a
	// request was replayed. Its value is copied, never interpreted.
	ReplaySignalHeader string `json:"replaySignalHeader,omitempty"`
	// MediaType is the request media type. It defaults to application/json.
	MediaType string `json:"mediaType,omitempty"`
	// DefaultHeaders are sent on every request. They may not carry a secret:
	// a binding that names Authorization here is refused so the secret path
	// stays single.
	DefaultHeaders map[string]string `json:"defaultHeaders,omitempty"`
}

// Credential names how a caller authenticates and where the secret is read from.
type Credential struct {
	// Scheme is one of bearer, basic, api-key-header, api-key-query, none.
	Scheme string `json:"scheme"`
	// Env names the environment variable holding the secret. Never the value.
	Env string `json:"env,omitempty"`
	// Header is the header name for api-key-header (default X-Api-Key).
	Header string `json:"header,omitempty"`
	// Query is the query parameter name for api-key-query.
	Query string `json:"query,omitempty"`
	// Username is the basic-auth user name (default "tei").
	Username string `json:"username,omitempty"`
}

// Idempotency names the header an idempotency key travels in.
type Idempotency struct {
	Header string `json:"header"`
}

// Lookup describes the result-inquiry request.
type LookupBinding struct {
	// Method is GET in v0.
	Method string `json:"method"`
	// Path may contain the placeholder {idempotencyKey}. A path without it is
	// still accepted; the key then travels in the idempotency header.
	Path string `json:"path"`
}

// ReadBinding parses and validates one Binding document.
func ReadBinding(document []byte) (Binding, error) {
	var binding Binding
	if err := json.Unmarshal(document, &binding); err != nil {
		return Binding{}, fmt.Errorf("the binding is not a JSON object: %w", err)
	}
	if binding.SchemaVersion == "" {
		binding.SchemaVersion = BindingSchemaVersion
	}
	if err := binding.Validate(); err != nil {
		return Binding{}, err
	}
	if binding.MediaType == "" {
		binding.MediaType = "application/json"
	}
	if binding.TimeoutMS <= 0 {
		binding.TimeoutMS = 10000
	}
	return binding, nil
}

// Validate refuses a Binding whose fields would make its behaviour ambiguous.
func (b Binding) Validate() error {
	if b.SchemaVersion != "tei.external-binding/v0" {
		return fmt.Errorf("binding schemaVersion %q is not %q", b.SchemaVersion, BindingSchemaVersion)
	}
	base, err := url.Parse(b.BaseURL)
	if err != nil || base.Hostname() == "" || (base.Scheme != "http" && base.Scheme != "https") || base.User != nil || base.RawQuery != "" || base.ForceQuery || base.Fragment != "" || strings.Contains(b.BaseURL, "#") {
		return errors.New("binding baseUrl must be an absolute HTTP(S) URL without userinfo, query or fragment")
	}
	if parsed, err := url.Parse(b.BaseURL); err != nil {
		return fmt.Errorf("binding baseUrl is not a URL: %w", err)
	} else if parsed.User != nil {
		return errors.New("binding baseUrl must not carry userinfo; a credential travels only through credential")
	}
	if b.Credential != nil {
		credential := b.Credential
		switch credential.Scheme {
		case "none":
			if credential.Env != "" {
				return errors.New("binding credential scheme none must not name an env")
			}
		case "bearer", "basic":
			if credential.Env == "" {
				return fmt.Errorf("binding credential scheme %s requires env", credential.Scheme)
			}
		case "api-key-header":
			if credential.Env == "" {
				return errors.New("binding credential scheme api-key-header requires env")
			}
			if credential.Header == "" {
				return errors.New("binding credential scheme api-key-header requires header")
			}
		case "api-key-query":
			if credential.Env == "" {
				return errors.New("binding credential scheme api-key-query requires env")
			}
			if credential.Query == "" {
				return errors.New("binding credential scheme api-key-query requires query")
			}
		default:
			return fmt.Errorf("binding credential scheme %q is not one of bearer, basic, api-key-header, api-key-query, none", credential.Scheme)
		}
	}
	if b.Idempotency != nil && b.Idempotency.Header == "" {
		return errors.New("binding idempotency requires header")
	}
	credentialHeader := ""
	if b.Credential != nil {
		switch b.Credential.Scheme {
		case "bearer", "basic":
			credentialHeader = "Authorization"
		case "api-key-header":
			credentialHeader = b.Credential.Header
			if !validBindingHeaderName(credentialHeader) || reservedBindingHeader(credentialHeader) {
				return errors.New("binding credential header is invalid or reserved")
			}
		}
	}
	if b.Idempotency != nil {
		name := b.Idempotency.Header
		if !validBindingHeaderName(name) || reservedBindingHeader(name) || isSecretHeader(name) || strings.EqualFold(name, credentialHeader) {
			return errors.New("binding idempotency header is invalid, reserved or conflicts with credential")
		}
	}
	if b.ReplaySignalHeader != "" && !validBindingHeaderName(b.ReplaySignalHeader) {
		return errors.New("binding replay signal header is invalid")
	}
	if b.Lookup != nil {
		if b.Lookup.Method == "" {
			return errors.New("binding lookup requires method")
		}
		if b.Lookup.Method != "GET" {
			return fmt.Errorf("binding lookup method %q is not supported in v0 (GET only)", b.Lookup.Method)
		}
		if b.Lookup.Path == "" {
			return errors.New("binding lookup requires path")
		}
		template := strings.ReplaceAll(b.Lookup.Path, "{idempotencyKey}", "key")
		if !strings.HasPrefix(template, "/") || strings.HasPrefix(template, "//") || strings.ContainsAny(template, "{}?#\\") {
			return errors.New("binding lookup requires an absolute path without query, fragment or unresolved placeholder")
		}
		parsed, err := url.Parse(template)
		if err != nil || !safeBoundPath(parsed.Path) {
			return errors.New("binding lookup path is invalid or ambiguous")
		}
		if !strings.Contains(b.Lookup.Path, "{idempotencyKey}") && !b.hasIdempotencyHeader() {
			return errors.New("binding lookup requires an idempotency key path placeholder or header")
		}
	}
	seen := map[string]bool{}
	for name := range b.DefaultHeaders {
		canonical := strings.ToLower(name)
		if !validBindingHeaderName(name) || seen[canonical] || reservedBindingHeader(name) {
			return errors.New("binding defaultHeaders contains an invalid, duplicate or reserved header")
		}
		seen[canonical] = true
		if isSecretHeader(name) || strings.EqualFold(name, credentialHeader) || (b.Idempotency != nil && strings.EqualFold(name, b.Idempotency.Header)) {
			return errors.New("binding defaultHeaders conflicts with credential or idempotency header")
		}
		if b.Idempotency != nil && strings.EqualFold(name, b.Idempotency.Header) {
			return fmt.Errorf("binding defaultHeaders may not set the idempotency header %s", name)
		}
		if b.Credential != nil && b.Credential.Scheme == "api-key-header" && strings.EqualFold(name, b.Credential.Header) {
			return fmt.Errorf("binding defaultHeaders may not set the credential header %s", name)
		}
	}
	if b.Credential != nil && b.Credential.Scheme == "api-key-header" && b.Idempotency != nil &&
		strings.EqualFold(b.Credential.Header, b.Idempotency.Header) {
		return errors.New("binding credential header and idempotency header are the same name")
	}
	return nil
}

// validBindingHeaderName checks the HTTP field-name token grammar.
func validBindingHeaderName(name string) bool {
	if name == "" {
		return false
	}
	for _, c := range name {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || strings.ContainsRune("!#$%&'*+-.^_\x60|~", c)) {
			return false
		}
	}
	return true
}

// reservedBindingHeader identifies headers owned by the HTTP transport or
// the call's media type. They must not carry a credential or idempotency key.
func reservedBindingHeader(name string) bool {
	switch strings.ToLower(name) {
	case "host", "content-length", "transfer-encoding", "connection", "trailer", "upgrade", "expect", "accept", "content-type", "proxy-connection", "te":
		return true
	}
	return false
}

// hasIdempotencyHeader reports whether the binding provides a key channel.
func (b Binding) hasIdempotencyHeader() bool {
	return b.Idempotency != nil && strings.TrimSpace(b.Idempotency.Header) != ""
}

func isSecretHeader(name string) bool {
	switch strings.ToLower(textproto.CanonicalMIMEHeaderKey(name)) {
	case "authorization", "proxy-authorization", "cookie", "x-api-key", "api-key":
		return true
	}
	return false
}

func canonicalHeader(name string) string {
	return textproto.CanonicalMIMEHeaderKey(strings.TrimSpace(name))
}

// OperationRef is the document's own identity for one operation.
type OperationRef struct {
	OperationID string `json:"operationId,omitempty"`
	Method      string `json:"method"`
	Path        string `json:"path"`
}

// Finding is one named gap in a conformance check. It is never dropped: a field
// the checker did not validate is listed as not-checked rather than counted as
// conforming.
type Finding struct {
	Field  string `json:"field,omitempty"`
	Reason string `json:"reason"`
	Detail string `json:"detail,omitempty"`
}

// ConformanceStatus is the checker's own verdict.
type ConformanceStatus string

const (
	Conforms      ConformanceStatus = "conforms"
	Nonconforming ConformanceStatus = "nonconforming"
	NotChecked    ConformanceStatus = "not-checked"
)

// Conformance is one limited check against the imported document's declared
// fields.
type Conformance struct {
	Status   ConformanceStatus `json:"status"`
	Findings []Finding         `json:"findings,omitempty"`
}

// RequestPlan is the built request before anything is sent. It never carries a
// secret value; the secret is applied at send time.
type RequestPlan struct {
	Operation OperationRef `json:"operation"`
	Method    string       `json:"method"`
	// URL is the request URL without any credential query value.
	URL string `json:"url"`
	// Body is the canonical JSON request body, when there is one.
	Body       []byte `json:"-"`
	BodyDigest string `json:"bodyDigest,omitempty"`
	// HeaderNames lists the headers the call will send, without their values.
	HeaderNames []string `json:"headerNames"`
	// Query lists the query parameter names, so an api-key-query value is
	// named but not shown.
	Query []string `json:"query,omitempty"`
	// Credential is a redacted description; the value is read at send time.
	Credential CredentialDescription `json:"credential"`
	// Idempotency carries the caller's key and the header it travels in.
	Idempotency IdempotencyDescription `json:"idempotency,omitempty"`
	// Conformance is the request's limited check against the declared schema.
	Conformance Conformance `json:"conformance"`
	// BindingIdentity binds the request to the non-secret binding facts that
	// change what is being called (media type, default headers, credential
	// route and idempotency header). A binding change that keeps the URL and
	// body the same must not produce the same request hash.
	BindingIdentity string `json:"bindingIdentity,omitempty"`
	// Unresolved names what the plan could not resolve, with a reason.
	Unresolved []Finding `json:"unresolved,omitempty"`
}

// CredentialDescription is what a result may say about a credential.
type CredentialDescription struct {
	Scheme string `json:"scheme"`
	Env    string `json:"env,omitempty"`
	// Present says the environment variable was non-empty at plan time.
	Present bool `json:"present"`
}

// IdempotencyDescription is the caller's key and header. A key is not a secret.
type IdempotencyDescription struct {
	Key    string `json:"key"`
	Header string `json:"header"`
}

// Attempt is one send attempt's identity.
type Attempt struct {
	Number int `json:"number"`
	// Replay is first, same-key-previously-attempted, or unknown.
	Replay    string `json:"replay"`
	StartedAt string `json:"startedAt"`
}

// ResponseObservation is the received response, read without claiming its
// business meaning.
type ResponseObservation struct {
	Status      int         `json:"status"`
	MediaType   string      `json:"mediaType,omitempty"`
	BodyDigest  string      `json:"bodyDigest,omitempty"`
	Schema      string      `json:"schema,omitempty"`
	Conformance Conformance `json:"conformance"`
}

// Retry reuses the product's three retry values so a caller does not need a
// fourth vocabulary for the same question.
type Retry struct {
	Policy failure.RetryPolicy `json:"policy"`
	Reason string              `json:"reason"`
	// KeyBasis states what the imported contract says about the idempotency
	// header the caller's Binding uses. It is not a permission: the caller
	// reads it to know whether a same-key resend is backed by the document or
	// only by its own assertion.
	KeyBasis string `json:"keyBasis,omitempty"`
	// KeyBasisDetail is the evidence for KeyBasis, in the reader's words.
	KeyBasisDetail string `json:"keyBasisDetail,omitempty"`
}

// Receipt is the journal record this call appended.
type Receipt struct {
	SchemaVersion string `json:"schemaVersion"`
	RecordedAt    string `json:"recordedAt"`
	Journal       string `json:"journal,omitempty"`
}

// Result is one call's answer.
type Result struct {
	SchemaVersion string               `json:"schemaVersion"`
	Effect        string               `json:"effect"`
	Mode          string               `json:"mode"`
	Operation     OperationRef         `json:"operation"`
	Request       RequestPlan          `json:"request"`
	Attempt       Attempt              `json:"attempt"`
	Response      *ResponseObservation `json:"response,omitempty"`
	// Outcome is the transport/protocol outcome, not a business completion.
	Outcome string `json:"outcome"`
	// ExternalEffect is always unknown: a response cannot prove the effect.
	ExternalEffect string `json:"externalEffect"`
	// TransportError names the transport failure when no response was read.
	// It never carries a credential because the credential is applied as a
	// header or query value, not as part of the URL the error reports.
	TransportError string `json:"transportError,omitempty"`
	// JournalError names a failure to append the attempt record after the
	// request left the process. The response observation is still returned; a
	// missing record must not be read as "nothing was sent".
	JournalError string `json:"journalError,omitempty"`
	// OutputError reports a failed optional result-file write without
	// discarding the already observed transport result.
	OutputError     string        `json:"outputError,omitempty"`
	Retry           Retry         `json:"retry"`
	ReplaySignal    string        `json:"replaySignal,omitempty"`
	Lookup          *LookupResult `json:"lookup,omitempty"`
	Receipt         *Receipt      `json:"receipt,omitempty"`
	AuthorityLimits []string      `json:"authorityLimits"`
}

// LookupResult is the result-inquiry answer.
type LookupResult struct {
	Method      string      `json:"method"`
	URL         string      `json:"url"`
	Status      int         `json:"status"`
	MediaType   string      `json:"mediaType,omitempty"`
	BodyDigest  string      `json:"bodyDigest,omitempty"`
	Schema      string      `json:"schema,omitempty"`
	Conformance Conformance `json:"conformance"`
	Outcome     string      `json:"outcome"`
}

// AuthorityLimits is the fixed set of non-claims this package makes.
func AuthorityLimits() []string {
	return []string{
		"a-2xx-response-is-not-proof-the-external-effect-happened",
		"an-imported-document-is-not-accepted-meaning",
		"a-binding-is-the-callers-choice-not-a-provider-selection",
		"conformance-is-limited-to-declared-top-level-fields",
		"the-secret-value-is-read-from-the-environment-at-send-time-and-never-returned",
		"a-lookup-response-is-not-a-business-completion-verdict",
		"without-a-journal-the-call-keeps-no-durable-attempt-record",
		"one-client-do-is-not-a-guarantee-of-one-wire-send-with-an-injected-client",
	}
}

// Outcome values.
const (
	OutcomeResponseReceived      = "response-received"
	OutcomeAcceptedPending       = "accepted-pending"
	OutcomeAuthRejected          = "auth-rejected"
	OutcomeRequestRejected       = "request-rejected"
	OutcomeEndpointRejected      = "endpoint-rejected"
	OutcomeServerError           = "server-error"
	OutcomeTransportError        = "transport-error"
	OutcomeResponseNonconforming = "response-nonconforming"
	OutcomeUnexpectedStatus      = "unexpected-status"
	OutcomeLookupObserved        = "lookup-observed"
	OutcomeLookupNotFound        = "lookup-not-found"
	OutcomeLookupError           = "lookup-error"
)

// Replay values.
const (
	ReplayFirst         = "first"
	ReplaySameKeyBefore = "same-key-previously-attempted"
)
