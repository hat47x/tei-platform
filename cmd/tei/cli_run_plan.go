package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/executionobservation"
	"tei/internal/ir"
	"tei/internal/operations"
	"tei/internal/periodstate"
	"tei/internal/permission"
	"tei/internal/runlog"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// runPlanResult is the `result` body of `tei run-plan`.
type runPlanResult struct {
	Preflight execution.Preflight `json:"preflight"`
	// Plans names every plan the Workspace declares, so a caller reading a
	// successful answer can see the other plans without opening the Source. A
	// failed answer names them in the error message instead, because it stays
	// one envelope with one error.
	Plans []runPlanSummary `json:"plans"`
	// PeriodState names where the runtime period states came from, because a
	// preflight that read no state and one that read "open" can reach the same
	// answer for different reasons.
	PeriodState runPlanPeriodState `json:"periodState"`
	// OutputRows is present only when the caller asked for the row counts with
	// -output-dsn. Its absence means "not counted", which is different from an
	// empty list ("counted, nothing declared").
	OutputRows []execution.OutputResult `json:"outputRows,omitempty"`
	// OutputReport renders the same counts as a report body. It is present
	// exactly when OutputRows is, and comes from the same results: two reads
	// could disagree, one read rendered two ways cannot.
	OutputReport string `json:"outputReport,omitempty"`
	// Run is present only when the caller asked for the plan to run with
	// -execute. Its absence means the command stayed read-only, which is the
	// default and the answer a scheduler reads first.
	Run *execution.PlanRunResult `json:"run,omitempty"`
	// WorldFingerprint and SourceIndexFingerprint identify the version this
	// answer was read from, with the same computation every other read-only
	// command uses. They are observations of the read version, not proof that
	// the Workspace is valid.
	WorldFingerprint       string `json:"worldFingerprint"`
	SourceIndexFingerprint string `json:"sourceIndexFingerprint"`
	// RunObservation is present only when -run-log named a journal. It is the
	// observation of what that journal recorded for this run key: the steps
	// that finished, the answers each operation gave, the operations whose
	// effect is unconfirmed, and the revisions the earlier attempt ran under.
	// It is a reading of the journal, not a proof that the recorded values are
	// correct or that an effect landed.
	RunObservation *executionobservation.Run `json:"runObservation,omitempty"`
}

// runPlanSummary is one declared plan, as a caller needs to name it.
type runPlanSummary struct {
	ID         string   `json:"id"`
	Operations []string `json:"operations"`
	Key        []string `json:"key"`
	Autonomy   string   `json:"autonomy,omitempty"`
	Resume     string   `json:"resume,omitempty"`
}

// runPlanPeriodState says which period states the preflight used.
type runPlanPeriodState struct {
	Source string            `json:"source"`
	States map[string]string `json:"states,omitempty"`
}

// runPlanInputs is what `tei run-plan` reads. Every field is an input; nothing
// here is written.
type runPlanInputs struct {
	Workspace  string
	Plan       string
	Inputs     []string
	Periods    string
	PeriodFile string
	RunLogPath string
	// LifecyclePath, when set with -lifecycle, names the command lifecycle
	// state file to read. With it the preflight can answer what a lookup of an
	// unresolved operation would conclude; without it such operations stay
	// blocked and the preflight says a lookup is needed.
	LifecyclePath string
	// LookupBindingPath, when set with -lookup-binding, names the external
	// call Binding JSON a delegated operation's result inquiry uses. It is the
	// caller's own choice of base URL, credential environment name, timeout and
	// lookup path; the document does not carry them.
	LookupBindingPath string
	// LookupDocumentPath names the published contract the binding's lookup
	// request belongs to.
	LookupDocumentPath string
	// LookupOperation names the imported operation whose result inquiry the
	// lookup addresses. A one-operation document needs no name.
	LookupOperation string
	// LookupKeyTemplate spells the identity an earlier attempt sent under.
	// {operation} and {runKey} are the two facts the command knows.
	LookupKeyTemplate string
	// LookupObservedMeans is the caller's statement about what an observed
	// inquiry answer means for the earlier attempt's effect: blocked (the
	// default, which reports the undecided question), applied, or not-applied.
	LookupObservedMeans string
	// BusinessDate derives the key values from a business date instead of
	// reading them from -input. A scheduler knows the date it is firing for,
	// not the fiscal month and sequence that date identifies; the calendar
	// declaration is what turns one into the other.
	BusinessDate string
	// Holidays is the path to a JSON array of dates the calendar excludes.
	// The holiday set is business data, so a caller supplies it: the
	// derivation does not read a table.
	Holidays string
	// TimeZone is the IANA name the business date is read in. Required when
	// -business-date is given, because the zone decides which date an instant
	// is.
	TimeZone string
	// OutputDSN, when set, makes the command also count the rows of each
	// declared output in a real database. It is a separate, opt-in input
	// because the preflight's authority limit says it reads no business data:
	// adding the count silently would make that limit false.
	OutputDSN string
	// Execute, when set with -execute, runs the plan through the command
	// boundary after the preflight says it is runnable. Without it the command
	// stays read-only, exactly as before.
	Execute bool
	// Application is the application the plan runs inside (-application). A
	// plan names capabilities; the command boundary needs the application that
	// registers the patterns serving them.
	Application string
	// OperationInputs are the input values for the plan's operations
	// (-operation-input, repeatable name=value). They are keyed by the
	// capability's input names, which are not the plan's key names: a key
	// identifies the run, an input is what the operation is called with. One
	// name can serve both when the caller repeats it under both spellings.
	OperationInputs []string
	// StoreDSN, when set with -execute, names the real PostgreSQL database the
	// declared effects are applied to, through the general store unit
	// (internal/saveunit). Without it the run applies the effects to the
	// in-memory reference only, and the answer says durability: none.
	StoreDSN string
	// StoreConfirm is the disposable-database confirmation (-store-confirm):
	// the name of the database StoreDSN points at. A write to a real database
	// runs only when the caller named the exact database twice (DSN and
	// confirmation), so a mistyped DSN cannot write somewhere unintended.
	StoreConfirm string
	// GrantEnv is the environment whose declared permission grants authorize
	// the run (-grant-env). The environment is the declaration a host
	// approved; the run carries no credential of its own. Without it the run
	// keeps the reference authorizer, which is the read-only path.
	GrantEnv string
	// Breakpoints are the operations the run must stop before (-breakpoint,
	// repeatable). The caller who named them is attending the run, so they
	// apply as breakpoints rather than refusals, and resuming the same run key
	// continues after the stop.
	Breakpoints []string
}

// runRunPlanCommand answers what a declared run plan would do, without doing
// it. The decision, the recorded-step skip and the unattended stop condition
// are the same code the runner uses (execution.PreflightRun), so the command
// cannot describe a run it would not perform.
func runRunPlanCommand(inputs runPlanInputs, out io.Writer) (int, error) {
	if strings.TrimSpace(inputs.Workspace) == "" {
		return resultInvalidArgument(out, "run-plan", "run-plan requires -workspace")
	}
	if strings.TrimSpace(inputs.Plan) == "" {
		return resultInvalidArgument(out, "run-plan", "run-plan requires -run-plan (a declared ID, or its short name)")
	}

	// Refused before anything is read: parseRunPlanInputs builds a map, so the
	// later value of a repeated name would silently win.
	if err := repeatedRunPlanInput("-input", inputs.Inputs); err != nil {
		return resultInvalidArgument(out, "run-plan", err.Error())
	}
	if err := repeatedRunPlanInput("-operation-input", inputs.OperationInputs); err != nil {
		return resultInvalidArgument(out, "run-plan", err.Error())
	}

	loaded, err := workspace.Load(inputs.Workspace)
	if err != nil {
		return resultLoadFailure(out, "run-plan", err)
	}
	index, err := workspace.BuildSourceIndex(inputs.Workspace, loaded)
	if err != nil {
		return emitResult(out, resultFailure("run-plan", resultCodeSourceIndexFailed, err), 2)
	}
	worldFingerprint, sourceFingerprint, err := operations.WorkspaceProjectionFingerprints(loaded.World, index)
	if err != nil {
		return emitResult(out, resultFailure("run-plan", resultCodeSourceIndexFailed, err), 2)
	}

	plan, err := execution.FindRunPlan(loaded.World, strings.TrimSpace(inputs.Plan))
	if err != nil {
		// A caller that guessed a name needs the exact spellings. The list is
		// in the error message rather than in a second result shape, so a
		// failed call stays one envelope with one error.
		return emitResult(out, resultFailure("run-plan", "RUN_PLAN_UNKNOWN_PLAN",
			fmt.Errorf("%w; %s", err, declaredPlanSentence(loaded.World))), 2)
	}

	keyValues, err := runPlanKeyValues(loaded.World, plan, inputs)
	if err != nil {
		return resultInvalidArgument(out, "run-plan", err.Error())
	}

	// The journal is read, never appended. Without -run-log the run state is
	// not given at all, and the preflight says so instead of guessing that no
	// earlier attempt exists.
	var journal execution.Journal
	if strings.TrimSpace(inputs.RunLogPath) != "" {
		journal = runlog.File{Path: inputs.RunLogPath}
	}

	states, source, err := runPlanPeriodStates(inputs.Periods, inputs.PeriodFile)
	if err != nil {
		return resultInvalidArgument(out, "run-plan", err.Error())
	}
	preconditions := execution.CombinePreconditions(
		execution.PeriodPreconditions(operations.DeriveOperationSurface(loaded.World, ""), states),
		execution.EffectPreconditions(declaredEffectRules(loaded.World), nil),
	)

	// The revisions this preflight reads are the ones the answer is based on.
	// The plan revision is the plan declaration alone, so an unrelated edit
	// elsewhere does not refuse a resume; the source revision covers the whole
	// source, because an operation's definition changing is exactly the case
	// where continuing would apply different rules.
	planRevision, err := runPlanRevision(plan)
	if err != nil {
		return emitResult(out, resultFailure("run-plan", "RUN_PLAN_PREFLIGHT_FAILED", err), 1)
	}
	// The requirements the declarations place on the binding, and what this
	// command's execution environment supplies for them. The statement is
	// made here because this is the only place that knows what it wired: the
	// run log is the operation identity and confirmed-result record for plan
	// steps, and no plan step compares a detail-set digest, so a capability
	// declaring detailGuard is refused with that named instead of being run
	// and reported as succeeded.
	supplied := execution.SuppliedRequirements{
		OperationIdentity: strings.TrimSpace(inputs.RunLogPath) != "",
		DetailSetDigest:   false,
	}
	// Two flags are refused before anything is read when they cannot take effect.
	// A store flag names where an execution writes: without -execute nothing is
	// executed, so accepting the flag would silently drop the address the caller
	// named. An operation input no step declares is dropped the same way: the
	// boundary only reads the inputs its capability declares, so a value nobody
	// reads must be refused rather than reported as ready.
	if !inputs.Execute {
		if strings.TrimSpace(inputs.StoreDSN) != "" || strings.TrimSpace(inputs.StoreConfirm) != "" {
			return resultInvalidArgument(out, "run-plan", "-store-dsn and -store-confirm name where an execution writes; without -execute nothing is executed, so the address would be silently unused")
		}
	}
	operationValues := parseRunPlanInputs(inputs.OperationInputs)
	if undeclared := execution.UndeclaredOperationInputs(loaded.World, plan, operationValues); len(undeclared) > 0 {
		declared := execution.DeclaredInputNames(loaded.World, plan)
		return resultInvalidArgument(out, "run-plan", fmt.Sprintf("-operation-input names %s, which none of the plan's capabilities declares (declared: %s; expected: and expected_null: name an attribute, and expected_version a version, that an update or delete step stores); a value the boundary does not read would be silently dropped",
			strings.Join(undeclared, ", "), strings.Join(declared, ", ")))
	}
	if err := execution.ConflictingReadValues(loaded.World, plan, operationValues); err != nil {
		return resultInvalidArgument(out, "run-plan", "-operation-input: "+err.Error())
	}
	preflight, err := execution.PreflightRun(execution.PreflightRequest{
		Plan:          plan,
		KeyValues:     keyValues,
		Journal:       journal,
		Preconditions: preconditions,
		Binding: runlog.Binding{
			PlanRevision:   planRevision,
			SourceRevision: sourceFingerprint,
		},
		Resolve:        runPlanResolve(loaded.World, plan, inputs, keyValues, journal),
		World:          loaded.World,
		Supplied:       supplied,
		Values:         operationValues,
		InFlight:       runPlanInFlight(journal),
		LifecycleStore: runPlanLifecycleStore(inputs.LifecyclePath),
	})
	if err != nil {
		return emitResult(out, resultFailure("run-plan", "RUN_PLAN_PREFLIGHT_FAILED", err), 1)
	}

	body := runPlanResult{
		Preflight:              preflight,
		RunObservation:         runPlanObservation(inputs.RunLogPath, preflight.RunKey),
		Plans:                  runPlanSummaries(loaded.World),
		PeriodState:            runPlanPeriodState{Source: source, States: renderedPeriodStates(states)},
		WorldFingerprint:       worldFingerprint,
		SourceIndexFingerprint: sourceFingerprint,
	}
	// Counting the declared outputs is opt-in (-output-dsn). The preflight's
	// authority limit says it reads no business data; a count read silently
	// would make that sentence false, so it happens only when the caller
	// asked for it and is reported as its own field.
	if strings.TrimSpace(inputs.OutputDSN) != "" {
		outputs, err := runPlanOutputRows(loaded.World, plan, inputs.OutputDSN)
		if err != nil {
			return resultInvalidArgument(out, "run-plan", err.Error())
		}
		body.OutputRows = outputs
		// Render the same results as a report body, so the declared outputs
		// have one reachable form that is not JSON fields. It is derived from
		// the results above, not read again: two reads could disagree.
		body.OutputReport = execution.RenderOutputs(plan, outputs)
	}

	// -execute runs the plan for real, through the command boundary. The
	// preflight above is the same code the runner consults, so a run only
	// happens when the answer said it may: runnable=true, no stop, no
	// unresolved effect left standing.
	//
	// The reference configuration is the one `tei view -command -execute`
	// uses: the reference executor and authorizer, an in-memory unit of work
	// and recorder. It applies the declared effect to an in-memory reference —
	// not a database — and the answer says so.
	if inputs.Execute {
		if strings.TrimSpace(inputs.RunLogPath) == "" {
			return resultInvalidArgument(out, "run-plan", "-execute requires -run-log; an executed run records its attempts, and a run nobody recorded cannot be told from one that never happened")
		}
		if strings.TrimSpace(inputs.Application) == "" {
			return resultInvalidArgument(out, "run-plan", "-execute requires -application; a plan names capabilities, and the command boundary needs the application that serves them")
		}
		receipt, err := runPlanReceipt(inputs.LifecyclePath, preflight.Attempt, plan, keyValues)
		if err != nil {
			return resultInvalidArgument(out, "run-plan", err.Error())
		}
		// A real database is opt-in and confirmed twice: the DSN names it and
		// -store-confirm repeats the name. Either missing or disagreeing means
		// the run stays on the in-memory reference, because a mistyped DSN must
		// not turn "reference run" into "wrote somewhere unintended".
		storeExecutor, err := runPlanStoreExecutor(loaded.World, inputs.StoreDSN, inputs.StoreConfirm)
		if err != nil {
			return resultInvalidArgument(out, "run-plan", err.Error())
		}
		// Authorization is an explicit choice: -grant-env names the environment
		// whose declared grants this run runs under. Without it the run keeps
		// the reference authorizer, which allows everything and says so — the
		// shape a reference execution has always used.
		authorizer, authErr := runPlanAuthorizer(loaded.World, inputs.GrantEnv)
		if authErr != nil {
			return resultInvalidArgument(out, "run-plan", authErr.Error())
		}
		run, runErr := runPlanExecute(runPlanExecuteInputs{
			World:         loaded.World,
			Plan:          plan,
			KeyValues:     keyValues,
			Values:        operationValues,
			Application:   core.CanonicalID(strings.TrimSpace(inputs.Application)),
			Journal:       journal,
			Preconditions: preconditions,
			Executor:      storeExecutor,
			Authorizer:    authorizer,
			Binding: runlog.Binding{
				PlanRevision:   planRevision,
				SourceRevision: sourceFingerprint,
			},
			Resolve:     runPlanResolve(loaded.World, plan, inputs, keyValues, journal),
			Breakpoints: inputs.Breakpoints,
			Supplied:    supplied,
			Receipt:     receipt,
			InFlight:    runPlanInFlight(journal),
		})
		if runErr != nil {
			return emitResult(out, resultFailure("run-plan", "RUN_PLAN_EXECUTE_FAILED", runErr), 1)
		}
		body.Run = &run
		if storeExecutor != nil {
			body.Run.Durability = "real-postgres"
		} else {
			body.Run.Durability = "none"
		}
	}
	return emitResult(out, resultEnvelopeWithWorkspace("run-plan", "preflight", body, workspaceIdentityPointer(loaded)), 0)
}

// runPlanExecuteInputs is what one executed run needs, gathered from the CLI
// inputs and the workspace the preflight already read.
type runPlanExecuteInputs struct {
	World         ir.World
	Plan          semantic.RunPlan
	KeyValues     []string
	Values        map[string]string
	Application   core.CanonicalID
	Journal       execution.Journal
	Preconditions execution.PreconditionFunc
	// Breakpoints are the operations the run must stop before. The caller
	// who named them is attending the run, so they apply as breakpoints
	// rather than refusals, and resuming the same run key continues after
	// the stop.
	Breakpoints []string
	// Executor, when set, replaces the reference executor. A run that names a
	// real database brings the store executor here; a reference run leaves it
	// nil and the reference executor is used.
	Executor command.Executor
	// Authorizer, when set, replaces the reference authorizer. A run that
	// names a grant environment brings the grant authorizer here; a reference
	// run leaves it nil and the reference authorizer is used.
	Authorizer command.Authorizer
	Binding    runlog.Binding
	Resolve    execution.StepResolver
	// InFlight, when set, answers which runs of this plan are unfinished, so a
	// plan declaring one run at a time is checked before it starts.
	InFlight execution.RunRecords
	// Supplied states what this run's execution environment provides for the
	// capability declarations the plan's steps carry. The caller of this
	// function knows what it wired; the runner never guesses it.
	Supplied execution.SuppliedRequirements
	// Receipt, when configured, records each step's attempt in the durable
	// lifecycle and keys it by run, operation and attempt, the same key the
	// lookup uses.
	Receipt execution.LifecycleReceipt
}

// runPlanExecute runs the plan through the command boundary with the reference
// configuration, and records the run in the journal.
//
// The same journal is read before and written after: the runner refuses a
// resume whose recorded revision differs, and every step that runs leaves a
// record behind, so a later caller can tell the attempt happened.
func runPlanExecute(inputs runPlanExecuteInputs) (execution.PlanRunResult, error) {
	commands := execution.NewPlanCommands(inputs.World, inputs.Application)
	executor := inputs.Executor
	if executor == nil {
		executor = command.ReferenceExecutor{World: inputs.World}
	}
	authorizer := inputs.Authorizer
	if authorizer == nil {
		authorizer = command.ReferenceAuthorizer{}
	}
	invoker := command.Invoker{
		World:      inputs.World,
		Executor:   executor,
		Authorizer: authorizer,
		UnitOfWork: &command.MemoryUnitOfWork{},
	}
	decision, steps, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
		Plan:          inputs.Plan,
		KeyValues:     inputs.KeyValues,
		Values:        inputs.Values,
		Commands:      commands,
		Invoker:       invoker,
		Journal:       inputs.Journal,
		Preconditions: inputs.Preconditions,
		Breakpoints:   breakpointList(inputs.Breakpoints),
		Binding:       inputs.Binding,
		Resolve:       inputs.Resolve,
		World:         inputs.World,
		Supplied:      inputs.Supplied,
		Receipt:       inputs.Receipt,
		InFlight:      inputs.InFlight,
	})
	if err != nil {
		return execution.PlanRunResult{}, err
	}
	return execution.PlanRunResult{Decision: decision, Steps: steps}, nil
}

// breakpointList parses the -breakpoint flags into the runner's Breakpoints.
// Each flag names one operation; the list is the set of stops in declaration
// order. An empty list is no breakpoints, which is the behaviour every run
// already had.
func breakpointList(named []string) execution.Breakpoints {
	if len(named) == 0 {
		return nil
	}
	out := make(execution.Breakpoints, 0, len(named))
	for _, name := range named {
		if trimmed := strings.TrimSpace(name); trimmed != "" {
			out = append(out, core.CanonicalID(trimmed))
		}
	}
	return out
}

// runPlanStoreExecutor builds the store executor for a real database, or nil
// for the in-memory reference run. The confirmation is the database's own name:
// the DSN is parsed, its database is compared with the confirmation, and a
// mismatch is refused before any connection is made — a mistyped DSN must not
// decide where a write lands.
func runPlanStoreExecutor(world ir.World, dsn, confirm string) (command.Executor, error) {
	dsn = strings.TrimSpace(dsn)
	confirm = strings.TrimSpace(confirm)
	if dsn == "" && confirm == "" {
		return nil, nil
	}
	if dsn == "" || confirm == "" {
		return nil, fmt.Errorf("-store-dsn and -store-confirm must be given together: a real database write needs both the address and the name it is confirmed by")
	}
	parsed, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("-store-dsn: %w", err)
	}
	parsed.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	var actual string
	if err := parsed.QueryRowContext(ctx, "select current_database()").Scan(&actual); err != nil {
		_ = parsed.Close()
		return nil, fmt.Errorf("-store-dsn: %w", err)
	}
	if actual != confirm {
		_ = parsed.Close()
		return nil, fmt.Errorf("-store-confirm %q does not name the database the DSN points at (%q); refusing to write", confirm, actual)
	}
	mappings, err := command.PostgresMappingsFromWorld(world)
	if err != nil {
		_ = parsed.Close()
		return nil, fmt.Errorf("-store-dsn: %w", err)
	}
	store, err := saveunit.NewPostgresStore(parsed, worldSemanticsAdapter{world: world}, mappings)
	if err != nil {
		_ = parsed.Close()
		return nil, fmt.Errorf("-store-dsn: %w", err)
	}
	// The connection stays open: the executor holds it for every step of the
	// run. It is closed when the process exits, which is the CLI's lifetime;
	// a long-lived host builds its own executor through the same packages.
	return command.PostgresDataExecutor{World: world, Store: store}, nil
}

// runPlanAuthorizer builds the run's authorizer from a named environment's
// declared grants. The requirement side comes from the World's plugins: a
// capability whose declared permissions the environment does not cover is
// refused before it runs, not discovered by a failed write. A capability that
// declares no permissions is refused too — silence is not a grant.
//
// An empty environment name keeps the reference authorizer, which allows every
// call and says so. That is the reference run's shape; naming an environment
// is what turns the run into one that answers to a declaration.
func runPlanAuthorizer(world ir.World, environment string) (command.Authorizer, error) {
	if strings.TrimSpace(environment) == "" {
		return nil, nil
	}
	envID := core.CanonicalID(strings.TrimSpace(environment))
	found := false
	for _, env := range world.Environments {
		if env.ID == envID {
			found = true
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("-grant-env %s names no declared environment", environment)
	}
	return command.GrantAuthorizer{
		Declared: declaredPermissions(world),
		Grants:   execution.GrantsFromEnvironment(world, envID),
	}, nil
}

// declaredPermissions keys every plugin-provided capability's declared
// permissions by capability identity, for the grant authorizer's requirement
// side.
func declaredPermissions(world ir.World) map[core.CanonicalID][]permission.Spec {
	declared := map[core.CanonicalID][]permission.Spec{}
	for _, definition := range world.Plugins {
		for _, capability := range definition.Provides {
			declared[capability.ID] = append([]permission.Spec(nil), capability.Permissions...)
		}
	}
	return declared
}

// worldSemanticsAdapter exposes the loaded World's semantics to the store, the
// same adapter the command package's own tests use.
type worldSemanticsAdapter struct {
	world ir.World
}

func (w worldSemanticsAdapter) Semantics() []semantic.Namespace { return w.world.Semantics }

// runPlanObservation reads what the journal recorded for one run key.
//
// It is a reading, not a proof: the recorded values are what the earlier
// attempt wrote, and an uncovered place the plan would leave behind is not
// shown here. A journal that cannot be read is reported as nil, because the
// preflight above already answers what it can; hiding the preflight behind a
// broken observation would be worse than answering without it.
func runPlanObservation(runLogPath, runKey string) *executionobservation.Run {
	if strings.TrimSpace(runLogPath) == "" {
		return nil
	}
	observation, err := executionobservation.Observe(runLogPath)
	if err != nil {
		return nil
	}
	if !observation.Complete {
		return nil
	}
	run, found := observation.Lookup(runKey)
	if !found {
		return nil
	}
	return &run
}

// runPlanOutputRows counts the rows of every declared output in the database
// the caller named. A failure to count is reported in the result rather than
// stopping the command: one unreadable output must not hide the others, and the
// count is a projection, not the run's outcome.
func runPlanOutputRows(world ir.World, plan semantic.RunPlan, dsn string) ([]execution.OutputResult, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, fmt.Errorf("-output-dsn: PostgreSQL connection initialization failed")
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		return nil, fmt.Errorf("-output-dsn: PostgreSQL connection failed")
	}
	reader := execution.MappedRowReader{
		Mappings: world.Persistence,
		Count:    execution.SQLTableRowCounter(db),
	}
	return execution.ProjectOutputs(ctx, plan, reader), nil
}

// runPlanKeyValues answers the plan's key values from one of two inputs: the
// values themselves (-input), or the business date they identify
// (-business-date). Exactly one is required, because allowing both would leave
// a caller unable to tell which one the run key came from.
func runPlanKeyValues(world ir.World, plan semantic.RunPlan, inputs runPlanInputs) ([]string, error) {
	hasInputs := len(inputs.Inputs) > 0
	hasDate := strings.TrimSpace(inputs.BusinessDate) != ""
	switch {
	case hasInputs && hasDate:
		return nil, fmt.Errorf("-input and -business-date both identify the run; give one")
	case !hasInputs && !hasDate:
		return nil, fmt.Errorf("run-plan requires -input or -business-date to identify the run")
	case hasDate:
		return runPlanKeyValuesFromDate(world, plan, inputs)
	default:
		return execution.KeyValuesFromInputs(plan, parseRunPlanInputs(inputs.Inputs))
	}
}

// runPlanKeyValuesFromDate turns a business date into the plan's key values by
// the calendar and period the Workspace declares.
func runPlanKeyValuesFromDate(world ir.World, plan semantic.RunPlan, inputs runPlanInputs) ([]string, error) {
	zone := strings.TrimSpace(inputs.TimeZone)
	if zone == "" {
		return nil, fmt.Errorf("-business-date requires -time-zone, because the zone decides which date an instant is")
	}
	locale, err := time.LoadLocation(zone)
	if err != nil {
		return nil, fmt.Errorf("-time-zone %q: %w", zone, err)
	}
	date, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(inputs.BusinessDate), locale)
	if err != nil {
		return nil, fmt.Errorf("-business-date %q is not a YYYY-MM-DD date", inputs.BusinessDate)
	}
	holidays, err := readHolidays(inputs.Holidays, locale)
	if err != nil {
		return nil, err
	}
	values, err := execution.ScheduleKey(world, plan, date, holidays, locale)
	if err != nil {
		return nil, err
	}
	return execution.KeyValuesFromInputs(plan, values)
}

// readHolidays reads the holiday set a calendar excludes. The set is business
// data, so a caller supplies it; without -holidays the calendar has no
// exclusions, which is stated rather than assumed to be an empty table.
func readHolidays(path string, locale *time.Location) ([]time.Time, error) {
	if strings.TrimSpace(path) == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("-holidays %s: %w", path, err)
	}
	var dates []string
	if err := json.Unmarshal(raw, &dates); err != nil {
		return nil, fmt.Errorf("-holidays %s: expected a JSON array of YYYY-MM-DD dates: %w", path, err)
	}
	out := make([]time.Time, 0, len(dates))
	for _, date := range dates {
		parsed, err := time.ParseInLocation("2006-01-02", date, locale)
		if err != nil {
			return nil, fmt.Errorf("-holidays %s: %q is not a YYYY-MM-DD date", path, date)
		}
		out = append(out, parsed)
	}
	return out, nil
}

// runPlanRevision fingerprints one plan declaration. Resuming depends on the
// plan's own sequence, so the fingerprint covers the plan and nothing else: an
// unrelated edit elsewhere in the Workspace must not refuse a resume, and a
// changed operation list must.
func runPlanRevision(plan semantic.RunPlan) (string, error) {
	raw, err := json.Marshal(plan)
	if err != nil {
		return "", fmt.Errorf("fingerprint run plan %s: %w", plan.ID, err)
	}
	return sourceindex.Fingerprint(raw), nil
}

// renderedPeriodStates stringifies the states for the payload. An empty map is
// omitted, so "no state was given" reads as an absence rather than as an empty
// object a caller might take for "every period is open".
func renderedPeriodStates(states map[string]operations.PeriodState) map[string]string {
	if len(states) == 0 {
		return nil
	}
	out := make(map[string]string, len(states))
	for period, state := range states {
		out[period] = string(state)
	}
	return out
}

// declaredEffectRules lists every effect rule the World declares, ordered by
// ID so composition does not depend on namespace order.
func declaredEffectRules(world ir.World) []semantic.EffectRule {
	var rules []semantic.EffectRule
	for _, namespace := range world.Semantics {
		rules = append(rules, namespace.EffectRules...)
	}
	sort.Slice(rules, func(i, j int) bool { return rules[i].ID < rules[j].ID })
	return rules
}

// declaredPlanSentence names every plan the World declares, for an error
// message that has to tell a caller what it could have typed instead. A
// Workspace that declares none says so, rather than ending the sentence after
// a colon: an empty list and a truncated message look the same otherwise.
func declaredPlanSentence(world ir.World) string {
	ids := declaredPlanIDs(world)
	if len(ids) == 0 {
		return "the Workspace declares no run plan"
	}
	return "the Workspace declares: " + strings.Join(ids, ", ")
}

// declaredPlanIDs lists the declared plan IDs in sorted order.
func declaredPlanIDs(world ir.World) []string {
	plans := execution.DeclaredRunPlans(world)
	ids := make([]string, 0, len(plans))
	for _, plan := range plans {
		ids = append(ids, string(plan.ID))
	}
	return ids
}

// runPlanSummaries lists every declared plan.
func runPlanSummaries(world ir.World) []runPlanSummary {
	plans := execution.DeclaredRunPlans(world)
	out := make([]runPlanSummary, 0, len(plans))
	for _, plan := range plans {
		summary := runPlanSummary{
			ID:         string(plan.ID),
			Operations: make([]string, 0, len(plan.Operations)),
			Key:        make([]string, 0, len(plan.Key)),
			Autonomy:   plan.Autonomy,
			Resume:     plan.Resume,
		}
		for _, operation := range plan.Operations {
			summary.Operations = append(summary.Operations, string(operation))
		}
		for _, key := range plan.Key {
			summary.Key = append(summary.Key, string(key))
		}
		out = append(out, summary)
	}
	return out
}

// repeatedRunPlanInput refuses a name given twice to one repeatable flag, even
// with the same value: the caller may have meant a list, which this is not.
func repeatedRunPlanInput(flagName string, pairs []string) error {
	seen := make(map[string]bool, len(pairs))
	for _, pair := range pairs {
		name, _, _ := strings.Cut(pair, "=")
		if name != "" && seen[name] {
			return fmt.Errorf("%s gives %q more than once; each name takes one value", flagName, name)
		}
		seen[name] = true
	}
	return nil
}

// parseRunPlanInputs reads the repeatable `name=value` pairs of -input and
// -operation-input. Repeated names are refused earlier, by
// repeatedRunPlanInput.
func parseRunPlanInputs(pairs []string) map[string]string {
	values := make(map[string]string, len(pairs))
	for _, pair := range pairs {
		index := strings.IndexByte(pair, '=')
		if index <= 0 {
			// Keep the malformed pair; KeyValuesFromInputs reports every name
			// it cannot place, so the caller sees which pair is wrong.
			values[pair] = ""
			continue
		}
		values[pair[:index]] = pair[index+1:]
	}
	return values
}

// runPlanPeriodStates merges the `period=state` flag with an optional state
// file, the same way `tei periods` does, so the two commands read one state.
func runPlanPeriodStates(flagValue, stateFile string) (map[string]operations.PeriodState, string, error) {
	states, err := parsePeriodStates(flagValue)
	if err != nil {
		return nil, "", err
	}
	source := "none"
	if len(states) > 0 {
		source = "flag"
	}
	if strings.TrimSpace(stateFile) == "" {
		return states, source, nil
	}
	fileStates, err := periodstate.File{Path: stateFile}.PeriodStates(context.Background(), "")
	if err != nil {
		return nil, "", fmt.Errorf("-period-state-file: %w", err)
	}
	for period, state := range fileStates {
		states[period] = state
	}
	return states, "flag+file", nil
}
