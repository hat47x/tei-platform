package goemit_test

import (
	"fmt"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/semantic"
)

func noOverlapInput() goemit.Rule {
	return goemit.Rule{
		Validation: semantic.Validation{
			ID:        "organization.membership.memberships_do_not_overlap",
			Kind:      semantic.ValidationNoOverlap,
			Attribute: "organization.membership.starts_on",
			Compared:  "organization.membership.ends_on",
			Relation:  "organization.membership.periods",
			GroupBy:   "organization.membership.person",
			OpenEnded: true,
		},
		Overlap: &goemit.OverlapBinding{
			Relation:  "organization.membership.periods",
			Start:     "organization.membership.starts_on",
			End:       "organization.membership.ends_on",
			GroupBy:   "organization.membership.person",
			OpenEnded: true,
		},
	}
}

func TestEmitNoOverlap(t *testing.T) {
	rule := noOverlapInput()
	out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	const file = "memberships_do_not_overlap_no_overlap.go"
	if len(out.Trace) != 1 || out.Trace[0].File != file ||
		out.Trace[0].Relation != "organization.membership.periods" || out.Trace[0].Parameter != "read" {
		t.Fatalf("unexpected trace: %+v", out.Trace)
	}
	lines, err := out.TraceLines(goemit.Writer)
	if err != nil || len(lines) != 2 ||
		lines[0].Role != "decision" || lines[0].Symbol != out.Trace[0].Decision ||
		lines[1].Role != "check" || lines[1].Symbol != out.Trace[0].Check {
		t.Fatalf("unexpected trace lines: %+v (%v)", lines, err)
	}
	files := goemittest.Files(out)
	files["overlap_states_test.go"] = fmt.Appendf(nil, `package generated
import "testing"
const (
	starts = %[1]q
	ends = %[2]q
	person = %[3]q
)
func TestNoOverlapStates(t *testing.T) {
	for _, c := range []struct {
		name     string
		rows     []string
		partial  bool
		openEnded bool
		grouped  bool
		want     Result
		reason   string
		about    string
	}{
		{"a person moves to another post the next day", []string{"2026-04-01,2026-04-02,p1", "2026-04-03,2026-04-04,p1"}, false, false, true, Satisfied, "", ""},
		{"two people at the same time", []string{"2026-04-01,2026-04-04,p1", "2026-04-02,2026-04-03,p2"}, false, false, true, Satisfied, "", ""},
		{"one person twice at the same time", []string{"2026-04-01,2026-04-04,p1", "2026-04-02,2026-04-03,p1"}, false, false, true, NotSatisfied, "", ""},
		{"the last day and the first day are the same day", []string{"2026-04-01,2026-04-02,p1", "2026-04-02,2026-04-03,p1"}, false, false, true, NotSatisfied, "", ""},
		{"prices of one item, no grouping", []string{"2026-04-01,2026-04-02,", "2026-04-03,NULL,"}, false, true, false, Satisfied, "", ""},
		{"two open periods of one person", []string{"2026-04-01,NULL,p1", "2026-04-05,NULL,p1"}, false, true, true, NotSatisfied, "", ""},
		{"an overlap seen in a part", []string{"2026-04-01,2026-04-04,p1", "2026-04-02,2026-04-03,p1"}, true, false, true, NotSatisfied, "", ""},
		{"an overlap seen beside an unread row", []string{"2026-04-01,2026-04-04,p1", "?,?,?", "2026-04-02,2026-04-03,p1"}, false, false, true, NotSatisfied, "", ""},
		{"only a part, nothing seen", []string{"2026-04-01,2026-04-02,p1"}, true, false, true, Undecided, "relation-partially-read", starts},
		{"an end that was not read", []string{"2026-04-01,?,p1"}, false, false, true, Undecided, "value-not-fetched", ends},
		{"an end that was not read, or open, alone", []string{"2026-04-01,?,p1"}, false, true, true, Satisfied, "", ""},
		{"an end that was not read, or open, beside a later row", []string{"2026-04-01,?,p1", "2026-04-03,2026-04-04,p1"}, false, true, true, Undecided, "value-not-fetched", ends},
		{"an end that was not read, or open, beside another person", []string{"2026-04-01,?,p1", "2026-04-03,2026-04-04,p2"}, false, true, true, Satisfied, "", ""},
		{"a start that was not read", []string{"?,2026-04-02,p1", "2026-04-05,2026-04-06,p1"}, false, false, true, Undecided, "value-not-fetched", starts},
		{"no end, and the rule does not call it open", []string{"2026-04-01,NULL,p1"}, false, false, true, Undecided, "value-null", ends},
		{"no start", []string{"NULL,2026-04-02,p1"}, false, true, true, Undecided, "value-null", starts},
		{"a person not read, at the same time as another row", []string{"2026-04-01,2026-04-04,?", "2026-04-02,2026-04-03,p1"}, false, false, true, Undecided, "relation-key-not-fetched", person},
		{"a person not read, at another time", []string{"2026-04-01,2026-04-02,?", "2026-04-03,2026-04-04,p1"}, false, false, true, Satisfied, "", ""},
		{"two rows without a person at the same time", []string{"2026-04-01,2026-04-04,NULL", "2026-04-02,2026-04-03,NULL"}, false, false, true, Undecided, "relation-key-null", person},
		{"a row without a person beside a row with one", []string{"2026-04-01,2026-04-04,NULL", "2026-04-02,2026-04-03,p1"}, false, false, true, Satisfied, "", ""},
		{"unread before partial", []string{"2026-04-01,?,p1"}, true, false, true, Undecided, "value-not-fetched", ends},
		{"partial before empty", []string{"2026-04-01,NULL,p1"}, true, false, true, Undecided, "relation-partially-read", starts},
	} {
		rows := make([]PeriodRow, 0, len(c.rows))
		for _, encoded := range c.rows {
			parts := splitPeriod(encoded)
			rows = append(rows, PeriodRow{
				Start: readDate(parts[0], "normalized"),
				End:   readDate(parts[1], "normalized"),
				Group: readGroup(parts[2]),
			})
		}
		coverage := "complete"
		if c.partial {
			coverage = "partial"
		}
		got, reason, about, err := %[4]s(rows, coverage, c.openEnded, c.grouped)
		if err != nil {
			t.Fatalf("%%s: %%v", c.name, err)
		}
		if got != c.want || reason != c.reason || about != c.about {
			t.Fatalf("%%s: got (%%q, %%q, %%q), want (%%q, %%q, %%q)", c.name, got, reason, about, c.want, c.reason, c.about)
		}
	}
}
func splitPeriod(encoded string) []string {
	parts := append([]string{}, splitFields(encoded)...)
	for len(parts) < 3 {
		parts = append(parts, "")
	}
	return parts
}
func readDate(value, state string) RelationDateReading {
	switch value {
	case "?":
		return RelationDateReading{State: "not-fetched"}
	case "NULL":
		return RelationDateReading{State: "null"}
	default:
		return RelationDateReading{State: "present", Day: value}
	}
}
func splitFields(encoded string) []string {
	var parts []string
	start := 0
	for i := 0; i < len(encoded); i++ {
		if encoded[i] == ',' {
			parts = append(parts, encoded[start:i])
			start = i + 1
		}
	}
	return append(parts, encoded[start:])
}

func readGroup(value string) RelationKeyReading {
	switch value {
	case "?":
		return RelationKeyReading{State: "not-fetched"}
	case "NULL", "":
		return RelationKeyReading{State: "null"}
	default:
		return RelationKeyReading{State: "present", Key: value}
	}
}
`, "organization.membership.starts_on", "organization.membership.ends_on", "organization.membership.person", out.Trace[0].Check)
	goemittest.RunGo(t, goemittest.WriteModule(t, files), "test", "-count=1", "./...")
}

func TestEmitRefusesInvalidNoOverlap(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*goemit.Rule)
	}{
		{"wrong kind", func(r *goemit.Rule) { r.Validation.Kind = semantic.ValidationPositive }},
		{"missing relation", func(r *goemit.Rule) { r.Validation.Relation = "" }},
		{"missing binding", func(r *goemit.Rule) { r.Overlap = nil }},
		{"start mismatch", func(r *goemit.Rule) { r.Overlap.Start = "organization.membership.ends_on" }},
		{"end mismatch", func(r *goemit.Rule) { r.Validation.Compared = "organization.membership.starts_on" }},
		{"group mismatch", func(r *goemit.Rule) { r.Validation.GroupBy = "" }},
		{"open mismatch", func(r *goemit.Rule) { r.Validation.OpenEnded = false }},
		{"control character", func(r *goemit.Rule) { r.Validation.Attribute += "\n" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rule := noOverlapInput()
			tc.edit(&rule)
			out := goemit.Emit(goemit.Input{PackageName: "generated", Rules: []goemit.Rule{rule}})
			if len(out.Diagnostics) != 1 || len(out.Files) != 0 || len(out.Trace) != 0 {
				t.Fatalf("expected one diagnostic and no output, got %+v", out)
			}
		})
	}
}
