package execution

import (
	"tei/internal/externalcall"
)

// DelegationLookup states how a step whose work was handed to a declared
// remote endpoint is looked up when an earlier attempt left its outcome
// unknown.
//
// It is a projection of the vocabulary that already exists: the external call
// boundary records exactly three lookup outcomes (lookup-observed,
// lookup-not-found, lookup-error), and the plan runner asks its resolver
// exactly three questions (applied, not-applied, undecidable). The two are the
// same three cases, so the answer names the external words next to the plan's
// answer rather than inventing a fourth word or a second meaning.
//
// It does not decide what the remote answer *means*. Reading the business
// answer body out of a lookup is a decision this projection leaves where it
// already is (the external call boundary's own answer, and the owner's
// undecided question about carrying it). A caller that treats "lookup-observed"
// as "the business completed" would be reading more than this says.
type DelegationLookup struct {
	// Kind names the mechanism the lookup uses.
	Kind string `json:"kind"`
	// Observed is what an observed answer means to the plan: the effect
	// landed, so the step is settled and must not run again.
	Observed string `json:"observed"`
	// NotFound means nothing was sent under the identity that was asked about,
	// so there is no effect to duplicate and the step may run again.
	NotFound string `json:"notFound"`
	// Error means the lookup could not tell. The run blocks with the lookup's
	// own words instead of choosing one of the other two answers.
	Error string `json:"error"`
	// NotDecided names what this projection deliberately does not answer.
	NotDecided string `json:"notDecided"`
}

// delegationLookup is the lookup contract every declared remote binding
// carries. The external vocabulary is read from its own package, so the words
// here cannot drift from the words the boundary records.
func delegationLookup() *DelegationLookup {
	return &DelegationLookup{
		Kind:       "external-call-lookup",
		Observed:   externalcall.OutcomeLookupObserved,
		NotFound:   externalcall.OutcomeLookupNotFound,
		Error:      externalcall.OutcomeLookupError,
		NotDecided: "whether a lookup answer carries the business answer body, and how that body would be compared with the declared output; the lookup's state, digest and conformance are not the business answer",
	}
}

// lookupFor returns the lookup contract of a step, or nil when the step has no
// declared remote binding: a step that runs here has its receipt in the run
// journal and the command lifecycle, not in an external lookup.
func lookupFor(entry string) *DelegationLookup {
	if entry == "" {
		return nil
	}
	return delegationLookup()
}
