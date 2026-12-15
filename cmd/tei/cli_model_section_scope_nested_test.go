package main

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"

	"tei/internal/operations"
)

// Each public fixture declares the listed kinds in its authored Source, not
// just in a catalog. Omitting them from both sides looks exactly like having
// no declarations, even when inspect can read those declarations by name.
func TestCLINamesUnsectionedSemanticDeclarations(t *testing.T) {
	type declaration struct {
		kind, id string
		readable bool
	}
	cases := []struct {
		path string
		want []declaration
	}{
		{"examples/decision-table", []declaration{{"semantic-operator", "sales.shipping_band", false}}},
		{"examples/xtea-lowcode", []declaration{
			{"semantic-period", "sales.month", true},
			{"semantic-calendar", "sales.fiscal", true},
		}},
		{"examples/first-integration", []declaration{{"semantic-effect-rule", "warehouse.pick.moves_stock", true}}},
		{"examples/etl-first-slice/workspace", []declaration{{"semantic-run-plan", "etl.first_slice.batch", true}}},
		{"templates/minimal", nil},
	}
	kinds := []string{"semantic-operator", "semantic-period", "semantic-calendar", "semantic-effect-rule", "semantic-run-plan"}
	binary := sharedCLIBinary(t)
	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			root := filepath.Join("..", "..", filepath.FromSlash(tc.path))
			want := map[string]declaration{}
			for _, d := range tc.want {
				want[d.kind] = d
			}
			for _, cmd := range []string{"catalog", "overview"} {
				out, code := runCLIProcess(t, binary, "model", cmd, "-workspace", root)
				var env struct {
					OK     bool
					Result struct {
						SectionScope operations.ModelSectionScope
					}
				}
				if err := json.Unmarshal(out, &env); code != 0 || err != nil || !env.OK {
					t.Fatalf("model %s: exit=%d decode=%v body=%s", cmd, code, err, out)
				}
				scope := env.Result.SectionScope
				for _, kind := range kinds {
					d, declared := want[kind]
					if slices.Contains(scope.CoveredKinds, kind) ||
						slices.Contains(scope.NotCoveredKinds, kind) != declared ||
						slices.Contains(scope.ReadableWithoutSection, kind) != (declared && d.readable) ||
						slices.Contains(scope.NotReadableWithoutSection, kind) != (declared && !d.readable) {
						t.Errorf("model %s: incorrect coverage for %s (declared=%t, inspectable=%t): %+v", cmd, kind, declared, d.readable, scope)
					}
				}
			}
			for _, d := range tc.want {
				out, code := runCLIProcess(t, binary, "inspect", "-workspace", root, "-subject-kind", d.kind, "-subject-id", d.id)
				var env cliInspectionReport
				if err := json.Unmarshal(out, &env); err != nil {
					t.Fatalf("inspect %s: %v (%s)", d.kind, err, out)
				}
				if !d.readable {
					if code != 2 || env.OK || env.Error == nil || env.Error.Code != "UNSUPPORTED_SUBJECT_KIND" {
						t.Errorf("inspect must still refuse %s: exit=%d body=%s", d.kind, code, out)
					}
				} else if code != 0 || !env.OK || env.Result == nil || env.Result.Subject.Kind != d.kind || env.Result.Subject.ID != d.id {
					t.Errorf("inspect %s should read the exact declaration: exit=%d body=%s", d.kind, code, out)
				}
			}
		})
	}
}
