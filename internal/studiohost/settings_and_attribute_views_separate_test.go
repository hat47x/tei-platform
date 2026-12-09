package studiohost_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/studiohost"
)

// studioSeparationManifest declares the four sources a Workspace needs to have
// BOTH a settings table and a persistence-backed Data: the settings projection
// and the attribute contract must be derivable from the same World.
const studioSeparationManifest = `workspace: studio_separation
formatVersion: 1
sources:
  - semantic
  - applications
  - databases
languages:
  - tei.authoring/v1
`

const studioSeparationOrder = `namespace sales

type OrderId from std.identifier

data Order {
    attribute orderId type sales.order_id
    attribute status type std.code
}

capability sales.order.register {
    input order sales.order
    outcome created sales.order
    effect create sales.order
}
`

const studioSeparationApplication = `application ledger {
    uses semantic sales

    database sales {
        target sales_core
        access read-write
    }
}
`

const studioSeparationDatabase = `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`

const studioSeparationPersistence = `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.orders

    column sales.order.order_id -> order_id storage int64 required
    column sales.order.status -> status storage varchar required

    primary-key sales.order.order_id
}
`

const studioSeparationSettings = `# 設定の表

<!-- tei: settings sales.tax_rate -->
| setting | type | required | initial | note |
| --- | --- | --- | --- | --- |
| standard | std.decimal | yes | 0.10 | 標準税率 |
`

func studioSeparationWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":                         studioSeparationManifest,
		"semantic/sales/order.tei":                   studioSeparationOrder,
		"semantic/sales/settings.tei.md":             studioSeparationSettings,
		"applications/ledger/application.tei":        studioSeparationApplication,
		"databases/sales-core/database.tei":          studioSeparationDatabase,
		"databases/sales-core/persistence/order.tei": studioSeparationPersistence,
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// jsonKeys collects every object key in a decoded JSON value.
func jsonKeys(value any) []string {
	var keys []string
	var walk func(any)
	walk = func(node any) {
		switch typed := node.(type) {
		case map[string]any:
			for key, child := range typed {
				keys = append(keys, key)
				walk(child)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(value)
	return keys
}

func valuesForKey(value any, key string) []any {
	var values []any
	var walk func(any)
	walk = func(node any) {
		switch typed := node.(type) {
		case map[string]any:
			for childKey, child := range typed {
				if childKey == key {
					values = append(values, child)
				}
				walk(child)
			}
		case []any:
			for _, child := range typed {
				walk(child)
			}
		}
	}
	walk(value)
	return values
}

func decodeAsMap(t *testing.T, label string, value any) map[string]any {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("%s cannot be encoded: %v", label, err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("%s is not a JSON object: %v", label, err)
	}
	return decoded
}

// attributeFacetKeys are the field names the attribute contract owns. The
// settings design view must not carry any of them.
//
// "required" and "initial" are handled separately: the settings view's row uses
// them as a bool and a string, and the attribute contract's facet uses
// "required" as an object. The test asserts the shapes instead of banning the
// words.
var attributeFacetKeys = []string{
	"attributeContract",
	"initialValue",
	"derivation",
	"selectionRange",
	"checks",
	"relatedUpdates",
	"reasonCode",
	"reasonCodes",
}

// settingsViewKeys are the field names the settings design view owns. The
// operation form must not carry any of them.
var settingsViewKeys = []string{
	"owner",
	"refresh",
	"delegated",
	"initialCount",
	"requiredCount",
	"secretCount",
	"tables",
	"rows",
	"hasInitial",
	"initial",
}

func assertNoKeys(t *testing.T, label string, keys, forbidden []string) {
	t.Helper()
	present := map[string]bool{}
	for _, key := range keys {
		present[key] = true
	}
	for _, key := range forbidden {
		if present[key] {
			t.Fatalf("%s carries %q, a field the other design surface owns (keys=%v)", label, key, keys)
		}
	}
}

// TestStudioSettingsViewAndOperationFormDoNotShareFields fixes the Studio-side
// half of #8013: the settings design view (SettingsDesignView) and the operation
// form (ViewOperationForm) are two design surfaces a screen can request, and they
// must not borrow each other's vocabulary. Both are derived from one World here,
// so "the field is absent" means the derivation does not put it there, not that
// the other declaration was missing.
func TestStudioSettingsViewAndOperationFormDoNotShareFields(t *testing.T) {
	root := studioSeparationWorkspace(t)
	host, err := studiohost.NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("NewReadOnly: %v", err)
	}

	// 1- The settings design view: the declared table and its initial value are
	// projected, and no attribute-contract field appears.
	settingsResponse := host.SettingsDesignView("workspace-1")
	if !settingsResponse.OK || settingsResponse.Value == nil {
		t.Fatalf("SettingsDesignView=%+v", settingsResponse)
	}
	settingsDoc := decodeAsMap(t, "SettingsDesignView", settingsResponse)
	assertNoKeys(t, "SettingsDesignView", jsonKeys(settingsDoc), attributeFacetKeys)
	value, _ := settingsDoc["value"].(map[string]any)
	tables, _ := value["tables"].([]any)
	if len(tables) != 1 {
		t.Fatalf("SettingsDesignView tables=%v", value["tables"])
	}
	table, _ := tables[0].(map[string]any)
	if table["sheet"] != "sales.tax_rate" || table["owner"] != "design" {
		t.Fatalf("SettingsDesignView table=%v", table)
	}
	rows, _ := table["rows"].([]any)
	if len(rows) != 1 {
		t.Fatalf("SettingsDesignView rows=%v", table["rows"])
	}
	row, _ := rows[0].(map[string]any)
	if row["name"] != "standard" || row["initial"] != "0.10" || row["required"] != true {
		t.Fatalf("SettingsDesignView row=%v", row)
	}
	// "required" on this surface is a row bool; a facet object here would be
	// the attribute contract leaking into the settings view.
	for _, required := range valuesForKey(settingsDoc, "required") {
		if _, ok := required.(bool); !ok {
			t.Fatalf("SettingsDesignView carries a non-bool required value %#v", required)
		}
	}

	// 2- The operation form: the attribute contract and its facets are present,
	// and no settings-view field appears.
	formResponse := host.ViewOperationForm("workspace-1", "ledger", "ledger.create.sales.order")
	if !formResponse.OK || formResponse.Value == nil {
		t.Fatalf("ViewOperationForm=%+v", formResponse)
	}
	formDoc := decodeAsMap(t, "ViewOperationForm", formResponse)
	assertNoKeys(t, "ViewOperationForm", jsonKeys(formDoc), settingsViewKeys)
	formValue, _ := formDoc["value"].(map[string]any)
	fields, _ := formValue["fields"].([]any)
	if len(fields) == 0 {
		t.Fatalf("ViewOperationForm asks for nothing: %v", formValue)
	}
	// The attribute contract is carried per field, not at the form's top level:
	// a field without one would be a control the screen had to derive.
	names := map[string]bool{}
	for _, item := range fields {
		field, _ := item.(map[string]any)
		if name, _ := field["name"].(string); name != "" {
			names[name] = true
		}
		// The per-field attribute contract is the facet itself: it names the
		// attribute and carries the seven parts (initialValue, derivation,
		// required, editable, selectionRange, checks, relatedUpdates).
		contract, _ := field["attributeContract"].(map[string]any)
		if contract == nil {
			t.Fatalf("ViewOperationForm field %v carries no attribute contract", field["name"])
		}
		for _, key := range []string{"attribute", "initialValue", "derivation", "required", "editable", "selectionRange", "checks", "relatedUpdates"} {
			if _, ok := contract[key]; !ok {
				t.Fatalf("ViewOperationForm field %v attrContract has no %q: %v", field["name"], key, contract)
			}
		}
	}
	for _, want := range []string{"order_id", "status"} {
		if !names[want] {
			t.Fatalf("ViewOperationForm is missing the attribute %q: %v", want, names)
		}
	}
	// On this surface the word "required" is a facet object somewhere. If it
	// were only a bool, the form had lost the attribute contract's required
	// facet and kept the flat flag alone.
	var objects int
	for _, required := range valuesForKey(formDoc, "required") {
		if _, ok := required.(map[string]any); ok {
			objects++
		}
	}
	if objects == 0 {
		t.Fatal("ViewOperationForm carries no required facet object; the attribute contract was dropped")
	}
	// The settings view's own starting-value word must not appear here: the
	// attribute contract's word is initialValue, not initial.
	if strings.Contains(string(mustJSON(t, formDoc)), `"initial"`) {
		t.Fatal(`ViewOperationForm carries the settings word "initial"`)
	}
}

func mustJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return raw
}
