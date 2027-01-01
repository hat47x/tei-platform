package operations

import (
	"tei/internal/core"
	"tei/internal/ir"
)

// ExecutionProfile is what an execution environment has to know about one
// capability before it decides where that capability's work may run. It is a
// read-only projection: the facts it carries are the ones the operation
// contract already publishes, derived from the same declarations by the same
// functions, so a planner and a contract reader cannot disagree.
type ExecutionProfile struct {
	// Capability is the canonical id the profile was derived for.
	Capability core.CanonicalID `json:"capability"`
	// Class is the closed execution class from the operation contract.
	Class string `json:"class"`
	// ClassBasis names the declarations that decided the class.
	ClassBasis string `json:"classBasis"`
	// Delegation is the remote-realization declaration, if any.
	Delegation ExecutionDelegation `json:"delegation"`
	// Eligible states whether this capability's work may be handed to an
	// external execution environment that answers only "admitted".
	Eligible bool `json:"eligible"`
	// EligibilityReason says why, naming what would be lost either way.
	EligibilityReason string `json:"eligibilityReason"`
}

// ExecutionProfileForCapability derives the profile of one declared
// capability. A capability the World does not declare is reported as not
// found; an empty profile would be read as "no constraints".
func ExecutionProfileForCapability(world ir.World, capabilityID core.CanonicalID) (ExecutionProfile, bool) {
	capability, ok := capabilityFor(world, capabilityID)
	if !ok {
		return ExecutionProfile{}, false
	}
	effect := executionEffectContract(capability)
	// A capability-level profile has no operation identity to select among
	// several Patterns that declare the same capability; its delegation stays
	// the capability-level lookup. Operation-level Execution uses the
	// operation's declared Pattern basis instead.
	delegation := executionDelegationFor(world, "", string(capabilityID), "")
	class, basis := executionClassFor(effect, delegation)
	eligible, reason := delegationEligibility(class, effect)
	return ExecutionProfile{
		Capability:        capabilityID,
		Class:             class,
		ClassBasis:        basis,
		Delegation:        delegation,
		Eligible:          eligible,
		EligibilityReason: reason,
	}, true
}

// delegationEligibility answers whether a capability's work may be handed to
// an execution environment whose answer is only an admission.
//
// The rule is the one this project states everywhere else: an admission is not
// an execution result. Work with a declared data effect therefore stays where
// the effect can be observed, whatever endpoint it also declares. Work with no
// effect may be handed over because nothing has to be observed afterwards, and
// its answer is the result itself.
//
// It does not read a declaration that does not exist: a capability that declares
// no effect is not read as "declares no effect on purpose", and a bound endpoint
// is not read as authorization to send work there.
func delegationEligibility(class string, effect ExecutionEffectContract) (bool, string) {
	if effect.Mode == "declared" {
		return false, "the capability declares a data effect (" + effect.Kind + " " + effect.Data + "); an execution environment that answers only an admission cannot tell whether the effect landed, and a run that reported success from the admission would lose the effect's record"
	}
	if class == ExecutionClassExternalCall {
		return true, "the capability declares no data effect and its command pattern already names the endpoint; the work is a call whose answer is the result, so no effect has to be observed afterwards"
	}
	return true, "the capability declares no data effect, so its answer is the result and nothing has to be observed after it runs"
}
