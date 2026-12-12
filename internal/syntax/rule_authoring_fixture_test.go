package syntax_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type ruleExpectedFixture struct {
	Status     string `json:"status"`
	CaseGroups []struct {
		Group string             `json:"group"`
		Cases []ruleExpectedCase `json:"cases"`
	} `json:"caseGroups"`
}

type ruleExpectedCase struct {
	ID       string          `json:"id"`
	Source   string          `json:"source"`
	Status   json.RawMessage `json:"status,omitempty"`
	Expected map[string]any  `json:"expected"`
}

// This test ties the implemented rule surfaces to the independent expected
// fixture. Its meaning values are not regenerated from the parser output.
func TestRuleAuthoringExpectedFixtureCoversImplementedSurfaces(t *testing.T) {
	if err := compareRuleExpectedFixture(t, readRuleExpectedFixture(t)); err != nil {
		t.Fatal(err)
	}
}

func readRuleExpectedFixture(t *testing.T) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repositoryRoot(t), "plan", "fixtures", "dsl-syntax-candidates", "rule_authoring_expected_20261111.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return raw
}

func compareRuleExpectedFixture(t *testing.T, raw []byte) error {
	t.Helper()
	var fixture ruleExpectedFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		return fmt.Errorf("fixture must be JSON: %w", err)
	}
	if fixture.Status != "INDEPENDENT_EXPECTED_NOT_OWNER_ACCEPTED" {
		return fmt.Errorf("fixture status=%q", fixture.Status)
	}

	var cases []ruleExpectedCase
	groups := 0
	for _, group := range fixture.CaseGroups {
		if group.Group == "same-meaning surfaces" {
			groups++
			cases = group.Cases
		}
	}
	if groups != 1 {
		return fmt.Errorf("expected exactly one same-meaning surfaces group, got %d", groups)
	}

	// These are the execution obligations of this test, not a second
	// meaning oracle. Extending the implemented set requires an explicit
	// fixture/test change rather than letting the fixture silently skip it.
	required := []string{"SF-01", "SF-02", "SF-03", "SF-04", "SF-05", "SF-06"}
	implemented := map[string]bool{"SF-01": true, "SF-02": true, "SF-03": true, "SF-04": true, "SF-05": false, "SF-06": false}
	seen := make(map[string]bool)
	for _, tc := range cases {
		run, known := implemented[tc.ID]
		if !known {
			return fmt.Errorf("unknown surface case ID %q", tc.ID)
		}
		if seen[tc.ID] {
			return fmt.Errorf("duplicate surface case ID %s", tc.ID)
		}
		seen[tc.ID] = true
		if run && len(tc.Status) != 0 {
			return fmt.Errorf("%s: implemented case must not declare status", tc.ID)
		}
		if !run {
			var status string
			if err := json.Unmarshal(tc.Status, &status); err != nil || status != "NOT IMPLEMENTED" {
				return fmt.Errorf("%s: unimplemented case must declare NOT IMPLEMENTED", tc.ID)
			}
		}
		if strings.TrimSpace(tc.Source) == "" {
			return fmt.Errorf("%s has no source", tc.ID)
		}
		want := make(map[string]string)
		for _, field := range []string{"id", "kind", "attribute", "relation"} {
			value, present := tc.Expected[field]
			if !present {
				return fmt.Errorf("%s: missing expected field %s", tc.ID, field)
			}
			if tc.ID == "SF-06" && field == "id" {
				if value != nil {
					return fmt.Errorf("%s: unresolved rule ID must remain null", tc.ID)
				}
				continue
			}
			s, ok := value.(string)
			if !ok {
				return fmt.Errorf("%s: expected field %s must be a string", tc.ID, field)
			}
			want[field] = s
		}
		if !run {
			t.Logf("%s: NOT IMPLEMENTED (not compared)", tc.ID)
			continue
		}
		got, err := ruleSurfaceValues(t, tc.Source)
		if err != nil {
			return fmt.Errorf("%s: %w", tc.ID, err)
		}
		if len(got) != 1 {
			return fmt.Errorf("%s produced %d validations", tc.ID, len(got))
		}
		value := got[0]
		if string(value.ID) != want["id"] || string(value.Kind) != want["kind"] ||
			string(value.Attribute) != want["attribute"] || string(value.Relation) != want["relation"] {
			return fmt.Errorf("%s value=%#v want id=%s kind=%s attribute=%s relation=%s",
				tc.ID, value, want["id"], want["kind"], want["attribute"], want["relation"])
		}
		t.Logf("%s: compared", tc.ID)
	}
	for _, id := range required {
		if !seen[id] {
			return fmt.Errorf("missing surface case ID %s", id)
		}
	}
	return nil
}

func TestRuleAuthoringExpectedFixtureRejectsCoverageAndFieldMutations(t *testing.T) {
	raw := readRuleExpectedFixture(t)
	if err := compareRuleExpectedFixture(t, raw); err != nil {
		t.Fatalf("unmodified fixture: %v", err)
	}
	tests := []struct {
		name   string
		mutate func([]ruleExpectedCase) []ruleExpectedCase
		want   string
	}{
		{"duplicate replaces SF-04", func(c []ruleExpectedCase) []ruleExpectedCase { c[3] = c[0]; return c }, "duplicate surface case ID SF-01"},
		{"missing SF-04", func(c []ruleExpectedCase) []ruleExpectedCase { return append(c[:3], c[4:]...) }, "missing surface case ID SF-04"},
		{"unknown ID", func(c []ruleExpectedCase) []ruleExpectedCase { c[3].ID = "SF-99"; return c }, "unknown surface case ID"},
		{"missing relation", func(c []ruleExpectedCase) []ruleExpectedCase { delete(c[0].Expected, "relation"); return c }, "SF-01: missing expected field relation"},
		{"null relation", func(c []ruleExpectedCase) []ruleExpectedCase { c[0].Expected["relation"] = nil; return c }, "SF-01: expected field relation must be a string"},
		{"numeric relation", func(c []ruleExpectedCase) []ruleExpectedCase { c[0].Expected["relation"] = 1; return c }, "SF-01: expected field relation must be a string"},
		{"explicit empty relation", func(c []ruleExpectedCase) []ruleExpectedCase { c[0].Expected["relation"] = ""; return c }, ""},
		{"demote SF-02", func(c []ruleExpectedCase) []ruleExpectedCase { c[1].Status = json.RawMessage(`"NOT IMPLEMENTED"`); return c }, "SF-02: implemented case must not declare status"},
		{"null status", func(c []ruleExpectedCase) []ruleExpectedCase { c[1].Status = json.RawMessage("null"); return c }, "SF-02: implemented case must not declare status"},
		{"promote SF-05", func(c []ruleExpectedCase) []ruleExpectedCase { c[4].Status = nil; return c }, "SF-05: unimplemented case must declare NOT IMPLEMENTED"},
		{"invent SF-06 identity", func(c []ruleExpectedCase) []ruleExpectedCase { c[5].Expected["id"] = "sales.order_line.quantity_positive"; return c }, "SF-06: unresolved rule ID must remain null"},
		{"wrong expected Rule ID", func(c []ruleExpectedCase) []ruleExpectedCase { c[2].Expected["id"] = "sales.order_line.line_number_unique"; return c }, "SF-03 value="},
		{"reverse order", func(c []ruleExpectedCase) []ruleExpectedCase {
			for i, j := 0, len(c)-1; i < j; i, j = i+1, j-1 {
				c[i], c[j] = c[j], c[i]
			}
			return c
		}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			var fixture ruleExpectedFixture
			if err := json.Unmarshal(raw, &fixture); err != nil {
				t.Fatal(err)
			}
			for i := range fixture.CaseGroups {
				if fixture.CaseGroups[i].Group == "same-meaning surfaces" {
					cases := fixture.CaseGroups[i].Cases
					// Mutations identify cases by ID, independent of JSON order.
					ordered := make([]ruleExpectedCase, 0, 6)
					for _, id := range []string{"SF-01", "SF-02", "SF-03", "SF-04", "SF-05", "SF-06"} {
						for _, c := range cases {
							if c.ID == id {
								ordered = append(ordered, c)
							}
						}
					}
					fixture.CaseGroups[i].Cases = tc.mutate(ordered)
				}
			}
			mutated, err := json.Marshal(fixture)
			if err != nil {
				t.Fatal(err)
			}
			err = compareRuleExpectedFixture(t, mutated)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("positive control: %v", err)
				}
			} else if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want error containing %q", err, tc.want)
			}
		})
	}
}

func repositoryRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
