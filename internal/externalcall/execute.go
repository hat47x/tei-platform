package externalcall

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Execute sends the planned request once and reports what was observed.
//
// It does not retry. A caller that sees lookup_first must inquire before
// sending again; an automatic replay would turn "the response was lost" into a
// duplicated external effect.

const maxResponseBytes = 4 << 20

// readCompleteResponseBody refuses an incomplete observation rather than
// reporting a digest or schema verdict for a truncated response.
func readCompleteResponseBody(body io.Reader) ([]byte, error) {
	raw, err := io.ReadAll(io.LimitReader(body, maxResponseBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxResponseBytes {
		return nil, fmt.Errorf("response body exceeds the %d-byte observation limit", maxResponseBytes)
	}
	return raw, nil
}

// ExecuteOptions carries the values the caller resolves at send time.
type ExecuteOptions struct {
	// Secret is the value read from the environment variable the binding
	// names. It is applied to the request and never copied into the result.
	Secret string
	// Client is the HTTP client. A nil value builds one from the binding.
	Client *http.Client
	// Now supplies the attempt timestamp; nil uses time.Now.
	Now func() time.Time
	// Mode is send or rerun. It only labels the result.
	Mode string
	// AttemptNumber is the 1-based attempt number for this idempotency key.
	AttemptNumber int
	// Replay is first or same-key-previously-attempted, from the journal.
	Replay string
}

// Execute sends one planned request.
func Execute(ctx context.Context, contract operationsContract, binding Binding, plan RequestPlan, opts ExecuteOptions) (Result, error) {
	if plan.Idempotency.Key != "" && (!binding.hasIdempotencyHeader() || !strings.EqualFold(plan.Idempotency.Header, binding.Idempotency.Header)) {
		return Result{}, newError("IDEMPOTENCY_KEY_NOT_TRANSMITTED", "the planned idempotency header must match the send binding")
	}
	if err := binding.Validate(); err != nil {
		return Result{}, newError("BINDING_INVALID", "%v", err)
	}
	if err := validateBoundURL(plan.URL, binding); err != nil {
		return Result{}, err
	}
	if err := validateCredentialQuery(plan.URL, binding); err != nil {
		return Result{}, err
	}
	if opts.Mode == "" {
		opts.Mode = "send"
	}
	if opts.AttemptNumber <= 0 {
		opts.AttemptNumber = 1
	}
	if opts.Replay == "" {
		opts.Replay = ReplayFirst
	}
	now := time.Now
	if opts.Now != nil {
		now = opts.Now
	}

	requestURL := plan.URL
	if _, err := url.Parse(requestURL); err != nil {
		return Result{}, newError("REQUEST_URL_INVALID", "the planned URL is not valid: %v", err)
	}

	var body io.Reader
	if len(plan.Body) > 0 {
		body = bytes.NewReader(plan.Body)
	}
	request, err := http.NewRequestWithContext(ctx, strings.ToUpper(plan.Method), requestURL, body)
	if err != nil {
		return Result{}, newError("REQUEST_BUILD_FAILED", "build the request: %v", err)
	}
	// A reused connection with a replayable body and an Idempotency-Key header
	// can be retried inside Transport. Closing this request keeps one Do from
	// becoming two wire sends; an injected client may still choose otherwise.
	request.Close = true
	mediaType := binding.MediaType
	if mediaType == "" {
		mediaType = "application/json"
	}
	request.Header.Set("Accept", mediaType)
	if len(plan.Body) > 0 {
		request.Header.Set("Content-Type", mediaType)
	}
	for name, value := range binding.DefaultHeaders {
		if isSecretHeader(name) {
			return Result{}, newError("BINDING_INVALID", "default header %s may not carry a secret", name)
		}
		request.Header.Set(name, value)
	}
	if binding.Idempotency != nil && plan.Idempotency.Key != "" {
		request.Header.Set(binding.Idempotency.Header, plan.Idempotency.Key)
	}
	if err := applyCredential(request, binding, opts.Secret); err != nil {
		return Result{}, err
	}

	result := Result{
		SchemaVersion:   SchemaVersion,
		Effect:          "external-call",
		Mode:            opts.Mode,
		Operation:       plan.Operation,
		Request:         plan,
		Attempt:         Attempt{Number: opts.AttemptNumber, Replay: opts.Replay, StartedAt: now().UTC().Format(time.RFC3339Nano)},
		ExternalEffect:  "unknown",
		AuthorityLimits: AuthorityLimits(),
	}

	client := boundHTTPClient(opts.Client, binding)
	response, err := client.Do(request)
	if err != nil {
		result.Outcome = OutcomeTransportError
		result.Retry = Retry{Policy: lookupFirst, Reason: "the request reached no confirmed response; a repeated send can duplicate the external effect, so inquire first"}
		result.TransportError = redactSecret(err.Error(), opts.Secret)
		return result, nil
	}
	defer response.Body.Close()

	bodyBytes, err := readCompleteResponseBody(response.Body)
	if err != nil {
		result.Outcome = OutcomeTransportError
		result.Retry = Retry{Policy: lookupFirst, Reason: "the response body could not be read; the outcome of the external effect is unknown"}
		result.TransportError = redactSecret(err.Error(), opts.Secret)
		return result, nil
	}

	schemaName := responseSchemaFor(contract, plan.Operation, response.StatusCode)
	conformance := Conformance{Status: NotChecked}
	if len(bodyBytes) > 0 || schemaName != "" {
		conformance = conformanceForBody(contract, schemaName, bodyBytes)
	}
	result.Response = &ResponseObservation{
		Status:      response.StatusCode,
		MediaType:   safeResponseHeader(response.Header.Get("Content-Type"), request, opts.Secret),
		BodyDigest:  digestBytes(bodyBytes),
		Schema:      schemaName,
		Conformance: conformance,
	}
	if binding.ReplaySignalHeader != "" {
		result.ReplaySignal = safeResponseHeader(response.Header.Get(binding.ReplaySignalHeader), request, opts.Secret)
	}

	result.Outcome, result.Retry = classifyResponse(response.StatusCode, conformance)
	return result, nil
}

// boundHTTPClient preserves the injected transport and timeout, but never
// permits a redirect to make a second request. Do not mutate a shared client.
func boundHTTPClient(injected *http.Client, binding Binding) *http.Client {
	client := http.Client{Timeout: time.Duration(binding.TimeoutMS) * time.Millisecond}
	if injected != nil {
		client = *injected
	}
	client.CheckRedirect = func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}
	return &client
}

var (
	lookupFirst  = failurePolicyLookupFirst()
	notRetryable = failurePolicyNotRetryable()
)

// classifyResponse maps the observed response onto the transport outcome and
// the retry advice. It never maps 2xx onto "the external effect happened".
func classifyResponse(status int, conformance Conformance) (string, Retry) {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return OutcomeAuthRejected, Retry{Policy: notRetryable, Reason: "the endpoint refused the credential; sending again with the same credential changes nothing"}
	case status == http.StatusBadRequest || status == http.StatusUnprocessableEntity:
		return OutcomeRequestRejected, Retry{Policy: notRetryable, Reason: "the endpoint rejected the request itself; a retry sends the same refused request"}
	case status >= 200 && status < 300:
		if conformance.Status == Nonconforming {
			return OutcomeResponseNonconforming, Retry{Policy: notRetryable, Reason: "the endpoint answered, but the body does not conform to the declared schema; a resend would not repair the contract"}
		}
		if status == http.StatusAccepted {
			return OutcomeAcceptedPending, Retry{Policy: notRetryable, Reason: "the endpoint accepted the request; completion is not established and must be inquired"}
		}
		return OutcomeResponseReceived, Retry{Policy: notRetryable, Reason: "the endpoint answered; the response is not proof of the external effect, and a resend could duplicate it"}
	case status >= 500 && status < 600:
		return OutcomeServerError, Retry{Policy: lookupFirst, Reason: "the endpoint failed after possibly applying the request; inquire before sending again"}
	case status >= 400 && status < 500:
		return OutcomeEndpointRejected, Retry{Policy: notRetryable, Reason: "the endpoint refused the request for a non-authentication reason"}
	default:
		return OutcomeUnexpectedStatus, Retry{Policy: notRetryable, Reason: "the endpoint answered with a status this call does not classify"}
	}
}

// safeResponseHeader omits an observed header if it contains the supplied
// credential or its known wire encoding. A receiver may echo request headers;
// exposing the observation must not disclose the credential. This is not a
// guarantee against arbitrary transformations by the receiver.
func safeResponseHeader(value string, request *http.Request, secret string) string {
	if secret == "" {
		return value
	}
	for _, candidate := range []string{secret, url.QueryEscape(secret), url.PathEscape(secret)} {
		if strings.Contains(value, candidate) {
			return ""
		}
	}
	// Basic authentication carries a base64 encoding of username:password,
	// not the password's literal spelling.
	if authorization := request.Header.Get("Authorization"); strings.HasPrefix(authorization, "Basic ") {
		if strings.Contains(value, strings.TrimPrefix(authorization, "Basic ")) {
			return ""
		}
	}
	return value
}

// redactSecret removes a credential value from free-form text. A transport
// error can quote the request URL, and for api-key-query the value travels in
// that URL; the result must not carry it.
func redactSecret(text, secret string) string {
	if secret == "" {
		return text
	}
	text = strings.ReplaceAll(text, secret, "[redacted]")
	// A query-encoded secret differs from the raw value; redact both spellings
	// so an error quoting the URL does not carry either.
	for _, encoded := range []string{url.QueryEscape(secret), url.PathEscape(secret)} {
		if encoded != secret {
			text = strings.ReplaceAll(text, encoded, "[redacted]")
		}
	}
	return text
}

// responseSchemaFor picks the component schema the document declares for this
// status code, falling back to `default`.
func responseSchemaFor(contract operationsContract, operation OperationRef, status int) string {
	for _, candidate := range contract.Operations {
		if candidate.Method != operation.Method || candidate.Path != operation.Path {
			continue
		}
		if candidate.OperationID != "" && operation.OperationID != "" && candidate.OperationID != operation.OperationID {
			continue
		}
		if schema, ok := candidate.ResponseSchemas[fmt.Sprintf("%d", status)]; ok {
			return schema
		}
		if schema, ok := candidate.ResponseSchemas["default"]; ok {
			return schema
		}
		return ""
	}
	return ""
}

// RetryPolicyName exposes the retry policy as text for callers that do not
// import the failure package.
func RetryPolicyName(retry Retry) string { return string(retry.Policy) }

// MarshalResult serializes one result with stable JSON formatting.
func MarshalResult(result Result) ([]byte, error) {
	return json.MarshalIndent(result, "", "  ")
}
