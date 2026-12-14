package externalcall

import (
	"context"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// Lookup performs the result-inquiry request the binding names. It answers
// "what does the receiver report for this key"  Enever "the business operation
// completed".
func PerformLookup(ctx context.Context, contract operationsContract, binding Binding, plan RequestPlan,
	secret string, client *http.Client) (Result, error) {
	if binding.Lookup == nil {
		return Result{}, newError("LOOKUP_NOT_CONFIGURED", "the binding declares no lookup request")
	}
	if plan.Idempotency.Key == "" {
		return Result{}, newError("LOOKUP_REQUIRES_IDEMPOTENCY_KEY",
			"a lookup needs -idempotency-key so the receiver can be asked about a known attempt")
	}
	if plan.Idempotency.Header != "" && (!binding.hasIdempotencyHeader() || !strings.EqualFold(plan.Idempotency.Header, binding.Idempotency.Header)) {
		return Result{}, newError("IDEMPOTENCY_KEY_NOT_TRANSMITTED", "the planned idempotency header must match the lookup binding")
	}
	if !strings.Contains(binding.Lookup.Path, "{idempotencyKey}") && plan.Idempotency.Header == "" {
		return Result{}, newError("IDEMPOTENCY_KEY_NOT_TRANSMITTED", "a lookup requires an idempotency key path placeholder or header")
	}
	if err := binding.Validate(); err != nil {
		return Result{}, newError("BINDING_INVALID", "%v", err)
	}
	lookupPath := strings.ReplaceAll(binding.Lookup.Path, "{idempotencyKey}", url.PathEscape(plan.Idempotency.Key))
	lookupURL := joinURL(binding.BaseURL, lookupPath)
	if err := validateBoundURL(lookupURL, binding); err != nil {
		return Result{}, err
	}
	if err := validateCredentialQuery(lookupURL, binding); err != nil {
		return Result{}, err
	}

	request, err := http.NewRequestWithContext(ctx, binding.Lookup.Method, lookupURL, nil)
	if err != nil {
		return Result{}, newError("REQUEST_BUILD_FAILED", "build the lookup request: %v", err)
	}
	mediaType := binding.MediaType
	if mediaType == "" {
		mediaType = "application/json"
	}
	request.Header.Set("Accept", mediaType)
	for name, value := range binding.DefaultHeaders {
		request.Header.Set(name, value)
	}
	if plan.Idempotency.Header != "" {
		request.Header.Set(plan.Idempotency.Header, plan.Idempotency.Key)
	}
	if err := applyCredential(request, binding, secret); err != nil {
		return Result{}, err
	}

	result := Result{
		SchemaVersion:   SchemaVersion,
		Effect:          "external-call",
		Mode:            "lookup",
		Operation:       plan.Operation,
		Request:         plan,
		ExternalEffect:  "unknown",
		AuthorityLimits: AuthorityLimits(),
	}

	httpClient := boundHTTPClient(client, binding)
	response, err := httpClient.Do(request)
	if err != nil {
		result.Outcome = OutcomeLookupError
		result.Retry = Retry{Policy: notRetryable, Reason: "the inquiry itself did not reach a response; retry the inquiry, not the original send"}
		result.TransportError = redactSecret(err.Error(), secret)
		return result, nil
	}
	defer response.Body.Close()

	bodyBytes, err := readCompleteResponseBody(response.Body)
	if err != nil {
		result.Outcome = OutcomeLookupError
		result.Retry = Retry{Policy: notRetryable, Reason: "the inquiry response could not be read; retry the inquiry"}
		result.TransportError = redactSecret(err.Error(), secret)
		return result, nil
	}

	lookupSchema := lookupResponseSchema(contract, binding.Lookup, response.StatusCode)
	conformance := Conformance{Status: NotChecked}
	if len(bodyBytes) > 0 || lookupSchema != "" {
		conformance = conformanceForBody(contract, lookupSchema, bodyBytes)
	}
	lookup := &LookupResult{
		Method:      binding.Lookup.Method,
		URL:         lookupURL,
		Status:      response.StatusCode,
		MediaType:   safeResponseHeader(response.Header.Get("Content-Type"), request, secret),
		BodyDigest:  digestBytes(bodyBytes),
		Schema:      lookupSchema,
		Conformance: conformance,
	}
	switch {
	case response.StatusCode == http.StatusNotFound:
		lookup.Outcome = OutcomeLookupNotFound
		result.Outcome = OutcomeLookupNotFound
		result.Retry = Retry{Policy: notRetryable, Reason: "the receiver reports no operation for this key; a resend would be a new attempt"}
	case response.StatusCode >= 200 && response.StatusCode < 300:
		lookup.Outcome = OutcomeLookupObserved
		result.Outcome = OutcomeLookupObserved
		result.Retry = Retry{Policy: notRetryable, Reason: "the inquiry was answered; its body is an observation, not a completion verdict"}
	default:
		lookup.Outcome = OutcomeLookupError
		result.Outcome = OutcomeLookupError
		result.Retry = Retry{Policy: notRetryable, Reason: "the inquiry failed; retry the inquiry, not the original send"}
	}
	result.Lookup = lookup
	if binding.ReplaySignalHeader != "" {
<<<<<<< HEAD
		result.ReplaySignal = safeResponseHeader(response.Header.Get(binding.ReplaySignalHeader), request, secret)
=======
		result.ReplaySignal = redactSecret(response.Header.Get(binding.ReplaySignalHeader), secret)
>>>>>>> 847f4d361e (fix(externalcall): record attempts before send and bound rerun to recorded inquiry)
	}
	return result, nil
}

// lookupResponseSchema finds the document operation the binding's lookup path
// names, so the inquiry body is checked against the same declared schema.
func lookupResponseSchema(contract operationsContract, lookup *LookupBinding, status int) string {
	for _, operation := range contract.Operations {
		if !strings.EqualFold(operation.Method, lookup.Method) || operation.Path != lookup.Path {
			continue
		}
		if schema, ok := operation.ResponseSchemas[strconv.Itoa(status)]; ok {
			return schema
		}
	}
	return ""
}

// applyCredential adds the binding's selected authentication to one request.
// validateCredentialQuery prevents an existing query value from being published
// in a plan and silently replaced by the credential at execution.
func validateCredentialQuery(rawURL string, binding Binding) error {
	if binding.Credential == nil || binding.Credential.Scheme != "api-key-query" {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil {
		return newError("REQUEST_URL_INVALID", "invalid request URL")
	}
	values, err := url.ParseQuery(u.RawQuery)
	if err != nil {
		return newError("REQUEST_URL_INVALID", "invalid request query")
	}
	if values.Has(binding.Credential.Query) {
		return newError("CREDENTIAL_QUERY_COLLISION", "request query already contains the credential parameter")
	}
	return nil
}

func applyCredential(request *http.Request, binding Binding, secret string) error {
	if binding.Credential == nil || binding.Credential.Scheme == "none" {
		return nil
	}
	if secret == "" {
		return newError("CREDENTIAL_ENV_MISSING",
			"credential scheme %s needs a value in %s", binding.Credential.Scheme, binding.Credential.Env)
	}
	switch binding.Credential.Scheme {
	case "bearer":
		request.Header.Set("Authorization", "Bearer "+secret)
	case "basic":
		username := binding.Credential.Username
		if username == "" {
			username = "tei"
		}
		request.SetBasicAuth(username, secret)
	case "api-key-header":
		request.Header.Set(binding.Credential.Header, secret)
	case "api-key-query":
		if err := validateCredentialQuery(request.URL.String(), binding); err != nil {
			return err
		}
		values := request.URL.Query()
		values.Set(binding.Credential.Query, secret)
		request.URL.RawQuery = values.Encode()
	}
	return nil
}
