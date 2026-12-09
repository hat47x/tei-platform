package adoption_test

import (
	"strings"
	"testing"

	"tei/internal/adoption"
)

// The owner handoff is the answer to "where does this step go". These tests pin
// that every step that needs work names an existing surface, that a step with
// nothing left to do names none, and that the handoff states what it does not
// carry so a reference is not read as an answer.

// TestEveryActionableStepNamesAnOwner pins that a step which asks for work names
// where the work goes. A step with no owner would leave the caller to invent a
// destination, which is how a second review surface gets created.
func TestEveryActionableStepNamesAnOwner(t *testing.T) {
	// Build one fixture per step so the check covers the vocabulary, not only the
	// states one schema happens to produce.
	cases := map[string]adoption.Plan{
		// author-candidate-key: fully mapped, but no accepted business key.
		"author-candidate-key": adoption.Build(
			worldMappedWithoutKey("public_audit_log", "public.audit_log", "at"),
			schemaWithSingleTable("audit_log", "at"),
		),
		// model-table: nothing accepted.
		"model-table": adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id")),
		// reconcile-mapping: the Mapping declares a column the catalog does not
		// have (#6964 C2: drift is that direction; an extra observed column is
		// a fact, not drift).
		"reconcile-mapping": adoption.Build(
			worldWithMappedData("public_orders", "public.orders", "id"),
			schemaWithSingleTable("orders", "extra"),
		),
		// map-data: accepted Data with no mapping.
		"map-data": adoption.Build(
			worldWithDataWithoutKey("public_orders"),
			schemaWithSingleTable("orders", "id"),
		),
	}
	for wantStep, plan := range cases {
		if len(plan.Tables) != 1 {
			t.Fatalf("%s: tables=%d, want 1", wantStep, len(plan.Tables))
		}
		row := plan.Tables[0]
		if string(row.NextStep) != wantStep {
			t.Fatalf("fixture for %s produced nextStep=%q", wantStep, row.NextStep)
		}
		if len(row.Owner) == 0 {
			t.Fatalf("%s: no owner named for an actionable step", wantStep)
		}
		for _, handoff := range row.Owner {
			if handoff.Command == "" {
				t.Fatalf("%s: handoff names no command", wantStep)
			}
			if handoff.Carries == "" {
				t.Fatalf("%s: handoff does not say what it carries", wantStep)
			}
		}
	}
}

// TestDoneStepsNameNoOwner is the other half: a modelled table with an accepted
// key has nothing to hand off, so it must not point at a surface. Naming one
// would read as "there is still work here" when there is not.
func TestDoneStepsNameNoOwner(t *testing.T) {
	plan := adoption.Build(adoptedWorld(), legacySchema())
	for _, row := range plan.Tables {
		if row.NextStep != adoption.StepNone {
			continue
		}
		if len(row.Owner) != 0 {
			t.Fatalf("%s: nextStep=none but owner=%v", row.Table, row.Owner)
		}
	}
}

// TestOwnerHandoffSaysWhatItDoesNotCarry keeps the reference honest. Every
// handoff must state what it leaves out, because a caller reading only the
// command name would take the reference for a result.
func TestOwnerHandoffSaysWhatItDoesNotCarry(t *testing.T) {
	plan := adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id"))
	row := plan.Tables[0]
	if len(row.Owner) == 0 {
		t.Fatal("model-table step names no owner")
	}
	for _, handoff := range row.Owner {
		if handoff.DoesNotCarry == "" {
			t.Fatalf("handoff %q does not state what it leaves out", handoff.Command)
		}
	}
}

// TestOwnerHandoffNamesOnlyDeclaredCommands pins that every handoff uses one of
// the commands OwnerCommands declares. This package cannot see the CLI
// catalogue, so it cannot prove the command exists; it can prove the report
// never invents a name at the call site. cmd/tei checks the declared names
// against the real catalogue.
func TestOwnerHandoffNamesOnlyDeclaredCommands(t *testing.T) {
	declared := map[string]bool{}
	for _, command := range adoption.OwnerCommands() {
		declared[command] = true
	}
	if len(declared) == 0 {
		t.Fatal("OwnerCommands is empty")
	}
	seen := map[string]bool{}
	cases := []adoption.Plan{
		adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id")),
		adoption.Build(worldWithDataWithoutKey("public_audit_log"),
			schemaWithSingleTable("audit_log", "at")),
	}
	for _, plan := range cases {
		for _, row := range plan.Tables {
			for _, handoff := range row.Owner {
				seen[handoff.Command] = true
			}
		}
	}
	for _, row := range adoption.BuildRelations(relationWorld(), relationSchema()).Relations {
		for _, handoff := range row.Owner {
			seen[handoff.Command] = true
		}
	}
	if len(seen) == 0 {
		t.Fatal("no handoff command was produced by any fixture")
	}
	for command := range seen {
		if !declared[command] {
			t.Fatalf("handoff names %q, which OwnerCommands does not declare", command)
		}
	}
}

// TestRelationStepsNameAnOwner covers the relation vocabulary.
func TestRelationStepsNameAnOwner(t *testing.T) {
	plan := adoption.BuildRelations(relationWorld(), relationSchema())
	for _, row := range plan.Relations {
		if row.NextStep == adoption.RelationStepNone {
			if len(row.Owner) != 0 {
				t.Fatalf("%s -> %s: nextStep=none but owner=%v", row.FromTable, row.ToTable, row.Owner)
			}
			continue
		}
		if len(row.Owner) == 0 {
			t.Fatalf("%s -> %s: nextStep=%q but no owner named",
				row.FromTable, row.ToTable, row.NextStep)
		}
	}
}

// TestOwnerHandoffCarriesTheSubjectItActuallyKnows pins the difference between a
// handoff a caller can run and one it has to finish. A mapped-but-keyless table
// has an accepted Data, so the handoff names it; a candidate-only table has only
// a projection, so the handoff must not name it as a subject the target command
// could resolve.
func TestOwnerHandoffCarriesTheSubjectItActuallyKnows(t *testing.T) {
	// author-candidate-key: accepted Data exists, so the subject is known.
	known := adoption.Build(
		worldMappedWithoutKey("public_audit_log", "public.audit_log", "at"),
		schemaWithSingleTable("audit_log", "at"),
	)
	if len(known.Tables) != 1 {
		t.Fatalf("tables=%d", len(known.Tables))
	}
	row := known.Tables[0]
	if row.NextStep != adoption.StepAuthorCandidateKey {
		t.Fatalf("nextStep=%q, want author-candidate-key", row.NextStep)
	}
	review := handoffFor(t, row.Owner, "tei knowledge-data-design-candidate-review")
	if review.SubjectKind != "semantic-data" {
		t.Fatalf("subjectKind=%q, want semantic-data", review.SubjectKind)
	}
	if review.SubjectID != string(row.SemanticData) {
		t.Fatalf("subjectId=%q, want %q", review.SubjectID, row.SemanticData)
	}
	if review.SubjectID == "" {
		t.Fatal("subjectId is empty for a row whose accepted Data is known")
	}

	// model-table: only a projection exists, so no subject is named.
	unknown := adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id"))
	projRow := unknown.Tables[0]
	if projRow.NextStep != adoption.StepModelTable {
		t.Fatalf("nextStep=%q, want model-table", projRow.NextStep)
	}
	projReview := handoffFor(t, projRow.Owner, "tei knowledge-data-design-candidate-review")
	if projReview.SubjectKind != "" || projReview.SubjectID != "" {
		t.Fatalf("candidate-only handoff named subject %q/%q; the projection has no accepted Data to name",
			projReview.SubjectKind, projReview.SubjectID)
	}
}

func handoffFor(t *testing.T, handoffs []adoption.OwnerHandoff, command string) adoption.OwnerHandoff {
	t.Helper()
	for _, handoff := range handoffs {
		if handoff.Command == command {
			return handoff
		}
	}
	t.Fatalf("no handoff for %q in %v", command, handoffs)
	return adoption.OwnerHandoff{}
}

// TestEveryHandoffIsFollowableOrNamesItsPrerequisite is the regression case for a
// real defect: the handoff named `tei knowledge-data-design-candidate-review` as
// where the work goes, but that command rejects the call without a
// `-data-design-candidate-fingerprint`, which this package does not compute. A
// caller following the handoff failed with INVALID_ARGUMENT.
//
// The rule now: a handoff either names everything the command needs
// (Followable), or names the step that produces the rest (Prerequisite). A
// handoff that is neither is a dead end, which is worse than no handoff.
func TestEveryHandoffIsFollowableOrNamesItsPrerequisite(t *testing.T) {
	var handoffs []adoption.OwnerHandoff
	for _, plan := range []adoption.Plan{
		adoption.Build(emptyWorld(), schemaWithSingleTable("orders", "id")),
		adoption.Build(worldMappedWithoutKey("public_audit_log", "public.audit_log", "at"),
			schemaWithSingleTable("audit_log", "at")),
		adoption.Build(worldWithMappedData("public_orders", "public.orders", "id"),
			schemaWithSingleTable("orders", "id", "extra")),
		adoption.Build(worldWithDataWithoutKey("public_orders"),
			schemaWithSingleTable("orders", "id")),
	} {
		for _, row := range plan.Tables {
			handoffs = append(handoffs, row.Owner...)
		}
	}
	for _, row := range adoption.BuildRelations(relationWorld(), relationSchema()).Relations {
		handoffs = append(handoffs, row.Owner...)
	}
	for _, action := range adoption.BuildNextActions(
		adoption.BuildStages(relationWorld(), relationSchema())).Actions {
		handoffs = append(handoffs, action.Owner...)
	}
	if len(handoffs) == 0 {
		t.Fatal("no handoff was produced by any fixture")
	}
	for _, handoff := range handoffs {
		if handoff.Followable {
			// A followable handoff must not also name a prerequisite: the caller
			// can run it as given.
			if handoff.Prerequisite != nil {
				t.Fatalf("%q is followable but names a prerequisite", handoff.Command)
			}
			continue
		}
		if handoff.Prerequisite == nil {
			t.Fatalf("%q is not followable and names no prerequisite: a dead end", handoff.Command)
		}
		if handoff.Prerequisite.Command == "" || handoff.Prerequisite.Produces == "" ||
			handoff.Prerequisite.Why == "" {
			t.Fatalf("%q has an incomplete prerequisite: %+v", handoff.Command, *handoff.Prerequisite)
		}
		// A prerequisite that is not reachable from the CLI must say so. Claiming
		// reachability for a value no command emits sends the caller in a circle,
		// which is the defect this field was added for. The reverse also holds: a
		// reachable prerequisite must not describe itself as unreachable, which
		// would make the caller give up on a path that works.
		if !handoff.Prerequisite.ReachableFromCLI {
			if !strings.Contains(handoff.Prerequisite.Why, "no CLI command publishes") {
				t.Fatalf("%q: prerequisite is unreachable but does not say why: %q",
					handoff.Command, handoff.Prerequisite.Why)
			}
		} else if strings.Contains(handoff.Prerequisite.Why, "cannot be completed from the CLI alone") {
			t.Fatalf("%q: prerequisite claims reachability but says it cannot be completed: %q",
				handoff.Command, handoff.Prerequisite.Why)
		}
		// The prerequisite must not itself need a prerequisite: two levels of
		// indirection would leave the caller unable to start.
		if strings.Contains(handoff.Prerequisite.Command, "candidate-review") {
			t.Fatalf("%q names another review as its prerequisite, which would loop", handoff.Command)
		}
	}
}

// TestReviewHandoffNeedsAFingerprintPrerequisite pins the specific case the
// defect was about, so the reason survives even if the general rule changes.
func TestReviewHandoffNeedsAFingerprintPrerequisite(t *testing.T) {
	plan := adoption.Build(
		worldMappedWithoutKey("public_audit_log", "public.audit_log", "at"),
		schemaWithSingleTable("audit_log", "at"),
	)
	row := plan.Tables[0]
	if row.NextStep != adoption.StepAuthorCandidateKey {
		t.Fatalf("nextStep=%q", row.NextStep)
	}
	handoff := handoffFor(t, row.Owner, "tei knowledge-data-design-candidate-review")
	if handoff.Followable {
		t.Fatal("review handoff claims to be followable without a fingerprint")
	}
	if handoff.Prerequisite == nil {
		t.Fatal("review handoff names no prerequisite")
	}
	if handoff.Prerequisite.Command != "tei knowledge-context" {
		t.Fatalf("prerequisite command=%q, want tei knowledge-context", handoff.Prerequisite.Command)
	}
	if !strings.Contains(handoff.Prerequisite.Produces, "fingerprint") {
		t.Fatalf("prerequisite produces=%q, want the candidate fingerprint", handoff.Prerequisite.Produces)
	}
	// Measured round-trip: `knowledge-context -disclose data-design` emits
	// businessIdentityCandidates each with a fingerprint, and passing one to the
	// review command returns mode=review. So the prerequisite IS reachable, and
	// the handoff must say so rather than sending the caller away from a path
	// that works. This test used to assert the opposite; the earlier measurement
	// omitted -disclose and was wrong.
	if !handoff.Prerequisite.ReachableFromCLI {
		t.Fatal("prerequisite says the candidate fingerprint is unreachable, but -disclose data-design publishes it")
	}
	if !strings.Contains(handoff.Prerequisite.Why, "-disclose data-design") {
		t.Fatalf("prerequisite does not name the flag that publishes the fingerprint: %q", handoff.Prerequisite.Why)
	}
}

// TestEveryOwnerCommandIsDeclared pins that the prerequisite command is declared
// alongside the others, so a rename is caught in one place.
func TestEveryOwnerCommandIsDeclared(t *testing.T) {
	declared := map[string]bool{}
	for _, command := range adoption.OwnerCommands() {
		declared[command] = true
	}
	// The prerequisite command must be declared too: a handoff that points at an
	// undeclared command sends the caller nowhere.
	plan := adoption.Build(
		worldMappedWithoutKey("public_audit_log", "public.audit_log", "at"),
		schemaWithSingleTable("audit_log", "at"),
	)
	for _, handoff := range plan.Tables[0].Owner {
		if handoff.Prerequisite == nil {
			continue
		}
		if !declared[handoff.Prerequisite.Command] {
			t.Fatalf("prerequisite command %q is not in OwnerCommands", handoff.Prerequisite.Command)
		}
	}
}

// TestReviewHandoffNamesEveryArgumentItKnows pins that a caller can build the
// review invocation without re-deriving its grammar. The handoff used to say
// only "go run this command"; a caller still had to know which flags the review
// takes and which value it must fetch first.
func TestReviewHandoffNamesEveryArgumentItKnows(t *testing.T) {
	plan := adoption.Build(
		worldMappedWithoutKey("public_audit_log", "public.audit_log", "at"),
		schemaWithSingleTable("audit_log", "at"),
	)
	row := plan.Tables[0]
	handoff := handoffFor(t, row.Owner, "tei knowledge-data-design-candidate-review")

	byFlag := map[string]adoption.HandoffArgument{}
	for _, arg := range handoff.Arguments {
		if arg.Flag == "" {
			t.Fatalf("argument with no flag: %+v", arg)
		}
		byFlag[arg.Flag] = arg
	}
	// The kind is a closed value this row knows.
	if got := byFlag["-data-design-candidate-kind"].Value; got != "business-identity" {
		t.Fatalf("candidate kind value=%q, want business-identity", got)
	}
	// The subject is observed, so it must be supplied, not left to the caller.
	if got := byFlag["-subject-kind"].Value; got != "semantic-data" {
		t.Fatalf("subject-kind=%q", got)
	}
	if got := byFlag["-subject-id"].Value; got != string(row.SemanticData) {
		t.Fatalf("subject-id=%q, want %q", got, row.SemanticData)
	}
	// The fingerprint is the one value this row cannot supply. It must name where
	// to read it rather than carrying a guessed value.
	fp := byFlag["-data-design-candidate-fingerprint"]
	if fp.Value != "" {
		t.Fatalf("fingerprint carries a value the plan cannot know: %q", fp.Value)
	}
	if !strings.Contains(fp.ValueFrom, "businessIdentityCandidates") {
		t.Fatalf("fingerprint does not say where to read it: %q", fp.ValueFrom)
	}
}
