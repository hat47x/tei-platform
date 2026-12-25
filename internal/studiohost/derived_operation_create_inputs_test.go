package studiohost

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/workspace"
)

// validationWorkspace copies the standard-crud fixture and resolves its
// competing aliases with one contract so its create form derives. The fixture
// itself stays the negative it documents.
func validationWorkspace(t *testing.T) string {
	t.Helper()
	src, err := filepath.Abs(filepath.Join("..", "..", "reference", "standard-crud", "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "workspace")
	err = filepath.WalkDir(src, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copy fixture: %v", err)
	}
	appPath := filepath.Join(dst, "applications", "ledger", "application.tei")
	raw, err := os.ReadFile(appPath)
	if err != nil {
		t.Fatal(err)
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	archive := "\n    database archive {\n        target sales_archive\n        access write\n    }\n"
	salesAccess := "        target sales_core\n        access read-write\n"
	if strings.Count(text, archive) != 1 || strings.Count(text, salesAccess) != 1 {
		t.Fatalf("the fixture's ledger application no longer has the shape this test edits:\n%s", text)
	}
	text = strings.Replace(text, archive, "", 1)
	text = strings.Replace(text, salesAccess,
		salesAccess+"        requires {\n            contract sales_core.order ^1\n        }\n", 1)
	if err := os.WriteFile(appPath, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	contracts := filepath.Join(dst, "databases", "sales-core", "contracts")
	if err := os.MkdirAll(contracts, 0o755); err != nil {
		t.Fatal(err)
	}
	contract := "contract sales_core.order v1.0 {\n    write sales.order.status\n}\n"
	if err := os.WriteFile(filepath.Join(contracts, "order.tei"), []byte(contract), 0o644); err != nil {
		t.Fatal(err)
	}
	return dst
}

func validationHost(t *testing.T, root string) (*ReadOnly, *recordingExecution) {
	t.Helper()
	service := &recordingExecution{result: capabilityinvoke.BusinessResult{
		Capability: "sales.order.register",
		Mode:       capabilityinvoke.ResultOutcome,
		Outcome:    "created",
	}}
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = service
	return host, service
}

func copyInputs(inputs map[string]any) map[string]any {
	out := make(map[string]any, len(inputs))
	for key, value := range inputs {
		out[key] = value
	}
	return out
}

// TestTheDerivedCreateEntranceValidatesBeforeItInvokesTheService: a missing
// input (even one whose value may be empty), an empty required value and a
// value that is not a string are business input refusals before the DML. The
// empty operation-input-only value is accepted and reaches the service.
func TestTheDerivedCreateEntranceValidatesBeforeItInvokesTheService(t *testing.T) {
	root := validationWorkspace(t)
	valid := map[string]any{"sales.order.order_id": "1", "sales.order.status": ""}
	for _, tc := range []struct {
		name   string
		inputs map[string]any
		ok     bool
		text   string
	}{
		{"complete with empty operation-input value", valid, true, ""},
		{"missing operation-input", map[string]any{"sales.order.order_id": "1"}, false, "status is missing"},
		{"missing business key", map[string]any{"sales.order.status": "open"}, false, "order_id is missing"},
		{"empty business key", map[string]any{"sales.order.order_id": "", "sales.order.status": "open"}, false, "required"},
		{"value is not a string", map[string]any{"sales.order.order_id": 7, "sales.order.status": "open"}, false, "not a string"},
		{"unknown input", map[string]any{"sales.order.order_id": "1", "sales.order.status": "", "sales.order.unknown": "x"}, false, "not an input"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host, service := validationHost(t, root)
			r := host.ExecuteDerivedOperation("workspace-1", "ledger", "ledger.create.sales.order", tc.inputs)
			if tc.ok {
				if !r.OK || r.Value == nil || r.Failure != nil {
					t.Fatalf("a valid create was refused: %+v failure=%+v", r, r.Failure)
				}
				if !service.ran {
					t.Fatal("a valid create did not reach the execution service")
				}
				return
			}
			if r.OK || r.Value != nil || r.Failure == nil {
				t.Fatalf("an invalid create was accepted: %+v", r)
			}
			if r.Failure.Code != "INVALID_COMMAND_INPUT" {
				t.Fatalf("code=%s (%s), want INVALID_COMMAND_INPUT", r.Failure.Code, r.Failure.Message)
			}
			if !strings.Contains(r.Failure.Message, tc.text) {
				t.Fatalf("message=%q, want it to name %q", r.Failure.Message, tc.text)
			}
			if r.Failure.Kind != "business_rejection" || r.Failure.EffectUnknown {
				t.Fatalf("kind=%q effectUnknown=%v, want a known-empty business rejection", r.Failure.Kind, r.Failure.EffectUnknown)
			}
			if service.ran {
				t.Fatal("a refused create reached the execution service")
			}
		})
	}
}

// TestCreateValueRequirementComesFromTheAttributeContractAndTheTypeIsChecked
// covers the value half on the public reference create: an empty business key
// is refused, an attribute-required text is refused when empty, and a value of
// the wrong declared type is refused; an empty operation-input-only value is
// allowed.
func TestCreateValueRequirementComesFromTheAttributeContractAndTheTypeIsChecked(t *testing.T) {
	root := referenceWorkspace(t)
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	const app = "order_entry"
	const operation = "order_entry.create.sales.order"
	base := map[string]any{
		"sales.order.order_id": "1", "sales.order.customer_id": "", "sales.order.external_id": "",
		"sales.order.ordered_at": "", "sales.order.ordered_on": "", "sales.order.status": "",
		"sales.order.total": "",
	}
	id := core.CanonicalID(operation)
	if failure := validateDerivedCreateInputs(loaded.World, app, id, base); failure != nil {
		t.Fatalf("a complete create with empty optional values was refused: %+v", failure)
	}
	emptyKey := copyInputs(base)
	emptyKey["sales.order.order_id"] = ""
	if failure := validateDerivedCreateInputs(loaded.World, app, id, emptyKey); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("an empty business key was not an input refusal: %+v", failure)
	}
	badType := copyInputs(base)
	badType["sales.order.total"] = "not-a-number"
	if failure := validateDerivedCreateInputs(loaded.World, app, id, badType); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("a value of the wrong declared type was not an input refusal: %+v", failure)
	}
	offsetless := copyInputs(base)
	offsetless["sales.order.ordered_at"] = "2026-01-01T00:00"
	if failure := validateDerivedCreateInputs(loaded.World, app, id, offsetless); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("a datetime without an offset was not an input refusal: %+v", failure)
	}
	badDay := copyInputs(base)
	badDay["sales.order.ordered_on"] = "2026-13-99"
	if failure := validateDerivedCreateInputs(loaded.World, app, id, badDay); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("a malformed date was not an input refusal: %+v", failure)
	}

	// An attribute declaration (not the business key) makes its empty value a
	// refusal too.
	required := loaded.World
	for namespace := range required.Semantics {
		for data := range required.Semantics[namespace].Data {
			entry := &required.Semantics[namespace].Data[data]
			if entry.ID != "sales.order" {
				continue
			}
			for attribute := range entry.Attributes {
				if entry.Attributes[attribute].ID == "sales.order.status" {
					entry.Attributes[attribute].Required = true
				}
			}
		}
	}
	emptyAttribute := copyInputs(base)
	emptyAttribute["sales.order.status"] = ""
	if failure := validateDerivedCreateInputs(required, app, id, emptyAttribute); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" || !strings.Contains(failure.Message, "status is required") {
		t.Fatalf("an empty attribute-required value was not refused: %+v", failure)
	}
	emptyAttribute["sales.order.status"] = "open"
	if failure := validateDerivedCreateInputs(required, app, id, emptyAttribute); failure != nil {
		t.Fatalf("a filled attribute-required value was refused: %+v", failure)
	}
}

// TestCreateBooleanFalseIsValidButEmptyIsNot adds a boolean attribute to the
// public reference world in memory: "false" is a valid value, while an empty
// string is not a boolean spelling.
func TestCreateBooleanFalseIsValidButEmptyIsNot(t *testing.T) {
	loaded, err := workspace.Load(referenceWorkspace(t))
	if err != nil {
		t.Fatal(err)
	}
	w := loaded.World
	for namespace := range w.Semantics {
		for data := range w.Semantics[namespace].Data {
			if w.Semantics[namespace].Data[data].ID == "sales.order" {
				w.Semantics[namespace].Data[data].Attributes = append(w.Semantics[namespace].Data[data].Attributes,
					semantic.Attribute{ID: "sales.order.active", Symbol: "active", TypeRef: "std.boolean"})
			}
		}
	}
	for mapping := range w.Persistence {
		if w.Persistence[mapping].SemanticData == "sales.order" {
			w.Persistence[mapping].Columns = append(w.Persistence[mapping].Columns,
				persistence.ColumnMapping{Attribute: "sales.order.active", Column: "active", Storage: persistence.StorageBoolean, Nullability: persistence.Optional})
		}
	}
	const app = "order_entry"
	operation := core.CanonicalID("order_entry.create.sales.order")
	base := map[string]any{
		"sales.order.order_id": "1", "sales.order.customer_id": "", "sales.order.external_id": "",
		"sales.order.ordered_at": "", "sales.order.ordered_on": "", "sales.order.status": "",
		"sales.order.total": "", "sales.order.active": "false",
	}
	if failure := validateDerivedCreateInputs(w, app, operation, base); failure != nil {
		t.Fatalf("boolean false was refused: %+v", failure)
	}
	empty := copyInputs(base)
	empty["sales.order.active"] = ""
	if failure := validateDerivedCreateInputs(w, app, operation, empty); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("an empty boolean was not refused: %+v", failure)
	}
	bad := copyInputs(base)
	bad["sales.order.active"] = "maybe"
	if failure := validateDerivedCreateInputs(w, app, operation, bad); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("a non-boolean spelling was not refused: %+v", failure)
	}
}
