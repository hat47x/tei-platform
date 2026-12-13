package main

import (
	"bytes"
	"encoding/json"
	"sort"
	"strings"
	"testing"

	"tei/internal/opsmanual"
)

// The two change handbooks are read as one asset pair: the first change adds a
// rule and the second rewrites it. A first-time user follows the first
// handbook, and the pair is what an assistant is handed to answer from. The
// package test fixes the pair's semantics over three Workspace states; this
// test fixes the envelope the product actually returns for the pair, because
// that is the boundary the user and the assistant consume.
//
// The expectations come from the fixture and the reference Workspace, not from
// the command's own output: the step counts are the steps the manuals publish,
// the unresolved rules are the two rules the handbooks add and rewrite, and the
// generated-scenario facts follow from the action kinds the manuals use.
const (
	changePairFixture   = "../../testdata/operations-manual/destination-order-change"
	changePairWorkspace = "../../reference/workspace"

	firstChangeManualID  = "destination-order-change-first-change"
	secondChangeManualID = "destination-order-change-second-change"

	addedRule     = "sales.order_line.unit_price_positive"
	rewrittenRule = "sales.order_line.unit_price_non_negative"
)

func TestOperationsManualCommandReadsThePairOfChangeHandbooks(t *testing.T) {
	var out bytes.Buffer
	code, err := opsManualJSON(&out, changePairFixture, changePairWorkspace, "", 0)
	if err != nil {
		t.Fatalf("opsManualJSON: %v", err)
	}
	if code != 0 {
		t.Fatalf("exit code = %d, stdout = %s", code, out.String())
	}
	var envelope struct {
		SchemaVersion string           `json:"schemaVersion"`
		OK            bool             `json:"ok"`
		Workspace     *json.RawMessage `json:"workspace"`
		Result        opsManualValue   `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode envelope: %v\n%s", err, out.String())
	}
	if envelope.SchemaVersion != "tei.cli.operations-manual/v0" || !envelope.OK {
		t.Fatalf("envelope = %q ok=%v", envelope.SchemaVersion, envelope.OK)
	}
	if envelope.Workspace == nil {
		t.Fatal("the Workspace the result was read from is not named")
	}
	if envelope.Result.Effect != "read-only" {
		t.Fatalf("effect = %q, want read-only", envelope.Result.Effect)
	}
	if envelope.Result.Reading.Revision == "" ||
		envelope.Result.Consistency.ManualRevision != envelope.Result.Reading.Revision {
		t.Fatalf("the pair's asset identity is not carried into the comparison: reading=%q consistency=%q",
			envelope.Result.Reading.Revision, envelope.Result.Consistency.ManualRevision)
	}

	// Both handbooks, read as one directory. The counts are the steps the
	// manuals publish (21 for the first change, 16 for the second).
	if len(envelope.Result.Reading.Manuals) != 2 {
		t.Fatalf("manuals = %d, want the two change handbooks", len(envelope.Result.Reading.Manuals))
	}
	wantSteps := map[string]int{firstChangeManualID: 21, secondChangeManualID: 16}
	stepIDs := map[string]map[string]bool{}
	for _, manual := range envelope.Result.Reading.Manuals {
		want, known := wantSteps[manual.ID]
		if !known {
			t.Fatalf("unexpected manual %q in the pair", manual.ID)
		}
		if len(manual.Steps) != want {
			t.Fatalf("%s has %d steps, want %d", manual.ID, len(manual.Steps), want)
		}
		if manual.Application != "order_entry" {
			t.Fatalf("%s is read against application %q, want order_entry", manual.ID, manual.Application)
		}
		stepIDs[manual.ID] = map[string]bool{}
		for _, step := range manual.Steps {
			stepIDs[manual.ID][step.ID] = true
		}
	}
	if len(envelope.Result.Reading.Diagnostics) != 0 {
		t.Fatalf("the pair was not read cleanly: %+v", envelope.Result.Reading.Diagnostics)
	}

	// The reference Workspace declares neither rule: the first change adds one
	// and the second replaces it. So the only unresolved subjects are the pair's
	// own two rules, at the steps that read them.
	const (
		firstCheckAfterPrice  = firstChangeManualID + "/check-after-price -> " + addedRule
		secondCheckBefore     = secondChangeManualID + "/check-before-price -> " + addedRule
		secondCheckAfterPrice = secondChangeManualID + "/check-after-price -> " + rewrittenRule
	)
	wantUnresolved := []string{firstCheckAfterPrice, secondCheckBefore, secondCheckAfterPrice}
	var unresolved []string
	proseSubjects := map[string]int{}
	for _, check := range envelope.Result.Consistency.Checks {
		if check.Direction != opsmanual.DirectionManualToDesign {
			continue
		}
		switch check.Code {
		case opsmanual.CheckUnresolvedRule:
			unresolved = append(unresolved, check.ManualID+"/"+check.StepID+" -> "+check.Subject)
			if check.Line <= 0 || check.Procedure == "" {
				t.Fatalf("unresolved rule without its source position: %+v", check)
			}
		case opsmanual.CheckUnresolvedProseReference:
			proseSubjects[check.ManualID+" -> "+check.Subject]++
		default:
			t.Fatalf("unexpected manual-to-design check: %+v", check)
		}
	}
	sort.Strings(unresolved)
	wantSorted := append([]string(nil), wantUnresolved...)
	sort.Strings(wantSorted)
	if len(unresolved) != len(wantSorted) || strings.Join(unresolved, "\n") != strings.Join(wantSorted, "\n") {
		t.Fatalf("unresolved rules =\n%v\nwant\n%v", unresolved, wantSorted)
	}

	// The prose names the two rule IDs as inline code. The reference Workspace
	// declares neither, so the reader reports them as unresolved prose
	// references rather than resolving them: two per handbook, and no other
	// subject. A sentence that starts naming a third meaning fails here.
	wantProse := []string{
		firstChangeManualID + " -> " + addedRule,
		firstChangeManualID + " -> " + rewrittenRule,
		secondChangeManualID + " -> " + addedRule,
		secondChangeManualID + " -> " + rewrittenRule,
	}
	var prose []string
	for subject, count := range proseSubjects {
		if count != 1 {
			t.Fatalf("prose reference %q reported %d times, want once", subject, count)
		}
		prose = append(prose, subject)
	}
	sort.Strings(prose)
	wantProseSorted := append([]string(nil), wantProse...)
	sort.Strings(wantProseSorted)
	if len(prose) != len(wantProseSorted) || strings.Join(prose, "\n") != strings.Join(wantProseSorted, "\n") {
		t.Fatalf("unresolved prose references =\n%v\nwant\n%v", prose, wantProseSorted)
	}
	// The prose mentions are carried, with their source positions, and none of
	// them is declared: the reference Workspace has neither rule. A mention that
	// starts claiming to be declared in this state is a wrong answer to a reader.
	if len(envelope.Result.Context.Manuals) != 2 {
		t.Fatalf("the context reports %d manuals, want the pair", len(envelope.Result.Context.Manuals))
	}
	for _, manual := range envelope.Result.Context.Manuals {
		if len(manual.ProseMentions) != 2 {
			t.Fatalf("%s carries %d prose mentions, want the two rule names its prose states",
				manual.ManualID, len(manual.ProseMentions))
		}
		references := map[string]bool{}
		for _, mention := range manual.ProseMentions {
			if mention.Declared {
				t.Fatalf("%s reports prose reference %q as declared, but the reference Workspace declares neither rule",
					manual.ManualID, mention.Reference)
			}
			if mention.Line <= 0 {
				t.Fatalf("%s prose mention without its source position: %+v", manual.ManualID, mention)
			}
			if mention.Reference != addedRule && mention.Reference != rewrittenRule {
				t.Fatalf("%s prose names %q, which is neither rule of the pair", manual.ManualID, mention.Reference)
			}
			references[mention.Reference] = true
		}
		if len(references) != 2 {
			t.Fatalf("%s prose mentions %v, want both rules of the pair", manual.ManualID, references)
		}
	}

	// The handbooks name no declared operation or query, so no step can become a
	// scenario. Every step is therefore accounted for as not generated, with the
	// reason the action kind gives, and nothing is generated. This is the fact a
	// assistant consumer has to be told, not an omission.
	if len(envelope.Result.Consistency.GeneratedScenarios) != 0 {
		t.Fatalf("the change handbooks generated scenarios: %+v", envelope.Result.Consistency.GeneratedScenarios)
	}
	if len(envelope.Result.Consistency.NotGenerated) != 37 {
		t.Fatalf("notGenerated = %d entries, want one per step of the pair (37)",
			len(envelope.Result.Consistency.NotGenerated))
	}
	seen := map[string]bool{}
	for _, entry := range envelope.Result.Consistency.NotGenerated {
		if entry.Reason != "action-kind-not-pattern-capable" {
			t.Fatalf("step %s/%s was not generated for %q, want the action-kind reason",
				entry.ManualID, entry.StepID, entry.Reason)
		}
		if entry.Line <= 0 {
			t.Fatalf("notGenerated entry without its source line: %+v", entry)
		}
		if !stepIDs[entry.ManualID][entry.StepID] {
			t.Fatalf("notGenerated names a step the manual does not publish: %+v", entry)
		}
		seen[entry.ManualID+"/"+entry.StepID] = true
	}
	for manualID, ids := range stepIDs {
		for id := range ids {
			if !seen[manualID+"/"+id] {
				t.Fatalf("step %s/%s is neither generated nor reported as not generated", manualID, id)
			}
		}
	}

	// Every step that is not a TEI subject is a discovery candidate with its
	// source position; a rule step is not. Candidates are candidate points, not
	// defects, so their count follows the fixture rather than a fixed number.
	ruleSteps := map[string]bool{
		firstChangeManualID + "/check-before-quantity": true,
		firstChangeManualID + "/check-before-unique":   true,
		firstChangeManualID + "/check-after-price":     true,
		secondChangeManualID + "/check-before-price":   true,
		secondChangeManualID + "/check-after-price":    true,
	}
	candidates := map[string]bool{}
	for _, candidate := range envelope.Result.Consistency.Candidates {
		if candidate.Kind != opsmanual.CandidateUndesignedAction {
			t.Fatalf("candidate %s/%s is %q, want undesigned-action", candidate.ManualID, candidate.StepID, candidate.Kind)
		}
		if candidate.Line <= 0 || candidate.Procedure == "" {
			t.Fatalf("candidate without its source position: %+v", candidate)
		}
		key := candidate.ManualID + "/" + candidate.StepID
		if ruleSteps[key] {
			t.Fatalf("a rule step was reported as an undesigned action: %s", key)
		}
		candidates[key] = true
	}
	totalSteps := 0
	for manualID, ids := range stepIDs {
		for id := range ids {
			totalSteps++
			key := manualID + "/" + id
			if ruleSteps[key] {
				continue
			}
			if !candidates[key] {
				t.Fatalf("step %s is not a discovery candidate", key)
			}
		}
	}
	if want := totalSteps - len(ruleSteps); len(candidates) != want {
		t.Fatalf("candidates = %d, want the %d steps that are not rule subjects", len(candidates), want)
	}
	if totalSteps != 37 {
		t.Fatalf("the pair publishes %d steps, want 37", totalSteps)
	}

	// The design-to-manual direction follows the shared reference Workspace,
	// which other work keeps growing. It is checked by relation and subject,
	// not by a total count: a gap is a candidate point, and it must name an
	// operation of the application the pair is read against.
	designToManual := 0
	for _, check := range envelope.Result.Consistency.Checks {
		if check.Direction != opsmanual.DirectionDesignToManual {
			continue
		}
		designToManual++
		switch check.Code {
		case opsmanual.CheckManualGap, opsmanual.CheckFailureProcedureGap:
		default:
			t.Fatalf("unexpected design-to-manual check: %+v", check)
		}
		if !strings.HasPrefix(check.Subject, "order_entry.") {
			t.Fatalf("a design-to-manual gap names %q, which is not an order_entry operation", check.Subject)
		}
	}
	if designToManual == 0 {
		t.Fatal("the pair reported no design-to-manual checks, so nothing states what the pair leaves uncovered")
	}

	// The consumer has to be told what the read did not establish.
	if len(envelope.Result.AuthorityLimits) == 0 || len(envelope.Result.Context.RefusalPolicy) == 0 {
		t.Fatalf("authority limits = %v / refusal policy = %+v",
			envelope.Result.AuthorityLimits, envelope.Result.Context.RefusalPolicy)
	}
	if !containsNotEvaluated(envelope.Result.NotEvaluated, "manual-prose-not-interpreted") {
		t.Fatalf("notEvaluated = %v, want manual-prose-not-interpreted", envelope.Result.NotEvaluated)
	}
}

// containsNotEvaluated reports whether one of the stated boundaries is the code.
func containsNotEvaluated(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
