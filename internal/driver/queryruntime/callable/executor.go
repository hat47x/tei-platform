// Package callablequery connects a Database Contract Query to an existing
// stored procedure or database function.
//
// It is the callable counterpart of queryruntime/sql.Executor: the target,
// provider and execution form must match exactly one declared realization, the
// declaration is validated against the Query signature, runtime inputs are
// mapped through the declared parameter names, and the provider-specific runner
// performs the physical call. The runner is injected, so this package stays a
// boundary: provider SQL dialects, connections and privileges stay outside it.
package callablequery

import (
	"context"
	"fmt"

	"tei/internal/database"
	"tei/internal/driver"
	"tei/internal/driver/queryresult"
	"tei/internal/environment"
	"tei/internal/realization"
)

// RawExecution is what a provider callable runner observed: the raw result and
// non-secret Evidence. It mirrors sqlquery.RawExecution so a caller can reuse
// the existing result mapping and evidence rules without a second result model.
type RawExecution struct {
	Result  queryresult.RawResult
	Payload any
}

// Runner performs one physical callable invocation for one provider.
//
// It receives the realization and the physical parameters already mapped
// through the declared input→parameter mapping. It must not infer missing
// parameters, reorder them, or rewrite the declared object identity. Building
// the provider's call text (named-argument notation, binding order, quoting)
// belongs here; the Semantic boundary above stays provider-free.
type Runner interface {
	ExecuteCallable(context.Context, realization.ContractQueryCallableRealization, map[string]any) (RawExecution, error)
}

// Executor selects one callable realization and performs it through the runner.
// Form scopes selection when a binding has chosen an execution form. An empty
// Form retains the unbound caller's requirement for a unique callable.
type Executor struct {
	Provider     environment.DatabaseProvider
	Form         realization.DBExecutionForm
	Realizations []realization.ContractQueryCallableRealization
	Runner       Runner
}

var _ driver.ContractQueryExecutor = Executor{}
var _ driver.DatabaseProviderBoundContractQueryExecutor = Executor{}

// DatabaseProvider is the provider this executor can execute for. The
// environment runtime composition compares it with the selected database
// instance's provider.
func (e Executor) DatabaseProvider() environment.DatabaseProvider {
	return e.Provider
}

// ExecuteContractQuery resolves, validates, maps and runs one callable
// realization. It never falls back to another form or provider: an absent,
// duplicated or invalid realization is an error, not a reason to use something
// else.
func (e Executor) ExecuteContractQuery(
	ctx context.Context,
	target realization.ContractQueryTarget,
	contract database.QueryContract,
	parameters map[string]any,
) (driver.ContractQueryResult, error) {
	if !e.Provider.Known() || e.Provider == environment.ProviderGeneric {
		return driver.ContractQueryResult{}, fmt.Errorf("Contract Query callable ExecutorのDatabase provider %qは実行に使用できません", e.Provider)
	}
	if e.Runner == nil {
		return driver.ContractQueryResult{}, fmt.Errorf("Contract Query callable Executor %sにcallable Runnerが指定されていません", e.Provider)
	}
	if !target.Valid() {
		return driver.ContractQueryResult{}, fmt.Errorf("Contract Query callable Executorへ渡されたtarget identityが不完全です")
	}
	realizationDef, err := e.resolveRealization(target)
	if err != nil {
		return driver.ContractQueryResult{}, err
	}
	if !realizationDef.Form.Callable() {
		return driver.ContractQueryResult{}, fmt.Errorf(
			"Contract Query callable realization %sの実行形 %q は手続き・関数ではありません",
			realizationDef.Identity(), realizationDef.Form,
		)
	}
	if err := realizationDef.ValidateContract(contract); err != nil {
		return driver.ContractQueryResult{}, fmt.Errorf("Contract Query callable realization %sを実行できません: %w", realizationDef.Identity(), err)
	}
	// A realization authored against an older Contract signature is a known
	// mismatch: the plan already refuses it as a candidate, so execution must
	// not carry it to the Runner either. Unbound (no declared revision) stays
	// runnable and keeps its explicit "not checked" meaning.
	if realization.ContractDrift(realizationDef.ContractRevision, contract) == realization.ContractDriftStale {
		return driver.ContractQueryResult{}, fmt.Errorf(
			"Contract Query callable realization %sはContract revision %sで作成され、現在のsignatureと一致しません（stale）。既知の不一致を実行へ運ばないため拒否します",
			realizationDef.Identity(), realizationDef.ContractRevision,
		)
	}
	physicalParameters, err := realizationDef.MapRuntimeParameters(parameters)
	if err != nil {
		return driver.ContractQueryResult{}, err
	}
	raw, err := e.Runner.ExecuteCallable(ctx, realizationDef, physicalParameters)
	if err != nil {
		return driver.ContractQueryResult{}, fmt.Errorf("Contract Query callable realization %sの物理呼出しに失敗しました: %w", realizationDef.Identity(), err)
	}
	result, err := driver.MapContractQueryResultColumns(
		"Contract Query callable realization "+realizationDef.Identity(),
		realizationDef.ResultColumns,
		raw.Result,
	)
	if err != nil {
		return driver.ContractQueryResult{}, fmt.Errorf("Contract Query callable realization %sのraw resultをSemantic rowへ変換できません: %w", realizationDef.Identity(), err)
	}
	result.Payload = raw.Payload
	return result, nil
}

func (e Executor) resolveRealization(target realization.ContractQueryTarget) (realization.ContractQueryCallableRealization, error) {
	var matched *realization.ContractQueryCallableRealization
	for i := range e.Realizations {
		candidate := e.Realizations[i]
		if candidate.Provider != e.Provider || candidate.Target != target {
			continue
		}
		if e.Form != "" && candidate.Form != e.Form {
			continue
		}
		if matched != nil {
			return realization.ContractQueryCallableRealization{}, fmt.Errorf(
				"Contract Query %s / provider %sにcallable realizationが複数あります",
				target.Identity(),
				e.Provider,
			)
		}
		copy := candidate
		matched = &copy
	}
	if matched == nil {
		return realization.ContractQueryCallableRealization{}, fmt.Errorf(
			"Contract Query %s / provider %sにcallable realizationがありません",
			target.Identity(),
			e.Provider,
		)
	}
	return *matched, nil
}
