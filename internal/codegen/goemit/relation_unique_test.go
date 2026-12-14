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

func relationUniqueInput() goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        "sales.order.lines.line_number_unique",
			Kind:      semantic.ValidationRelationUnique,
			Attribute: "sales.order_line.line_number",
			Relation:  "sales.order.lines",
		},
		AttributeType: "std.integer",
		Relation: &goemit.RelationBinding{
			Relation:     "sales.order.lines",
			KeyAttribute: "sales.order_line.line_number",
		},
	}
}

func TestEmitRelationUnique(t *testing.T) {
	rule := relationUniqueInput()
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	const file = "line_number_unique_relation_unique.go"
	if len(out.Trace) != 1 || out.Trace[0].File != file ||
		out.Trace[0].Relation != "sales.order.lines" || out.Trace[0].Parameter != "read" {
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
	if out.File("relation_unique_read.go") == nil {
		t.Fatal("relation-unique did not emit the key reading type")
	}
	files := goemittest.Files(out)
	files["relation_unique_states_test.go"] = fmt.Appendf(nil, `package generated
import "testing"
func TestRelationUniqueStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		rows     []string
		partial  bool
		want     Result
		reason   string
	}{
		{"all rows read, all keys differ", []string{"1", "2", "3"}, false, Satisfied, ""},
		{"no rows", nil, false, Satisfied, ""},
		{"one empty row among keys", []string{"1", "NULL", "2"}, false, Satisfied, ""},
		{"a duplicate that was seen", []string{"1", "2", "1"}, false, NotSatisfied, ""},
		{"a duplicate seen in a part", []string{"1", "1"}, true, NotSatisfied, ""},
		{"a duplicate seen beside unread and empty rows", []string{"1", "?", "NULL", "NULL", "1"}, true, NotSatisfied, ""},
		{"a key that was not read", []string{"1", "?"}, false, Undecided, "relation-key-not-fetched"},
		{"only a part of the rows", []string{"1", "2"}, true, Undecided, "relation-partially-read"},
		{"no rows in the part that was read", nil, true, Undecided, "relation-partially-read"},
		{"two empty rows", []string{"NULL", "1", "NULL"}, false, Undecided, "relation-key-null"},
		{"the only row has an unread key", []string{"?"}, false, Satisfied, ""},
		{"the only row read has an unread key", []string{"?"}, true, Undecided, "relation-partially-read"},
		{"unread key before partial", []string{"1", "?"}, true, Undecided, "relation-key-not-fetched"},
		{"unread key before empty rows", []string{"NULL", "NULL", "?"}, false, Undecided, "relation-key-not-fetched"},
		{"partial before empty rows", []string{"NULL", "NULL"}, true, Undecided, "relation-partially-read"},
	} {
		coverage := "complete"
		if c.partial {
			coverage = "partial"
		}
		keys := make([]RelationKeyReading, 0, len(c.rows))
		for _, row := range c.rows {
			switch row {
			case "NULL":
				keys = append(keys, RelationKeyReading{State: "null"})
			case "?":
				keys = append(keys, RelationKeyReading{State: "not-fetched"})
			default:
				keys = append(keys, RelationKeyReading{State: "present", Key: row})
			}
		}
		got, reason, err := %[1]s(keys, coverage)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason {
			t.Fatalf("%%s: got (%%q, %%q), want (%%q, %%q)", c.name, got, reason, c.want, c.reason)
		}
	}
}
`, out.Trace[0].Check)
	goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
}

func TestEmitRefusesInvalidRelationUnique(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*goemit.Rule)
	}{
		{"wrong kind", func(r *goemit.Rule) { r.Validation.Kind = semantic.ValidationPositive }},
		{"missing relation", func(r *goemit.Rule) { r.Validation.Relation = "" }},
		{"missing binding", func(r *goemit.Rule) { r.Relation = nil }},
		{"compared attribute", func(r *goemit.Rule) { r.Validation.Compared = "sales.order_line.quantity" }},
		{"inputs", func(r *goemit.Rule) {
			r.Validation.Inputs = []semantic.ValidationInputAssignment{{Name: "value", Value: string(r.Validation.Attribute)}}
		}},
		{"relation mismatch", func(r *goemit.Rule) { r.Relation.Relation = "sales.order" }},
		{"key mismatch", func(r *goemit.Rule) { r.Relation.KeyAttribute = "sales.order_line.quantity" }},
		{"control character", func(r *goemit.Rule) { r.Validation.Attribute += "\n" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := relationUniqueInput()
			tc.edit(&rule)
			out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
			if len(out.Diagnostics) != 1 || len(out.Files) != 0 || len(out.Trace) != 0 {
				t.Fatalf("expected one diagnostic and no output, got %+v", out)
			}
			if tc.name == "relation mismatch" || tc.name == "key mismatch" {
				if !strings.Contains(out.Diagnostics[0].Message, "does not match") {
					t.Fatalf("unexpected refusal: %s", out.Diagnostics[0].Message)
				}
			}
		})
	}
}
