package xeadsource

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

const unrecognizedSource = `<System FormatVersion="1.2">
  <Table ID="T1"/><Table ID="T2"/>
  <Function ID="F1">
    <IOPanel ID="P1"/>
    <IOTable ID="IO1" TableID="T1" OpC="+" OpU="+" Name="a+b"/>
    <IOTable ID="IO2" TableID="T2" OpR="+"/>
  </Function>
  <Task ID="K1"><TaskAction ID="A1"><TaskFunctionIO FunctionID="F1" IOID="P1"/></TaskAction></Task>
</System>`

// A misspelled element or attribute name must not remove a relation without a
// trace (#9386). The expected values were written by hand from the Source.
func TestCrossViewKeepsUnrecognizedNamesUnresolved(t *testing.T) {
	const element, marker = "source-element-unrecognized", "iotable-operation-marker-unsupported"
	cases := []struct {
		name, old, new string
		operations     map[string]int // on the derived action-to-Table paths
		unresolved     map[string]int
	}{
		{name: "correct names", operations: map[string]int{"CU": 1, "R": 1}},
		{name: "table use element", old: `<IOTable ID="IO2"`, new: `<IOTabel ID="IO2"`,
			operations: map[string]int{"CU": 1}, unresolved: map[string]int{element: 1}},
		{name: "function use element", old: `<TaskFunctionIO`, new: `<TaskFunctionIo`,
			unresolved: map[string]int{element: 1}},
		{name: "action element", old: `<TaskAction ID="A1"><TaskFunctionIO FunctionID="F1" IOID="P1"/></TaskAction>`, new: `<TaskActoin ID="A1"/>`,
			unresolved: map[string]int{element: 1}},
		{name: "same local name in another namespace", old: `<IOTable ID="IO2"`, new: `<x:IOTable xmlns:x="urn:x" ID="IO2"`,
			operations: map[string]int{"CU": 1}, unresolved: map[string]int{element: 1}},
		{name: "operation attribute", old: `OpU="+"`, new: `Opu="+"`,
			operations: map[string]int{"R": 1}, unresolved: map[string]int{marker: 1}},
		{name: "only operation attribute", old: `OpR="+"`, new: `Op="+"`,
			operations: map[string]int{"CU": 1}, unresolved: map[string]int{marker: 1}},
		{name: "unread attribute without a mark", old: `OpR="+"`, new: `OpR="+" Note="x"`,
			operations: map[string]int{"CU": 1, "R": 1}},
		{name: "unknown element elsewhere", old: `<Table ID="T1"/>`, new: `<Table ID="T1"><Other/></Table><Other/>`,
			operations: map[string]int{"CU": 1, "R": 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			source := unrecognizedSource
			if tc.old != "" {
				if strings.Count(source, tc.old) != 1 {
					t.Fatalf("the change must match once: %q", tc.old)
				}
				source = strings.Replace(source, tc.old, tc.new, 1)
			}

			contract := validCrossViewTranscriptionContract()
			projection, err := BuildCrossViewProjection(FormatXead, []byte(source), contract)
			if err != nil {
				t.Fatal(err)
			}
			got, err := CrossViewSourceReconciledAccounting(FormatXead, []byte(source), contract, projection)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got.PotentialOperationCombinationCounts, tc.operations) {
				t.Errorf("operations = %v, want %v", got.PotentialOperationCombinationCounts, tc.operations)
			}
			if !reflect.DeepEqual(got.UnresolvedCounts, tc.unresolved) {
				t.Errorf("unresolved = %v, want %v", got.UnresolvedCounts, tc.unresolved)
			}
			// The names come from the Source, so they are not published.
			published, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"IOTabel", "TaskFunctionIo\"", "TaskActoin", "Opu"} {
				if strings.Contains(string(published), name) {
					t.Errorf("the accounting publishes the Source name %q", name)
				}
			}
		})
	}
}
