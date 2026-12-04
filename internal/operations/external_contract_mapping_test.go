package operations

import "testing"

// TestExternalContractProposesCandidatesFromDeclaredTypeInfo pins the proposal
// rule: a candidate correspondence comes only from the document's own type
// information (JSON type, format hint, value set), and it is a proposal — no
// field becomes part of TEI's model here.
func TestExternalContractProposesCandidatesFromDeclaredTypeInfo(t *testing.T) {
	contract := readEKISnapshot(t)
	statuses := map[string]int{}
	var fields []ExternalSchemaField
	for _, schema := range contract.Schemas.Fields {
		for _, property := range schema.Properties {
			fields = append(fields, property)
			if property.TypeMapping == nil {
				t.Fatalf("%s.%s has no type mapping", schema.Schema, property.Name)
			}
			statuses[property.TypeMapping.Status]++
			if property.TypeMapping.Reason == "" {
				t.Fatalf("%s.%s states no reason for its mapping", schema.Schema, property.Name)
			}
		}
	}
	if len(fields) == 0 {
		t.Fatal("no field was shaped, so this test proves nothing")
	}
	for _, status := range []string{"candidate", "ambiguous", "unmapped"} {
		if statuses[status] == 0 {
			t.Fatalf("the reference document produced no %q field; the three outcomes must all be exercised (%v)", status, statuses)
		}
	}

	// A boolean field's JSON type decides: one candidate, and it is
	// std.boolean.
	for _, field := range fields {
		if field.Type != "boolean" {
			continue
		}
		mapping := field.TypeMapping
		if mapping.Status != "candidate" {
			t.Fatalf("boolean field %s is %q, want candidate", field.Name, mapping.Status)
		}
		if mapping.Candidate != "std.boolean" {
			t.Fatalf("boolean field %s maps to %q", field.Name, mapping.Candidate)
		}
	}
	// A date-time format decides too.
	for _, field := range fields {
		if field.Format != "date-time" {
			continue
		}
		if field.TypeMapping.Status != "candidate" || field.TypeMapping.Candidate != "std.datetime" {
			t.Fatalf("date-time field %s is %+v", field.Name, field.TypeMapping)
		}
	}
	// A bare string does not decide: an identifier, a code and text look the
	// same on the wire, so all three are named and none is chosen.
	for _, field := range fields {
		if field.Type != "string" || field.Format != "" || len(field.Enum) > 0 || field.Const != "" {
			continue
		}
		mapping := field.TypeMapping
		if mapping.Status != "ambiguous" {
			t.Fatalf("bare string field %s is %q, want ambiguous", field.Name, mapping.Status)
		}
		if len(mapping.Candidates) < 2 {
			t.Fatalf("bare string field %s lists %v; one candidate would be a guess", field.Name, mapping.Candidates)
		}
		if mapping.Candidate != "" {
			t.Fatalf("bare string field %s chose %q; an ambiguous field must not pick one", field.Name, mapping.Candidate)
		}
	}
}

// TestExternalContractDoesNotMapAStructureToAScalarPrimitive pins that arrays
// and objects are reported as unmapped: TEI's standard primitives describe
// scalars, so a structure needs a Data or Relation decision, not a type guess.
func TestExternalContractDoesNotMapAStructureToAScalarPrimitive(t *testing.T) {
	contract := readEKISnapshot(t)
	for _, schema := range contract.Schemas.Fields {
		for _, property := range schema.Properties {
			if property.Type != "array" && property.Type != "object" {
				continue
			}
			mapping := property.TypeMapping
			if mapping.Status != "unmapped" {
				t.Fatalf("%s.%s is a %s but the mapping is %+v; a structure has no scalar primitive",
					schema.Schema, property.Name, property.Type, mapping)
			}
			if mapping.Candidate != "" || len(mapping.Candidates) != 0 {
				t.Fatalf("%s.%s names a primitive for a %s: %+v",
					schema.Schema, property.Name, property.Type, mapping)
			}
		}
	}
}

// TestExternalContractMappingCountsAreReported pins the shape of the answer a
// person answering U15 actually needs: how many fields the document decides, how
// many it leaves to a human, and how many it does not describe at all.
func TestExternalContractMappingCountsAreReported(t *testing.T) {
	contract := readEKISnapshot(t)
	statuses := map[string]int{}
	for _, schema := range contract.Schemas.Fields {
		for _, property := range schema.Properties {
			statuses[property.TypeMapping.Status]++
		}
	}
	if statuses["candidate"] == 0 {
		t.Fatalf("no field has a decided mapping: %v", statuses)
	}
	// The two "needs a decision" outcomes must be distinguishable in the
	// counts, because they need different work: an ambiguous field needs a
	// person to choose, an unmapped one needs the document to say more.
	if statuses["ambiguous"] == 0 || statuses["unmapped"] == 0 {
		t.Fatalf("the reference document does not distinguish the two decision outcomes: %v", statuses)
	}
}
