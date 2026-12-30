package command

import (
	"testing"

	"tei/internal/applicationview"
)

func TestTheInputMapStatesThatNoValueWasRead(t *testing.T) {
	const name = "expected_null:sales.order.note"
	if !IsCheckInputName(name) || IsCheckInputName("expected_null:") {
		t.Fatal("the NULL name is not told apart from a write input")
	}
	write, state, _, err := extractCheckInputs(applicationview.CommandPlan{}, map[string]string{"note": "mine", name: ""})
	if value, stated := state["sales.order.note"]; err != nil || !stated || value != nil || len(state) != 1 || len(write) != 1 {
		t.Fatalf("write=%v state=%v err=%v", write, state, err)
	}
	declared := applicationview.CommandPlan{Inputs: []applicationview.CommandPlanInput{{Name: name}}}
	for reason, c := range map[string]struct {
		plan   applicationview.CommandPlan
		inputs map[string]string
	}{
		"carries a value":       {inputs: map[string]string{name: "x"}},
		"names no attribute":    {inputs: map[string]string{"expected_null:": ""}},
		"both a value and NULL": {inputs: map[string]string{name: "", "expected:sales.order.note": "x"}},
		"is a capability input": {plan: declared, inputs: map[string]string{name: ""}},
	} {
		if _, state, _, err := extractCheckInputs(c.plan, c.inputs); err == nil {
			t.Errorf("%s: accepted as %v", reason, state)
		}
	}
}
