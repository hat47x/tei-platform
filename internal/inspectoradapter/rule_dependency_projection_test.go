package inspectoradapter

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
)

type projectionTestReader func(core.CanonicalID, string) (operations.RuleDependencyInspection, error)

func (f projectionTestReader) Read(id core.CanonicalID, expected string) (operations.RuleDependencyInspection, error) {
	return f(id, expected)
}

func TestReadRuleDependencyProjectionSelected(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	id := core.CanonicalID("sales.order.lines.line_number_unique")
	host, err := NewLocalInspectorHost()
	if err != nil {
		t.Fatal(err)
	}
	reader, err := host.BindRuleDependencies(root)
	if err != nil {
		t.Fatal(err)
	}
	value, failure := ReadRuleDependencyProjection(reader, id, "")
	if failure != nil || value == nil {
		t.Fatalf("selected read: %+v", failure)
	}
	if value.Reads.Rule != id || value.Reads.Attribute != "sales.order_line.line_number" ||
		value.Reads.Relation != "sales.order.lines" || value.Effect != "read-only" ||
		value.SourcePath != "semantic/sales/validation.tei" || value.SourceLine < 1 ||
		value.ModelRevision == "" || value.SnapshotFingerprint == "" ||
		value.DependencyScope != "declared-direct-only" || value.TransitiveStatus != "unknown" ||
		!reflect.DeepEqual(value.AuthorityLimits, operations.InspectionAuthorityLimits()) {
		t.Fatalf("unexpected projection: %+v", value)
	}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	want := []string{"effect", "reads", "sourcePath", "sourceLine", "modelRevision",
		"snapshotFingerprint", "dependencyScope", "transitiveStatus", "authorityLimits"}
	if len(fields) != len(want) {
		t.Fatalf("unexpected public fields: %s", raw)
	}
	for _, field := range want {
		if _, ok := fields[field]; !ok {
			t.Fatalf("missing public field %s", field)
		}
	}
	again, failure := ReadRuleDependencyProjection(reader, id, value.SnapshotFingerprint)
	if failure != nil || !reflect.DeepEqual(again, value) {
		t.Fatalf("matching snapshot: %+v %+v", again, failure)
	}
}

func TestReadRuleDependencyProjectionFailureBoundary(t *testing.T) {
	id := core.CanonicalID("sales.order.lines.line_number_unique")
	var typedNil *operations.InspectionError
	for _, tc := range []struct {
		name string
		err  error
		code string
		msg  string
	}{
		{"missing", &operations.InspectionError{Code: operations.InspectionNotFound, Message: "PRIVATE"}, operations.InspectionNotFound, "rule dependency inspection reported SUBJECT_NOT_FOUND"},
		{"wrapped ambiguous", fmt.Errorf("PRIVATE: %w", &operations.InspectionError{Code: operations.InspectionAmbiguous, Message: "PRIVATE"}), operations.InspectionAmbiguous, "rule dependency inspection reported SUBJECT_AMBIGUOUS"},
		{"invalid subject", &operations.InspectionError{Code: operations.InspectionInvalidSubject, Message: "PRIVATE"}, operations.InspectionInvalidSubject, "rule dependency inspection reported INVALID_SUBJECT"},
		{"stale", &operations.InspectionError{Code: operations.InspectionStaleSnapshot, Message: "PRIVATE"}, operations.InspectionStaleSnapshot, "rule dependency inspection reported STALE_SNAPSHOT"},
		{"unsupported", &operations.InspectionError{Code: operations.InspectionSnapshotUnsupported, Message: "PRIVATE"}, operations.InspectionSnapshotUnsupported, "rule dependency inspection reported SNAPSHOT_UNSUPPORTED"},
		{"forged", &operations.InspectionError{Code: "PRIVATE", Message: "PRIVATE"}, "INSPECTION_FAILED", "rule dependency inspection failed"},
		{"unknown", errors.New("PRIVATE"), "INSPECTION_FAILED", "rule dependency inspection failed"},
		{"typed nil", typedNil, "INSPECTION_FAILED", "rule dependency inspection failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			reader := projectionTestReader(func(got core.CanonicalID, expected string) (operations.RuleDependencyInspection, error) {
				calls++
				if got != id || expected != "sha256:expected" {
					t.Fatal("consumer changed the request")
				}
				return operations.RuleDependencyInspection{}, tc.err
			})
			value, failure := ReadRuleDependencyProjection(reader, id, "sha256:expected")
			if calls != 1 || value != nil || failure == nil || failure.Code != tc.code || failure.Message != tc.msg ||
				strings.Contains(failure.Message, "PRIVATE") {
				t.Fatalf("unclassified or repeated read: %d %+v %+v", calls, value, failure)
			}
		})
	}
	value, failure := ReadRuleDependencyProjection(nil, id, "")
	if value != nil || failure == nil || failure.Code != "INSPECTION_PROVIDER_UNAVAILABLE" {
		t.Fatalf("unavailable reader: %+v %+v", value, failure)
	}
}
