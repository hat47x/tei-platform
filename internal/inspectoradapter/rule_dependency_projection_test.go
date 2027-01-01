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

// Returning the same canonical projection does not qualify a different
// implementation to read current Source. Exercise the consumer boundary
// through the actual Host inventory, not a synthesized InspectionError.
func projectionUnqualifiedRead(root string, id core.CanonicalID, options operations.InspectOptions) (operations.RuleDependencyInspection, error) {
	return operations.ReadWorkspaceRuleDependencies(root, id, options)
}

func TestRuleDependencyProjectionDoesNotInferCurrentSourceQualification(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	id := core.CanonicalID("sales.order.lines.line_number_unique")
	canonical, err := newLocalInspectorHostFromObservedDigest(inspectorArtifact)
	if err != nil {
		t.Fatal(err)
	}
	current, err := canonical.BindRuleDependencies(root)
	if err != nil {
		t.Fatal(err)
	}
	baseline, failure := ReadRuleDependencyProjection(current, id, "")
	if baseline == nil || failure != nil {
		t.Fatalf("canonical read: %+v %+v", baseline, failure)
	}
	inventory := ReferenceInventory()
	inventory[0].RuleDependencyEntry = "tei/internal/inspectoradapter.projectionUnqualifiedRead"
	inventory[0].ReadRuleDependencies = projectionUnqualifiedRead
	host, err := newLocalInspectorHost(inspectorArtifact, LocalInspectorProviderID, inventory)
	if err != nil {
		t.Fatal(err)
	}
	var seen []Invocation
	host.Observe(func(event Invocation) { seen = append(seen, event) })
	reader, err := host.BindRuleDependencies(root)
	if err != nil {
		t.Fatal(err)
	}
	ordinary, failure := ReadRuleDependencyProjection(reader, id, "")
	if failure != nil || !reflect.DeepEqual(ordinary, baseline) {
		t.Fatalf("unqualified provider may still return identical declared reads: %+v %+v", ordinary, failure)
	}
	// The fingerprint is real and current. Equality cannot substitute for
	// the Host's qualification of the implementation that produced it.
	value, failure := ReadRuleDependencyProjection(reader, id, baseline.SnapshotFingerprint)
	if value != nil || failure == nil || failure.Code != "SNAPSHOT_UNSUPPORTED" ||
		failure.Message != "rule dependency inspection reported SNAPSHOT_UNSUPPORTED" {
		t.Fatalf("unqualified snapshot read was admitted: %+v %+v", value, failure)
	}
	if len(seen) != 2 || !seen[0].Invoked || !seen[0].Accepted ||
		seen[0].ObservedEntry != "tei/internal/inspectoradapter.projectionUnqualifiedRead" ||
		seen[1].Invoked || seen[1].Accepted || seen[1].Err == nil {
		t.Fatalf("qualification rejection was not observed before invocation: %+v", seen)
	}
	again, failure := ReadRuleDependencyProjection(current, id, baseline.SnapshotFingerprint)
	if failure != nil || !reflect.DeepEqual(again, baseline) {
		t.Fatalf("qualified implementation did not retain the current projection: %+v %+v", again, failure)
	}
}

func TestReadRuleDependencyProjectionRejectsInconsistentSnapshot(t *testing.T) {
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
	baseline, err := reader.Read(id, "")
	if err != nil {
		t.Fatal(err)
	}
	expected := baseline.Inspection.SnapshotFingerprint
	if expected == "" {
		t.Fatal("missing baseline snapshot")
	}
	for _, tc := range []struct {
		name  string
		value string
	}{
		{"empty", ""},
		{"malformed", "PRIVATE_SENTINEL"},
		{"different canonical", operations.InspectionSnapshotFingerprint("different-world", "different-index")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.value == expected {
				t.Fatal("mutation did not change the snapshot")
			}
			for _, requested := range []string{"", expected} {
				calls := 0
				forged := projectionTestReader(func(got core.CanonicalID, snapshot string) (operations.RuleDependencyInspection, error) {
					calls++
					if got != id || snapshot != requested {
						t.Fatal("consumer changed the request")
					}
					value := baseline
					value.Inspection.SnapshotFingerprint = tc.value
					return value, nil
				})
				value, failure := ReadRuleDependencyProjection(forged, id, requested)
				if calls != 1 || value != nil || failure == nil ||
					failure.Code != "INSPECTION_PROVIDER_INVALID" ||
					failure.Message != "rule dependency service returned an inconsistent projection" {
					t.Fatalf("inconsistent snapshot admitted: calls=%d value=%+v failure=%+v", calls, value, failure)
				}
			}
		})
	}
}
