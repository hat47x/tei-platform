package mdpverify

import (
	"fmt"
	"reflect"
	"sort"
	"testing"
)

// Reference acceptance oracle, not a product projection or edit resolver.
// The expectation is authored independently of either renderer.
type occurrenceAttributeObservation struct {
	ID, From, To string
	Weight       int
	Version      int64
}

func occurrenceAttributeDifferences(want, got []occurrenceAttributeObservation, wantSelected, gotSelected string) []string {
	expected := make(map[string]occurrenceAttributeObservation)
	observed := make(map[string]occurrenceAttributeObservation)
	var differences []string
	for _, row := range want {
		if _, ok := expected[row.ID]; ok || row.ID == "" {
			differences = append(differences, fmt.Sprintf("invalid expected ID %q", row.ID))
		}
		expected[row.ID] = row
	}
	for _, row := range got {
		if _, ok := observed[row.ID]; ok || row.ID == "" {
			differences = append(differences, fmt.Sprintf("invalid observed ID %q", row.ID))
		}
		observed[row.ID] = row
	}
	for id, row := range expected {
		other, ok := observed[id]
		if !ok {
			differences = append(differences, id+": missing")
			continue
		}
		if row.From != other.From {
			differences = append(differences, fmt.Sprintf("%s.from: expected=%s observed=%s", id, row.From, other.From))
		}
		if row.To != other.To {
			differences = append(differences, fmt.Sprintf("%s.to: expected=%s observed=%s", id, row.To, other.To))
		}
		if row.Weight != other.Weight {
			differences = append(differences, fmt.Sprintf("%s.weight: expected=%d observed=%d", id, row.Weight, other.Weight))
		}
		if row.Version != other.Version {
			differences = append(differences, fmt.Sprintf("%s.version: expected=%d observed=%d", id, row.Version, other.Version))
		}
	}
	for id := range observed {
		if _, ok := expected[id]; !ok {
			differences = append(differences, id+": unexpected")
		}
	}
	if wantSelected != gotSelected {
		differences = append(differences, fmt.Sprintf("selection: expected=%s observed=%s", wantSelected, gotSelected))
	}
	if _, ok := observed[gotSelected]; !ok || gotSelected == "" {
		differences = append(differences, "selection: not observed")
	}
	sort.Strings(differences)
	return differences
}

func TestOccurrenceAttributeAcceptanceOracle(t *testing.T) {
	want := []occurrenceAttributeObservation{{"E-1", "A", "B", 10, 1}, {"E-2", "A", "B", 20, 2}, {"E-3", "B", "A", 10, 1}}
	for _, tc := range []struct {
		name string
		got  []occurrenceAttributeObservation
		sel  string
		diff []string
	}{
		{"reordered", []occurrenceAttributeObservation{want[2], want[0], want[1]}, "E-2", nil},
		{"swapped-weights", []occurrenceAttributeObservation{{"E-1", "A", "B", 20, 1}, {"E-2", "A", "B", 10, 2}, want[2]}, "E-2", []string{"E-1.weight: expected=10 observed=20", "E-2.weight: expected=20 observed=10"}},
		{"collapsed", []occurrenceAttributeObservation{want[0], want[2]}, "E-2", []string{"E-2: missing", "selection: not observed"}},
		{"wrong-selection", want, "E-1", []string{"selection: expected=E-2 observed=E-1"}},
		{"reversed", []occurrenceAttributeObservation{want[0], want[1], {"E-3", "A", "B", 10, 1}}, "E-2", []string{"E-3.from: expected=B observed=A", "E-3.to: expected=A observed=B"}},
		{"duplicate", []occurrenceAttributeObservation{want[0], want[1], want[2], want[1]}, "E-2", []string{"invalid observed ID \"E-2\""}},
		{"wrong-version", []occurrenceAttributeObservation{want[0], {"E-2", "A", "B", 20, 1}, want[2]}, "E-2", []string{"E-2.version: expected=2 observed=1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := occurrenceAttributeDifferences(want, tc.got, "E-2", tc.sel); !reflect.DeepEqual(got, tc.diff) {
				t.Fatalf("differences=%v, want %v", got, tc.diff)
			}
		})
	}
}
