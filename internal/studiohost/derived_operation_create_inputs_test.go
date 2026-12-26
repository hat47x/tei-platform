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

// hostWithValidationExecution is hostWithExecution for the derived-create
// entrance tests: that old helper uses the standard-crud fixture, whose two
// competing mappings mean its create has no contract. The contract-deriving
// copy is the positive fixture this entrance needs.
func hostWithValidationExecution(t *testing.T, service ExecutionService) *ReadOnly {
	t.Helper()
	host, err := NewReadOnly([]string{validationWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	host.Execution = service
	return host
}

func copyInputs(inputs map[string]any) map[string]any {
	out := make(map[string]any, len(inputs))
	for key, value := range inputs {
		out[key] = value
	}
	return out
}

// TestTheDerivedCreateEntranceValidatesBeforeItInvokesTheService: a missing
// input (even one whose value may be empty), an empty required value, an empty
// optional value whose column is not nullable and a value that is not a string
// are business input refusals before the DML.
func TestTheDerivedCreateEntranceValidatesBeforeItInvokesTheService(t *testing.T) {
	root := validationWorkspace(t)
	valid := map[string]any{"sales.order.order_id": "1", "sales.order.status": ""}
	for _, tc := range []struct {
		name   string
		inputs map[string]any
		ok     bool
		text   string
	}{
		{"complete create with empty operation-input text on a NOT NULL column", valid, true, ""},
		{"missing operation-input", map[string]any{"sales.order.order_id": "1"}, false, "status is missing"},
		{"missing business key", map[string]any{"sales.order.status": "open"}, false, "order_id is missing"},
		{"empty business key", map[string]any{"sales.order.order_id": "", "sales.order.status": "open"}, false, "required"},
		{"value is not a string", map[string]any{"sales.order.order_id": 7, "sales.order.status": "open"}, false, "not a string"},
		{"unknown input", map[string]any{"sales.order.order_id": "1", "sales.order.status": "open", "sales.order.unknown": "x"}, false, "not an input"},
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
		"sales.order.order_id": "1", "sales.order.customer_id": "1", "sales.order.external_id": "",
		"sales.order.ordered_at": "2026-01-01T00:00:00+09:00", "sales.order.ordered_on": "",
		"sales.order.status": "open", "sales.order.total": "10.00",
	}
	id := core.CanonicalID(operation)
	out, failure := validateDerivedCreateInputs(loaded.World, app, id, base)
	if failure != nil {
		t.Fatalf("a complete create with empty optional values was refused: %+v", failure)
	}
	if got, present := out["sales.order.ordered_on"]; !present || got != nil {
		t.Fatalf("a nullable date that was sent empty must become NULL: %#v", got)
	}
	if got := out["sales.order.external_id"]; got != "" {
		t.Fatalf("an empty text must stay empty: %#v", got)
	}
	if got := out["sales.order.total"]; got != "10.00" {
		t.Fatalf("a non-empty number must be preserved: %#v", got)
	}
	zero := copyInputs(base)
	zero["sales.order.total"] = "0"
	if clean, failure := validateDerivedCreateInputs(loaded.World, app, id, zero); failure != nil || clean["sales.order.total"] != "0" {
		t.Fatalf("zero must not be treated as empty: out=%#v failure=%+v", clean, failure)
	}
	emptyKey := copyInputs(base)
	emptyKey["sales.order.order_id"] = ""
	if _, failure := validateDerivedCreateInputs(loaded.World, app, id, emptyKey); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("an empty business key was not an input refusal: %+v", failure)
	}
	badType := copyInputs(base)
	badType["sales.order.total"] = "not-a-number"
	if _, failure := validateDerivedCreateInputs(loaded.World, app, id, badType); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("a value of the wrong declared type was not an input refusal: %+v", failure)
	}
	badStorage := copyInputs(base)
	badStorage["sales.order.customer_id"] = "not-a-number"
	if _, failure := validateDerivedCreateInputs(loaded.World, app, id, badStorage); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("an identifier stored in a bigint column was not checked by its storage type: %+v", failure)
	}
	offsetless := copyInputs(base)
	offsetless["sales.order.ordered_at"] = "2026-01-01T00:00"
	if _, failure := validateDerivedCreateInputs(loaded.World, app, id, offsetless); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("a datetime without an offset was not an input refusal: %+v", failure)
	}
	badDay := copyInputs(base)
	badDay["sales.order.ordered_on"] = "2026-13-99"
	if _, failure := validateDerivedCreateInputs(loaded.World, app, id, badDay); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("a malformed date was not an input refusal: %+v", failure)
	}
	// An empty text is not NULL: it is accepted even in a NOT NULL text column.
	emptyTextOnRequiredColumn := copyInputs(base)
	emptyTextOnRequiredColumn["sales.order.status"] = ""
	if clean, failure := validateDerivedCreateInputs(loaded.World, app, id, emptyTextOnRequiredColumn); failure != nil || clean["sales.order.status"] != "" {
		t.Fatalf("an empty text on a NOT NULL text column must stay empty: out=%#v failure=%+v", clean, failure)
	}
	// A numeric empty on a NOT NULL decimal column is still a contradiction.
	emptyNumericOnRequiredColumn := copyInputs(base)
	emptyNumericOnRequiredColumn["sales.order.total"] = ""
	if _, failure := validateDerivedCreateInputs(loaded.World, app, id, emptyNumericOnRequiredColumn); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" || !strings.Contains(failure.Message, "not nullable") {
		t.Fatalf("an empty optional number on a non-nullable column was not an input refusal: %+v", failure)
	}
	// The bigint column must accept exactly the 64-bit range, not arbitrary digits.
	for _, overflow := range []string{"9223372036854775808", "-9223372036854775809"} {
		tooBig := copyInputs(base)
		tooBig["sales.order.customer_id"] = overflow
		if _, failure := validateDerivedCreateInputs(loaded.World, app, id, tooBig); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
			t.Fatalf("customer_id %s was not a bigint range refusal: %+v", overflow, failure)
		}
	}
	for _, boundary := range []string{"9223372036854775807", "-9223372036854775808"} {
		edge := copyInputs(base)
		edge["sales.order.customer_id"] = boundary
		if _, failure := validateDerivedCreateInputs(loaded.World, app, id, edge); failure != nil {
			t.Fatalf("customer_id %s (a valid bigint boundary) was refused: %+v", boundary, failure)
		}
	}
	yearZero := copyInputs(base)
	yearZero["sales.order.ordered_on"] = "0000-01-01"
	if _, failure := validateDerivedCreateInputs(loaded.World, app, id, yearZero); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("date year 0 was not an input refusal: %+v", failure)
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
	if _, failure := validateDerivedCreateInputs(required, app, id, emptyAttribute); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" || !strings.Contains(failure.Message, "status is required") {
		t.Fatalf("an empty attribute-required value was not refused: %+v", failure)
	}
	emptyAttribute["sales.order.status"] = "open"
	if _, failure := validateDerivedCreateInputs(required, app, id, emptyAttribute); failure != nil {
		t.Fatalf("a filled attribute-required value was refused: %+v", failure)
	}
}

// TestCreateBooleanFalseIsValidAndNullableEmptyBecomesNull adds a nullable
// boolean attribute to the public reference world in memory: "false" is a
// valid value and is preserved, while an empty value on a nullable column is
// NULL (not a failed boolean parse). A non-nullable column refuses the empty.
func TestCreateBooleanFalseIsValidAndNullableEmptyBecomesNull(t *testing.T) {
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
		"sales.order.order_id": "1", "sales.order.customer_id": "1", "sales.order.external_id": "",
		"sales.order.ordered_at": "2026-01-01T00:00:00+09:00", "sales.order.ordered_on": "",
		"sales.order.status": "open", "sales.order.total": "10.00", "sales.order.active": "false",
	}
	out, failure := validateDerivedCreateInputs(w, app, operation, base)
	if failure != nil {
		t.Fatalf("boolean false was refused: %+v", failure)
	}
	if out["sales.order.active"] != "false" {
		t.Fatalf("boolean false must be preserved: %#v", out["sales.order.active"])
	}
	empty := copyInputs(base)
	empty["sales.order.active"] = ""
	if clean, failure := validateDerivedCreateInputs(w, app, operation, empty); failure != nil || clean["sales.order.active"] != nil {
		t.Fatalf("an empty nullable boolean must become NULL: out=%#v failure=%+v", clean, failure)
	}
	spaces := copyInputs(base)
	spaces["sales.order.active"] = "   "
	if clean, failure := validateDerivedCreateInputs(w, app, operation, spaces); failure != nil || clean["sales.order.active"] != nil {
		t.Fatalf("a whitespace-only nullable boolean must become NULL: out=%#v failure=%+v", clean, failure)
	}
	bad := copyInputs(base)
	bad["sales.order.active"] = "maybe"
	if _, failure := validateDerivedCreateInputs(w, app, operation, bad); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" {
		t.Fatalf("a non-boolean spelling was not refused: %+v", failure)
	}
	for index := range w.Persistence {
		if w.Persistence[index].SemanticData != "sales.order" {
			continue
		}
		for column := range w.Persistence[index].Columns {
			if w.Persistence[index].Columns[column].Attribute == "sales.order.active" {
				w.Persistence[index].Columns[column].Nullability = persistence.Required
			}
		}
	}
	if _, failure := validateDerivedCreateInputs(w, app, operation, empty); failure == nil || failure.Code != "INVALID_COMMAND_INPUT" || !strings.Contains(failure.Message, "not nullable") {
		t.Fatalf("an empty boolean on a non-nullable column was not refused: %+v", failure)
	}
}
