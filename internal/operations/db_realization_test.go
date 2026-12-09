package operations

import (
	"strings"
	"testing"

	"tei/internal/database"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query"
	"tei/internal/realization"
)

// dbRealizationPlanFixture builds one declared Contract Query and, unless a
// caller replaces them, one native SQL realization and one callable realization
// for that Query. The numbers and names are written here, not read out of an
// implementation, so the expected answer below is independent of the code.
func dbRealizationPlanFixture() ir.World {
	contract := database.QueryContract{
		Name: "find_by_id",
		Inputs: []database.QueryInput{
			{Name: "id", Type: "customer.customer_id"},
		},
		Result:            "customer.customer",
		ResultCardinality: database.QueryResultZeroOrOne,
	}
	sqlRealization := realization.ContractQuerySQLRealization{
		Target: realization.ContractQueryTarget{
			Database: "master_data",
			Contract: "master_data.customer",
			Query:    "find_by_id",
		},
		Provider: environment.ProviderPostgres,
		Source:   "select CUSTOMER_ID, NAME from CUSTOMER_MASTER where CUSTOMER_ID = :customer_id",
		Inputs: []realization.ContractQueryInputParameterMapping{
			{Input: "id", Parameter: "customer_id"},
		},
		ResultColumns: []query.ResultColumnMapping{
			{Column: "CUSTOMER_ID", Attribute: "customer.customer.customer_id"},
			{Column: "NAME", Attribute: "customer.customer.name"},
		},
	}
	callableRealization := realization.ContractQueryCallableRealization{
		Target:        sqlRealization.Target,
		Provider:      environment.ProviderPostgres,
		Form:          realization.DBExecutionFormDatabaseFunction,
		Callable:      realization.ContractQueryCallable{Schema: "customer_api", Name: "find_customer"},
		Inputs:        sqlRealization.Inputs,
		ResultColumns: sqlRealization.ResultColumns,
	}
	return ir.World{
		Databases: []database.Database{{
			ID:        "master_data",
			Kind:      "relational",
			Ownership: database.OwnershipExternalObserved,
			Contracts: []database.Contract{{
				ID:      "master_data.customer",
				Version: database.ContractVersion{Major: 1, Minor: 0},
				Queries: []database.QueryContract{contract},
			}},
		}},
		ContractQuerySQLRealizations:      []realization.ContractQuerySQLRealization{sqlRealization},
		ContractQueryCallableRealizations: []realization.ContractQueryCallableRealization{callableRealization},
	}
}

func TestDBRealizationPlanSelectsTheOnlyExecutableNativeSQL(t *testing.T) {
	surface := DeriveDBRealizationPlans(dbRealizationPlanFixture(), "", "", "")
	if surface.SchemaVersion != DBRealizationPlanSchemaVersion {
		t.Fatalf("schema version changed: %s", surface.SchemaVersion)
	}
	if surface.Effect != "read-only" {
		t.Fatalf("effect changed: %s", surface.Effect)
	}
	if len(surface.Plans) != 1 {
		t.Fatalf("expected one plan, got %d: %#v", len(surface.Plans), surface.Plans)
	}
	plan := surface.Plans[0]
	if plan.Status != DBRealizationPlanSelected {
		t.Fatalf("one executable native SQL must be selected, got %s: %#v", plan.Status, plan)
	}
	if plan.Selected == nil || plan.Selected.Form != realization.DBExecutionFormNativeSQL {
		t.Fatalf("the selected realization is not the native SQL one: %#v", plan.Selected)
	}
	if len(plan.Candidates) != 2 {
		t.Fatalf("both declared candidates must be reported: %#v", plan.Candidates)
	}
	for _, candidate := range plan.Candidates {
		if candidate.Status == DBRealizationCandidateExecutable {
			if candidate.ContractDrift != realization.ContractDriftUnbound {
				t.Fatalf("an undeclared contract revision was not unbound: %#v", candidate)
			}
		}
		if candidate.Status == DBRealizationCandidateDeclared {
			if len(candidate.Reasons) == 0 || !strings.Contains(strings.Join(candidate.Reasons, " "), "no-callable-executor") {
				t.Fatalf("a declared callable did not carry its reason: %#v", candidate)
			}
		}
	}
	if len(surface.AuthorityLimits) == 0 {
		t.Fatalf("the surface states no authority limits")
	}
}

func TestDBRealizationPlanDeclaresCallableOnlyAsNotExecutable(t *testing.T) {
	world := dbRealizationPlanFixture()
	world.ContractQuerySQLRealizations = nil

	surface := DeriveDBRealizationPlans(world, "", "", "")
	if len(surface.Plans) != 1 {
		t.Fatalf("expected one plan, got %d", len(surface.Plans))
	}
	plan := surface.Plans[0]
	if plan.Status != DBRealizationPlanDeclaredOnly {
		t.Fatalf("a callable-only plan must not claim execution, got %s", plan.Status)
	}
	if plan.Selected != nil {
		t.Fatalf("a declared callable was selected for execution: %#v", plan.Selected)
	}
	if len(plan.Candidates) != 1 || plan.Candidates[0].Form != realization.DBExecutionFormDatabaseFunction {
		t.Fatalf("the declared callable is not reported: %#v", plan.Candidates)
	}
	invocation := plan.Candidates[0].Invocation
	if invocation == nil {
		t.Fatalf("a renderable postgres function carries no invocation rendering: %#v", plan.Candidates[0])
	}
	wantCallText := `SELECT * FROM "customer_api"."find_customer"("customer_id" => :customer_id)`
	if invocation.CallText != wantCallText {
		t.Fatalf("rendered call text changed:\n got: %s\nwant: %s", invocation.CallText, wantCallText)
	}
	if len(invocation.ArgumentOrder) != 1 || invocation.ArgumentOrder[0] != "customer_id" {
		t.Fatalf("rendered argument order changed: %#v", invocation.ArgumentOrder)
	}
	if len(invocation.Limits) == 0 {
		t.Fatalf("the invocation rendering states no limits")
	}
}

// A provider or form the renderer does not cover is still a declared
// realization; the plan names the rendering gap instead of selecting a
// different provider or form.
func TestDBRealizationPlanNamesUnsupportedCallTextRendering(t *testing.T) {
	world := dbRealizationPlanFixture()
	world.ContractQuerySQLRealizations = nil
	world.ContractQueryCallableRealizations[0].Provider = environment.ProviderOracle
	world.ContractQueryCallableRealizations[0].Form = realization.DBExecutionFormStoredProcedure

	surface := DeriveDBRealizationPlans(world, "", "", "")
	if len(surface.Plans) != 1 {
		t.Fatalf("expected one plan, got %d", len(surface.Plans))
	}
	plan := surface.Plans[0]
	if plan.Status != DBRealizationPlanDeclaredOnly {
		t.Fatalf("a declared callable must not claim execution, got %s", plan.Status)
	}
	invocation := plan.Candidates[0].Invocation
	if invocation == nil || len(invocation.Reasons) == 0 || invocation.CallText != "" {
		t.Fatalf("an unsupported rendering was not named: %#v", invocation)
	}
	if !strings.Contains(strings.Join(invocation.Reasons, " "), "call-text-rendering-unsupported") {
		t.Fatalf("the rendering gap reason changed: %#v", invocation.Reasons)
	}
}

func TestDBRealizationPlanRejectsAStaleContractRevision(t *testing.T) {
	world := dbRealizationPlanFixture()
	world.ContractQuerySQLRealizations[0].ContractRevision = "sha256:not-the-current-contract"

	surface := DeriveDBRealizationPlans(world, "", "", "")
	plan := surface.Plans[0]
	if plan.Status != DBRealizationPlanDeclaredOnly {
		// The callable is still declared, so the pair is not "none"; the stale
		// SQL candidate must not be the selected one either.
		if plan.Status == DBRealizationPlanSelected {
			t.Fatalf("a stale SQL realization was selected: %#v", plan.Selected)
		}
	}
	var rejected *DBRealizationCandidate
	for i := range plan.Candidates {
		if plan.Candidates[i].Form == realization.DBExecutionFormNativeSQL {
			rejected = &plan.Candidates[i]
		}
	}
	if rejected == nil || rejected.Status != DBRealizationCandidateRejected {
		t.Fatalf("the stale candidate was not rejected: %#v", plan.Candidates)
	}
	if rejected.ContractDrift != realization.ContractDriftStale {
		t.Fatalf("the stale candidate did not report stale drift: %#v", rejected)
	}
	if len(rejected.Reasons) == 0 || !strings.Contains(strings.Join(rejected.Reasons, " "), "contract-revision-stale") {
		t.Fatalf("the stale candidate did not name the reason: %#v", rejected)
	}
}

func TestDBRealizationPlanRefusesAmbiguousCandidates(t *testing.T) {
	world := dbRealizationPlanFixture()
	second := world.ContractQuerySQLRealizations[0]
	second.Source = "select CUSTOMER_ID from CUSTOMER_MASTER where CUSTOMER_ID = :customer_id"
	world.ContractQuerySQLRealizations = append(world.ContractQuerySQLRealizations, second)

	surface := DeriveDBRealizationPlans(world, "", "", "")
	plan := surface.Plans[0]
	if plan.Status != DBRealizationPlanAmbiguous {
		t.Fatalf("two executable realizations must be ambiguous, got %s", plan.Status)
	}
	if plan.Selected != nil {
		t.Fatalf("an ambiguous plan selected one candidate: %#v", plan.Selected)
	}
}

func TestDBRealizationPlanRejectsAnInvalidMapping(t *testing.T) {
	world := dbRealizationPlanFixture()
	world.ContractQuerySQLRealizations[0].Inputs = nil

	surface := DeriveDBRealizationPlans(world, "", "", "")
	plan := surface.Plans[0]
	if plan.Status == DBRealizationPlanSelected {
		t.Fatalf("a realization with no input mapping was selected")
	}
	var rejected *DBRealizationCandidate
	for i := range plan.Candidates {
		if plan.Candidates[i].Form == realization.DBExecutionFormNativeSQL {
			rejected = &plan.Candidates[i]
		}
	}
	if rejected == nil || rejected.Status != DBRealizationCandidateRejected {
		t.Fatalf("the invalid candidate was not rejected: %#v", plan.Candidates)
	}
	if len(rejected.Reasons) == 0 || !strings.Contains(strings.Join(rejected.Reasons, " "), "invalid-contract-mapping") {
		t.Fatalf("the invalid candidate did not name the reason: %#v", rejected)
	}
}

func TestDBRealizationPlanNamesNoRealizationForAFilteredQuery(t *testing.T) {
	world := dbRealizationPlanFixture()
	world.ContractQuerySQLRealizations = nil
	world.ContractQueryCallableRealizations = nil

	surface := DeriveDBRealizationPlans(world, "", "", "postgres")
	if len(surface.Plans) != 1 {
		t.Fatalf("a declared Query with no realization must still be reported, got %d", len(surface.Plans))
	}
	plan := surface.Plans[0]
	if plan.Status != DBRealizationPlanNone {
		t.Fatalf("a Query with no realization must be none, got %s", plan.Status)
	}
	if len(plan.Reasons) == 0 || !strings.Contains(strings.Join(plan.Reasons, " "), "no-realization-declared") {
		t.Fatalf("the gap was not named: %#v", plan.Reasons)
	}
}

func TestDBRealizationPlanRejectsAProviderThatIsNotExecutable(t *testing.T) {
	world := dbRealizationPlanFixture()
	world.ContractQuerySQLRealizations[0].Provider = environment.DatabaseProvider("generic")

	surface := DeriveDBRealizationPlans(world, "", "", "")
	plan := surface.Plans[0]
	if plan.Status == DBRealizationPlanSelected {
		t.Fatalf("a provider with no composed executor was selected")
	}
	var rejected *DBRealizationCandidate
	for i := range plan.Candidates {
		if plan.Candidates[i].Provider == environment.DatabaseProvider("generic") {
			rejected = &plan.Candidates[i]
		}
	}
	if rejected == nil || rejected.Status != DBRealizationCandidateRejected {
		t.Fatalf("the unsupported provider candidate was not rejected: %#v", plan.Candidates)
	}
	if len(rejected.Reasons) == 0 || !strings.Contains(strings.Join(rejected.Reasons, " "), "provider-does-not-compose") {
		t.Fatalf("the unsupported provider reason was not named: %#v", rejected)
	}
}

func TestDBRealizationPlanReportsAContractThatDoesNotExist(t *testing.T) {
	world := dbRealizationPlanFixture()
	world.Databases = nil

	surface := DeriveDBRealizationPlans(world, "", "", "")
	if len(surface.Plans) != 1 {
		t.Fatalf("expected one plan, got %d", len(surface.Plans))
	}
	plan := surface.Plans[0]
	if plan.Status != DBRealizationPlanContractNotFound {
		t.Fatalf("a plan whose candidates all miss the contract must say contract-not-found, got %s", plan.Status)
	}
	if len(plan.Reasons) == 0 || plan.Reasons[0] != "contract-not-found" {
		t.Fatalf("the contract gap was not named: %#v", plan.Reasons)
	}
	var rejected bool
	for _, candidate := range plan.Candidates {
		if candidate.Status == DBRealizationCandidateRejected && strings.Contains(strings.Join(candidate.Reasons, " "), "contract-not-found") {
			rejected = true
		}
	}
	if !rejected {
		t.Fatalf("the missing contract was not named: %#v", plan.Candidates)
	}
}

func TestDBRealizationPlanFiltersDoNotInventPlans(t *testing.T) {
	world := dbRealizationPlanFixture()
	surface := DeriveDBRealizationPlans(world, "other_database", "no_such_query", "")
	if len(surface.Plans) != 0 {
		t.Fatalf("an unmatched filter produced a plan: %#v", surface.Plans)
	}
	if surface.Declarations.Queries != 1 || surface.Declarations.SQLRealizations != 1 || surface.Declarations.CallableRealizations != 1 {
		t.Fatalf("declaration counts changed: %#v", surface.Declarations)
	}
}
