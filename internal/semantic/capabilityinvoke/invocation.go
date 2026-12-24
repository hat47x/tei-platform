package capabilityinvoke

import (
	"context"
	"fmt"

	"tei/internal/core"
	"tei/internal/semantic"
)

// ResultModeは、Capabilityを正常に実行した結果が単一outputなのか、
// 名前付きoutcomeなのかを区別する。
type ResultMode string

const (
	ResultOutput  ResultMode = "output"
	ResultOutcome ResultMode = "outcome"
)

// BusinessResultは、Capabilityを正常に実行できたときの業務上の結果を表す。
// 実行そのものを完了できなかった状態はこの構造へ変換せず、Go errorとして返す。
type BusinessResult struct {
	Capability core.CanonicalID
	Mode       ResultMode
	Outcome    core.LocalName
	Payload    any
}

// Adapterは、Semantic Capabilityを具体的な実装へ接続する最小境界である。
//
// credential不一致や業務上のrejectionのように、処理を正常に完了して得られた結末は
// BusinessResultとして返す。Database接続失敗、Binding異常、adapter障害など、
// Invocationを完了できなかった状態だけをerrorとして返す。
type Adapter interface {
	Invoke(context.Context, core.CanonicalID, any) (BusinessResult, error)
}

// InvokeはAdapterを呼び出し、返されたBusiness ResultがCanonical Capabilityの
// result契約に従っていることを確認する。
//
// Adapterが返したerror、未定義outcome、result modeの不一致、Capability identityの
// 不一致は、業務OutcomeではなくExecution Errorとして呼び出し側へ返す。
func Invoke(ctx context.Context, capability semantic.Capability, adapter Adapter, input any) (BusinessResult, error) {
	if adapter == nil {
		return BusinessResult{}, fmt.Errorf("no Adapter is specified to run capability %s", capability.ID)
	}
	if ctx == nil {
		return BusinessResult{}, fmt.Errorf("no context is specified to run capability %s", capability.ID)
	}

	// A request cancelled before dispatch must not reach an effectful Adapter.
	// Cancellation after dispatch cannot by itself establish non-commit.
	if err := ctx.Err(); err != nil {
		return BusinessResult{}, err
	}

	// Reject malformed input/result/effect declarations before invoking a
	// potentially effectful Adapter. Values and authorization are Host-owned.
	if err := validateInvocationDeclaration(capability); err != nil {
		return BusinessResult{}, err
	}

	result, err := adapter.Invoke(ctx, capability.ID, input)
	if err != nil {
		return BusinessResult{}, fmt.Errorf("running capability %s did not complete: %w", capability.ID, err)
	}
	if err := ValidateBusinessResult(capability, result); err != nil {
		return BusinessResult{}, &ResultRejectedError{Cause: err}
	}
	return result, nil
}

// ResultRejectedError reports that the Adapter ran and its result was then
// rejected, which proves nothing about whether its effect was applied. The
// semantic model does not import the runtime failure contract, so the Driver
// attaches it.
type ResultRejectedError struct{ Cause error }

func (e *ResultRejectedError) Error() string { return e.Cause.Error() }
func (e *ResultRejectedError) Unwrap() error { return e.Cause }

// ValidateBusinessResultは、正常応答側のBusiness ResultがCapabilityのCanonical契約と
// 一致していることだけを確認する。Payloadの具体的な値表現や型変換はAdapter側の責務とし、
// Driverより先に汎用的な業務データ値モデルを固定しない。
func ValidateBusinessResult(capability semantic.Capability, result BusinessResult) error {
	if err := validateResultContract(capability); err != nil {
		return err
	}
	if result.Capability != capability.ID {
		return fmt.Errorf("the result of running capability %s claims a different Capability %s", capability.ID, result.Capability)
	}

	if capability.Output != "" {
		if result.Mode != ResultOutput {
			return fmt.Errorf("capability %s is a single-output contract, but the result mode is %q", capability.ID, result.Mode)
		}
		if result.Outcome != "" {
			return fmt.Errorf("the single-output result of capability %s cannot name outcome %q", capability.ID, result.Outcome)
		}
		return nil
	}

	if len(capability.Outcomes) == 0 {
		return fmt.Errorf("capability %s has no result contract defined", capability.ID)
	}
	if result.Mode != ResultOutcome {
		return fmt.Errorf("capability %s is a named-outcome contract, but the result mode is %q", capability.ID, result.Mode)
	}
	if result.Outcome == "" {
		return fmt.Errorf("the named-outcome result of capability %s has no outcome name", capability.ID)
	}

	for _, outcome := range capability.Outcomes {
		if outcome.Name == result.Outcome {
			if result.Payload == nil {
				return fmt.Errorf("capability %s has no payload for outcome %q", capability.ID, result.Outcome)
			}
			return nil
		}
	}
	return fmt.Errorf("capability %s does not define outcome %q", capability.ID, result.Outcome)
}

// validateResultContract checks only the shape of an invocation's declared
// result. A valid shape does not mean its business meaning was accepted, its
// Entry published, or its execution authorized by the current Host.
func validateResultContract(capability semantic.Capability) error {
	if capability.ID == "" {
		return fmt.Errorf("capability identity is missing")
	}
	if capability.Output != "" {
		if len(capability.Outcomes) != 0 {
			return fmt.Errorf("capability %s declares both a single output and named outcomes", capability.ID)
		}
		return nil
	}
	if len(capability.Outcomes) == 0 {
		return fmt.Errorf("capability %s has no result contract defined", capability.ID)
	}
	seen := make(map[core.LocalName]bool, len(capability.Outcomes))
	for _, outcome := range capability.Outcomes {
		if outcome.Name == "" || outcome.Payload == "" {
			return fmt.Errorf("capability %s declares an incomplete named outcome", capability.ID)
		}
		if seen[outcome.Name] {
			return fmt.Errorf("capability %s declares duplicate outcome %q", capability.ID, outcome.Name)
		}
		seen[outcome.Name] = true
	}
	return nil
}

// validateInvocationDeclaration checks the portions of a Capability declaration
// that can be decided without resolving input values, published Entry, or a
// Host-selected Provider. An Effect declaration is intent, not a commit proof.
func validateInvocationDeclaration(capability semantic.Capability) error {
	if err := validateResultContract(capability); err != nil {
		return err
	}
	seen := make(map[core.LocalName]bool, len(capability.Inputs))
	for _, input := range capability.Inputs {
		if input.Name == "" || input.Type == "" {
			return fmt.Errorf("capability %s declares an incomplete input", capability.ID)
		}
		if seen[input.Name] {
			return fmt.Errorf("capability %s declares duplicate input %q", capability.ID, input.Name)
		}
		seen[input.Name] = true
	}
	if capability.Effect != nil && (!capability.Effect.Kind.Valid() || capability.Effect.Data == "") {
		return fmt.Errorf("capability %s declares an incomplete or unsupported data effect", capability.ID)
	}
	return nil
}
