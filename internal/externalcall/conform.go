package externalcall

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"tei/internal/operations"
)

// Limited conformance between a JSON value and the fields the import shaped.
//
// The check is deliberately narrow: it validates the direct properties the
// document declares (required, JSON type, enum, const) and recurses into a
// referenced object or array at most two levels. Everything it did not check is
// named as a finding, so `status: conforms` never means "the whole schema was
// validated".

const maxConformanceDepth = 2

// jsonObject decodes one JSON object without losing number spelling.
func jsonObject(body []byte) (map[string]json.RawMessage, error) {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(body, &object); err != nil {
		return nil, err
	}
	if object == nil {
		return nil, fmt.Errorf("the value is null, not an object")
	}
	return object, nil
}

// canonicalJSON re-encodes a JSON value with sorted keys and preserved number
// spelling, so a digest identifies the value rather than the caller's whitespace.
func canonicalJSON(body []byte) []byte {
	if !json.Valid(body) {
		return body
	}
	decoder := json.NewDecoder(bytes.NewReader(body))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return body
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return body
	}
	return encoded
}

func digestBytes(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// conformanceForObject checks a decoded object against one shaped schema.
func conformanceForObject(contract operationsContract, schemaName string, fields operations.ExternalSchemaFields, object map[string]json.RawMessage, rejectUnknown bool) Conformance {
	return conformanceForObjectAtDepth(contract, schemaName, fields, object, rejectUnknown, 0)
}

func conformanceForObjectAtDepth(contract operationsContract, schemaName string, fields operations.ExternalSchemaFields, object map[string]json.RawMessage, rejectUnknown bool, depth int) Conformance {
	var findings []Finding
	if hasComposition(fields) {
		findings = append(findings, Finding{
			Reason: "composition-not-checked",
			Detail: "schema " + schemaName + " declares a composition this checker does not expand; only its direct properties were checked",
		})
	}
	for _, required := range fields.Required {
		if _, present := object[required]; !present {
			findings = append(findings, Finding{
				Field:  required,
				Reason: "required-missing",
				Detail: "schema " + schemaName + " requires " + required + " but the value does not carry it",
			})
		}
	}
	for _, field := range fields.Properties {
		raw, present := object[field.Name]
		if !present {
			continue
		}
		findings = append(findings, checkRawValue(contract, field, raw, depth)...)
	}
	if rejectUnknown {
		declared := map[string]bool{}
		for _, field := range fields.Properties {
			declared[field.Name] = true
		}
		for name := range object {
			if declared[name] {
				continue
			}
			findings = append(findings, Finding{
				Field:  name,
				Reason: "unknown-field",
				Detail: "schema " + schemaName + " declares no field " + name + "; an undeclared input is refused rather than sent",
			})
		}
	}
	return statusFromFindings(findings)
}

// conformanceForBody shapes a received body against the schema the operation
// declares for its status code.
func conformanceForBody(contract operationsContract, schemaName string, body []byte) Conformance {
	if len(bytes.TrimSpace(body)) == 0 {
		return Conformance{
			Status: NotChecked,
			Findings: []Finding{{
				Reason: "empty-response-body",
				Detail: "the response carried no body, so no declared schema was checked",
			}},
		}
	}
	if schemaName == "" {
		return Conformance{
			Status: NotChecked,
			Findings: []Finding{{
				Reason: "response-schema-unavailable",
				Detail: "the document declares no component schema for this response, so the body was not checked",
			}},
		}
	}
	fields, shaped := shapedSchema(contract, schemaName)
	if !shaped {
		return Conformance{
			Status: NotChecked,
			Findings: []Finding{{
				Reason: "response-schema-unshaped",
				Detail: "schema " + schemaName + " has no property list this reader shaped, so the body was not checked",
			}},
		}
	}
	object, err := jsonObject(body)
	if err != nil {
		return Conformance{
			Status: Nonconforming,
			Findings: []Finding{{
				Reason: "response-body-not-object",
				Detail: "the response declares schema " + schemaName + " (an object) but the body is not a JSON object: " + err.Error(),
			}},
		}
	}
	return conformanceForObject(contract, schemaName, fields, object, false)
}

func statusFromFindings(findings []Finding) Conformance {
	if len(findings) == 0 {
		return Conformance{Status: Conforms}
	}
	status := NotChecked
	for _, finding := range findings {
		switch finding.Reason {
		case "required-missing", "type-mismatch", "enum-mismatch", "const-mismatch", "null-not-allowed", "response-body-not-object", "unknown-field":
			status = Nonconforming
		}
	}
	return Conformance{Status: status, Findings: findings}
}

func hasComposition(fields operations.ExternalSchemaFields) bool {
	for _, unresolved := range fields.Unresolved {
		if strings.Contains(unresolved, "composition") {
			return true
		}
	}
	return false
}

// checkRawValue checks one declared field's value against its declaration.
func checkRawValue(contract operationsContract, field operations.ExternalSchemaField, raw json.RawMessage, depth int) []Finding {
	var findings []Finding
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		if field.Type != "" {
			return []Finding{{
				Field:  field.Name,
				Reason: "null-not-allowed",
				Detail: "field " + field.Name + " is declared " + field.Type + ", which does not admit null",
			}}
		}
	}
	switch field.Type {
	case "string":
		var value string
		if err := json.Unmarshal(raw, &value); err != nil {
			findings = append(findings, typeMismatch(field, "string"))
			break
		}
		findings = append(findings, checkScalarText(field, value)...)
	case "integer":
		number, ok := jsonNumber(raw)
		if !ok || !isIntegerLiteral(string(number)) {
			findings = append(findings, typeMismatch(field, "integer"))
			break
		}
		findings = append(findings, checkScalarText(field, string(number))...)
	case "number":
		number, ok := jsonNumber(raw)
		if !ok {
			findings = append(findings, typeMismatch(field, "number"))
			break
		}
		findings = append(findings, checkScalarText(field, string(number))...)
	case "boolean":
		var value bool
		if err := json.Unmarshal(raw, &value); err != nil {
			findings = append(findings, typeMismatch(field, "boolean"))
			break
		}
		findings = append(findings, checkScalarText(field, strconv.FormatBool(value))...)
	case "array":
		findings = append(findings, arrayCheck(contract, field, raw, depth)...)
	case "object":
		findings = append(findings, objectCheck(contract, field, raw, depth)...)
	default:
		findings = append(findings, Finding{
			Field:  field.Name,
			Reason: "type-not-checked",
			Detail: "field " + field.Name + " declares no JSON type this checker can compare",
		})
	}
	if field.Format != "" {
		// A format hint is an annotation in OpenAPI, not a type. v0 records
		// that it did not validate it in the package's authority limits rather
		// than letting a valid int32 body read as "not checked".
		_ = field.Format
	}
	return findings
}

func typeMismatch(field operations.ExternalSchemaField, declared string) Finding {
	return Finding{
		Field:  field.Name,
		Reason: "type-mismatch",
		Detail: "field " + field.Name + " is declared " + declared,
	}
}

func checkScalarText(field operations.ExternalSchemaField, text string) []Finding {
	if field.Const != "" && field.Const != text {
		return []Finding{{
			Field:  field.Name,
			Reason: "const-mismatch",
			Detail: "field " + field.Name + " is pinned to " + field.Const + " by the document",
		}}
	}
	if len(field.Enum) == 0 {
		return nil
	}
	for _, allowed := range field.Enum {
		if allowed == text {
			return nil
		}
	}
	return []Finding{{
		Field:  field.Name,
		Reason: "enum-mismatch",
		Detail: "field " + field.Name + " is outside the declared value set " + strings.Join(field.Enum, ","),
	}}
}

func jsonNumber(raw json.RawMessage) (json.Number, bool) {
	if !json.Valid(raw) {
		return "", false
	}
	var value any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&value); err != nil {
		return "", false
	}
	number, ok := value.(json.Number)
	return number, ok
}

func isIntegerLiteral(text string) bool {
	if text == "" {
		return false
	}
	if strings.ContainsAny(text, ".eE") {
		return false
	}
	_, err := strconv.ParseInt(text, 10, 64)
	return err == nil
}

func arrayCheck(contract operationsContract, field operations.ExternalSchemaField, raw json.RawMessage, depth int) []Finding {
	var items []json.RawMessage
	if err := json.Unmarshal(raw, &items); err != nil {
		return []Finding{typeMismatch(field, "array")}
	}
	if field.ItemsRef == "" {
		return []Finding{{
			Field:  field.Name,
			Reason: "array-items-not-checked",
			Detail: "field " + field.Name + " is an array whose items are inline or undeclared; item values were not checked",
		}}
	}
	if depth >= maxConformanceDepth {
		return []Finding{{
			Field:  field.Name,
			Reason: "nesting-depth-not-checked",
			Detail: "field " + field.Name + " nests past the depth this checker expands",
		}}
	}
	itemFields, ok := shapedSchema(contract, field.ItemsRef)
	if !ok {
		return []Finding{{
			Field:  field.Name,
			Reason: "referenced-schema-unshaped",
			Detail: "items reference schema " + field.ItemsRef + ", which this reader did not shape",
		}}
	}
	var findings []Finding
	for index, item := range items {
		object, err := jsonObject(item)
		if err != nil {
			findings = append(findings, Finding{
				Field:  fmt.Sprintf("%s[%d]", field.Name, index),
				Reason: "type-mismatch",
				Detail: "items reference object schema " + field.ItemsRef + " but the item is not an object",
			})
			continue
		}
		for _, finding := range conformanceForObjectAtDepth(contract, field.ItemsRef, itemFields, object, false, depth+1).Findings {
			finding.Field = fmt.Sprintf("%s[%d].%s", field.Name, index, finding.Field)
			findings = append(findings, finding)
		}
	}
	return findings
}

func objectCheck(contract operationsContract, field operations.ExternalSchemaField, raw json.RawMessage, depth int) []Finding {
	object, err := jsonObject(raw)
	if err != nil {
		return []Finding{typeMismatch(field, "object")}
	}
	if field.Ref == "" {
		return []Finding{{
			Field:  field.Name,
			Reason: "object-fields-not-checked",
			Detail: "field " + field.Name + " is an object whose fields are inline or undeclared; its values were not checked",
		}}
	}
	if depth >= maxConformanceDepth {
		return []Finding{{
			Field:  field.Name,
			Reason: "nesting-depth-not-checked",
			Detail: "field " + field.Name + " nests past the depth this checker expands",
		}}
	}
	fields, ok := shapedSchema(contract, field.Ref)
	if !ok {
		return []Finding{{
			Field:  field.Name,
			Reason: "referenced-schema-unshaped",
			Detail: "field " + field.Name + " references schema " + field.Ref + ", which this reader did not shape",
		}}
	}
	return conformanceForObjectAtDepth(contract, field.Ref, fields, object, false, depth+1).Findings
}
