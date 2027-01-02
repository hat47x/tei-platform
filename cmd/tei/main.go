package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"tei/internal/application"
	apprelease "tei/internal/application/release"
	"tei/internal/consumerimpact"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/database/migration"
	"tei/internal/database/persistence"
	"tei/internal/database/physical"
	"tei/internal/database/plan"
	"tei/internal/database/providers/postgres"
	"tei/internal/database/realization"
	"tei/internal/database/reconcile"
	"tei/internal/database/release"
	"tei/internal/database/schemadiff"
	"tei/internal/deployment"
	deploymentdurable "tei/internal/deployment/durable"
	deploymentevidence "tei/internal/deployment/evidence"
	deploymentexec "tei/internal/deployment/execution"
	"tei/internal/deployment/executor"
	deploymentobservation "tei/internal/deployment/observation"
	deploymentrouting "tei/internal/deployment/routing"
	"tei/internal/environment"
	"tei/internal/index"
	"tei/internal/ir"
	"tei/internal/modelref"
	"tei/internal/operations"
	"tei/internal/plugin"
	pluginruntime "tei/internal/plugin/runtime"
	"tei/internal/query/analyzer"
	"tei/internal/releasegraph"
	"tei/internal/releaseplan"
	"tei/internal/validation"
	databaseworkbench "tei/internal/workbench/database"
	"tei/internal/workspace"
)

type providerRoute struct {
	Kind     string           `json:"kind"`
	Provider core.CanonicalID `json:"provider"`
	ActionID string           `json:"actionId,omitempty"`
}

type deploymentProviderPlan struct {
	Executors     []deploymentrouting.RoutedCommand `json:"executors,omitempty"`
	Observations  []providerRoute                   `json:"observations,omitempty"`
	Evidence      []providerRoute                   `json:"evidence,omitempty"`
	PluginRuntime *pluginruntime.EnvironmentPlan    `json:"pluginRuntime,omitempty"`
}

type recoveryRunBundle struct {
	Parent      deploymentdurable.Run `json:"parent"`
	RecoveryRun deploymentdurable.Run `json:"recoveryRun"`
}

type pathList []string

func (p *pathList) String() string { return fmt.Sprint([]string(*p)) }
func (p *pathList) Set(v string) error {
	*p = append(*p, v)
	return nil
}

func main() {
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, usageText())
	}
	// `tei -h`, `tei --help` and `tei help` ask the CLI itself to explain what
	// it is and what is safe to try first. They used to be answered
	// "unknown command", which made the entry point look broken while every
	// sub-command's own help worked (#3185, #6185, #6612).
	if isEntryHelp(os.Args) {
		fmt.Fprint(os.Stdout, entryHelpText())
		return
	}
	if len(os.Args) < 2 {
		flag.Usage()
		os.Exit(2)
	}
	command := os.Args[1]
	// Reject an unknown name before any flag requirement. A caller that typed
	// the wrong command must not be told that -workspace is missing, and the
	// answer must not depend on which flags were attached.
	if !isAcceptedCommand(command) {
		rejectUnknownCommand(command, os.Stderr)
		os.Exit(2)
	}
	if command == "scenario" {
		if err := runScenarioCommand(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if command == "relation-query" {
		code, err := runRelationQueryCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "model" {
		code, err := runModelCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "collection-save" {
		code, err := runCollectionSaveCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "view" {
		code, err := runViewCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "version" {
		code, err := runVersionCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "self-build" {
		code, err := runSelfBuildCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "dsl" {
		code, err := runDslCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "target" {
		code, err := runTargetCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "target-readers" {
		code, err := runTargetReadersCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "migration-apply" {
		code, err := runMigrationApplyCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "test-cases" {
		// Dispatched early: its inputs are its own flags (-workspace), not the
		// shared -workspace/-environment set other commands parse.
		code, err := runTestCasesCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "ael" {
		// ael checks a repository against its declaration; it reads no
		// Workspace and no World, and its -root is its own flag.
		code, err := runAELCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "three-element" {
		code, err := runThreeElementCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "business-procedure" {
		code, err := runBusinessProcedureCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "external-candidates" {
		code, err := runExternalCandidatesCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "decisions" {
		// Listing the decisions of a Workspace is read-only and needs no
		// World-wide preparation: the command reads its Workspace itself.
		code, err := runDecisionsCommandLine(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "decide" {
		// Applying one decision table to one record is read-only and needs no
		// World-wide preparation: the command reads its Workspace itself.
		code, err := runDecideCommandLine(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "init" {
		// init writes a workspace template into a new directory. It parses its
		// own FlagSet before the shared one exists, because its whole point is
		// to create the workspace the shared flags would name: a first-time
		// caller has no -workspace yet (#6612 C). A help request is answered
		// with the same listing the dedicated help branch writes.
		err := runInitCommand(os.Args[2:], os.Stdout)
		if errors.Is(err, errInitHelp) {
			fmt.Fprint(os.Stdout, helpText(nil, "init"))
			return
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	if command == "operations-timeline" {
		// This command reads records named by path and needs no Workspace, so it
		// parses its own FlagSet before the shared one exists. The records are the
		// ones TEI already writes; this command adds no store.
		code, err := runOperationsTimelineCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "deployment-status" {
		// deployment-status reads one environment declaration and, optionally, one
		// durable run against it. It parses its own FlagSet because it needs no
		// solution release and shares none of the durable-run flags.
		code, err := runDeploymentStatusCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "artifact-status" {
		// artifact-status compares a published artifact directory with the set the
		// current declaration derives. Its three flags name files and a directory
		// the shared FlagSet does not carry, so it parses its own FlagSet before
		// the shared one exists.
		code, err := runArtifactStatusCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "plugin-lock-status" {
		// plugin-lock-status compares a recorded Plugin Lock with the selection the
		// current declaration resolves to. It parses its own FlagSet so the two
		// declaration inputs and the lock file are exactly the flags it reads.
		code, err := runPluginLockStatusCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "settings-status" {
		// settings-status runs the startup settings check against a deployment
		// configuration observation the caller collected. It parses its own
		// FlagSet because the observation is a file the shared FlagSet does not
		// carry, and a CLI process's own environment is not the deployment's.
		code, err := runSettingsStatusCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "source-status" {
		// source-status compares a recorded Source Index with the current managed
		// Sources. It parses its own FlagSet because the recorded snapshot is a
		// file the shared FlagSet does not carry.
		code, err := runSourceStatusCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "lifecycle-status" {
		// lifecycle-status runs the lifecycle reconciliations whose inputs were
		// supplied and rolls their statuses up for a periodic job. It parses its
		// own FlagSet because it takes every domain's inputs in one grammar.
		code, err := runLifecycleStatusCommand(os.Args[2:], os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "commands" {
		if len(os.Args) == 3 && (os.Args[2] == "-h" || os.Args[2] == "-help") {
			io.WriteString(os.Stdout, "usage: tei commands\n\tdiscovery of the selected read-only commands; no arguments\n")
			return
		}
		if len(os.Args) != 2 {
			fmt.Fprintln(os.Stderr, "commands does not accept arguments")
			os.Exit(2)
		}
		writeJSON(commandCatalog())
		return
	}
	jsonValidationRequested := command == "validate" && wantsJSONValidation(os.Args[2:])
	// A requested usage listing must reach printHelp, which shows only the flags
	// this command reads. Under ExitOnError the flag package prints its own
	// listing and exits, and that listing enumerates the shared FlagSet: validate
	// showed 70 flags while accepting 3 (#3956).
	parseMode := flag.ExitOnError
	if command == "inspect" || command == "trace" || command == "inspect-rule-dependencies" || jsonValidationRequested || isResultEnvelopeCommand(command) {
		parseMode = flag.ContinueOnError
	}
	fs := flag.NewFlagSet(command, parseMode)
	if parseMode == flag.ContinueOnError {
		fs.SetOutput(io.Discard) // Emit one JSON error instead of a second stderr diagnostic.
	}
	worldPath := fs.String("world", "", "normalized M0 IR JSON")
	workspacePath := fs.String("workspace", "", "TEI workspace directory")
	standardComponentsPath := fs.String("components", "", "standard-bindings: JSON file holding standard components")
	standardBindingsPath := fs.String("bindings", "", "standard-bindings: JSON file holding application bindings")
	standardBindingsPretty := fs.Bool("pretty", true, "standard-bindings: indent the JSON report")
	standardBindingsForm := fs.Bool("form", false, "standard-bindings: project the typed input of each injected function instead of the binding report")
	opsManualGovernanceWorkspace := fs.String("governance-workspace", "", "operations-manual: optional regulation-governance Workspace read to resolve approval, exception, control and decision references (read-only; no authority is granted)")
	reaEvidencePath := fs.String("analysis-output", "", "rea-evidence: saved external analysis output (raw bytes as received)")
	reaViewPath := fs.String("view", "", "rea-evidence: saved view delivery to inspect")
	reaRequestPath := fs.String("request", "", "rea-evidence: derived view request to validate")
	reaProviderVersion := fs.String("provider-version", "", "rea-evidence: external tool version that produced the bytes")
	reaExpectedEvidenceID := fs.String("expected-evidence-id", "", "rea-evidence: Evidence ID the receipt must match")
	reaExpectedFingerprint := fs.String("expected-evidence-fingerprint", "", "rea-evidence: received-bytes digest the receipt must match")
	reaExpectedSourceRevision := fs.String("expected-source-revision", "", "rea-evidence: analyzed-source revision the receipt must match")
	reaRequestOut := fs.String("request-out", "", "rea-evidence: write the derived view request here")
	reaToolPath := fs.String("tool-path", "", "rea-evidence: explicit external tool path; otherwise PATH is probed")
	jsonValidation := fs.Bool("json", false, "machine-readable JSON for validate -workspace")
	projectIndexRecorded := fs.String("recorded", "", "project-index: JSON map recorded from an earlier `tei project-index`; compares it with the current projection")
	pluginDiagnostic := fs.Bool("diagnostic-candidates", false, "show unvalidated plugin candidates; never authorizes execution")
	subjectKind := fs.String("subject-kind", "", "Source Index subject kind")
	subjectID := fs.String("subject-id", "", "Source Index subject ID")
	renameTo := fs.String("new-name", "", "rename-plan: the new spelling")
	var runPlanBreakpoints pathList
	fs.Var(&runPlanBreakpoints, "breakpoint", "run-plan -execute: stop before this operation; repeatable")
	renameApply := fs.Bool("apply", false, "rename-plan: write the rename to the Source (default: answer the plan only)")
	okfRoot := fs.String("root", "", "okf-bundle: OKF bundle directory to read (read-only, no network, no execution)")
	okfConcept := fs.String("concept", "", "okf-bundle: exact concept ID for the single-concept projection")
	okfExpectedRevision := fs.String("expected-bundle-revision", "", "okf-bundle: expected bundle revision; the command fails on mismatch")
	okfMaxFileBytes := fs.Int64("max-file-bytes", 0, "okf-bundle: per-file byte limit; 0 uses the reader default")
	okfMaxBundleBytes := fs.Int64("max-bundle-bytes", 0, "okf-bundle: total byte limit; 0 uses the reader default")
	okfMaxConcepts := fs.Int64("max-concepts", 0, "okf-bundle: concept count limit; 0 uses the reader default")
	okfProject := fs.Bool("project", false, "okf-bundle: also emit read-only TEI structure candidates and a loss manifest; proposals only, never an acceptance")
	traceScope := fs.String("scope", "", "scope for typed modelref trace projection")
	// The CLI flag default, `tei commands` and the MCP adapter read these two
	// values from modelref instead of each keeping a copy (#3605).
	traceDirection := newSetStringFlag(fs, "direction", modelref.TraceDefaultDirection, "trace incoming, outgoing, or both")
	traceMode := newSetStringFlag(fs, "mode", modelref.TraceDefaultMode, "trace summary or full")
	traceOffset := fs.Int("offset", 0, "explicit full trace result offset")
	traceLimit := fs.Int("limit", 0, "explicit full trace page size; 0 returns all rows")
	// One shared FlagSet serves every command, so `-expected-fingerprint` is
	// registered once and read by two: trace continues a page with it, inspect
	// uses it as a precondition on the Workspace it is about to read.
	expectedFingerprint := newSetStringFlag(fs, "expected-fingerprint", "", "expected snapshot fingerprint; trace continues a page, inspect fails when the World or Source Index changed")
	expectedDataDesignFingerprint := fs.String("expected-data-design-fingerprint", "", "expected Data Design Context fingerprint; knowledge-context fails on mismatch")
	dataDesignCandidateKind := fs.String("data-design-candidate-kind", "", "Data Design candidate kind: business-identity|functional-dependency")
	dataDesignCandidateFingerprint := fs.String("data-design-candidate-fingerprint", "", "current Data Design candidate fingerprint")
	expectedDataDesignCandidateEvidenceRequirementFingerprint := fs.String("expected-data-design-candidate-evidence-requirement-fingerprint", "", "expected current Data Design candidate Evidence requirement fingerprint")
	expectedDataDesignCandidateReviewFingerprint := fs.String("expected-data-design-candidate-review-fingerprint", "", "expected current Data Design candidate review packet fingerprint")
	expectedReviewPlanFingerprint := fs.String("expected-review-plan-fingerprint", "", "expected Builder Review Plan fingerprint; knowledge-review-plan fails on mismatch")
	expectedReviewHandoffFingerprint := fs.String("expected-review-handoff-fingerprint", "", "expected Builder Review Handoff fingerprint; review handoff commands fail on mismatch")
	reviewHandoffPath := fs.String("review-handoff", "", "Builder Review Handoff JSON, either the bare handoff or the successful knowledge-review-handoff CLI envelope")
	knowledgeDisclosure := fs.String("disclose", "", "comma-separated Knowledge sections to disclose: source,definition,dependencies,data-design")
	expectedDisclosureFingerprint := fs.String("expected-disclosure-fingerprint", "", "expected selective Knowledge Disclosure fingerprint; valid for disclosure-producing commands")
	qualificationRequirementsPath := fs.String("qualification-requirements", "", "path to a file holding the knowledge qualification requirements JSON")
	var analysisPaths pathList
	var schemaPaths pathList
	var planPaths pathList
	var evidencePaths pathList
	var measurementPaths pathList
	dbCallInputPath := fs.String("input-json", "", "db-call: JSON object of Contract Query inputs")
	dbMeasureExpectedRows := fs.String("expected-rows", "", "db-measure: JSON array of independent Expected rows")
	dbMeasureDatasetDigest := fs.String("dataset-digest", "", "db-measure: digest naming the dataset")
	dbMeasureWorkloadDigest := fs.String("workload-digest", "", "db-measure: digest naming the workload")
	dbMeasureSamples := fs.Int("samples", 30, "db-measure: timed samples per form")
	dbMeasureRecordsDir := fs.String("records-dir", "", "db-measure: write one measurement record JSON per form here")
	dbCallablesSchema := fs.String("catalog-schema", "", "db-callables: restrict the catalog listing to one schema")
	dbCallablesCheckDeclarations := fs.Bool("check-declarations", false, "db-callables: compare the Workspace's declared callable realizations with the catalog facts")
	fs.Var(&analysisPaths, "analysis", "SQL analyzer result JSON; repeatable")
	fs.Var(&schemaPaths, "schema", "physical schema snapshot JSON; repeatable")
	fs.Var(&planPaths, "plan", "normalized execution plan JSON; repeatable")
	fs.Var(&evidencePaths, "evidence", "deployment evidence JSON; repeatable")
	fs.Var(&measurementPaths, "measurement", "db-realization-plan: a declared measurement record JSON to attach by identity; repeatable")
	queryID := fs.String("query", "", "query canonical ID (plan normalization)")
	databaseID := fs.String("database", "", "database canonical ID (plan normalization)")
	explainPath := fs.String("explain", "", "raw PostgreSQL EXPLAIN FORMAT JSON")
	desiredPath := fs.String("desired", "", "desired physical schema JSON")
	actualPath := fs.String("actual", "", "actual physical schema snapshot JSON")
	var adoptionObservedPaths pathList
	fs.Var(&adoptionObservedPaths, "observed", "adoption-plan: observed physical schema snapshot JSON; repeatable for -aspect overview. db-introspect: one saved physical schema snapshot JSON to project instead of reading a database")
	adoptionAspectFlag := fs.String("aspect", "", "adoption-plan: tables for Data coverage, relations for foreign-key coverage, stages for the release-plan phase, progress for a before/after comparison")
	adoptionPreviousPath := fs.String("previous", "", "adoption-plan -aspect progress: the earlier observed schema snapshot JSON")
	adoptionCandidateSetPath := fs.String("candidate-set", "", "adoption-plan -aspect external-evidence: the typed REA CandidateSet/v0 JSON to attach to the observed tables")
	schemaObservationPath := fs.String("observation", "", "change-classification/database-reconcile: PostgreSQL schema observation JSON whose existing-row counts answer the data question")
	// graph is the read-only surface of the four view layers. The figure is
	// required for a projection because a view without a figure is not a view;
	// the layout and its canvas are optional so a caller that only wants "what
	// would this figure show" does not have to invent coordinates.
	graphFigure := fs.String("figure", "", "graph: one of network, hierarchy, matrix, table, sequence, flow, state, map, time-series")
	graphLayout := fs.String("layout", "", "graph: optional grid, layered, radial, sequence, geo or timeline layout")
	graphWidth := fs.Float64("width", 0, "graph: canvas width; required with -layout")
	graphHeight := fs.Float64("height", 0, "graph: canvas height; required with -layout")
	graphPadding := fs.Float64("padding", 0, "graph: canvas padding; must leave an interior")
	graphDeclarations := fs.String("declarations", "", "graph -layout geo/timeline: JSON file with CRS, axis order, clock, positions and instants")
	// Walks share trace's starting subject flags. Paths name a second subject.
	graphOperation := fs.String("graph-op", "", "graph: degrees, neighborhood, reachable, paths or induced")
	graphToSubjectKind := fs.String("to-subject-kind", "", "graph -graph-op paths: destination subject kind")
	graphToSubjectID := fs.String("to-subject-id", "", "graph -graph-op paths: destination subject ID")
	graphDepth := newSetStringFlag(fs, "depth", "1", "graph -graph-op neighborhood: hop limit from the selected subject")
	graphMaxDepth := fs.Int("max-depth", 0, "graph -graph-op paths: longest path to consider")
	graphMaxPaths := fs.Int("max-paths", 0, "graph -graph-op paths: number of paths to return")
	var graphNodes graphNodeList
	fs.Var(&graphNodes, "nodes", "graph -graph-op induced: <kind>:<id> selectors, comma separated; repeatable")
	// graph -scope reuses the shared -scope flag the same way: the typed graph
	// is read in the scope the caller names, and an omitted one takes the
	// documented default the answer echoes.
	// graph -diagram reads a document draft's three-element diagram instead of
	// a Workspace: the walk operations then answer over the model the draft
	// declares, in the scope the caller names.
	graphDiagramPath := fs.String("diagram", "", "graph: document draft JSON carrying a three-element diagram; answers -graph-op over it instead of -workspace")
	// graph -edit is the read-only edit-session surface. A semantic edit is only
	// ever a proposal; a presentation edit is applied to the placement the caller
	// supplies. The CLI cannot keep a session between invocations, so the caller
	// carries the placement.
	graphPlacementPath := fs.String("placement", "", "graph -edit: placement document as `tei graph -layout` emits")
	graphLayoutOps := fs.String("layout-ops", "", "graph -edit: file holding a JSON array of layout operations to apply")
	graphSemanticIntent := fs.String("intent", "", "graph -edit: file holding a JSON semantic intent to propose")
	graphEditMode := fs.Bool("edit", false, "graph: answer an edit (needs -placement plus -layout-ops or -intent)")
	providerName := fs.String("provider", "", "database provider")
	desiredSchemaFormat := fs.String("format", "json", "desired-schema: json for the schema snapshot, sql for the statements that create it; project-index: json or text; adoption-plan: json, or text for -aspect tables, relations and next-actions")
	projectIndexTrace := fs.String("trace", "", "project-index: feature ID whose reading path is projected instead of the whole feature map")
	migrationVersion := fs.String("version", "", "migration ID for migration commands, release version for release commands")
	applicationID := fs.String("application", "", "application canonical ID")
	// The per-operation contract needs one derived operation, not a whole surface:
	// an empty operation ID would print a contract that reads like "nothing is
	// declared", so it is a required argument of that command (#1127).
	operationFlag := fs.String("operation", "", "operation-contract/operation-form/operation-dialogue/operation-api: derived operation ID")
	// external-contract reads a file, never a URL: fetching an external API
	// document is a separate decision from reading one. external-call reuses
	// the same document flag to select the operation it sends.
	externalDocumentPath := fs.String("document", "", "external-contract/-utilization/-call: path to the external API document (read, never fetched)")
	externalBindingPath := fs.String("binding", "", "external-call: Binding JSON naming the base URL, credential env, timeout, idempotency header and lookup")
	// -request is shared with rea-evidence: both name one JSON file to read.
	// The dispatch reads *reaRequestPath directly so the shared-flag derivation
	// sees the binding rather than an alias that is not a flag.
	externalIdempotencyKey := fs.String("idempotency-key", "", "external-call: the key sent in the binding's idempotency header; required for -lookup and -rerun")
	externalJournalPath := fs.String("journal", "", "external-call: append one attempt record here and read prior attempts from it")
	externalLookup := fs.Bool("lookup", false, "external-call: inquire about the attempt with -idempotency-key instead of sending the operation")
	externalRerun := fs.Bool("rerun", false, "external-call: send the same operation with the same key, after checking the journal's prior attempt")
	externalDryRun := fs.Bool("dry-run", false, "external-call: build and report the request without contacting the host")
	var externalPathParams stringList
	var externalQueryParams stringList
	fs.Var(&externalPathParams, "path-param", "external-call: a path parameter as name=value; repeatable")
	fs.Var(&externalQueryParams, "query-param", "external-call: a declared query parameter as name=value; repeatable")
	// The form's output format is its own flag: the CLI already uses -format for
	// desired-schema's SQL rendering, and one flag for two commands would make
	// `desired-schema -format html` silently accepted.
	operationFormFormat := desiredSchemaFormat
	// -command-base names the address a deployment serves generated forms at.
	// Without it the document keeps the operation anchors, so a screen opened
	// without a server is still a complete document.
	applicationScreenCommandBase := fs.String("command-base", "", "application-screen -format html: base URL that serves the generated forms; form actions become <base>/<operationID>")
	// The dialogue channel has its own format flag for the same reason: -format
	// already means desired-schema's SQL rendering.
	operationDialogueFormat := fs.String("dialogue-format", "", "operation-dialogue: json (default) or text")
	// -dialogue-channel asks for the ordered turn plan of one channel instead
	// of the channel read model. A channel the read model marks unsupported
	// gets no plan, because the plan would collect inputs for something that
	// cannot be sent.
	operationDialogueChannel := fs.String("dialogue-channel", "", "operation-dialogue/-session: the channel (gui-form|cli|http-api|natural-language|voice)")
	// A session takes repeated answers, in the order the conversation collected
	// them. A repeatable flag is required: one -dialogue-answer would silently
	// drop the earlier values.
	var dialogueAnswers inputFlag
	fs.Var(&dialogueAnswers, "dialogue-answer", "operation-dialogue-session: a slot answer as name=value; repeatable")
	artifactOutDir := fs.String("out", "", "artifacts: directory to write the derived files")
	// plan-migration writes one JSON document, which migration-apply reads.
	// Without a path the plan exists only on stdout, so the shell that
	// redirects it decides the encoding: on Windows, PowerShell's ">" writes
	// UTF-16LE and migration-apply cannot read the plan back. The flag lets
	// the producer control the bytes it hands to the consumer.
	// plan-migration can also emit the declaration form: the `.tei` text a
	// person places in the Workspace, so the plan becomes a Source declaration
	// rather than a JSON file beside the tree.
	planMigrationSourceFlag := fs.Bool("plan-source", false, "plan-migration: emit the .tei migration declaration instead of JSON")
	// plan-migration can also write the version into the Workspace tree, at
	// the migrations directory of the database the version belongs to. The
	// version is the migration's Source (ADR-0049, decision 1): once written,
	// a person reads it, edits it and commits it. A version that already
	// exists is never overwritten — the file a person may have edited is the
	// migration's authority, not the plan.
	planMigrationWriteVersion := fs.Bool("write-version", false, "plan-migration: write the version into the Workspace tree; an existing version is never overwritten")
	planMigrationOutPath := fs.String("plan-out", "", "plan-migration: write the Definition here instead of stdout")
	// The storage correspondence is answered for one standard type or, with a
	// Workspace, for every attribute it declares; the two are not combined.
	stdTypeFlag := fs.String("std-type", "", "type-storage: one standard type (std.date, std.money, ...) to show instead of the whole correspondence")
	artifactCheck := fs.Bool("check", false, "artifacts: fail when the set is inconsistent")
	verificationOutputPath := fs.String("verification-output", "", "artifacts: write the verification envelope (workspace and source-index fingerprints) to this path")
	periodStates := fs.String("period-states", "", "periods: period=state pairs, comma separated")
	periodStatePath := fs.String("period-state-file", "", "periods: JSON object of period to state")
	// run-plan reads its own grammar values from these; -input is repeatable.
	var runPlanInputPairs pathList
	fs.Var(&runPlanInputPairs, "input", "run-plan: name=value for one declared key; repeatable")
	var runPlanOperationPairs pathList
	fs.Var(&runPlanOperationPairs, "operation-input", "run-plan: with -execute, name=value for one operation input (the capability's input names); an update or a delete in a real database also states what was read as expected:<attribute>=<value>, expected_null:<attribute>= or expected_version=<version>; repeatable")
	runPlanID := fs.String("run-plan", "", "run-plan: the declared plan ID, or its short name")
	runPlanBusinessDate := fs.String("business-date", "", "run-plan: derive the key values from this business date (YYYY-MM-DD) instead of -input")
	runPlanTimeZone := fs.String("time-zone", "", "run-plan: IANA zone the business date is read in; required with -business-date")
	runPlanHolidays := fs.String("holidays", "", "run-plan: JSON array of YYYY-MM-DD dates the calendar excludes (business data, supplied by the caller)")
	runPlanOutputDSN := fs.String("output-dsn", "", "run-plan: PostgreSQL DSN; when set, also count each declared output's rows (reads business data, so it is opt-in)")
	runPlanLookupBinding := fs.String("lookup-binding", "", "run-plan: external call Binding JSON for a delegated operation's result inquiry; with it, an unresolved delegated step is looked up through the external call boundary")
	runPlanLookupDocument := fs.String("lookup-document", "", "run-plan: published contract JSON the -lookup-binding lookup request belongs to")
	runPlanLookupOperation := fs.String("lookup-operation", "", "run-plan: imported operation the lookup addresses; needed when -lookup-document declares several")
	runPlanLookupKeyTemplate := fs.String("lookup-key-template", "", "run-plan: identity template of the earlier attempt's send; {operation} and {runKey} are known (default {operation})")
	runPlanLookupObserved := fs.String("lookup-observed-means", "blocked", "run-plan: what an observed inquiry answer means for the earlier attempt's effect: blocked (undecided, the default), applied, or not-applied")
	runPlanLifecyclePath := fs.String("lifecycle", "", "run-plan: command lifecycle state JSON; when set, the preflight reports what a lookup of an unresolved operation would conclude (read only)")
	runPlanExecute := fs.Bool("execute", false, "run-plan: with -run-log and -application, run the plan through the command boundary after the preflight says it is runnable")
	runPlanStoreDSN := fs.String("store-dsn", "", "run-plan: with -execute, PostgreSQL DSN the declared effects are applied to (reads and writes business data, so it is opt-in)")
	runPlanStoreConfirm := fs.String("store-confirm", "", "run-plan: with -store-dsn, the name of the database the DSN points at; both must be given and must agree")
	runPlanGrantEnv := fs.String("grant-env", "", "run-plan: with -execute, the environment whose declared permission grants authorize the run; without it the run keeps the reference authorizer")
	periodAdvance := fs.String("advance", "", "periods: move this period one step toward closed and record it")
	periodCloseCapability := fs.String("close-capability", "", "periods: the capability that already ran, satisfying close-requires when closing and correction when reopening")
	dbCheckDSNFlag := fs.String("dsn", "", "dbcheck: PostgreSQL DSN (defaults to TEI_TEST_POSTGRES_DSN)")
	dbIntrospectSemanticFlag := fs.Bool("semantic", false, "db-introspect: project physical schema to semantic candidates (not accepted meaning)")
	dbIntrospectSourceFlag := fs.Bool("semantic-source", false, "db-introspect: render the semantic projection as Workspace source text that `tei validate` can load (implies -semantic)")
	// db-introspect writes the snapshot plan-migration reads as -actual. Without
	// a path it exists only on stdout, so the shell that redirects it decides
	// the encoding: on Windows, PowerShell's ">" writes UTF-16LE and
	// plan-migration refuses it. The flag lets the producer control the bytes
	// it hands to the consumer, the same reason plan-migration has -plan-out.
	dbIntrospectOutPath := fs.String("snapshot-out", "", "db-introspect: write the observed snapshot here instead of stdout")
	grantsOut := fs.String("grants-out", "", "grants: write the grants document here instead of stdout")
	grantCapability := fs.String("grant-capability", "", "issue-grant: the capability the grant is issued to")
	grantKind := fs.String("grant-kind", "filesystem", "issue-grant: permission kind")
	grantAccess := fs.String("grant-access", "write", "issue-grant: permission access")
	grantScope := fs.String("grant-scope", "", "issue-grant: the scope the grant covers")
	grantIssuer := fs.String("grant-issuer", "", "issue-grant: the party that decides the grant")
	grantReason := fs.String("grant-reason", "", "issue-grant: why the grant is issued")
	grantRunKey := fs.String("grant-run-key", "", "issue-grant: the run the grant belongs to")
	grantDeclaration := fs.String("grant-declaration", "", "issue-grant: the declaration file (tei grants) the issuance must stay inside")
	grantDeclaredScope := fs.String("grant-declared-scope", "", "issue-grant: the declared scope name this run's place maps from")
	grantResolvedRoot := fs.String("grant-resolved-root", "", "issue-grant: the concrete place the declared scope maps to for this run")
	grantOut := fs.String("grant-out", "", "issue-grant: write the grants file here")
	issueLog := fs.String("issue-log", "", "issue-grant: append the issuance record here")
	environmentID := fs.String("environment", "", "environment canonical ID")
	solutionID := fs.String("solution", "", "solution release canonical ID")
	historyPath := fs.String("history", "", "normalized migration history JSON")
	// The record TEI writes when it applies a declared migration lives in the
	// database it describes, so a caller can reconcile against what actually
	// ran instead of a file a person had to produce.
	historyDSN := fs.String("history-dsn", "", "database-reconcile: read the applied-migration record from this PostgreSQL instead of -history")
	deploymentPath := fs.String("deployment", "", "observed deployment state JSON")
	runPath := fs.String("run", "", "durable deployment run JSON")
	runPlanLogPath := fs.String("run-log", "", "run-plan: read the last run record for this run key from this JSON Lines file (read only; never appended)")
	pluginLockPath := fs.String("plugin-lock", "", "resolved TEI plugin lock JSON")
	pluginLockPinTarget := fs.String("pin-generator", "", "plugin-lock: pin this running executable for the go or c generator (requires -out)")
	pluginInventoryID := fs.String("plugin", "", "plugin-inventory: report this plugin in detail; plugin-plan: the target plugin")
	pluginInventoryDiagnose := fs.Bool("diagnose", false, "plugin-inventory: report only rows that carry a reason code")
	pluginPlanTargetLock := fs.String("target-lock", "", "plugin-plan: target resolved plugin lock JSON (update)")
	pluginPlanSourceIndex := fs.String("source-index", "", "plugin-plan: optional source-index file whose fingerprint binds the plan snapshot")
	pluginPlanRecheckPath := fs.String("recheck-plan", "", "plugin-plan-recheck: plan JSON to compare with the facts that hold now; -plan is the same path for this command")
	pluginPackageVerifyPath := fs.String("package", "", "plugin-package-verify/plugin-package-adoption: exact SB-1 package bytes to verify")
	materializeIntentPath := fs.String("build-intent", "", "plugin-package-materialize: BuildIntent JSON that names the plugin and its sources")
	materializeCatalogPath := fs.String("build-catalog", "", "plugin-package-materialize: build catalog JSON; its directory is the source root")
	materializeWrite := fs.Bool("write", true, "plugin-package-materialize: write -out; false is a dry run that still re-reads and verifies")
	packageSignKeyPath := fs.String("key", "", "plugin-package-sign: file of hex ed25519 signing key (32-byte seed or 64-byte private key); the key is read, never echoed")
	packageSignPublisher := fs.String("publisher", "", "plugin-package-sign: the publisher name the signature declares")
	packageSignSignedAt := fs.String("signed-at", "", "plugin-package-sign: RFC3339 time to record; omitted means now (UTC). It is a record, never a check")
	trustDirectoryFromPath := fs.String("from", "", "plugin-trust-directory / plugin-revocation-list: an existing canonical document to carry forward")
	trustDirectoryAddedAt := fs.String("added-at", "", "plugin-trust-directory: RFC3339 time to record for the added entries; omitted means now (UTC). It is a record, never a check")
	revocationListRevokedAt := fs.String("revoked-at", "", "plugin-revocation-list: RFC3339 time to record for the added keys; omitted means now (UTC). It is a record, never a check")
	var trustDirectoryEntries pathList
	fs.Var(&trustDirectoryEntries, "entry", "plugin-trust-directory: publisher=hexkey pairs the caller vouches for; repeatable")
	var revocationListKeys pathList
	fs.Var(&revocationListKeys, "revoked-key", "plugin-revocation-list: hex or publisher=hex keys the caller withdraws; repeatable")
	pluginPackageExpectedPlan := fs.String("expected-build-plan-fingerprint", "", "plugin-package-verify: build plan fingerprint the package must declare")
	pluginPackageExpectedDefinition := fs.String("expected-definition-fingerprint", "", "plugin-package-verify: definition fingerprint the package must declare")
	pluginPackageExpectedDigest := fs.String("expected-artifact-digest", "", "plugin-package-verify: sha256 digest the package bytes must have")
	pluginPackageSignaturePath := fs.String("signature", "", "plugin-package-verify/plugin-package-adoption: publisher signature sidecar JSON; empty means the signature is not checked and stays in notEstablished")
	var pluginTrustedKeys pathList
	pluginTrustedKeysPath := fs.String("trusted-keys", "", "plugin-package-verify/plugin-package-adoption: trust-directory JSON; repeatable -trusted-key and this file are both inputs; requires -signature")
	pluginRevocationsPath := fs.String("revocations", "", "plugin-package-verify/plugin-package-adoption: revocation list JSON; a signing key on the list refuses the signature; requires -signature")
	fs.Var(&pluginTrustedKeys, "trusted-key", "plugin-package-verify/plugin-package-adoption: publisher=hexkey pairs the caller vouches for; repeatable; requires -signature")
	pluginPackageCurrentPath := fs.String("current", "", "plugin-package-switch: current SB-1 package bytes")
	pluginPackageTargetPath := fs.String("target", "", "plugin-package-switch: target SB-1 package bytes")
	catalogSearchCapabilityKind := fs.String("capability-kind", "", "plugin-catalog-search: match plugins declaring this capability kind")
	catalogSearchCapabilityID := fs.String("capability-id", "", "plugin-catalog-search: match plugins declaring this capability id")
	catalogSearchFeature := fs.String("plugin-feature", "", "plugin-catalog-search: match plugins declaring this environment feature")
	catalogSearchProvider := fs.String("database-provider", "", "plugin-catalog-search: match plugins declaring this database provider")
	catalogSearchPermissionKind := fs.String("permission-kind", "", "plugin-catalog-search: match plugins declaring a permission of this kind")
	catalogSearchRuntime := fs.String("runtime", "", "plugin-catalog-search: match plugins declaring this runtime kind")
	catalogSearchRequires := fs.String("requires-plugin", "", "plugin-catalog-search: match plugins that declare a dependency on this id")
	catalogSearchTerm := fs.String("term", "", "plugin-catalog-search: case-insensitive substring over plugin and capability ids")
	catalogSearchLimit := fs.Int("catalog-limit", 0, "plugin-catalog-search: cap the returned entries; 0 returns all")
	targetPluginLockPath := fs.String("target-plugin-lock", "", "plugin lock for a new recovery run; defaults to -plugin-lock")
	runID := fs.String("run-id", "", "durable deployment run ID")
	attemptPath := fs.String("attempt", "", "deployment executor result JSON")
	actionID := fs.String("action", "", "durable deployment action ID; plugin-plan action: disable|remove|delete-data|convert-data|update|enable")
	reason := fs.String("reason", "", "operator reason")
	recoveryStrategy := fs.String("strategy", "", "recovery strategy: retry|forward-fix|rollback|manual")
	targetSolutionID := fs.String("target-solution", "", "recovery target solution release ID")
	targetSolutionVersion := fs.String("target-version", "", "recovery target solution release version")
	expectedRevision := fs.Int("expected-revision", -1, "expected durable deployment run revision for optimistic concurrency")
	var statePaths pathList
	fs.Var(&statePaths, "state", "database compatibility state JSON; repeatable")
	// -h/-help is a request to read the grammar, not an argument
	// failure. Under ExitOnError the flag package prints its own usage
	// listing (the shared FlagSet, which holds every command flags) and
	// exits before the ErrHelp handler below can answer. Returning the same
	// sentinel keeps one code path for every command (#3943).
	// ExitOnError calls os.Exit from inside Parse on -h, so the requested
	// listing must be answered before parsing. The flag package would print the
	// shared FlagSet (every command flags); printHelp prints only this
	// command ones (#3943).
	if parseMode == flag.ExitOnError && requestedHelp(os.Args[2:]) {
		printHelp(os.Stdout, fs, command)
		return
	}
	parseErr := fs.Parse(os.Args[2:])
	if errors.Is(parseErr, flag.ErrHelp) {
		printHelp(os.Stdout, fs, command)
		return
	}

	// #7099/#8509: an argument the command does not accept is reported as that,
	// before any command-specific required-flag check and before an early
	// dispatch reads its inputs. The accepted-flag table
	// (cli_flag_contract.go) is the one source of "which flags this command
	// reads", so it is checked right after Parse for every command, not only
	// for the commands that reach the shared guard further down: a command
	// that dispatched early used to accept a recognized but unrelated flag and
	// drop it, so `plugin-catalog-search -signature x` and `-out x` both exited
	// 0 without reading the flag. The refusal is one answer for every command:
	// INVALID_ARGUMENT naming the offending flag, exit 2 (#6961). Running it
	// here also means an unreadable input file cannot hide the argument error.
	//
	// `validate -json` keeps its own parse-error answer further down
	// (invalidJSONValidationParse); its JSON contract predates the envelope and
	// must not change here.
	if !jsonValidationRequested {
		if parseErr == nil {
			parseErr = validateSelectedReadOnlyFlags(fs, command)
		}
		// These dispatch before the shared repeat check below, and a repeated
		// -revocations would silently drop the first list (#7155).
		if parseErr == nil {
			switch command {
			case "plugin-package-verify", "plugin-package-adoption", "plugin-package-switch", "plugin-package-conformance",
				"plugin-trust-directory", "plugin-revocation-list", "plugin-package-sign":
				parseErr = validateRepeatableArguments(command, os.Args[2:])
			}
		}
		if parseErr != nil {
			refuseArgumentError(command, parseErr)
		}
	}

	// external-contract reads one external API document without loading a
	// workspace or a derived World: the document is a file on disk.
	if command == "external-contract" {
		if fs.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "external-contract accepts no positional arguments")
			os.Exit(2)
		}
		if err := runExternalContractCommand(*externalDocumentPath, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	// external-call sends one operation from the same document external-contract
	// reads. It needs no Workspace or World, so it is dispatched before the
	// shared guard for the same reason external-contract is.
	if command == "external-call" {
		if fs.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "external-call accepts no positional arguments")
			os.Exit(2)
		}
		code, err := runExternalCallCommand(os.Stdout, externalCallArgs{
			documentPath:   *externalDocumentPath,
			bindingPath:    *externalBindingPath,
			operation:      *operationFlag,
			requestPath:    *reaRequestPath,
			idempotencyKey: *externalIdempotencyKey,
			journalPath:    *externalJournalPath,
			outPath:        *artifactOutDir,
			inputs:         []string(runPlanInputPairs),
			pathParams:     []string(externalPathParams),
			queryParams:    []string(externalQueryParams),
			lookup:         *externalLookup,
			rerun:          *externalRerun,
			dryRun:         *externalDryRun,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
		return
	}

	// rea-evidence reads one saved external analysis output without loading a workspace.
	if command == "rea-evidence" {
		code, err := reaEvidenceJSON(os.Stdout, reaEvidenceOuterArgs{
			evidencePath:        *reaEvidencePath,
			viewPath:            *reaViewPath,
			requestPath:         *reaRequestPath,
			providerVersion:     *reaProviderVersion,
			expectedEvidenceID:  *reaExpectedEvidenceID,
			expectedFingerprint: *reaExpectedFingerprint,
			expectedSourceRev:   *reaExpectedSourceRevision,
			requestOut:          *reaRequestOut,
			toolPath:            *reaToolPath,
		}, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-trust-directory" {
		code, err := pluginTrustDirectoryJSON(os.Stdout, *trustDirectoryFromPath, trustDirectoryEntries, *artifactOutDir, *trustDirectoryAddedAt, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-revocation-list" {
		code, err := pluginRevocationListJSON(os.Stdout, *trustDirectoryFromPath, revocationListKeys, *artifactOutDir, *revocationListRevokedAt, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-package-sign" {
		code, err := pluginPackageSignJSON(os.Stdout, *pluginPackageVerifyPath, *packageSignPublisher, *packageSignKeyPath, *artifactOutDir, *packageSignSignedAt, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-package-verify" {
		code, err := pluginPackageVerifyJSON(os.Stdout, *pluginPackageVerifyPath,
			*pluginPackageExpectedPlan, *pluginPackageExpectedDefinition, *pluginPackageExpectedDigest, *pluginPackageSignaturePath, pluginTrustedKeys, *pluginTrustedKeysPath, *pluginRevocationsPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-package-adoption" {
		code, err := pluginPackageAdoptionJSON(os.Stdout, *pluginPackageVerifyPath,
			*workspacePath, *worldPath, *environmentID, *pluginPackageExpectedPlan, *pluginPackageSignaturePath, pluginTrustedKeys, *pluginTrustedKeysPath, *pluginRevocationsPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-package-switch" {
		code, err := pluginPackageSwitchJSON(os.Stdout, *pluginPackageCurrentPath, *pluginPackageTargetPath,
			*workspacePath, *worldPath, *environmentID, *pluginPackageSignaturePath, pluginTrustedKeys, *pluginTrustedKeysPath, *pluginRevocationsPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-catalog-search" {
		code, err := pluginCatalogSearchJSON(os.Stdout, *workspacePath, *worldPath, plugin.CatalogSearchInput{
			ID:               *pluginInventoryID,
			Version:          *migrationVersion,
			CapabilityKind:   *catalogSearchCapabilityKind,
			CapabilityID:     *catalogSearchCapabilityID,
			Feature:          *catalogSearchFeature,
			DatabaseProvider: *catalogSearchProvider,
			PermissionKind:   *catalogSearchPermissionKind,
			Runtime:          *catalogSearchRuntime,
			RequiresPlugin:   *catalogSearchRequires,
			Text:             *catalogSearchTerm,
			Limit:            *catalogSearchLimit,
		}, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-package-conformance" {
		// -current is shared with plugin-package-switch: both compare against a
		// baseline package, and reusing the flag keeps one name for one meaning.
		code, err := pluginPackageConformanceJSON(os.Stdout, *pluginPackageVerifyPath, *pluginPackageCurrentPath,
			*workspacePath, *worldPath, *environmentID, *pluginPackageSignaturePath, pluginTrustedKeys, *pluginTrustedKeysPath, *pluginRevocationsPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-dependency-closure" {
		code, err := pluginDependencyClosureJSON(os.Stdout, *pluginPackageVerifyPath,
			*workspacePath, *worldPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-package-materialize" {
		code, err := pluginPackageMaterializeJSON(os.Stdout,
			*materializeIntentPath, *materializeCatalogPath, *artifactOutDir,
			*materializeWrite, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-version-compatibility" {
		code, err := pluginVersionCompatibilityJSON(os.Stdout, *pluginPackageVerifyPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-dependency-coupling" {
		code, err := pluginDependencyCouplingJSON(os.Stdout, *pluginPackageVerifyPath,
			*workspacePath, *worldPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	if command == "plugin-candidate-set" {
		// -capability-kind and -capability-id are shared with plugin-catalog-search:
		// both ask about a capability, so one name keeps one meaning.
		code, err := pluginCandidateSetJSON(os.Stdout, *pluginPackageVerifyPath,
			*catalogSearchCapabilityKind, *catalogSearchCapabilityID,
			*workspacePath, *worldPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}

	// db-introspect observes a database directly. Like dbcheck it does not
	// require a TEI Workspace or a derived World. The optional semantic
	// projection is a candidate view of physical schema, not accepted meaning.
	//
	// It reads either a database (-provider and -dsn) or a SAVED schema
	// snapshot (-observed). The adoption plan is computed from a saved snapshot,
	// so the model candidate has to be computable from the same snapshot:
	// otherwise the plan and the model it points at describe two different
	// moments of the database. The two inputs are exclusive, so a caller never
	// wonders which one was read.
	if command == "db-introspect" {
		if fs.NArg() != 0 {
			fmt.Fprintln(os.Stderr, "db-introspect accepts no positional arguments")
			os.Exit(2)
		}
		observedSnapshot := ""
		if len(adoptionObservedPaths) > 0 {
			observedSnapshot = adoptionObservedPaths[0]
		}
		switch {
		case observedSnapshot != "" && (*providerName != "" || *dbCheckDSNFlag != ""):
			fmt.Fprintln(os.Stderr, "db-introspect reads either -provider and -dsn or -observed, not both")
			os.Exit(2)
		case observedSnapshot != "":
			if len(adoptionObservedPaths) > 1 {
				fmt.Fprintln(os.Stderr, "db-introspect -observed reads one saved schema snapshot")
				os.Exit(2)
			}
			// The saved path answers on stdout only: -snapshot-out and
			// -database belong to the live-read path, so naming them here
			// would make a caller believe a file was written or the
			// provenance re-attributed when neither happened (#6961).
			if *dbIntrospectOutPath != "" {
				fmt.Fprintln(os.Stderr, "db-introspect -observed writes to stdout only; -snapshot-out belongs to the live database read")
				os.Exit(2)
			}
			if *databaseID != "" {
				fmt.Fprintln(os.Stderr, "db-introspect -observed keeps the saved snapshot's provenance; -database belongs to the live database read")
				os.Exit(2)
			}
			if err := runDBIntrospectSnapshot(observedSnapshot, os.Stdout,
				*dbIntrospectSemanticFlag || *dbIntrospectSourceFlag, *dbIntrospectSourceFlag); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		case *providerName == "" || *dbCheckDSNFlag == "":
			fmt.Fprintln(os.Stderr, "db-introspect requires -provider and -dsn, or -observed with a saved schema snapshot, and accepts no positional arguments")
			os.Exit(2)
		}
		if err := runDBIntrospectTo(context.Background(), *providerName, *dbCheckDSNFlag, *dbIntrospectOutPath, *databaseID,
			*dbIntrospectSemanticFlag || *dbIntrospectSourceFlag, *dbIntrospectSourceFlag); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}

	// dbcheck needs neither a workspace nor a world: it reports whether a
	// database can be used, so it runs before those requirements apply.
	if command == "dbcheck" {
		if err := runDBCheck(context.Background(), dbCheckDSN(*dbCheckDSNFlag), os.Stdout); err != nil {
			if errors.Is(err, errDSNMissing) {
				fmt.Fprintln(os.Stderr, "DSNが未設定です。TEI_TEST_POSTGRES_DSN か -dsn で指定してください（実DBの確認は何も実行していません）。")
				os.Exit(2)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if command == "issue-grant" {
		options := issueGrantOptions{
			Capability: *grantCapability,
			Kind:       *grantKind,
			Access:     *grantAccess,
			Scope:      *grantScope,
			Issuer:     *grantIssuer,
			Reason:     *grantReason,
			RunKey:     *grantRunKey,
			OutPath:    *grantOut,
			LogPath:    *issueLog,

			DeclarationPath: *grantDeclaration,
			DeclaredScope:   *grantDeclaredScope,
			ResolutionRoot:  *grantResolvedRoot,
		}
		if err := runIssueGrantCommand(options); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if command == "inspect" || command == "trace" || command == "inspect-rule-dependencies" {
		if parseErr == nil {
			parseErr = validateSelectedReadOnlyFlags(fs, command)
		}
		if parseErr == nil {
			parseErr = validateRepeatableArguments(command, os.Args[2:])
		}
		// Name the offending word here too. These two commands already rejected
		// positional arguments, but with a fixed sentence that did not say which
		// one, so a typo looked the same as a missing flag (#4165).
		if parseErr == nil {
			parseErr = rejectPositionalArguments(fs, command)
		}
		if parseErr != nil {
			code, writeErr := selectedReadOnlyFlagError(os.Stdout, command, parseErr)
			if writeErr != nil {
				fmt.Fprintln(os.Stderr, writeErr)
			}
			os.Exit(code)
		}
	}
	// #2354: the envelope commands keep the FlagSet failure machine-readable
	// too, instead of falling back to the stderr-only usage exit.
	if isResultEnvelopeCommand(command) && parseErr != nil {
		code, writeErr := emitResult(os.Stdout, resultFailure(command, resultCodeInvalidArgument, parseErr), 2)
		if writeErr != nil {
			fmt.Fprintln(os.Stderr, writeErr)
		}
		os.Exit(code)
	}
	if command != "inspect" && command != "trace" && command != "inspect-rule-dependencies" && !(command == "validate" && jsonValidationRequested) {
		// #2332: text/JSON commands advertised by `tei commands` reject flags
		// they do not read, instead of silently ignoring them.
		repeatErr := validateRepeatableArguments(command, os.Args[2:])
		if err := validateSelectedReadOnlyFlags(fs, command); err != nil {
			if isResultEnvelopeCommand(command) {
				code, writeErr := emitResult(os.Stdout, resultFailure(command, resultCodeInvalidArgument, err), 2)
				if writeErr != nil {
					fmt.Fprintln(os.Stderr, writeErr)
				}
				os.Exit(code)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if repeatErr != nil {
			if isResultEnvelopeCommand(command) {
				code, writeErr := emitResult(os.Stdout, resultFailure(command, resultCodeInvalidArgument, repeatErr), 2)
				if writeErr != nil {
					fmt.Fprintln(os.Stderr, writeErr)
				}
				os.Exit(code)
			}
			fmt.Fprintln(os.Stderr, repeatErr)
			os.Exit(2)
		}
		if positionalErr := rejectPositionalArguments(fs, command); positionalErr != nil {
			if isResultEnvelopeCommand(command) {
				code, writeErr := emitResult(os.Stdout, resultFailure(command, resultCodeInvalidArgument, positionalErr), 2)
				if writeErr != nil {
					fmt.Fprintln(os.Stderr, writeErr)
				}
				os.Exit(code)
			}
			fmt.Fprintln(os.Stderr, positionalErr)
			os.Exit(2)
		}
	}
	if command == "validate" && jsonValidationRequested {
		if parseErr == nil {
			parseErr = validateJSONValidationFlags(fs)
		}
		if parseErr != nil {
			code, writeErr := invalidJSONValidationParse(os.Stdout, parseErr)
			if writeErr != nil {
				fmt.Fprintln(os.Stderr, writeErr)
			}
			os.Exit(code)
		}
		if !*jsonValidation {
			code, writeErr := invalidJSONValidationArguments(os.Stdout)
			if writeErr != nil {
				fmt.Fprintln(os.Stderr, writeErr)
			}
			os.Exit(code)
		}
	}
	if *jsonValidation {
		switch command {
		case "validate":
			if *workspacePath == "" || *worldPath != "" || fs.NArg() != 0 {
				code, err := invalidJSONValidationArguments(os.Stdout)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
				os.Exit(code)
			}
		case "project-index":
			// project-index answers JSON by default and accepts -json as the
			// older spelling of the same request. Its own dispatch checks the
			// Workspace argument and writes the envelope.
		default:
			fmt.Fprintln(os.Stderr, "-json is supported only for validate -workspace and project-index")
			os.Exit(2)
		}
	}
	if command == "trace" {
		// An explicitly empty -direction/-mode is not "the flag was omitted":
		// the CLI advertises direction=both and mode=summary, and the typed
		// normalizer would otherwise turn "" into mode=full, which returns rows
		// the caller did not ask for (#3605).
		if traceDirection.set && traceDirection.value == "" ||
			traceMode.set && traceMode.value == "" ||
			expectedFingerprint.set && expectedFingerprint.value == "" {
			report := cliTraceReport{SchemaVersion: "tei.cli.trace/v0",
				Error: &cliInspectionFailure{Code: "INVALID_ARGUMENT",
					Message: "trace -direction, -mode and -expected-fingerprint must not be empty when supplied"}}
			code, writeErr := writeTraceReport(os.Stdout, report, 2)
			if writeErr != nil {
				fmt.Fprintln(os.Stderr, writeErr)
			}
			os.Exit(code)
		}
		code, err := traceWorkspaceJSON(
			os.Stdout, *workspacePath, *worldPath, *traceScope,
			*subjectKind, *subjectID, traceDirection.value, traceMode.value,
			expectedFingerprint.value, *traceOffset, *traceLimit, fs.NArg(),
		)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "inspect-rule-dependencies" {
		code, err := ruleDependenciesJSONSelected(os.Stdout, *workspacePath, *worldPath,
			*subjectKind, *subjectID, expectedFingerprint.value, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "inspect" {
		code, err := inspectWorkspaceJSONSelected(os.Stdout, *workspacePath, *worldPath,
			*subjectKind, *subjectID, expectedFingerprint.value, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "okf-bundle" {
		code, err := okfBundleJSON(os.Stdout, *okfRoot, *okfConcept, *okfExpectedRevision,
			*workspacePath, *worldPath, *okfMaxFileBytes, *okfMaxBundleBytes, *okfMaxConcepts, *okfProject, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "operations-manual" {
		code, err := opsManualJSON(os.Stdout, *okfRoot, *workspacePath, *opsManualGovernanceWorkspace, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "workspace-files" {
		code, err := workspaceFilesJSON(os.Stdout, *workspacePath, *worldPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "settings-sheets" {
		code, err := settingsSheetsJSON(os.Stdout, *workspacePath, *worldPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "messages" {
		code, err := messagesJSON(os.Stdout, *workspacePath, *worldPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "plugin-inventory" {
		code, err := pluginInventoryJSON(os.Stdout, *workspacePath, *worldPath, *environmentID, *pluginLockPath, *pluginInventoryID, *pluginInventoryDiagnose, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "plugin-plan-recheck" {
		// The recorded plan is what `plugin-plan` and `observed-index` already
		// read as -plan. The recheck reads the same flag through the same shared
		// list rather than a second name, so one word means one path (#2332).
		recordedPlanPath := *pluginPlanRecheckPath
		if recordedPlanPath == "" && len(planPaths) > 0 {
			recordedPlanPath = planPaths[0]
		}
		code, err := pluginPlanRecheckJSON(os.Stdout, recordedPlanPath, *workspacePath, *worldPath, *pluginLockPath, *pluginPlanTargetLock, *pluginPlanSourceIndex, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "plugin-plan" {
		code, err := pluginPlanJSON(os.Stdout, *workspacePath, *worldPath, *environmentID, *actionID, *pluginInventoryID, *pluginLockPath, *pluginPlanTargetLock, *pluginPlanSourceIndex, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "recipes" {
		code, err := standardRecipesJSON(os.Stdout, *workspacePath, *applicationID, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "source-index" {
		code, err := sourceIndexJSON(os.Stdout, *workspacePath, *worldPath, *subjectKind, *subjectID, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "standard-bindings" {
		code, err := runStandardBindingsCommand(*workspacePath, *standardComponentsPath, *standardBindingsPath, *applicationID, *standardBindingsForm, *standardBindingsPretty, os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}

	if command == "project-index" {
		// -json is the older envelope spelling; -format text is the reader
		// form. An explicit -json selects JSON, exactly as every other
		// enveloped command answers -json.
		format := *desiredSchemaFormat
		if *jsonValidation {
			format = "json"
		}
		if *projectIndexTrace != "" && *projectIndexRecorded != "" {
			code, err := resultInvalidArgument(os.Stdout, "project-index", "-recorded and -trace cannot be combined; compare the whole map or trace one feature")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			os.Exit(code)
		}
		if *projectIndexTrace != "" {
			code, err := projectIndexTraceCommand(os.Stdout, *workspacePath, *worldPath, format, *projectIndexTrace, fs.NArg())
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			if code != 0 {
				os.Exit(code)
			}
			return
		}
		code, err := projectIndexCommand(os.Stdout, *workspacePath, *worldPath, format, *projectIndexRecorded, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "world" {
		// #2354: world keeps its pre-envelope shape — one bare ir.World JSON
		// on stdout, stderr text and exit 2 on argument/load failure — because
		// the critical-path evidence audit digests these bytes against the
		// accepted derived World.
		if (*workspacePath == "") == (*worldPath == "") {
			fmt.Fprintln(os.Stderr, "world requires exactly one of -workspace or -world")
			os.Exit(2)
		}
		w, err := loadWorld(*worldPath, *workspacePath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		writeJSON(w)
		return
	}
	if command == "rename-plan" {
		code, err := runRenamePlanCommand(renamePlanInputs{
			Workspace:   *workspacePath,
			SubjectKind: *subjectKind,
			SubjectID:   *subjectID,
			To:          *renameTo,
			Apply:       *renameApply,
		}, os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "knowledge-context" {
		// Two output shapes (context, or disclosure with -disclose); `mode`
		// distinguishes them the way `source-index` already does.
		code, err := knowledgeContextJSON(os.Stdout, *workspacePath, *subjectKind, *subjectID,
			*knowledgeDisclosure, *expectedDataDesignFingerprint, *expectedDisclosureFingerprint, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "knowledge-qualify" {
		code, err := knowledgeQualifyJSON(os.Stdout, *workspacePath, *subjectKind, *subjectID, *qualificationRequirementsPath, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "knowledge-review-plan" {
		// #2354: one BuilderReviewPlan in the command result envelope.
		code, err := knowledgeReviewPlanJSON(os.Stdout, *workspacePath, *subjectKind, *subjectID,
			*expectedReviewPlanFingerprint, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "knowledge-review-handoff" {
		// #2354: one BuilderReviewHandoff; mode=handoff tells a handoff file
		// from a qualification file when both feed the same decoder.
		code, err := knowledgeReviewHandoffJSON(os.Stdout, *workspacePath, *subjectKind, *subjectID,
			*qualificationRequirementsPath, *expectedReviewHandoffFingerprint, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "knowledge-review-disclose" {
		// #2354: one DisclosureProjection; mode=disclosure matches the value
		// knowledge-context -disclose uses for the same shape.
		code, err := knowledgeReviewDiscloseJSON(os.Stdout, *workspacePath, *subjectKind, *subjectID,
			*reviewHandoffPath, *expectedReviewHandoffFingerprint, *expectedDisclosureFingerprint, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "knowledge-data-design-candidate-review" {
		// #2354: one Data Design candidate review packet in the envelope.
		code, err := knowledgeDataDesignCandidateReviewJSON(os.Stdout, *workspacePath, *subjectKind, *subjectID,
			*dataDesignCandidateKind, *dataDesignCandidateFingerprint,
			*expectedDataDesignFingerprint, *expectedDataDesignCandidateEvidenceRequirementFingerprint,
			*expectedDataDesignCandidateReviewFingerprint, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	// run-plan reads its own preflight inputs, so it is dispatched before the
	// shared result-envelope branch below: that branch serves the commands whose
	// arguments are the shared -workspace/-environment/-plugin-lock set, and it
	// would answer `unsupported command run-plan`.
	if command == "run-plan" {
		code, err := runRunPlanCommand(runPlanInputs{
			Workspace:           *workspacePath,
			Plan:                *runPlanID,
			Inputs:              runPlanInputPairs,
			Periods:             *periodStates,
			PeriodFile:          *periodStatePath,
			RunLogPath:          *runPlanLogPath,
			BusinessDate:        *runPlanBusinessDate,
			TimeZone:            *runPlanTimeZone,
			Holidays:            *runPlanHolidays,
			OutputDSN:           *runPlanOutputDSN,
			LifecyclePath:       *runPlanLifecyclePath,
			LookupBindingPath:   *runPlanLookupBinding,
			LookupDocumentPath:  *runPlanLookupDocument,
			LookupOperation:     *runPlanLookupOperation,
			LookupKeyTemplate:   *runPlanLookupKeyTemplate,
			LookupObservedMeans: *runPlanLookupObserved,
			Execute:             *runPlanExecute,
			OperationInputs:     runPlanOperationPairs,
			Breakpoints:         runPlanBreakpoints,
			StoreDSN:            *runPlanStoreDSN,
			StoreConfirm:        *runPlanStoreConfirm,
			GrantEnv:            *runPlanGrantEnv,
			Application:         *applicationID,
		}, os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	// graph has its own argument set (-figure, -layout, -width, -height,
	// -padding), so it must be dispatched before the generic envelope branch
	// below: that branch serves the shared -workspace/-environment/-plugin-lock
	// set and would answer "unsupported command graph".
	if command == "graph" {
		var graphMaxDepthSet, graphMaxPathsSet bool
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "max-depth" {
				graphMaxDepthSet = true
			}
			if f.Name == "max-paths" {
				graphMaxPathsSet = true
			}
		})
		if *graphEditMode {
			if *graphOperation != "" || *graphFigure != "" || *graphDiagramPath != "" ||
				*subjectKind != "" || *subjectID != "" || *graphToSubjectKind != "" || *graphToSubjectID != "" ||
				len(graphNodes) != 0 || traceDirection.set || graphDepth.set ||
				*graphMaxDepth != 0 || *graphMaxPaths != 0 {
				code, err := resultInvalidArgument(os.Stdout, graphCommandName,
					"graph -edit cannot be combined with -figure, -diagram or walk flags")
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
				os.Exit(code)
			}
			code, err := graphEditJSON(os.Stdout, graphEditArgs{
				PlacementPath: *graphPlacementPath,
				LayoutOpsPath: *graphLayoutOps,
				IntentPath:    *graphSemanticIntent,
			})
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			os.Exit(code)
		}
		// Pass the direction only when the caller named one: the flag's default
		// is advertised for trace, and graph must tell "both by default" from an
		// explicit -direction (a degrees count takes none).
		graphDirectionArg := ""
		if traceDirection.set {
			graphDirectionArg = traceDirection.value
		}
		// Pass the depth and whether the caller named it: the flag's advertised
		// default belongs to neighborhood, and graph must tell "1 by default"
		// from an explicit -depth (an induced selection takes none).
		graphDepthArg := 1
		graphDepthSet := false
		if graphDepth.set {
			parsed, parseErr := strconv.Atoi(graphDepth.value)
			if parseErr != nil {
				code, err := resultInvalidArgument(os.Stdout, graphCommandName, "graph: -depth must be a number: "+graphDepth.value)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
				}
				os.Exit(code)
			}
			graphDepthArg = parsed
			graphDepthSet = true
		}
		code, err := graphCommand(os.Stdout, graphArgs{
			Workspace: *workspacePath, Figure: *graphFigure, Layout: *graphLayout,
			Width: *graphWidth, Height: *graphHeight, Padding: *graphPadding,
			DeclarationsPath: *graphDeclarations,
			ExtraArgs:        fs.NArg(),
			Operation:        *graphOperation, Direction: graphDirectionArg,
			SubjectKind: *subjectKind, SubjectID: *subjectID,
			ToSubjectKind: *graphToSubjectKind, ToSubjectID: *graphToSubjectID,
			Depth:    graphDepthArg,
			DepthSet: graphDepthSet,
			MaxDepth: *graphMaxDepth, MaxPaths: *graphMaxPaths,
			MaxDepthSet: graphMaxDepthSet, MaxPathsSet: graphMaxPathsSet,
			Nodes: []string(graphNodes),
			Scope: *traceScope, DiagramPath: *graphDiagramPath,
		})
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}
	if isResultEnvelopeCommand(command) && command != "adoption-plan" {
		// requirements, plugin-lock, plugin-resolve, plugin-runtime-plan
		//
		// adoption-plan is excluded: it is an envelope command, but its arguments
		// are -workspace/-observed/-aspect rather than the shared
		// -workspace/-world/-environment set this router serves, so it has its
		// own dispatch below. Letting the router take it answered
		// `unsupported command adoption-plan` from the router's default case,
		// which made the command unreachable from the real binary while the
		// unit tests, which call adoptionPlanJSON directly, stayed green.
		environmentSpecified, outputSpecified := false, false
		fs.Visit(func(f *flag.Flag) {
			if f.Name == "environment" {
				environmentSpecified = true
			}
			if f.Name == "out" {
				outputSpecified = true
			}
		})
		if command == "plugin-lock" && (outputSpecified || *pluginLockPinTarget != "") {
			code, err := writePluginLockCommand(os.Stdout, *workspacePath, *worldPath, *artifactOutDir, *pluginLockPinTarget, environmentSpecified, fs.NArg())
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
			os.Exit(code)
		}
		code, err := resultCommandJSON(os.Stdout, command, *workspacePath, *worldPath, *environmentID, *pluginLockPath, *pluginDiagnostic, environmentSpecified, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}
	if command == "normalize-postgres-plan" {
		if *queryID == "" || *databaseID == "" || *explainPath == "" {
			fmt.Fprintln(os.Stderr, "-query, -database and -explain are required")
			os.Exit(2)
		}
		raw, err := os.ReadFile(*explainPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		var snap *physical.SchemaSnapshot
		if len(schemaPaths) > 0 {
			var s physical.SchemaSnapshot
			if err := decodeJSONFile(schemaPaths[0], &s); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			s = s.Normalize()
			snap = &s
		}
		p, err := postgres.NormalizeExplainJSON(canonicalOrExit("query", *queryID), canonicalOrExit("database", *databaseID), raw, snap)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		writeJSON(p)
		return
	}
	if command == "schema-diff" {
		if *desiredPath == "" || *actualPath == "" {
			fmt.Fprintln(os.Stderr, "-desired and -actual are required")
			os.Exit(2)
		}
		var desired, actual physical.SchemaSnapshot
		if err := decodeJSONFile(*desiredPath, &desired); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if err := decodeJSONFile(*actualPath, &actual); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		d, err := schemadiff.Compare(desired.Normalize(), actual.Normalize())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		writeJSON(d)
		return
	}
	if command == "change-classification" {
		if *desiredPath == "" || *actualPath == "" {
			fmt.Fprintln(os.Stderr, "-desired and -actual are required")
			os.Exit(2)
		}
		if err := runChangeClassification(os.Stdout, *desiredPath, *actualPath, *schemaObservationPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		return
	}
	if command == "provider-capabilities" {
		if err := runProviderCapabilitiesCommand(*artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if command == "type-storage" {
		// The correspondence is answered without a Workspace, so this dispatch
		// sits before the exactly-one-of check the other commands share.
		if err := runTypeStorageCommand(*workspacePath, *stdTypeFlag, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	// adoption-plan reads a Workspace and a saved schema snapshot, so it is
	// dispatched before the shared workspace-or-world guard: that guard's
	// stderr sentence would otherwise answer "which of -workspace and -world"
	// to a command that never reads -world. The command answers argument
	// problems in its own result envelope (#6642).
	if command == "adoption-plan" {
		code, err := adoptionPlan(os.Stdout, *workspacePath, adoptionObservedPaths, *adoptionPreviousPath, *adoptionAspectFlag, *adoptionCandidateSetPath, *desiredSchemaFormat, fs.NArg())
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		os.Exit(code)
	}
	// graph is dispatched above, before the generic envelope branch, because its
	// arguments are not the shared -workspace/-environment/-plugin-lock set.
	// external-utilization reads one document, so it is dispatched before the
	// shared workspace-or-world guard for the same reason external-contract is:
	// that guard's stderr sentence would answer "which of -workspace and -world"
	// to a command that reads neither.
	if command == "external-utilization" {
		if err := runExternalUtilizationCommand(*externalDocumentPath, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	if command != "dbcheck" && command != "rea-evidence" && (*worldPath == "") == (*workspacePath == "") {
		fmt.Fprintln(os.Stderr, "exactly one of -workspace or -world is required")
		os.Exit(2)
	}

	if command == "validate" && *workspacePath != "" {
		var code int
		var err error
		if *jsonValidation {
			code, err = validateWorkspaceJSON(os.Stdout, *workspacePath)
		} else {
			code, err = validateWorkspace(os.Stdout, *workspacePath)
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	}

	w, err := loadWorld(*worldPath, *workspacePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}

	switch command {
	case "application-screen":
		if err := runApplicationScreenCommand(*workspacePath, *applicationID, *operationFormFormat, *artifactOutDir, *applicationScreenCommandBase); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "rule-constraint-plan":
		if err := runRuleConstraintPlanCommand(*workspacePath, *desiredSchemaFormat, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "operations":
		if err := runOperationsCommand(*workspacePath, *applicationID, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "operation-contract":
		if err := runOperationContractCommand(*workspacePath, *applicationID, *operationFlag, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "operation-form":
		if err := runOperationFormCommand(*workspacePath, *applicationID, *operationFlag, *operationFormFormat, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "operation-dialogue":
		if err := runOperationDialogueCommand(*workspacePath, *applicationID, *operationFlag, *operationDialogueChannel, *operationDialogueFormat, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "operation-dialogue-session":
		if err := runOperationDialogueSessionCommand(*workspacePath, *applicationID, *operationFlag, *operationDialogueChannel, dialogueAnswers, *operationDialogueFormat, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "operation-dialogue-index":
		if err := runOperationDialogueIndexCommand(*workspacePath, *applicationID, *operationDialogueChannel, *operationDialogueFormat, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "operation-api":
		if err := runOperationAPICommand(*workspacePath, *applicationID, *operationFlag, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "application-api":
		if err := runApplicationAPICommand(*workspacePath, *applicationID, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "integration-surface":
		if err := runIntegrationSurfaceCommand(*workspacePath, *applicationID, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "external-utilization":
		// Reads a document, like external-contract, so it needs neither a
		// Workspace nor a derived World.
		if err := runExternalUtilizationCommand(*externalDocumentPath, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "external-contract":
		// Reads a document, so it needs neither a Workspace nor a derived World.
		if err := runExternalContractCommand(*externalDocumentPath, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "event-envelope":
		if err := runEventEnvelopeCommand(*workspacePath, *applicationID, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "grants":
		if err := runGrantsCommand(*workspacePath, *applicationID, *grantsOut); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "dbcheck":
		if err := runDBCheck(context.Background(), dbCheckDSN(*dbCheckDSNFlag), os.Stdout); err != nil {
			if errors.Is(err, errDSNMissing) {
				fmt.Fprintln(os.Stderr, "DSNが未設定です。TEI_TEST_POSTGRES_DSN か -dsn で指定してください（実DBの確認は何も実行していません）。")
				os.Exit(2)
			}
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "periods":
		if err := runPeriodsCommand(*workspacePath, *applicationID, *periodStates, *periodStatePath, *periodAdvance, *periodCloseCapability); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "run-plan":
		// Dispatched earlier, before the shared result-envelope branch: its
		// inputs are its own flags, not the shared -workspace/-environment set.
		code, err := runRunPlanCommand(runPlanInputs{
			Workspace:           *workspacePath,
			Plan:                *runPlanID,
			Inputs:              runPlanInputPairs,
			Periods:             *periodStates,
			PeriodFile:          *periodStatePath,
			RunLogPath:          *runPlanLogPath,
			BusinessDate:        *runPlanBusinessDate,
			TimeZone:            *runPlanTimeZone,
			Holidays:            *runPlanHolidays,
			OutputDSN:           *runPlanOutputDSN,
			LifecyclePath:       *runPlanLifecyclePath,
			LookupBindingPath:   *runPlanLookupBinding,
			LookupDocumentPath:  *runPlanLookupDocument,
			LookupOperation:     *runPlanLookupOperation,
			LookupKeyTemplate:   *runPlanLookupKeyTemplate,
			LookupObservedMeans: *runPlanLookupObserved,
			Execute:             *runPlanExecute,
			OperationInputs:     runPlanOperationPairs,
			Breakpoints:         runPlanBreakpoints,
			StoreDSN:            *runPlanStoreDSN,
			StoreConfirm:        *runPlanStoreConfirm,
			GrantEnv:            *runPlanGrantEnv,
			Application:         *applicationID,
		}, os.Stdout)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
		}
		if code != 0 {
			os.Exit(code)
		}
		return
	case "artifacts":
		if err := runArtifactsCommand(*workspacePath, *applicationID, *artifactOutDir, *artifactCheck, *verificationOutputPath); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "validate":
		ds := validation.Validate(w)
		// A derived operation whose kind is outside the closed set is not read
		// as a standard operation: the check refuses it with the same validation
		// envelope as the other findings (ADR-0051 §2.5, #8534).
		ds = append(ds, operations.OperationKindDiagnostics(w)...)
		hasErr := false
		for _, d := range ds {
			fmt.Printf("%s\t%s\t%s\n", d.Severity, d.Code, d.Message)
			if d.Severity == validation.Error {
				hasErr = true
			}
		}
		if hasErr {
			os.Exit(1)
		}
		fmt.Println("ok")
	case "observed-index", "workbench-model":
		validateOrExit(w)
		analyses, snapshots, plans, err := loadObservations(analysisPaths, schemaPaths, planPaths)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		d := index.BuildWithAllObservations(w, analyses, snapshots, plans)
		if command == "workbench-model" {
			writeJSON(databaseworkbench.Build(d))
		} else {
			writeJSON(d)
		}
	case "desired-schema":
		validateOrExit(w)
		if *databaseID == "" || *providerName == "" {
			fmt.Fprintln(os.Stderr, "-database and -provider are required")
			os.Exit(2)
		}
		// The format is checked before anything is loaded or realized: an
		// unknown value would otherwise fall through to the JSON branch and
		// print a snapshot the caller did not ask for, with exit 0 (#5408).
		if *desiredSchemaFormat != "json" && *desiredSchemaFormat != "sql" {
			fmt.Fprintf(os.Stderr, "desired-schema -format must be json or sql, not %q\n", *desiredSchemaFormat)
			os.Exit(2)
		}
		pid := environment.DatabaseProvider(*providerName)
		if !pid.Known() || pid == environment.ProviderGeneric {
			fmt.Fprintln(os.Stderr, unsupportedProviderMessage(string(pid)))
			os.Exit(2)
		}
		if _, ok := findDatabase(w, canonicalOrExit("database", *databaseID)); !ok {
			fmt.Fprintln(os.Stderr, unknownDatabaseMessage(w, *databaseID))
			os.Exit(2)
		}
		// The meaning layer states the length; the Persistence Mapping states
		// the physical column. Fill a width the mapping left open from the
		// attribute it realizes, so a declared max-length reaches the DDL.
		desiredMappings := realization.WithSemanticVarcharWidths(w.Persistence, realization.SemanticAttributeIndex(w))
		snap, err := realization.RealizeDesired(desiredMappings, *databaseID, pid)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		// -format sql answers the question docs/first-change.md used to tell the
		// reader to answer by hand: what creates this schema from nothing. The
		// statements come from the schema-diff renderer this repository already
		// applies migrations with, run against an empty observation, so the SQL
		// and the JSON snapshot are two renderings of one definition (#2586).
		if *desiredSchemaFormat == "sql" {
			statements, renderErr := desiredSchemaSQL(snap, pid)
			if renderErr != nil {
				fmt.Fprintln(os.Stderr, renderErr)
				os.Exit(2)
			}
			for _, statement := range statements {
				fmt.Fprintln(os.Stdout, statement)
			}
			return
		}
		// A snapshot alone cannot say whether the database has no persistence
		// mapping yet or has mappings that yield no table: `tables` is
		// omitempty, so both render as {"database": ...} (#5511). The count
		// belongs to this projection, not to the physical snapshot type, which
		// observed-schema producers also build.
		writeJSON(desiredSchemaResponse{
			SchemaSnapshot: snap,
			MappingCount:   countDatabaseMappings(w.Persistence, *databaseID),
		})
	case "plan-migration":
		validateOrExit(w)
		if *databaseID == "" || *providerName == "" || *actualPath == "" || *migrationVersion == "" {
			fmt.Fprintln(os.Stderr, "-database, -provider, -actual and -version are required")
			os.Exit(2)
		}
		dbid := canonicalOrExit("database", *databaseID)
		managedDatabaseOrExit(w, dbid)
		pid := environment.DatabaseProvider(*providerName)
		if !pid.Known() || pid == environment.ProviderGeneric {
			fmt.Fprintln(os.Stderr, unsupportedProviderMessage(string(pid)))
			os.Exit(2)
		}
		desiredMappings := realization.WithSemanticVarcharWidths(w.Persistence, realization.SemanticAttributeIndex(w))
		desired, err := realization.RealizeDesired(desiredMappings, string(dbid), pid)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		var actual physical.SchemaSnapshot
		if err := decodeJSONFile(*actualPath, &actual); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		diff, err := migration.CompareApplicationSchema(desired, actual, pid)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		diff, kept, err := migration.KeepUnmapped(diff, actual)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		for _, item := range kept {
			fmt.Fprintf(os.Stderr, "kept %s: the database has it, no mapping names it, and TEI cannot tell who created it. To remove it, write the DROP in the version yourself\n", item)
		}
		for _, item := range diff.Undeclared {
			reason := item.Reason
			if slices.ContainsFunc(diff.Changes, func(change schemadiff.Change) bool {
				return change.Kind == schemadiff.DropForeignKey && change.Table == item.Table && change.ForeignKey.Name == item.ObjectName
			}) {
				reason = "matching the mapping means dropping the foreign key, and that action goes with it. A mapping cannot state one"
			}
			fmt.Fprintf(os.Stderr, "not compared %s %s on %s (%s): the database has %q: %s\n", item.Kind, item.ObjectName, item.Table, strings.Join(item.Columns, ", "), item.ActualValue, reason)
		}
		// The version carries the observation the plan was made against, and
		// the fingerprint comes from the one function the apply also uses: a
		// plan's based-on and the apply's pre-run observation are only
		// comparable when both come from the same reading (ADR-0049,
		// decision 3).
		basedOn, fpErr := migration.ObservationFingerprint(actual)
		if fpErr != nil {
			fmt.Fprintln(os.Stderr, fpErr)
			os.Exit(2)
		}
		if pid == environment.ProviderPostgres {
			if err := postgres.RefuseForeignKeyTypes(desired, diff); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
		}
		m, err := migration.Plan(*migrationVersion, dbid, basedOn, diff, pid)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if *planMigrationWriteVersion {
			// The version is the migration's Source. It is written where the
			// Workspace reads versions, and an existing version is never
			// overwritten: the file a person may have edited is the authority,
			// not the plan (ADR-0049, decision 1).
			loaded, loadErr := workspace.Load(*workspacePath)
			if loadErr != nil {
				fmt.Fprintln(os.Stderr, loadErr)
				os.Exit(2)
			}
			dbSource, ok := loaded.Sources["database:"+string(dbid)]
			if !ok {
				fmt.Fprintf(os.Stderr, "the Workspace does not say where database %s is declared; cannot place the version\n", dbid)
				os.Exit(2)
			}
			if existing, ok := loaded.Sources["migration:"+string(dbid)+"/"+*migrationVersion]; ok {
				fmt.Fprintf(os.Stderr, "version %s already exists at %s; plan-migration never overwrites a version a person may have edited\n", *migrationVersion, existing.File)
				os.Exit(2)
			}
			declaration, err := migration.RenderSource(m)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			versionPath, err := writeMigrationVersion(*workspacePath, dbSource.File, *migrationVersion, declaration)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			fmt.Fprintf(os.Stdout, "wrote %s\n", versionPath)
			return
		}
		if *planMigrationSourceFlag {
			// A declaration a person can place in the tree. It carries the
			// plan's statements and the recovery strategy, so the judgment the
			// plan made is written where the Workspace reads declarations
			// instead of only beside the tree as JSON.
			declaration, err := migration.RenderSource(m)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			if *planMigrationOutPath == "" {
				fmt.Fprint(os.Stdout, declaration)
				return
			}
			if err := os.WriteFile(*planMigrationOutPath, []byte(declaration), 0o644); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			return
		}
		if *planMigrationOutPath == "" {
			writeJSON(m)
			return
		}
		// migration-apply reads this file, so the bytes are written here rather
		// than left to the shell's redirection: a plan redirected with
		// PowerShell's ">" is UTF-16LE, and the consumer refuses it.
		raw, err := json.MarshalIndent(m, "", "  ")
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if err := os.WriteFile(*planMigrationOutPath, append(raw, '\n'), 0o644); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
	case "migration-fingerprint":
		validateOrExit(w)
		if *databaseID == "" || (*migrationVersion == "") == (*actualPath == "") {
			fmt.Fprintln(os.Stderr, "-database and one of -version or -actual are required")
			os.Exit(2)
		}
		dbid := canonicalOrExit("database", *databaseID)
		if *actualPath != "" {
			// The line a version written by hand needs to start from this
			// observation; plan-migration writes the same one (ADR-0049, decision 3).
			managedDatabaseOrExit(w, dbid)
			var actual physical.SchemaSnapshot
			if err := decodeJSONFile(*actualPath, &actual); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			if actual.Database != dbid {
				fmt.Fprintf(os.Stderr, "the observation is of database %q, not %q; observe it with db-introspect -database %s\n", actual.Database, dbid, dbid)
				os.Exit(2)
			}
			basedOn, err := migration.ObservationFingerprint(actual)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			fmt.Printf("based-on %q\n", basedOn)
			return
		}
		m, ok := findMigration(w, dbid, *migrationVersion)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown migration %s for database %s\n", *migrationVersion, dbid)
			os.Exit(2)
		}
		fp, err := migration.Fingerprint(m)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		fmt.Println(fp)
	case "database-reconcile":
		validateOrExit(w)
		if *databaseID == "" || *providerName == "" || *actualPath == "" ||
			(*historyPath == "" && *historyDSN == "") {
			fmt.Fprintln(os.Stderr, "-database, -provider, -actual and one of -history or -history-dsn are required")
			os.Exit(2)
		}
		if *historyPath != "" && *historyDSN != "" {
			fmt.Fprintln(os.Stderr, "-history and -history-dsn are exclusive: they are two sources of the same record")
			os.Exit(2)
		}
		dbid := canonicalOrExit("database", *databaseID)
		managedDatabaseOrExit(w, dbid)
		pid := environment.DatabaseProvider(*providerName)
		if !pid.Known() || pid == environment.ProviderGeneric {
			fmt.Fprintln(os.Stderr, unsupportedProviderMessage(string(pid)))
			os.Exit(2)
		}
		desiredMappings := realization.WithSemanticVarcharWidths(w.Persistence, realization.SemanticAttributeIndex(w))
		desired, err := realization.RealizeDesired(desiredMappings, string(dbid), pid)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		var actual physical.SchemaSnapshot
		if err := decodeJSONFile(*actualPath, &actual); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		diff, err := migration.CompareApplicationSchema(desired, actual, pid)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		var h migration.HistorySnapshot
		// historyServer is what the session is when the record came from a
		// connection; a history file carries no session to compare with.
		var historyServer string
		if *historyDSN != "" {
			conn, err := sql.Open("pgx", *historyDSN)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			defer conn.Close()
			if err := conn.PingContext(context.Background()); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			h, err = migration.ReadHistoryFromDatabase(context.Background(), conn, dbid)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			historyServer, err = migration.ConnectionServerIdentity(context.Background(), conn)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
		} else if err := decodeJSONFile(*historyPath, &h); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		hc, err := migration.CompareHistory(dbid, migrationsFor(w, dbid), h)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		// The compatibility verdict needs the existing-row observations a
		// database read supplies. Without -observation the verdict is
		// "unknown", not "compatible": a reconciliation that never looked at
		// the rows cannot say an old consumer survives.
		facts, _, err := loadChangeClassFacts(*schemaObservationPath, diff)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		result := reconcile.WithHistoryServer(
			reconcile.Build(dbid, hc, diff).WithCompatibility(reconcile.BuildCompatibility(diff, facts)),
			recordedHistoryServers(h), historyServer)
		writeJSON(result)
	case "data-linkage":
		if err := runDataLinkageCommand(*workspacePath, *applicationID, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "db-callables":
		if err := runDBCallablesCommand(*dbCallablesSchema, *workspacePath, *dbCallablesCheckDeclarations, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "db-call":
		if err := runDBCallCommand(*workspacePath, *databaseID, *queryID, *providerName, *dbCallInputPath, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "db-measure":
		if err := runDBMeasureCommand(*workspacePath, *databaseID, *queryID, *providerName, *dbCallInputPath, *dbMeasureExpectedRows, *dbMeasureDatasetDigest, *dbMeasureWorkloadDigest, *dbMeasureSamples, *artifactOutDir, *dbMeasureRecordsDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "db-realization-plan":
		if err := runDBRealizationPlanCommand(*workspacePath, *databaseID, *queryID, *providerName, measurementPaths, *artifactOutDir); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	case "database-compatibility":
		validateOrExit(w)
		if *applicationID == "" {
			fmt.Fprintln(os.Stderr, "-application is required")
			os.Exit(2)
		}
		app, ok := findApplication(w, canonicalOrExit("application", *applicationID))
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown application %s\n", *applicationID)
			os.Exit(2)
		}
		states := uniqueManagedReleaseStates(w, app)
		states, err := applyStateFiles(states, statePaths)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if *deploymentPath != "" {
			var dep deployment.Snapshot
			if err := decodeJSONFile(*deploymentPath, &dep); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			validateDeploymentOrExit(w, dep)
			for _, st := range dep.Databases {
				states = upsertState(states, st)
			}
		}
		writeJSON(release.CheckApplication(app, states))
	case "application-release-compatibility", "release-graph":
		validateOrExit(w)
		if *applicationID == "" || *migrationVersion == "" {
			fmt.Fprintln(os.Stderr, "-application and -version are required")
			os.Exit(2)
		}
		ar, ok := findApplicationRelease(w, canonicalOrExit("application", *applicationID), *migrationVersion)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown application release %s@%s\n", *applicationID, *migrationVersion)
			os.Exit(2)
		}
		states := uniqueManagedReleaseStatesForRelease(w, ar)
		states, err := applyStateFiles(states, statePaths)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if *deploymentPath != "" {
			var dep deployment.Snapshot
			if err := decodeJSONFile(*deploymentPath, &dep); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			validateDeploymentOrExit(w, dep)
			for _, st := range dep.Databases {
				states = upsertState(states, st)
			}
		}
		if command == "release-graph" {
			writeJSON(releasegraph.Build(ar, states))
		} else {
			writeJSON(release.CheckApplication(ar.AsApplication(), states))
		}
	case "solution-release-graph":
		validateOrExit(w)
		if *solutionID == "" || *migrationVersion == "" {
			fmt.Fprintln(os.Stderr, "-solution and -version are required")
			os.Exit(2)
		}
		sr, ok := findSolutionRelease(w, canonicalOrExit("solution", *solutionID), *migrationVersion)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown solution release %s@%s\n", *solutionID, *migrationVersion)
			os.Exit(2)
		}
		if *deploymentPath != "" {
			var state deployment.Snapshot
			if err := decodeJSONFile(*deploymentPath, &state); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			validateDeploymentOrExit(w, state)
			writeJSON(releaseplan.CompileWithDeployment(sr, w.ApplicationReleases, w.DatabaseReleases, state))
		} else {
			writeJSON(releaseplan.Compile(sr, w.ApplicationReleases, w.DatabaseReleases))
		}
	case "deployment-start":
		validateOrExit(w)
		if *solutionID == "" || *migrationVersion == "" || *deploymentPath == "" || *runID == "" || *pluginLockPath == "" {
			fmt.Fprintln(os.Stderr, "-solution, -version, -deployment, -run-id and -plugin-lock are required")
			os.Exit(2)
		}
		sr, ok := findSolutionRelease(w, canonicalOrExit("solution", *solutionID), *migrationVersion)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown solution release %s@%s\n", *solutionID, *migrationVersion)
			os.Exit(2)
		}
		var state deployment.Snapshot
		if err := decodeJSONFile(*deploymentPath, &state); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		validateDeploymentOrExit(w, state)
		compiled := releaseplan.CompileWithDeployment(sr, w.ApplicationReleases, w.DatabaseReleases, state)
		lockFP, policyFP, err := runtimeFingerprintsForEnvironment(w, *pluginLockPath, state.Environment)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeJSON(deploymentdurable.StartWithRuntimePolicy(*runID, sr, compiled, state, lockFP, policyFP))

	case "deployment-ready-commands":
		validateOrExit(w)
		run, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeJSON(deploymentdurable.ReadyCommands(run))
	case "deployment-record-attempt":
		validateOrExit(w)
		if *attemptPath == "" {
			fmt.Fprintln(os.Stderr, "-attempt is required")
			os.Exit(2)
		}
		run, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var result executor.Result
		if err := decodeJSONFile(*attemptPath, &result); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		env, ok := findEnvironment(w, run.Environment)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown environment %s\n", run.Environment)
			os.Exit(1)
		}
		rec, ok := findRunAction(run, result.ActionID)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown deployment action %s\n", result.ActionID)
			os.Exit(1)
		}
		cmd, ok := deploymentdurable.CommandForAction(rec)
		if !ok {
			fmt.Fprintf(os.Stderr, "deployment action %s is not a command\n", result.ActionID)
			os.Exit(1)
		}
		if err := deploymentrouting.ValidateResult(env, cmd, result); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if result.PluginInvocation != nil {
			lock, lockErr := decodePluginLockFile(*pluginLockPath)
			if lockErr != nil {
				fmt.Fprintln(os.Stderr, lockErr)
				os.Exit(1)
			}
			runtimePlan, err := pluginruntime.BuildPlan(plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}, env, lock)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			if err := pluginruntime.ValidateDeploymentInvocation(runtimePlan, core.CanonicalID(result.ExecutorID), result.PluginInvocation); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
		}
		writeJSON(deploymentdurable.RecordExecutorResult(run, result))
	case "deployment-retry":
		validateOrExit(w)
		if *actionID == "" {
			fmt.Fprintln(os.Stderr, "-action is required")
			os.Exit(2)
		}
		run, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeJSON(deploymentdurable.Retry(run, *actionID, *reason))
	case "deployment-pause":
		validateOrExit(w)
		run, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeJSON(deploymentdurable.Pause(run, *reason))
	case "deployment-resume":
		validateOrExit(w)
		run, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeJSON(deploymentdurable.Resume(run))
	case "deployment-abort":
		validateOrExit(w)
		run, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeJSON(deploymentdurable.Abort(run, *reason))
	case "deployment-recovery":
		validateOrExit(w)
		run, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		decision := deploymentdurable.RecoveryDecision{
			ID: "recovery-1", Strategy: deploymentdurable.RecoveryStrategy(*recoveryStrategy), ActionID: *actionID,
			TargetSolutionID: core.CanonicalID(*targetSolutionID), TargetSolutionVersion: *targetSolutionVersion, Reason: *reason,
		}
		writeJSON(deploymentdurable.PlanRecovery(run, decision))
	case "deployment-provider-plan":
		validateOrExit(w)
		run, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		env, ok := findEnvironment(w, run.Environment)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown environment %s\n", run.Environment)
			os.Exit(1)
		}
		routed, err := deploymentrouting.RouteCommands(env, deploymentdurable.ReadyCommands(run))
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		plan := deploymentProviderPlan{Executors: routed}
		if *pluginLockPath != "" {
			lock, lockErr := decodePluginLockFile(*pluginLockPath)
			if lockErr != nil {
				fmt.Fprintln(os.Stderr, lockErr)
				os.Exit(1)
			}
			runtimePlan, err := pluginruntime.BuildPlan(plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}, env, lock)
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			plan.PluginRuntime = &runtimePlan
		}
		seenObs, seenEv := map[string]bool{}, map[string]bool{}
		for _, actionID := range run.WaitingActions {
			rec, ok := findRunAction(run, actionID)
			if !ok {
				continue
			}
			if rec.Mode == deploymentdurable.ModeEvidence {
				pid, err := deploymentevidence.Binding(env, rec.EvidenceKind)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				k := string(rec.EvidenceKind) + "|" + string(pid) + "|" + rec.ID
				if !seenEv[k] {
					plan.Evidence = append(plan.Evidence, providerRoute{Kind: string(rec.EvidenceKind), Provider: pid, ActionID: rec.ID})
					seenEv[k] = true
				}
				continue
			}
			if kind, ok := deployment.ObservationForAction(rec.Kind); ok {
				pid, err := deploymentobservation.Binding(env, kind)
				if err != nil {
					fmt.Fprintln(os.Stderr, err)
					os.Exit(1)
				}
				k := string(kind) + "|" + string(pid)
				if !seenObs[k] {
					plan.Observations = append(plan.Observations, providerRoute{Kind: string(kind), Provider: pid})
					seenObs[k] = true
				}
			}
		}
		writeJSON(plan)
	case "deployment-start-recovery":
		validateOrExit(w)
		if *runID == "" {
			fmt.Fprintln(os.Stderr, "-run-id is required for the recovery run")
			os.Exit(2)
		}
		parent, _, _, err := loadCheckedDeploymentRun(w, *runPath, *solutionID, *migrationVersion, *expectedRevision, *pluginLockPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if parent.Recovery == nil {
			fmt.Fprintln(os.Stderr, "parent run has no recovery decision")
			os.Exit(1)
		}
		target, ok := findSolutionRelease(w, parent.Recovery.TargetSolutionID, parent.Recovery.TargetSolutionVersion)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown recovery solution release %s@%s\n", parent.Recovery.TargetSolutionID, parent.Recovery.TargetSolutionVersion)
			os.Exit(1)
		}
		compiled := releaseplan.CompileWithDeployment(target, w.ApplicationReleases, w.DatabaseReleases, parent.LastObserved)
		childLockPath := *targetPluginLockPath
		if childLockPath == "" {
			childLockPath = *pluginLockPath
		}
		childLockFP, childPolicyFP := mustRuntimeFingerprints(w, childLockPath, parent.Environment)
		updated, child, err := deploymentdurable.StartRecoveryWithRuntimePolicy(parent, *runID, target, compiled, parent.LastObserved, childLockFP, childPolicyFP)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		writeJSON(recoveryRunBundle{Parent: updated, RecoveryRun: child})
	case "deployment-reconcile":
		validateOrExit(w)
		if *solutionID == "" || *migrationVersion == "" || *deploymentPath == "" || *runPath == "" {
			fmt.Fprintln(os.Stderr, "-solution, -version, -deployment and -run are required")
			os.Exit(2)
		}
		sr, ok := findSolutionRelease(w, canonicalOrExit("solution", *solutionID), *migrationVersion)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown solution release %s@%s\n", *solutionID, *migrationVersion)
			os.Exit(2)
		}
		var run deploymentdurable.Run
		if err := decodeJSONFile(*runPath, &run); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		if *expectedRevision >= 0 && run.Revision != *expectedRevision {
			fmt.Fprintf(os.Stderr, "deployment run revision conflict: expected %d, found %d\n", *expectedRevision, run.Revision)
			os.Exit(1)
		}
		compiled := releaseplan.CompileWithDeployment(sr, w.ApplicationReleases, w.DatabaseReleases, run.Initial)
		if err := deploymentdurable.CheckRun(run, sr, compiled); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		lockFP, policyFP, err := runtimeFingerprintsForEnvironment(w, *pluginLockPath, run.Environment)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := deploymentdurable.CheckPluginLock(run, lockFP); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if err := deploymentdurable.CheckRuntimePolicy(run, policyFP); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		var state deployment.Snapshot
		if err := decodeJSONFile(*deploymentPath, &state); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		validateDeploymentOrExit(w, state)
		var evidence []deploymentdurable.Evidence
		for _, path := range evidencePaths {
			var e deploymentdurable.Evidence
			if err := decodeJSONFile(path, &e); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(2)
			}
			evidence = append(evidence, e)
		}
		writeJSON(deploymentdurable.Reconcile(run, state, evidence))
	case "deployment-simulate":
		validateOrExit(w)
		if *solutionID == "" || *migrationVersion == "" || *deploymentPath == "" {
			fmt.Fprintln(os.Stderr, "-solution, -version and -deployment are required")
			os.Exit(2)
		}
		sr, ok := findSolutionRelease(w, canonicalOrExit("solution", *solutionID), *migrationVersion)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown solution release %s@%s\n", *solutionID, *migrationVersion)
			os.Exit(2)
		}
		var state deployment.Snapshot
		if err := decodeJSONFile(*deploymentPath, &state); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		validateDeploymentOrExit(w, state)
		compiled := releaseplan.CompileWithDeployment(sr, w.ApplicationReleases, w.DatabaseReleases, state)
		writeJSON(deploymentexec.Simulate(sr, compiled, state, w.DatabaseReleases))
	case "consumer-impact":
		validateOrExit(w)
		if *databaseID == "" || *migrationVersion == "" || *deploymentPath == "" {
			fmt.Fprintln(os.Stderr, "-database, -version and -deployment are required")
			os.Exit(2)
		}
		target, ok := findDatabaseRelease(w, canonicalOrExit("database", *databaseID), *migrationVersion)
		if !ok {
			fmt.Fprintf(os.Stderr, "unknown database release %s@%s\n", *databaseID, *migrationVersion)
			os.Exit(2)
		}
		var state deployment.Snapshot
		if err := decodeJSONFile(*deploymentPath, &state); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(2)
		}
		validateDeploymentOrExit(w, state)
		writeJSON(consumerimpact.AnalyzeTarget(target, state, w.ApplicationReleases))
	case "index":
		validateOrExit(w)
		writeJSON(index.Build(w))
	default:
		flag.Usage()
		os.Exit(2)
	}
}

func loadCheckedDeploymentRun(w ir.World, runPath, solutionID, version string, expectedRevision int, pluginLockPath string) (deploymentdurable.Run, releaseplan.Definition, releaseplan.Compiled, error) {
	if runPath == "" || solutionID == "" || version == "" {
		return deploymentdurable.Run{}, releaseplan.Definition{}, releaseplan.Compiled{}, fmt.Errorf("-run, -solution and -version are required")
	}
	// This runs after argument parsing but still reports by error, so a mistyped
	// solution ID is a failure value here rather than a panic.
	solution, idErr := core.ParseCanonicalID(solutionID)
	if idErr != nil {
		return deploymentdurable.Run{}, releaseplan.Definition{}, releaseplan.Compiled{}, fmt.Errorf("invalid -solution: %w", idErr)
	}
	sr, ok := findSolutionRelease(w, solution, version)
	if !ok {
		return deploymentdurable.Run{}, releaseplan.Definition{}, releaseplan.Compiled{}, fmt.Errorf("unknown solution release %s@%s", solutionID, version)
	}
	var run deploymentdurable.Run
	if err := decodeJSONFile(runPath, &run); err != nil {
		return run, sr, releaseplan.Compiled{}, err
	}
	if expectedRevision >= 0 && run.Revision != expectedRevision {
		return run, sr, releaseplan.Compiled{}, fmt.Errorf("deployment run revision conflict: expected %d, found %d", expectedRevision, run.Revision)
	}
	compiled := releaseplan.CompileWithDeployment(sr, w.ApplicationReleases, w.DatabaseReleases, run.Initial)
	if err := deploymentdurable.CheckRun(run, sr, compiled); err != nil {
		return run, sr, compiled, err
	}
	lockFP, policyFP, err := runtimeFingerprintsForEnvironment(w, pluginLockPath, run.Environment)
	if err != nil {
		return run, sr, compiled, err
	}
	if err := deploymentdurable.CheckPluginLock(run, lockFP); err != nil {
		return run, sr, compiled, err
	}
	if err := deploymentdurable.CheckRuntimePolicy(run, policyFP); err != nil {
		return run, sr, compiled, err
	}
	return run, sr, compiled, nil
}

func runtimeFingerprintsForEnvironment(w ir.World, path string, environmentID core.CanonicalID) (string, string, error) {
	if path == "" {
		return "", "", fmt.Errorf("-plugin-lock is required for durable deployment run operations")
	}
	lock, lockErr := decodePluginLockFile(path)
	if lockErr != nil {
		return "", "", lockErr
	}
	env, ok := findEnvironment(w, environmentID)
	if !ok {
		return "", "", fmt.Errorf("unknown environment %s", environmentID)
	}
	plan, err := pluginruntime.BuildPlan(plugin.Catalog{Plugins: w.Plugins, Bundles: w.Bundles}, env, lock)
	if err != nil {
		return "", "", fmt.Errorf("plugin lock/runtime policy is not valid for environment %s: %w", environmentID, err)
	}
	return plan.PluginLockFingerprint, plan.RuntimePolicyFingerprint, nil
}

func mustRuntimeFingerprints(w ir.World, path string, environmentID core.CanonicalID) (string, string) {
	lockFP, policyFP, err := runtimeFingerprintsForEnvironment(w, path, environmentID)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	return lockFP, policyFP
}

func loadObservations(analysisPaths, schemaPaths, planPaths []string) ([]analyzer.Result, []physical.SchemaSnapshot, []plan.IR, error) {
	var analyses []analyzer.Result
	seen := map[string]string{}
	for _, path := range analysisPaths {
		var a analyzer.Result
		if err := decodeJSONFile(path, &a); err != nil {
			return nil, nil, nil, err
		}
		if err := onePerSubject(seen, "analysis", "query "+string(a.Query), path); err != nil {
			return nil, nil, nil, err
		}
		analyses = append(analyses, a)
	}
	var snapshots []physical.SchemaSnapshot
	for _, path := range schemaPaths {
		var snap physical.SchemaSnapshot
		if err := decodeJSONFile(path, &snap); err != nil {
			return nil, nil, nil, err
		}
		if err := onePerSubject(seen, "schema", "database "+string(snap.Database), path); err != nil {
			return nil, nil, nil, err
		}
		snapshots = append(snapshots, snap)
	}
	var plans []plan.IR
	for _, path := range planPaths {
		var p plan.IR
		if err := decodeJSONFile(path, &p); err != nil {
			return nil, nil, nil, err
		}
		plans = append(plans, p)
	}
	return analyses, snapshots, plans, nil
}

func formatProjectedDiagnostic(projected workspace.ProjectedDiagnostic) string {
	diagnostic := projected.Diagnostic
	if len(projected.Sources) == 0 {
		return fmt.Sprintf("%s\t%s\t%s", diagnostic.Severity, diagnostic.Code, diagnostic.Message)
	}
	source := projected.Sources[0]
	return fmt.Sprintf("%s:%d:%d\t%s\t%s\t%s", source.ArtifactPath, source.Range.Start.Line, source.Range.Start.Column, diagnostic.Severity, diagnostic.Code, diagnostic.Message)
}

func formatSourceDiagnostic(diagnostic workspace.SourceDiagnostic) string {
	return fmt.Sprintf("%s:%d:%d\t%s\t%s\t%s", diagnostic.Source.ArtifactPath, diagnostic.Source.Range.Start.Line, diagnostic.Source.Range.Start.Column, diagnostic.Severity, diagnostic.Code, diagnostic.Message)
}

func validateOrExit(w ir.World) {
	ds := validation.Validate(w)
	if !validation.HasErrors(ds) {
		return
	}
	for _, d := range ds {
		if d.Severity == validation.Error {
			fmt.Fprintf(os.Stderr, "%s\t%s\t%s\n", d.Severity, d.Code, d.Message)
		}
	}
	os.Exit(1)
}

func validateDeploymentOrExit(w ir.World, state deployment.Snapshot) {
	ds := validation.ValidateDeployment(w, state)
	if !validation.HasErrors(ds) {
		return
	}
	for _, d := range ds {
		if d.Severity == validation.Error {
			fmt.Fprintf(os.Stderr, "%s\t%s\t%s\n", d.Severity, d.Code, d.Message)
		}
	}
	os.Exit(1)
}

func writeJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}

// desiredSchemaResponse is the JSON rendering of a desired schema: the
// physical snapshot plus the number of Persistence Mappings this database
// declares. The field is additive and specific to this command, so an
// observed-schema snapshot never carries a count it cannot know (#5511).
type desiredSchemaResponse struct {
	physical.SchemaSnapshot
	// MappingCount is the number of Persistence Mappings whose Database is the
	// requested database. Zero means none was declared yet, which is a
	// different answer from "the mappings produced no table".
	MappingCount int `json:"mappingCount"`
}

// countDatabaseMappings counts the Persistence Mappings that realize this
// database, the same filter realizeDesiredTables applies when it skips a
// mapping whose Database is another one.
func countDatabaseMappings(mappings []persistence.Mapping, databaseID string) int {
	count := 0
	for _, m := range mappings {
		if string(m.Database) == databaseID {
			count++
		}
	}
	return count
}

func decodeJSONFile(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return json.NewDecoder(f).Decode(dst)
}

// loadWorldWithIdentity is loadWorld plus the Workspace identity, when the
// World came from a Workspace. A -world file has no manifest to identify, so
// the identity stays nil and no value is invented (#3455).
func loadWorldWithIdentity(worldPath, workspacePath string) (ir.World, *workspace.WorkspaceIdentity, error) {
	if workspacePath != "" {
		r, err := workspace.Load(workspacePath)
		if err != nil {
			return ir.World{}, nil, err
		}
		return r.World, workspaceIdentityPointer(r), nil
	}
	w, err := loadWorld(worldPath, workspacePath)
	if err != nil {
		return ir.World{}, nil, err
	}
	return w, nil, nil
}

func loadWorld(worldPath, workspacePath string) (ir.World, error) {
	if workspacePath != "" {
		r, err := workspace.Load(workspacePath)
		if err != nil {
			return ir.World{}, err
		}
		return r.World, nil
	}
	f, err := os.Open(worldPath)
	if err != nil {
		return ir.World{}, err
	}
	defer f.Close()
	var w ir.World
	if err := json.NewDecoder(f).Decode(&w); err != nil {
		return ir.World{}, err
	}
	return w, nil
}

// setStringFlag records the value and whether the caller supplied the flag.
// An omitted flag and an explicitly empty value are different requests; only
// the first may take the advertised default (#3605).
type setStringFlag struct {
	value string
	set   bool
}

func (f *setStringFlag) String() string { return f.value }

func (f *setStringFlag) Set(raw string) error {
	f.value = raw
	f.set = true
	return nil
}

// newSetStringFlag registers a set-aware flag with its advertised default.
func newSetStringFlag(fs *flag.FlagSet, name, defaultValue, usage string) *setStringFlag {
	f := &setStringFlag{value: defaultValue}
	fs.Var(f, name, usage)
	return f
}

func findEnvironment(w ir.World, id core.CanonicalID) (environment.Environment, bool) {
	for _, e := range w.Environments {
		if e.ID == id {
			return e, true
		}
	}
	return environment.Environment{}, false
}

func findRunAction(run deploymentdurable.Run, id string) (deploymentdurable.ActionRecord, bool) {
	for _, a := range run.Actions {
		if a.ID == id {
			return a, true
		}
	}
	return deploymentdurable.ActionRecord{}, false
}

func findDatabase(w ir.World, id core.CanonicalID) (database.Database, bool) {
	for _, d := range w.Databases {
		if d.ID == id {
			return d, true
		}
	}
	return database.Database{}, false
}

func findMigration(w ir.World, database core.CanonicalID, id string) (migration.Definition, bool) {
	for _, m := range w.Migrations {
		if m.Database == database && m.ID == id {
			return m, true
		}
	}
	return migration.Definition{}, false
}
func migrationsFor(w ir.World, database core.CanonicalID) []migration.Definition {
	var out []migration.Definition
	for _, m := range w.Migrations {
		if m.Database == database {
			out = append(out, m)
		}
	}
	return out
}
func findApplication(w ir.World, id core.CanonicalID) (application.Application, bool) {
	for _, a := range w.Applications {
		if a.ID == id {
			return a, true
		}
	}
	return application.Application{}, false
}

// recordedHistoryServers lists the server identities the history rows carry.
// Rows written before the column existed carry nothing, and a history that
// names several servers is not reduced to one: the reconcile report says all
// of them so a reader sees the record is not from a single place.
func recordedHistoryServers(h migration.HistorySnapshot) []string {
	var identities []string
	for _, entry := range h.Entries {
		if entry.ServerIdentity != "" {
			identities = append(identities, entry.ServerIdentity)
		}
	}
	return identities
}

func findDatabaseRelease(w ir.World, id core.CanonicalID, version string) (release.Definition, bool) {
	for _, r := range w.DatabaseReleases {
		if r.Database == id && r.Version == version {
			return r, true
		}
	}
	return release.Definition{}, false
}

func findSolutionRelease(w ir.World, id core.CanonicalID, version string) (releaseplan.Definition, bool) {
	for _, r := range w.SolutionReleases {
		if r.ID == id && r.Version == version {
			return r, true
		}
	}
	return releaseplan.Definition{}, false
}

// managedDatabaseOrExit stops a command that reads the difference between the
// mapping and the database as a pending change. Only a managed-here database
// has a desired schema: on any other, what the mapping omits belongs to the
// database's owner and is not a removal.
func managedDatabaseOrExit(w ir.World, id core.CanonicalID) {
	db, ok := findDatabase(w, id)
	if !ok {
		fmt.Fprintln(os.Stderr, unknownDatabaseMessage(w, string(id)))
		os.Exit(2)
	}
	if db.Ownership != database.OwnershipManagedHere {
		fmt.Fprintf(os.Stderr, "database %s is %s; TEI does not own its migration lifecycle. Read how the mapping covers it with adoption-plan\n", id, db.Ownership)
		os.Exit(2)
	}
}

func findApplicationRelease(w ir.World, applicationID core.CanonicalID, version string) (apprelease.Definition, bool) {
	for _, r := range w.ApplicationReleases {
		if r.Application == applicationID && r.Version == version {
			return r, true
		}
	}
	return apprelease.Definition{}, false
}

func uniqueManagedReleaseStatesForRelease(w ir.World, ar apprelease.Definition) []release.StateSnapshot {
	return uniqueManagedReleaseStates(w, ar.AsApplication())
}

func uniqueManagedReleaseStates(w ir.World, app application.Application) []release.StateSnapshot {
	var out []release.StateSnapshot
	for _, req := range app.Databases {
		db, ok := findDatabase(w, req.TargetDatabase)
		if !ok || db.Ownership != database.OwnershipManagedHere {
			continue
		}
		var matches []release.Definition
		for _, r := range w.DatabaseReleases {
			if r.Database == db.ID {
				matches = append(matches, r)
			}
		}
		if len(matches) == 1 {
			out = upsertState(out, release.StateFromDefinition(matches[0]))
		}
	}
	return out
}

// applyStateFiles lays the observed states over what the Workspace declares.
func applyStateFiles(states []release.StateSnapshot, paths []string) ([]release.StateSnapshot, error) {
	seen := map[string]string{}
	for _, path := range paths {
		var st release.StateSnapshot
		if err := decodeJSONFile(path, &st); err != nil {
			return nil, err
		}
		if err := onePerSubject(seen, "state", "database "+string(st.Database), path); err != nil {
			return nil, err
		}
		states = upsertState(states, st)
	}
	return states, nil
}

// onePerSubject refuses a second file that describes what an earlier one
// already described: only one of them would be used, without saying which.
func onePerSubject(seen map[string]string, flagName, subject, path string) error {
	if first, ok := seen[subject]; ok {
		return fmt.Errorf("-%s: %s and %s both describe %s; give one", flagName, first, path, subject)
	}
	seen[subject] = path
	return nil
}

func upsertState(states []release.StateSnapshot, state release.StateSnapshot) []release.StateSnapshot {
	for i := range states {
		if states[i].Database == state.Database {
			states[i] = state
			return states
		}
	}
	return append(states, state)
}

// desiredSchemaSQL renders the statements that create a desired schema from
// nothing: it diffs the schema against an empty observation and hands the diff
// to the provider that owns the SQL grammar. A second renderer here would let
// the printed SQL and the applied migration disagree (#2586).
//
// The types come from the physical realization policy, so they are spelled the
// way introspection reports them (pg_catalog.int8). Precision and scale are not
// part of a persistence mapping today, so the statements carry no numeric(p,s);
// the definitions do not declare it and this must not guess it.
func desiredSchemaSQL(snap physical.SchemaSnapshot, provider environment.DatabaseProvider) ([]string, error) {
	diff, err := migration.CompareApplicationSchema(snap, physical.SchemaSnapshot{Database: snap.Database}, provider)
	if err != nil {
		return nil, err
	}
	// The Desired snapshot goes with the diff: a provider whose database cannot
	// perform a change incrementally carries it another faithful way — SQLite
	// carries a declared-type change as a table rebuild — and that form reads
	// the Desired definition, not just the diff (#2586 keeps one renderer).
	return migration.RenderWithDesired(provider, diff, &snap)
}
