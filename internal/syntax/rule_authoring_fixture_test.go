package syntax_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// This test ties the implemented rule surfaces to the independent expected
// fixture. Its meaning values are not regenerated from the parser output.
func TestRuleAuthoringExpectedFixtureCoversImplementedSurfaces(t *testing.T) {
	if err := compareRuleExpectedFixture(t, readRuleExpectedFixture(t)); err != nil {
		t.Fatal(err)
	}
}

func compareRuleExpectedFixture(t *testing.T, raw []byte) error {
	t.Helper()
	fixture, err := decodeRuleExpectedFixture(raw)
	if err != nil {
		return err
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

	// Execution obligations, not a second meaning oracle. Changing the
	// implemented set requires an explicit fixture/test change.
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
		status, err := tc.implementationStatus()
		if err != nil {
			return err
		}
		if run && status != "" {
			return fmt.Errorf("%s: implemented case must not declare status", tc.ID)
		}
		if !run && status != "NOT IMPLEMENTED" {
			return fmt.Errorf("%s: unimplemented case must declare NOT IMPLEMENTED", tc.ID)
		}
		if strings.TrimSpace(tc.Source) == "" {
			return fmt.Errorf("%s has no source", tc.ID)
		}
		var expected map[string]json.RawMessage
		if err := json.Unmarshal(tc.Expected, &expected); err != nil {
			return fmt.Errorf("%s: invalid expected object: %w", tc.ID, err)
		}
		want := make(map[string]string)
		for _, field := range []string{"id", "kind", "attribute", "relation"} {
			value, present := expected[field]
			if !present {
				return fmt.Errorf("%s: missing expected field %s", tc.ID, field)
			}
			if tc.ID == "SF-06" && field == "id" {
				if !bytes.Equal(bytes.TrimSpace(value), []byte("null")) {
					return fmt.Errorf("%s: unresolved rule ID must remain null", tc.ID)
				}
				continue
			}
			var s *string
			if err := json.Unmarshal(value, &s); err != nil || s == nil {
				return fmt.Errorf("%s: expected field %s must be a string", tc.ID, field)
			}
			want[field] = *s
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

// Change only the requested field of the authored expected object. A nil
// replacement removes the field rather than writing JSON null.
func mutateRuleExpectedField(t *testing.T, c *ruleExpectedCase, field string, replacement json.RawMessage) {
	t.Helper()
	var expected map[string]json.RawMessage
	if err := json.Unmarshal(c.Expected, &expected); err != nil {
		t.Fatal(err)
	}
	if replacement == nil {
		delete(expected, field)
	} else {
		expected[field] = replacement
	}
	raw, err := json.Marshal(expected)
	if err != nil {
		t.Fatal(err)
	}
	c.Expected = raw
}

func TestRuleAuthoringExpectedFixtureRejectsCoverageAndFieldMutations(t *testing.T) {
	raw := readRuleExpectedFixture(t)
	if err := compareRuleExpectedFixture(t, raw); err != nil {
		t.Fatalf("unmodified fixture: %v", err)
	}
	tests := []struct {
		name   string
		mutate func(*testing.T, []ruleExpectedCase) []ruleExpectedCase
		want   string
	}{
		{"duplicate replaces SF-04", func(_ *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			c[3] = c[0]
			return c
		}, "duplicate surface case ID SF-01"},
		{"missing SF-04", func(_ *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			return append(c[:3], c[4:]...)
		}, "missing surface case ID SF-04"},
		{"unknown ID", func(_ *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			c[3].ID = "SF-99"
			return c
		}, "unknown surface case ID"},
		{"missing relation", func(t *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			mutateRuleExpectedField(t, &c[0], "relation", nil)
			return c
		}, "SF-01: missing expected field relation"},
		{"null relation", func(t *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			mutateRuleExpectedField(t, &c[0], "relation", json.RawMessage("null"))
			return c
		}, "SF-01: expected field relation must be a string"},
		{"numeric relation", func(t *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			mutateRuleExpectedField(t, &c[0], "relation", json.RawMessage("1"))
			return c
		}, "SF-01: expected field relation must be a string"},
		{"explicit empty relation", func(t *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			mutateRuleExpectedField(t, &c[0], "relation", json.RawMessage(`""`))
			return c
		}, ""},
		{"demote SF-02", func(_ *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			c[1].Status = json.RawMessage(`"NOT IMPLEMENTED"`)
			return c
		}, "SF-02: implemented case must not declare status"},
		{"null status", func(_ *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			c[1].Status = json.RawMessage("null")
			return c
		}, "SF-02 has unrecognized implementation status"},
		{"promote SF-05", func(_ *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			c[4].Status = nil
			return c
		}, "SF-05: unimplemented case must declare NOT IMPLEMENTED"},
		{"invent SF-06 identity", func(t *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			mutateRuleExpectedField(t, &c[5], "id", json.RawMessage(`"sales.order_line.quantity_positive"`))
			return c
		}, "SF-06: unresolved rule ID must remain null"},
		{"wrong expected Rule ID", func(t *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			mutateRuleExpectedField(t, &c[2], "id", json.RawMessage(`"sales.order_line.line_number_unique"`))
			return c
		}, "SF-03 value="},
		{"reverse order", func(_ *testing.T, c []ruleExpectedCase) []ruleExpectedCase {
			for i, j := 0, len(c)-1; i < j; i, j = i+1, j-1 {
				c[i], c[j] = c[j], c[i]
			}
			return c
		}, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture, err := decodeRuleExpectedFixture(raw)
			if err != nil {
				t.Fatal(err)
			}
			for i := range fixture.CaseGroups {
				group := &fixture.CaseGroups[i]
				if group.Group != "same-meaning surfaces" {
					continue
				}
				// The unmodified fixture was verified above. Select the
				// mutation inputs by ID independently of their file order.
				byID := make(map[string]ruleExpectedCase)
				for _, c := range group.Cases {
					byID[c.ID] = c
				}
				ordered := make([]ruleExpectedCase, 0, 6)
				for _, id := range []string{"SF-01", "SF-02", "SF-03", "SF-04", "SF-05", "SF-06"} {
					ordered = append(ordered, byID[id])
				}
				group.Cases = tc.mutate(t, ordered)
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
