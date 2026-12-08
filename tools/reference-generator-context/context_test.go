package generatorcontext

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	generatorselection "tei/tools/reference-generator-selection"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("test source path is unavailable")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func paths(t *testing.T) (workspace, contract, fixtures string) {
	t.Helper()
	root := repoRoot(t)
	base := filepath.Join(root, "tools", "reference-generator-selection", "testdata")
	return filepath.Join(root, "reference", "workspace"),
		filepath.Join(base, "line-amount", "contract.json"),
		filepath.Join(base, "line-amount", "fixtures.json")
}

func TestBuildProducesBoundedContractContext(t *testing.T) {
	workspaceDir, contract, fixtures := paths(t)
	context, raw, err := Build(workspaceDir, contract, fixtures, 32768)
	if err != nil {
		t.Fatal(err)
	}
	if context.Schema != Schema || context.Contract.ID != "sales.line-amount" {
		t.Fatalf("unexpected context: %+v", context)
	}
	if len(context.Contract.Inputs) != 2 || len(context.Fixtures.Cases) != 10 {
		t.Fatalf("unexpected context size: %+v", context)
	}
	if context.Workspace.Revision == "" || context.Contract.Digest == "" || context.Fixtures.Digest == "" {
		t.Fatalf("missing revision or digest: %+v", context)
	}
	if len(raw) != context.ActualBytes || len(raw) > context.MaxBytes {
		t.Fatalf("actual=%d raw=%d max=%d", context.ActualBytes, len(raw), context.MaxBytes)
	}
}

func TestBuildIsDeterministic(t *testing.T) {
	workspaceDir, contract, fixtures := paths(t)
	_, first, err := Build(workspaceDir, contract, fixtures, 32768)
	if err != nil {
		t.Fatal(err)
	}
	_, second, err := Build(workspaceDir, contract, fixtures, 32768)
	if err != nil {
		t.Fatal(err)
	}
	if string(first) != string(second) {
		t.Fatal("context is not deterministic")
	}
}

func TestBuildRejectsTinyBudget(t *testing.T) {
	workspaceDir, contract, fixtures := paths(t)
	if _, _, err := Build(workspaceDir, contract, fixtures, 100); err == nil {
		t.Fatal("tiny budget was accepted")
	}
}

func TestBuildRejectsFixtureContractMismatch(t *testing.T) {
	workspaceDir, contract, fixtures := paths(t)
	raw, err := os.ReadFile(fixtures)
	if err != nil {
		t.Fatal(err)
	}
	var changed map[string]any
	if err := json.Unmarshal(raw, &changed); err != nil {
		t.Fatal(err)
	}
	changed["contractId"] = "other.contract"
	modified, err := json.Marshal(changed)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fixtures.json")
	if err := os.WriteFile(path, modified, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Build(workspaceDir, contract, path, 32768); err == nil {
		t.Fatal("fixture contract mismatch was accepted")
	}
}

func TestBuildIncludesValidationBoundToTheWorkspace(t *testing.T) {
	workspace, contract, fixtures := paths(t)
	base := filepath.Join(filepath.Dir(filepath.Dir(contract)), "validation-positive")
	contract, fixtures = filepath.Join(base, "contract.json"), filepath.Join(base, "fixtures.json")

	value, raw, err := Build(workspace, contract, fixtures, 32768)
	if err != nil {
		t.Fatal(err)
	}
	var serialized Context
	if err := json.Unmarshal(raw, &serialized); err != nil {
		t.Fatal(err)
	}
	spec := serialized.Contract.Validation
	if spec == nil || spec.ID != "sales.order_line.quantity_positive" || spec.Kind != "positive" || spec.Input != "quantity" {
		t.Fatalf("unexpected validation in model context: %+v", spec)
	}
	if len(raw) != value.ActualBytes || len(raw) != serialized.ActualBytes {
		t.Fatalf("reported lengths do not match %d emitted bytes", len(raw))
	}
}

func TestBuildRejectsUnboundOrInvalidValidation(t *testing.T) {
	workspace, contract, _ := paths(t)
	base := filepath.Join(filepath.Dir(filepath.Dir(contract)), "validation-positive")
	raw, err := os.ReadFile(filepath.Join(base, "contract.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, reason string
		edit         func(*generatorselection.Contract)
	}{
		{"missing rule", "was not found in the Workspace", func(c *generatorselection.Contract) {
			c.Validation.ID = "sales.order_line.absent_rule"
		}},
		{"wrong attribute", "applies to", func(c *generatorselection.Contract) {
			c.Inputs[0].Attribute = "sales.order_line.unit_price"
			c.Inputs[0].Primitive = "std.money"
		}},
		{"missing key", "validation input key", func(c *generatorselection.Contract) {
			c.Validation.Input = ""
		}},
		{"unsupported kind", "validation kind", func(c *generatorselection.Contract) {
			c.Validation.Kind = "within"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var candidate generatorselection.Contract
			if err := json.Unmarshal(raw, &candidate); err != nil {
				t.Fatal(err)
			}
			tc.edit(&candidate)
			changed, err := json.Marshal(candidate)
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "contract.json")
			if err := os.WriteFile(path, changed, 0o600); err != nil {
				t.Fatal(err)
			}
			_, context, err := Build(workspace, path, filepath.Join(base, "fixtures.json"), 32768)
			if err == nil || !strings.Contains(err.Error(), tc.reason) || context != nil {
				t.Fatalf("expected %q and no context, got %v", tc.reason, err)
			}
		})
	}
}
