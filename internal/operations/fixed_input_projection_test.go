package operations

import (
	"sort"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
)

// TestTransitionFixedInputIsReadOnlyInFormAndDialogue pins that the form and
// dialogue projections do not offer a transition's server-fixed state as a
// caller choice. The field remains visible so a screen can show the declared
// target, but it is read-only and names the value the server binds.
func TestTransitionFixedInputIsReadOnlyInFormAndDialogue(t *testing.T) {
	world := outcomeNamedActionOperationWorld()
	for id, want := range map[string]string{
		"order_entry.approve_order": "T",
		"order_entry.cancel_order":  "F",
	} {
		form, err := BuildOperationForm(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("form %s: %v", id, err)
		}
		if len(form.FixedInputs) != 1 ||
			form.FixedInputs[0].Name != "status" ||
			form.FixedInputs[0].Attribute != "sales.order.status" ||
			form.FixedInputs[0].Value != want {
			t.Fatalf("form %s fixed inputs=%+v", id, form.FixedInputs)
		}
		status := formFieldOf(t, form, "status")
		if !status.ReadOnly || status.FixedValue != want {
			t.Fatalf("form %s offers the fixed state as an editable field: readOnly=%t fixedValue=%q",
				id, status.ReadOnly, status.FixedValue)
		}
		key := formFieldOf(t, form, "order_id")
		if key.FixedValue != "" {
			t.Fatalf("form %s marked the business key as server-fixed: %+v", id, key)
		}

		channel, err := BuildDialogueChannel(world, "order_entry", core.CanonicalID(id))
		if err != nil {
			t.Fatalf("dialogue %s: %v", id, err)
		}
		if len(channel.FixedInputs) != 1 || channel.FixedInputs[0].Value != want {
			t.Fatalf("dialogue %s fixed inputs=%+v", id, channel.FixedInputs)
		}
		slot := dialogueSlotOf(t, channel, "status")
		if !slot.ReadOnly || slot.FixedValue != want {
			t.Fatalf("dialogue %s asks for the fixed state as a caller choice: readOnly=%t fixedValue=%q",
				id, slot.ReadOnly, slot.FixedValue)
		}
		if strings.Contains(slot.Prompt, "選ぶ") || !strings.Contains(slot.Prompt, want) {
			t.Fatalf("dialogue %s prompt still asks the caller to choose: %q", id, slot.Prompt)
		}
		binding, err := BuildDialogueBinding(channel, "status", want)
		if err != nil {
			t.Fatalf("dialogue %s binding: %v", id, err)
		}
		if binding.Accepted {
			t.Fatalf("dialogue %s accepted the server-fixed state as a caller input: %+v", id, binding)
		}
	}
}

func TestFixedInputMarkingLeavesOrdinaryUpdateAndMutableFieldsEditable(t *testing.T) {
	world := outcomeNamedActionMixedWorld()
	form, err := BuildOperationForm(world, "order_entry", "order_entry.approve_order")
	if err != nil {
		t.Fatalf("mixed transition form: %v", err)
	}
	if len(form.FixedInputs) != 1 || form.FixedInputs[0].Value != "T" {
		t.Fatalf("mixed transition form fixed inputs=%+v", form.FixedInputs)
	}
	memo := formFieldOf(t, form, "memo")
	if memo.ReadOnly || memo.FixedValue != "" {
		t.Fatalf("a client-mutable memo became fixed: %+v", memo)
	}
	status := formFieldOf(t, form, "status")
	if !status.ReadOnly || status.FixedValue != "T" {
		t.Fatalf("mixed transition status must stay read-only: %+v", status)
	}

	ordinary, err := BuildOperationForm(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("ordinary update form: %v", err)
	}
	if len(ordinary.FixedInputs) != 0 {
		t.Fatalf("ordinary update acquired fixed inputs: %+v", ordinary.FixedInputs)
	}
	for _, name := range []core.LocalName{"memo", "status"} {
		field := formFieldOf(t, ordinary, name)
		if field.ReadOnly || field.FixedValue != "" {
			t.Fatalf("ordinary update field %s must remain a client choice: %+v", name, field)
		}
	}
	channel, err := BuildDialogueChannel(world, "order_entry", "order_entry.update.sales.order")
	if err != nil {
		t.Fatalf("ordinary update dialogue: %v", err)
	}
	if len(channel.FixedInputs) != 0 {
		t.Fatalf("ordinary update dialogue acquired fixed inputs: %+v", channel.FixedInputs)
	}
	slot := dialogueSlotOf(t, channel, "status")
	if slot.ReadOnly || slot.FixedValue != "" {
		t.Fatalf("ordinary update dialogue slot became read-only: %+v", slot)
	}
}

// TestFixedInputProjectionsAgreeOnCallerChoices compares every operations
// projection of the same operation: the contract's update scope and fixed
// inputs, the closed API request schema, the form, the dialogue channel and
// DeclaredUpdate. The caller-choice set is the same in all of them; a
// transition's fixed state is never in it, while ordinary update fields are.
func TestFixedInputProjectionsAgreeOnCallerChoices(t *testing.T) {
	type testCase struct {
		world  ir.World
		op     string
		choice []string
		fixed  []string
	}
	cases := []testCase{
		{outcomeNamedActionVersionedWorld(), "order_entry.approve_order", nil, []string{"status=sales.order.status=T"}},
		{outcomeNamedActionVersionedWorld(), "order_entry.cancel_order", nil, []string{"status=sales.order.status=F"}},
		{outcomeNamedActionVersionedWorld(), "order_entry.update.sales.order", []string{"status"}, nil},
		{outcomeNamedActionMixedWorld(), "order_entry.approve_order", []string{"memo"}, []string{"status=sales.order.status=T"}},
		{outcomeNamedActionMixedWorld(), "order_entry.update.sales.order", []string{"memo", "status"}, nil},
	}
	for _, tc := range cases {
		contract, err := BuildOperationContract(tc.world, "order_entry", core.CanonicalID(tc.op))
		if err != nil {
			t.Fatalf("contract %s: %v", tc.op, err)
		}
		api, err := BuildOperationAPI(tc.world, "order_entry", core.CanonicalID(tc.op))
		if err != nil {
			t.Fatalf("api %s: %v", tc.op, err)
		}
		form, err := BuildOperationForm(tc.world, "order_entry", core.CanonicalID(tc.op))
		if err != nil {
			t.Fatalf("form %s: %v", tc.op, err)
		}
		channel, err := BuildDialogueChannel(tc.world, "order_entry", core.CanonicalID(tc.op))
		if err != nil {
			t.Fatalf("dialogue %s: %v", tc.op, err)
		}
		update, err := DeriveDeclaredUpdate(tc.world, "order_entry", core.CanonicalID(tc.op))
		if err != nil {
			t.Fatalf("declared update %s: %v", tc.op, err)
		}

		apiChoices := apiCallerChoiceNames(t, api, tc.op)
		formChoices := formCallerChoiceNames(form)
		slotChoices := dialogueCallerChoiceNames(channel)
		mutableChoices := mapKeys(update.Mutable)
		for name, got := range map[string][]string{
			"contract choice complement": contractCallerChoiceNames(contract),
			"api request":                apiChoices,
			"form fields":                formChoices,
			"dialogue slots":             slotChoices,
			"declared update Mutable":    mutableChoices,
		} {
			if strings.Join(got, ",") != strings.Join(tc.choice, ",") {
				t.Fatalf("%s %s: %v=%v, want %v", tc.op, name, got, got, tc.choice)
			}
		}
		gotFixed := fixedInputKinds(contract.FixedInputs)
		for name, got := range map[string][]string{
			"form FixedInputs":     fixedInputKinds(form.FixedInputs),
			"dialogue FixedInputs": fixedInputKinds(channel.FixedInputs),
			"declared FixedInputs": fixedInputKinds(update.FixedInputs),
		} {
			if strings.Join(got, ",") != strings.Join(tc.fixed, ",") {
				t.Fatalf("%s %s: %v=%v, want %v", tc.op, name, got, got, tc.fixed)
			}
		}
		if got := strings.Join(gotFixed, ","); got != strings.Join(tc.fixed, ",") {
			t.Fatalf("%s contract FixedInputs=%v, want %v", tc.op, gotFixed, tc.fixed)
		}
	}
}

func contractCallerChoiceNames(contract OperationContract) []string {
	if contract.UpdateScope == nil || !contract.UpdateScope.Derived {
		return nil
	}
	fixed := map[core.CanonicalID]bool{}
	for _, input := range contract.FixedInputs {
		fixed[input.Attribute] = true
	}
	names := make([]string, 0)
	for _, attribute := range contract.UpdateScope.Attributes {
		if fixed[attribute] {
			continue
		}
		names = append(names, localPart(string(attribute)))
	}
	sort.Strings(names)
	return names
}

func apiCallerChoiceNames(t *testing.T, api OperationAPI, operation string) []string {
	t.Helper()
	keyed := map[string]bool{}
	for _, name := range api.XTeiOperation.BusinessKey {
		keyed[string(name)] = true
	}
	reserved := map[string]bool{
		DeclaredUpdateExpectedField:          true,
		DeclaredUpdateExpectedVersionField:   true,
		DeclaredUpdateWorkspaceRevisionField: true,
	}
	names := make([]string, 0)
	for name := range schemaProperties(t, api, operation+"Input") {
		if keyed[name] || reserved[name] {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func formCallerChoiceNames(form OperationForm) []string {
	names := make([]string, 0)
	for _, field := range form.Fields {
		if field.ReadOnly || field.Key || field.FixedValue != "" {
			continue
		}
		names = append(names, string(field.Name))
	}
	sort.Strings(names)
	return names
}

func dialogueCallerChoiceNames(channel DialogueChannel) []string {
	names := make([]string, 0)
	for _, slot := range channel.Slots {
		if slot.ReadOnly || slot.Key || slot.FixedValue != "" {
			continue
		}
		names = append(names, slot.Name)
	}
	sort.Strings(names)
	return names
}

func fixedInputKinds(inputs []FixedInput) []string {
	out := make([]string, 0, len(inputs))
	for _, input := range inputs {
		out = append(out, string(input.Name)+"="+string(input.Attribute)+"="+input.Value)
	}
	sort.Strings(out)
	return out
}

func localPart(id string) string {
	if i := strings.LastIndex(id, "."); i >= 0 {
		return id[i+1:]
	}
	return id
}

func mapKeys[V any](values map[string]V) []string {
	out := make([]string, 0, len(values))
	for key := range values {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}
