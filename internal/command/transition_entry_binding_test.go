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
	from := func(value string) map[string]*string { return map[string]*string{"d.state": &value} }
	for name, tc := range map[string]struct {
		app, capability core.CanonicalID
		fixed           map[core.CanonicalID]string
		expected        map[string]*string
		refused         bool
	}{
		"unbound":             {"app", "cap.cancel", nil, from("a"), true},
		"bound elsewhere":     {"app", "cap.cancel", map[core.CanonicalID]string{"d.state": "other"}, from("a"), true},
		"bound to a target":   {"app", "cap.cancel", map[core.CanonicalID]string{"d.state": "c"}, from("a"), false},
		"bound to the other":  {"app", "cap.cancel", map[core.CanonicalID]string{"d.state": "a"}, from("draft"), false},
		"no transition":       {"app", "cap.rename", nil, nil, false},
		"target only":         {"app", "cap.cancel", map[core.CanonicalID]string{"d.state": "c"}, nil, true},
		"another source":      {"app", "cap.cancel", map[core.CanonicalID]string{"d.state": "c"}, from("draft"), true},
		"another application": {"other", "cap.cancel", nil, nil, true},
	} {
		err := refuseUnboundTransition(world, Request{Application: tc.app, Capability: tc.capability, ExpectedState: tc.expected}, tc.fixed)
		var input *expectedInputError
		if (err != nil) != tc.refused || err != nil && !errors.As(err, &input) {
			t.Errorf("%s: err=%v refused=%v", name, err, tc.refused)
		}
	}
}

func TestTransitionBindingNeedsOneSourceAndTarget(t *testing.T) {
	world := ir.World{Applications: []application.Application{{ID: "app", Patterns: []application.Pattern{
		{ID: "app.first", Capability: "cap.change", Transition: &application.Transition{Attribute: "d.state", From: "one", To: "c"}},
		{ID: "app.second", Capability: "cap.change", Transition: &application.Transition{Attribute: "d.state", From: "two", To: "c"}},
	}}}}
	one := "one"
	request := Request{Application: "app", Capability: "cap.change", ExpectedState: map[string]*string{"d.state": &one}}
	fixed := map[core.CanonicalID]string{"d.state": "c"}
	if err := refuseUnboundTransition(world, request, fixed); err != nil {
		t.Fatalf("the stated source names one of the two transitions: %v", err)
	}
	// Another application may declare the same transition; the request's
	// application says whose is bound.
	world.Applications = append(world.Applications, application.Application{ID: "other", Patterns: []application.Pattern{
		{ID: "other.first", Capability: "cap.change", Transition: &application.Transition{Attribute: "d.state", From: "one", To: "c"}},
	}})
	if err := refuseUnboundTransition(world, request, fixed); err != nil {
		t.Fatalf("the same transition of another application made the binding ambiguous: %v", err)
	}
	request.Application = "third"
	if err := refuseUnboundTransition(world, request, fixed); err == nil {
		t.Fatal("a binding was accepted for an application that declares no such transition")
	}
	request.Application = "app"
	world.Applications[0].Patterns[1].Transition.From = "one"
	var input *expectedInputError
	if err := refuseUnboundTransition(world, request, fixed); err == nil || !errors.As(err, &input) {
		t.Fatalf("two transitions with the same source and target must not pass a binding: %v", err)
	}
}
