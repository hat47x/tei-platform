//go:build !tei_repair_only

package main

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"tei/internal/core"
	"tei/internal/driver"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/security/legacyauth"
	"tei/internal/security/legacyauthorization"
	"tei/internal/semantic"
	"tei/internal/semantic/capabilityinvoke"
	"tei/internal/semantic/validationeval"
)

type referenceCommandScenarioRunner struct {
	resolver driver.Resolver
	read     readScenarioRunner
	store    *legacyauth.FixtureStore
	// Reads the legacy users and authorization files for one decision. Every
	// authorization (first check, session effect check, standard hostEffect)
	// uses it, so a grant or a revocation applies on the next submit.
	loadAuthorization func() (*legacyauth.FixtureStore, *legacyauthorization.FixtureRule, error)
	// Checked right before the state change; the constructor installs the
	// standard reauthorize and a Host may replace it (production IAM).
	// The arguments are the authenticated subject and the resource ("order/<id>").
	// Returning errHostEffectDenied is a business denial; any other error
	// means the grant could not be determined.
	hostEffect func(context.Context, string, string) error
	// Opt-in real state. nil keeps the synthetic in-memory Command and its
	// synthetic Observation.
	submitStore orderSubmitStore
	now         time.Time
	// operators is what a rule of kind operator is decided with: the World's
	// declarations and the implementation the Workspace's manifest selected.
	// The zero value keeps the old behaviour of refusing such rules at the
	// validation stage instead of deciding them.
	operators validationeval.Operators
}

// errHostEffectDenied is what a hostEffect returns (possibly wrapped) when the
// subject is not authorized; the Command then ends as authorization-denied.
var errHostEffectDenied = errors.New("host effect not authorized")

func newReferenceCommandScenarioRunner(
	world ir.World,
	usersFixturePath string,
	authorizationFixturePath string,
) (*referenceCommandScenarioRunner, error) {
	loadAuthorization := func() (*legacyauth.FixtureStore, *legacyauthorization.FixtureRule, error) {
		store, err := legacyauth.LoadFixtureStore(usersFixturePath)
		if err != nil {
			return nil, nil, err
		}
		rule, err := legacyauthorization.LoadFixtureRule(authorizationFixturePath)
		if err != nil {
			return nil, nil, err
		}
		return store, rule, nil
	}
	// Loading once here only validates the files at startup (fail fast).
	store, _, err := loadAuthorization()
	if err != nil {
		return nil, err
	}

	runner := &referenceCommandScenarioRunner{
		resolver:          driver.NewResolver(world),
		read:              newReferenceReadScenarioRunner(world),
		store:             store,
		loadAuthorization: loadAuthorization,
		now:               time.Date(2026, 9, 19, 0, 0, 0, 0, time.UTC),
	}
	runner.hostEffect = func(ctx context.Context, subjectID, _ string) error {
		return runner.reauthorize(ctx, subjectID)
	}
	return runner, nil
}

// reauthorize is the standard hostEffect. Right before the state change it
// re-derives the AuthorizationGrant from the current files: a denial returns
// errHostEffectDenied, an unreadable file or a done ctx returns that error.
func (r *referenceCommandScenarioRunner) reauthorize(ctx context.Context, subjectID string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	final, err := r.invokeBusinessAuthorization(ctx, subjectID)
	if err != nil {
		return err
	}
	if final.Mode == capabilityinvoke.ResultOutcome && final.Outcome == "denied" {
		return errHostEffectDenied
	}
	return requireMatchingBusinessGrant(final, subjectID)
}

// ApplicationID returns the Application this runner executes (see referenceReadScenarioRunner).
func (r *referenceCommandScenarioRunner) ApplicationID() string {
	return "order_entry"
}

func (r *referenceCommandScenarioRunner) RunCommand(
	ctx context.Context,
	input commandScenarioInput,
) (commandScenarioResult, error) {
	result := commandScenarioResult{
		ScenarioID:    "order-entry.submit-order-web-slice",
		ApplicationID: "order_entry",
		Stage:         "authentication",
		AuthorityLimits: []string{
			"credential-is-runtime-input-and-is-not-retained-in-result",
			"legacy-auth-fixtures-remain-adapter-owned",
			"validation-rules-come-from-canonical-semantic-world",
			"authorization-denial-is-business-outcome-not-execution-error",
			"command-business-result-does-not-imply-observed-state",
			"observation-is-a-separate-explicit-read",
			"synthetic-command-state-is-not-external-production-state",
		},
		Unresolved: []string{
			"actual-functional-evidence-not-yet-acquired",
			"visual-evidence-not-yet-acquired",
			"actual-external-command-observation-not-acquired",
		},
	}
	if input.LoginID == "" {
		return result, fmt.Errorf("loginId is required")
	}
	if input.Credential == "" {
		return result, fmt.Errorf("credential is required")
	}
	if input.From == "" {
		return result, fmt.Errorf("from is required")
	}
	if input.RowIndex < 0 {
		return result, fmt.Errorf("row index must be non-negative")
	}

	authenticationAdapter := legacyauth.Adapter{
		Store:    r.store,
		Verifier: referenceCredentialVerifier{},
		Now:      func() time.Time { return r.now },
	}
	authentication, err := r.resolver.InvokeCapability(
		ctx,
		core.MustCanonicalID("order_entry"),
		core.MustCanonicalID("security.authenticate"),
		bindingAdapterResolverFunc(func(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
			if binding.Identity() != "order_entry/security.authenticate" {
				return nil, fmt.Errorf("unexpected Authentication Binding %s", binding.Identity())
			}
			return authenticationAdapter, nil
		}),
		legacyauth.Input{
			LoginID:    input.LoginID,
			Credential: input.Credential,
		},
	)
	if err != nil {
		return result, err
	}
	projectedAuthentication, err := projectBusinessResult(authentication.Result)
	if err != nil {
		return result, err
	}
	result.Authentication = &projectedAuthentication
	if authentication.Result.Outcome != "authenticated" {
		result.Stage = "authentication-denied"
		return result, nil
	}

	subject, ok := authentication.Result.Payload.(legacyauth.AuthenticatedSubject)
	if !ok || subject.SubjectID == "" {
		return result, fmt.Errorf("authenticated result does not contain subject identity")
	}

	return r.runAuthenticatedSubjectCommand(ctx, subject.SubjectID, input.From, input.RowIndex, result)
}

// runAuthenticatedSubjectCommand contains the existing business Read,
// Validation, authorization, Command, and Observation sequence. The caller
// must establish an identity through one explicit authentication route.
// Authorization still executes at this Action boundary, not in the UI.
func (r *referenceCommandScenarioRunner) runAuthenticatedSubjectCommand(
	ctx context.Context,
	subjectID, from string,
	rowIndex int,
	result commandScenarioResult,
) (commandScenarioResult, error) {
	return r.runAuthenticatedSubjectCommandWithEffectGuard(ctx, subjectID, from, rowIndex, result, nil)
}

// runAuthenticatedSubjectCommandWithEffectGuard shares every business stage
// with the legacy credential path. Session entry points may revalidate their
// current account link at the final effect boundary without inventing a
// credential or bypassing the canonical security.authorize Capability.
func (r *referenceCommandScenarioRunner) runAuthenticatedSubjectCommandWithEffectGuard(
	ctx context.Context,
	subjectID, from string,
	rowIndex int,
	result commandScenarioResult,
	effectGuard func(context.Context) (bool, error),
) (commandScenarioResult, error) {
	if subjectID == "" || from == "" || rowIndex < 0 {
		return result, fmt.Errorf("authenticated command requires a subject, from and non-negative row")
	}
	result.Stage = "read"
	readResult, err := r.read.Run(ctx, readScenarioInput{
		From:     from,
		RowIndex: rowIndex,
	})
	if err != nil {
		return result, err
	}
	result.Read = &readResult

	result.Stage = "validation"
	// どのValidationを評価するかは、ApplicationがCanonicalに宣言した選択から得る（ADR-0029）。
	// Target側に一覧を持たない。宣言が無ければ、空を成功とみなさず、Execution Errorとして返す。
	rules, err := r.resolver.ResolveApplicationValidations(core.MustCanonicalID("order_entry"))
	if err != nil {
		return result, err
	}
	for _, rule := range rules {
		id := rule.ID
		evaluated, err := evaluateCommandValidation(rule, readResult.OrderLineRows, r.operators)
		if err != nil {
			return result, err
		}
		result.Validations = append(result.Validations, validationResultProjection{
			Validation: string(id),
			Result:     string(evaluated),
		})
		if evaluated != validationeval.ResultSatisfied {
			result.Stage = "validation-not-satisfied"
			return result, nil
		}
	}

	result.Stage = "authorization"
	authorization, err := r.invokeBusinessAuthorization(ctx, subjectID)
	if err != nil {
		return result, err
	}
	projectedAuthorization, err := projectBusinessResult(authorization)
	if err != nil {
		return result, err
	}
	result.Authorization = &projectedAuthorization
	if authorization.Outcome == "denied" {
		result.Stage = "authorization-denied"
		return result, nil
	}
	if err := requireMatchingBusinessGrant(authorization, subjectID); err != nil {
		return result, fmt.Errorf("initial authorization does not grant the requested action: %w", err)
	}

	orderIDValue, ok := semanticRowValueByAttribute(
		readResult.SelectedOrder,
		"sales.order.order_id",
	)
	if !ok {
		return result, fmt.Errorf("selected order does not contain sales.order.order_id")
	}
	orderID, ok := orderIDValue.(int64)
	if !ok {
		return result, fmt.Errorf("sales.order.order_id has unexpected type %T", orderIDValue)
	}

	state := map[int64]string{orderID: "pending"}
	// The Driver returns an Execution Error for an Adapter rejection. This
	// private sentinel restores a known business denial to a business outcome.
	// Other Adapter, Binding and authorization failures remain Execution Errors.
	errEffectBusinessDenied := errors.New("effect-time business authorization denied")
	commandAdapter := capabilityAdapterFunc(func(
		invokeCtx context.Context,
		capability core.CanonicalID,
		raw any,
	) (capabilityinvoke.BusinessResult, error) {
		values, ok := raw.(map[string]any)
		if !ok {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("submit input has unexpected type %T", raw)
		}
		actualOrderID, ok := values["orderId"].(int64)
		if !ok || actualOrderID != orderID {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("submit orderId does not match selected order")
		}
		if actualOrderID == 1003 {
			return capabilityinvoke.BusinessResult{}, fmt.Errorf("synthetic submit adapter unavailable for order %d", actualOrderID)
		}
		// Verify identity and authorization at the concrete effect Adapter,
		// after Binding/Capability dispatch and directly before state change.
		// A pre-dispatch check alone leaves another avoidable stale-permission gap.
		if effectGuard != nil {
			allowed, guardErr := effectGuard(invokeCtx)
			if guardErr != nil {
				result.Stage = "identity-link"
				return capabilityinvoke.BusinessResult{}, fmt.Errorf("effect-time identity validation unavailable: %w", guardErr)
			}
			if !allowed {
				result.Stage = "identity-link-denied"
				return capabilityinvoke.BusinessResult{}, errEffectBusinessDenied
			}
			result.Stage = "effect-authorization"
			final, authErr := r.invokeBusinessAuthorization(invokeCtx, subjectID)
			if authErr != nil {
				return capabilityinvoke.BusinessResult{}, fmt.Errorf("effect-time authorization unavailable: %w", authErr)
			}
			projected, projectErr := projectBusinessResult(final)
			if projectErr != nil {
				return capabilityinvoke.BusinessResult{}, projectErr
			}
			result.EffectAuthorization = &projected
			if final.Mode != capabilityinvoke.ResultOutcome {
				return capabilityinvoke.BusinessResult{}, errors.New("effect-time authorization returned unexpected result mode")
			}
			switch final.Outcome {
			case "denied":
				result.Stage = "authorization-denied"
				return capabilityinvoke.BusinessResult{}, errEffectBusinessDenied
			case "allowed":
				if err := requireMatchingBusinessGrant(final, subjectID); err != nil {
					return capabilityinvoke.BusinessResult{}, fmt.Errorf("effect-time authorization returned mismatched grant: %w", err)
				}
			default:
				return capabilityinvoke.BusinessResult{}, fmt.Errorf("effect-time authorization returned unexpected outcome %q", final.Outcome)
			}
			result.Stage = "command"
		}
		// Source acceptance is not permission to update business state.
		// Revalidate the Host's independent current effect Grant at the
		// concrete Adapter boundary, after business authorization. A denial
		// is a business outcome (authorization-denied, like the first check);
		// only an undeterminable grant is HOST_EFFECT_GRANT_UNAVAILABLE.
		// shortcut: the resource is "order/<id>", not a Source ID; follow-up.
		if r.hostEffect != nil {
			if err := r.hostEffect(invokeCtx, subjectID, fmt.Sprintf("order/%d", actualOrderID)); err != nil {
				if errors.Is(err, errHostEffectDenied) {
					// The hook returns no decision, so result.Authorization keeps the
					// first check's "allowed"; readers decide by Stage.
					result.Stage = "authorization-denied"
					return capabilityinvoke.BusinessResult{}, errEffectBusinessDenied
				}
				result.Stage = "host-effect-grant-denied"
				return capabilityinvoke.BusinessResult{}, errors.New("HOST_EFFECT_GRANT_UNAVAILABLE")
			}
		}
		if r.submitStore != nil {
			if err := r.submitStore.Submit(invokeCtx, actualOrderID); err != nil {
				result.Stage = "command-effect-failed"
				if errors.Is(err, errOrderNotSubmittable) {
					// Keep the wrapped known-outcome sentinel (version conflict,
					// denial, or replay) so the display can name the class
					// without inventing a cause. errors.Is still matches the
					// base errOrderNotSubmittable for existing callers.
					return capabilityinvoke.BusinessResult{}, err
				}
				if errors.Is(err, errPhysicalSchemaNotReady) {
					result.Stage = "physical-schema-not-ready"
					return capabilityinvoke.BusinessResult{}, errPhysicalSchemaNotReady
				}
				if errors.Is(err, errOrderSubmitCommitUnconfirmed) {
					// Preserve the uncertain Commit category through Driver wrapping.
					// This Reference has no durable receipt, so it must not retry here.
					result.Stage = "command-commit-unconfirmed"
					return capabilityinvoke.BusinessResult{}, errOrderSubmitCommitUnconfirmed
				}
				// The driver error can be echoed to the client; keep
				// connection detail out of it.
				return capabilityinvoke.BusinessResult{}, errors.New("order submit effect failed")
			}
		}
		// With a store the real write above is the effect and the Observation
		// reads the store; this map is then only a shadow. Keeping the
		// assignment directly in the Adapter body keeps the effect-fence
		// ordering contract test valid for both modes.
		state[actualOrderID] = "submitted"
		return capabilityinvoke.BusinessResult{
			Capability: capability,
			Mode:       capabilityinvoke.ResultOutput,
			Payload: map[string]any{
				"accepted": true,
				"orderId":  actualOrderID,
			},
		}, nil
	})

	result.Stage = "command"
	commandResolution, err := r.resolver.ResolvePattern(
		core.MustCanonicalID("order_entry"),
		core.MustCanonicalID("order_entry.submit_order"),
	)
	if err != nil {
		return result, err
	}
	if commandResolution.Capability == nil {
		return result, fmt.Errorf("submit-order Pattern did not resolve a Capability")
	}
	command, err := r.resolver.InvokeCapability(
		ctx,
		core.MustCanonicalID("order_entry"),
		commandResolution.Capability.ID,
		bindingAdapterResolverFunc(func(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
			if binding.Identity() != "order_entry/sales.order.submit" {
				return nil, fmt.Errorf("unexpected submit Binding %s", binding.Identity())
			}
			return commandAdapter, nil
		}),
		map[string]any{"orderId": orderID},
	)
	if err != nil {
		if errors.Is(err, errEffectBusinessDenied) {
			return result, nil // known denial, never an Execution Error
		}
		return result, err
	}
	projectedCommand, err := projectBusinessResult(command.Result)
	if err != nil {
		return result, err
	}
	result.Command = &projectedCommand

	result.Stage = "observation"
	readIdentity := "synthetic.order_state.read"
	nature := driver.ObservationEvidenceSynthetic
	readState := func(context.Context) (any, error) {
		value, exists := state[orderID]
		if !exists {
			return nil, fmt.Errorf("order state not found")
		}
		return value, nil
	}
	if r.submitStore != nil {
		readIdentity = "postgres.order_status.read"
		nature = driver.ObservationEvidenceExternalObserved
		readState = func(readCtx context.Context) (any, error) {
			return r.submitStore.ReadStatus(readCtx, orderID)
		}
	}
	observation, err := driver.ExecuteObservationRead(ctx, readIdentity, nature, readState)
	if err != nil {
		if r.submitStore != nil {
			// A real-store Submit has already returned successfully. A later
			// independent read failure cannot establish that the write rolled back.
			// Keep the partial Command result and hide the Provider's connection details.
			return result, errors.New("action completion unconfirmed; inspect authoritative state before retrying")
		}
		return result, err
	}
	result.Observation = &observationProjection{
		ReadIdentity: observation.ReadIdentity,
		Nature:       string(observation.Nature),
		Result:       observation.Result,
	}
	result.Stage = "completed"
	return result, nil
}

// requireMatchingBusinessGrant verifies the decision and its authority tuple.
// This rule is independent of the HTTP Provider and is shared by the legacy
// and verified-session paths.
func requireMatchingBusinessGrant(
	authorization capabilityinvoke.BusinessResult,
	subjectID string,
) error {
	if authorization.Capability != legacyauthorization.AuthorizationCapability ||
		authorization.Mode != capabilityinvoke.ResultOutcome ||
		authorization.Outcome != "allowed" {
		return errors.New("authorization is not an allowed canonical outcome")
	}
	grant, ok := authorization.Payload.(legacyauthorization.AuthorizationGrant)
	if !ok || grant.SubjectID != subjectID || grant.Action != "execute" ||
		grant.Resource != "order_entry.submit_order" {
		return errors.New("authorization grant does not match subject, action and resource")
	}
	return nil
}

// currentAuthorizationAdapter reads the users and authorization files now.
func (r *referenceCommandScenarioRunner) currentAuthorizationAdapter() (legacyauthorization.Adapter, error) {
	store, rule, err := r.loadAuthorization()
	if err != nil {
		return legacyauthorization.Adapter{}, err
	}
	return legacyauthorization.Adapter{Store: store, Rule: rule}, nil
}

// invokeBusinessAuthorization resolves the accepted canonical authorization
// Capability at every requested boundary. The first decision, the
// session-only final decision and the standard hostEffect use the same
// adapter (read from the files each time), input and Binding.
func (r *referenceCommandScenarioRunner) invokeBusinessAuthorization(
	ctx context.Context, subjectID string,
) (capabilityinvoke.BusinessResult, error) {
	authorizationAdapter, err := r.currentAuthorizationAdapter()
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	invocation, err := r.resolver.InvokeCapability(
		ctx,
		core.MustCanonicalID("order_entry"),
		legacyauthorization.AuthorizationCapability,
		bindingAdapterResolverFunc(func(_ context.Context, binding realization.CustomGoBinding) (capabilityinvoke.Adapter, error) {
			if binding.Identity() != "order_entry/security.authorize" {
				return nil, fmt.Errorf("unexpected Authorization Binding %s", binding.Identity())
			}
			return authorizationAdapter, nil
		}),
		legacyauthorization.Input{
			SubjectID: subjectID,
			Action:    "execute",
			Resource:  "order_entry.submit_order",
		},
	)
	if err != nil {
		return capabilityinvoke.BusinessResult{}, err
	}
	return invocation.Result, nil
}

type referenceCredentialVerifier struct{}

func (referenceCredentialVerifier) Verify(_ context.Context, ref, presented string) (bool, error) {
	expected := map[string]string{
		"credential-ref://legacy/order-editor":   "editor-secret",
		"credential-ref://legacy/order-viewer":   "viewer-secret",
		"credential-ref://legacy/order-locked":   "locked-secret",
		"credential-ref://legacy/order-disabled": "disabled-secret",
	}
	value, exists := expected[ref]
	if !exists {
		return false, fmt.Errorf("unknown credential reference %s", ref)
	}
	return presented == value, nil
}

type bindingAdapterResolverFunc func(
	context.Context,
	realization.CustomGoBinding,
) (capabilityinvoke.Adapter, error)

func (f bindingAdapterResolverFunc) ResolveAdapter(
	ctx context.Context,
	binding realization.CustomGoBinding,
) (capabilityinvoke.Adapter, error) {
	return f(ctx, binding)
}

type capabilityAdapterFunc func(
	context.Context,
	core.CanonicalID,
	any,
) (capabilityinvoke.BusinessResult, error)

func (f capabilityAdapterFunc) Invoke(
	ctx context.Context,
	capability core.CanonicalID,
	input any,
) (capabilityinvoke.BusinessResult, error) {
	return f(ctx, capability, input)
}

// evaluateCommandValidation applies a record-level positive rule to every line in
// the selected order. A single aggregate result is returned per Canonical rule.
// Relation-wide uniqueness is evaluated once over the complete collection.
// Missing values or an empty collection must not silently count as success.
func evaluateCommandValidation(
	rule semantic.Validation,
	orderLines []semanticRowProjection,
	operators validationeval.Operators,
) (validationeval.Result, error) {
	if rule.Kind == semantic.ValidationOperator {
		return evaluateOperatorCommandValidation(rule, orderLines, operators)
	}
	if rule.Kind != semantic.ValidationPositive {
		return validationeval.Evaluate(rule, commandValidationSource{orderLines: orderLines})
	}
	if len(orderLines) == 0 {
		return "", fmt.Errorf("cannot evaluate positive validation %s over an empty order-line collection", rule.ID)
	}
	// Complete the read of every row before reporting a business denial.
	// Otherwise an invalid early row can mask an unknown/missing value in a
	// later row, incorrectly classifying an incomplete evaluation as a normal
	// not-satisfied business outcome.
	aggregate := validationeval.ResultSatisfied
	for index, line := range orderLines {
		result, err := validationeval.Evaluate(rule, commandValidationSource{
			orderLines: []semanticRowProjection{line},
		})
		if err != nil {
			return "", fmt.Errorf("validation %s on order line %d: %w", rule.ID, index, err)
		}
		if result != validationeval.ResultSatisfied {
			aggregate = result
		}
	}
	return aggregate, nil
}

// evaluateOperatorCommandValidation decides a rule of kind operator through the
// declared operator and the implementation the Workspace's manifest selected —
// the same resolution the product CLI's read performs. A one-record rule is
// decided row by row with the same aggregate discipline as a positive rule:
// every row is completed before a business denial is reported, and an empty
// collection is an error, never a silent success. A rule whose operator reads
// a column of rows is refused here rather than decided from a source that
// cannot name those rows.
func evaluateOperatorCommandValidation(
	rule semantic.Validation,
	orderLines []semanticRowProjection,
	operators validationeval.Operators,
) (validationeval.Result, error) {
	var contract *semantic.Operator
	for index := range operators.Declared {
		if operators.Declared[index].ID == rule.Operator {
			contract = &operators.Declared[index]
			break
		}
	}
	if contract == nil {
		return "", fmt.Errorf("semantic validation %s uses operator %s, which is not declared", rule.ID, rule.Operator)
	}
	// Mirror the declaration-shape logic the evaluator uses: a declared input
	// list falls back to the single subject input "value".
	declaredInputs := contract.Inputs
	if len(declaredInputs) == 0 {
		declaredInputs = []semantic.OperatorInputDeclaration{{Name: "value", Type: contract.Input}}
	}
	for _, input := range declaredInputs {
		if input.OfEachRow {
			return "", fmt.Errorf("the command scenario cannot decide operator rule %s: its operator reads a column of rows", rule.ID)
		}
	}
	if len(orderLines) == 0 {
		return "", fmt.Errorf("cannot evaluate operator validation %s over an empty order-line collection", rule.ID)
	}
	aggregate := validationeval.ResultSatisfied
	for index, line := range orderLines {
		result, err := validationeval.EvaluateWithOperators(rule, commandValidationSource{
			orderLines: []semanticRowProjection{line},
		}, operators)
		if err != nil {
			return "", fmt.Errorf("validation %s on order line %d: %w", rule.ID, index, err)
		}
		if result != validationeval.ResultSatisfied {
			aggregate = result
		}
	}
	return aggregate, nil
}

type commandValidationSource struct {
	orderLines []semanticRowProjection
}

func (s commandValidationSource) Number(attribute core.CanonicalID) (*big.Rat, error) {
	if len(s.orderLines) == 0 {
		return nil, fmt.Errorf("order-line collection is empty")
	}
	// Number is a scalar read. A collection of multiple lines must never be
	// silently reduced to its first element; the caller must evaluate each
	// line explicitly (evaluateCommandValidation).
	if len(s.orderLines) != 1 {
		return nil, fmt.Errorf("numeric validation source requires exactly one order line, got %d", len(s.orderLines))
	}
	value, ok := semanticRowValueByAttribute(s.orderLines[0], string(attribute))
	if !ok {
		return nil, fmt.Errorf("attribute %s is not present", attribute)
	}
	switch typed := value.(type) {
	case *big.Rat:
		return new(big.Rat).Set(typed), nil
	case string:
		number, ok := new(big.Rat).SetString(typed)
		if !ok {
			return nil, fmt.Errorf("attribute %s value %q is not numeric", attribute, typed)
		}
		return number, nil
	case int:
		return new(big.Rat).SetInt64(int64(typed)), nil
	case int64:
		return new(big.Rat).SetInt64(typed), nil
	default:
		return nil, fmt.Errorf("attribute %s has unsupported numeric type %T", attribute, value)
	}
}

func (s commandValidationSource) RelationKeys(
	relation core.CanonicalID,
	attribute core.CanonicalID,
) ([]string, error) {
	if relation != core.MustCanonicalID("sales.order.lines") {
		return nil, fmt.Errorf("unsupported relation %s", relation)
	}
	// An empty read result is not evidence that an order's relation keys are
	// unique. Keep the same fail-closed boundary as record-level validations.
	if len(s.orderLines) == 0 {
		return nil, fmt.Errorf("cannot validate relation %s over an empty order-line collection", relation)
	}
	result := make([]string, 0, len(s.orderLines))
	for rowIndex, row := range s.orderLines {
		value, ok := semanticRowValueByAttribute(row, string(attribute))
		if !ok {
			return nil, fmt.Errorf("row %d does not contain %s", rowIndex, attribute)
		}
		if value == nil {
			return nil, fmt.Errorf("row %d contains null key %s for relation %s", rowIndex, attribute, relation)
		}
		// An empty or whitespace-only key is not an observed identity.
		// A uniqueness check must not treat missing business identity as evidence.
		if key, isString := value.(string); isString && strings.TrimSpace(key) == "" {
			return nil, fmt.Errorf("row %d contains blank key %s for relation %s", rowIndex, attribute, relation)
		}
		result = append(result, fmt.Sprint(value))
	}
	return result, nil
}

func semanticRowValueByAttribute(row semanticRowProjection, attribute string) (any, bool) {
	for _, value := range row.Attributes {
		if value.Attribute == attribute {
			return value.Value, true
		}
	}
	return nil, false
}

func projectBusinessResult(source capabilityinvoke.BusinessResult) (businessResultProjection, error) {
	result := businessResultProjection{
		Capability: string(source.Capability),
		Mode:       string(source.Mode),
		Outcome:    string(source.Outcome),
	}
	switch payload := source.Payload.(type) {
	case legacyauth.AuthenticatedSubject:
		result.Payload = map[string]any{"subjectId": payload.SubjectID}
	case legacyauth.AuthenticationDenial:
		result.Payload = map[string]any{"reason": payload.Reason}
	case legacyauthorization.AuthorizationGrant:
		result.Payload = map[string]any{
			"subjectId": payload.SubjectID,
			"action":    payload.Action,
			"resource":  payload.Resource,
		}
	case legacyauthorization.AuthorizationDenial:
		result.Payload = map[string]any{"reason": payload.Reason}
	case map[string]any:
		result.Payload = payload
	case nil:
	default:
		return businessResultProjection{}, fmt.Errorf(
			"unsupported Business Result payload type %T for %s",
			source.Payload,
			source.Capability,
		)
	}
	return result, nil
}
