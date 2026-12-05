package operations

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tei/internal/core"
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

// ExternalSchemas counts the component schemas that were read and, for the ones
// this reader could shape, names each declared field.
//
// The fields are what a person needs in order to answer U15's question ("which
// TEI meaning does this external field correspond to?"). They are read as the
// document writes them — a field's JSON type, whether it is required, the
// component it references, the closed value set it allows — and nothing is
// mapped to a TEI type here: that mapping is the decision, and inventing it
// would answer U15 by assumption.
type ExternalSchemas struct {
	Count int      `json:"count"`
	Names []string `json:"names"`
	// Fields lists one entry per component schema whose body this reader was
	// able to shape. A schema it could not shape is absent and named in
	// Unresolved instead.
	Fields []ExternalSchemaFields `json:"fields,omitempty"`
}

// ExternalSchemaFields is one component schema's declared fields.
type ExternalSchemaFields struct {
	Schema string `json:"schema"`
	// Type is the schema's own declared type (usually "object").
	Type string `json:"type,omitempty"`
	// Required names the properties the document marks required.
	Required   []string              `json:"required,omitempty"`
	Properties []ExternalSchemaField `json:"properties,omitempty"`
	// Unresolved names the parts of this schema the reader did not shape.
	Unresolved []string `json:"unresolved,omitempty"`
}

// ExternalSchemaField is one declared property.
type ExternalSchemaField struct {
	Name string `json:"name"`
	// Type is the field's JSON type ("string", "integer", "array", "object").
	Type string `json:"type,omitempty"`
	// Ref names the component schema the field points at, when it is a
	// reference rather than an inline description.
	Ref string `json:"ref,omitempty"`
	// ItemsRef names the component schema an array's items point at.
	ItemsRef string `json:"itemsRef,omitempty"`
	// Format is the declared format hint ("date-time", "uri-reference").
	Format string `json:"format,omitempty"`
	// Const is the single value the document pins the field to, when it does.
	Const string `json:"const,omitempty"`
	// Enum is the closed value set the document allows, when it declares one.
	Enum []string `json:"enum,omitempty"`
	// TypeMapping is a CANDIDATE correspondence to one of TEI's standard
	// primitives, derived from the JSON type and any format hint. It is a
	// candidate because the wire type does not decide the business meaning: a
	// `string` may be an identifier, free text, a code, or a date written out.
	// Whoever answers U15 accepts or rejects each candidate; this projection
	// only says what the document's own type information supports.
	TypeMapping *ExternalTypeMapping `json:"typeMapping,omitempty"`
}

// ExternalTypeMapping is one candidate correspondence between an external
// field's declared type and a standard TEI primitive.
//
// Two different reasons make a field unmapped or ambiguous, and the projection
// keeps them apart:
//
//   - `unmapped`: the document's type information does not single out a
//     primitive (a bare `string` could be many), so no candidate is offered.
//   - `ambiguous`: several primitives fit equally (an `integer` fits both
//     `std.integer` and, in an identifier position, `std.identifier`), so the
//     candidates are listed and none is chosen.
//
// A mapped candidate is a proposal, not an accepted meaning: nothing here makes
// a field part of TEI's model.
type ExternalTypeMapping struct {
	// Status is "candidate", "ambiguous" or "unmapped".
	Status string `json:"status"`
	// Candidate is the single standard primitive that fits, when Status is
	// "candidate".
	Candidate core.CanonicalID `json:"candidate,omitempty"`
	// Candidates lists every standard primitive that fits, when Status is
	// "ambiguous".
	Candidates []core.CanonicalID `json:"candidates,omitempty"`
	// Reason states what in the document's type information led to this
	// answer, including why a field is unmapped.
	Reason string `json:"reason"`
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

// openAPISchemaBody is the subset of a component schema this reader shapes.
// Keywords it does not model (allOf, oneOf, anyOf, not, patternProperties,
// dependentSchemas) are detected by inspecting the raw map, so they are
// reported rather than silently dropped.
type openAPISchemaBody struct {
	Type       string `json:"type"`
	Properties map[string]struct {
		Type   string            `json:"type"`
		Ref    string            `json:"$ref"`
		Format string            `json:"format"`
		Const  json.RawMessage   `json:"const"`
		Enum   []json.RawMessage `json:"enum"`
		Items  *openAPISchemaRef `json:"items"`
	} `json:"properties"`
	Required []string `json:"required"`
}

// readExternalSchema shapes one component schema's declared fields. It returns
// nil when the schema is not an object this reader can shape, plus the gaps it
// found, so a caller never mistakes "could not read" for "has no fields".
func readExternalSchema(name string, raw json.RawMessage) (*ExternalSchemaFields, []ExternalUnresolved) {
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(raw, &keys); err != nil {
		return nil, []ExternalUnresolved{{
			Subject: "schema " + name,
			Reason:  "schema-unreadable",
			Detail:  "the component is not a JSON object: " + err.Error(),
		}}
	}
	// Keywords that describe composition rather than a flat field list. They
	// are named because a reader that ignored them would publish a narrower
	// contract than the document declares.
	var gaps []ExternalUnresolved
	for _, composition := range []string{"allOf", "oneOf", "anyOf", "not", "patternProperties", "dependentSchemas", "$ref"} {
		if _, present := keys[composition]; !present {
			continue
		}
		gaps = append(gaps, ExternalUnresolved{
			Subject: "schema " + name,
			Reason:  "composition-not-mapped",
			Detail:  "the schema declares \"" + composition + "\", which this reader does not flatten; the fields listed for this schema are only its direct properties",
		})
	}

	var body openAPISchemaBody
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, append(gaps, ExternalUnresolved{
			Subject: "schema " + name,
			Reason:  "schema-unreadable",
			Detail:  err.Error(),
		})
	}
	if body.Type != "" && body.Type != "object" {
		// A component that is not an object (a bare alias, an array) has no
		// property list to shape.
		fields := &ExternalSchemaFields{
			Schema: name,
			Type:   body.Type,
		}
		gaps = append(gaps, ExternalUnresolved{
			Subject: "schema " + name,
			Reason:  "not-an-object",
			Detail:  "the component declares type \"" + body.Type + "\", so it has no property list; its fields are not listed",
		})
		return fields, gaps
	}

	fields := &ExternalSchemaFields{
		Schema:   name,
		Type:     body.Type,
		Required: append([]string(nil), body.Required...),
	}
	sort.Strings(fields.Required)

	names := make([]string, 0, len(body.Properties))
	for property := range body.Properties {
		names = append(names, property)
	}
	sort.Strings(names)

	for _, property := range names {
		declared := body.Properties[property]
		field := ExternalSchemaField{
			Name:   property,
			Type:   declared.Type,
			Ref:    componentNameFromRef(declared.Ref),
			Format: declared.Format,
		}
		if declared.Items != nil {
			field.ItemsRef = componentNameFromRef(declared.Items.Ref)
		}
		if len(declared.Const) > 0 {
			field.Const = jsonScalarText(declared.Const)
		}
		for _, value := range declared.Enum {
			field.Enum = append(field.Enum, jsonScalarText(value))
		}
		field.TypeMapping = candidateTypeMapping(field)
		fields.Properties = append(fields.Properties, field)
	}
	return fields, gaps
}

// candidateTypeMapping proposes which standard TEI primitive an external field's
// declared type fits. It reads only the document's own type information — the
// JSON type, the format hint and the declared value set — and it never picks a
// primitive the document does not support.
//
// The three outcomes are kept apart because they mean different things to the
// person answering U15: one candidate (the document's type decides), several
// candidates (the document's type is compatible with more than one business
// type, so a human must choose), and none (a bare string could be an
// identifier, text or a code, and the document does not say which).
func candidateTypeMapping(field ExternalSchemaField) *ExternalTypeMapping {
	switch field.Type {
	case "boolean":
		return candidateOne("std.boolean", "the declared JSON type is boolean")
	case "integer":
		// An integer is compatible with both a number and an identifier: the
		// wire type does not say whether the value is a quantity or a key.
		if field.Format == "int64" {
			return candidateMany(
				[]core.CanonicalID{"std.integer", "std.identifier"},
				"the declared JSON type is integer (format int64); an integer value can be a quantity or an identifier, and the document does not say which",
			)
		}
		return candidateMany(
			[]core.CanonicalID{"std.integer", "std.identifier"},
			"the declared JSON type is integer; an integer value can be a quantity or an identifier, and the document does not say which",
		)
	case "string":
		switch field.Format {
		case "date-time":
			return candidateOne("std.datetime", "the declared format is date-time")
		case "date":
			return candidateOne("std.date", "the declared format is date")
		case "time":
			return candidateOne("std.time", "the declared format is time")
		case "uri-reference", "uri":
			// A URI has no standard TEI primitive of its own; it is text at the
			// wire level and a reference at the business level, and TEI does not
			// have a `std.uri`.
			return candidateOne("std.text", "the declared format is a URI reference, which TEI models as text (there is no std.uri)")
		case "byte", "binary":
			return candidateOne("std.binary", "the declared format is binary")
		}
		// No format hint: a string could be an identifier, a code or free text.
		// The declared value set narrows it, but not to one primitive: an enum
		// of codes and an enum of free-text choices look the same on the wire.
		if len(field.Enum) > 0 {
			return candidateMany(
				[]core.CanonicalID{"std.code", "std.text"},
				"the declared JSON type is string with a closed value set; a closed set can be a code list or a restricted text, and the document does not say which",
			)
		}
		if field.Const != "" {
			return candidateMany(
				[]core.CanonicalID{"std.code", "std.text"},
				"the declared JSON type is string pinned to one value; a pinned string can be a discriminator code or fixed text",
			)
		}
		return candidateMany(
			[]core.CanonicalID{"std.identifier", "std.code", "std.text"},
			"the declared JSON type is string with no format or value set; an identifier, a code and free text are indistinguishable on the wire",
		)
	case "number":
		// A JSON number may be a decimal or a money amount; TEI's decimal
		// travels as text, so the wire type alone cannot decide.
		return candidateMany(
			[]core.CanonicalID{"std.decimal", "std.money"},
			"the declared JSON type is number; a decimal and a money amount are distinguishable by meaning, not by wire type",
		)
	case "array", "object":
		return &ExternalTypeMapping{
			Status: "unmapped",
			Reason: "the declared JSON type is " + field.Type + ", which is a structure rather than a scalar; TEI's standard primitives describe scalars, so a correspondence needs a Data or Relation decision, not a type mapping",
		}
	}
	return &ExternalTypeMapping{
		Status: "unmapped",
		Reason: "the field declares no JSON type this reader can map",
	}
}

func candidateOne(primitive core.CanonicalID, reason string) *ExternalTypeMapping {
	return &ExternalTypeMapping{Status: "candidate", Candidate: primitive, Reason: reason}
}

func candidateMany(primitives []core.CanonicalID, reason string) *ExternalTypeMapping {
	return &ExternalTypeMapping{Status: "ambiguous", Candidates: primitives, Reason: reason}
}

// componentNameFromRef turns a components/schemas reference into the component
// name, leaving anything else as the empty string so a non-component reference
// is not mistaken for one.
func componentNameFromRef(ref string) string {
	const prefix = "#/components/schemas/"
	if !strings.HasPrefix(ref, prefix) {
		return ""
	}
	name := strings.TrimPrefix(ref, prefix)
	if name == "" || strings.Contains(name, "/") {
		return ""
	}
	return name
}

// jsonScalarText renders a JSON scalar as the text the document wrote, so a
// const or an enum member is carried verbatim rather than re-encoded.
func jsonScalarText(raw json.RawMessage) string {
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return text
	}
	// Not a string: keep the number/bool literal as written.
	return strings.TrimSpace(string(raw))
}

// danglingSchemaReferences finds the component names a field points at that the
// document does not declare, and reports each one once. A retained fixture keeps
// only selected schemas, so this gap is normal — but a reader who saw only the
// field list would think the document described a target it never described.
func danglingSchemaReferences(fields []ExternalSchemaFields, declared []string) []ExternalUnresolved {
	known := make(map[string]bool, len(declared))
	for _, name := range declared {
		known[name] = true
	}
	missing := map[string][]string{}
	for _, schema := range fields {
		for _, property := range schema.Properties {
			for _, target := range []string{property.Ref, property.ItemsRef} {
				if target == "" || known[target] {
					continue
				}
				missing[target] = append(missing[target], schema.Schema+"."+property.Name)
			}
		}
	}
	targets := make([]string, 0, len(missing))
	for target := range missing {
		targets = append(targets, target)
	}
	sort.Strings(targets)

	var out []ExternalUnresolved
	for _, target := range targets {
		from := missing[target]
		sort.Strings(from)
		out = append(out, ExternalUnresolved{
			Subject: "schema " + target,
			Reason:  "referenced-schema-not-declared",
			Detail:  "the document references component " + target + " from " + strings.Join(from, ", ") + " but does not declare it; a retained fixture may keep only selected schemas, so the referenced fields are not described here",
		})
	}
	return out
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

		// Shape each schema's declared fields, in the same sorted order, so a
		// reader can see what the document says about each field instead of
		// only its name. A schema this reader cannot shape is named as
		// unresolved rather than silently dropped from the list.
		for _, name := range out.Schemas.Names {
			fields, gaps := readExternalSchema(name, parsed.Components.Schemas[name])
			if fields != nil {
				out.Schemas.Fields = append(out.Schemas.Fields, *fields)
			}
			out.Unresolved = append(out.Unresolved, gaps...)
		}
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

	// A reference to a component the document does not declare is a real gap: a
	// retained fixture keeps only selected schemas, and a caller that read the
	// field list without knowing this would think the document described a
	// field it never described. Named for every distinct missing target.
	out.Unresolved = append(out.Unresolved, danglingSchemaReferences(out.Schemas.Fields, out.Schemas.Names)...)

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
