package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/adoption"
	"tei/internal/workspace"
)

// adoptionPlanTextAspects lists the aspects that carry a text form: the three a
// person reads while adopting an existing database. The others report rows of
// structured evidence whose meaning is in the field names, so they stay JSON.
func adoptionPlanTextAspects() []string {
	return []string{"tables", "relations", "next-actions"}
}

// emitAdoptionPlanReport writes the plan as the caller asked for it. JSON is
// the envelope every machine reader already uses; text states the same facts
// one line per object, so a person does not have to read a large JSON document
// to answer "which tables are covered and what do I do next".
func emitAdoptionPlanReport(out io.Writer, aspect string, result any, identity *workspace.WorkspaceIdentity, format string) (int, error) {
	switch format {
	case "", "json":
		return emitResult(out, resultEnvelopeWithWorkspace("adoption-plan", aspect, result, identity), 0)
	case "text":
	default:
		return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf(
			"adoption-plan: -format must be json or text, not %q", format))
	}
	if !adoptionPlanTextAspect(aspect) {
		return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf(
			"adoption-plan: -format text is available for -aspect %s; -aspect %s reports structured rows whose meaning is in the field names, so it answers JSON",
			strings.Join(adoptionPlanTextAspects(), ", "), aspect))
	}
	switch typed := result.(type) {
	case adoption.Plan:
		if aspect != string(adoptionAspectTables) {
			return resultInvalidArgument(out, "adoption-plan", "adoption-plan: the tables plan does not carry text for this aspect")
		}
		if err := writeAdoptionTablesText(out, typed); err != nil {
			return 1, err
		}
	case adoption.RelationPlan:
		if aspect != string(adoptionAspectRelations) {
			return resultInvalidArgument(out, "adoption-plan", "adoption-plan: the relations plan does not carry text for this aspect")
		}
		if err := writeAdoptionRelationText(out, typed); err != nil {
			return 1, err
		}
	case adoption.NextActionsReport:
		if aspect != string(adoptionAspectActions) {
			return resultInvalidArgument(out, "adoption-plan", "adoption-plan: the next-actions report does not carry text for this aspect")
		}
		if err := writeAdoptionNextActionsText(out, typed); err != nil {
			return 1, err
		}
	default:
		return resultInvalidArgument(out, "adoption-plan", fmt.Sprintf(
			"adoption-plan: -format text does not know the %T report for -aspect %s", result, aspect))
	}
	return 0, nil
}

// adoptionPlanTextAspect reports whether the aspect has a text form.
func adoptionPlanTextAspect(aspect string) bool {
	for _, supported := range adoptionPlanTextAspects() {
		if supported == aspect {
			return true
		}
	}
	return false
}

// writeAdoptionTablesText prints one line per observed table: its state, the
// smallest next step, the accepted Data it maps to, and the column counts that
// explain the state. A column the catalog does not have or a column no Mapping
// declares is printed under its table, because those are the facts that tell a
// reader which side to fix.
func writeAdoptionTablesText(out io.Writer, plan adoption.Plan) error {
	if _, err := fmt.Fprintf(out, "database %s  aspect tables  (read-only)\n", plan.Database); err != nil {
		return err
	}
	totals := plan.Totals
	if _, err := fmt.Fprintf(out,
		"tables=%d  modelled=%d  mapped-with-drift=%d  candidate-only=%d  unexplained=%d\n",
		totals.Tables, totals.Modelled, totals.MappedWithDrift, totals.CandidateOnly, totals.Unexplained); err != nil {
		return err
	}
	// At scale the projection reports the same candidate diagnostics for every
	// table, and one line per table repeats it into hundreds of identical lines.
	// When every table carries the same diagnostics, they are stated once; when
	// they differ, each table states its own below its line.
	uniformDiagnostics := adoptionTextUniformDiagnostics(plan.Tables)
	if uniformDiagnostics != nil {
		if _, err := fmt.Fprintf(out, "candidate diagnostics (all %d tables): %s\n",
			len(plan.Tables), strings.Join(uniformDiagnostics, ", ")); err != nil {
			return err
		}
	}
	uniformOwners := adoptionTextUniformTableOwners(plan.Tables)
	if uniformOwners != nil {
		if _, err := fmt.Fprintf(out, "owner (all %d tables with a next step):\n", uniformOwners.count); err != nil {
			return err
		}
		for _, line := range uniformOwners.lines {
			if _, err := fmt.Fprintln(out, line); err != nil {
				return err
			}
		}
	}
	for _, table := range plan.Tables {
		data := string(table.SemanticData)
		if data == "" {
			data = "-"
		}
		if _, err := fmt.Fprintf(out, "%s  %s  next=%s  data=%s  columns mapped=%d observed=%d\n",
			table.Table, table.State, table.NextStep, data,
			len(table.MappedColumns), len(table.ObservedColumns)); err != nil {
			return err
		}
		if err := writeAdoptionTextDetail(out, "missing in catalog", table.MissingInCatalog); err != nil {
			return err
		}
		if err := writeAdoptionTextDetail(out, "not declared by the mapping", table.UnmappedInMapping); err != nil {
			return err
		}
		if err := writeAdoptionTextDetail(out, "nullability drift", table.NullabilityDrift); err != nil {
			return err
		}
		if uniformDiagnostics == nil {
			if err := writeAdoptionTextDetail(out, "candidate diagnostics", table.CandidateDiagnostics); err != nil {
				return err
			}
		}
		// A next step whose owner surface is not printed is a step the reader
		// has to look up. The text form names it here, including the prerequisite
		// when the surface cannot run alone: an `author-candidate-key` row goes to
		// an Owner decision, and that decision is reached through a command whose
		// argument comes from another command.
		if table.NextStep != adoption.StepNone && uniformOwners == nil {
			writeAdoptionTextOwners(out, table.Owner)
		}
	}
	fmt.Fprintln(out, "the plan is read-only: it changes no Source, database or World; a plan is not evidence that a migration was applied")
	return nil
}

// writeAdoptionRelationText prints one line per observed foreign key. The
// direction is the catalog's, and the delete action is printed next to the
// declared one so a reader sees the correspondence the plan reported.
func writeAdoptionRelationText(out io.Writer, plan adoption.RelationPlan) error {
	if _, err := fmt.Fprintf(out, "database %s  aspect relations  (read-only)\n", plan.Database); err != nil {
		return err
	}
	totals := plan.Totals
	if _, err := fmt.Fprintf(out,
		"relations=%d  modelled=%d  accepted-not-stored=%d  stored-not-accepted=%d  candidate-only=%d  unexplained=%d\n",
		totals.Relations, totals.Modelled, totals.AcceptedNotStored,
		totals.StoredNotAccepted, totals.CandidateOnly, totals.Unexplained); err != nil {
		return err
	}
	for _, relation := range plan.Relations {
		declared := relation.DeclaredOnDelete
		if declared == "" {
			declared = "none"
		}
		observed := relation.ObservedOnDelete
		if observed == "" {
			observed = "-"
		}
		if _, err := fmt.Fprintf(out, "%s(%s) -> %s(%s)  %s  next=%s  onDelete=%s declared=%s\n",
			relation.FromTable, strings.Join(relation.FromColumns, ","),
			relation.ToTable, strings.Join(relation.ToColumns, ","),
			relation.State, relation.NextStep, observed, declared); err != nil {
			return err
		}
		if relation.NextStep != adoption.RelationStepNone {
			writeAdoptionTextOwners(out, relation.Owner)
		}
	}
	return nil
}

// writeAdoptionNextActionsText prints one line per object with who moves next.
// The owner surface is printed under the line because a step whose owner is not
// named is a step a reader cannot take.
func writeAdoptionNextActionsText(out io.Writer, report adoption.NextActionsReport) error {
	if _, err := fmt.Fprintf(out, "database %s  aspect next-actions  (read-only)\n", report.Database); err != nil {
		return err
	}
	totals := report.Totals
	if _, err := fmt.Fprintf(out,
		"actions=%d  observe=%d  author=%d  ask-owner=%d  none=%d\n",
		totals.Actions, totals.Observe, totals.Author, totals.AskOwner, totals.None); err != nil {
		return err
	}
	uniformActionReasons := adoptionTextUniformActionReasons(report.Actions)
	if uniformActionReasons != nil {
		if _, err := fmt.Fprintf(out, "why (all %d actions with a reason):\n", uniformActionReasons.count); err != nil {
			return err
		}
		for _, line := range uniformActionReasons.lines {
			if _, err := fmt.Fprintln(out, line); err != nil {
				return err
			}
		}
	}
	uniformActionOwners := adoptionTextUniformActionOwners(report.Actions)
	if uniformActionOwners != nil {
		if _, err := fmt.Fprintf(out, "owner (all %d actions with an owner):\n", uniformActionOwners.count); err != nil {
			return err
		}
		for _, line := range uniformActionOwners.lines {
			if _, err := fmt.Fprintln(out, line); err != nil {
				return err
			}
		}
	}
	for _, action := range report.Actions {
		gate := string(action.Gate)
		if gate == "" {
			gate = "-"
		}
		if _, err := fmt.Fprintf(out, "%s  %s  %s  %s  action=%s  gate=%s\n",
			action.Object, action.Aspect, action.Coverage, action.Stage, action.Action, gate); err != nil {
			return err
		}
		if uniformActionOwners == nil {
			for _, owner := range action.Owner {
				if _, err := fmt.Fprintf(out, "  owner: %s\n", owner.Command); err != nil {
					return err
				}
			}
		}
		if len(action.Reasons) != 0 && uniformActionReasons == nil {
			if _, err := fmt.Fprintf(out, "  why: %s\n", strings.Join(action.Reasons, ", ")); err != nil {
				return err
			}
		}
	}
	fmt.Fprintln(out, "an author action is not permission to write, and an ask-owner action is not an owner decision")
	return nil
}

// writeAdoptionTextDetail prints a labelled list under a table or relation line.
// An empty list prints nothing: a line that is absent means the plan observed
// nothing of that kind, which is different from a zero count.
func writeAdoptionTextDetail(out io.Writer, label string, values []string) error {
	if len(values) == 0 {
		return nil
	}
	if _, err := fmt.Fprintf(out, "  %s: %s\n", label, strings.Join(values, ", ")); err != nil {
		return err
	}
	return nil
}

// adoptionTextOwnerLines renders the owner surfaces a report named for one
// object: the first surface, and a count for the alternatives that stay in the
// JSON. The first surface is the one the plan's next step names. The prerequisite
// is included when it exists because a surface that cannot run alone would
// otherwise send the reader into a failed command.
func adoptionTextOwnerLines(owners []adoption.OwnerHandoff) []string {
	printed := 0
	var lines []string
	for _, owner := range owners {
		if owner.Command == "" || printed > 0 {
			continue
		}
		if prereq := owner.Prerequisite; prereq != nil && prereq.Command != "" {
			lines = append(lines, fmt.Sprintf("  owner: %s  (first: %s, which produces %s)",
				owner.Command, prereq.Command, prereq.Produces))
		} else {
			lines = append(lines, fmt.Sprintf("  owner: %s", owner.Command))
		}
		printed++
	}
	if remaining := len(owners) - printed; remaining > 0 {
		lines = append(lines, fmt.Sprintf("  more surfaces: %d (see the JSON or -aspect next-actions)", remaining))
	}
	return lines
}

// writeAdoptionTextOwners prints the lines of one object's owner block.
func writeAdoptionTextOwners(out io.Writer, owners []adoption.OwnerHandoff) {
	for _, line := range adoptionTextOwnerLines(owners) {
		fmt.Fprintln(out, line)
	}
}

// adoptionTextUniformOwnerBlock is a detachable owner summary: its lines and how
// many objects share them.
type adoptionTextUniformOwnerBlock struct {
	lines []string
	count int
}

// adoptionTextSameLines reports whether two rendered blocks are identical.
func adoptionTextSameLines(left, right []string) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index] != right[index] {
			return false
		}
	}
	return true
}

// adoptionTextUniformLines returns the block every object with an owner shares,
// or nil when they differ or when an object has no owner. A nil answer also
// covers the case where some objects have no owner: those rows stay bare, so a
// summary would not describe the report.
func adoptionTextUniformLines(blocks [][]string) *adoptionTextUniformOwnerBlock {
	var first []string
	count := 0
	for _, block := range blocks {
		if len(block) == 0 {
			return nil
		}
		if count == 0 {
			first = block
		} else if !adoptionTextSameLines(first, block) {
			return nil
		}
		count++
	}
	if count == 0 {
		return nil
	}
	return &adoptionTextUniformOwnerBlock{lines: first, count: count}
}

// adoptionTextUniformTableOwners summarises the owner blocks of the tables whose
// state names a next step.
func adoptionTextUniformTableOwners(tables []adoption.TableAdoption) *adoptionTextUniformOwnerBlock {
	blocks := make([][]string, 0, len(tables))
	for _, table := range tables {
		if table.NextStep == adoption.StepNone {
			continue
		}
		blocks = append(blocks, adoptionTextOwnerLines(table.Owner))
	}
	return adoptionTextUniformLines(blocks)
}

// adoptionTextUniformActionOwners summarises the owner blocks of the actions that
// name an owner.
func adoptionTextUniformActionOwners(actions []adoption.NextAction) *adoptionTextUniformOwnerBlock {
	blocks := make([][]string, 0, len(actions))
	for _, action := range actions {
		if len(action.Owner) == 0 {
			continue
		}
		blocks = append(blocks, adoptionTextOwnerLines(action.Owner))
	}
	return adoptionTextUniformLines(blocks)
}

// adoptionTextUniformDiagnostics returns the diagnostics every table shares, or
// nil when they differ. A nil answer also covers the case where only some tables
// carry diagnostics: those must stay beside their own table, because a reader
// checking a table needs to see its diagnostics on that table's line.
func adoptionTextUniformDiagnostics(tables []adoption.TableAdoption) []string {
	if len(tables) == 0 || len(tables[0].CandidateDiagnostics) == 0 {
		return nil
	}
	first := tables[0].CandidateDiagnostics
	for _, table := range tables[1:] {
		if len(table.CandidateDiagnostics) != len(first) {
			return nil
		}
		for index, diagnostic := range table.CandidateDiagnostics {
			if diagnostic != first[index] {
				return nil
			}
		}
	}
	return first
}

// adoptionTextUniformActionReasons summarises the reason lines of the actions
// that state reasons. It counts reasons, not owners: a finished or undecidable
// object states a reason and names no owner. It is nil when the reasons differ,
// so a mixed report keeps a line per action.
func adoptionTextUniformActionReasons(actions []adoption.NextAction) *adoptionTextUniformOwnerBlock {
	blocks := make([][]string, 0, len(actions))
	for _, action := range actions {
		if len(action.Reasons) == 0 {
			continue
		}
		blocks = append(blocks, []string{"  why: " + strings.Join(action.Reasons, ", ")})
	}
	return adoptionTextUniformLines(blocks)
}
