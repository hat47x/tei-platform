package studiohost

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// This file is the Studio's execution entrance for a DERIVED write operation.
//
// Every other Studio entrance in this package is a read projection; the
// command entrances run a Pattern's capability. This one is different: it takes
// the operation ID the surface derived, reads the binding that derivation named,
// and invokes that capability through the existing driver chain. No Pattern is
// involved, because a derived operation has none - which is exactly the gap the
// design record measured (plan/design/DERIVED_CRUD_OPERATION_DESIGN_2026-11.md,
// section "W5とW7の間に残る隙間").
//
// What this entrance does NOT do:
//
//   - It does not decide whether the write is allowed. The Host composes an
//     ExecutionService or it does not; when it does not, this answer is a
//     refusal, not a silent no-op.
//   - It does not accept an operation the surface did not derive. The binding is
//     read from the same derivation a reader saw, so a caller cannot name an
//     operation the screen never showed.
//   - It does not report a successful write as Meaning acceptance. The result
//     says what the implementation answered; Owner acceptance and Grant stay
//     with their owners.

// ExecutionService is the host-composed capability that actually runs a write.
//
// It is an interface rather than a concrete adapter because the Host decides
// which adapter serves which binding; the Studio must not import a database
// driver and choose a provider itself. A Host that composes none answers
// EXECUTION_UNSERVICEABLE, which is the honest state every unbound write is in.
type ExecutionService interface {
	// Invoke runs the capability the derived binding names and returns the
	// business result. An execution error means the write did not complete and
	// its effect is unknown to the service.
	Invoke(ctx context.Context, applicationID, capabilityID core.CanonicalID, inputs map[string]any) (capabilityinvoke.BusinessResult, error)
}

// DerivedOperationRunResponse is the answer to one derived write.
//
// OK reports that the operation completed and answered. A business refusal
// (duplicate, stale expected state, validation rejection) is a VALUE with an
// outcome word, not a Failure: the operation ran and said no. Failure means it
// did not run, or ran and could not be attributed.
type DerivedOperationRunResponse struct {
	OK      bool                      `json:"ok"`
	Value   *DerivedOperationRunValue `json:"value,omitempty"`
	Failure *Failure                  `json:"failure,omitempty"`
}

// DerivedOperationRunValue is what a completed derived write answered.
type DerivedOperationRunValue struct {
	// Operation is the derived operation ID the caller named, echoed so a
	// caller can attribute the answer without re-deriving it.
	Operation string `json:"operation"`
	// Binding is the capability the derivation named. It is the identity the
	// result belongs to; a screen shows it next to the outcome.
	Binding string `json:"binding"`
	// Outcome is the declared business word the capability answered with.
	// It is not invented here: capabilityinvoke refuses an undeclared word, so
	// a value that reaches this field is one the contract carries.
	Outcome core.LocalName `json:"outcome"`
	// Payload is the capability's own result payload, passed through unchanged.
	Payload any `json:"payload,omitempty"`
}

// ExecuteDerivedOperation runs the write the derived surface named for one
// operation of one application.
//
// The order of checks is deliberate. The workspace allowlist is checked first,
// because it is the boundary every other entrance also respects. Then the write
// service is resolved, so a Host that composes no writer does not pay for a
// workspace load and cannot accidentally appear to have tried. Then the
// operation must be one the surface derives: a caller cannot reach a capability
// the screen never showed.
func (h *ReadOnly) ExecuteDerivedOperation(workspaceID, applicationID, operationID string, inputs map[string]any) DerivedOperationRunResponse {
	root, denied := h.workspace(workspaceID)
	if denied != nil {
		return DerivedOperationRunResponse{Failure: denied}
	}
	service, failure := h.executionFor(root)
	if failure != nil {
		return DerivedOperationRunResponse{Failure: failure}
	}
	trimmedApplication := strings.TrimSpace(applicationID)
	trimmedOperation := strings.TrimSpace(operationID)
	if trimmedApplication == "" || trimmedOperation == "" {
		return DerivedOperationRunResponse{Failure: businessRejection(
			"INVALID_ARGUMENT",
			"running a derived operation requires both an application ID and an operation ID",
		)}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return DerivedOperationRunResponse{Failure: operationFailure(err)}
	}
	// The screen derived the operation from the World it just loaded; the
	// execution service was composed from the World at startup. When those two
	// worlds differ, the old composition would run the OLD contract under the
	// NEW operation identity: refuse before any effect instead of reinterpreting
	// the old screen as the new model (#8364, 12/12 addendum).
	if failure := executionWorldMismatch(loaded, service); failure != nil {
		return DerivedOperationRunResponse{Failure: failure}
	}

	// The binding comes from the derivation a reader already saw. Reading it
	// here rather than accepting a caller-supplied capability is what keeps the
	// executed identity the same one the screen displayed.
	surface := operations.DeriveOperationSurface(loaded.World, trimmedApplication)
	var named *operations.Operation
	for i := range surface.Operations {
		if surface.Operations[i].ID == trimmedOperation {
			named = &surface.Operations[i]
			break
		}
	}
	if named == nil {
		return DerivedOperationRunResponse{Failure: businessRejection(
			"OPERATION_NOT_DERIVED",
			"the requested operation is not derived for this application",
		)}
	}
	if failure := runnableDerivedOperation(named); failure != nil {
		return DerivedOperationRunResponse{Failure: failure}
	}
	if failure := refuseMalformedVersion(loaded.World, core.CanonicalID(trimmedApplication), named, inputs); failure != nil {
		return DerivedOperationRunResponse{Failure: failure}
	}
	// A create whose operation form cannot be derived cannot be checked against
	// the declaration. Do not invoke a write with inputs nobody could check:
	// refuse it before the service sees it.
	if named.Kind == "create" {
		if _, formErr := operations.BuildOperationForm(loaded.World, core.CanonicalID(trimmedApplication), core.CanonicalID(named.ID)); formErr != nil {
			return DerivedOperationRunResponse{Failure: businessRejection(
				"OPERATION_NOT_DERIVED",
				"the create operation form cannot be derived, so its inputs cannot be checked: "+formErr.Error(),
			)}
		}
	}
	// A create request is checked against the operation's own form before the
	// execution service runs, so a missing input, an empty required value or a
	// value of the wrong declared type is a business input refusal with no
	// write attempted instead of a database constraint failure after the DML
	// started.
	checked, failure := validateDerivedCreateInputs(loaded.World, core.CanonicalID(trimmedApplication), core.CanonicalID(named.ID), inputs)
	if failure != nil {
		return DerivedOperationRunResponse{Failure: failure}
	}
	inputs = checked
	if failure := refuseUnstatedReads(loaded.World, core.CanonicalID(trimmedApplication), named, inputs); failure != nil {
		return DerivedOperationRunResponse{Failure: failure}
	}
	if failure := refuseEmptiedRequired(loaded.World, named, inputs); failure != nil {
		return DerivedOperationRunResponse{Failure: failure}
	}

	result, err := service.Invoke(
		context.Background(),
		core.CanonicalID(trimmedApplication),
		core.CanonicalID(named.Binding),
		stringMapToAny(inputs),
	)
	if err != nil {
		// The service could not complete the invocation. Whether anything was
		// applied is not decidable from here, so the failure says the effect is
		// unknown instead of claiming nothing ran.
		return DerivedOperationRunResponse{Failure: executionFailureFor(err, standardWriteProven(service))}
	}
	// The outcome word is the contract's, checked by capabilityinvoke. Passing
	// it through unchanged is what lets a screen show the declared result
	// rather than a second vocabulary this entrance invented.
	return DerivedOperationRunResponse{OK: true, Value: &DerivedOperationRunValue{
		Operation: named.ID,
		Binding:   named.Binding,
		Outcome:   result.Outcome,
		Payload:   result.Payload,
	}}
}

// Execution error code for this entrance. It is a technical failure with an
// unknown effect, which is why it is not a business rejection.
const derivedOperationExecutionFailureCode = "DERIVED_OPERATION_EXECUTION_FAILED"

// runnableDerivedOperation refuses an operation this entrance must not run. It
// lives in one place so the handler and the tests read the same conditions.
//
// A declared or overridden operation is authored intent, not a derived standard
// operation: executing it here would take the declaration's binding and effects
// without going through the route that declared them (an interaction command,
// an acceptance, or the owning Writer). The derived-write entrance therefore
// runs origin "derived" only.
func runnableDerivedOperation(operation *operations.Operation) *Failure {
	if operation.Origin != "derived" {
		return businessRejection(
			"OPERATION_NOT_DERIVED",
			"the surface operation is "+quoteOrigin(operation.Origin)+
				"; this entrance runs derived operations only",
		)
	}
	// A read never runs through this entrance: it declares no effect, and
	// executing one would give a projection write authority it does not have.
	// This check precedes the binding check because a read is refused for what
	// it IS, not for lacking an executor — saying "unbound" would suggest that
	// wiring one would make a projection runnable here.
	if operation.Kind == "list" || operation.Kind == "read" {
		return businessRejection(
			"OPERATION_NOT_WRITE",
			"this entrance runs write operations only; a read is a projection",
		)
	}
	if operation.Binding == "" {
		// The surface says no executor exists for this operation. Reporting it
		// as an execution failure would suggest the write was attempted; the
		// honest answer is that nothing is wired.
		return businessRejection(
			"OPERATION_UNBOUND",
			"the derived operation declares no execution binding; no capability is wired to it",
		)
	}
	return nil
}

// refuseMalformedVersion refuses a stated row version that no int64 column can
// hold, or that the written mapping has no version to compare with. It answers
// before the service is invoked, so it can say nothing was written; an error the
// service returns proves no such thing and stays unknown.
func refuseMalformedVersion(world ir.World, application core.CanonicalID, operation *operations.Operation, inputs map[string]any) *Failure {
	const name = operations.DeclaredUpdateExpectedVersionField
	// An explicit null states no version, as an omitted one does.
	stated := inputs[name]
	if stated == nil || (operation.Kind != "update" && operation.Kind != "save_collection") {
		return nil
	}
	form, err := operations.BuildOperationForm(world, application, core.CanonicalID(operation.ID))
	if err != nil {
		return nil // the writer answers for an operation without a form
	}
	if !slices.ContainsFunc(form.ReadPreconditions, func(p operations.ReadPrecondition) bool { return p.Name == name }) {
		return businessRejection("INVALID_ARGUMENT", fmt.Sprintf(
			"この操作が書くデータは版を宣言していないので、%s（読んだときの版）を比べられません。何も書き込んでいません", name))
	}
	text, ok := stated.(string)
	if !ok {
		return nil // the writer reads a value that is not text
	}
	if _, err := strconv.ParseInt(strings.TrimSpace(text), 10, 64); err != nil {
		return businessRejection("INVALID_ARGUMENT", fmt.Sprintf(
			"%s（読んだときの版）は整数で入力してください。何も書き込んでいません", name))
	}
	return nil
}

// refuseUnstatedReads refuses an update that names a value to write without the
// value the caller read for it. The writer refuses it too, but an error from the
// service cannot say that nothing was written; here it can.
func refuseUnstatedReads(world ir.World, application core.CanonicalID, operation *operations.Operation, inputs map[string]any) *Failure {
	if operation.Kind != "update" {
		return nil
	}
	// A written mapping that declares a version needs no read values. Another
	// database mapping the same data is not written and must not ask for them.
	form, err := operations.BuildOperationForm(world, application, core.CanonicalID(operation.ID))
	if err == nil && slices.ContainsFunc(form.ReadPreconditions, func(p operations.ReadPrecondition) bool {
		return p.Name == operations.DeclaredUpdateExpectedVersionField
	}) {
		return nil
	}
	for _, mapping := range world.Persistence {
		if string(mapping.SemanticData) != operation.Target {
			continue
		}
		var written []core.CanonicalID
		for _, column := range mapping.Columns {
			if _, named := inputs[string(column.Attribute)]; named && !slices.Contains(mapping.PrimaryKey, column.Attribute) {
				written = append(written, column.Attribute)
			}
		}
		missing := operations.UnstatedReads(mapping, written, func(attribute core.CanonicalID) bool {
			_, stated := inputs["expected:"+string(attribute)]
			return stated
		})
		if len(missing) > 0 {
			return businessRejection("PRECONDITION_REQUIRED", fmt.Sprintf(
				"%s を読んだときの値がありません。読んだ値を expected:%s に入れてください（値がなかったときはnull）。何も書き込んでいません", missing[0], missing[0]))
		}
	}
	return nil
}

// refuseEmptiedRequired refuses an update that empties an item declared required,
// as a create does. A row that already holds no value can still be saved as read.
func refuseEmptiedRequired(world ir.World, operation *operations.Operation, inputs map[string]any) *Failure {
	if operation.Kind != "update" {
		return nil
	}
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			if string(data.ID) != operation.Target {
				continue
			}
			for _, attribute := range data.Attributes {
				value, named := inputs[string(attribute.ID)]
				if !attribute.Required || !named || (value != nil && value != "") {
					continue
				}
				if read, stated := inputs["expected:"+string(attribute.ID)]; stated && read == value {
					continue
				}
				return businessRejection("INVALID_COMMAND_INPUT", fmt.Sprintf(
					"%s は必須です。空にはできません。何も書き込んでいません", attribute.ID))
			}
		}
	}
	return nil
}

func quoteOrigin(origin string) string {
	if origin == "" {
		return "not a derived operation"
	}
	return "origin " + origin
}

// executionFailureFor exists so the classification of this entrance's failures
// is written once. When the Host has proven that the service is the standard
// write composition with nothing wrapped around it, the error's existing
// failure contract is read by the same helper the Command boundary uses. With
// no proof (including a wrapper that embeds a standard service), the fixed
// unknown answer is kept: a wrapper may already have written rows.
func executionFailureFor(err error, proven bool) *Failure {
	if proven {
		return commandFailure(derivedOperationExecutionFailureCode, "derived-operation", err.Error(), err)
	}
	return &Failure{
		Code:          derivedOperationExecutionFailureCode,
		Stage:         "derived-operation",
		Message:       err.Error(),
		Kind:          "technical_failure",
		Retryable:     "lookup_first",
		EffectUnknown: true,
	}
}

// executionFor resolves the write service for one trusted root.
//
// A per-root service in RootServices takes precedence over the host-level
// ReadOnly.Execution: a Host that treats one workspace as writable and another
// as read-only must not have a single composed writer reach the read-only one.
// When neither is present the entrance answers EXECUTION_UNSERVICEABLE, which is
// the honest state of a Studio build that was not given a database.
func (h *ReadOnly) executionFor(root string) (ExecutionService, *Failure) {
	if h.services != nil {
		// A factory error is a failure to compose this root, not a refusal of the
		// write: the Host said it serves this root and then could not. That is a
		// technical failure, and the effect is known-empty because nothing ran.
		services, err := h.services(root)
		if err != nil {
			return nil, commandFailure("root services could not be composed", "execution-composition", err.Error(), err)
		}
		if services.Execution != nil {
			return services.Execution, nil
		}
	}
	if h.Execution != nil {
		return h.Execution, nil
	}
	return nil, businessRejection(
		"EXECUTION_UNSERVICEABLE",
		"this host composes no write execution service; a derived write cannot run here",
	)
}

// stringMapToAny widens the value map a renderer sends into the map[string]any
// a capability invocation takes. It is a widening, not a parse: the entrance
// does not coerce "1" to a number, because doing so would let a screen decide a
// value's type the model never stated.
//
// The map a renderer sends is map[string]any in the Wails envelope even though
// most of its values are strings, because a save_collection's detail set is a
// JSON array the renderer already parsed: re-stringifying it here would make
// the binding receive text where the model declared a set of rows.
func stringMapToAny(values map[string]any) map[string]any {
	if len(values) == 0 {
		return nil
	}
	return values
}

// DriverExecutionService adapts a driver.Resolver plus an adapter resolver into
// the ExecutionService the Studio host composes. It is the one place that
// connects the Studio to the existing execution chain, so the chain a CLI uses
// and the chain a screen uses cannot drift.
type DriverExecutionService struct {
	Resolver driver.Resolver
	Adapters driver.BindingAdapterResolver
	// WorldFingerprint is the World the adapters were composed from
	// (operations.WorkspaceProjectionFingerprints' world half). An entrance
	// compares it with the World it loaded for this request; empty means the
	// host did not state one, and no comparison is possible.
	WorldFingerprint string
	// StandardWriteProvenance is non-empty only when writeentry composed this
	// service directly from the standard adapters, with no wrapper between the
	// adapters and this entrance. The builder sets the value; empty means the
	// Host did not say so. The Studio entrance reads an error's failure contract
	// only when the concrete service is this type and names this proof.
	StandardWriteProvenance string
}

// StandardWriteProof is the value writeentry puts in
// DriverExecutionService.StandardWriteProvenance when it composed the standard
// adapters without a wrapper. It is not a security token; it is the statement
// that the entrance is allowed to read the failure contract carried by errors.
const StandardWriteProof = "writeentry/standardadapter/unwrapped"

// standardWriteProven reports that the service is the concrete standard
// composition that names the proof. A wrapper type that embeds
// DriverExecutionService is not this type, so it cannot make its own errors
// look like a standard adapter's by inheriting a method or a field.
func standardWriteProven(service ExecutionService) bool {
	switch s := service.(type) {
	case DriverExecutionService:
		return s.StandardWriteProvenance == StandardWriteProof
	case *DriverExecutionService:
		return s != nil && s.StandardWriteProvenance == StandardWriteProof
	default:
		return false
	}
}

// Invoke runs the capability through driver.Resolver.InvokeCapability.
func (s DriverExecutionService) Invoke(ctx context.Context, applicationID, capabilityID core.CanonicalID, inputs map[string]any) (capabilityinvoke.BusinessResult, error) {
	if s.Adapters == nil {
		return capabilityinvoke.BusinessResult{}, fmt.Errorf("no adapter resolver is composed for this host")
	}
	invocation, err := s.Resolver.InvokeCapability(ctx, applicationID, capabilityID, s.Adapters, inputs)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	return invocation.Result, nil
}

// StoredDigest answers the digest READ half through the same adapter resolver
// the write goes through, when that resolver can read detail sets. It is
// declared here so a Host that composes an adapter resolver which implements
// DigestResolver is reachable from the digest entrance without a second
// composition of the same adapters.
func (s DriverExecutionService) StoredDigest(ctx context.Context, capability core.CanonicalID, parentKey string) (string, error) {
	resolver, ok := s.Adapters.(DigestResolver)
	if !ok {
		return "", fmt.Errorf("the composed adapter resolver cannot read detail-set digests")
	}
	return resolver.StoredDigest(ctx, capability, parentKey)
}

// ExecutionWorldIdentity is what an execution service implements when it can
// state the World it was composed from. The entrances compare that identity
// with the World they load for a request: a difference means the running
// composition and the displayed model are different revisions, which is refused
// before any effect. A service that cannot state its World (for example a Host
// assembled by hand) is not comparable; that limit is the Host's, and the
// entrances keep working as before.
type ExecutionWorldIdentity interface {
	ExecutionWorldFingerprint() string
}

// ExecutionWorldFingerprint states the World this service was composed from.
func (s DriverExecutionService) ExecutionWorldFingerprint() string {
	return s.WorldFingerprint
}

// executionWorldMismatch compares the request's loaded World with the World the
// service was composed from, using the existing projection fingerprint
// (operations.WorkspaceProjectionFingerprints) rather than a new version scheme.
// It returns nil when the service states no identity or the worlds agree.
//
// The check is a fresh read compared with the startup composition: it narrows
// the window in which a workspace edit runs an old contract, but it is NOT an
// atomic guarantee. A process that reads, passes the check, and then writes can
// still race a filesystem edit; the limit is stated in the design record.
func executionWorldMismatch(loaded workspace.Result, service ExecutionService) *Failure {
	identity, ok := service.(ExecutionWorldIdentity)
	if !ok {
		return nil
	}
	wanted := identity.ExecutionWorldFingerprint()
	if wanted == "" {
		return nil
	}
	// The World fingerprint is the world half of the existing projection pair;
	// the source index is not needed for it, so an empty index is passed and the
	// world half is used.
	current, _, err := operations.WorkspaceProjectionFingerprints(loaded.World, sourceindex.Index{})
	if err != nil {
		return operationFailure(fmt.Errorf("fingerprint the loaded world: %w", err))
	}
	if current == wanted {
		return nil
	}
	return businessRejection(
		"EXECUTION_WORLD_MISMATCH",
		"the model this request was derived from differs from the world the write service was composed from; nothing ran. Reload the workspace (restart the write service) and read the operation and digest again - the old screen is not reinterpreted as the new model",
	)
}
