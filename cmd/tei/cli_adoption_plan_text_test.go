package main

import (
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"

	"tei/internal/adoption"
)

// The adoption plan is a large JSON report. A person adopting an existing
// database needs four facts from it: which tables are covered, which state each
// is in, what the smallest next step is, and whether the work is finished. The
// text form states those facts, one line per object, and keeps the JSON for
// machines. It must not invent a state the JSON does not carry.
func TestAdoptionPlanTextStatesTheSameFactsAsTheJSON(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedCustomersTable)

	var jsonOut bytes.Buffer
	if code, err := adoptionPlanJSON(&jsonOut, root, pathList{observed}, "", "", "", 0); err != nil || code != 0 {
		t.Fatalf("json: code=%d err=%v body=%s", code, err, jsonOut.String())
	}
	var envelope struct {
		OK     bool          `json:"ok"`
		Result adoption.Plan `json:"result"`
	}
	if err := json.Unmarshal(jsonOut.Bytes(), &envelope); err != nil {
		t.Fatalf("json: %v", err)
	}

	var textOut bytes.Buffer
	code, err := adoptionPlan(&textOut, root, pathList{observed}, "", "tables", "", "text", 0)
	if err != nil || code != 0 {
		t.Fatalf("text: code=%d err=%v body=%s", code, err, textOut.String())
	}
	body := textOut.String()
	// The text invocation must not dress as an envelope: a caller that asks for
	// text and receives JSON would parse human output as data.
	if strings.HasPrefix(strings.TrimSpace(body), "{") {
		t.Fatalf("the text invocation answered JSON: %s", body)
	}
	for _, want := range []string{
		"database sales_core",
		"public.customers",
		string(adoption.CoverageModelled),
		"next=none",
		"data=sales.customers",
		"tables=1",
		"modelled=1",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("the text form does not state %q:\n%s", want, body)
		}
	}
	// Every table the JSON reports must appear, so a summary cannot hide a row.
	for _, table := range envelope.Result.Tables {
		if !strings.Contains(body, table.Table) {
			t.Fatalf("the text form omits the table %s:\n%s", table.Table, body)
		}
	}
}

// The three aspects a person reads while adopting get a text form. The others
// stay JSON-only, and asking for text on one of them is refused with a message
// that names the supported aspects: silently answering JSON to a text caller is
// the failure this refusal prevents.
func TestAdoptionPlanTextRefusesUnsupportedAspects(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedCustomersTable)
	cases := []struct {
		name     string
		aspect   string
		previous string
		want     string
	}{
		{name: "stages stay JSON", aspect: "stages", want: "tables, relations, next-actions"},
		{name: "model-candidate stays JSON", aspect: "model-candidate", want: "tables, relations, next-actions"},
		{name: "progress stays JSON", aspect: "progress", previous: observed, want: "tables, relations, next-actions"},
		{
			// The overview reads several snapshots and answers JSON; text is
			// refused before it loads them, so the refusal states why.
			name: "overview stays JSON", aspect: "overview", want: "overview answers JSON only",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			code, err := adoptionPlan(&out, root, pathList{observed}, tc.previous, tc.aspect, "", "text", 0)
			if err != nil {
				t.Fatalf("err=%v", err)
			}
			if code != 2 {
				t.Fatalf("code=%d, want 2 (body=%s)", code, out.String())
			}
			var envelope cliResultEnvelope
			if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
				t.Fatalf("the refusal is not the shared error envelope: %v: %s", err, out.String())
			}
			if envelope.Error == nil || !strings.Contains(envelope.Error.Message, tc.want) {
				t.Fatalf("the refusal does not state %q: %s", tc.want, out.String())
			}
		})
	}
}

// An unknown format is an argument error, not a silent fallback to JSON.
func TestAdoptionPlanRefusesAnUnknownFormat(t *testing.T) {
	root := writeAdoptionWorkspace(t)
	observed := writeObservedSnapshot(t, observedCustomersTable)
	var out bytes.Buffer
	code, err := adoptionPlan(&out, root, pathList{observed}, "", "tables", "", "markdown", 0)
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	if code != 2 {
		t.Fatalf("code=%d, want 2: %s", code, out.String())
	}
	var envelope cliResultEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("not the shared error envelope: %v: %s", err, out.String())
	}
	if envelope.Error == nil || !strings.Contains(envelope.Error.Message, "json or text") {
		t.Fatalf("the refusal does not name the accepted formats: %s", out.String())
	}
}

// A relation row and a next-action row carry what the text form prints. The
// fixtures below are the report values themselves, so the renderer is pinned to
// the same structs the JSON uses rather than to a copy of their strings.
func TestAdoptionPlanTextRendersRelationAndNextActionRows(t *testing.T) {
	relations := adoption.RelationPlan{
		Database: "sales_core",
		Relations: []adoption.RelationAdoption{{
			Name:             "order_lines_customer_fk",
			FromTable:        "public.order_lines",
			ToTable:          "public.customers",
			FromColumns:      []string{"order_id"},
			ToColumns:        []string{"customer_id"},
			State:            adoption.RelationCandidateOnly,
			NextStep:         adoption.RelationStepDeclareAndStore,
			ObservedOnDelete: "no-action",
		}},
		Totals: adoption.RelationTotals{Relations: 1, CandidateOnly: 1},
	}
	var out bytes.Buffer
	if err := writeAdoptionRelationText(&out, relations); err != nil {
		t.Fatalf("relations: %v", err)
	}
	for _, want := range []string{
		"database sales_core",
		"public.order_lines(order_id) -> public.customers(customer_id)",
		string(adoption.RelationCandidateOnly),
		"next=declare-and-store",
		"onDelete=no-action",
		"declared=none",
		"relations=1",
		"candidate-only=1",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("relations text does not state %q:\n%s", want, out.String())
		}
	}

	report := adoption.NextActionsReport{
		Database: "sales_core",
		Actions: []adoption.NextAction{{
			Object:   "public.audit_log",
			Aspect:   "tables",
			Stage:    "expand",
			Coverage: string(adoption.CoverageCandidateOnly),
			Action:   adoption.ActionAuthor,
			Owner:    []adoption.OwnerHandoff{{Command: "tei adoption-plan -aspect model-candidate"}},
			Reasons:  []string{"the-gate-is-closed-by-an-authored-declaration"},
		}},
		Totals: adoption.NextActionTotals{Actions: 1, Author: 1},
	}
	out.Reset()
	if err := writeAdoptionNextActionsText(&out, report); err != nil {
		t.Fatalf("next-actions: %v", err)
	}
	for _, want := range []string{
		"database sales_core",
		"public.audit_log",
		"action=author",
		"owner: tei adoption-plan -aspect model-candidate",
		"actions=1",
		"author=1",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("next-actions text does not state %q:\n%s", want, out.String())
		}
	}
}

// The text form names the surface the next step goes to, and only that one:
// a summary that lists every alternative surface is no longer a one-line
// summary, and a step printed without its owner sends the reader looking it up.
func TestAdoptionPlanTextNamesTheOwnerSurfaceOfANextStep(t *testing.T) {
	var out bytes.Buffer
	writeAdoptionTextOwners(&out, []adoption.OwnerHandoff{
		{Command: "tei adoption-plan -aspect model-candidate", Followable: true},
		{Command: "tei db-introspect", Followable: true},
		{Command: "tei three-element rea-intake", Followable: true},
	})
	if got, want := out.String(), "  owner: tei adoption-plan -aspect model-candidate\n  more surfaces: 2 (see the JSON or -aspect next-actions)\n"; got != want {
		t.Fatalf("owner line=%q, want %q", got, want)
	}

	// A surface that needs another command first states that command, so the
	// reader does not run a command that cannot work alone.
	out.Reset()
	writeAdoptionTextOwners(&out, []adoption.OwnerHandoff{{
		Command:      "tei knowledge-data-design-candidate-review",
		Followable:   false,
		Prerequisite: &adoption.HandoffPrerequisite{Command: "tei knowledge-context", Produces: "-data-design-candidate-fingerprint"},
	}})
	want := "  owner: tei knowledge-data-design-candidate-review  (first: tei knowledge-context, which produces -data-design-candidate-fingerprint)\n"
	if got := out.String(); got != want {
		t.Fatalf("owner line=%q, want %q", got, want)
	}

	// An empty owner list prints nothing: a step that this package hands nowhere
	// must not look like a step with an owner.
	out.Reset()
	writeAdoptionTextOwners(&out, nil)
	if out.String() != "" {
		t.Fatalf("an empty owner list printed %q", out.String())
	}
}

// At scale, every table can carry the same candidate diagnostics. Printing that
// line under every row turns a forty-table report into eighty lines of the same
// sentence and buries the rows. The summary is stated once when it is uniform,
// and each table keeps its own diagnostics when they differ.
func TestAdoptionPlanTextStatesUniformDiagnosticsOnce(t *testing.T) {
	makeTable := func(name string, diagnostics []string) adoption.TableAdoption {
		return adoption.TableAdoption{
			Table: name, State: adoption.CoverageCandidateOnly, NextStep: adoption.StepModelTable,
			CandidateDiagnostics: diagnostics,
		}
	}
	plan := adoption.Plan{
		Database: "sales_core",
		Tables: []adoption.TableAdoption{
			makeTable("public.t01", []string{"physical-pk-requires-owner-acceptance"}),
			makeTable("public.t02", []string{"physical-pk-requires-owner-acceptance"}),
			makeTable("public.t03", []string{"physical-pk-requires-owner-acceptance"}),
		},
		Totals: adoption.PlanTotals{Tables: 3, CandidateOnly: 3},
	}
	var out bytes.Buffer
	if err := writeAdoptionTablesText(&out, plan); err != nil {
		t.Fatalf("uniform: %v", err)
	}
	if strings.Count(out.String(), "physical-pk-requires-owner-acceptance") != 1 {
		t.Fatalf("the uniform diagnostic is repeated:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "candidate diagnostics (all 3 tables): physical-pk-requires-owner-acceptance") {
		t.Fatalf("the uniform diagnostic is not summarised once:\n%s", out.String())
	}

	// The diagnostics differ, so each table must state its own.
	plan.Tables[2].CandidateDiagnostics = []string{"no-candidate-key"}
	out.Reset()
	if err := writeAdoptionTablesText(&out, plan); err != nil {
		t.Fatalf("mixed: %v", err)
	}
	if !strings.Contains(out.String(), "  candidate diagnostics: physical-pk-requires-owner-acceptance") ||
		!strings.Contains(out.String(), "  candidate diagnostics: no-candidate-key") {
		t.Fatalf("a table lost its own diagnostics:\n%s", out.String())
	}
	if strings.Contains(out.String(), "(all 3 tables)") {
		t.Fatalf("a mixed report still summarised as uniform:\n%s", out.String())
	}

	// One table differs only by having no diagnostics: that is not uniform either.
	plan.Tables[1].CandidateDiagnostics = nil
	out.Reset()
	if err := writeAdoptionTablesText(&out, plan); err != nil {
		t.Fatalf("one-empty: %v", err)
	}
	if strings.Contains(out.String(), "(all 3 tables)") {
		t.Fatalf("a report with one empty row was summarised as uniform:\n%s", out.String())
	}
}

// At scale the same owner surface and the same reason line repeat for every
// object, and one copy per object buries the rows. They are stated once when
// every object states the same block; a mixed report keeps each object's own
// block, because a summary would then describe something the report does not say.
func TestAdoptionPlanTextStatesUniformOwnerAndReasonBlocksOnce(t *testing.T) {
	owner := []adoption.OwnerHandoff{{Command: "tei db-introspect", Followable: true}}
	tables := []adoption.TableAdoption{
		{Table: "public.t01", State: adoption.CoverageCandidateOnly, NextStep: adoption.StepModelTable,
			CandidateDiagnostics: []string{"physical-pk-requires-owner-acceptance"}, Owner: owner},
		{Table: "public.t02", State: adoption.CoverageCandidateOnly, NextStep: adoption.StepModelTable,
			CandidateDiagnostics: []string{"physical-pk-requires-owner-acceptance"}, Owner: owner},
		{Table: "public.t03", State: adoption.CoverageCandidateOnly, NextStep: adoption.StepModelTable,
			CandidateDiagnostics: []string{"physical-pk-requires-owner-acceptance"}, Owner: owner},
	}
	plan := adoption.Plan{Database: "sales_core", Tables: tables,
		Totals: adoption.PlanTotals{Tables: 3, CandidateOnly: 3}}
	var out bytes.Buffer
	if err := writeAdoptionTablesText(&out, plan); err != nil {
		t.Fatalf("tables: %v", err)
	}
	if strings.Count(out.String(), "  owner: tei db-introspect") != 1 {
		t.Fatalf("the uniform owner line is repeated:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "owner (all 3 tables with a next step):") {
		t.Fatalf("the uniform owner block is not summarised:\n%s", out.String())
	}

	// Mixed owners: each table states its own surface again.
	plan.Tables[2].Owner = []adoption.OwnerHandoff{{Command: "tei adoption-plan -aspect model-candidate", Followable: true}}
	out.Reset()
	if err := writeAdoptionTablesText(&out, plan); err != nil {
		t.Fatalf("tables mixed: %v", err)
	}
	if strings.Contains(out.String(), "(all 3 tables with a next step)") ||
		!strings.Contains(out.String(), "  owner: tei db-introspect") ||
		!strings.Contains(out.String(), "  owner: tei adoption-plan -aspect model-candidate") {
		t.Fatalf("a mixed owner block was summarised or lost:\n%s", out.String())
	}

	reasons := []string{"the-gate-is-closed-by-an-authored-declaration"}
	actions := []adoption.NextAction{
		{Object: "public.t01", Aspect: "tables", Coverage: "candidate-only", Stage: "expand",
			Action: adoption.ActionAuthor, Gate: "accepted-data-and-mapping", Owner: owner, Reasons: reasons},
		{Object: "public.t02", Aspect: "tables", Coverage: "candidate-only", Stage: "expand",
			Action: adoption.ActionAuthor, Gate: "accepted-data-and-mapping", Owner: owner, Reasons: reasons},
		{Object: "public.t03", Aspect: "tables", Coverage: "candidate-only", Stage: "expand",
			Action: adoption.ActionAuthor, Gate: "accepted-data-and-mapping", Owner: owner, Reasons: reasons},
	}
	report := adoption.NextActionsReport{Database: "sales_core", Actions: actions,
		Totals: adoption.NextActionTotals{Actions: 3, Author: 3}}
	out.Reset()
	if err := writeAdoptionNextActionsText(&out, report); err != nil {
		t.Fatalf("next-actions: %v", err)
	}
	for _, want := range []string{
		"owner (all 3 actions with an owner):",
		"why (all 3 actions with a reason):",
	} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("next-actions does not state %q:\n%s", want, out.String())
		}
	}
	if strings.Count(out.String(), "  owner: tei db-introspect") != 1 ||
		strings.Count(out.String(), "  why: the-gate-is-closed-by-an-authored-declaration") != 1 {
		t.Fatalf("a uniform block is repeated per action:\n%s", out.String())
	}

	// Mixed reasons: every action states its own reason again.
	report.Actions[2].Reasons = []string{"mapping-complete-but-no-accepted-business-key"}
	out.Reset()
	if err := writeAdoptionNextActionsText(&out, report); err != nil {
		t.Fatalf("next-actions mixed: %v", err)
	}
	if strings.Contains(out.String(), "why (all 3 actions with a reason):") {
		t.Fatalf("mixed reasons were summarised:\n%s", out.String())
	}
	if !strings.Contains(out.String(), "  why: the-gate-is-closed-by-an-authored-declaration") ||
		!strings.Contains(out.String(), "  why: mapping-complete-but-no-accepted-business-key") {
		t.Fatalf("a mixed reason line was lost:\n%s", out.String())
	}
}

// A finished object states a reason and names no owner. The summary must count
// what it summarises, so a report without any owner must not mention one.
func TestAdoptionNextActionsTextDoesNotCountOwnersThatAreNotThere(t *testing.T) {
	report := adoption.NextActionsReport{Database: "sales_core",
		Actions: []adoption.NextAction{
			{Object: "public.t01", Action: adoption.ActionNone, Reasons: []string{"no-next-stage-and-no-gate"}},
			{Object: "public.t02", Action: adoption.ActionNone, Reasons: []string{"no-next-stage-and-no-gate"}},
		},
		Totals: adoption.NextActionTotals{Actions: 2, None: 2}}
	var out bytes.Buffer
	if err := writeAdoptionNextActionsText(&out, report); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "why (all 2 actions with a reason):\n  why: no-next-stage-and-no-gate\n") {
		t.Fatalf("the shared reason is not summarised:\n%s", out.String())
	}
	if strings.Contains(out.String(), "with an owner") || strings.Contains(out.String(), "owner:") {
		t.Fatalf("a report without an owner mentions one:\n%s", out.String())
	}
}

var _ io.Writer = (*bytes.Buffer)(nil)
