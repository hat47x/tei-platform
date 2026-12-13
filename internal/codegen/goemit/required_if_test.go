package goemit_test

import (
	"bytes"
	"fmt"
	"go/format"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/semantic"
)

func requiredIfInput() goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        "dispatch.shipment.hold_reason_required",
			Kind:      semantic.ValidationRequiredIf,
			Attribute: "dispatch.shipment.hold_reason",
			Compared:  "dispatch.shipment.held_on",
		},
		AttributeType: "std.text",
		ComparedType:  "std.date",
	}
}

func TestEmitRequiredIf(t *testing.T) {
	rule := requiredIfInput()
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	const file = "hold_reason_required_required_if.go"
	if len(out.Trace) != 1 || out.Trace[0].File != file ||
		out.Trace[0].RequiredIfTrigger != rule.Validation.Compared || out.Trace[0].Parameter != "read" {
		t.Fatalf("unexpected trace: %+v", out.Trace)
	}
	lines, err := out.TraceLines(goemit.Writer)
	if err != nil || len(lines) != 2 ||
		lines[0].Role != "decision" || lines[0].Symbol != out.Trace[0].Decision ||
		lines[1].Role != "check" || lines[1].Symbol != out.Trace[0].Check {
		t.Fatalf("unexpected trace lines: %+v (%v)", lines, err)
	}
	source := out.File(file)
	if formatted, err := format.Source(source); err != nil || !bytes.Equal(source, formatted) {
		t.Fatalf("invalid or unformatted Go: %s (%v)", source, err)
	}
	for _, id := range []string{string(rule.Validation.ID), string(rule.Validation.Attribute), string(rule.Validation.Compared)} {
		if !strings.Contains(string(source), id) {
			t.Errorf("generated comment omits %s", id)
		}
	}
	if out.File("presence_read.go") == nil {
		t.Fatal("required-if did not emit the presence reading helper")
	}
	files := goemittest.Files(out)
	files["required_if_states_test.go"] = fmt.Appendf(nil, `package generated
import "testing"
func TestRequiredIfStates(t *testing.T) {
	answer := func(trigger, required string) Result {
		result, _, err := %[1]s(func(name string) (PresenceReading, error) {
			if name == "dispatch.shipment.held_on" {
				return PresenceReading{State: trigger}, nil
			}
			return PresenceReading{State: required}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	for _, c := range []struct {
		trigger  string
		required string
		want     Result
	}{
		{"present", "present", Satisfied},
		{"present", "null", NotSatisfied},
		{"null", "null", Satisfied},
		{"null", "present", Satisfied},
		{"null", "not-fetched", Satisfied},
		{"not-fetched", "present", Satisfied},
		{"present", "not-fetched", Undecided},
		{"not-fetched", "not-fetched", Undecided},
	} {
		if got := answer(c.trigger, c.required); got != c.want {
			t.Fatalf("trigger=%%s required=%%s: got %%q, want %%q", c.trigger, c.required, got, c.want)
		}
	}
}
`, out.Trace[0].Check)
	goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
}

func TestEmitRefusesInvalidRequiredIf(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*goemit.Rule)
	}{
		{"wrong kind", func(r *goemit.Rule) { r.Validation.Kind = semantic.ValidationPositive }},
		{"missing trigger", func(r *goemit.Rule) { r.Validation.Compared = "" }},
		{"relation rule", func(r *goemit.Rule) { r.Validation.Relation = "dispatch.shipments" }},
		{"input assignment", func(r *goemit.Rule) {
			r.Validation.Inputs = []semantic.ValidationInputAssignment{{Name: "value", Value: string(r.Validation.Attribute)}}
		}},
		{"missing compared type", func(r *goemit.Rule) { r.ComparedType = "" }},
		{"control character", func(r *goemit.Rule) { r.Validation.Attribute += "\n" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := requiredIfInput()
			tc.edit(&rule)
			out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
			// The first diagnostic is the shape refusal for a bad required-if;
			// a wrong kind can also be refused for the Attribute type the
			// caller supplied, so the test asks for a refusal and no output.
			if len(out.Diagnostics) != 1 || len(out.Files) != 0 || len(out.Trace) != 0 {
				t.Fatalf("expected invalid rule shape and no output, got %+v", out)
			}
		})
	}
}
