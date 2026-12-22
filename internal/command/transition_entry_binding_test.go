package command

import (
	"errors"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/ir"
)

func TestAnEntryThatBindsNoDeclaredTransitionCannotWrite(t *testing.T) {
	world := ir.World{Applications: []application.Application{{ID: "app", Patterns: []application.Pattern{
		{ID: "app.cancel", Capability: "cap.cancel", Transition: &application.Transition{Attribute: "d.state", From: "a", To: "c"}},
		{ID: "app.approve", Capability: "cap.cancel", Transition: &application.Transition{Attribute: "d.state", From: "draft", To: "a"}},
		{ID: "app.rename", Capability: "cap.rename"},
	}}}}
	for name, tc := range map[string]struct {
		app, capability core.CanonicalID
		fixed           map[core.CanonicalID]string
		refused         bool
	}{
		"unbound":             {"app", "cap.cancel", nil, true},
		"bound elsewhere":     {"app", "cap.cancel", map[core.CanonicalID]string{"d.state": "other"}, true},
		"bound to a target":   {"app", "cap.cancel", map[core.CanonicalID]string{"d.state": "c"}, false},
		"bound to the other":  {"app", "cap.cancel", map[core.CanonicalID]string{"d.state": "a"}, false},
		"no transition":       {"app", "cap.rename", nil, false},
		"another application": {"other", "cap.cancel", nil, false},
	} {
		err := refuseUnboundTransition(world, Request{Application: tc.app, Capability: tc.capability}, tc.fixed)
		var input *expectedInputError
		if (err != nil) != tc.refused || err != nil && !errors.As(err, &input) {
			t.Errorf("%s: err=%v refused=%v", name, err, tc.refused)
		}
	}
}

func TestTransitionBindingRefusesAnAmbiguousSameTargetTransition(t *testing.T) {
	world := ir.World{Applications: []application.Application{{ID: "app", Patterns: []application.Pattern{
		{ID: "app.first", Capability: "cap.change", Transition: &application.Transition{Attribute: "d.state", From: "one", To: "c"}},
		{ID: "app.second", Capability: "cap.change", Transition: &application.Transition{Attribute: "d.state", From: "two", To: "c"}},
	}}}}
	err := refuseUnboundTransition(world, Request{Application: "app", Capability: "cap.change"},
		map[core.CanonicalID]string{"d.state": "c"})
	var input *expectedInputError
	if err == nil || !errors.As(err, &input) {
		t.Fatalf("two transitions sharing capability and target must not pass a binding: %v", err)
	}
	// A transition in another application with the same capability does not
	// govern a request for this application.
	world.Applications = append(world.Applications, application.Application{ID: "other", Patterns: []application.Pattern{
		{ID: "other.cancel", Capability: "cap.other", Transition: &application.Transition{Attribute: "d.state", From: "one", To: "c"}},
	}})
	if err := refuseUnboundTransition(world, Request{Application: "app", Capability: "cap.other"}, nil); err != nil {
		t.Fatalf("another application's transition was counted for this application: %v", err)
	}
}
