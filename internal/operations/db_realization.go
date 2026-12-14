package operations

import (
	"sort"

	"tei/internal/core"
	"tei/internal/database"
	dbrealization "tei/internal/database/realization"
	"tei/internal/dbcallexpr"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/realization"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// DBRealizationPlanSchemaVersion identifies the read-only projection that says,
// for each declared Contract Query and provider, which realization form exists,
// which one a caller must select, and why any other candidate is not selected.
const DBRealizationPlanSchemaVersion = "tei.operations.db-realization-plan/v0"

// DBRealizationPlanEffect is stated on every surface: this projection reads
// declarations and database-object names. It does not open a connection, call a
// procedure or function, or execute SQL.
const DBRealizationPlanEffect = "read-only"

// Statuses a (target, provider) plan can carry. A plan states which one holds,
// not whether the Query as a whole is "implemented": no-realization-declared is
// an absence of declarations, not a fault, and declared-only is a reuse
// declaration this binary cannot execute.
const (
	DBRealizationPlanSelected         = "selected"
	DBRealizationPlanAmbiguous        = "ambiguous"
	DBRealizationPlanDeclaredOnly     = "declared-only"
	DBRealizationPlanNone             = "none"
	DBRealizationPlanContractNotFound = "contract-not-found"
)

// Candidate statuses keep three different answers apart: a candidate that is
// selected for execution, one that is declared and structurally valid but this
// binary has no executor for, and one that was rejected with a named reason.
const (
	DBRealizationCandidateExecutable = "executable"
	DBRealizationCandidateDeclared   = "declared-not-executable"
	DBRealizationCandidateRejected   = "rejected"
)

// DBRealizationPlanSurface is the whole read-only answer.
type DBRealizationPlanSurface struct {
	SchemaVersion    string `json:"schemaVersion"`
	Effect           string `json:"effect"`
	WorldFingerprint string `json:"worldFingerprint,omitempty"`
	ModelRevision    string `json:"modelRevision,omitempty"`
	// Database, Query and Provider are the filters that were applied. An empty
	// value means the plan was not narrowed on that axis.
	Database string `json:"database,omitempty"`
	Query    string `json:"query,omitempty"`
	Provider string `json:"provider,omitempty"`
	// Plans lists one entry per (target, provider) pair, in a deterministic
	// order that is independent of declaration order.
	Plans        []DBRealizationPlan           `json:"plans"`
	Declarations DBRealizationPlanDeclarations `json:"declarations"`
	// UnmatchedMeasurements lists supplied measurement records that no
	// declared candidate matched, so a typo in a form or callable name is
	// visible instead of silently detached.
	UnmatchedMeasurements []DBRealizationUnmatchedMeasurement `json:"unmatchedMeasurements,omitempty"`
	// Comparisons groups the measurements that matched candidates by their
	// comparison conditions, so a reader sees which forms can be compared and
	// which conditions differ. It never ranks the forms.
	Comparisons     []DBRealizationComparison `json:"comparisons,omitempty"`
	AuthorityLimits []string                  `json:"authorityLimits"`
}

// DBRealizationPlanDeclarations counts what was read so a empty list is
// distinguishable from a list that was never read.
type DBRealizationPlanDeclarations struct {
	Databases            int `json:"databases"`
	Contracts            int `json:"contracts"`
	Queries              int `json:"queries"`
	SQLRealizations      int `json:"sqlRealizations"`
	CallableRealizations int `json:"callableRealizations"`
	Plans                int `json:"plans"`
	Selected             int `json:"selected"`
	Ambiguous            int `json:"ambiguous"`
	DeclaredOnly         int `json:"declaredOnly"`
	None                 int `json:"none"`
	ContractNotFound     int `json:"contractNotFound"`
	Rejected             int `json:"rejectedCandidates"`
	Measurements         int `json:"measurements"`
}

// DBRealizationPlan is one Contract Query, one provider, and the candidates
// declared for that pair.
type DBRealizationPlan struct {
	Database core.CanonicalID             `json:"database"`
	Contract core.CanonicalID             `json:"contract"`
	Query    core.LocalName               `json:"query"`
	Provider environment.DatabaseProvider `json:"provider,omitempty"`
	Status   string                       `json:"status"`
	// Selected is set only when Status is "selected".
	Selected *DBRealizationSelection `json:"selected,omitempty"`
	// Candidates lists every declared candidate for this pair, including the
	// rejected ones. Each carries the reason it was not selectable, so a gap
	// is named rather than silently dropped.
	Candidates []DBRealizationCandidate `json:"candidates,omitempty"`
	// Reasons explains a plan-level status that no candidate explains, such as
	// no-realization-declared or contract-not-found.
	Reasons []string `json:"reasons,omitempty"`
}

// DBRealizationSelection names the one realization a caller must use.
type DBRealizationSelection struct {
	Identity string                       `json:"identity"`
	Form     realization.DBExecutionForm  `json:"form"`
	Provider environment.DatabaseProvider `json:"provider"`
	// Callable is set for a callable form. It names the database object, never
	// a generated statement.
	Callable *realization.ContractQueryCallable `json:"callable,omitempty"`
}

// DBRealizationCandidate is one declared realization and its disposition.
type DBRealizationCandidate struct {
	Identity string                             `json:"identity"`
	Form     realization.DBExecutionForm        `json:"form"`
	Provider environment.DatabaseProvider       `json:"provider"`
	Callable *realization.ContractQueryCallable `json:"callable,omitempty"`
	Status   string                             `json:"status"`
	// ContractDrift is current, stale or unbound. unbound is not current.
	ContractDrift realization.ContractDriftState `json:"contractDrift"`
	// AssetRevision is the declared revision, or omitted when none is
	// declared. It is a declaration, not an observation of the object.
	AssetRevision string `json:"assetRevision,omitempty"`
	// Fingerprints identify the present declaration, not the live DB body.
	ContractSignature      string `json:"contractSignature,omitempty"`
	DeclarationFingerprint string `json:"declarationFingerprint,omitempty"`
	// Invocation is the rendered call text for a callable form, or the reason
	// the provider/form cannot render one yet. It is a rendering, not an
	// execution, and it never contains runtime values.
	Invocation *DBRealizationInvocation `json:"invocation,omitempty"`
	// Performance is the measured state attached to this candidate's full
	// identity. It is always present: an unmeasured candidate says so with a
	// reason instead of leaving the field absent.
	Performance *DBRealizationPerformanceState `json:"performance,omitempty"`
	Reasons     []string                       `json:"reasons,omitempty"`

	// binding is the measurement identity this candidate matches. It is not
	// serialised: the candidate carries its own identity string.
	binding DBRealizationMeasurementBinding
}

// DBRealizationInvocation is the read-only rendering of how a callable
// realization would be invoked. CallText carries named placeholders only.
type DBRealizationInvocation struct {
	SchemaVersion string                       `json:"schemaVersion"`
	Effect        string                       `json:"effect"`
	Provider      environment.DatabaseProvider `json:"provider"`
	Object        string                       `json:"object,omitempty"`
	ArgumentOrder []string                     `json:"argumentOrder,omitempty"`
	CallText      string                       `json:"callText,omitempty"`
	Limits        []string                     `json:"limits,omitempty"`
	// Reasons names why no call text was rendered. A rendering failure is not a
	// reason to select another form or provider.
	Reasons []string `json:"reasons,omitempty"`
}

// DBRealizationWorkspace reads a Workspace, reads the supplied measurement
// records, and derives the realization plan.
func DBRealizationWorkspace(root, databaseFilter, queryFilter, providerFilter string, measurementPaths []string) (DBRealizationPlanSurface, error) {
	loaded, err := workspace.Load(root)
	if err != nil {
		return DBRealizationPlanSurface{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return DBRealizationPlanSurface{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	measurements, err := ReadDBRealizationMeasurements(measurementPaths)
	if err != nil {
		return DBRealizationPlanSurface{}, err
	}
	out := DeriveDBRealizationPlansWithMeasurements(loaded.World, databaseFilter, queryFilter, providerFilter, measurements)
	worldFP, _, err := workspaceProjectionFingerprints(loaded.World, idx)
	if err != nil {
		return DBRealizationPlanSurface{}, err
	}
	out.WorldFingerprint = worldFP
	out.ModelRevision = sourceindex.ModelRevision(idx)
	return out, nil
}

// DeriveDBRealizationPlans derives plans from declarations only. It is the
// pure part of the projection and is used by the command and by tests.
func DeriveDBRealizationPlans(w ir.World, databaseFilter, queryFilter, providerFilter string) DBRealizationPlanSurface {
	return DeriveDBRealizationPlansWithMeasurements(w, databaseFilter, queryFilter, providerFilter, nil)
}

// DeriveDBRealizationPlansWithMeasurements derives the same plans and attaches
// supplied measurement records to candidates by full identity. It never
// aggregates: each matching record is listed as its own dataset/workload
// question, and an unmatched record is reported.
func DeriveDBRealizationPlansWithMeasurements(w ir.World, databaseFilter, queryFilter, providerFilter string, measurements []DBRealizationMeasurement) DBRealizationPlanSurface {
	out := DBRealizationPlanSurface{
		SchemaVersion: DBRealizationPlanSchemaVersion,
		Effect:        DBRealizationPlanEffect,
		Database:      databaseFilter,
		Query:         queryFilter,
		Provider:      providerFilter,
		AuthorityLimits: []string{
			"a-plan-is-a-read-only-projection-not-an-execution",
			"the-database-function-form-is-executed-by-the-callable-composition-only-where-the-declaration-form-and-provider-capability-allow-it; a-procedure-form-is-declared-but-not-executed-here",
			"structural-mapping-validation-does-not-prove-the-database-object-body-matches-the-contract-semantics",
			"asset-revision-is-a-declaration-not-an-observation-of-the-database-object",
			"contract-drift-unbound-is-not-current",
			"a-supported-provider-capability-row-is-not-evidence-that-a-specific-database-was-reached",
			"performance-is-not-measured-here-and-a-form-choice-is-not-a-performance-claim",
			"rendering-the-call-text-is-not-executing-it",
			"a-measurement-record-is-a-declared-observation-not-a-verification-by-this-projection",
			"measurements-are-not-aggregated-or-averaged-across-datasets-or-workloads",
			"comparison-basis-matching-does-not-establish-equivalent-execution-environments",
			"measurement-identity-matching-does-not-establish-current-implementation-revision",
			"declaration-match-does-not-establish-live-database-body-or-dependency-revision",
		},
	}
	out.Declarations.Databases = len(w.Databases)
	out.Declarations.SQLRealizations = len(w.ContractQuerySQLRealizations)
	out.Declarations.CallableRealizations = len(w.ContractQueryCallableRealizations)

	contracts, queryTargets := declaredContractQueries(w)
	out.Declarations.Contracts = len(contracts)
	out.Declarations.Queries = len(queryTargets)

	type planKey struct {
		target   realization.ContractQueryTarget
		provider environment.DatabaseProvider
	}
	candidates := map[planKey][]DBRealizationCandidate{}
	providers := map[planKey]environment.DatabaseProvider{}
	add := func(target realization.ContractQueryTarget, provider environment.DatabaseProvider, candidate DBRealizationCandidate) {
		if !matchesDBRealizationFilter(target, provider, databaseFilter, queryFilter, providerFilter) {
			return
		}
		key := planKey{target: target, provider: provider}
		candidates[key] = append(candidates[key], candidate)
		providers[key] = provider
	}

	for _, sqlRealization := range w.ContractQuerySQLRealizations {
		candidate := dbRealizationCandidateForSQL(sqlRealization, contracts)
		add(sqlRealization.Target, sqlRealization.Provider, candidate)
	}
	for _, callableRealization := range w.ContractQueryCallableRealizations {
		candidate := dbRealizationCandidateForCallable(callableRealization, contracts)
		add(callableRealization.Target, callableRealization.Provider, candidate)
	}

	var keys []planKey
	for key := range candidates {
		keys = append(keys, key)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].target.Identity() != keys[j].target.Identity() {
			return keys[i].target.Identity() < keys[j].target.Identity()
		}
		return keys[i].provider < keys[j].provider
	})
	for _, key := range keys {
		out.Plans = append(out.Plans, decideDBRealizationPlan(key.target, key.provider, candidates[key]))
	}

	// A declared Contract Query with no realization at all is stated as a plan
	// of its own, so "nothing declared" is visible instead of absent.
	if databaseFilter != "" || queryFilter != "" || providerFilter != "" {
		covered := map[string]bool{}
		for _, key := range keys {
			covered[key.target.Identity()] = true
		}
		var missing []realization.ContractQueryTarget
		for _, target := range queryTargets {
			if covered[target.Identity()] || !matchesDBRealizationQueryFilter(target, databaseFilter, queryFilter) {
				continue
			}
			missing = append(missing, target)
		}
		sort.Slice(missing, func(i, j int) bool { return missing[i].Identity() < missing[j].Identity() })
		for _, target := range missing {
			plan := DBRealizationPlan{
				Database: target.Database,
				Contract: target.Contract,
				Query:    target.Query,
				Provider: environment.DatabaseProvider(providerFilter),
				Status:   DBRealizationPlanNone,
				Reasons:  []string{"no-realization-declared"},
			}
			out.Plans = append(out.Plans, plan)
		}
	}

	sort.Slice(out.Plans, func(i, j int) bool {
		if out.Plans[i].Database != out.Plans[j].Database {
			return out.Plans[i].Database < out.Plans[j].Database
		}
		if out.Plans[i].Contract != out.Plans[j].Contract {
			return out.Plans[i].Contract < out.Plans[j].Contract
		}
		if out.Plans[i].Query != out.Plans[j].Query {
			return out.Plans[i].Query < out.Plans[j].Query
		}
		return out.Plans[i].Provider < out.Plans[j].Provider
	})
	out.Declarations.Measurements = len(measurements)
	attachDBRealizationMeasurements(&out, measurements)
	out.Declarations.Plans = len(out.Plans)
	for _, plan := range out.Plans {
		switch plan.Status {
		case DBRealizationPlanSelected:
			out.Declarations.Selected++
		case DBRealizationPlanAmbiguous:
			out.Declarations.Ambiguous++
		case DBRealizationPlanDeclaredOnly:
			out.Declarations.DeclaredOnly++
		case DBRealizationPlanNone:
			out.Declarations.None++
		case DBRealizationPlanContractNotFound:
			out.Declarations.ContractNotFound++
		}
		for _, candidate := range plan.Candidates {
			if candidate.Status == DBRealizationCandidateRejected {
				out.Declarations.Rejected++
			}
		}
	}
	return out
}

// declaredContractQueries indexes Contract Query signatures by target identity
// and lists every declared target. A contract is found by the database and
// contract IDs the target names; a Query name alone never picks a contract.
func declaredContractQueries(w ir.World) (map[string]database.QueryContract, []realization.ContractQueryTarget) {
	contracts := map[string]database.QueryContract{}
	var targets []realization.ContractQueryTarget
	for _, databaseDef := range w.Databases {
		for _, contract := range databaseDef.Contracts {
			for _, queryContract := range contract.Queries {
				target := realization.ContractQueryTarget{
					Database: databaseDef.ID,
					Contract: contract.ID,
					Query:    core.LocalName(queryContract.Name),
				}
				identity := target.Identity()
				if _, exists := contracts[identity]; !exists {
					contracts[identity] = queryContract
				}
				targets = append(targets, target)
			}
		}
	}
	sort.Slice(targets, func(i, j int) bool { return targets[i].Identity() < targets[j].Identity() })
	return contracts, targets
}

// matchesDBRealizationFilter applies the three optional filters. An empty
// filter accepts everything; a provider filter does not match the empty
// provider, so a plan that names no provider is not presented as a match.
func matchesDBRealizationFilter(target realization.ContractQueryTarget, provider environment.DatabaseProvider, databaseFilter, queryFilter, providerFilter string) bool {
	if !matchesDBRealizationQueryFilter(target, databaseFilter, queryFilter) {
		return false
	}
	if providerFilter != "" && string(provider) != providerFilter {
		return false
	}
	return true
}

// matchesDBRealizationQueryFilter narrows a target by database and Query. A
// provider filter narrows which providers are planned, not which declared
// Queries are reported, so it does not appear here.
func matchesDBRealizationQueryFilter(target realization.ContractQueryTarget, databaseFilter, queryFilter string) bool {
	if databaseFilter != "" && string(target.Database) != databaseFilter {
		return false
	}
	if queryFilter != "" && string(target.Query) != queryFilter && target.Identity() != queryFilter {
		return false
	}
	return true
}

// dbRealizationCandidateForSQL classifies one native SQL realization.
func dbRealizationCandidateForSQL(sqlRealization realization.ContractQuerySQLRealization, contracts map[string]database.QueryContract) DBRealizationCandidate {
	candidate := newDBRealizationCandidate(sqlRealization.Target, sqlRealization.Provider, sqlRealization.Form(), nil)
	candidate.AssetRevision = sqlRealization.AssetRevision
	contract, exists := contracts[sqlRealization.Target.Identity()]
	if !exists {
		candidate.Status = DBRealizationCandidateRejected
		candidate.Reasons = []string{"contract-not-found"}
		candidate.ContractDrift = realization.ContractDriftUnbound
		return candidate
	}
	candidate.ContractSignature = realization.ContractSignature(contract)
	candidate.DeclarationFingerprint = DBSQLDeclarationFingerprint(sqlRealization)
	candidate.ContractDrift = realization.ContractDrift(sqlRealization.ContractRevision, contract)
	if candidate.ContractDrift == realization.ContractDriftStale {
		candidate.Status = DBRealizationCandidateRejected
		candidate.Reasons = []string{"contract-revision-stale"}
		return candidate
	}
	if err := sqlRealization.ValidateContract(contract); err != nil {
		candidate.Status = DBRealizationCandidateRejected
		candidate.Reasons = []string{"invalid-contract-mapping: " + err.Error()}
		return candidate
	}
	if !dbContractQueryExecutionSupported(sqlRealization.Provider) {
		candidate.Status = DBRealizationCandidateRejected
		candidate.Reasons = []string{"provider-does-not-compose-contract-query-execution"}
		return candidate
	}
	candidate.Status = DBRealizationCandidateExecutable
	return candidate
}

// dbRealizationCandidateForCallable classifies one stored procedure or
// database function realization. Structural validity and runnability are
// different answers: a valid callable is still "declared-not-executable" in
// this binary because no callable executor is composed.
func dbRealizationCandidateForCallable(callableRealization realization.ContractQueryCallableRealization, contracts map[string]database.QueryContract) DBRealizationCandidate {
	callable := callableRealization.Callable
	candidate := newDBRealizationCandidate(callableRealization.Target, callableRealization.Provider, callableRealization.Form, &callable)
	candidate.AssetRevision = callableRealization.AssetRevision
	contract, exists := contracts[callableRealization.Target.Identity()]
	if !exists {
		candidate.Status = DBRealizationCandidateRejected
		candidate.Reasons = []string{"contract-not-found"}
		candidate.ContractDrift = realization.ContractDriftUnbound
		return candidate
	}
	candidate.ContractSignature = realization.ContractSignature(contract)
	candidate.DeclarationFingerprint = DBCallableDeclarationFingerprint(callableRealization)
	candidate.ContractDrift = realization.ContractDrift(callableRealization.ContractRevision, contract)
	if candidate.ContractDrift == realization.ContractDriftStale {
		candidate.Status = DBRealizationCandidateRejected
		candidate.Reasons = []string{"contract-revision-stale"}
		return candidate
	}
	if err := callableRealization.ValidateContract(contract); err != nil {
		candidate.Status = DBRealizationCandidateRejected
		candidate.Reasons = []string{"invalid-contract-mapping: " + err.Error()}
		return candidate
	}
	candidate.Invocation = renderDBRealizationInvocation(callableRealization)
	if callableRealization.Form == realization.DBExecutionFormDatabaseFunction && dbCallableQueryExecutionSupported(callableRealization.Provider) {
		candidate.Status = DBRealizationCandidateExecutable
		return candidate
	}
	candidate.Status = DBRealizationCandidateDeclared
	candidate.Reasons = []string{"procedure-or-provider-form-does-not-compose-callable-execution"}
	return candidate
}

// renderDBRealizationInvocation renders the call text for a declared callable
// realization, or records why this provider/form cannot render one yet. The
// renderer does not connect, read the object signature or execute.
func renderDBRealizationInvocation(callableRealization realization.ContractQueryCallableRealization) *DBRealizationInvocation {
	invocation, err := dbcallexpr.Render(callableRealization.Provider, callableRealization)
	if err != nil {
		return &DBRealizationInvocation{
			SchemaVersion: dbcallexpr.SchemaVersion,
			Effect:        dbcallexpr.Effect,
			Provider:      callableRealization.Provider,
			Reasons:       []string{"call-text-rendering-unsupported: " + err.Error()},
		}
	}
	return &DBRealizationInvocation{
		SchemaVersion: invocation.SchemaVersion,
		Effect:        invocation.Effect,
		Provider:      invocation.Provider,
		Object:        invocation.Object,
		ArgumentOrder: invocation.ArgumentOrder,
		CallText:      invocation.CallText,
		Limits:        invocation.Limits,
	}
}

func newDBRealizationCandidate(target realization.ContractQueryTarget, provider environment.DatabaseProvider, form realization.DBExecutionForm, callable *realization.ContractQueryCallable) DBRealizationCandidate {
	identity := target.Identity() + "/" + string(form) + "/" + string(provider)
	if form == realization.DBExecutionFormNativeSQL {
		identity = target.Identity() + "/sql/" + string(provider)
	}
	return DBRealizationCandidate{
		Identity:      identity,
		Form:          form,
		Provider:      provider,
		Callable:      callable,
		ContractDrift: realization.ContractDriftUnbound,
		Status:        DBRealizationCandidateRejected,
		binding: DBRealizationMeasurementBinding{
			Target:   target,
			Provider: provider,
			Form:     form,
			Callable: callableIdentity(callable),
		},
	}
}

// callableIdentity returns the database object identity for a callable
// candidate, and empty for the native SQL form.
func callableIdentity(callable *realization.ContractQueryCallable) string {
	if callable == nil {
		return ""
	}
	return callable.Identity()
}

// dbContractQueryExecutionSupported asks the same provider-capability table the
// binary publishes, so the plan cannot claim an executor composition reports as
// absent.
func dbContractQueryExecutionSupported(provider environment.DatabaseProvider) bool {
	table := dbrealization.ProviderCapabilitiesOf()
	for _, row := range table.Rows {
		if row.Provider == provider && row.Capability == dbrealization.CapabilityContractQueryExecution {
			return row.Supported
		}
	}
	return false
}

// dbCallableQueryExecutionSupported asks the provider capability table whether
// the callable executor composition covers this provider. The database-function
// form still has to be the declared form; the table does not claim procedure
// execution.
func dbCallableQueryExecutionSupported(provider environment.DatabaseProvider) bool {
	table := dbrealization.ProviderCapabilitiesOf()
	for _, row := range table.Rows {
		if row.Provider == provider && row.Capability == dbrealization.CapabilityCallableQueryExecution {
			return row.Supported
		}
	}
	return false
}

// decideDBRealizationPlan selects exactly one executable candidate or states
// why it cannot. It never falls back to a different form or provider.
func decideDBRealizationPlan(target realization.ContractQueryTarget, provider environment.DatabaseProvider, candidates []DBRealizationCandidate) DBRealizationPlan {
	plan := DBRealizationPlan{
		Database:   target.Database,
		Contract:   target.Contract,
		Query:      target.Query,
		Provider:   provider,
		Candidates: candidates,
	}
	sort.Slice(plan.Candidates, func(i, j int) bool { return plan.Candidates[i].Identity < plan.Candidates[j].Identity })
	var executable []DBRealizationCandidate
	var declared []DBRealizationCandidate
	allCandidatesMissContract := len(plan.Candidates) > 0
	for _, candidate := range plan.Candidates {
		switch candidate.Status {
		case DBRealizationCandidateExecutable:
			executable = append(executable, candidate)
		case DBRealizationCandidateDeclared:
			declared = append(declared, candidate)
		}
		if !hasCandidateReason(candidate, "contract-not-found") {
			allCandidatesMissContract = false
		}
	}
	switch {
	case len(executable) == 1:
		plan.Status = DBRealizationPlanSelected
		selected := executable[0]
		plan.Selected = &DBRealizationSelection{
			Identity: selected.Identity,
			Form:     selected.Form,
			Provider: selected.Provider,
			Callable: selected.Callable,
		}
	case len(executable) > 1:
		plan.Status = DBRealizationPlanAmbiguous
		plan.Reasons = []string{"more-than-one-executable-realization-for-the-same-target-and-provider"}
	case len(declared) > 0:
		plan.Status = DBRealizationPlanDeclaredOnly
		plan.Reasons = []string{"only-callable-forms-are-declared-but-none-is-executable-for-this-provider-or-form"}
	case allCandidatesMissContract:
		// The declarations name a Contract Query this World does not define.
		// Reporting the plan as "none" would hide which declaration is
		// unresolvable; the status names it and the candidates keep the detail.
		plan.Status = DBRealizationPlanContractNotFound
		plan.Reasons = []string{"contract-not-found"}
	default:
		plan.Status = DBRealizationPlanNone
		plan.Reasons = []string{"no-valid-realization-for-the-target-and-provider"}
	}
	return plan
}

// attachDBRealizationMeasurements binds measurement records to candidates by
// their full identity, reports every record no candidate matched, and builds
// comparison groups from the records that did match.
func attachDBRealizationMeasurements(surface *DBRealizationPlanSurface, measurements []DBRealizationMeasurement) {
	byIdentity := map[string][]DBRealizationMeasurement{}
	for _, measurement := range measurements {
		byIdentity[measurement.Binding().Identity()] = append(byIdentity[measurement.Binding().Identity()], measurement)
	}
	matched := map[string]struct{}{}
	var matchedMeasurements []DBRealizationMeasurement
	for planIndex := range surface.Plans {
		for candidateIndex := range surface.Plans[planIndex].Candidates {
			candidate := &surface.Plans[planIndex].Candidates[candidateIndex]
			identity := candidate.binding.Identity()
			records, exists := byIdentity[identity]
			if !exists {
				candidate.Performance = &DBRealizationPerformanceState{
					Measured: false,
					Reason:   "no-matching-measurement-record",
				}
				continue
			}
			matched[identity] = struct{}{}
			matchedMeasurements = append(matchedMeasurements, records...)
			runs := make([]DBRealizationMeasuredRun, 0, len(records))
			for _, record := range records {
				runs = append(runs, DBRealizationMeasuredRun{
					ContractSignature:      record.ContractSignature,
					DeclarationFingerprint: record.DeclarationFingerprint,
					DeclarationMatch:       dbMeasurementDeclarationMatch(record, *candidate),

					DatasetDigest:   record.DatasetDigest,
					WorkloadDigest:  record.WorkloadDigest,
					ExpectedDigest:  record.ExpectedDigest,
					SampleCount:     record.SampleCount,
					P50Microseconds: record.P50Microseconds,
					P95Microseconds: record.P95Microseconds,
					MeasuredAt:      record.MeasuredAt,
					Host:            record.Host,
					ProviderVersion: record.ProviderVersion,
					Notes:           record.Notes,
				})
			}
			candidate.Performance = &DBRealizationPerformanceState{
				Measured:     true,
				Measurements: runs,
			}
		}
	}
	for identity := range byIdentity {
		if _, exists := matched[identity]; exists {
			continue
		}
		surface.UnmatchedMeasurements = append(surface.UnmatchedMeasurements, DBRealizationUnmatchedMeasurement{
			Identity: identity,
			Reason:   "no-declared-candidate-has-this-identity",
		})
	}
	sort.Slice(surface.UnmatchedMeasurements, func(i, j int) bool {
		return surface.UnmatchedMeasurements[i].Identity < surface.UnmatchedMeasurements[j].Identity
	})
	surface.Comparisons = CompareDBRealizationMeasurements(matchedMeasurements)
}

// hasCandidateReason reports whether a candidate's reasons name the given code,
// comparing whole reason entries so "contract-not-found" is not matched inside
// "invalid-contract-mapping: contract-not-found".
func hasCandidateReason(candidate DBRealizationCandidate, code string) bool {
	for _, reason := range candidate.Reasons {
		if reason == code {
			return true
		}
	}
	return false
}
