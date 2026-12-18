package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"tei/internal/core"
	"tei/internal/dependency"
	"tei/internal/knowledgecontext"
	"tei/internal/operations"
	"tei/internal/plugin"
	"tei/internal/plugin/management"
	pluginruntime "tei/internal/plugin/runtime"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// pluginResolveReport is the plugin-resolve answer: the resolved set, beside what
// the resolver itself says about that set. plugin-inventory has always carried
// the latter, so answering without it made the same resolution look like a
// different, unexplained one depending on which command a reader used. The
// embedding keeps the resolved set's fields at the top level, so a reader that
// read the old shape (environment/plugins/capabilities) keeps working.
type pluginResolveReport struct {
	plugin.ResolvedSet
	Resolver management.ResolverOutcome `json:"resolver"`
}

// The result envelope wraps the JSON outputs of the read-only commands that
// previously printed their internal structures bare (#2354). It is additive:
// the previous output is carried in `result`, so readers that unwrapped the
// old shape keep working one level down. `source-index` sets `mode` because
// its pre-envelope output had two shapes (whole index, or one subject's
// sources) selected by the presence of -subject-kind/-subject-id.
type cliResultEnvelope struct {
	SchemaVersion string      `json:"schemaVersion"`
	OK            bool        `json:"ok"`
	Mode          string      `json:"mode,omitempty"`
	Result        any         `json:"result,omitempty"`
	Error         *cliFailure `json:"error,omitempty"`
	// Workspace identifies the Workspace the result was read from (#3455).
	// It sits at the top level, next to schemaVersion, so every read command
	// answers "which Workspace" in the same place. Older result-level
	// `workspace` fields remain for readers that already unwrap them.
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
}

type cliFailure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	// ResolveReason is the resolver's own classification (plugin.ResolveCode)
	// when the failure came from plugin resolution. It is narrower than Code and
	// lets a caller tell a dependency cycle from a missing plugin without
	// matching the message text. Omitted when the failure did not come from the
	// resolver, including INVALID_PLUGIN_LOCK.
	ResolveReason string `json:"resolveReason,omitempty"`
}

// pluginResolveFailure builds the failure for a resolver refusal. The CLI code
// keeps its meaning (PLUGIN_RESOLVE_FAILED or INVALID_PLUGIN_LOCK); the
// resolver's own code rides alongside as a narrower classification.
func pluginResolveFailure(code string, cause error) *cliFailure {
	return &cliFailure{
		Code:          code,
		Message:       cause.Error(),
		ResolveReason: plugin.ResolveCode(cause),
	}
}

const (
	resultCodeInvalidArgument     = "INVALID_ARGUMENT"
	resultCodeWorkspaceLoadFailed = "WORKSPACE_LOAD_FAILED"
	// resultCodeInputLoadFailed is for a single input file the caller named
	// (a package, an intent, a draft) that could not be opened. It is not
	// resultCodeWorkspaceLoadFailed: that code says the workspace itself
	// could not be loaded, and a caller that sees it looks at the workspace
	// rather than at the path it passed (#7053).
	resultCodeInputLoadFailed     = "INPUT_LOAD_FAILED"
	resultCodeSourceIndexFailed   = "SOURCE_INDEX_FAILED"
	resultCodeValidationFailed    = "WORKSPACE_VALIDATION_FAILED"
	resultCodePluginLockFailed    = "PLUGIN_LOCK_FAILED"
	resultCodePluginResolveFailed = "PLUGIN_RESOLVE_FAILED"
	resultCodePluginPlanFailed    = "PLUGIN_RUNTIME_PLAN_FAILED"
	resultCodeUnknownEnvironment  = "UNKNOWN_ENVIRONMENT"
	resultCodeInvalidPluginLock   = "INVALID_PLUGIN_LOCK"
	// resultCodeInvalidPlanDigest means the recorded plan does not carry the
	// digest of its own content: it is not a plan as the planner produced it,
	// so rechecking its facts would be checking something else.
	resultCodeInvalidPlanDigest = "INVALID_PLAN_DIGEST"
	resultCodeKnowledgeFailed   = "KNOWLEDGE_BUILD_FAILED"
	// resultCodeTargetBuildFailed is for a generation whose build did not
	// finish. It is not resultCodeWorkspaceLoadFailed: the workspace was
	// read, and the failure is in the build of what was lowered.
	resultCodeTargetBuildFailed = "TARGET_BUILD_FAILED"
	// resultCodeTargetClosureUnverified is for a build whose dependency closure
	// could not be recorded. The caller asked for a verified closure and the
	// build report carries none; a generated reader's module graph is
	// verified against go.sum rather than refused.
	resultCodeTargetClosureUnverified = "TARGET_CLOSURE_UNVERIFIED"
	// resultCodeTargetConformanceFailed is for a conformance run whose checks
	// did not all pass. The report names each check that did not.
	resultCodeTargetConformanceFailed = "TARGET_CONFORMANCE_FAILED"
	// resultCodeTargetExamplesFailed is for a generation that was lowered and
	// built but whose executable did not answer the Workspace's own example
	// tables. Nothing was published.
	resultCodeTargetExamplesFailed = "TARGET_EXAMPLES_FAILED"
	// resultCodeTargetPublishFailed is for a generation that was lowered but
	// could not be written, for instance because the published files were
	// changed after they were written.
	resultCodeTargetPublishFailed = "TARGET_PUBLISH_FAILED"
	// resultCodeTargetVerificationFailed is for a generation that was lowered
	// and built but whose executable did not answer the caller's cases as the
	// caller expected. Nothing was published: an unconfirmed executable is not
	// placed into the output directory.
	resultCodeTargetVerificationFailed = "TARGET_VERIFICATION_FAILED"
	// resultCodeTargetPlacementRefused is for a placement that would write a
	// member path the Host directory already holds outside a generation. The
	// caller decides what to do with its own file; nothing was written.
	resultCodeTargetPlacementRefused = "TARGET_PLACEMENT_REFUSED"
	// resultCodeTargetRuleNotLowerable is for a generation whose caller named a
	// Rule this target does not lower. It is not WORKSPACE_LOAD_FAILED: the
	// Workspace was read, and the Rule's own declaration is what the target
	// cannot realize. Naming a Rule and getting nothing for it is a refusal,
	// not a skip, so it gets its own code.
	resultCodeTargetRuleNotLowerable = "TARGET_RULE_NOT_LOWERABLE"
	// resultCodeMigrationScopeRefused is for a plan this command will not
	// apply: the database it names is not the one the caller confirmed, its
	// provider is not PostgreSQL, or it drops something without the caller
	// saying so. Nothing was run.
	resultCodeMigrationScopeRefused = "MIGRATION_SCOPE_REFUSED"
	// resultCodeMigrationPreconditionFailed is for a plan whose precondition
	// no longer holds: the schema observed at the apply boundary no longer
	// renders the planned statements. Nothing was run.
	resultCodeMigrationPreconditionFailed = "MIGRATION_PRECONDITION_FAILED"
	// resultCodeMigrationApplyFailed is for a plan whose statements started
	// to run and did not finish. Part of the plan may have been applied.
	resultCodeMigrationApplyFailed = "MIGRATION_APPLY_FAILED"
	// The decision command's own codes (order 6 of #6961). A semantic miss is
	// separate from a bad argument: a caller that asked about an operator the
	// Workspace does not state fixes the operator name, and one that asked
	// about two tables of the same operator fixes the Workspace.
	resultCodeDecisionNotFound  = "DECISION_NOT_FOUND"
	resultCodeDecisionAmbiguous = "DECISION_AMBIGUOUS"
	resultCodeDecideFailed      = "DECIDE_FAILED"
	resultCodeDecisionsFailed   = "DECISIONS_FAILED"
)

const (
	resultModeIndex         = "index"
	resultModeSubject       = "subject"
	resultModeContext       = "context"
	resultModeDisclosure    = "disclosure"
	resultModeQualification = "qualification"
	resultModePlan          = "plan"
	resultModeHandoff       = "handoff"
	resultModeReview        = "review"
	resultModeBundle        = "bundle"
	resultModeConcept       = "concept"
	// resultModeTrace selects one feature's reading path from the project-index
	// map. It is a different result shape from the whole map, so it is part of
	// the advertised contract.
	resultModeTrace = "trace"
	// resultModeInventoryDetail selects one plugin's row plus the report-level
	// context; resultModeInventoryDiagnose restricts the report to rows that
	// carry a reason code. Both are plugin-inventory shapes (#4376).
	resultModeInventoryDetail   = "detail"
	resultModeInventoryDiagnose = "diagnose"
	// resultModeAdoptionTables, resultModeAdoptionRelations and
	// resultModeAdoptionStages name the three shapes `adoption-plan -aspect`
	// selects. They are named constants, not literals at the call site, because
	// the discovery check requires every advertised mode to be a name the
	// catalogue and a test can share (#6813).
	resultModeAdoptionTables    = "tables"
	resultModeAdoptionRelations = "relations"
	resultModeAdoptionStages    = "stages"
	resultModeAdoptionProgress  = "progress"
	resultModeAdoptionActions   = "next-actions"
	resultModeAdoptionOverview  = "overview"
	// resultModeAdoptionEvidence names the report that attaches the external
	// structural candidates an analyzer produced. It is separate from the
	// coverage aspects because the evidence lives outside the database and
	// changes no coverage state.
	resultModeAdoptionEvidence = "external-evidence"
	// resultModeAdoptionModel names the report that states the candidate model
	// the projection derives for each observed table, from the same snapshot
	// the plan reads.
	resultModeAdoptionModel = "model-candidate"
)

// isResultEnvelopeCommand reports whether the command wraps its output in the
// #2354 result envelope. The command catalogue keeps advertising the same
// flags; only the output shape and the failure path change. `world` stays a
// bare ir.World write for now: the critical-path evidence audit
// (tools/reference-critical-path-evidence-audit/live-r1-smoke.mjs) digests its
// stdout bytes against the accepted derived World, so wrapping it is a
// separate contract decision recorded on #2354.
func isResultEnvelopeCommand(command string) bool {
	switch command {
	case "workspace-files", "project-index", "source-index", "requirements", "okf-bundle", "operations-manual",
		"plugin-lock", "plugin-resolve", "plugin-runtime-plan", "plugin-inventory",
		"plugin-plan", "plugin-plan-recheck", "plugin-package-sign", "plugin-trust-directory", "plugin-revocation-list", "plugin-package-verify", "plugin-package-adoption", "plugin-package-switch",
		"plugin-catalog-search", "plugin-package-conformance", "plugin-dependency-closure",
		"plugin-package-materialize", "plugin-version-compatibility", "plugin-dependency-coupling",
		"plugin-candidate-set",
		"run-plan",
		"knowledge-context", "knowledge-qualify",
		"knowledge-review-plan", "knowledge-review-handoff",
		"knowledge-review-disclose", "knowledge-data-design-candidate-review",
		"rea-evidence", "recipes", "adoption-plan", "graph",
		"settings-sheets", "messages", "target", "target-readers", "migration-apply":
		return true
	}
	return false
}

// versionResponseSchemaVersion is the schemaVersion of the `version -json`
// response envelope. The build identity carried in `result` keeps its own
// record version (`tei.cli.version/v0`): evidence bundles, the ETL reference
// tool and the text form all read that identity record, and the response shape
// is what changed when the command moved into the result envelope (#6961).
const versionResponseSchemaVersion = "tei.cli.version/v1"

// decideResponseSchemaVersion and decisionsResponseSchemaVersion are the
// schemaVersions of the responses of `decide` and `decisions` after order 6 of
// #6961 moved them into the result envelope. The reports carried in `result`
// keep their pre-envelope shape (fields such as `operator`, `outcome` and
// `reasons` do not move); only the level around them changed, so the response
// version is v1 while the report itself is not a separately versioned record.
const (
	decideResponseSchemaVersion    = "tei.cli.decide/v1"
	decisionsResponseSchemaVersion = "tei.cli.decisions/v1"
)

func resultSchemaVersion(command string) string {
	switch command {
	case graphCommandName:
		// #6961 moved graph to v1 with the selector grammar and the exit-code
		// change for a missing subject.
		return "tei.cli.graph/v1"
	case "version":
		// `version` is the first command whose response changed shape in
		// #6961: the envelope is v1, the identity record inside it stays v0.
		return versionResponseSchemaVersion
	case "decide":
		return decideResponseSchemaVersion
	case "decisions":
		return decisionsResponseSchemaVersion
	}
	return "tei.cli." + command + "/v0"
}

// envelopeExitCode maps an error.code to the process exit code for the
// result envelope. This is the beginning of #6961 C4. Codes outside this
// table still have call-site exceptions, such as STALE_SNAPSHOT in trace.
func envelopeExitCode(code string) int {
	switch code {
	case "SUBJECT_NOT_FOUND", "SUBJECT_AMBIGUOUS":
		return 1
	default:
		return 2
	}
}

func resultEnvelope(command, mode string, result any) cliResultEnvelope {
	return cliResultEnvelope{
		SchemaVersion: resultSchemaVersion(command),
		OK:            true,
		Mode:          mode,
		Result:        result,
	}
}

// resultEnvelopeWithWorkspace is resultEnvelope plus the Workspace identity
// that the read observed (#3455).
func resultEnvelopeWithWorkspace(command, mode string, result any, identity *workspace.WorkspaceIdentity) cliResultEnvelope {
	envelope := resultEnvelope(command, mode, result)
	envelope.Workspace = identity
	return envelope
}

// knowledgeFailure maps a knowledge-* build error to its envelope. A missing
// or malformed argument is the caller's input problem and answers
// INVALID_ARGUMENT; anything else stays KNOWLEDGE_BUILD_FAILED (#3733).
func knowledgeFailure(command string, cause error) cliResultEnvelope {
	code := resultCodeKnowledgeFailed
	var argument *argumentError
	if errors.As(cause, &argument) {
		code = resultCodeInvalidArgument
	}
	return resultFailure(command, code, cause)
}

func resultFailure(command, code string, cause error) cliResultEnvelope {
	return cliResultEnvelope{
		SchemaVersion: resultSchemaVersion(command),
		Error:         &cliFailure{Code: code, Message: cause.Error()},
	}
}

// emitResult writes one envelope and returns the process exit code. It follows
// the C1 convention: a single JSON diagnostic on stdout, no second stderr
// message that a caller would have to reconcile.
func emitResult(out io.Writer, report cliResultEnvelope, exitCode int) (int, error) {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	if err := enc.Encode(report); err != nil {
		return exitCode, err
	}
	return exitCode, nil
}

func resultInvalidArgument(out io.Writer, command, message string) (int, error) {
	return emitResult(out, resultFailure(command, resultCodeInvalidArgument, errors.New(message)), 2)
}

func resultLoadFailure(out io.Writer, command string, cause error) (int, error) {
	return emitResult(out, resultFailure(command, resultCodeWorkspaceLoadFailed, cause), 2)
}

// resultInputLoadFailure reports an input file the caller named that could not
// be opened. It exists so the envelope distinguishes "the workspace is broken"
// from "the path you passed is not there" (#7053).
func resultInputLoadFailure(out io.Writer, command string, cause error) (int, error) {
	return emitResult(out, resultFailure(command, resultCodeInputLoadFailed, cause), 2)
}

// resultValidationFailure keeps the pre-envelope exit semantics of
// validateOrExit: semantic errors end the command with exit code 1. The
// envelope carries the first error so callers see one machine-readable cause;
// full diagnostics remain the job of validate -json.
func resultValidationFailure(out io.Writer, command string, ds []validation.Diagnostic) (int, error) {
	var cause error
	for _, d := range ds {
		if d.Severity == validation.Error {
			cause = fmt.Errorf("%s: %s", d.Code, d.Message)
			break
		}
	}
	return emitResult(out, resultFailure(command, resultCodeValidationFailed, cause), 1)
}

// workspaceFilesJSON wraps the managed file list in the command envelope.
func workspaceFilesJSON(out io.Writer, workspacePath, worldPath string, extraArgs int) (int, error) {
	if workspacePath == "" || worldPath != "" {
		return resultInvalidArgument(out, "workspace-files", "workspace-files requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "workspace-files", "workspace-files does not accept positional arguments")
	}
	r, err := workspace.Load(workspacePath)
	if err != nil {
		return resultLoadFailure(out, "workspace-files", err)
	}
	return emitResult(out, resultEnvelope("workspace-files", "", workspaceFilesValue{
		ManagedFiles:       r.ManagedFiles,
		SourceRootFindings: r.SourceRootFindings,
		Workspace:          workspaceIdentityPointer(r),
	}), 0)
}

// standardRecipesJSON wraps the standard-recipe composition status in the
// command envelope. It answers which Data of an Application the standard
// derivation already carries as functions, what is declared beside them, and the
// first gap that would add one more. It is a read-only projection: it names no
// implementation and grants no execution authority.
func standardRecipesJSON(out io.Writer, workspacePath, applicationID string, extraArgs int) (int, error) {
	if workspacePath == "" {
		return resultInvalidArgument(out, "recipes", "recipes requires -workspace")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "recipes", "recipes does not accept positional arguments")
	}
	report, err := operations.StandardRecipesWorkspace(workspacePath, applicationID)
	if err != nil {
		return resultLoadFailure(out, "recipes", err)
	}
	return emitResult(out, resultEnvelope("recipes", "", report), 0)
}

// workspaceIdentityPointer returns the Workspace identity as a pointer so the
// JSON field is omitted only when the manifest was not read at all (#3181).
func workspaceIdentityPointer(r workspace.Result) *workspace.WorkspaceIdentity {
	identity := r.Identity()
	return &identity
}

// workspaceFilesValue is the workspace-files projection. ReadByLoader on each
// ManagedFile separates managed-but-not-interpreted files from files a domain
// loader read (#2823). SourceRootFindings names unknown or missing roots.
type workspaceFilesValue struct {
	ManagedFiles       []workspace.ManagedFile                `json:"managedFiles"`
	SourceRootFindings []workspace.WorkspaceSourceRootFinding `json:"sourceRootFindings,omitempty"`
	// Workspace identifies which Workspace the listed files came from (#3181).
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
}

// sourceIndexJSON wraps the Source Index inspection. The whole-index form and
// the single-subject form share one schema version and are distinguished by
// `mode`, because both are the same computation over the same index.
func sourceIndexJSON(out io.Writer, workspacePath, worldPath, subjectKind, subjectID string, extraArgs int) (int, error) {
	if workspacePath == "" || worldPath != "" {
		return resultInvalidArgument(out, "source-index", "source-index requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "source-index", "source-index does not accept positional arguments")
	}
	if (subjectKind == "") != (subjectID == "") {
		return resultInvalidArgument(out, "source-index", "-subject-kind and -subject-id must be supplied together")
	}
	inspection, mode, err := buildSourceIndexInspection(workspacePath, subjectKind, subjectID)
	if err != nil {
		// Match inspect/trace's canonical identity failures: absence or
		// ambiguity is a failed subject lookup (exit 1), not a successful
		// empty Source Index nor a generic index-build error.
		var subjectError *operations.InspectionError
		if errors.As(err, &subjectError) {
			exitCode := 2
			if subjectError.Code == operations.InspectionNotFound || subjectError.Code == operations.InspectionAmbiguous {
				exitCode = 1
			}
			return emitResult(out, resultFailure("source-index", subjectError.Code, err), exitCode)
		}
		var stage *sourceIndexStageError
		code := resultCodeSourceIndexFailed
		if errors.As(err, &stage) && stage.Stage == sourceIndexStageLoad {
			code = resultCodeWorkspaceLoadFailed
		}
		return emitResult(out, resultFailure("source-index", code, err), 2)
	}
	return emitResult(out, resultEnvelope("source-index", mode, inspection), 0)
}

// resultCommandJSON serves requirements, plugin-lock, plugin-resolve
// and plugin-runtime-plan. Their pre-envelope dispatch exited from five places
// with stderr text; every failure here is one envelope instead, with the same
// exit codes (2 for argument/load/resolve failures, 1 for semantic validation
// and plugin runtime plan build failures).
func resultCommandJSON(out io.Writer, command, workspacePath, worldPath, environmentID, pluginLockPath string, diagnostic, environmentSpecified bool, extraArgs int) (int, error) {
	if (workspacePath == "") == (worldPath == "") {
		return resultInvalidArgument(out, command, command+" requires exactly one of -workspace or -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, command, command+" does not accept positional arguments")
	}
	w, identity, err := loadWorldWithIdentity(worldPath, workspacePath)
	if err != nil {
		return resultLoadFailure(out, command, err)
	}
	ds := validation.Validate(w)
	if diagnostic && command == "plugin-resolve" {
		report := cliResultEnvelope{SchemaVersion: resultSchemaVersion(command), Mode: "unvalidated-candidates", Error: &cliFailure{Code: "UNVALIDATED_CANDIDATES", Message: "diagnostic only; not validated or authorized for execution"}}
		detail := struct {
			WorkspaceValidated   bool                              `json:"workspaceValidated"`
			Diagnostics          []validation.Diagnostic           `json:"diagnostics"`
			Candidates           *plugin.ResolvedSet               `json:"candidates,omitempty"`
			SelectionError       *cliFailure                       `json:"selectionError,omitempty"`
			OptionalDependencies []plugin.OptionalDependencyReport `json:"optionalDependencies,omitempty"`
		}{Diagnostics: ds}
		fail := func(code, message string) {
			detail.SelectionError = &cliFailure{Code: code, Message: message}
		}
		failResolve := func(code string, cause error) {
			detail.SelectionError = pluginResolveFailure(code, cause)
		}
		id, idErr := core.ParseCanonicalID(environmentID)
		if environmentID == "" {
			fail(resultCodeInvalidArgument, "plugin-resolve requires -environment")
		} else if idErr != nil {
			fail(resultCodeInvalidArgument, idErr.Error())
		} else if env, ok := findEnvironment(w, id); !ok {
			fail(resultCodeUnknownEnvironment, "unknown environment "+environmentID)
		} else {
			catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
			var resolved plugin.ResolvedSet
			var resolveErr error
			if pluginLockPath != "" {
				lock, decodeErr := decodePluginLockFile(pluginLockPath)
				if decodeErr != nil {
					fail(resultCodeInvalidPluginLock, decodeErr.Error())
				} else {
					resolved, resolveErr = catalog.ResolveEnvironmentWithLock(env, lock)
				}
			} else {
				// The scoped path honors the capability requirements the plugins
				// THIS environment selects declare. A requirement declared by an
				// unselected plugin is not this environment's dependency.
				resolved, resolveErr = catalog.ResolveEnvironmentScoped(env)
			}
			if resolveErr != nil {
				// Same rule as plugin-runtime-plan: an unusable lock is an input
				// failure with INVALID_PLUGIN_LOCK, not a resolve outcome (#3184).
				if plugin.IsInvalidLock(resolveErr) {
					// An unusable lock is an input failure, not a resolve
					// outcome, so it keeps INVALID_PLUGIN_LOCK and carries no
					// resolve reason (#3184).
					fail(resultCodeInvalidPluginLock, resolveErr.Error())
				} else {
					failResolve(resultCodePluginResolveFailed, resolveErr)
				}
			} else if detail.SelectionError == nil {
				detail.Candidates = &resolved
				// Each selected plugin's optional dependencies are projected so a
				// caller reading the diagnostic sees what the environment would
				// gain if they were satisfied. An unfilled optional dependency is
				// not an error; this field only makes the two states visible.
				for _, definition := range w.Plugins {
					selected := false
					for _, identity := range resolved.Plugins {
						if identity.ID == definition.ID {
							selected = true
							break
						}
					}
					if !selected {
						continue
					}
					if report := plugin.ProjectOptionalDependencies(definition, catalog); len(report.Optional) > 0 {
						detail.OptionalDependencies = append(detail.OptionalDependencies, report)
					}
				}
			}
		}
		report.Result = detail
		return emitResult(out, report, 1)
	}
	if validation.HasErrors(ds) {
		return resultValidationFailure(out, command, ds)
	}
	switch command {
	case "requirements":
		return emitResult(out, resultEnvelopeWithWorkspace(command, "", dependency.Derive(w), identity), 0)
	case "plugin-lock":
		environments := w.Environments
		mode := ""
		if environmentSpecified {
			id, err := core.ParseCanonicalID(environmentID)
			if err != nil {
				return resultInvalidArgument(out, command, "invalid -environment: "+err.Error())
			}
			env, ok := findEnvironment(w, id)
			if !ok {
				return emitResult(out, resultFailure(command, resultCodeUnknownEnvironment, fmt.Errorf("unknown environment %s", environmentID)), 2)
			}
			environments = append(environments[:0:0], env)
			mode = "environment"
		}
		catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
		if pluginLockPath != "" {
			previous, err := decodePluginLockFile(pluginLockPath)
			if err != nil {
				return emitResult(out, resultFailure(command, resultCodeInvalidPluginLock, err), 2)
			}
			// The scoped reissue rebuilds through the same resolution that
			// created the lock, so a lock that recorded a capability
			// requirement's answer survives reissue.
			// The CLI has no Generator Source or generation input to read, so
			// a lock with generation pins is refused rather than re-emitted
			// with pins nobody verified.
			lock, err := catalog.ReissueLockScoped(environments, previous, nil)
			if err != nil {
				return emitResult(out, resultFailure(command, resultCodeInvalidPluginLock, err), 2)
			}
			return emitResult(out, resultEnvelopeWithWorkspace(command, mode, lock, identity), 0)
		}
		// The scoped path records what EACH environment resolved: a capability
		// requirement declared by a plugin an environment does not select never
		// enters that environment's lock.
		lock, err := catalog.BuildLockScoped(environments)
		if err != nil {
			return emitResult(out, resultFailure(command, resultCodePluginLockFailed, err), 2)
		}
		return emitResult(out, resultEnvelopeWithWorkspace(command, mode, lock, identity), 0)
	case "plugin-resolve", "plugin-runtime-plan":
		if environmentID == "" || (command == "plugin-runtime-plan" && pluginLockPath == "") {
			return resultInvalidArgument(out, command, command+" requires -environment"+flagPart(command))
		}
		env, ok := findEnvironment(w, core.MustCanonicalID(environmentID))
		if !ok {
			return emitResult(out, resultFailure(command, resultCodeUnknownEnvironment, fmt.Errorf("unknown environment %s", environmentID)), 2)
		}
		catalog := plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}
		if command == "plugin-resolve" {
			var r plugin.ResolvedSet
			if pluginLockPath != "" {
				lock, lockErr := decodePluginLockFile(pluginLockPath)
				if lockErr != nil {
					return emitResult(out, resultFailure(command, resultCodeInvalidPluginLock, lockErr), 2)
				}
				r, err = catalog.ResolveEnvironmentWithLock(env, lock)
			} else {
				// The scoped path honors the capability requirements the plugins
				// THIS environment selects declare.
				r, err = catalog.ResolveEnvironmentScoped(env)
			}
			if err != nil {
				if plugin.IsInvalidLock(err) {
					return emitResult(out, resultFailure(command, resultCodeInvalidPluginLock, err), 2)
				}
				if plugin.IsLockMismatch(err) {
					return emitResult(out, resultFailure(command, resultCodeInvalidPluginLock, err), 2)
				}
				return emitResult(out, cliResultEnvelope{
					SchemaVersion: resultSchemaVersion(command),
					Error:         pluginResolveFailure(resultCodePluginResolveFailed, err),
				}, 2)
			}
			// A successful resolution still reports what the resolver itself
			// says about it, beside the set it chose. plugin-inventory has always
			// carried this projection; answering without it made the same
			// resolution look like a different, unexplained one depending on which
			// of the two commands a reader used. Adding it here does not re-resolve
			// or reinterpret anything: management.ResolverOutcomeOf reads the
			// ResolvedSet that was just produced.
			resolveReport := pluginResolveReport{ResolvedSet: r, Resolver: management.ResolverOutcomeOf(r)}
			return emitResult(out, resultEnvelopeWithWorkspace(command, "", resolveReport, identity), 0)
		}
		lock, lockErr := decodePluginLockFile(pluginLockPath)
		if lockErr != nil {
			return emitResult(out, resultFailure(command, resultCodeInvalidPluginLock, lockErr), 2)
		}
		plan, err := pluginruntime.BuildPlan(catalog, env, lock)
		if err != nil {
			// A lock whose bytes are unusable is an input failure (exit 2), the
			// same as the decode and resolve paths of plugin-resolve. A
			// well-formed lock that does not match this environment or catalog
			// is also the caller's input problem: the only fix is another lock.
			// Both answer INVALID_PLUGIN_LOCK with exit 2, so the same bad lock
			// is classified the same way whichever command reads it (#3765,
			// #3184).
			if plugin.IsInvalidLock(err) || plugin.IsLockMismatch(err) {
				return emitResult(out, resultFailure(command, resultCodeInvalidPluginLock, err), 2)
			}
			return emitResult(out, resultFailure(command, resultCodePluginPlanFailed, err), 1)
		}
		return emitResult(out, resultEnvelopeWithWorkspace(command, "", plan, identity), 0)
	}
	return resultInvalidArgument(out, command, "unsupported command "+command)
}

// requireKnowledgeSubject reports a missing -subject-kind or -subject-id as an
// input error. Before this the missing flag reached the build and came back as
// KNOWLEDGE_BUILD_FAILED, the same code a genuine construction failure uses, so
// a caller could not tell a forgotten flag from an unreadable Workspace
// (#3733).
func requireKnowledgeSubject(out io.Writer, command, subjectKind, subjectID string) (int, error, bool) {
	if strings.TrimSpace(subjectKind) == "" || strings.TrimSpace(subjectID) == "" {
		code, err := resultInvalidArgument(out, command, command+" requires -subject-kind and -subject-id")
		return code, err, true
	}
	return 0, nil, false
}

// validateKnowledgeDisclosureSelection checks -disclose against the closed set
// the catalogue advertises before any Workspace is read, so an unknown section
// is an argument mistake (INVALID_ARGUMENT, exit 2) rather than a build failure
// (#3242). It mirrors normalizeDisclosureSections: every comma-separated part
// is trimmed and checked, so a comma-joined value is validated part by part
// against knowledgecontext.SelectableDisclosureSections.
//
// A value that selects nothing (`" , "`, `","`, `" "`) is refused here too.
// The lower layer already refuses it, but it answers KNOWLEDGE_BUILD_FAILED,
// which names a build problem: the caller typed a flag value that selects no
// section, and that is the same failure class as an unknown section (#3242).
func validateKnowledgeDisclosureSelection(disclosure string) error {
	known := make(map[string]struct{}, len(knowledgecontext.SelectableDisclosureSections))
	for _, section := range knowledgecontext.SelectableDisclosureSections {
		known[section] = struct{}{}
	}
	selected := 0
	for _, raw := range strings.Split(disclosure, ",") {
		section := strings.TrimSpace(raw)
		if section == "" {
			continue
		}
		if _, ok := known[section]; !ok {
			return fmt.Errorf(
				"unknown knowledge disclosure section %q; supported sections: %s",
				section,
				strings.Join(knowledgecontext.SelectableDisclosureSections, ", "),
			)
		}
		selected++
	}
	if selected == 0 {
		return fmt.Errorf(
			"-disclose requires at least one selected section; supported sections: %s",
			strings.Join(knowledgecontext.SelectableDisclosureSections, ", "),
		)
	}
	return nil
}

// knowledgeContextJSON wraps knowledge-context in the command envelope. The
// pre-envelope output had two shapes: the whole Context, or (with -disclose) a
// DisclosureProjection. `mode` distinguishes them: context | disclosure.
// Exit codes stay as they were: 2 for argument/build failures, 1 for a
// fingerprint mismatch the caller asked to enforce.
func knowledgeContextJSON(out io.Writer, workspacePath, subjectKind, subjectID, disclosure, expectedDataDesignFingerprint, expectedDisclosureFingerprint string, extraArgs int) (int, error) {
	if workspacePath == "" {
		return resultInvalidArgument(out, "knowledge-context", "knowledge-context requires -workspace")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "knowledge-context", "knowledge-context does not accept positional arguments")
	}
	if code, err, missing := requireKnowledgeSubject(out, "knowledge-context", subjectKind, subjectID); missing {
		return code, err
	}
	if disclosure == "" && expectedDisclosureFingerprint != "" {
		return resultInvalidArgument(out, "knowledge-context", "-expected-disclosure-fingerprint requires -disclose")
	}
	if disclosure != "" {
		if err := validateKnowledgeDisclosureSelection(disclosure); err != nil {
			return resultInvalidArgument(out, "knowledge-context", err.Error())
		}
	}
	context, identity, err := buildKnowledgeContextWithIdentity(workspacePath, subjectKind, subjectID)
	if err != nil {
		return emitResult(out, knowledgeFailure("knowledge-context", err), 2)
	}
	if err := checkDataDesignFingerprint(context, expectedDataDesignFingerprint); err != nil {
		return emitResult(out, resultFailure("knowledge-context", resultCodeKnowledgeFailed, err), 1)
	}
	if disclosure != "" {
		projection, err := buildKnowledgeDisclosure(context, disclosure)
		if err != nil {
			return emitResult(out, resultFailure("knowledge-context", resultCodeKnowledgeFailed, err), 2)
		}
		if err := checkKnowledgeDisclosureFingerprint(projection, expectedDisclosureFingerprint); err != nil {
			return emitResult(out, resultFailure("knowledge-context", resultCodeKnowledgeFailed, err), 1)
		}
		return emitResult(out, resultEnvelopeWithWorkspace("knowledge-context", resultModeDisclosure, projection, identity), 0)
	}
	return emitResult(out, resultEnvelopeWithWorkspace("knowledge-context", resultModeContext, context, identity), 0)
}

// knowledgeQualifyJSON wraps knowledge-qualify in the command envelope. The
// pre-envelope output was one QualificationResult; the envelope has no mode.
func knowledgeQualifyJSON(out io.Writer, workspacePath, subjectKind, subjectID, requirementsPath string, extraArgs int) (int, error) {
	if workspacePath == "" {
		return resultInvalidArgument(out, "knowledge-qualify", "knowledge-qualify requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "knowledge-qualify", "knowledge-qualify does not accept positional arguments")
	}
	if code, err, missing := requireKnowledgeSubject(out, "knowledge-qualify", subjectKind, subjectID); missing {
		return code, err
	}
	qualification, err := buildKnowledgeQualificationFromFile(workspacePath, subjectKind, subjectID, requirementsPath)
	if err != nil {
		return emitResult(out, knowledgeFailure("knowledge-qualify", err), 2)
	}
	return emitResult(out, resultEnvelope("knowledge-qualify", resultModeQualification, qualification), 0)
}

// knowledgeReviewPlanJSON wraps knowledge-review-plan in the command envelope.
// The pre-envelope output was one BuilderReviewPlan; the envelope has no flag-
// selected second shape, and `mode` names the result type the way the other
// knowledge commands do.
func knowledgeReviewPlanJSON(out io.Writer, workspacePath, subjectKind, subjectID, expectedReviewPlanFingerprint string, extraArgs int) (int, error) {
	if workspacePath == "" {
		return resultInvalidArgument(out, "knowledge-review-plan", "knowledge-review-plan requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "knowledge-review-plan", "knowledge-review-plan does not accept positional arguments")
	}
	if code, err, missing := requireKnowledgeSubject(out, "knowledge-review-plan", subjectKind, subjectID); missing {
		return code, err
	}
	plan, err := buildBuilderReviewPlan(workspacePath, subjectKind, subjectID)
	if err != nil {
		return emitResult(out, knowledgeFailure("knowledge-review-plan", err), 2)
	}
	if err := checkBuilderReviewPlanFingerprint(plan, expectedReviewPlanFingerprint); err != nil {
		return emitResult(out, resultFailure("knowledge-review-plan", resultCodeKnowledgeFailed, err), 1)
	}
	return emitResult(out, resultEnvelope("knowledge-review-plan", resultModePlan, plan), 0)
}

// knowledgeReviewHandoffJSON wraps knowledge-review-handoff. The pre-envelope
// output was one BuilderReviewHandoff; `mode=handoff` lets a caller tell a
// handoff file from a qualification file when both feed the same decoder.
func knowledgeReviewHandoffJSON(out io.Writer, workspacePath, subjectKind, subjectID, requirementsPath, expectedReviewHandoffFingerprint string, extraArgs int) (int, error) {
	if workspacePath == "" {
		return resultInvalidArgument(out, "knowledge-review-handoff", "knowledge-review-handoff requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "knowledge-review-handoff", "knowledge-review-handoff does not accept positional arguments")
	}
	if code, err, missing := requireKnowledgeSubject(out, "knowledge-review-handoff", subjectKind, subjectID); missing {
		return code, err
	}
	handoff, err := buildBuilderReviewHandoffFromFile(workspacePath, subjectKind, subjectID, requirementsPath)
	if err != nil {
		return emitResult(out, knowledgeFailure("knowledge-review-handoff", err), 2)
	}
	if err := checkBuilderReviewHandoffFingerprint(handoff, expectedReviewHandoffFingerprint); err != nil {
		return emitResult(out, resultFailure("knowledge-review-handoff", resultCodeKnowledgeFailed, err), 1)
	}
	return emitResult(out, resultEnvelope("knowledge-review-handoff", resultModeHandoff, handoff), 0)
}

// knowledgeReviewDiscloseJSON wraps knowledge-review-disclose. The pre-envelope
// output was one DisclosureProjection; `mode=disclosure` matches the value
// knowledge-context -disclose uses for the same result shape.
func knowledgeReviewDiscloseJSON(out io.Writer, workspacePath, subjectKind, subjectID, reviewHandoffPath, expectedReviewHandoffFingerprint, expectedDisclosureFingerprint string, extraArgs int) (int, error) {
	if workspacePath == "" {
		return resultInvalidArgument(out, "knowledge-review-disclose", "knowledge-review-disclose requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "knowledge-review-disclose", "knowledge-review-disclose does not accept positional arguments")
	}
	if code, err, missing := requireKnowledgeSubject(out, "knowledge-review-disclose", subjectKind, subjectID); missing {
		return code, err
	}
	disclosure, handoff, err := buildBuilderReviewDisclosureFromFile(workspacePath, subjectKind, subjectID, reviewHandoffPath)
	if err != nil {
		return emitResult(out, knowledgeFailure("knowledge-review-disclose", err), 2)
	}
	if err := checkBuilderReviewHandoffFingerprint(handoff, expectedReviewHandoffFingerprint); err != nil {
		return emitResult(out, resultFailure("knowledge-review-disclose", resultCodeKnowledgeFailed, err), 1)
	}
	if err := checkKnowledgeDisclosureFingerprint(disclosure, expectedDisclosureFingerprint); err != nil {
		return emitResult(out, resultFailure("knowledge-review-disclose", resultCodeKnowledgeFailed, err), 1)
	}
	return emitResult(out, resultEnvelope("knowledge-review-disclose", resultModeDisclosure, disclosure), 0)
}

// knowledgeDataDesignCandidateReviewJSON wraps
// knowledge-data-design-candidate-review. The pre-envelope output was one
// candidate review packet.
func knowledgeDataDesignCandidateReviewJSON(out io.Writer, workspacePath, subjectKind, subjectID, candidateKind, candidateFingerprint, expectedDataDesignFingerprint, expectedEvidenceRequirementFingerprint, expectedReviewFingerprint string, extraArgs int) (int, error) {
	if workspacePath == "" {
		return resultInvalidArgument(out, "knowledge-data-design-candidate-review", "knowledge-data-design-candidate-review requires -workspace and does not accept -world")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, "knowledge-data-design-candidate-review", "knowledge-data-design-candidate-review does not accept positional arguments")
	}
	if strings.TrimSpace(candidateKind) == "" || strings.TrimSpace(candidateFingerprint) == "" {
		return resultInvalidArgument(out, "knowledge-data-design-candidate-review",
			"knowledge-data-design-candidate-review requires -data-design-candidate-kind and -data-design-candidate-fingerprint")
	}
	// The catalogue publishes which kinds exist, so a value outside that set is
	// the same kind of failure as a missing flag: the caller wrote an argument
	// this command does not have. It used to be answered with
	// KNOWLEDGE_BUILD_FAILED, which names a problem with the Workspace or the
	// build and sends the caller looking for something else (#5797).
	if !candidateKindIsPublished(candidateKind) {
		return resultInvalidArgument(out, "knowledge-data-design-candidate-review",
			fmt.Sprintf("invalid -data-design-candidate-kind: kind %q is not one of %s",
				candidateKind, strings.Join(candidateKinds, ", ")))
	}
	context, identity, err := buildKnowledgeContextWithIdentity(workspacePath, subjectKind, subjectID)
	if err != nil {
		return emitResult(out, resultFailure("knowledge-data-design-candidate-review", resultCodeKnowledgeFailed, err), 2)
	}
	if err := checkDataDesignFingerprint(context, expectedDataDesignFingerprint); err != nil {
		return emitResult(out, resultFailure("knowledge-data-design-candidate-review", resultCodeKnowledgeFailed, err), 1)
	}
	packet, err := knowledgecontext.BuildDataDesignCandidateReview(context, candidateKind, candidateFingerprint, expectedEvidenceRequirementFingerprint)
	if err != nil {
		return emitResult(out, resultFailure("knowledge-data-design-candidate-review", resultCodeKnowledgeFailed, err), 1)
	}
	if err := checkDataDesignCandidateReviewFingerprint(packet, expectedReviewFingerprint); err != nil {
		return emitResult(out, resultFailure("knowledge-data-design-candidate-review", resultCodeKnowledgeFailed, err), 1)
	}
	return emitResult(out, resultEnvelopeWithWorkspace("knowledge-data-design-candidate-review", resultModeReview, packet, identity), 0)
}

func flagPart(command string) string {
	if command == "plugin-runtime-plan" {
		return " and -plugin-lock"
	}
	return ""
}

// candidateKindIsPublished reports whether the catalogue names the kind. The
// command validates against that list rather than a second copy, so what
// `tei commands` advertises and what it accepts cannot diverge (#5797).
func candidateKindIsPublished(kind string) bool {
	for _, published := range candidateKinds {
		if published == kind {
			return true
		}
	}
	return false
}
