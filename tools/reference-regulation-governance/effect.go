package reggov

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/security/effectcommit"
	"tei/internal/security/effectcommit/commandadapter"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic"
)

// The capabilities this reference execution drives are the example's own
// declarations in examples/regulation-governance. It does not declare a second
// command boundary, a second authority or a second store: the call goes through
// the product's command.Invoker and the product's effect-commit boundary.
const (
	effectApplication = "governance_administration"

	grantPattern    = "governance_administration.grant_exception"
	grantCapability = "governance.exception.grant"
	grantAction     = "create"

	revokePattern    = "governance_administration.revoke_exception"
	revokeCapability = "governance.exception.revoke"
	revokeAction     = "update"

	effectResource = "governance.exception"
	effectSubject  = "governance-admin"
)

// exceptionRecord is one exception's declared attributes. The field names are
// the Semantic attributes' local names; the fixture's owner routine reads them
// out of the payload and the two boundary tables record them.
type exceptionRecord struct {
	ExceptionID  string `json:"exceptionId"`
	ClauseID     string `json:"clauseId"`
	ScopeRef     string `json:"scopeRef"`
	ValidFrom    string `json:"validFrom"`
	ValidTo      string `json:"validTo"`
	ApprovedOn   string `json:"approvedOn"`
	RevokedOn    string `json:"revokedOn,omitempty"`
	RequestedBy  string `json:"requestedBy"`
	ApprovedBy   string `json:"approvedBy"`
	ApproverRole string `json:"approverRole"`
}

// effectRequest is one operation's identity, scope and payload. The caller that
// holds the authorization decision fixes all three; this type only carries them.
type effectRequest struct {
	Request    effectcommit.Request
	Grant      legacyauthorization.AuthorizationGrant
	Capability string
}

// grantRequest builds the effect-commit request for granting one exception.
//
// The operation id is derived from the exception's own identity, so a re-send of
// the same grant reaches the same receipt instead of creating a second
// exception. ExpectedVersion is the resource row's version, which the fixture
// starts at 0 and each applied operation advances by one.
func grantRequest(record exceptionRecord, expectedVersion uint64) (effectRequest, error) {
	return buildEffectRequest(record, grantCapability, grantAction,
		fmt.Sprintf("governance-exception/%s/grant", record.ExceptionID), expectedVersion)
}

// revokeRequest builds the effect-commit request for revoking one exception.
// The revocation moment is part of the operation id: revoking the same
// exception again at a different moment is a new attempt at the same business
// fact, not a replay of the first one.
func revokeRequest(record exceptionRecord, expectedVersion uint64) (effectRequest, error) {
	return buildEffectRequest(record, revokeCapability, revokeAction,
		fmt.Sprintf("governance-exception/%s/revoke/%s", record.ExceptionID, record.RevokedOn), expectedVersion)
}

func buildEffectRequest(record exceptionRecord, capability, action, operationID string, expectedVersion uint64) (effectRequest, error) {
	payload, err := json.Marshal(record)
	if err != nil {
		return effectRequest{}, err
	}
	return effectRequest{
		Request: effectcommit.Request{
			Scope: effectcommit.Scope{
				Application: effectApplication,
				Capability:  capability,
				Subject:     effectSubject,
				Action:      action,
				Resource:    effectResource,
			},
			OperationID:     operationID,
			ExpectedVersion: expectedVersion,
			Payload:         payload,
		},
		Grant:      grant(action),
		Capability: capability,
	}, nil
}

// grant is the authority the caller holds for one capability. The epochs are
// the values the fixture installs in the authority row; a real Host would read
// them from its authority store in the same transaction.
func grant(action string) legacyauthorization.AuthorizationGrant {
	return legacyauthorization.AuthorizationGrant{
		SubjectID: effectSubject,
		Action:    action,
		Resource:  effectResource,
		Epochs: &legacyauthorization.AuthorityEpochs{
			Source:      fixtureSource,
			SubjectLink: 1,
			Membership:  1,
			Policy:      1,
		},
	}
}

const fixtureSource = "reference/fixture"

// decisions this reference execution reports. They keep the answers the command
// boundary can give apart instead of merging them into "failed":
//
//   - unauthorized: the command boundary's authorizer refused before the effect
//   - businessRefused: the owner routine refused the business conditions
//   - conflict: the resource version or the operation identity did not match
//   - unknown: the outcome could not be determined (never reported as refused)
//
// The classification walks the cause chain because the product's Invoker wraps
// an executor failure into COMMAND_EXECUTION_FAILED; the owner's refusal is the
// cause, not a new code. This is the reference execution's reading, not a claim
// that the product classifies every entrance this way (see #8018).
type decisions string

const (
	decisionCommitted       decisions = "committed"
	decisionReplayed        decisions = "replayed"
	decisionUnauthorized    decisions = "unauthorized"
	decisionBusinessRefused decisions = "business-refused"
	decisionConflict        decisions = "conflict"
	decisionUnknown         decisions = "unknown"
)

func classify(err error) decisions {
	if err == nil {
		return decisionCommitted
	}
	if command.EffectMayBeUnknown(err) {
		return decisionUnknown
	}
	var execution *command.ExecutionError
	if errors.As(err, &execution) && execution.Code == "COMMAND_UNAUTHORIZED" {
		return decisionUnauthorized
	}
	if errors.Is(err, effectcommit.ErrBusinessDenied) {
		return decisionBusinessRefused
	}
	if errors.Is(err, effectcommit.ErrResourceConflict) {
		return decisionConflict
	}
	return decisionUnknown
}

// commandFor names the declared pattern, capability and input for one effect
// capability. A capability this example does not declare is not silently run.
func commandFor(capability string) (pattern, input string, ok bool) {
	switch capability {
	case grantCapability:
		return grantPattern, "grant", true
	case revokeCapability:
		return revokePattern, "revoke", true
	}
	return "", "", false
}

// runExecute performs one operation through the product's command boundary.
//
// The invoker is built per operation because the command boundary fixes the
// operation id, expected version, payload and grant on the executor that the
// authorized caller chose; they are not inputs the model may vary.
func runExecute(ctx context.Context, world ir.World, provider effectcommit.Provider, prepared effectRequest, authorized bool) decisions {
	pattern, input, ok := commandFor(prepared.Capability)
	if !ok {
		return decisionUnknown
	}
	invoker := newEffectInvoker(world, provider, prepared, authorized)
	_, err := invoker.Invoke(ctx, command.Request{
		Application: effectApplication,
		Pattern:     core.CanonicalID(pattern),
		Capability:  core.CanonicalID(prepared.Capability),
		Inputs:      map[string]string{input: "EX-1"},
	})
	return classify(err)
}

// newEffectInvoker composes the product command boundary around the effect
// executor. The command boundary keeps its own authorizer; a concern plan is
// applied outside it (see the S4 acceptance), never in place of it.
func newEffectInvoker(world ir.World, provider effectcommit.Provider, prepared effectRequest, authorized bool) command.Invoker {
	allow := command.AllowListAuthorizer{core.CanonicalID(prepared.Capability)}
	if !authorized {
		allow = command.AllowListAuthorizer{}
	}
	return command.Invoker{
		World:      world,
		Authorizer: allow,
		UnitOfWork: &command.MemoryUnitOfWork{},
		Executor: commandadapter.Executor{
			Runner:          effectcommit.Runner{Provider: provider},
			Grant:           prepared.Grant,
			OperationID:     prepared.Request.OperationID,
			ExpectedVersion: prepared.Request.ExpectedVersion,
			Payload:         prepared.Request.Payload,
			Effect:          declaredEffect(prepared.Capability),
		},
	}
}

// declaredEffect is the capability's declared effect, which the executor reports
// to the command boundary. A wrong value is refused by the boundary itself.
func declaredEffect(capability string) *semantic.DataEffect {
	if capability == revokeCapability {
		return &semantic.DataEffect{Kind: semantic.DataEffectUpdate, Data: effectResource}
	}
	return &semantic.DataEffect{Kind: semantic.DataEffectCreate, Data: effectResource}
}
