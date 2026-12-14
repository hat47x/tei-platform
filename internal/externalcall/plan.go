package externalcall

import (
	"encoding/json"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"

	"tei/internal/operations"
)

// Operation selection and request construction.
//
// The document is the only source of the operation, its parameters and its
// request schema. Caller input is converted into the declared types, and every
// input the conversion refuses is refused by name rather than silently dropped.

// operationsContract is the projection this package reads. It is an alias so the
// call package depends on the projection's public shape rather than its
// implementation.
type operationsContract = operations.ExternalContract

// BuildPlan resolves one operation, converts the caller's input into the
// document's declared request body, and returns the request before it is sent.
//
// It reads no secret: Credential.Present reports whether the environment
// variable is non-empty, and the value is applied by Execute.
func BuildPlan(contract operationsContract, binding Binding, selector string,
	inputs, pathParams, queryParams []string, requestBody []byte, idempotencyKey string) (RequestPlan, error) {
	if idempotencyKey != "" && !binding.hasIdempotencyHeader() {
		return RequestPlan{}, newError("IDEMPOTENCY_KEY_NOT_TRANSMITTED", "a send with an idempotency key requires a binding idempotency header")
	}
	if err := binding.Validate(); err != nil {
		return RequestPlan{}, newError("BINDING_INVALID", "%v", err)
	}
	operation, err := resolveOperation(contract, selector)
	if err != nil {
		return RequestPlan{}, err
	}
	if idempotencyKey != "" && binding.Idempotency == nil {
		return RequestPlan{}, newError("IDEMPOTENCY_KEY_WITHOUT_TRANSMISSION",
			"the binding declares no idempotency header, so key %q would be dropped instead of sent", idempotencyKey)
	}
	for _, param := range queryParams {
		name, _, ok := strings.Cut(param, "=")
		if !ok || binding.Credential == nil || binding.Credential.Scheme != "api-key-query" {
			continue
		}
		if name == binding.Credential.Query {
			return RequestPlan{}, newError("QUERY_PARAMETER_CONFLICTS_WITH_CREDENTIAL",
				"query parameter %q is also the credential query, so the caller value would be replaced by the secret", name)
		}
	}
	plan := RequestPlan{
		Operation: OperationRef{
			OperationID: operation.OperationID,
			Method:      operation.Method,
			Path:        operation.Path,
		},
		Method: operation.Method,
		Conformance: Conformance{
			Status: Conforms,
		},
		HeaderNames:     []string{"Accept"},
		BindingIdentity: bindingIdentity(binding),
	}
	if binding.Credential != nil && binding.Credential.Scheme != "none" {
		plan.Credential = credentialDescription(*binding.Credential)
	}
	if binding.Idempotency != nil && idempotencyKey != "" {
		plan.Idempotency = IdempotencyDescription{
			Key:    idempotencyKey,
			Header: binding.Idempotency.Header,
		}
	}

	path, err := substitutePathParameters(operation, pathParams)
	if err != nil {
		return RequestPlan{}, err
	}
	query, queryNames, err := mergeQueryParameters(operation, queryParams)
	if err != nil {
		return RequestPlan{}, err
	}

	body, bodyPresent, conformance, err := buildRequestBody(contract, operation, inputs, requestBody)
	if err != nil {
		return RequestPlan{}, err
	}
	plan.Conformance = conformance
	if bodyPresent {
		plan.Body = body
		plan.BodyDigest = digestBytes(body)
		plan.HeaderNames = append(plan.HeaderNames, "Content-Type")
	}
	for name := range binding.DefaultHeaders {
		plan.HeaderNames = append(plan.HeaderNames, name)
	}
	if binding.Idempotency != nil && idempotencyKey != "" {
		plan.HeaderNames = append(plan.HeaderNames, binding.Idempotency.Header)
	}
	if binding.Credential != nil && binding.Credential.Scheme != "none" {
		plan.HeaderNames = append(plan.HeaderNames, credentialHeaderName(*binding.Credential))
	}
	plan.HeaderNames = uniqueSorted(plan.HeaderNames)

	requestURL := joinURL(binding.BaseURL, path)
	if len(query) > 0 {
		requestURL += "?" + query.Encode()
		queryNames = append(queryNames, queryNamesOf(query)...)
	}
	if err := validateBoundURL(requestURL, binding); err != nil {
		return RequestPlan{}, err
	}
	if err := validateCredentialQuery(requestURL, binding); err != nil {
		return RequestPlan{}, err
	}
	plan.URL = requestURL
	plan.Query = uniqueSorted(queryNames)
	return plan, nil
}

// BuildLookupPlan resolves the operation whose result is being inquired and
// describes the inquiry request. It deliberately carries no request body: a
// lookup asks about a prior attempt, it does not rebuild that attempt's input.
func BuildLookupPlan(contract operationsContract, binding Binding, selector, idempotencyKey string) (RequestPlan, error) {
	if binding.Lookup == nil {
		return RequestPlan{}, newError("LOOKUP_NOT_CONFIGURED", "the binding declares no lookup request")
	}
	if idempotencyKey == "" {
		return RequestPlan{}, newError("LOOKUP_REQUIRES_IDEMPOTENCY_KEY",
			"a lookup needs an idempotency key so the receiver can be asked about a known attempt")
	}
	operation, err := resolveOperation(contract, selector)
	if err != nil {
		return RequestPlan{}, err
	}
	if !strings.Contains(binding.Lookup.Path, "{idempotencyKey}") && !binding.hasIdempotencyHeader() {
		return RequestPlan{}, newError("IDEMPOTENCY_KEY_NOT_TRANSMITTED", "a lookup requires an idempotency key path placeholder or header")
	}
	if err := binding.Validate(); err != nil {
		return RequestPlan{}, newError("BINDING_INVALID", "%v", err)
	}
	lookupPath := strings.ReplaceAll(binding.Lookup.Path, "{idempotencyKey}", url.PathEscape(idempotencyKey))
	lookupURL := joinURL(binding.BaseURL, lookupPath)
	if err := validateBoundURL(lookupURL, binding); err != nil {
		return RequestPlan{}, err
	}
	if err := validateCredentialQuery(lookupURL, binding); err != nil {
		return RequestPlan{}, err
	}
	plan := RequestPlan{
		Operation: OperationRef{
			OperationID: operation.OperationID,
			Method:      operation.Method,
			Path:        operation.Path,
		},
		Method:          binding.Lookup.Method,
		URL:             lookupURL,
		HeaderNames:     []string{"Accept"},
		Conformance:     Conformance{Status: Conforms},
		BindingIdentity: bindingIdentity(binding),
	}
	if binding.Credential != nil && binding.Credential.Scheme != "none" {
		plan.Credential = credentialDescription(*binding.Credential)
		plan.HeaderNames = append(plan.HeaderNames, credentialHeaderName(*binding.Credential))
	}
	plan.Idempotency = IdempotencyDescription{Key: idempotencyKey}
	if binding.Idempotency != nil {
		plan.Idempotency.Header = binding.Idempotency.Header
		plan.HeaderNames = append(plan.HeaderNames, binding.Idempotency.Header)
	}
	plan.HeaderNames = uniqueSorted(plan.HeaderNames)
	return plan, nil
}

// resolveOperation finds exactly one operation by `METHOD:/path` or by
// operationId. A selector that names several operations is refused rather than
// resolved by order.
func resolveOperation(contract operationsContract, selector string) (operations.ExternalOperation, error) {
	if selector == "" {
		return operations.ExternalOperation{}, newError("OPERATION_NOT_FOUND", "no operation was selected")
	}
	if method, path, ok := splitMethodPath(selector); ok {
		for _, operation := range contract.Operations {
			if operation.Method == method && operation.Path == path {
				return operation, nil
			}
		}
		return operations.ExternalOperation{}, newError("OPERATION_NOT_FOUND",
			"the document declares no %s %s", upperMethod(method), path)
	}
	var matches []operations.ExternalOperation
	for _, operation := range contract.Operations {
		if operation.OperationID == selector {
			matches = append(matches, operation)
		}
	}
	switch len(matches) {
	case 0:
		return operations.ExternalOperation{}, newError("OPERATION_NOT_FOUND",
			"the document declares no operationId %q", selector)
	case 1:
		return matches[0], nil
	default:
		return operations.ExternalOperation{}, newError("OPERATION_AMBIGUOUS",
			"operationId %q names %d operations; select one by METHOD:/path", selector, len(matches))
	}
}

func splitMethodPath(selector string) (method, path string, ok bool) {
	for i := 0; i < len(selector); i++ {
		if selector[i] != ':' {
			continue
		}
		method = lowerMethod(selector[:i])
		if method == "" || !strings.HasPrefix(selector[i+1:], "/") {
			return "", "", false
		}
		return method, selector[i+1:], true
	}
	return "", "", false
}

// buildRequestBody converts `-input` scalars into the declared property types,
// or accepts a whole JSON object from `-request`.
//
// A body is sent when the operation declares a request schema, even if the
// caller supplied no fields: an empty object is the declared body, not an
// absent one. An operation with no request schema and no supplied body sends
// none.
func buildRequestBody(contract operationsContract, operation operations.ExternalOperation,
	inputs []string, requestBody []byte) ([]byte, bool, Conformance, error) {
	schemaName := operation.RequestSchema
	if schemaName == "" {
		if len(inputs) > 0 || len(requestBody) > 0 {
			return nil, false, Conformance{}, newError("REQUEST_SCHEMA_UNAVAILABLE",
				"%s %s declares no request schema, so the supplied body cannot be checked", upperMethod(operation.Method), operation.Path)
		}
		return nil, false, Conformance{Status: Conforms}, nil
	}

	fields, shaped := shapedSchema(contract, schemaName)
	if !shaped {
		if len(inputs) > 0 {
			return nil, false, Conformance{}, newError("REQUEST_SCHEMA_UNSHAPED",
				"the request schema %s has no property list this reader shaped, so input cannot be converted by type", schemaName)
		}
		if len(requestBody) == 0 {
			return nil, false, Conformance{Status: NotChecked, Findings: []Finding{{
				Reason: "request-schema-unshaped",
				Detail: "the request schema " + schemaName + " has no property list this reader shaped; no body was supplied",
			}}}, nil
		}
		// A whole JSON value can still be sent, but its schema is not checked.
		if !json.Valid(requestBody) {
			return nil, false, Conformance{}, newError("REQUEST_BODY_INVALID", "the request body is not a complete JSON value")
		}
		return canonicalJSON(requestBody), true, Conformance{Status: NotChecked, Findings: []Finding{{
			Reason: "request-schema-unshaped",
			Detail: "the request schema " + schemaName + " has no property list this reader shaped; the body was sent unchecked",
		}}}, nil
	}

	if len(requestBody) > 0 {
		object, err := jsonObject(requestBody)
		if err != nil {
			return nil, false, Conformance{}, newError("REQUEST_BODY_INVALID", "the request body is not a JSON object: %v", err)
		}
		return validateObjectAgainstFields(contract, schemaName, fields, object)
	}

	values := map[string]json.RawMessage{}
	names := map[string]bool{}
	for _, input := range inputs {
		name, value, ok := strings.Cut(input, "=")
		if !ok || name == "" {
			return nil, false, Conformance{}, newError("REQUEST_FIELD_INVALID", "input %q is not name=value", input)
		}
		if names[name] {
			return nil, false, Conformance{}, newError("REQUEST_FIELD_INVALID", "input %q is supplied more than once", name)
		}
		names[name] = true
		field, declared := fieldByName(fields, name)
		if !declared {
			return nil, false, Conformance{}, newError("REQUEST_FIELD_UNKNOWN",
				"request schema %s declares no field %q", schemaName, name)
		}
		if field.Type == "array" || field.Type == "object" || field.Ref != "" || field.ItemsRef != "" {
			return nil, false, Conformance{}, newError("REQUEST_FIELD_COMPLEX_INPUT",
				"field %q is %s; use -request with a JSON body for complex values", name, complexType(field))
		}
		raw, err := convertScalar(field, value)
		if err != nil {
			return nil, false, Conformance{}, err
		}
		values[name] = raw
	}

	for _, required := range fields.Required {
		if !names[required] {
			return nil, false, Conformance{}, newError("REQUEST_FIELD_REQUIRED",
				"request schema %s requires field %q", schemaName, required)
		}
	}

	body, err := json.Marshal(values)
	if err != nil {
		return nil, false, Conformance{}, newError("REQUEST_BODY_INVALID", "marshal the request body: %v", err)
	}
	object := map[string]json.RawMessage{}
	for name, raw := range values {
		object[name] = raw
	}
	conformance := conformanceForObject(contract, schemaName, fields, object, true)
	return body, true, conformance, nil
}

// validateObjectAgainstFields checks a whole supplied body and refuses it before
// sending when the document's own declaration is not met. The three refusals
// stay separate: a missing required field, an undeclared field, and a declared
// field of the wrong type are different fixes for the caller.
func validateObjectAgainstFields(contract operationsContract, schemaName string, fields operations.ExternalSchemaFields, object map[string]json.RawMessage) ([]byte, bool, Conformance, error) {
	conformance := conformanceForObject(contract, schemaName, fields, object, true)
	if conformance.Status == Nonconforming {
		for _, finding := range conformance.Findings {
			switch finding.Reason {
			case "required-missing":
				return nil, false, Conformance{}, newError("REQUEST_FIELD_REQUIRED", "%s", finding.Detail)
			case "unknown-field":
				return nil, false, Conformance{}, newError("REQUEST_FIELD_UNKNOWN", "%s", finding.Detail)
			default:
				return nil, false, Conformance{}, newError("REQUEST_FIELD_INVALID", "%s", finding.Detail)
			}
		}
		return nil, false, Conformance{}, newError("REQUEST_FIELD_INVALID",
			"the supplied body does not conform to schema %s", schemaName)
	}
	body, err := json.Marshal(object)
	if err != nil {
		return nil, false, Conformance{}, newError("REQUEST_BODY_INVALID", "marshal the request body: %v", err)
	}
	return body, true, conformance, nil
}

// fieldByName finds one declared property.
func fieldByName(fields operations.ExternalSchemaFields, name string) (operations.ExternalSchemaField, bool) {
	for _, field := range fields.Properties {
		if field.Name == name {
			return field, true
		}
	}
	return operations.ExternalSchemaField{}, false
}

// convertScalar converts a command-line string into the declared JSON type.
// A decimal (`number`) becomes a json.Number carrying the caller's digits
// verbatim, so 12.50 never becomes 12.5 on the way out.
func convertScalar(field operations.ExternalSchemaField, value string) (json.RawMessage, error) {
	switch field.Type {
	case "string":
		if err := checkEnumOrConst(field, value); err != nil {
			return nil, err
		}
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, newError("REQUEST_FIELD_INVALID", "field %q: %v", field.Name, err)
		}
		return encoded, nil
	case "integer":
		if _, err := strconv.ParseInt(value, 10, 64); err != nil {
			return nil, newError("REQUEST_FIELD_INVALID", "field %q is declared integer: %v", field.Name, err)
		}
		if err := checkEnumOrConst(field, value); err != nil {
			return nil, err
		}
		return json.RawMessage(value), nil
	case "number":
		if !isJSONNumber(value) {
			return nil, newError("REQUEST_FIELD_INVALID", "field %q is declared number: %q is not a JSON number", field.Name, value)
		}
		if err := checkEnumOrConst(field, value); err != nil {
			return nil, err
		}
		return json.RawMessage(value), nil
	case "boolean":
		if value != "true" && value != "false" {
			return nil, newError("REQUEST_FIELD_INVALID", "field %q is declared boolean: %q is neither true nor false", field.Name, value)
		}
		return json.RawMessage(value), nil
	}
	return nil, newError("REQUEST_FIELD_INVALID", "field %q has no scalar type this call can convert", field.Name)
}

func isJSONNumber(value string) bool {
	if strings.TrimSpace(value) != value {
		return false
	}
	_, ok := jsonNumber(json.RawMessage(value))
	return ok
}

func checkEnumOrConst(field operations.ExternalSchemaField, value string) error {
	if field.Const != "" && field.Const != value {
		return newError("REQUEST_FIELD_INVALID", "field %q is pinned to %q by the document", field.Name, field.Const)
	}
	if len(field.Enum) == 0 {
		return nil
	}
	for _, allowed := range field.Enum {
		if allowed == value {
			return nil
		}
	}
	return newError("REQUEST_FIELD_INVALID", "field %q is outside the declared value set %v", field.Name, field.Enum)
}

func complexType(field operations.ExternalSchemaField) string {
	switch {
	case field.Type != "":
		return field.Type
	case field.Ref != "":
		return "a reference to " + field.Ref
	case field.ItemsRef != "":
		return "an array of " + field.ItemsRef
	}
	return "a complex value"
}

// substitutePathParameters replaces `{name}` segments from caller-supplied
// `-path-param name=value` pairs.
func substitutePathParameters(operation operations.ExternalOperation, params []string) (string, error) {
	values := map[string]string{}
	for _, param := range params {
		name, value, ok := strings.Cut(param, "=")
		if !ok || name == "" {
			return "", newError("PATH_PARAMETER_INVALID", "path parameter %q is not name=value", param)
		}
		if _, seen := values[name]; seen {
			return "", newError("PATH_PARAMETER_INVALID", "path parameter %q is supplied more than once", name)
		}
		values[name] = value
	}
	for _, declared := range operation.PathParameters {
		if _, ok := values[declared]; !ok {
			return "", newError("PATH_PARAMETER_MISSING",
				"the path declares {%s} but no -path-param %s=value was supplied", declared, declared)
		}
	}
	for name := range values {
		declared := false
		for _, candidate := range operation.PathParameters {
			if candidate == name {
				declared = true
				break
			}
		}
		if !declared {
			return "", newError("PATH_PARAMETER_UNKNOWN",
				"the document declares no path parameter %q", name)
		}
	}
	path := operation.Path
	for name, value := range values {
		path = strings.ReplaceAll(path, "{"+name+"}", url.PathEscape(value))
	}
	return path, nil
}

// mergeQueryParameters checks caller-supplied query names against the document
// and returns the encoded query plus the names actually sent.
func mergeQueryParameters(operation operations.ExternalOperation, params []string) (url.Values, []string, error) {
	values := url.Values{}
	for _, param := range params {
		name, value, ok := strings.Cut(param, "=")
		if !ok || name == "" {
			return nil, nil, newError("QUERY_PARAMETER_INVALID", "query parameter %q is not name=value", param)
		}
		if !declaresQuery(operation, name) {
			return nil, nil, newError("QUERY_PARAMETER_UNKNOWN",
				"the document declares no query parameter %q for %s %s", name, upperMethod(operation.Method), operation.Path)
		}
		values.Add(name, value)
	}
	return values, queryNamesOf(values), nil
}

func queryNamesOf(values url.Values) []string {
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func declaresQuery(operation operations.ExternalOperation, name string) bool {
	for _, declared := range operation.QueryParameters {
		if declared == name {
			return true
		}
	}
	return false
}

// shapedSchema returns the fields the import shaped for a component schema.
func shapedSchema(contract operationsContract, name string) (operations.ExternalSchemaFields, bool) {
	for _, fields := range contract.Schemas.Fields {
		if fields.Schema == name {
			return fields, true
		}
	}
	return operations.ExternalSchemaFields{}, false
}

func credentialDescription(credential Credential) CredentialDescription {
	return CredentialDescription{
		Scheme:  credential.Scheme,
		Env:     credential.Env,
		Present: credential.Env != "" && os.Getenv(credential.Env) != "",
	}
}

func credentialHeaderName(credential Credential) string {
	switch credential.Scheme {
	case "bearer", "basic":
		return "Authorization"
	case "api-key-header":
		return credential.Header
	}
	return ""
}

// validateBoundURL confines an actual URL to the selected binding's origin
// and base path. Refuse traversal rather than normalizing to another endpoint.
func validateBoundURL(rawURL string, binding Binding) error {
	base, baseErr := url.Parse(binding.BaseURL)
	target, targetErr := url.Parse(rawURL)
	if baseErr != nil || targetErr != nil || target.User != nil || target.Fragment != "" || strings.Contains(rawURL, "#") {
		return newError("REQUEST_URL_INVALID", "invalid bound request URL")
	}
	if !strings.EqualFold(base.Scheme, target.Scheme) || !strings.EqualFold(base.Host, target.Host) {
		return newError("REQUEST_DESTINATION_MISMATCH", "request origin differs from the selected binding")
	}
	if !safeBoundPath(base.Path) || !safeBoundPath(target.Path) {
		return newError("REQUEST_URL_INVALID", "request path contains an ambiguous segment")
	}
	prefix := strings.TrimRight(base.Path, "/")
	if prefix != "" && target.Path != prefix && !strings.HasPrefix(target.Path, prefix+"/") {
		return newError("REQUEST_DESTINATION_MISMATCH", "request path is outside the selected binding")
	}
	return nil
}

func safeBoundPath(path string) bool {
	if strings.Contains(path, "\\") {
		return false
	}
	for _, segment := range strings.Split(path, "/") {
		if segment == "." || segment == ".." {
			return false
		}
	}
	return true
}

func joinURL(base, path string) string {
	return strings.TrimRight(base, "/") + "/" + strings.TrimLeft(path, "/")
}

// bindingIdentity digests the non-secret binding facts that change what the
// request means to the receiver. The credential value is not included; the
// scheme, environment name and route are, so switching tenant headers or a
// credential route changes the request hash even when URL and body are equal.
func bindingIdentity(binding Binding) string {
	type identity struct {
		MediaType         string            `json:"mediaType,omitempty"`
		DefaultHeaders    map[string]string `json:"defaultHeaders,omitempty"`
		Credential        *Credential       `json:"credential,omitempty"`
		IdempotencyHeader string            `json:"idempotencyHeader,omitempty"`
	}
	out := identity{
		MediaType:      binding.MediaType,
		DefaultHeaders: binding.DefaultHeaders,
		Credential:     binding.Credential,
	}
	if binding.Idempotency != nil {
		out.IdempotencyHeader = binding.Idempotency.Header
	}
	encoded, err := json.Marshal(out)
	if err != nil {
		return ""
	}
	return digestBytes(encoded)
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func lowerMethod(method string) string {
	return strings.ToLower(strings.TrimSpace(method))
}

func upperMethod(method string) string {
	return strings.ToUpper(strings.TrimSpace(method))
}
