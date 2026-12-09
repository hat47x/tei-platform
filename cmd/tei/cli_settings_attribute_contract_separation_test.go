package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// settingsAndAttributeWorkspace writes one Workspace that declares BOTH a
// settings/message document and a Data with an application and a persistence
// mapping. The separation test needs both contract surfaces to be derived from
// the same World: if either projection only worked on a Workspace without the
// other declaration, "they do not share fields" could pass for the wrong reason.
const settingsAndAttributeManifest = `workspace: settings_and_attribute
formatVersion: 1
sources:
  - semantic
  - applications
  - databases
languages:
  - tei.authoring/v1
`

const settingsAndAttributeOrder = `namespace sales

type OrderId from std.identifier

data Order {
    attribute orderId type sales.order_id
    attribute status type std.code
}

capability sales.order.register {
    input order sales.order
    outcome created sales.order
    outcome duplicate sales.order
    effect create sales.order
}
`

const settingsAndAttributeApplication = `application ledger {
    uses semantic sales

    database sales {
        target sales_core
        access read-write
    }
}
`

const settingsAndAttributeDatabase = `database sales_core {
    kind relational
    ownership managed-here
    uses semantic sales
}
`

const settingsAndAttributePersistence = `persist sales_core.order {
    database sales_core
    semantic sales.order
    table public.orders

    column sales.order.order_id -> order_id storage int64 required
    column sales.order.status -> status storage varchar required

    primary-key sales.order.order_id
}
`

const settingsAndAttributeSettings = `# 設定の表

<!-- tei: settings sales.tax_rate -->
| setting | type | required | initial | note |
| --- | --- | --- | --- | --- |
| standard | std.decimal | yes | 0.10 | 標準税率 |
`

const settingsAndAttributeMessages = `# メッセージ

<!-- tei: messages sales.design_messages -->
| id | kind | text@ja | text@en |
| --- | --- | --- | --- |
| sales.out_of_stock | rejected | 在庫が{shortage}個足りません | {shortage} item(s) short |
`

func settingsAndAttributeWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml":                         settingsAndAttributeManifest,
		"semantic/sales/order.tei":                   settingsAndAttributeOrder,
		"semantic/sales/settings.tei.md":             settingsAndAttributeSettings,
		"semantic/sales/messages.tei.md":             settingsAndAttributeMessages,
		"applications/ledger/application.tei":        settingsAndAttributeApplication,
		"databases/sales-core/database.tei":          settingsAndAttributeDatabase,
		"databases/sales-core/persistence/order.tei": settingsAndAttributePersistence,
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

// jsonKeys walks a decoded JSON value and collects every object key.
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

// valuesForKey collects every value stored under one key, so a test can check a
// shared word's shape on each surface.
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

func decodeCLIJSON(t *testing.T, label string, raw []byte) map[string]any {
	t.Helper()
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("%s did not emit a JSON object: %v\n%s", label, err, raw)
	}
	return decoded
}

// attributeFacetKeys are the field names the attribute contract owns. A settings
// or message projection must not carry any of them: the two surfaces read the
// same World, but a settings cell is not a Data attribute.
//
// Two words are deliberately NOT in this list because both surfaces already use
// them for different facts:
//   - "required": a settings cell declares a bool, the attribute contract
//     declares a facet object (the bool plus its declaration sources).
//   - "editable": the message projection declares whether a language column is
//     delegated (bool), the attribute contract declares whether one operation may
//     write the value (a facet object with reasons and codes).
//
// The two are different shapes, and the test below asserts the shape difference
// on each surface instead of pretending the words are unused. If either surface
// starts carrying the other's shape, that would be the reuse #8013 forbids.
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

// settingsCellKeys are the field names the settings/message projections own. The
// attribute contract must not carry any of them: "initial" is a settings cell's
// declared value, "initialValue" is Data's input suggestion, and the two are not
// interchangeable.
var settingsCellKeys = []string{
	"owner",
	"refresh",
	"delegated",
	"secret",
	"sheet",
	"initial",
}

func assertKeysAbsent(t *testing.T, label string, keys []string, forbidden []string) {
	t.Helper()
	present := map[string]bool{}
	for _, key := range keys {
		present[key] = true
	}
	for _, key := range forbidden {
		if present[key] {
			t.Fatalf("%s carries %q, a field the other contract surface owns (keys=%v)", label, key, keys)
		}
	}
}

// TestSettingsAndAttributeContractDoNotShareFields fixes #8013's implementation
// acceptance: the settings and message projections and the attribute contract are
// derived from one World, but they are different contract surfaces. The check is
// on JSON field names, so a later change that "reuses" one surface's field in the
// other fails here instead of silently giving one word two meanings.
func TestSettingsAndAttributeContractDoNotShareFields(t *testing.T) {
	root := settingsAndAttributeWorkspace(t)

	// 1- Settings projection: the declared sheet and its cell are projected, and
	// no attribute-contract field appears anywhere in the document.
	var settingsOut bytes.Buffer
	code, err := settingsSheetsJSON(&settingsOut, root, "", 0)
	if err != nil {
		t.Fatalf("settings-sheets: %v", err)
	}
	if code != 0 {
		t.Fatalf("settings-sheets exit=%d: %s", code, settingsOut.String())
	}
	settingsDoc := decodeCLIJSON(t, "settings-sheets", settingsOut.Bytes())
	assertKeysAbsent(t, "settings-sheets", jsonKeys(settingsDoc), attributeFacetKeys)
	result, _ := settingsDoc["result"].(map[string]any)
	sheets, _ := result["sheets"].([]any)
	if len(sheets) != 1 {
		t.Fatalf("settings-sheets sheets=%v", result["sheets"])
	}
	sheet, _ := sheets[0].(map[string]any)
	if sheet["sheet"] != "sales.tax_rate" || sheet["owner"] != "design" {
		t.Fatalf("settings-sheets sheet=%v", sheet)
	}
	cells, _ := sheet["settings"].([]any)
	if len(cells) != 1 {
		t.Fatalf("settings-sheets settings=%v", sheet["settings"])
	}
	cell, _ := cells[0].(map[string]any)
	if cell["name"] != "standard" || cell["initial"] != "0.10" || cell["required"] != true {
		t.Fatalf("settings-sheets cell=%v", cell)
	}
	// The settings word "required" is a cell bool; the attribute contract's
	// "required" is a facet object. A non-bool here would be the attribute
	// facet leaking into the settings surface.
	for _, required := range valuesForKey(settingsDoc, "required") {
		if _, ok := required.(bool); !ok {
			t.Fatalf("settings-sheets carries a non-bool required value %#v", required)
		}
	}

	// 2- Message projection: same rule.
	var messagesOut bytes.Buffer
	code, err = messagesJSON(&messagesOut, root, "", 0)
	if err != nil {
		t.Fatalf("messages: %v", err)
	}
	if code != 0 {
		t.Fatalf("messages exit=%d: %s", code, messagesOut.String())
	}
	messagesDoc := decodeCLIJSON(t, "messages", messagesOut.Bytes())
	assertKeysAbsent(t, "messages", jsonKeys(messagesDoc), attributeFacetKeys)
	if !strings.Contains(messagesOut.String(), "sales.out_of_stock") {
		t.Fatalf("messages did not project the declared table: %s", messagesOut.String())
	}
	// The word "editable" appears on both surfaces with different shapes: the
	// message projection marks a language column bool, the attribute contract
	// describes one attribute as a facet object. A value that is not a bool here
	// would mean the message projection started carrying the attribute facet.
	for _, editable := range valuesForKey(messagesDoc, "editable") {
		if _, ok := editable.(bool); !ok {
			t.Fatalf("messages carries a non-bool editable value %#v; the attribute facet leaked into the message surface", editable)
		}
	}

	// 3- Attribute contract projection: it projects the operation's facets and no
	// settings-cell field.
	contractPath := filepath.Join(t.TempDir(), "contract.json")
	if err := runOperationContractCommand(root, "ledger", "ledger.create.sales.order", contractPath); err != nil {
		t.Fatalf("operation-contract: %v", err)
	}
	rawContract, err := os.ReadFile(contractPath)
	if err != nil {
		t.Fatal(err)
	}
	contractDoc := decodeCLIJSON(t, "operation-contract", rawContract)
	assertKeysAbsent(t, "operation-contract", jsonKeys(contractDoc), settingsCellKeys)
	contract, _ := contractDoc["attributeContract"].(map[string]any)
	if contract == nil {
		t.Fatalf("operation-contract carries no attribute contract: %v", contractDoc)
	}
	facets, _ := contract["attributes"].([]any)
	if len(facets) == 0 {
		t.Fatalf("operation-contract attribute contract has no attributes: %v", contract)
	}
	names := map[string]bool{}
	for _, item := range facets {
		facet, _ := item.(map[string]any)
		if name, _ := facet["name"].(string); name != "" {
			names[name] = true
		}
	}
	for _, want := range []string{"order_id", "status"} {
		if !names[want] {
			t.Fatalf("operation-contract is missing the attribute %q: %v", want, names)
		}
	}
	// On this surface the shared words are facets, not booleans.
	for _, key := range []string{"required", "editable"} {
		var objects int
		for _, value := range valuesForKey(contractDoc, key) {
			if _, ok := value.(map[string]any); ok {
				objects++
			}
		}
		if objects == 0 {
			t.Fatalf("operation-contract carries no facet object under %q; the word was reused as a scalar", key)
		}
	}

	// 4- Form projection: same rule, and the screen material keeps the facet.
	formPath := filepath.Join(t.TempDir(), "form.json")
	if err := runOperationFormCommand(root, "ledger", "ledger.create.sales.order", "json", formPath); err != nil {
		t.Fatalf("operation-form: %v", err)
	}
	rawForm, err := os.ReadFile(formPath)
	if err != nil {
		t.Fatal(err)
	}
	formDoc := decodeCLIJSON(t, "operation-form", rawForm)
	assertKeysAbsent(t, "operation-form", jsonKeys(formDoc), settingsCellKeys)
	if !strings.Contains(string(rawForm), `"attributeContract"`) {
		t.Fatal("operation-form does not carry the attribute contract")
	}
}
