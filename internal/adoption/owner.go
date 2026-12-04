package adoption

// This file names, for each next step, the existing surface that actually takes
// the work. The adoption plan decides where an existing object stands; it does
// not review candidates, accept meaning, or write a Source. Those already have
// owners in this repository, and pointing at them keeps this package from
// growing a second review of its own.
//
// The strings here are references, not bindings: they name a command a caller
// can run. If a command is renamed, the reference goes stale and a test that
// pins the named commands is what catches it.

const (
	// commandKnowledgeDataDesignReview is the existing candidate-review surface.
	// It already carries business-identity and functional-dependency candidates,
	// so the adoption plan hands its key and relation gaps there instead of
	// inventing a review type.
	commandKnowledgeDataDesignReview = "tei knowledge-data-design-candidate-review"
	// commandThreeElementReaIntake is the existing external-evidence intake. It
	// is where a candidate learned from outside TEI (an analyzer, a document)
	// enters, so a table that only the projection can describe points there when
	// the caller has outside evidence to supply.
	commandThreeElementReaIntake = "tei three-element rea-intake"
	// commandObservedSchemaRead is the existing catalog read that produces the
	// snapshot this plan consumes. It is the handoff for a gap that needs a fresh
	// observation rather than a decision.
	commandObservedSchemaRead = "tei db-introspect"
	// commandKnowledgeContext is the existing context read. The candidate-review
	// command requires a candidate fingerprint, and this is the surface that
	// produces one; a handoff to the review without naming this step would not be
	// followable.
	commandKnowledgeContext = "tei knowledge-context"
)

// OwnerCommands returns every command this package can name as an owner, in
// report order. It exists so a caller-side test can check each one against the
// real CLI catalogue: a handoff to a command that was renamed or never existed
// is worse than no handoff, and this package cannot see the catalogue itself.
func OwnerCommands() []string {
	return []string{
		commandKnowledgeDataDesignReview,
		commandThreeElementReaIntake,
		commandObservedSchemaRead,
		commandKnowledgeContext,
	}
}

// ownerForStep returns the existing surfaces that carry one next step. An empty
// result means this package has nothing to hand off: the step is either done or
// undecidable, and naming a surface would imply work that does not exist.
//
// subjectKind and subjectID are the accepted Data this row is about, when the
// row has one. They are empty for a candidate-only table, whose Data is a
// projection that does not exist in the World yet: naming it as a subject would
// send the caller to an id the target command cannot resolve.
func ownerForStep(step NextStepKind, subjectKind, subjectID string) []OwnerHandoff {
	// The review command accepts a candidate only by fingerprint, and no CLI
	// command publishes that fingerprint: `tei knowledge-context` computes the
	// business-identity candidates internally but its JSON carries only
	// dataDesign.fingerprint, which is a different value. Measured: passing the
	// dataDesign fingerprint, or any other, answers
	// "candidate business-identity <fp> is not present in current Context".
	//
	// So the honest prerequisite is not another command to run: it is that the
	// fingerprint has to come from the context read's internals, which means the
	// handoff is not followable from the CLI alone. Naming a command that does not
	// produce the value would send the caller in a circle.
	reviewPrerequisite := &HandoffPrerequisite{
		Command:          commandKnowledgeContext,
		Produces:         "-data-design-candidate-fingerprint",
		Why:              "no CLI command publishes this fingerprint: knowledge-context computes the business-identity candidates but emits only dataDesign.fingerprint, so this handoff cannot be completed from the CLI alone",
		ReachableFromCLI: false,
	}
	switch step {
	case StepAuthorCandidateKey:
		return []OwnerHandoff{{
			Command:       commandKnowledgeDataDesignReview,
			CandidateKind: "business-identity",
			Carries:       "the accepted Data whose business key is still a structural candidate, and the physical constraints that could supply one",
			DoesNotCarry:  "the decision that the structural candidate is the business key; that is the Owner's",
			SubjectKind:   subjectKind,
			SubjectID:     subjectID,
			Prerequisite:  reviewPrerequisite,
			Followable:    false,
		}}
	case StepModelTable:
		return []OwnerHandoff{
			{
				Command:       commandKnowledgeDataDesignReview,
				CandidateKind: "business-identity",
				Carries:       "the projected candidate Data for an unadopted table, for an Owner to review as a candidate",
				DoesNotCarry:  "acceptance of the projection; a candidate is evidence, not a decision",
				Prerequisite:  reviewPrerequisite,
				Followable:    false,
			},
			{
				Command:      commandThreeElementReaIntake,
				Carries:      "the observation that an unadopted table exists, when the caller has outside evidence to supply alongside it",
				DoesNotCarry: "any claim that outside evidence describes this table correctly",
				Followable:   true,
			},
		}
	case StepReconcileMapping:
		return []OwnerHandoff{{
			Command:      commandObservedSchemaRead,
			Carries:      "the need for a fresh catalog read, because the declaration and the observation disagree and neither is automatically right",
			DoesNotCarry: "the decision which side is correct; re-reading is what makes that decidable",
			Followable:   true,
		}}
	case StepMapData:
		return []OwnerHandoff{{
			Command:      commandObservedSchemaRead,
			Carries:      "the accepted Data that has no Persistence Mapping, so the caller can confirm the physical table before writing one",
			DoesNotCarry: "the Mapping itself; a plan never writes a declaration",
			Followable:   true,
		}}
	}
	return nil
}

// ownerForRelationStep is ownerForStep for the relation report. The relation
// steps are separate kinds, so they get their own reading rather than a
// conversion that would lose which side is missing.
func ownerForRelationStep(step RelationNextStep) []OwnerHandoff {
	// The same prerequisite as the table handoff: the review command takes a
	// candidate by fingerprint, which this plan does not compute.
	reviewPrerequisite := &HandoffPrerequisite{
		Command:          commandKnowledgeContext,
		Produces:         "-data-design-candidate-fingerprint",
		Why:              "no CLI command publishes this fingerprint: knowledge-context computes the business-identity candidates but emits only dataDesign.fingerprint, so this handoff cannot be completed from the CLI alone",
		ReachableFromCLI: false,
	}
	switch step {
	case RelationStepDeclareRelation, RelationStepDeclareAndStore:
		return []OwnerHandoff{{
			Command:       commandKnowledgeDataDesignReview,
			CandidateKind: "business-identity",
			Carries:       "a foreign key the existing system physically enforces but no accepted Relation declares",
			DoesNotCarry:  "the decision that the physical link is a business relation, or which direction it means",
			Prerequisite:  reviewPrerequisite,
			Followable:    false,
		}}
	case RelationStepStoreRelation:
		return []OwnerHandoff{{
			Command:      commandObservedSchemaRead,
			Carries:      "an accepted Relation that no Mapping stores, so the caller can confirm the physical columns before adding relation storage",
			DoesNotCarry: "the relation storage itself",
			Followable:   true,
		}}
	}
	return nil
}
