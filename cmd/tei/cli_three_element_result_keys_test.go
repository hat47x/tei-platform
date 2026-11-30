package main

import (
	"bytes"
	"encoding/json"
	"reflect"
	"sort"
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// The self-description names the fields of each response type, and twice the
// author read the Go type instead of running the command: crud-cell's wrapper
// (PR #6291) and crud-snapshot's wrapper (PR #6352) were both missed, and one
// test even asserted that crud-snapshot carries no schemaVersion, which the command
// does carry. These expectations run each subcommand and compare the ACTUAL top
// level keys of its result with the fields the fixture declares, so a wrapper field
// cannot be described from the type alone again.

// runThreeElementJSON runs one subcommand against the self model and returns the
// decoded top-level object of its result.
func runThreeElementJSON(t *testing.T, args ...string) map[string]any {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand(append(args, "-model", selfModelPath), &out)
	if err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	if exit != 0 {
		t.Fatalf("%v exited %d", args, exit)
	}

	var envelope map[string]any
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("%v produced invalid JSON: %v", args, err)
	}
	result, ok := envelope["result"].(map[string]any)
	if !ok {
		t.Fatalf("%v produced no result object", args)
	}
	return result
}

// resultKeys returns the keys of a decoded object.
func resultKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// fixtureAttributes returns the attribute ids of one fixture Data element.
func fixtureAttributes(t *testing.T, dataID string) []string {
	t.Helper()
	model := loadSelfModel(t)
	for _, data := range model.DataElements {
		if data.ID != dataID {
			continue
		}
		ids := make([]string, 0, len(data.Attributes))
		for _, attr := range data.Attributes {
			ids = append(ids, attr.ID)
		}
		sort.Strings(ids)
		return ids
	}
	t.Fatalf("the fixture has no data element %q", dataID)
	return nil
}

// assertKeysMatch checks the two directions the JSON encoding actually has:
//   - every key the command emits must be declared by the fixture (so a wrapper
//     field cannot be missed by reading the type alone), and
//   - every field WITHOUT omitempty must be emitted (so a declared field is not
//     fiction).
//
// A field with omitempty may legitimately be absent from this fixture's response,
// so an exact set comparison would be wrong for those; required reports which of
// the declared fields the type always emits.
func assertKeysMatch(t *testing.T, what string, declared, required, emitted []string) {
	t.Helper()
	declaredSet := map[string]bool{}
	for _, key := range declared {
		declaredSet[key] = true
	}
	emittedSet := map[string]bool{}
	for _, key := range emitted {
		emittedSet[key] = true
	}
	for _, key := range required {
		if !emittedSet[key] {
			t.Errorf("%s: the type has no omitempty on %q, but the command does not emit it", what, key)
		}
	}
	for _, key := range emitted {
		if !declaredSet[key] {
			t.Errorf("%s: the command emits %q, which the fixture does not declare (a wrapper field read from the type alone was missed)", what, key)
		}
	}
}

// requiredJSONFields returns the JSON names of a struct's fields that do NOT carry
// omitempty, so they appear in every encoded value.
func requiredJSONFields(t *testing.T, value any) []string {
	t.Helper()
	typ := reflect.TypeOf(value)
	if typ.Kind() != reflect.Struct {
		t.Fatalf("%s is not a struct", typ.Name())
	}
	var names []string
	for i := 0; i < typ.NumField(); i++ {
		field := typ.Field(i)
		if !field.IsExported() {
			continue
		}
		tag := field.Tag.Get("json")
		if tag == "" || tag == "-" || strings.Contains(tag, ",omitempty") {
			continue
		}
		name := strings.Split(tag, ",")[0]
		if name == "" {
			name = field.Name
		}
		names = append(names, name)
	}
	// An embedded struct contributes its own fields; the caller handles the
	// wrapper types by listing the required fields explicitly, so this only needs
	// the direct fields.
	sort.Strings(names)
	return names
}

// crud-snapshot's result is the projection plus the CLI wrapper. The wrapper
// includes schemaVersion, structuralOk and crudConflictStatus: an earlier test
// asserted the opposite from the Go type.
func TestCRUDSnapshotResultKeysMatchTheFixture(t *testing.T) {
	result := runThreeElementJSON(t, "crud-snapshot")
	assertKeysMatch(t,
		"crud-snapshot",
		fixtureAttributes(t, "crudSnapshotProjection"),
		[]string{"modelFingerprint", "rows", "structuralOk", "crudConflictStatus", "schemaVersion"},
		resultKeys(result),
	)
}

// validate's result is the ValidationReport. The fixture describes it field by
// field, so the reported object and the declared fields must be the same set.
func TestValidateResultKeysMatchTheFixture(t *testing.T) {
	result := runThreeElementJSON(t, "validate")
	assertKeysMatch(t,
		"validate",
		fixtureAttributes(t, "validationReport"),
		requiredJSONFields(t, threeelement.ValidationReport{}),
		resultKeys(result),
	)
}

// crud's result carries the row array; the fixture models the row, so the
// projection type's own fields are the contract, not the envelope.
func TestCRUDResultKeysMatchTheFixture(t *testing.T) {
	// crud's result is {schemaVersion, rows}; the fixture describes CRUDTable
	// (one row), not the envelope, so compare the row shape instead.
	result := runThreeElementJSON(t, "crud")
	rows, ok := result["rows"].([]any)
	if !ok || len(rows) == 0 {
		t.Fatalf("crud produced no rows")
	}
	first, ok := rows[0].(map[string]any)
	if !ok {
		t.Fatalf("a crud row is not an object")
	}
	assertKeysMatch(t,
		"crud row",
		fixtureAttributes(t, "crudTableRow"),
		requiredJSONFields(t, threeelement.CRUDTable{}),
		resultKeys(first),
	)
}

// cross-reference's result carries four arrays; the fixture models each element.
func TestCrossReferenceResultKeysMatchTheFixture(t *testing.T) {
	result := runThreeElementJSON(t, "cross-reference")
	for container, dataID := range map[string]string{
		"businessFunction": "businessFunctionCrossReference",
		"functionData":     "functionDataCrossReference",
		"businessData":     "businessDataCrossReference",
		"dataData":         "dataDataCrossReference",
	} {
		items, ok := result[container].([]any)
		if !ok || len(items) == 0 {
			t.Errorf("cross-reference produced no %s entries", container)
			continue
		}
		first, ok := items[0].(map[string]any)
		if !ok {
			t.Errorf("%s entry is not an object", container)
			continue
		}
		assertKeysMatch(t,
			"cross-reference "+container,
			fixtureAttributes(t, dataID),
			nil, // every field of these projections is optional in this response
			resultKeys(first),
		)
	}
}
