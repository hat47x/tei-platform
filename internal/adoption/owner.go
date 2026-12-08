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
	// commandAdoptionPlanModelCandidate is this plan's own candidate-model
	// report: the same snapshot the plan was computed from, with each table's
	// coverage state beside the projection's candidate model. It is the
	// surface that holds the candidate of an unadopted table, one invocation
	// from the arguments this row knows.
	commandAdoptionPlanModelCandidate = "tei adoption-plan -aspect model-candidate"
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
		commandAdoptionPlanModelCandidate,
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
// reviewArgumentsForObject is reviewArguments for a caller that has the object
// name but not a resolved subject. The stage report names tables by their
// physical name, so the subject flags are left for the caller to fill: guessing
// a semantic-data id from a table name would name a subject that may not exist.
func reviewArgumentsForObject(object string) []HandoffArgument {
	return append(reviewArguments("", ""),
		HandoffArgument{
			Flag:      "-subject-kind",
			Value:     "semantic-data",
			ValueFrom: "",
		})
}

// reviewArguments lists the flags a review call needs, split into the values this
// row knows and the one it does not. A caller can concatenate the known ones and
// read the rest from the prerequisite, instead of re-deriving the whole grammar.
func reviewArguments(subjectKind, subjectID string) []HandoffArgument {
	args := []HandoffArgument{
		{Flag: "-data-design-candidate-kind", Value: "business-identity"},
	}
	if subjectKind != "" && subjectID != "" {
		args = append(args,
			HandoffArgument{Flag: "-subject-kind", Value: subjectKind},
			HandoffArgument{Flag: "-subject-id", Value: subjectID})
	}
	// The fingerprint is the one value this plan cannot supply; it names where to
	// read it rather than leaving the caller to guess.
	return append(args, HandoffArgument{
		Flag:      "-data-design-candidate-fingerprint",
		ValueFrom: "knowledge-context -disclose data-design → businessIdentityCandidates[].fingerprint",
	})
}
func ownerForStep(step NextStepKind, subjectKind, subjectID string) []OwnerHandoff {
	// The review command accepts a candidate only by fingerprint. That fingerprint
	// is published: `tei knowledge-context -disclose data-design` emits
	// businessIdentityCandidates, each with a fingerprint and an
	// evidenceRequirementFingerprint, and passing one to the review returns a
	// review packet. Measured round-trip.
	//
	// So the prerequisite is a real step the caller can run, and this row names it
	// rather than claiming the path does not exist.
	reviewPrerequisite := &HandoffPrerequisite{
		Command:          commandKnowledgeContext,
		Produces:         "-data-design-candidate-fingerprint",
		Why:              "the review command accepts a candidate only by fingerprint; run knowledge-context with -disclose data-design to read the candidate fingerprints and their evidenceRequirementFingerprint",
		ReachableFromCLI: true,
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
			Arguments:     reviewArguments(subjectKind, subjectID),
		}}
	case StepModelTable:
		return []OwnerHandoff{
			{
				// The candidate that exists for an unadopted table is the
				// projection of the observed catalog. It is not in the World and
				// was never written, so the review surface does NOT hold it: a
				// candidate there comes from the Workspace's own knowledge
				// context. This handoff names the plan's own candidate-model
				// report, which reads the same snapshot this plan was computed
				// from and puts each table's coverage state beside what TEI
				// would declare — one invocation, no second observation.
				Command:      commandAdoptionPlanModelCandidate,
				Carries:      "the candidate model of the observed tables beside their coverage state, from the same snapshot this plan was computed from (`-aspect model-candidate -observed <snapshot>`)",
				DoesNotCarry: "acceptance of that model; a projection is a candidate, and writing or accepting it is a separate act",
				Followable:   true,
				Arguments: []HandoffArgument{
					{
						Flag:      "-observed",
						ValueFrom: "the saved schema snapshot path this plan was computed from",
					},
				},
			},
			{
				// The same projection rendered as Workspace source text, for a
				// caller who wants to read it in the language a Source is
				// written in rather than as a report.
				Command:      commandObservedSchemaRead,
				Carries:      "the projection rendered as Workspace source text (`-observed <snapshot> -semantic-source`), stating the same candidate in the language a Source is written in",
				DoesNotCarry: "acceptance of that source text, or a write of it; rendering is not authoring",
				Followable:   true,
				Arguments: []HandoffArgument{
					{
						Flag:      "-observed",
						ValueFrom: "the saved schema snapshot path this plan was computed from",
					},
				},
			},
			{
				Command:       commandKnowledgeDataDesignReview,
				CandidateKind: "business-identity",
				Carries:       "the review surface where a business-identity candidate is decided; a table the projection could describe has no candidate there until one is authored",
				DoesNotCarry:  "the projected candidate itself; the projection is not in the World, and acceptance of a projection is not a decision",
				Prerequisite:  reviewPrerequisite,
				Followable:    false,
				Arguments:     reviewArguments("", ""),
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
		Why:              "the review command accepts a candidate only by fingerprint; run knowledge-context with -disclose data-design to read the candidate fingerprints and their evidenceRequirementFingerprint",
		ReachableFromCLI: true,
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
			Carries:      "an accepted Relation that no Mapping stores, confirmed by a fresh read whose snapshot is handed back to `tei adoption-plan -observed <snapshot>`",
			DoesNotCarry: "the relation storage itself; this plan never writes one",
			Followable:   true,
			Arguments: []HandoffArgument{
				{
					Flag:      "-observed",
					ValueFrom: "the fresh snapshot the catalog read writes; hand it back to adoption-plan -observed to re-place the relation",
				},
			},
		}}
	}
	return nil
}
