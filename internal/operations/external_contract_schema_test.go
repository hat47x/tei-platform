package operations

import "testing"

// TestExternalContractShapesEachSchemaFields pins the schema-field projection:
// what a person needs in order to answer "which TEI meaning does this external
// field correspond to?". The fields are read as the document writes them, and
// nothing is mapped to a TEI type — that mapping is the decision U15 leaves
// open, and inventing it here would answer it by assumption.
func TestExternalContractShapesEachSchemaFields(t *testing.T) {
	contract := readEKISnapshot(t)
	if len(contract.Schemas.Fields) != contract.Schemas.Count {
		t.Fatalf("%d schemas shaped for %d declared; a schema the reader could not shape must be reported, not silently missing",
			len(contract.Schemas.Fields), contract.Schemas.Count)
	}
	if len(contract.Schemas.Fields) == 0 {
		t.Fatal("no schema was shaped, so this test proves nothing")
	}

	byName := map[string]ExternalSchemaFields{}
	for _, schema := range contract.Schemas.Fields {
		byName[schema.Schema] = schema
	}
	taskRequest, ok := byName["TaskRequest"]
	if !ok {
		t.Fatalf("TaskRequest was not shaped: %v", contract.Schemas.Names)
	}
	if taskRequest.Type != "object" {
		t.Fatalf("TaskRequest type=%q", taskRequest.Type)
	}
	// The required set is the document's own list, sorted.
	if len(taskRequest.Required) == 0 {
		t.Fatalf("TaskRequest declares no required property: %+v", taskRequest)
	}
	for i := 1; i < len(taskRequest.Required); i++ {
		if taskRequest.Required[i-1] > taskRequest.Required[i] {
			t.Fatalf("required is not sorted: %v", taskRequest.Required)
		}
	}

	fields := map[string]ExternalSchemaField{}
	for _, property := range taskRequest.Properties {
		fields[property.Name] = property
	}
	// A reference field names the component it points at.
	if got := fields["executor"].Ref; got != "ExecutorRequirement" {
		t.Fatalf("executor.ref=%q, want ExecutorRequirement", got)
	}
	// An array field names the component its items point at.
	if got := fields["inputs"].ItemsRef; got != "ArtifactReference" {
		t.Fatalf("inputs.itemsRef=%q, want ArtifactReference", got)
	}
	// A format hint is carried verbatim.
	if got := fields["deadline"].Format; got != "date-time" {
		t.Fatalf("deadline.format=%q, want date-time", got)
	}
	// A closed value set is carried, so a reader can see the allowed answers.
	if got := fields["priority"].Enum; len(got) != 3 || got[0] != "background" {
		t.Fatalf("priority.enum=%v", got)
	}
	// A pinned value is carried as written.
	if got := fields["schema"].Const; got != "eki.task-request/v1" {
		t.Fatalf("schema.const=%q", got)
	}
	// The field list is sorted, so the answer is deterministic.
	for i := 1; i < len(taskRequest.Properties); i++ {
		if taskRequest.Properties[i-1].Name > taskRequest.Properties[i].Name {
			t.Fatalf("properties are not sorted: %+v", taskRequest.Properties)
		}
	}
}

// TestExternalContractNamesSchemasItReferencesButDoesNotDeclare is the gap a
// retained fixture creates. The EKI snapshot keeps only selected schemas, so
// three referenced components are not declared; a reader that listed only the
// field names would think the document described targets it never described.
func TestExternalContractNamesSchemasItReferencesButDoesNotDeclare(t *testing.T) {
	contract := readEKISnapshot(t)
	declared := map[string]bool{}
	for _, name := range contract.Schemas.Names {
		declared[name] = true
	}

	var dangling []string
	for _, unresolved := range contract.Unresolved {
		if unresolved.Reason != "referenced-schema-not-declared" {
			continue
		}
		target := unresolved.Subject
		const prefix = "schema "
		if len(target) <= len(prefix) || target[:len(prefix)] != prefix {
			t.Fatalf("the dangling reference does not name its target: %q", target)
		}
		target = target[len(prefix):]
		if declared[target] {
			t.Fatalf("%s is reported dangling but the document declares it", target)
		}
		dangling = append(dangling, target)
	}
	if len(dangling) == 0 {
		t.Fatal("the fixture references undeclared schemas, but none was reported")
	}
	for i := 1; i < len(dangling); i++ {
		if dangling[i-1] > dangling[i] {
			t.Fatalf("dangling references are not sorted: %v", dangling)
		}
	}
}

// TestExternalContractReportsCompositionItDoesNotFlatten pins that a schema
// using allOf/oneOf is named rather than flattened: the listed fields would
// otherwise look like the whole schema.
func TestExternalContractReportsCompositionItDoesNotFlatten(t *testing.T) {
	document := `{
      "openapi": "3.1.0",
      "paths": {},
      "components": {
        "schemas": {
          "Composed": {
            "allOf": [{"$ref": "#/components/schemas/Base"}],
            "properties": {"extra": {"type": "string"}}
          },
          "Base": {"type": "object", "properties": {"id": {"type": "string"}}}
        }
      }
    }`
	contract, err := ReadExternalContract([]byte(document))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	found := false
	for _, unresolved := range contract.Unresolved {
		if unresolved.Reason == "composition-not-mapped" {
			found = true
			if unresolved.Subject != "schema Composed" {
				t.Fatalf("the composition gap names %q", unresolved.Subject)
			}
		}
	}
	if !found {
		t.Fatalf("allOf was silently flattened: %+v", contract.Unresolved)
	}
}

// TestExternalContractReportsANonObjectComponent pins that a component which is
// not an object says so instead of returning an empty property list that reads
// like "this schema has no fields".
func TestExternalContractReportsANonObjectComponent(t *testing.T) {
	document := `{
      "openapi": "3.1.0",
      "paths": {},
      "components": {"schemas": {"Token": {"type": "string"}}}
    }`
	contract, err := ReadExternalContract([]byte(document))
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if len(contract.Schemas.Fields) != 1 || contract.Schemas.Fields[0].Type != "string" {
		t.Fatalf("the component was not shaped as a string: %+v", contract.Schemas.Fields)
	}
	found := false
	for _, unresolved := range contract.Unresolved {
		if unresolved.Reason == "not-an-object" {
			found = true
		}
	}
	if !found {
		t.Fatalf("a non-object component reports no gap: %+v", contract.Unresolved)
	}
}
