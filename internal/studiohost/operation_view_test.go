package studiohost

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// These tests fix what the two new Studio entrances answer, using an expectation
// written from the derivation rules rather than read back from the projection
// they check. The reference workspace declares one application with a
// persistence-backed Data, so the standard-CRUD derivation must reach it; the
// expected operations are named here instead of being copied from the output.

func TestOperationSurfaceNamesTheDerivedOperationsOfTheReferenceApplication(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewOperationSurface("workspace-1", "order_entry")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("surface=%+v failure=%+v", response, response.Failure)
	}
	surface := response.Value
	if surface.SchemaVersion != "tei.operations.operation-surface/v0" {
		t.Fatalf("schemaVersion=%q", surface.SchemaVersion)
	}
	if surface.Effect != "read-only" {
		t.Fatalf("effect=%q; the Studio must not present the surface as an execution authority", surface.Effect)
	}
	if surface.Application != "order_entry" {
		t.Fatalf("application=%q", surface.Application)
	}

	// The expectation: the derivation rule derives list/read/create/update for a
	// Data with a persistence mapping and a candidate key. Order lines and
	// customers are declared the same way, so each target must appear.
	got := map[string]bool{}
	for _, operation := range surface.Operations {
		got[operation.ID] = true
	}
	for _, want := range []string{
		"order_entry.list.sales.order",
		"order_entry.read.sales.order",
		"order_entry.create.sales.order",
		"order_entry.update.sales.order",
	} {
		if !got[want] {
			t.Fatalf("derived surface is missing %s; got %v", want, sortedKeys(got))
		}
	}

	// A read has no effect, so the derivation classifies it unattended. A create
	// does declare an effect, so it must not be reported as unattended: an
	// unattended class is not a grant, but misreporting it would still let a
	// reader believe a write runs without a person.
	for _, operation := range surface.Operations {
		switch operation.Kind {
		case "list", "read":
			if operation.Autonomy != "unattended" {
				t.Fatalf("%s autonomy=%q; a read derives no effect", operation.ID, operation.Autonomy)
			}
		case "create", "update", "delete":
			if operation.Autonomy == "unattended" {
				t.Fatalf("%s autonomy=unattended; a write must not derive unattended autonomy", operation.ID)
			}
			if len(operation.Effects) == 0 {
				t.Fatalf("%s declares no effect", operation.ID)
			}
		}
	}
	// The surface must state the limits it does not cross.
	assertAuthorityLimit(t, surface.AuthorityLimits, "operation-surface-is-not-execution-authority")
	assertAuthorityLimit(t, surface.AuthorityLimits, "autonomy-class-does-not-grant-runtime-authority")
}

func TestOperationSurfaceCountsMatchTheListedOperations(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewOperationSurface("workspace-1", "order_entry")
	if !response.OK || response.Value == nil {
		t.Fatalf("surface=%+v", response)
	}
	summary := response.Value.Summary
	if summary.Operations != len(response.Value.Operations) {
		t.Fatalf("summary.operations=%d but %d operations were listed", summary.Operations, len(response.Value.Operations))
	}
	if summary.Gaps != len(response.Value.Gaps) {
		t.Fatalf("summary.gaps=%d but %d gaps were listed", summary.Gaps, len(response.Value.Gaps))
	}
	derived := 0
	unattended := 0
	for _, operation := range response.Value.Operations {
		if operation.Origin == "derived" {
			derived++
		}
		if operation.Autonomy == "unattended" {
			unattended++
		}
	}
	if summary.Derived != derived {
		t.Fatalf("summary.derived=%d but %d operations are derived", summary.Derived, derived)
	}
	if summary.Unattended != unattended {
		t.Fatalf("summary.unattended=%d but %d operations are unattended", summary.Unattended, unattended)
	}
}

func TestOperationFormCarriesTheContractFieldsAndNoAuthority(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewOperationForm("workspace-1", "order_entry", "order_entry.create.sales.order")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("form=%+v failure=%+v", response, response.Failure)
	}
	form := response.Value
	if form.SchemaVersion != "tei.operations.operation-form/v0" {
		t.Fatalf("schemaVersion=%q", form.SchemaVersion)
	}
	if form.Effect != "read-only" {
		t.Fatalf("effect=%q", form.Effect)
	}
	if form.Kind != "create" || form.Target != "sales.order" {
		t.Fatalf("kind=%q target=%q", form.Kind, form.Target)
	}

	// The expectation: sales.order declares order_id as its key and six more
	// attributes, so the create form asks for all seven and marks only order_id
	// as the business key.
	if len(form.Fields) != 7 {
		t.Fatalf("fields=%d: %+v", len(form.Fields), form.Fields)
	}
	controls := map[string]string{}
	for _, field := range form.Fields {
		if field.Name == "" || field.Label == "" || field.Control == "" {
			t.Fatalf("field %+v is missing a name, label or control", field)
		}
		controls[string(field.Name)] = field.Control
		if field.Key && field.Name != "order_id" {
			t.Fatalf("field %s is marked as the business key", field.Name)
		}
	}
	// The control follows the declared type, not the field name: the date column
	// gets a date control and the money column a number control.
	for name, want := range map[string]string{
		"ordered_on": "date",
		"ordered_at": "datetime-local",
		"total":      "number",
		"order_id":   "text",
	} {
		if controls[name] != want {
			t.Fatalf("%s control=%q, want %q (all controls: %v)", name, controls[name], want, controls)
		}
	}
	if len(form.BusinessKey) != 1 || form.BusinessKey[0] != "order_id" {
		t.Fatalf("businessKey=%+v", form.BusinessKey)
	}
	// A create has no update scope, so the form must not carry one.
	if form.UpdateScope != nil {
		t.Fatalf("create form carries an update scope: %+v", form.UpdateScope)
	}
	assertAuthorityLimit(t, form.AuthorityLimits, "form-is-not-execution-authority")
}

// The derivation must be a function of the World, not of the order-entry domain.
// A second, unrelated business application (stock ledger) is declared in
// examples/stock-ledger, and the same two entrances must answer for it with no
// Studio change: that is what "derive the screen from the standard types" means.
// The expectation is written from that app's declarations, not from this one.
func TestOperationEntrancesAnswerASecondBusinessDomain(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", "..", "examples", "stock-ledger"))
	if err != nil {
		t.Fatal(err)
	}
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatal(err)
	}
	surface := host.ViewOperationSurface("workspace-1", "")
	if !surface.OK || surface.Value == nil {
		t.Fatalf("surface=%+v", surface)
	}
	// The stock ledger declares two Applications over one warehouse relation, so
	// the unfiltered surface must list both, and the operations must target the
	// stock Data the declarations name.
	applications := map[string]bool{}
	operations := map[string]string{}
	for _, operation := range surface.Value.Operations {
		applications[strings.SplitN(operation.ID, ".", 2)[0]] = true
		operations[operation.ID] = operation.Kind
		if !strings.HasPrefix(operation.Target, "stock.") {
			t.Fatalf("%s targets %q, which this Workspace does not declare", operation.ID, operation.Target)
		}
	}
	for _, want := range []string{"stock_ledger", "stock_movements"} {
		if !applications[want] {
			t.Fatalf("the surface does not reach application %q: %v", want, sortedKeys(applications))
		}
	}
	// The standard CRUD derivation applies unchanged: each declared Data with a
	// persistence mapping gets list/read/create/update.
	for _, want := range []string{
		"stock_ledger.list.stock.stock_item",
		"stock_ledger.read.stock.stock_item",
		"stock_ledger.create.stock.stock_item",
		"stock_ledger.update.stock.stock_item",
	} {
		if _, ok := operations[want]; !ok {
			t.Fatalf("the surface is missing %s: it did not derive this domain the way it derives order_entry", want)
		}
	}

	// The form for one of this domain's operations resolves against this
	// Workspace's own attributes, with controls driven by the declared types.
	form := host.ViewOperationForm("workspace-1", "stock_ledger", "stock_ledger.create.stock.stock_item")
	if !form.OK || form.Value == nil {
		t.Fatalf("form=%+v", form)
	}
	if form.Value.Kind != "create" || form.Value.Target != "stock.stock_item" {
		t.Fatalf("kind=%q target=%q", form.Value.Kind, form.Value.Target)
	}
	if len(form.Value.Fields) == 0 {
		t.Fatal("the form for a second-domain create asks for nothing")
	}
	for _, field := range form.Value.Fields {
		if field.Name == "" || field.Control == "" {
			t.Fatalf("field %+v has no name or control", field)
		}
		if strings.HasPrefix(string(field.Type), "sales.") || strings.HasPrefix(string(field.Type), "customer.") {
			t.Fatalf("field %s has type %q, which belongs to the order domain", field.Name, field.Type)
		}
	}
	assertAuthorityLimit(t, form.Value.AuthorityLimits, "form-is-not-execution-authority")
}

func TestOperationFormRefusesAnOperationTheSurfaceDoesNotDerive(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewOperationForm("workspace-1", "order_entry", "order_entry.delete.sales.nothing")
	if response.OK || response.Value != nil || response.Failure == nil {
		t.Fatalf("an underived operation received a form: %+v", response)
	}
	if response.Failure.Code != "OPERATION_NOT_DERIVED" {
		t.Fatalf("code=%s (%s)", response.Failure.Code, response.Failure.Message)
	}
	// A request the caller can change is not a host failure, so the response must
	// not tell a caller to look the effect up before resending.
	if response.Failure.Kind != "business_rejection" || response.Failure.Retryable != "not_retryable" {
		t.Fatalf("classification kind=%q retryable=%q effectUnknown=%v",
			response.Failure.Kind, response.Failure.Retryable, response.Failure.EffectUnknown)
	}
	if response.Failure.EffectUnknown {
		t.Fatal("a refused form reports an unknown effect; nothing ran")
	}
}

func TestOperationFormRequiresBothIdentifiers(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ application, operation string }{
		{"", "order_entry.create.sales.order"},
		{"order_entry", ""},
		{"   ", "order_entry.create.sales.order"},
		{"order_entry", "  "},
	} {
		response := host.ViewOperationForm("workspace-1", test.application, test.operation)
		if response.OK || response.Failure == nil || response.Failure.Code != "INVALID_ARGUMENT" {
			t.Fatalf("application=%q operation=%q: %+v", test.application, test.operation, response)
		}
	}
}

// ViewApplicationScreen places the application's operations on screens and names
// the moves between them. The expectation is written from the reference
// workspace's declarations: sales.order and sales.order_line each have a
// persistence mapping, so each becomes one maintenance screen holding
// list/read/create/update in that vertical order, and the list of each leads to
// its record.
func TestApplicationScreenPlacesEveryDerivedOperation(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	response := host.ViewApplicationScreen("workspace-1", "order_entry")
	if !response.OK || response.Failure != nil || response.Value == nil {
		t.Fatalf("screen=%+v failure=%+v", response, response.Failure)
	}
	screen := response.Value
	if screen.SchemaVersion != "tei.operations.application-screen/v0" {
		t.Fatalf("schemaVersion=%q", screen.SchemaVersion)
	}
	if screen.Effect != "read-only" || screen.Application != "order_entry" {
		t.Fatalf("effect=%q application=%q", screen.Effect, screen.Application)
	}

	byTarget := map[string][]string{}
	for _, group := range screen.Screens {
		if group.Title == "" {
			t.Fatalf("screen %s has no reader-facing title", group.Target)
		}
		for _, operation := range group.Operations {
			byTarget[string(group.Target)] = append(byTarget[string(group.Target)], operation.Kind)
			// Every placed operation carries its own form: the renderer must not
			// need a second request to show the fields of what it placed.
			if operation.Form.SchemaVersion != "tei.operations.operation-form/v0" {
				t.Fatalf("%s carries form schema %q", operation.ID, operation.Form.SchemaVersion)
			}
			if operation.Form.Operation != operation.ID {
				t.Fatalf("%s carries the form of %s", operation.ID, operation.Form.Operation)
			}
			if operation.Form.Effect != "read-only" {
				t.Fatalf("%s form claims effect %q", operation.ID, operation.Form.Effect)
			}
		}
	}
	for target, want := range map[string][]string{
		"sales.order":      {"list", "read", "create", "update"},
		"sales.order_line": {"list", "read", "create", "update"},
	} {
		got := byTarget[target]
		if len(got) != len(want) {
			t.Fatalf("%s placed %v, want %v", target, got, want)
		}
		for i, kind := range want {
			if got[i] != kind {
				t.Fatalf("%s placed %v in this vertical order, want %v", target, got, want)
			}
		}
	}

	// The list of a Data leads to that Data's record. Both targets declare both
	// operations, so both transitions must exist, and each must name operations
	// the composition actually placed.
	placed := map[string]bool{}
	for _, group := range screen.Screens {
		for _, operation := range group.Operations {
			placed[operation.ID] = true
		}
	}
	transitions := map[string]bool{}
	for _, transition := range screen.Navigation {
		if transition.Kind != "list-to-record" || transition.Label == "" {
			t.Fatalf("transition %+v is not a labelled list-to-record move", transition)
		}
		if !placed[transition.From] || !placed[transition.To] {
			t.Fatalf("transition %+v names an operation that is not placed", transition)
		}
		transitions[transition.From+" -> "+transition.To] = true
	}
	for _, want := range []string{
		"order_entry.list.sales.order -> order_entry.read.sales.order",
		"order_entry.list.sales.order_line -> order_entry.read.sales.order_line",
	} {
		if !transitions[want] {
			t.Fatalf("the screen does not offer %q: %v", want, sortedKeys(transitions))
		}
	}

	// The surface must state what placement is not.
	assertAuthorityLimit(t, screen.AuthorityLimits, "screen-is-not-execution-authority")
	assertAuthorityLimit(t, screen.AuthorityLimits, "placement-does-not-create-an-operation")
}

// An Application the World does not declare must be refused, not answered with an
// empty screen that reads like "this application has no operations".
func TestApplicationScreenRefusesAnUndeclaredApplication(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, application := range []string{"", "  ", "no_such_application", "order_entry.missing"} {
		response := host.ViewApplicationScreen("workspace-1", application)
		if response.OK || response.Value != nil || response.Failure == nil {
			t.Fatalf("application %q received a screen: %+v", application, response)
		}
		want := "APPLICATION_NOT_DECLARED"
		if strings.TrimSpace(application) == "" {
			want = "INVALID_ARGUMENT"
		}
		if response.Failure.Code != want {
			t.Fatalf("application %q code=%s, want %s", application, response.Failure.Code, want)
		}
		// Both refusals are requests the caller can change, not host failures.
		if response.Failure.Kind != "business_rejection" || response.Failure.Retryable != "not_retryable" {
			t.Fatalf("application %q classified kind=%q retryable=%q",
				application, response.Failure.Kind, response.Failure.Retryable)
		}
		if response.Failure.EffectUnknown {
			t.Fatalf("application %q reports an unknown effect; nothing ran", application)
		}
	}
}

// The screen entrance keeps the same workspace allowlist the other entrances do.
func TestApplicationScreenKeepsTheWorkspaceAllowlist(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"workspace-2", "", "../workspace"} {
		response := host.ViewApplicationScreen(id, "order_entry")
		if response.OK || response.Value != nil || response.Failure == nil || response.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
			t.Fatalf("screen accepted workspace %q: %+v", id, response)
		}
	}
}

func TestOperationEntrancesKeepTheWorkspaceAllowlist(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"workspace-2", "", "../workspace"} {
		surface := host.ViewOperationSurface(id, "order_entry")
		if surface.OK || surface.Value != nil || surface.Failure == nil || surface.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
			t.Fatalf("surface accepted workspace %q: %+v", id, surface)
		}
		form := host.ViewOperationForm(id, "order_entry", "order_entry.create.sales.order")
		if form.OK || form.Value != nil || form.Failure == nil || form.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
			t.Fatalf("form accepted workspace %q: %+v", id, form)
		}
	}
}

func TestOperationSurfaceFilterNamesOneApplication(t *testing.T) {
	host, err := NewReadOnly([]string{referenceWorkspace(t)})
	if err != nil {
		t.Fatal(err)
	}
	// The reference workspace declares more than one application, so an empty
	// filter must answer with more operations than a filter that names one.
	all := host.ViewOperationSurface("workspace-1", "")
	one := host.ViewOperationSurface("workspace-1", "order_entry")
	if !all.OK || !one.OK || all.Value == nil || one.Value == nil {
		t.Fatalf("all=%+v one=%+v", all, one)
	}
	if all.Value.Application != "" || one.Value.Application != "order_entry" {
		t.Fatalf("application filters echoed as %q and %q", all.Value.Application, one.Value.Application)
	}
	if len(all.Value.Operations) < len(one.Value.Operations) {
		t.Fatalf("the unfiltered surface (%d) lists fewer operations than the filtered one (%d)",
			len(all.Value.Operations), len(one.Value.Operations))
	}
	// A filter that names no application must not silently answer with every
	// operation: that would present operations of another application as the
	// requested one's.
	none := host.ViewOperationSurface("workspace-1", "no_such_application")
	if !none.OK || none.Value == nil {
		t.Fatalf("unknown application filter=%+v", none)
	}
	if len(none.Value.Operations) != 0 {
		t.Fatalf("an unknown application filter listed %d operations", len(none.Value.Operations))
	}
}

func assertAuthorityLimit(t *testing.T, limits []string, want string) {
	t.Helper()
	for _, limit := range limits {
		if limit == want {
			return
		}
	}
	t.Fatalf("authorityLimits is missing %q: %v", want, limits)
}

// The Studio screen maps control kinds, roles and operation kinds onto widgets.
// The vocabularies it maps are closed lists in assets/operation-form.mjs, and a
// value the Go derivation starts emitting but the screen does not map would
// render as nothing or as the wrong widget. This reads the two sources rather
// than trusting the lists to be kept in step by hand.
//
// CONTROL_KINDS in the screen module covers both what controlFor returns and the
// "detail-set" control the form assigns. That second value is not a controlFor
// return, so the check compares the set difference against the assignment site
// instead of expecting the two lists to be equal.
func TestTheScreenMapsEveryControlTheDerivationEmits(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	formPath := filepath.Join(root, "internal", "operations", "operation_form.go")
	typedControls := controlKindsInGo(t, formPath)
	if len(typedControls) == 0 {
		t.Fatal("no control kind found in the derivation: the reader is broken, not the contract")
	}
	assignedControls := assignedControlKindsInGo(t, formPath)
	mapped := controlKindsInMJS(t, filepath.Join(root, "cmd", "tei-studio", "assets", "operation-form.mjs"))
	for _, control := range typedControls {
		if !mapped[control] {
			t.Errorf("the derivation emits control %q and assets/operation-form.mjs does not list it: the screen has no widget for it", control)
		}
	}
	for _, control := range assignedControls {
		if !mapped[control] {
			t.Errorf("the derivation assigns control %q and assets/operation-form.mjs does not list it", control)
		}
	}
	for control := range mapped {
		if contains(typedControls, control) || contains(assignedControls, control) {
			continue
		}
		t.Errorf("assets/operation-form.mjs lists control %q that the derivation neither returns nor assigns: the mapping claims a widget nothing produces", control)
	}
}

// controlKindsInGo reads the string literals controlFor returns.
func controlKindsInGo(t *testing.T, path string) []string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return matchQuoted(t, body, `(?m)^\s*return\s+"([a-z-]+)"\s*$`)
}

// assignedControlKindsInGo reads the control literals the form assigns outside
// controlFor (the detail set is a set of rows, not a scalar control).
func assignedControlKindsInGo(t *testing.T, path string) []string {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return matchQuoted(t, body, `\.Control\s*=\s*"([a-z-]+)"`)
}

// controlKindsInMJS reads CONTROL_KINDS from the screen's mapping module.
func controlKindsInMJS(t *testing.T, path string) map[string]bool {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, match := range regexp.MustCompile(`(?s)CONTROL_KINDS\s*=\s*Object\.freeze\(\[(.*?)\]\)`).FindAllSubmatch(body, -1) {
		for _, value := range matchQuoted(t, match[1], `"([a-z-]+)"`) {
			out[value] = true
		}
	}
	if len(out) == 0 {
		t.Fatal("CONTROL_KINDS is not readable from assets/operation-form.mjs")
	}
	return out
}

func matchQuoted(t *testing.T, body []byte, pattern string) []string {
	t.Helper()
	seen := map[string]bool{}
	var out []string
	for _, match := range regexp.MustCompile(pattern).FindAllSubmatch(body, -1) {
		value := strings.TrimSpace(string(match[1]))
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func contains(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// The screen classifies an operation by its kind: a kind that declares an effect
// must never be reported as running without a person. That classification is only
// as good as the vocabulary it is written against, and the earlier version of
// OPERATION_KINDS spelled the collection kind "save-collection" while the
// derivation emits "save_collection". The screen would have called a real
// collection save an unknown kind. This reads both sources so the spelling cannot
// drift again.
//
// The derivation names an operation kind in exactly one place: the operationID
// call that builds the ID. Reading that call is what makes the expected set the
// derivation's, not a second list kept beside it.
func TestTheScreenClassifiesEveryOperationKindTheDerivationEmits(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	emitted := operationKindsInGo(t, filepath.Join(root, "internal", "operations"))
	if len(emitted) == 0 {
		t.Fatal("no operation kind found in the derivation: the reader is broken, not the contract")
	}
	mapped := kindsInMJS(t, filepath.Join(root, "cmd", "tei-studio", "assets", "operation-form.mjs"), "OPERATION_KINDS")
	writes := kindsInMJS(t, filepath.Join(root, "cmd", "tei-studio", "assets", "operation-form.mjs"), "WRITE_KINDS")

	for _, kind := range emitted {
		if !mapped[kind] {
			t.Errorf("the derivation emits operation kind %q and OPERATION_KINDS does not list it: the screen would call a real operation unknown", kind)
		}
	}
	for kind := range mapped {
		if !contains(emitted, kind) {
			t.Errorf("OPERATION_KINDS lists %q that the derivation does not emit", kind)
		}
	}
	// A write kind the derivation emits must be classified as a write, and a read
	// kind must not be: the whole point of WRITE_KINDS is the unattended check.
	for kind := range writes {
		if !mapped[kind] {
			t.Errorf("WRITE_KINDS lists %q that OPERATION_KINDS does not", kind)
		}
	}
	for _, kind := range emitted {
		switch kind {
		case "list", "read":
			if writes[kind] {
				t.Errorf("WRITE_KINDS classifies read kind %q as a write", kind)
			}
		default:
			if !writes[kind] {
				t.Errorf("the derivation emits operation kind %q and WRITE_KINDS does not classify it as a write: an effect-declaring operation would be allowed to look unattended", kind)
			}
		}
	}
}

// operationKindsInGo reads the kind literal from every operationID call in the
// operations package.
func operationKindsInGo(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	var out []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") ||
			strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		body, err := os.ReadFile(filepath.Join(dir, entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		for _, kind := range matchQuoted(t, body, `operationID\(app\.ID,\s+"([a-z_]+)"`) {
			if seen[kind] {
				continue
			}
			seen[kind] = true
			out = append(out, kind)
		}
	}
	sort.Strings(out)
	return out
}

// The screen composition has its own closed vocabularies: the shape of a screen,
// the kind of a transition, and the vertical order operations take. They are
// closed lists in assets/operation-form.mjs, and a value the Go composition starts
// emitting but the screen does not map would render as an unknown shape or leave
// an operation unplaced with no reason. This reads both sources.
func TestTheScreenMapsEveryScreenVocabularyTheCompositionEmits(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	goPath := filepath.Join(root, "internal", "operations", "application_screen.go")
	mjsPath := filepath.Join(root, "cmd", "tei-studio", "assets", "operation-form.mjs")

	// The screen shapes are the string returns of screenKind.
	goScreenKinds := screenKindsInGo(t, goPath)
	if len(goScreenKinds) == 0 {
		t.Fatal("no screen kind found in the composition: the reader is broken")
	}
	mappedScreens := kindsInMJS(t, mjsPath, "SCREEN_KINDS")
	for _, kind := range goScreenKinds {
		if !mappedScreens[kind] {
			t.Errorf("the composition emits screen kind %q and SCREEN_KINDS does not list it", kind)
		}
	}
	for kind := range mappedScreens {
		if !contains(goScreenKinds, kind) {
			t.Errorf("SCREEN_KINDS lists %q that the composition does not emit", kind)
		}
	}

	// The transition kinds are the Kind: literals navigationFor sets.
	goTransitions := matchQuoted(t, readFile(t, goPath), `Kind:\s+"(list-to-record|record-to-collection)"`)
	if len(goTransitions) == 0 {
		t.Fatal("no transition kind found in the composition")
	}
	mappedTransitions := kindsInMJS(t, mjsPath, "TRANSITION_KINDS")
	for _, kind := range goTransitions {
		if !mappedTransitions[kind] {
			t.Errorf("the composition emits transition kind %q and TRANSITION_KINDS does not list it", kind)
		}
	}
	for kind := range mappedTransitions {
		if !contains(goTransitions, kind) {
			t.Errorf("TRANSITION_KINDS lists %q that the composition does not emit", kind)
		}
	}

	// The vertical order must be the composition's screenOrder, in the same order:
	// a reordered list would place a screen's operations in an order the
	// composition never stated.
	goOrder := screenOrderInGo(t, goPath)
	mjsOrder := orderedInMJS(t, mjsPath, "SCREEN_ORDER")
	if len(goOrder) == 0 || len(mjsOrder) == 0 {
		t.Fatalf("screen order is not readable from both sources: go=%v js=%v", goOrder, mjsOrder)
	}
	if strings.Join(goOrder, ",") != strings.Join(mjsOrder, ",") {
		t.Fatalf("screen order disagrees: composition %v, screen %v", goOrder, mjsOrder)
	}
	// Every operation kind the surface derives must be placeable, or the screen
	// would report the operation as unplaced with no way to draw it.
	operationsPath := filepath.Join(root, "internal", "operations")
	for _, kind := range operationKindsInGo(t, operationsPath) {
		if !contains(goOrder, kind) {
			t.Errorf("the surface derives operation kind %q and the screen order does not place it", kind)
		}
	}
}

// screenKindsInGo reads the string returns of screenKind. It is limited to that
// function so other string returns in the file are not mistaken for shapes.
func screenKindsInGo(t *testing.T, path string) []string {
	t.Helper()
	body := string(readFile(t, path))
	start := strings.Index(body, "func screenKind(")
	if start < 0 {
		t.Fatal("screenKind is not in application_screen.go")
	}
	end := strings.Index(body[start:], "\nfunc ")
	if end < 0 {
		end = len(body) - start
	}
	return matchQuoted(t, []byte(body[start:start+end]), `return\s+"([a-z-]+)"`)
}

// screenOrderInGo reads the screenOrder literal in declaration order.
func screenOrderInGo(t *testing.T, path string) []string {
	t.Helper()
	body := string(readFile(t, path))
	match := regexp.MustCompile(`(?s)screenOrder\s*=\s*\[\]string\{(.*?)\}`).FindStringSubmatch(body)
	if match == nil {
		t.Fatal("screenOrder is not in application_screen.go")
	}
	// Read the literals in source order: matchQuoted sorts, and the vertical
	// order is exactly what this check must compare.
	var out []string
	for _, sub := range regexp.MustCompile(`"([a-z_]+)"`).FindAllStringSubmatch(match[1], -1) {
		out = append(out, sub[1])
	}
	return out
}

// orderedInMJS reads one frozen list preserving its declared order.
func orderedInMJS(t *testing.T, path, name string) []string {
	t.Helper()
	body := string(readFile(t, path))
	pattern := `(?s)` + regexp.QuoteMeta(name) + `\s*=\s*Object\.freeze\(\[(.*?)\]\)`
	match := regexp.MustCompile(pattern).FindStringSubmatch(body)
	if match == nil {
		t.Fatalf("%s is not readable from assets/operation-form.mjs", name)
	}
	// Read the literals directly in source order: matchQuoted sorts, and a
	// reordered list is exactly what this check must notice.
	var out []string
	for _, sub := range regexp.MustCompile(`"([a-z_]+)"`).FindAllStringSubmatch(match[1], -1) {
		out = append(out, sub[1])
	}
	return out
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// kindsInMJS reads one closed vocabulary list from the screen's mapping module.
func kindsInMJS(t *testing.T, path, name string) map[string]bool {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pattern := `(?s)` + regexp.QuoteMeta(name) + `\s*=\s*Object\.freeze\(\[(.*?)\]\)`
	out := map[string]bool{}
	for _, match := range regexp.MustCompile(pattern).FindAllSubmatch(body, -1) {
		for _, value := range matchQuoted(t, match[1], `"([a-z_-]+)"`) {
			out[value] = true
		}
	}
	if len(out) == 0 {
		t.Fatalf("%s is not readable from assets/operation-form.mjs", name)
	}
	return out
}

func sortedKeys(values map[string]bool) []string {
	out := make([]string, 0, len(values))
	for key := range values {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
