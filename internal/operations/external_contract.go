package operations

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// ExternalContractSchemaVersion identifies the read-only projection of an
// external API document (OpenAPI 3.x) into the shapes TEI can talk about.
const ExternalContractSchemaVersion = "tei.operations.external-contract/v0"

// ExternalContract is what an external OpenAPI document declares, read without
// pretending it is TEI meaning.
//
// Two boundaries are the whole point of this projection:
//
//   - Reading a document is not accepting it. A schema that parses cleanly is a
//     candidate a human decides about; it is not Accepted Meaning, not a
//     Provider selection and not permission to call the endpoint.
//   - What the reader could not express is listed, never dropped. An OpenAPI
//     document can declare things TEI has no place for, and a retained fixture
//     can keep only part of it; each gap is named with its reason, because a
//     silently narrowed contract is a contract nobody re-read.
type ExternalContract struct {
	SchemaVersion string `json:"schemaVersion"`
	Effect        string `json:"effect"`
	// Document is the reading of the document's own identity. The declared
	// edition is carried verbatim: claiming it is "3.1" when the document said
	// "3.2.1" would make a later reader think the wrong grammar was applied.
	Document ExternalDocumentIdentity `json:"document"`
	// Operations lists one entry per path/method pair the document declares.
	Operations []ExternalOperation `json:"operations"`
	// Schemas counts and names the component schemas read, so "no schemas" is
	// distinguishable from "schemas were not looked at".
	Schemas ExternalSchemas `json:"schemas"`
	// Unresolved names everything the reader could not map, with a reason.
	Unresolved []ExternalUnresolved `json:"unresolved,omitempty"`
	// AuthorityLimits states what this answer does not grant.
	AuthorityLimits []string `json:"authorityLimits"`
}

// ExternalDocumentIdentity is the document's own metadata.
type ExternalDocumentIdentity struct {
	OpenAPI string `json:"openapi"`
	// Title and Version come from the document's info block, when it has one.
	Title   string   `json:"title,omitempty"`
	Version string   `json:"version,omitempty"`
	Servers []string `json:"servers,omitempty"`
	// Retention names a wrapper that says where a retained fixture came from,
	// when the document carries one. An empty value means the document was
	// read directly and names no origin.
	Retention *ExternalRetention `json:"retention,omitempty"`
}

// ExternalRetention is the provenance a retained fixture records about itself.
type ExternalRetention struct {
	Repository string `json:"repository,omitempty"`
	Path       string `json:"path,omitempty"`
	BlobSHA    string `json:"sourceGitBlobSha,omitempty"`
	Version    string `json:"version,omitempty"`
}

// ExternalOperation is one path/method pair.
type ExternalOperation struct {
	// OperationID is the document's own operationId when it declares one. It is
	// the only stable name an OpenAPI document offers, and it is optional, so an
	// empty value is normal and means "this operation has no stable name".
	OperationID string `json:"operationId,omitempty"`
	Method      string `json:"method"`
	Path        string `json:"path"`
	// PathParameters lists the `{name}` segments the path declares.
	PathParameters []string `json:"pathParameters,omitempty"`
	// QueryParameters and HeaderParameters name the declared parameters by
	// location, so a caller can see what the document says without reading it.
	QueryParameters  []string `json:"queryParameters,omitempty"`
	HeaderParameters []string `json:"headerParameters,omitempty"`
	// RequestSchema names the component schema of the request body, when the
	// document declares one directly.
	RequestSchema string `json:"requestSchema,omitempty"`
	// ResponseSchemas maps each declared status code to the component schema it
	// answers with. An empty value says "declared, no schema".
	ResponseSchemas map[string]string `json:"responseSchemas,omitempty"`
	// Security names the security schemes this operation requires, when the
	// document declares them. An empty list means the document declared none;
	// it does NOT mean the endpoint needs no authentication.
	Security   []string `json:"security,omitempty"`
	Unresolved []string `json:"unresolved,omitempty"`
}

// ExternalSchemas counts the component schemas that were read.
type ExternalSchemas struct {
	Count int      `json:"count"`
	Names []string `json:"names"`
}

// ExternalUnresolved is one thing the reader could not map.
type ExternalUnresolved struct {
	Subject string `json:"subject"`
	Reason  string `json:"reason"`
	Detail  string `json:"detail"`
}

// ExternalContractAuthorityLimits is the fixed set of statements this projection
// makes about its own authority.
func ExternalContractAuthorityLimits() []string {
	return []string{
		"external-contract-is-a-read-only-import",
		"a-read-schema-is-not-accepted-meaning",
		"a-declared-endpoint-is-not-a-currently-callable-provider",
		"document-schema-version-is-not-a-tei-semantic-version",
		"no-authentication-or-network-authority-is-granted",
	}
}

// --- decoding shapes ---

type openAPIDocument struct {
	OpenAPI    string                     `json:"openapi"`
	Info       *openAPIInfo               `json:"info"`
	Servers    []openAPIServer            `json:"servers"`
	Paths      map[string]json.RawMessage `json:"paths"`
	Components *openAPIComponents         `json:"components"`
	// Source is not part of OpenAPI. It appears in retained fixtures that wrap
	// the document with where it came from, so the wrapper's provenance is kept.
	Source *struct {
		Repository string `json:"repository"`
		Path       string `json:"path"`
		BlobSHA    string `json:"source_git_blob_sha"`
		Version    string `json:"version"`
		OpenAPI    string `json:"openapi"`
	} `json:"source"`
}

type openAPIInfo struct {
	Title   string `json:"title"`
	Version string `json:"version"`
}

type openAPIServer struct {
	URL string `json:"url"`
}

type openAPIComponents struct {
	Schemas map[string]json.RawMessage `json:"schemas"`
}

// openAPIPathItem is a raw path entry; each key is either an HTTP method (a
// full operation object) or one of the retained-declaration keys.
type openAPIPathItem map[string]json.RawMessage

type openAPIOperation struct {
	OperationID string `json:"operationId"`
	Parameters  []struct {
		Name string `json:"name"`
		In   string `json:"in"`
	} `json:"parameters"`
	RequestBody *openAPIBody               `json:"requestBody"`
	Responses   map[string]openAPIResponse `json:"responses"`
	Security    []map[string][]string      `json:"security"`
}

type openAPIBody struct {
	Content map[string]openAPIMediaType `json:"content"`
}

type openAPIResponse struct {
	Content map[string]openAPIMediaType `json:"content"`
}

type openAPIMediaType struct {
	Schema openAPISchemaRef `json:"schema"`
}

type openAPISchemaRef struct {
	Ref string `json:"$ref"`
}

// retainedDeclaration is the reduced path shape a retained fixture may carry:
// the verbs and their response codes, without full operation objects. The EKI
// snapshot is one, and its README says so. It is read as exactly what it is —
// path, method and response codes — and the body and parameter detail it omits
// is named as unresolved rather than assumed.
type retainedDeclaration struct {
	Verbs     []string            `json:"verbs"`
	Responses map[string][]string `json:"responses"`
}

// --- reading ---

// ReadExternalContract reads one OpenAPI document. The bytes are the document as
// received; the reader does not fetch anything.
func ReadExternalContract(document []byte) (ExternalContract, error) {
	var parsed openAPIDocument
	if err := json.Unmarshal(document, &parsed); err != nil {
		return ExternalContract{}, fmt.Errorf("the document is not JSON: %w", err)
	}
	edition := declaredOpenAPIEdition(parsed)
	if edition == "" {
		return ExternalContract{}, fmt.Errorf("the document declares no openapi edition, so it is not an OpenAPI document")
	}

	out := ExternalContract{
		SchemaVersion: ExternalContractSchemaVersion,
		Effect:        "read-only",
		Document: ExternalDocumentIdentity{
			OpenAPI: edition,
		},
		Operations:      []ExternalOperation{},
		AuthorityLimits: ExternalContractAuthorityLimits(),
	}
	if parsed.Info != nil {
		out.Document.Title = parsed.Info.Title
		out.Document.Version = parsed.Info.Version
	}
	if parsed.Source != nil {
		out.Document.Retention = &ExternalRetention{
			Repository: parsed.Source.Repository,
			Path:       parsed.Source.Path,
			BlobSHA:    parsed.Source.BlobSHA,
			Version:    parsed.Source.Version,
		}
		// A retained fixture records the API info version under source.version
		// when the wrapped document has no info block.
		if out.Document.Version == "" {
			out.Document.Version = parsed.Source.Version
		}
	}
	for _, server := range parsed.Servers {
		if strings.TrimSpace(server.URL) != "" {
			out.Document.Servers = append(out.Document.Servers, server.URL)
		}
	}

	if parsed.Components != nil {
		for name := range parsed.Components.Schemas {
			out.Schemas.Names = append(out.Schemas.Names, name)
		}
		sort.Strings(out.Schemas.Names)
		out.Schemas.Count = len(out.Schemas.Names)
	}

	paths := make([]string, 0, len(parsed.Paths))
	for path := range parsed.Paths {
		paths = append(paths, path)
	}
	sort.Strings(paths)

	for _, path := range paths {
		var item openAPIPathItem
		if err := json.Unmarshal(parsed.Paths[path], &item); err != nil {
			out.Unresolved = append(out.Unresolved, ExternalUnresolved{
				Subject: "path " + path,
				Reason:  "path-unreadable",
				Detail:  err.Error(),
			})
			continue
		}
		operations, gaps := readPathItem(path, item)
		out.Operations = append(out.Operations, operations...)
		out.Unresolved = append(out.Unresolved, gaps...)
	}

	sort.Slice(out.Operations, func(i, j int) bool {
		if out.Operations[i].Path != out.Operations[j].Path {
			return out.Operations[i].Path < out.Operations[j].Path
		}
		return out.Operations[i].Method < out.Operations[j].Method
	})
	sort.Slice(out.Unresolved, func(i, j int) bool {
		if out.Unresolved[i].Subject != out.Unresolved[j].Subject {
			return out.Unresolved[i].Subject < out.Unresolved[j].Subject
		}
		return out.Unresolved[i].Reason < out.Unresolved[j].Reason
	})
	if len(out.Unresolved) == 0 {
		out.Unresolved = nil
	}
	if len(out.Operations) == 0 {
		out.Unresolved = append(out.Unresolved, ExternalUnresolved{
			Subject: "paths",
			Reason:  "no-operation-declared",
			Detail:  "the document declares no path/method pair this reader maps, so it states no callable operation",
		})
	}
	return out, nil
}

// declaredOpenAPIEdition returns the edition the document declares. A retained
// fixture may record it in a wrapper `source` block instead of at the top level.
// Both are the document's own statement, so both are read; neither is inferred.
func declaredOpenAPIEdition(parsed openAPIDocument) string {
	if edition := strings.TrimSpace(parsed.OpenAPI); edition != "" {
		return edition
	}
	if parsed.Source != nil {
		return strings.TrimSpace(parsed.Source.OpenAPI)
	}
	return ""
}

// readPathItem reads one path entry. It prefers full operation objects and falls
// back to a retained declaration; a path that carries both is read as operations
// and the retained block is reported, so the two cannot silently disagree.
func readPathItem(path string, item openAPIPathItem) ([]ExternalOperation, []ExternalUnresolved) {
	var operations []ExternalOperation
	var gaps []ExternalUnresolved

	_, hasRetained := item["verbs"]
	_, hasRetainedResponses := item["responses"]
	hadOperation := false
	for _, method := range openAPIMethods() {
		raw, ok := item[method]
		if !ok {
			continue
		}
		hadOperation = true
		operation, err := readOperationObject(path, method, raw)
		if err != nil {
			gaps = append(gaps, ExternalUnresolved{
				Subject: method + " " + path,
				Reason:  "operation-unreadable",
				Detail:  err.Error(),
			})
			continue
		}
		operations = append(operations, operation)
	}

	switch {
	case hasRetained && hasRetainedResponses && hadOperation:
		gaps = append(gaps, ExternalUnresolved{
			Subject: "path " + path,
			Reason:  "retained-declaration-beside-operations",
			Detail:  "the path carries both full operations and a retained `verbs`/`responses` block; the operations were read and the retained block is named so the two cannot silently disagree",
		})
	case hasRetained && hasRetainedResponses:
		retainedOps, retainedGaps := readRetainedDeclaration(path, item)
		operations = append(operations, retainedOps...)
		gaps = append(gaps, retainedGaps...)
	case hasRetained || hasRetainedResponses:
		gaps = append(gaps, ExternalUnresolved{
			Subject: "path " + path,
			Reason:  "retained-declaration-incomplete",
			Detail:  "the path carries only one of `verbs` and `responses`, so the retained declaration cannot be read as a method list",
		})
	}

	// Keys a path item may carry that this reader does not map. Boilerplate is
	// exempt because it is not a claim about the interface.
	for key := range item {
		if isOpenAPIMethod(key) || isOpenAPIPathBoilerplate(key) {
			continue
		}
		if key == "verbs" || key == "responses" {
			continue
		}
		gaps = append(gaps, ExternalUnresolved{
			Subject: "path " + path,
			Reason:  "unmapped-path-item-key",
			Detail:  "the path item declares \"" + key + "\", which this reader does not map; it is named rather than silently dropped",
		})
	}
	return operations, gaps
}

// readRetainedDeclaration reads the reduced path shape.
func readRetainedDeclaration(path string, item openAPIPathItem) ([]ExternalOperation, []ExternalUnresolved) {
	encoded, err := json.Marshal(map[string]json.RawMessage(item))
	if err != nil {
		return nil, []ExternalUnresolved{{
			Subject: "path " + path,
			Reason:  "retained-declaration-unreadable",
			Detail:  err.Error(),
		}}
	}
	var retained retainedDeclaration
	if err := json.Unmarshal(encoded, &retained); err != nil {
		return nil, []ExternalUnresolved{{
			Subject: "path " + path,
			Reason:  "retained-declaration-unreadable",
			Detail:  err.Error(),
		}}
	}
	var out []ExternalOperation
	for _, method := range retained.Verbs {
		operation := ExternalOperation{
			Method:          method,
			Path:            path,
			PathParameters:  pathParameters(path),
			ResponseSchemas: map[string]string{},
		}
		for _, code := range retained.Responses[method] {
			// An empty value says "declared, no schema".
			operation.ResponseSchemas[code] = ""
		}
		out = append(out, operation)
	}
	// A retained declaration is exactly the case where detail is missing: say so
	// once per path rather than leaving a reader to infer it from absent fields.
	return out, []ExternalUnresolved{{
		Subject: "path " + path,
		Reason:  "retained-declaration-has-no-schema",
		Detail:  "this fixture keeps path/method/response codes only, so it declares no request or response schema; reading it as a complete operation would invent the body",
	}}
}

// readOperationObject maps one raw OpenAPI operation object.
func readOperationObject(path, method string, raw json.RawMessage) (ExternalOperation, error) {
	var parsed openAPIOperation
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return ExternalOperation{}, fmt.Errorf("the operation is not an object: %w", err)
	}
	out := ExternalOperation{
		OperationID:    parsed.OperationID,
		Method:         method,
		Path:           path,
		PathParameters: pathParameters(path),
	}
	for _, parameter := range parsed.Parameters {
		switch parameter.In {
		case "query":
			out.QueryParameters = append(out.QueryParameters, parameter.Name)
		case "header":
			out.HeaderParameters = append(out.HeaderParameters, parameter.Name)
		case "path":
			// Already named by the path itself.
		default:
			out.Unresolved = append(out.Unresolved, "parameter "+parameter.Name+" in "+parameter.In+" is not mapped")
		}
	}
	sort.Strings(out.QueryParameters)
	sort.Strings(out.HeaderParameters)

	if parsed.RequestBody != nil {
		if name, ok := componentSchemaName(parsed.RequestBody.Content); ok {
			out.RequestSchema = name
		} else {
			out.Unresolved = append(out.Unresolved, "the request body has no application/json schema this reader can name")
		}
	}
	if len(parsed.Responses) > 0 {
		out.ResponseSchemas = map[string]string{}
		for code, response := range parsed.Responses {
			name, _ := componentSchemaName(response.Content)
			out.ResponseSchemas[code] = name
		}
	}
	for _, requirement := range parsed.Security {
		for scheme := range requirement {
			out.Security = append(out.Security, scheme)
		}
	}
	sort.Strings(out.Security)
	if len(out.Unresolved) == 0 {
		out.Unresolved = nil
	}
	return out, nil
}

// componentSchemaName returns the component name a content map's schema points
// at, when it references components/schemas.
func componentSchemaName(content map[string]openAPIMediaType) (string, bool) {
	entry, ok := content["application/json"]
	if !ok {
		return "", false
	}
	const prefix = "#/components/schemas/"
	ref := entry.Schema.Ref
	if !strings.HasPrefix(ref, prefix) {
		return "", false
	}
	name := strings.TrimPrefix(ref, prefix)
	if name == "" || strings.Contains(name, "/") {
		return "", false
	}
	return name, true
}

// pathParameters names the `{name}` segments a path declares.
func pathParameters(path string) []string {
	var out []string
	for {
		open := strings.Index(path, "{")
		if open < 0 {
			break
		}
		rest := path[open+1:]
		close := strings.Index(rest, "}")
		if close < 0 {
			break
		}
		name := rest[:close]
		if name != "" {
			out = append(out, name)
		}
		path = rest[close+1:]
	}
	sort.Strings(out)
	return out
}

// openAPIMethods is the verb set this reader maps, in a fixed order.
func openAPIMethods() []string {
	return []string{"get", "head", "post", "put", "patch", "delete", "options", "trace"}
}

func isOpenAPIMethod(key string) bool {
	for _, method := range openAPIMethods() {
		if key == method {
			return true
		}
	}
	return false
}

// isOpenAPIPathBoilerplate reports keys that describe presentation rather than
// the interface, so they are not reported as unmapped claims.
func isOpenAPIPathBoilerplate(key string) bool {
	switch key {
	case "summary", "description", "parameters", "servers", "$ref":
		return true
	}
	return false
}
