package validation

import (
	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/subject"
)

// ValidateContractQueryExecutorBindings checks that every explicit Contract
// Query executor binding names an execution form whose realization the World
// actually declares.
//
// The read path composes the executor from the binding's form, so a binding
// whose form has no realization fails only when somebody tries to read. Naming
// that gap in validate makes it visible in CI without turning a declaration gap
// into a load failure: an absent realization and an unknown environment are
// warnings, while a duplicated binding or two realizations for one selected pair
// are errors (the read path cannot choose either).
func ValidateContractQueryExecutorBindings(w ir.World) []Diagnostic {
	seen := map[string]struct{}{}
	var out []Diagnostic
	for _, binding := range w.ContractQueryExecutorBindings {
		identity := binding.Identity()
		realizationSubject := subject.Subject{Kind: "contract-query-executor-binding", ID: identity}
		if _, duplicate := seen[identity]; duplicate {
			out = append(out, errFor(
				realizationSubject,
				"DUPLICATE_CONTRACT_QUERY_EXECUTOR_BINDING",
				"Contract Query executor binding %s is defined more than once",
				identity,
			))
			continue
		}
		seen[identity] = struct{}{}

		env, ok, ambiguous := environmentByID(w, binding.Environment)
		if ambiguous {
			out = append(out, warnd(
				"AMBIGUOUS_CONTRACT_QUERY_EXECUTOR_BINDING_ENVIRONMENT",
				"Contract Query executor binding %s refers to Environment %s, which is defined more than once",
				identity,
				binding.Environment,
			))
			continue
		}
		if !ok {
			out = append(out, warnd(
				"UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_ENVIRONMENT",
				"Contract Query executor binding %s refers to Environment %s, which does not exist",
				identity,
				binding.Environment,
			))
			continue
		}

		instance, ok, ambiguous := instanceByID(env, binding.Instance)
		if ambiguous {
			out = append(out, warnd(
				"AMBIGUOUS_CONTRACT_QUERY_EXECUTOR_BINDING_INSTANCE",
				"Contract Query executor binding %s refers to Database instance %s, which is defined more than once in Environment %s",
				identity,
				binding.Instance,
				env.ID,
			))
			continue
		}
		if !ok {
			out = append(out, warnd(
				"UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_INSTANCE",
				"Contract Query executor binding %s refers to Database instance %s, which does not exist in Environment %s",
				identity,
				binding.Instance,
				env.ID,
			))
			continue
		}
		if !instance.Provider.Known() {
			out = append(out, warnd(
				"UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_PROVIDER",
				"Contract Query executor binding %s refers to Database instance %s, whose provider %q is not defined",
				identity,
				instance.ID,
				instance.Provider,
			))
			continue
		}

		db, ok, ambiguous := databaseForContractQueryRealization(w, binding.Target.Database)
		if ambiguous || !ok {
			out = append(out, warnd(
				"UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_TARGET",
				"Contract Query executor binding %s refers to Database %s, which is not declared exactly once",
				identity,
				binding.Target.Database,
			))
			continue
		}
		contract, ok, ambiguous := contractForSQLRealization(db, binding.Target.Contract)
		if ambiguous || !ok {
			out = append(out, warnd(
				"UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_TARGET",
				"Contract Query executor binding %s refers to Contract %s, which is not declared exactly once in Database %s",
				identity,
				binding.Target.Contract,
				db.ID,
			))
			continue
		}
		if _, ok, ambiguous := queryForSQLRealization(contract, binding.Target.Query); ambiguous || !ok {
			out = append(out, warnd(
				"UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_TARGET",
				"Contract Query executor binding %s refers to Query %s, which is not declared exactly once in Contract %s",
				identity,
				binding.Target.Query,
				contract.ID,
			))
			continue
		}

		form := binding.EffectiveForm()
		if !form.Known() {
			out = append(out, warnd(
				"UNKNOWN_CONTRACT_QUERY_EXECUTOR_BINDING_FORM",
				"Contract Query executor binding %s declares an unknown execution form %q",
				identity,
				form,
			))
			continue
		}
		matches := realizationsForExecutorBinding(w, binding, instance.Provider)
		switch {
		case len(matches) == 0:
			out = append(out, warnd(
				"CONTRACT_QUERY_EXECUTOR_BINDING_FORM_HAS_NO_REALIZATION",
				"Contract Query executor binding %s selects the %s form, but no %s realization is declared for %s / provider %s",
				identity,
				form,
				form,
				binding.Target.Identity(),
				instance.Provider,
			))
		case len(matches) > 1:
			out = append(out, errFor(
				realizationSubject,
				"CONTRACT_QUERY_EXECUTOR_BINDING_FORM_REALIZATION_AMBIGUOUS",
				"Contract Query executor binding %s selects the %s form, but %d realizations are declared for %s / provider %s",
				identity,
				form,
				len(matches),
				binding.Target.Identity(),
				instance.Provider,
			))
		}
	}
	return out
}

// realizationsForExecutorBinding counts the declarations that the binding's
// form and provider make selectable. It filters on the form as well as target
// and provider: a stored-procedure binding must mean a stored-procedure
// realization, not a function that happens to serve the same Query.
func realizationsForExecutorBinding(w ir.World, binding realization.ContractQueryExecutorBinding, provider environment.DatabaseProvider) []string {
	form := binding.EffectiveForm()
	var out []string
	switch form {
	case realization.DBExecutionFormNativeSQL:
		for _, candidate := range w.ContractQuerySQLRealizations {
			if candidate.Target == binding.Target && candidate.Provider == provider {
				out = append(out, candidate.Identity())
			}
		}
	default:
		for _, candidate := range w.ContractQueryCallableRealizations {
			if candidate.Target == binding.Target && candidate.Provider == provider && candidate.Form == form {
				out = append(out, candidate.Identity())
			}
		}
	}
	return out
}

func environmentByID(w ir.World, id core.CanonicalID) (environment.Environment, bool, bool) {
	var found environment.Environment
	count := 0
	for _, candidate := range w.Environments {
		if candidate.ID == id {
			found = candidate
			count++
		}
	}
	return found, count == 1, count > 1
}

func instanceByID(env environment.Environment, id core.CanonicalID) (environment.DatabaseInstance, bool, bool) {
	var found environment.DatabaseInstance
	count := 0
	for _, candidate := range env.Instances {
		if candidate.ID == id {
			found = candidate
			count++
		}
	}
	return found, count == 1, count > 1
}
