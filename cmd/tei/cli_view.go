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
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/applicationview"
	"tei/internal/command"
	"tei/internal/command/lifecyclesqlite"
	"tei/internal/core"
	"tei/internal/driver/validationread"
	"tei/internal/failure"
	"tei/internal/hook"
	"tei/internal/operations"
	"tei/internal/periodstate"
	"tei/internal/reportmedia"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

type referenceCommandRun struct {
	SchemaVersion string                      `json:"schemaVersion"`
	Mode          string                      `json:"mode"`
	Plan          applicationview.CommandPlan `json:"plan"`
	Outcome       *semantic.Outcome           `json:"outcome,omitempty"`
	// OutcomeUndetermined states why no outcome was returned although the
	// capability declares some, so an absent outcome is not read as a decision.
	OutcomeUndetermined string               `json:"outcomeUndetermined,omitempty"`
	Effect              *semantic.DataEffect `json:"effect,omitempty"`
	// Committed reports that the configured UnitOfWork returned from Commit.
	// It is not evidence that data was persisted: a reference run uses
	// MemoryUnitOfWork, which counts the call without writing anything. Read it
	// together with Persisted and Durability (#2998).
	Committed bool `json:"committed"`
	// Persisted is true only when an independent observer saw the declared
	// effect after Commit. A reference run has no observer, so it is false.
	Persisted bool `json:"persisted"`
	// Persistence separates "not applicable" (reference) from "not observed"
	// (durable Commit without an independent read) and "observed".
	Persistence string `json:"persistence"`
	// Durability names the storage boundary: "none" for the reference executor.
	Durability string `json:"durability"`
	// Differences keeps the applied operations the declaration does not
	// describe, so a reader of the run output can see the gap without reading
	// the operation log.
	Differences []command.Difference `json:"differences,omitempty"`
	// AppliedUnobserved is true when the executor did not enumerate its
	// operations, so `differences` being empty is "not observed" rather than
	// "none found".
	AppliedUnobserved bool `json:"appliedUnobserved,omitempty"`
	// EffectReverted is true when the effect was applied and then put back
	// because an after-change phase refused. It is the one case where the run
	// applied something and the reported state is the state before the run.
	EffectReverted bool `json:"effectReverted,omitempty"`
	// ReportedEffectMissing is true when the capability declared an effect but
	// the executor reported none. The run is not rejected, but a reader must not
	// treat the absence as proof the declared effect was applied.
	ReportedEffectMissing bool `json:"reportedEffectMissing,omitempty"`
	// AuthorizationMode names how the run was authorized:
	// reference-allow-all, reference-allow-list, or external. It is evidence
	// about which check ran, not a grant of authority (#2997).
	AuthorizationMode string `json:"authorizationMode,omitempty"`
	// Hooks records the pattern hooks this run consulted before the command.
	// A refusal here is why the command did not run; an after-change hook is
	// named as skipped, because the reference run has no after-change point.
	Hooks *cliHookReport `json:"hooks,omitempty"`
}

type cliViewReport struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Result        any    `json:"result,omitempty"`
	// WorldFingerprint and SourceIndexFingerprint are the same read-only
	// observations `model catalog`, `inspect`, `validate -json` and `trace`
	// report. `result.semanticFingerprint` is a different value: it covers only
	// the namespaces the Application uses, so the two must not be compared
	// (#3345). They are filled only for -format json.
	WorldFingerprint       string                `json:"worldFingerprint,omitempty"`
	SourceIndexFingerprint string                `json:"sourceIndexFingerprint,omitempty"`
	Error                  *cliInspectionFailure `json:"error,omitempty"`
	// Coverage is the three-valued acquisition statement (#6346). A read that
	// FAILED establishes nothing, so its answer is "unestablished" - the spec
	// puts a read failure inside that value, not inside "a part was read".
	Coverage string `json:"coverage,omitempty"`
	// Workspace identifies which Workspace the view was read from (#3455).
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
}

// runViewCommand驍ｵ・ｺ繝ｻ・ｯ驍ｵ・ｲ邵ｲ・挾lication Pattern驍ｵ・ｺ繝ｻ・ｮ髯昴・・ｽ・ｾ鬮ｫ・ｧ繝ｻ・ｱ髯槭ｋ繝ｻ繝ｻ・ｴ郢晢ｽｻ繝ｻ蟶晏專繝ｻ・｣髮手ｶ｣・ｽ・ｺ驍ｵ・ｺ陷会ｽｱ・つ邵ｲ闖岳t驍ｵ・ｺ繝ｻ・ｾ驍ｵ・ｺ雋・･繝ｻjson驍ｵ・ｺ繝ｻ・ｧ鬮ｴ隨ｬ魍堤ｬ倥・・ｸ・ｲ郢晢ｽｻ// 髫ｲ・｢闕ｳ讚・ｽ｢荵滂ｽｸ・ｺ繝ｻ・ｮ鬮ｫ證ｦ・ｽ・｣髮手ｶ｣・ｽ・ｺ驍ｵ・ｺ繝ｻ・ｯ applicationview 驍ｵ・ｺ繝ｻ・ｫ鬩励ｑ・ｽ・ｮ驍ｵ・ｺ鬮ｦ・ｪ・つ遶丞､ｲ・ｼ繝ｻ・ｸ・ｺ髦ｮ蜷ｶﾂ蝣､・ｸ・ｺ繝ｻ・ｯ髯溷､ｧ・｢骰九・驛｢譎｢・ｽ・ｻ髯ｷ繝ｻ・ｽ・ｺ髯ｷ迚呻ｽｸ蜷ｶ繝ｻ鬩搾ｽｨ郢ｧ繝ｻ・ｽ・ｺ郢晢ｽｻ邵ｺ諷包ｽｹ譎｢・ｽ・ｼ驛｢譎擾ｽｳ・ｨ隨・ｽ｡驍ｵ・ｺ闔会ｽ｣繝ｻ螳夲ｽｬ繝ｻ・ｽ・ｱ驍ｵ・ｺ郢晢ｽｻ・つ郢晢ｽｻ// commandFailure maps an execution failure to the CLI code a caller needs in
// order to decide what to do next. A failure whose data effect may already be
// applied must not read like a clean rejection, and a lifecycle refusal is a
// replay decision rather than an execution error.
func commandFailure(err error) (string, string, bool) {
	// An ExecutionError already carries the machine-readable reason the caller
	// branches on, and the remedy differs by code: a missing input, a closed
	// period, a refused authorization and a failed commit all need different
	// handling. Report the code as it is.
	//
	// This used to be a hand-written allow-list, which silently flattened 15 of
	// the 21 codes internal/command returns into COMMAND_FAILED (#3807). A list
	// kept per entrance also drifted: the CLI knew seven, the Studio one.
	if code, err2, ok := command.ReportedFailure(err); ok {
		return code, err2, true
	}
	return "", "", false
}

func runViewCommand(args []string, out io.Writer) (int, error) {
	report := cliViewReport{SchemaVersion: "tei.cli.view/v1"}
	fail := func(code, message string, exit int) (int, error) {
		report.Error = &cliInspectionFailure{Code: code, Message: message}
		return writeViewReport(out, report, exit)
	}
	// failWithFailure reports a failure that came back from a boundary error.
	// The code and message keep the values that boundary already made
	// machine-readable; Kind, Retryable and EffectUnknown are read from the
	// unified failure contract so a caller can tell a business rejection from a
	// technical failure, and knows whether the effect state is unknown, without
	// learning the code list.
	failWithFailure := func(err error, code, message string, exit int) (int, error) {
		f := &cliInspectionFailure{Code: code, Message: message}
		if unified, ok := failure.AsFailure(err); ok {
			f.Kind = string(unified.Kind())
			f.Retryable = string(unified.Retryable())
			f.EffectUnknown = unified.HasEffectUnknown()
		}
		report.Error = f
		return writeViewReport(out, report, exit)
	}

	fs := flag.NewFlagSet("view", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	root := fs.String("workspace", "", "TEI workspace directory")
	applicationID := fs.String("application", "", "exact application ID")
	patternID := fs.String("pattern", "", "exact application pattern ID")
	environmentID := fs.String("environment", "", "explicit read-only runtime environment for a Contract Query")
	rowLimit := fs.Int("row-limit", 200, "browse read: how many rows the report keeps; rows beyond it are counted, not kept (0 = keep every row)")
	packageID := fs.String("package", "", "exact application package ID")
	commandID := fs.String("command", "", "command capability to plan")
	execute := fs.Bool("execute", false, "reference execution of the planned command")
	referenceStore := fs.Bool("reference-store", false, "with -execute, apply the declared effect to an in-memory reference store and run the after-change hooks; the store is not persistence")
	postgresStore := fs.Bool("postgres-store", false, "with -execute, apply the declared effect to a real PostgreSQL database through the generic save mechanism; the database comes from TEI_COMMAND_STORE_PG_DSN")
	periodStateFile := fs.String("period-state", "", "period state JSON for -execute")
	operationLogFile := fs.String("operation-log", "", "write reference operation records as JSON")
	lifecycleState := fs.String("lifecycle-state", "", "SQLite state file for restart-safe command lifecycle")
	lifecycleCommand := fs.String("lifecycle-command", "", "stable command id recorded in the lifecycle state")
	lifecycleOwner := fs.String("lifecycle-owner", "cli", "owner recorded in the lifecycle state")
	lifecycleGeneration := fs.Int("lifecycle-generation", 1, "generation recorded in the lifecycle state")
	lifecycleTakeover := fs.Bool("lifecycle-takeover", false, "claim a command whose outcome is unknown and run it again; refused, because no executor here keeps a receipt that says whether the earlier run was applied")
	reportBook := fs.Bool("report-book", false, "with -format pdf, add a title page and a table of contents")
	reportFont := fs.String("report-font", "", "with -format pdf, a TrueType font file (.ttf) to embed for text the built-in faces cannot carry; the caller is responsible for the font license")
	reportTemplatePlace := fs.String("report-template-place", "right", "how the declared XLSX template's fixed area pairs a label with its value: right fills the cell beside the label, below fills the cell under it")
	reportIssuedAt := fs.String("report-issued-at", "", "record the issuance of the rendered medium at this moment (RFC 3339); the issued bytes carry the issuance identity and the face that carried the text")
	reportDeliveryID := fs.String("report-delivery-id", "", "with -report-inquiry, the delivery whose outcome the inquiry asks about")
	reportDeliveryChain := fs.String("report-delivery-chain", "", "with -report-inquiry, the file holding the recorded delivery chain (JSON)")
	reportIssuanceChain := fs.String("report-issuance-chain", "", "with -report-inquiry, the file holding the recorded issuance chain (JSON)")
	reportInquiry := fs.Bool("report-inquiry", false, "print the inquiry about one unconfirmed delivery instead of rendering a medium; needs -report-delivery-id, -report-delivery-chain and -report-issuance-chain")
	var allowedCapabilities inputFlag
	fs.Var(&allowedCapabilities, "allow-capability", "capability allowed by the reference authorizer; repeatable")
	var inputPairs inputFlag
	fs.Var(&inputPairs, "input", "command input as name=value; an update or a delete in a real database also states what was read as expected:<attribute>=<value>, expected_null:<attribute>= or expected_version=<version>; repeatable")
	format := fs.String("format", "text", "text, json, html, print, xlsx or pdf")
	// The inquiry is a print-out, not a render: it reads the delivery records a
	// caller keeps and answers what is known. It needs no -workspace and no
	// -pattern, so it runs before those guards and is checked here.
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "view")
			return 0, nil
		}
		return fail("INVALID_ARGUMENT", err.Error(), 2)
	}
	// Each guard names the flag that is wrong. One shared message over a chain of
	// this length told a caller who had passed exactly one selector that they
	// had passed more than one, which is the opposite of their argv.
	if *reportInquiry {
		if *reportDeliveryID == "" {
			return fail("INVALID_ARGUMENT", "view -report-inquiry requires -report-delivery-id", 2)
		}
		return printDeliveryInquiry(out, *reportDeliveryID, *reportDeliveryChain, *reportIssuanceChain, fail)
	}
	switch {
	case fs.NArg() != 0:
		return fail("INVALID_ARGUMENT", "view does not take positional arguments", 2)
	case *root == "" || *applicationID == "":
		return fail("INVALID_ARGUMENT", "view requires -workspace and -application", 2)
	case *patternID != "" && *packageID != "":
		return fail("INVALID_ARGUMENT", "view accepts at most one of -pattern and -package", 2)
	case *commandID != "" && *patternID == "":
		return fail("INVALID_ARGUMENT", "view -command requires -pattern: a command is read within its pattern", 2)
	case *environmentID != "" && (*patternID == "" || *packageID != "" || *commandID != "" || *execute):
		return fail("INVALID_ARGUMENT", "view -environment requires -pattern and excludes -package, -command and -execute", 2)
	case *execute && *commandID == "":
		return fail("INVALID_ARGUMENT", "view -execute requires -command; a browse pattern is read-only and is not executed", 2)
	case *periodStateFile != "" && !*execute:
		return fail("INVALID_ARGUMENT", "view -period-state requires -execute", 2)
	case *lifecycleState != "" && !*execute:
		return fail("INVALID_ARGUMENT", "view -lifecycle-state requires -execute", 2)
	case *lifecycleState != "" && *lifecycleCommand == "":
		return fail("INVALID_ARGUMENT", "view -lifecycle-state requires -lifecycle-command", 2)
	case *lifecycleState == "" && *lifecycleCommand != "":
		return fail("INVALID_ARGUMENT", "view -lifecycle-command requires -lifecycle-state", 2)
	case *lifecycleTakeover && *lifecycleState == "":
		return fail("INVALID_ARGUMENT", "view -lifecycle-takeover requires -lifecycle-state and -lifecycle-command", 2)
	case len(allowedCapabilities) > 0 && !*execute:
		return fail("INVALID_ARGUMENT", "view -allow-capability requires -execute", 2)
	case *operationLogFile != "" && !*execute:
		return fail("INVALID_ARGUMENT", "view -operation-log requires -execute", 2)
	// -input belongs only to an explicit command plan or to a selected
	// runtime Contract Query. Static views must not silently drop it (#3778).
	case len(inputPairs) > 0 && *commandID == "" && *environmentID == "":
		return fail("INVALID_ARGUMENT", "view -input requires -command or -environment", 2)
	case *rowLimit < 0:
		return fail("INVALID_ARGUMENT", "view -row-limit must not be negative", 2)
	case *rowLimit != 200 && !(*environmentID != "" && *patternID != ""):
		return fail("INVALID_ARGUMENT", "view -row-limit applies only to -environment with a browse -pattern", 2)
	case *root != strings.TrimSpace(*root) ||
		*applicationID != strings.TrimSpace(*applicationID) ||
		*patternID != strings.TrimSpace(*patternID) ||
		*packageID != strings.TrimSpace(*packageID) ||
		*environmentID != strings.TrimSpace(*environmentID) ||
		*commandID != strings.TrimSpace(*commandID):
		return fail("INVALID_ARGUMENT", "view flags must not carry surrounding whitespace", 2)
	}
	if *execute && *format != "text" && *format != "json" {
		return fail("INVALID_ARGUMENT", "view -execute supports -format text or json", 2)
	}
	if !slices.Contains(viewFormats, *format) {
		// Name only the values this invocation's shape accepts: the shapes below
		// narrow -format further, and naming the wide set here told a caller that
		// html/print/xlsx/pdf worked for a shape that refuses them (#7043).
		return fail("INVALID_ARGUMENT",
			"view -format must be one of "+strings.Join(viewFormatsForShape(*patternID, *packageID, *commandID, *environmentID, *execute), ", "), 2)
	}
	// -report-template-place is an option of the declared XLSX template's fill:
	// only the workbook medium has a fixed area whose convention it names, so
	// accepting it with another format would silently drop it. The explicit set
	// is watched because the default right is a value the flag also takes.
	placeGiven := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "report-template-place" {
			placeGiven = true
		}
	})
	if placeGiven && *format != reportmedia.FormatXLSX {
		return fail("INVALID_ARGUMENT", "view -report-template-place requires -format xlsx", 2)
	}
	if placeGiven && *reportTemplatePlace != string(reportmedia.PlaceRight) && *reportTemplatePlace != string(reportmedia.PlaceBelow) {
		return fail("INVALID_ARGUMENT", fmt.Sprintf("view -report-template-place must be right or below, not %q", *reportTemplatePlace), 2)
	}

	// Both static and read-backed previews use the same PDF layout options.
	// Refuse inapplicable options before loading or reading the Workspace.
	if *reportBook && *format != "pdf" {
		return fail("INVALID_ARGUMENT", "view -report-book requires -format pdf", 2)
	}
	layout := reportmedia.LayoutOptions{Book: *reportBook}
	if *reportFont != "" {
		if *format != "pdf" {
			return fail("INVALID_ARGUMENT", "view -report-font requires -format pdf", 2)
		}
		// Use only the file explicitly named by the caller.
		fontBytes, err := os.ReadFile(*reportFont)
		if err != nil {
			return fail("INVALID_ARGUMENT", "view -report-font: "+err.Error(), 2)
		}
		if len(fontBytes) == 0 {
			return fail("INVALID_ARGUMENT", "view -report-font: font file is empty", 2)
		}
		layout.Font = fontBytes
	}

	loaded, err := workspace.Load(*root)
	if err != nil {
		return fail("WORKSPACE_LOAD_FAILED", err.Error(), 2)
	}
	// Every view shape is a read of this Workspace, so the identity belongs on
	// the report next to the fingerprints (#3455).
	report.Workspace = workspaceIdentityPointer(loaded)
	if *format == "json" {
		// The JSON projection reports the same read-only observations the other
		// read commands report (#3345). `result.semanticFingerprint` stays as it
		// is: it covers only the namespaces this Application uses, so it is a
		// narrower value, not a different name for worldFingerprint.
		//
		// A Workspace whose Source Index cannot be built keeps returning the
		// view: the projection is of the loaded World, and refusing here would
		// make `view` fail where it previously succeeded. The two fields are
		// omitted in that case rather than filled with a value the call did not
		// observe.
		if idx, indexErr := workspace.BuildSourceIndex(*root, loaded); indexErr == nil {
			if worldFP, sourceFP, fingerprintErr := operations.WorkspaceProjectionFingerprints(loaded.World, idx); fingerprintErr == nil {
				report.WorldFingerprint = worldFP
				report.SourceIndexFingerprint = sourceFP
			}
		}
	}
	if *patternID == "" && *packageID == "" && *commandID == "" {
		if *format != "text" && *format != "json" {
			return fail("INVALID_ARGUMENT", "view -application supports -format text or json", 2)
		}
		view, err := applicationview.BuildApplication(loaded.World, core.CanonicalID(*applicationID))
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		report.OK = true
		report.Result = view
		if *format == "json" {
			return writeViewReport(out, report, 0)
		}
		return writeApplicationText(out, view)
	}
	if *packageID != "" {
		if *format != "text" && *format != "json" {
			return fail("INVALID_ARGUMENT", "view -package supports -format text or json", 2)
		}
		if *commandID != "" {
			return fail("INVALID_ARGUMENT", "view -package does not accept -command", 2)
		}
		view, err := applicationview.BuildPackage(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*packageID))
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		report.OK = true
		report.Result = view
		if *format == "json" {
			return writeViewReport(out, report, 0)
		}
		return writePackageText(out, view)
	}
	if *referenceStore && !*execute {
		// The flag changes what an execution does, so asking for it without an
		// execution is an argument problem, not a run that quietly ignores it.
		// The check sits before the per-mode branches: the flag is not a view
		// option, so no mode may accept it and drop it.
		return fail("INVALID_ARGUMENT", newArgumentError("view requires -execute with -reference-store").Error(), 2)
	}
	if *postgresStore && !*execute {
		return fail("INVALID_ARGUMENT", newArgumentError("view requires -execute with -postgres-store").Error(), 2)
	}
	if *postgresStore && *referenceStore {
		// Two stores would mean two answers to "where did the change go". The
		// caller chooses one, so the CLI refuses rather than picking one.
		return fail("INVALID_ARGUMENT", newArgumentError("view accepts one of -reference-store and -postgres-store").Error(), 2)
	}
	if *commandID != "" {
		if *format != "text" && *format != "json" {
			return fail("INVALID_ARGUMENT", "view -command supports -format text or json", 2)
		}
		values, err := parseInputPairs(inputPairs)
		if err != nil {
			return fail("INVALID_ARGUMENT", err.Error(), 2)
		}
		plan, err := applicationview.BuildCommandPlan(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID), core.CanonicalID(*commandID), values)
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		if unknown := unknownViewInputs(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID), plan, values); len(unknown) > 0 {
			return fail("INVALID_COMMAND_INPUT", fmt.Sprintf("%s is not an input of %s, a read value, or an attribute a hook of %s reads: %s", "-input", *commandID, *patternID, strings.Join(unknown, ", ")), 1)
		}
		if *execute {
			// A declared hook runs before the command when the reference run
			// can reach it: a before-change phase whose declared reads the
			// caller supplied. Everything else is reported as skipped or not
			// evaluated with a reason, so a phase that did not run never reads
			// as a phase that passed.
			// A run that applies its change consults the before-* phases first, then
			// applies, then consults the after-* phases: the change belongs between
			// the halves, and one pass has no point in between. A reference run keeps
			// the single pass, because it has no change to sit there.
			var hookReport *cliHookReport
			var hookErr error
			if !*referenceStore {
				hookReport, hookErr = runDeclaredHooks(context.Background(), loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID), values)
			} else {
				hookReport, hookErr = runDeclaredHooksHalf(context.Background(), loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID), values, hook.ReferenceRule{}, hook.ReferenceReach{}, hookHalfBefore)
			}
			if hookErr != nil {
				if hookReport != nil {
					run := referenceCommandRun{
						SchemaVersion: applicationview.SchemaVersion,
						Mode:          "reference",
						Plan:          plan,
						Hooks:         hookReport,
					}
					report.OK = false
					report.Result = run
					if *format == "json" {
						return writeViewReport(out, report, 1)
					}
					return writeReferenceRunText(out, run)
				}
				return fail("COMMAND_FAILED", hookErr.Error(), 1)
			}
			// The store is created per run and dropped at the end. It makes the change
			// something the after-* phases can be consulted about; it is not
			// persistence, and the response says so.
			referenceStoreInstance := command.NewMemoryStore()
			var storeSnapshot command.StoreSnapshot
			var executor command.Executor = command.ReferenceExecutor{World: loaded.World}
			var postgresStoreInstance *saveunit.PostgresStore
			if *referenceStore {
				executor = command.ReferenceDataExecutor{World: loaded.World, Store: referenceStoreInstance}
			}
			if *postgresStore {
				// The real database is named by an environment variable, never by
				// an argument, so the connection string does not end up in a
				// process list or a shell history.
				dsn := os.Getenv("TEI_COMMAND_STORE_PG_DSN")
				if dsn == "" {
					return fail("INVALID_ARGUMENT", "TEI_COMMAND_STORE_PG_DSN must be set to use -postgres-store", 2)
				}
				db, err := sql.Open("pgx", dsn)
				if err != nil {
					return fail("COMMAND_FAILED", err.Error(), 1)
				}
				defer db.Close()
				mappings, err := command.PostgresMappingsFromWorld(loaded.World)
				if err != nil {
					return fail("COMMAND_FAILED", err.Error(), 1)
				}
				store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
				if err != nil {
					return fail("COMMAND_FAILED", err.Error(), 1)
				}
				postgresStoreInstance = store
				executor = command.PostgresDataExecutor{World: loaded.World, Store: store}
			}
			invoker := command.Invoker{
				Authorizer: command.ReferenceAuthorizer{},
				World:      loaded.World,
				Executor:   executor,
				UnitOfWork: &command.MemoryUnitOfWork{},
			}
			if *postgresStore {
				// The response must say "persisted" only when a read saw the
				// row, so the real-database path observes the stored resource
				// after the commit. Without this the CLI would report a durable
				// write as "not-applicable persistence", which is false.
				invoker.DurableStore = true
				invoker.PersistenceObserver = command.PostgresPersistenceObserver{
					World: loaded.World,
					Store: postgresStoreInstance,
				}
			}
			if len(allowedCapabilities) > 0 {
				authorizer := make(command.AllowListAuthorizer, 0, len(allowedCapabilities))
				for _, capability := range allowedCapabilities {
					authorizer = append(authorizer, core.CanonicalID(capability))
				}
				invoker.Authorizer = authorizer
			}
			if *periodStateFile != "" {
				states, err := periodstate.File{Path: *periodStateFile}.PeriodStates(context.Background(), *applicationID)
				if err != nil {
					return fail("PERIOD_STATE_LOAD_FAILED", err.Error(), 2)
				}
				invoker.Periods = command.NewMapPeriodState(states)
			}
			recorder := &command.MemoryRecorder{}
			invoker.Recorder = recorder
			request := command.Request{
				Application: core.CanonicalID(*applicationID),
				Pattern:     core.CanonicalID(*patternID),
				Capability:  core.CanonicalID(*commandID),
				Inputs:      values,
			}
			var result command.Result
			if *lifecycleState != "" {
				store, openErr := lifecyclesqlite.Open(*lifecycleState)
				if openErr != nil {
					return fail("LIFECYCLE_STATE_FAILED", openErr.Error(), 1)
				}
				defer store.Close()
				tracked := command.LifecycleInvoker{Invoker: invoker, Lifecycle: store}
				result, err = tracked.Invoke(context.Background(), request, command.DispatchOptions{
					CommandID:  *lifecycleCommand,
					Owner:      *lifecycleOwner,
					Generation: *lifecycleGeneration,
					// Recovering from an unknown outcome is an operator decision: it
					// needs a new owner and a larger generation, and the boundary
					// refuses a command that is not unknown. The invoker performs the
					// takeover instead of a dispatch, so the attempt is recorded once.
					Takeover: *lifecycleTakeover,
				})
			} else {
				result, err = invoker.Invoke(context.Background(), request)
			}
			if err != nil {
				// A reference refusal is a business answer, not an execution
				// fault: name the outcome so a caller can branch on it.
				if outcome, ok := command.FailureOutcome(err); ok {
					return failWithFailure(err, "COMMAND_REFUSED", outcome+": "+err.Error(), 1)
				}
				if code, message, ok := commandFailure(err); ok {
					return failWithFailure(err, code, message, 1)
				}
				return failWithFailure(err, "COMMAND_FAILED", err.Error(), 1)
			}
			if *referenceStore {
				// The change is applied, so the after-* phases have a point to run at.
				// Their report is joined with the before-* one so the printed run shows
				// both halves.
				storeSnapshot = referenceStoreInstance.Snapshot()
				storeSnapshot = referenceStoreInstance.Snapshot()
				var reverted bool
				var afterErr error
				hookReport, reverted, afterErr = runAfterHalfRevertingOnRefusal(context.Background(), loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID), values, hook.ReferenceRule{}, referenceStoreInstance, storeSnapshot, hookReport)
				if afterErr != nil {
					run := referenceCommandRun{
						SchemaVersion:  applicationview.SchemaVersion,
						Mode:           "reference",
						Plan:           plan,
						Hooks:          hookReport,
						EffectReverted: reverted,
					}
					report.OK = false
					report.Result = run
					if *format == "json" {
						return writeViewReport(out, report, 1)
					}
					return writeReferenceRunText(out, run)
				}
			}
			if *operationLogFile != "" {
				encoded, encodeErr := json.MarshalIndent(recorder.Records, "", "  ")
				if encodeErr != nil {
					return fail("OPERATION_LOG_WRITE_FAILED", encodeErr.Error(), 1)
				}
				if writeErr := os.WriteFile(*operationLogFile, append(encoded, '\n'), 0o600); writeErr != nil {
					return fail("OPERATION_LOG_WRITE_FAILED", writeErr.Error(), 1)
				}
			}
			var differences []command.Difference
			var reportedEffectMissing bool
			// Only a declared effect gives the check something to compare. For
			// a command without one, an empty record list is "nothing to check",
			// not "the executor could not say".
			appliedUnobserved := plan.Effect != nil
			if len(recorder.Records) > 0 {
				last := recorder.Records[len(recorder.Records)-1]
				differences = last.Differences
				appliedUnobserved = last.AppliedUnobserved
				reportedEffectMissing = last.ReportedEffectMissing
			}
			run := referenceCommandRun{
				SchemaVersion:         applicationview.SchemaVersion,
				Mode:                  "reference",
				Plan:                  plan,
				Outcome:               result.Outcome,
				OutcomeUndetermined:   result.OutcomeUndetermined,
				Effect:                result.Effect,
				Committed:             true,
				Persisted:             result.Persistence == command.PersistenceResourceObserved,
				Persistence:           string(result.Persistence),
				Durability:            "none",
				Differences:           differences,
				AppliedUnobserved:     appliedUnobserved,
				ReportedEffectMissing: reportedEffectMissing,
				AuthorizationMode:     string(result.AuthorizationMode),
				Hooks:                 hookReport,
			}
			report.OK = true
			report.Result = run
			if *format == "json" {
				return writeViewReport(out, report, 0)
			}
			return writeReferenceRunText(out, run)
		}
		report.OK = true
		report.Result = plan
		if *format == "json" {
			return writeViewReport(out, report, 0)
		}
		return writeCommandPlanText(out, plan)
	}
	// This is the first product CLI read of the existing header-detail Contract
	// Query. No query, mapping, or validation is reconstructed in this entry.
	if *environmentID != "" {
		// The runtime read is text, json, or html. print stays out: a browser
		// page is what plan/NOW.md's road item 2 asks for, and printing the
		// same page is a separate decision. html is accepted by the general
		// format gate above for the static views, so this mode must refuse what
		// it does not render instead of falling through to text (#5396).
		// The runtime read answers text, json and html. It also feeds the two
		// media, because the read result is what the medium document needs: the
		// values, with the three states the read decided. print stays out 驕ｯ・ｶ郢晢ｽｻa
		// printed page of the same read is a separate decision (#5846).
		if !slices.Contains(viewFormatsForShape(*patternID, *packageID, *commandID, *environmentID, *execute), *format) {
			return fail("INVALID_ARGUMENT",
				fmt.Sprintf("view -environment supports -format text, json, html, xlsx, or pdf, not %q", *format), 2)
		}
		values, err := parseInputPairs(inputPairs)
		if err != nil {
			return fail("INVALID_ARGUMENT", err.Error(), 2)
		}
		// The Pattern decides which real-database read this is. A browse
		// Pattern is read as the rows one Application Query selected, and a
		// header-detail Pattern as the detail rows of one header record. The
		// two report different coverage and answer different rules, so the
		// kind is resolved first and never guessed from a failure.
		kind, err := applicationview.PatternKind(
			loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID),
		)
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		if kind == application.PatternReference {
			if *format != "text" && *format != "json" {
				return fail("INVALID_ARGUMENT",
					fmt.Sprintf("view -environment on a reference Pattern supports -format text or json, not %q", *format), 2)
			}
			read, err := readReferenceRows(
				loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID),
				core.CanonicalID(*environmentID), values,
			)
			if errors.Is(err, errViewEnvironmentInput) {
				return fail("INVALID_ARGUMENT", err.Error(), 2)
			}
			if err != nil {
				if viewReadFailureCode(err) == "VIEW_EXECUTION_FAILED" {
					report.Coverage = "unestablished"
				}
				return fail(viewReadFailureCode(err), err.Error(), envelopeExitCode(viewReadFailureCode(err)))
			}
			report.OK = true
			report.Result = read
			if *format == "json" {
				return writeViewReport(out, report, 0)
			}
			return writeReferenceReadText(out, read)
		}
		if order, _ := lookupOutputs(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID)); len(order) > 0 {
			if *format != "text" && *format != "json" && *format != "html" {
				return fail("INVALID_ARGUMENT",
					fmt.Sprintf("view -environment on a record Pattern supports -format text, json or html, not %q", *format), 2)
			}
			var typed map[string]string
			if *format == "html" {
				// The page is drawn again with what the user typed; the other formats answer the key only.
				values, typed = splitTypedItems(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID), values)
			}
			proposal, err := readLookupProposal(
				loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID),
				core.CanonicalID(*environmentID), values, *format == "html",
			)
			if errors.Is(err, errViewEnvironmentInput) {
				return fail("INVALID_ARGUMENT", err.Error(), 2)
			}
			if err != nil {
				if viewReadFailureCode(err) == "VIEW_EXECUTION_FAILED" {
					report.Coverage = "unestablished"
				}
				return fail(viewReadFailureCode(err), err.Error(), envelopeExitCode(viewReadFailureCode(err)))
			}
			if *format == "html" {
				code, err := writeLookupProposalHTML(out, loaded.World, proposal, values, typed)
				if code == 1 {
					return fail("VIEW_EXECUTION_FAILED", err.Error(), 2)
				}
				return code, err
			}
			report.OK = true
			report.Result = proposal
			if *format == "json" {
				return writeViewReport(out, report, 0)
			}
			return writeLookupProposalText(out, proposal)
		}
		if kind == application.PatternBrowse {
			browse, err := readBrowseRows(
				loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID),
				core.CanonicalID(*environmentID), values,
				*rowLimit,
				// The Workspace's choice is carried unchanged; the read resolves
				// it to what this binary carries before any row is read.
				scenarioImplementationSelections(loaded.OperatorImplementations),
			)
			if errors.Is(err, errViewEnvironmentInput) {
				return fail("INVALID_ARGUMENT", err.Error(), 2)
			}
			if err != nil {
				report.Coverage = "unestablished"
				return fail("VIEW_EXECUTION_FAILED", err.Error(), 2)
			}
			report.OK = true
			report.Result = browse
			if *format == "json" {
				return writeViewReport(out, report, 0)
			}
			if *format == "html" {
				return writeBrowseReadHTML(out, browse)
			}
			if isDocumentFormat(*format) {
				document, err := browseDocumentOf(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID), readRowsFromBrowse(browse))
				if err != nil {
					return fail("VIEW_FAILED", err.Error(), 1)
				}
				document, err = applyDeclaredTemplate(*root, loaded, document)
				if err != nil {
					return fail("VIEW_FAILED", err.Error(), 1)
				}
				return writeReadMedium(out, document, *root, *format, layout, *reportIssuedAt, reportmedia.XLSXTemplatePlace(*reportTemplatePlace))
			}
			// The text writer returns a byte count, not an exit status.
			if _, err := writeBrowseReadText(out, browse); err != nil {
				return 2, err
			}
			return 0, nil
		}
		result, err := readEnvironmentRowsWithDecisionTables(
			loaded, core.CanonicalID(*applicationID), core.CanonicalID(*patternID),
			core.CanonicalID(*environmentID), values,
			// The Workspace's choice is carried unchanged; the read resolves it
			// to what this binary carries before any row is read.
			scenarioImplementationSelections(loaded.OperatorImplementations),
			(*validationread.Detail).Decide,
		)
		if errors.Is(err, errViewEnvironmentInput) {
			return fail("INVALID_ARGUMENT", err.Error(), 2)
		}
		if err != nil {
			report.Coverage = "unestablished"
			return fail("VIEW_EXECUTION_FAILED", err.Error(), 2)
		}
		report.OK = true
		report.Result = result
		if *format == "json" {
			return writeViewReport(out, report, 0)
		}
		if *format == "html" {
			return writeDestinationReadHTML(out, result)
		}
		if isDocumentFormat(*format) {
			document, err := headerDetailDocumentOf(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID), readRowsFromDestination(result))
			if err != nil {
				return fail("VIEW_FAILED", err.Error(), 1)
			}
			document, err = applyDeclaredTemplate(*root, loaded, document)
			if err != nil {
				return fail("VIEW_FAILED", err.Error(), 1)
			}
			return writeReadMedium(out, document, *root, *format, layout, *reportIssuedAt, reportmedia.XLSXTemplatePlace(*reportTemplatePlace))
		}
		return writeDestinationReadText(out, result)
	}
	kind, err := applicationview.PatternKind(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID))
	if err != nil {
		return fail("VIEW_FAILED", err.Error(), 1)
	}
	var result any
	switch kind {
	case application.PatternRecord:
		view, err := applicationview.Build(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID))
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		result = view
	case application.PatternHeaderDetail:
		view, err := applicationview.BuildHeaderDetail(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID))
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		result = view
	case application.PatternBrowse:
		view, err := applicationview.BuildBrowse(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID))
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		result = view
	case application.PatternCommand:
		if isDocumentFormat(*format) || *format == "html" || *format == "print" {
			return fail("INVALID_ARGUMENT", "view -format html/print/xlsx/pdf does not support command patterns", 2)
		}
		view, err := applicationview.BuildCommandPattern(loaded.World, core.CanonicalID(*applicationID), core.CanonicalID(*patternID))
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		result = view
	default:
		return fail("VIEW_UNSUPPORTED", fmt.Sprintf("view does not support pattern kind %s", kind), 1)
	}
	if isDocumentFormat(*format) {
		// The medium renderers work from the neutral document the adapters
		// derive from these same views, so a workbook or a PDF cannot hold a
		// value the HTML/print surfaces do not. The refusal below names the
		// medium, not the view: today the PDF writer carries only the standard
		// faces, so Japanese text is refused rather than replaced.
		//
		// The render runs before report.OK is set. A successful envelope that
		// also carries an error is not a shape any caller can branch on, and a
		// reader that trusted OK would take a refused render for a produced
		// file (#6652-adjacent).
		document, err := viewDocument(result)
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		document, err = applyDeclaredTemplate(*root, loaded, document)
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		// The template check runs before the render: a required field the
		// document does not carry would print as missing, and a reader could not
		// tell a business gap from a forgotten fetch. The check names the fields
		// instead, and the caller decides whether to render anyway.
		//
		// The check runs only when the asset's semantics can actually be read.
		// A missing asset, or one whose bytes cannot be read here, is not a
		// licence question: the semantics are an extra statement about the
		// layout, and their absence stops nothing.
		if document.Source.Template != nil && !document.Source.Template.Missing {
			assetPath := filepath.Join(*root, document.Source.Template.Path)
			content, err := os.ReadFile(assetPath)
			if err == nil {
				semantics, err := reportmedia.TemplateSemanticsOf(*document.Source.Template, content)
				if err == nil {
					check := reportmedia.CheckTemplate(document, semantics)
					if !check.OK() {
						return fail("VIEW_FAILED",
							"the template requires "+strings.Join(check.Missing, ", ")+
								" which the report does not carry", 1)
					}
				}
			}
		}
		var rendered reportmedia.Rendered
		handled := false
		if *format == reportmedia.FormatXLSX {
			var filled []byte
			filled, handled, err = renderXLSXIntoDeclaredTemplate(document, *root, reportmedia.XLSXTemplatePlace(*reportTemplatePlace))
			if handled && err != nil {
				return fail("VIEW_FAILED", err.Error(), 1)
			}
			if handled {
				rendered = reportmedia.Rendered{Bytes: filled, MediaType: reportmedia.MediaTypeXLSX, Format: reportmedia.FormatXLSX}
			}
		}
		if !handled {
			rendered, err = reportmedia.RenderWithOptions(context.Background(), document, *format, layout, reportmedia.DefaultMaxBytes)
		}
		// The three refusals name different fixes: an unusable font file, a
		// character the face does not carry, and anything else.
		switch {
		case errors.Is(err, reportmedia.ErrUnsupportedFont):
			return failWithFailure(err, "VIEW_MEDIUM_UNSUPPORTED_FONT",
				"view -format "+*format+" "+err.Error(), 1)
		case errors.Is(err, reportmedia.ErrUnsupportedCharacter):
			return failWithFailure(err, "VIEW_MEDIUM_UNSUPPORTED_TEXT",
				"view -format "+*format+" "+err.Error(), 1)
		case err != nil:
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		// Success writes the bytes and nothing else. The JSON envelope is the
		// contract of the JSON form and of failures; a medium that also wrapped
		// its bytes in one envelope would not be a file a reader can open.
		content := rendered.Bytes
		if *reportIssuedAt != "" {
			issuance, err := reportmedia.NewIssuance(
				reportmedia.IssuanceInitial,
				document.Source.Pattern,
				*format,
				content,
				*reportIssuedAt,
				nil,
			)
			if err != nil {
				return fail("VIEW_FAILED", err.Error(), 1)
			}
			content = append(issuanceEnvelope(issuance, rendered.Face), content...)
		}
		if _, err := out.Write(content); err != nil {
			return 2, err
		}
		return 0, nil
	}
	report.OK = true
	report.Result = result
	switch *format {
	case "json":
		return writeViewReport(out, report, 0)
	case "html", "print":
		var html string
		switch value := result.(type) {
		case applicationview.View:
			if *format == "print" {
				html, err = applicationview.RenderPrintHTML(value)
			} else {
				html, err = applicationview.RenderHTML(value)
			}
		case applicationview.HeaderDetailView:
			if *format == "print" {
				html, err = applicationview.RenderHeaderDetailPrintHTML(value)
			} else {
				html, err = applicationview.RenderHeaderDetailHTML(value)
			}
		case applicationview.BrowseView:
			if *format == "print" {
				html, err = applicationview.RenderBrowsePrintHTML(value)
			} else {
				html, err = applicationview.RenderBrowseHTML(value)
			}
		}
		if err != nil {
			return fail("VIEW_FAILED", err.Error(), 1)
		}
		if _, err := fmt.Fprint(out, html); err != nil {
			return 2, err
		}
		return 0, nil
	default:
		switch value := result.(type) {
		case applicationview.View:
			return writeViewText(out, value)
		case applicationview.HeaderDetailView:
			return writeHeaderDetailText(out, value)
		case applicationview.BrowseView:
			return writeBrowseText(out, value)
		case applicationview.CommandPatternView:
			return writeCommandPatternText(out, value)
		}
		return 2, fmt.Errorf("unhandled view result %T", result)
	}
}

// writeDestinationReadText renders a `view -environment` read for a person:
// one block per observed row, with every rule answer for that row, then the
// relation-level answers. It prints the same decisions the JSON carries and
// never invents a value the query did not return.
func writeDestinationReadText(out io.Writer, read destinationRead) (int, error) {
	if _, err := fmt.Fprintf(out, "application %s\n", read.Application); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "pattern %s\n", read.Pattern); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "environment %s\n", read.Environment); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "relation %s\n", read.Relation); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "coverage %s\n", read.Coverage); err != nil {
		return 2, err
	}
	// Coverage is a verdict, and a reader of the text form has no JSON to look
	// in for the ground of it. Measured before this was printed: `coverage
	// partial` appeared alone, while the same read's JSON carried the reason
	// the qualification stopped at, so a reader could not tell an undeclared
	// binding from a Query the read could not confirm. A reason is printed when
	// there is one, and the basis when coverage was confirmed.
	if read.CoverageReason != "" {
		if _, err := fmt.Fprintf(out, "coverageReason %s\n", read.CoverageReason); err != nil {
			return 2, err
		}
	}
	if read.CoverageBasis != "" {
		if _, err := fmt.Fprintf(out, "coverageBasis %s\n", read.CoverageBasis); err != nil {
			return 2, err
		}
	}
	// The declaration is the binding's statement, not an observation. It is
	// printed as stated, with whether this read confirmed it, so a reader of the
	// text form cannot mistake the statement for measured coverage. An
	// undeclared binding prints nothing, which stays distinguishable from
	// "declared but unconfirmed".
	if read.Declaration != nil {
		// A binding that states both "every row" and "only some rows" is
		// self-contradictory. The static validator rejects it, but the view path
		// runs no validator, so this renderer must not pick one side and hide
		// the other: printing only the relation would read as a clean
		// declaration when the binding actually contradicts itself.
		var declared string
		switch {
		case read.Declaration.CoversRelation != "" && read.Declaration.CoversSome:
			declared = "covers " + string(read.Declaration.CoversRelation) + " and covers some (contradictory)"
		case read.Declaration.CoversRelation != "":
			declared = "covers " + string(read.Declaration.CoversRelation)
		default:
			declared = "covers some"
		}
		checked := "unchecked"
		if read.Declaration.Checked {
			checked = "checked"
		}
		if _, err := fmt.Fprintf(out, "declaration %s (%s)\n", declared, checked); err != nil {
			return 2, err
		}
	}
	if len(read.KeyAttributes) > 0 {
		keys := make([]string, 0, len(read.KeyAttributes))
		for _, key := range read.KeyAttributes {
			keys = append(keys, string(key))
		}
		if _, err := fmt.Fprintf(out, "key %s\n", strings.Join(keys, ", ")); err != nil {
			return 2, err
		}
	}
	// The rows the read returned are the one source of truth for the count; the
	// JSON states the same number as result.rowCount, so a caller that reads
	// either one is told the same thing.
	if _, err := fmt.Fprintf(out, "rows %d\n", len(read.Rows)); err != nil {
		return 2, err
	}
	// A read that returned no row at all is worth naming: a first run whose
	// database never received the seed reaches this line with 0 rows, and the
	// rules it prints afterwards are about an empty relation rather than about
	// rows the caller expected to see.
	if len(read.Rows) == 0 {
		if _, err := fmt.Fprintln(out, "note this read returned no row; if you expected rows, check that the database received the seed and that the -input value names a row that exists"); err != nil {
			return 2, err
		}
	}
	for _, row := range read.Rows {
		if _, err := fmt.Fprintf(out, "row %s\n", row.Key); err != nil {
			return 2, err
		}
		// A rule that is only undecided for this row lives in PerRowUndecided,
		// not in PerRow, so both maps must contribute to the printed set.
		seen := make(map[string]bool, len(read.PerRow[row.Key])+len(read.PerRowUndecided[row.Key]))
		rules := make([]string, 0, len(read.PerRow[row.Key])+len(read.PerRowUndecided[row.Key]))
		for rule := range read.PerRow[row.Key] {
			if !seen[string(rule)] {
				seen[string(rule)] = true
				rules = append(rules, string(rule))
			}
		}
		for rule := range read.PerRowUndecided[row.Key] {
			if !seen[string(rule)] {
				seen[string(rule)] = true
				rules = append(rules, string(rule))
			}
		}
		sort.Strings(rules)
		for _, rule := range rules {
			answer := read.PerRow[row.Key][rule]
			reason := read.PerRowUndecided[row.Key][rule]
			if answer == "" && reason != "" {
				// The rule is recorded only as undecided for this row; the
				// reason is what makes it undecided, so name it as such.
				answer = "undecided"
			}
			line := fmt.Sprintf("  %s %s", rule, answer)
			if reason != "" {
				line += " (" + reason + ")"
			}
			if _, err := fmt.Fprintf(out, "%s\n", line); err != nil {
				return 2, err
			}
		}
	}
	relSeen := make(map[string]bool, len(read.PerRelation)+len(read.PerRelationUndecided))
	relationRules := make([]string, 0, len(read.PerRelation)+len(read.PerRelationUndecided))
	for rule := range read.PerRelation {
		if !relSeen[string(rule)] {
			relSeen[string(rule)] = true
			relationRules = append(relationRules, string(rule))
		}
	}
	for rule := range read.PerRelationUndecided {
		if !relSeen[string(rule)] {
			relSeen[string(rule)] = true
			relationRules = append(relationRules, string(rule))
		}
	}
	sort.Strings(relationRules)
	for _, rule := range relationRules {
		answer := read.PerRelation[rule]
		reason := read.PerRelationUndecided[rule]
		if answer == "" && reason != "" {
			answer = "undecided"
		}
		line := fmt.Sprintf("%s %s", rule, answer)
		if reason != "" {
			line += " (" + reason + ")"
		}
		if _, err := fmt.Fprintf(out, "%s\n", line); err != nil {
			return 2, err
		}
	}
	notAsked := make([]string, 0, len(read.NotAsked))
	for rule := range read.NotAsked {
		notAsked = append(notAsked, rule)
	}
	sort.Strings(notAsked)
	for _, rule := range notAsked {
		if _, err := fmt.Fprintf(out, "%s not-asked (%s)\n", rule, read.NotAsked[rule]); err != nil {
			return 2, err
		}
	}
	// A decision table this read did not apply is stated, with the reason a
	// reader can act on. The skip itself is not a failure; saying nothing would
	// read as "this decision agreed with the rows" (§84).
	notApplied := make([]destinationDecisionNotApplied, 0, len(read.DecisionNotApplied))
	notApplied = append(notApplied, read.DecisionNotApplied...)
	sort.Slice(notApplied, func(i, j int) bool { return notApplied[i].Operator < notApplied[j].Operator })
	for _, table := range notApplied {
		if _, err := fmt.Fprintf(out, "decision %s not-applied (%s)\n", table.Operator, table.Reason); err != nil {
			return 2, err
		}
	}
	return 0, nil
}

// viewFormatsForShape returns the -format values the selected view shape accepts.
// The shapes are the same ones the branches below enforce, so naming the set here
// cannot drift from what those branches do: a shape that accepts only text and
// json says so, and a shape that accepts the wide set says that.
func viewFormatsForShape(patternID, packageID, commandID, environmentID string, execute bool) []string {
	narrow := []string{"text", "json"}
	switch {
	case execute:
		return narrow
	case environmentID != "" && patternID != "" && packageID == "" && commandID == "":
		// The read-backed view also renders XLSX and PDF; print is static only.
		return []string{"text", "json", "html", "xlsx", "pdf"}
	case patternID == "" && packageID == "" && commandID == "":
		// -application alone is a text or json projection.
		return narrow
	case packageID != "" || commandID != "":
		return narrow
	default:
		// A record, header-detail or browse view keeps the wide set.
		return viewFormats
	}
}

func writeViewReport(out io.Writer, report cliViewReport, exitCode int) (int, error) {
	encoder := json.NewEncoder(out)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(report); err != nil {
		return 2, err
	}
	return exitCode, nil
}

func writeViewText(out io.Writer, view applicationview.View) (int, error) {
	if _, err := fmt.Fprintf(out, "pattern %s (%s)\n", view.Pattern, view.Kind); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "data %s\n", view.Data); err != nil {
		return 2, err
	}
	if len(view.Packages) > 0 {
		packages := make([]string, 0, len(view.Packages))
		for _, pkg := range view.Packages {
			packages = append(packages, fmt.Sprintf("%s ^%s", pkg.ID, pkg.Version))
		}
		if _, err := fmt.Fprintf(out, "packages: %s\n", strings.Join(packages, ", ")); err != nil {
			return 2, err
		}
	}
	if len(view.Items) == 0 {
		if _, err := fmt.Fprintln(out, "items: (none)"); err != nil {
			return 2, err
		}
	} else {
		if _, err := fmt.Fprintln(out, "items:"); err != nil {
			return 2, err
		}
		for i, item := range view.Items {
			line := fmt.Sprintf("  %d. %s : %s", i+1, item.Attribute, item.Type)
			if item.Lookup != nil {
				line += fmt.Sprintf(" lookup %s (%s) -> %s : %s",
					item.Lookup.Pattern, item.Lookup.Kind, item.Lookup.TargetAttribute, item.Lookup.TargetType)
				for _, output := range item.Lookup.Outputs {
					line += fmt.Sprintf(" output %s -> %s", output.SourceAttribute, output.Item)
				}
			}
			if _, err := fmt.Fprintln(out, line); err != nil {
				return 2, err
			}
		}
	}
	if len(view.Navigations) == 0 {
		if _, err := fmt.Fprintln(out, "navigations: (none)"); err != nil {
			return 2, err
		}
	} else {
		if _, err := fmt.Fprintln(out, "navigations:"); err != nil {
			return 2, err
		}
		for _, navigation := range view.Navigations {
			if _, err := fmt.Fprintf(out, "  - %s (%s) data=%s\n", navigation.From, navigation.Kind, navigation.Data); err != nil {
				return 2, err
			}
		}
	}
	if len(view.Unused) > 0 {
		if _, err := fmt.Fprintln(out, "unused:"); err != nil {
			return 2, err
		}
		for _, item := range view.Unused {
			if _, err := fmt.Fprintf(out, "  - %s (%s)\n", item.Label, item.Type); err != nil {
				return 2, err
			}
		}
	}
	if len(view.Hooks) > 0 {
		if _, err := fmt.Fprintln(out, "hooks:"); err != nil {
			return 2, err
		}
		for _, hook := range view.Hooks {
			line := fmt.Sprintf("  - %s", hook.Phase)
			// A declared scope is printed beside the phase; an absent one means the
			// pattern's own unit and is left implicit.
			if hook.Scope != "" {
				line += fmt.Sprintf(" scope %s", hook.Scope)
			}
			// The row source is printed beside the scope: a row-scoped hook without
			// one is a declaration whose supplier nobody named, and that is exactly
			// what a reader needs to see.
			if hook.Rows != nil {
				line += fmt.Sprintf(" rows from query %s", hook.Rows.Query)
			}
			if len(hook.Reads) > 0 {
				line += fmt.Sprintf(" reads %s", joinIDs(hook.Reads))
			}
			if len(hook.Uses) > 0 {
				line += fmt.Sprintf(" uses %s", joinIDs(hook.Uses))
			}
			if len(hook.Produces) > 0 {
				line += fmt.Sprintf(" produces %s", joinIDs(hook.Produces))
			}
			if hook.Failure != "" {
				line += fmt.Sprintf(" on-failure %s", hook.Failure)
			}
			if _, err := fmt.Fprintln(out, line); err != nil {
				return 2, err
			}
		}
	}
	if len(view.Commands) > 0 {
		if _, err := fmt.Fprintln(out, "commands:"); err != nil {
			return 2, err
		}
		for _, command := range view.Commands {
			if _, err := fmt.Fprintf(out, "  - %s (%s)\n", command.Label, command.Capability); err != nil {
				return 2, err
			}
			if len(command.Inputs) > 0 {
				inputs := make([]string, 0, len(command.Inputs))
				for _, input := range command.Inputs {
					inputs = append(inputs, fmt.Sprintf("%s (%s)%s", input.Name, input.Type, bindLabel(input.Label, input.Attribute)))
				}
				if _, err := fmt.Fprintf(out, "      髯ｷ闌ｨ・ｽ・･髯ｷ蟲ｨ繝ｻ %s\n", strings.Join(inputs, ", ")); err != nil {
					return 2, err
				}
			}
			if len(command.Outcomes) > 0 {
				outcomes := make([]string, 0, len(command.Outcomes))
				for _, outcome := range command.Outcomes {
					outcomes = append(outcomes, fmt.Sprintf("%s 驕ｶ鄙ｫ繝ｻ%s", outcome.Name, outcome.Payload))
				}
				if _, err := fmt.Fprintf(out, "      鬩搾ｽｨ陷井ｺ･・ｿ・ｰ: %s\n", strings.Join(outcomes, ", ")); err != nil {
					return 2, err
				}
			}
			if command.Effect != nil {
				if _, err := fmt.Fprintf(out, "      髯ｷ莨夲ｽｽ・ｹ髫ｴ・ｫ郢晢ｽｻ %s %s\n", command.Effect.Kind, command.Effect.Data); err != nil {
					return 2, err
				}
			}
		}
	}
	return 0, nil
}

func bindLabel(label string, attribute core.CanonicalID) string {
	if attribute == "" {
		return ""
	}
	return fmt.Sprintf(" 驕ｶ鄙ｫ繝ｻ%s", label)
}

func joinIDs(ids []core.CanonicalID) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, string(id))
	}
	return strings.Join(parts, ", ")
}

func writeHeaderDetailText(out io.Writer, view applicationview.HeaderDetailView) (int, error) {
	if _, err := fmt.Fprintf(out, "pattern %s (%s)\n", view.Pattern, view.Kind); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "relation %s 驕ｯ・ｶ郢晢ｽｻ%s -> %s\n", view.Relation, view.Header, view.Detail); err != nil {
		return 2, err
	}
	if len(view.Packages) > 0 {
		packages := make([]string, 0, len(view.Packages))
		for _, pkg := range view.Packages {
			packages = append(packages, fmt.Sprintf("%s ^%s", pkg.ID, pkg.Version))
		}
		if _, err := fmt.Fprintf(out, "packages: %s\n", strings.Join(packages, ", ")); err != nil {
			return 2, err
		}
	}
	for _, section := range []struct {
		label string
		items []applicationview.Item
	}{
		{"header", view.HeaderItems},
		{"detail", view.DetailColumns},
	} {
		if _, err := fmt.Fprintf(out, "%s:\n", section.label); err != nil {
			return 2, err
		}
		for i, item := range section.items {
			line := fmt.Sprintf("  %d. %s : %s", i+1, item.Label, item.Type)
			if len(item.Values) > 0 {
				line += fmt.Sprintf(" [%s]", strings.Join(item.Values, "|"))
			}
			if _, err := fmt.Fprintln(out, line); err != nil {
				return 2, err
			}
		}
	}
	if len(view.Aggregates) > 0 {
		if _, err := fmt.Fprintln(out, "aggregates:"); err != nil {
			return 2, err
		}
		for _, aggregate := range view.Aggregates {
			if _, err := fmt.Fprintf(out, "  - %s: %s %s (%s)\n", aggregate.Name, aggregate.Function, aggregate.Label, aggregate.Type); err != nil {
				return 2, err
			}
		}
	}
	return 0, nil
}

func writeBrowseText(out io.Writer, view applicationview.BrowseView) (int, error) {
	if _, err := fmt.Fprintf(out, "pattern %s (%s)\n", view.Pattern, view.Kind); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "data %s 驕ｯ・ｶ郢晢ｽｻquery %s\n", view.Data, view.Query); err != nil {
		return 2, err
	}
	if len(view.Packages) > 0 {
		packages := make([]string, 0, len(view.Packages))
		for _, pkg := range view.Packages {
			packages = append(packages, fmt.Sprintf("%s ^%s", pkg.ID, pkg.Version))
		}
		if _, err := fmt.Fprintf(out, "packages: %s\n", strings.Join(packages, ", ")); err != nil {
			return 2, err
		}
	}
	if view.SemanticFingerprint != "" {
		if _, err := fmt.Fprintf(out, "semantics: %s\n", view.SemanticFingerprint); err != nil {
			return 2, err
		}
	}
	if view.PageSize > 0 {
		if _, err := fmt.Fprintf(out, "page-size: %d\\n", view.PageSize); err != nil {
			return 2, err
		}
	}
	if len(view.Sorts) > 0 {
		if _, err := fmt.Fprintln(out, "sorts:"); err != nil {
			return 2, err
		}
		for _, sort := range view.Sorts {
			if _, err := fmt.Fprintf(out, "  - %s %s\\n", sort.Label, sort.Direction); err != nil {
				return 2, err
			}
		}
	}
	if len(view.Filters) > 0 {
		if _, err := fmt.Fprintln(out, "filters:"); err != nil {
			return 2, err
		}
		for _, filter := range view.Filters {
			if _, err := fmt.Fprintf(out, "  - %s: %s\n", filter.Label, strings.Join(filter.Operators, ", ")); err != nil {
				return 2, err
			}
		}
	}
	if _, err := fmt.Fprintln(out, "columns:"); err != nil {
		return 2, err
	}
	for i, column := range view.Columns {
		if _, err := fmt.Fprintf(out, "  %d. %s : %s\n", i+1, column.Label, column.Type); err != nil {
			return 2, err
		}
	}
	return 0, nil
}

type inputFlag []string

func (f *inputFlag) String() string { return strings.Join(*f, ",") }

func (f *inputFlag) Set(value string) error {
	*f = append(*f, value)
	return nil
}

func parseInputPairs(pairs inputFlag) (map[string]string, error) {
	values := map[string]string{}
	for _, pair := range pairs {
		name, value, ok := strings.Cut(pair, "=")
		if !ok || name == "" {
			return nil, fmt.Errorf("-input must be name=value")
		}
		if _, exists := values[name]; exists {
			return nil, fmt.Errorf("-input %s is given more than once", name)
		}
		values[name] = value
	}
	return values, nil
}

func writeApplicationText(out io.Writer, view applicationview.ApplicationView) (int, error) {
	if _, err := fmt.Fprintf(out, "application %s\n", view.Application); err != nil {
		return 2, err
	}
	for _, period := range view.Periods {
		if _, err := fmt.Fprintf(out, "period %s data %s states %s\n", period.ID, period.Data, strings.Join(period.States, ",")); err != nil {
			return 2, err
		}
		// A period that declares a calendar names the rule its boundary follows;
		// printing it beside the period keeps that visible without a default.
		if period.Calendar != "" {
			if _, err := fmt.Fprintf(out, "period %s calendar %s\n", period.ID, period.Calendar); err != nil {
				return 2, err
			}
		}
		// A closing day splits the month into two segments; printing it shows the
		// period is narrower than a month without the reader inferring a default.
		if period.ClosingDay != 0 {
			if _, err := fmt.Fprintf(out, "period %s closes on day %d\n", period.ID, period.ClosingDay); err != nil {
				return 2, err
			}
		}
		// The capabilities a close and a reopen must run are part of the period's
		// meaning, so they are printed beside it rather than left to the Command
		// plan alone.
		if period.CloseRequires != "" {
			if _, err := fmt.Fprintf(out, "period %s close-requires %s\n", period.ID, period.CloseRequires); err != nil {
				return 2, err
			}
		}
		if period.Correction != "" {
			if _, err := fmt.Fprintf(out, "period %s correction via %s\n", period.ID, period.Correction); err != nil {
				return 2, err
			}
		}
	}
	for _, use := range view.SemanticUses {
		if _, err := fmt.Fprintf(out, "uses %s\n", use); err != nil {
			return 2, err
		}
	}
	// Standard business Data is shown with the attributes its binder reads, so
	// a reader can see which Data the roles are on without opening the files.
	for _, ref := range view.StandardBusiness {
		if _, err := fmt.Fprintf(out, "standard-business %s %s (%s)\n", ref.Kind, ref.Data, strings.Join(canonicalIDs(ref.Attributes), " ")); err != nil {
			return 2, err
		}
	}
	for _, pattern := range view.Patterns {
		if _, err := fmt.Fprintf(out, "pattern %s (%s)\n", pattern.ID, pattern.Kind); err != nil {
			return 2, err
		}
	}
	for _, pkg := range view.Packages {
		if _, err := fmt.Fprintf(out, "package %s ^%s (bound: %t)\n", pkg.ID, pkg.Version, pkg.Bound); err != nil {
			return 2, err
		}
	}
	if _, err := fmt.Fprintf(out, "semantics %s\n", view.SemanticFingerprint); err != nil {
		return 2, err
	}
	return 0, nil
}

func canonicalIDs(ids []core.CanonicalID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, string(id))
	}
	return out
}

func writePackageText(out io.Writer, view applicationview.PackageView) (int, error) {
	if _, err := fmt.Fprintf(out, "package %s ^%s (bound: %t)\n", view.Package, view.Version, view.Bound); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "application %s\n", view.Application); err != nil {
		return 2, err
	}
	for _, member := range view.Members {
		if _, err := fmt.Fprintf(out, "member %s %s\n", member.Kind, member.Pattern); err != nil {
			return 2, err
		}
	}
	for _, requirement := range view.Requires {
		if _, err := fmt.Fprintf(out, "requires %s %s\n", requirement.Kind, requirement.ID); err != nil {
			return 2, err
		}
	}
	if view.Projection != "" {
		if _, err := fmt.Fprintf(out, "projection %s\n", view.Projection); err != nil {
			return 2, err
		}
	}
	if view.Conformance != "" {
		if _, err := fmt.Fprintf(out, "conformance %s\n", view.Conformance); err != nil {
			return 2, err
		}
	}
	return 0, nil
}

func writeCommandPatternText(out io.Writer, view applicationview.CommandPatternView) (int, error) {
	if _, err := fmt.Fprintf(out, "command %s (%s)\n", view.Capability, view.Label); err != nil {
		return 2, err
	}
	for _, input := range view.Inputs {
		if _, err := fmt.Fprintf(out, "input %s (%s)\n", input.Name, input.Type); err != nil {
			return 2, err
		}
	}
	for _, outcome := range view.Outcomes {
		if _, err := fmt.Fprintf(out, "outcome %s -> %s\n", outcome.Name, outcome.Payload); err != nil {
			return 2, err
		}
	}
	if view.Effect != nil {
		if _, err := fmt.Fprintf(out, "effect: %s %s\n", view.Effect.Kind, view.Effect.Data); err != nil {
			return 2, err
		}
	}
	return 0, nil
}

// writeHookReportText prints which declared hooks ran, which were skipped, and
// why. A skipped phase is printed with its reason so the absence of a phase is
// not read as a pass.
// writeProposalText prints the values a phase proposed, in attribute order so
// the same proposal always prints the same way.
func writeProposalText(out io.Writer, proposed hook.Produced) (int, error) {
	if len(proposed) == 0 {
		return 0, nil
	}
	attributes := make([]string, 0, len(proposed))
	for attribute := range proposed {
		attributes = append(attributes, string(attribute))
	}
	sort.Strings(attributes)
	for _, attribute := range attributes {
		if _, err := fmt.Fprintf(out, "    proposes %s = %s (candidate, not adopted)\n", attribute, proposed[core.CanonicalID(attribute)]); err != nil {
			return 2, err
		}
	}
	return 0, nil
}

func writeHookReportText(out io.Writer, report cliHookReport) (int, error) {
	if _, err := fmt.Fprintf(out, "hooks: %s (%d executed, %d warned, %d skipped)\n", report.Pattern, len(report.Executed), len(report.Warned), len(report.Skipped)); err != nil {
		return 2, err
	}
	for _, phase := range report.Executed {
		if _, err := fmt.Fprintf(out, "  hook %s: executed\n", phase); err != nil {
			return 2, err
		}
		// A proposal is a candidate value, not a settled one. Printing it beside
		// the phase keeps a reader from treating `executed` as "the hook changed
		// nothing" when it in fact proposed a value the command did not adopt.
		if code, err := writeProposalText(out, report.Proposed(phase)); err != nil {
			return code, err
		}
	}
	for _, phase := range report.Warned {
		if _, err := fmt.Fprintf(out, "  hook %s: warned (on-failure warn)\n", phase); err != nil {
			return 2, err
		}
	}
	for _, phase := range report.NotEvaluated {
		if _, err := fmt.Fprintf(out, "  hook %s: not evaluated (%s)\n", phase, report.Reasons[phase]); err != nil {
			return 2, err
		}
		// A declared `uses` that was never called is the difference between
		// "the hook passed" and "the hook's call did not happen". Print it.
		if uncalled := report.Uncalled[phase]; len(uncalled) > 0 {
			for _, capability := range uncalled {
				if _, err := fmt.Fprintf(out, "    uncalled %s\n", capability); err != nil {
					return 2, err
				}
			}
		}
	}
	for _, phase := range report.Skipped {
		if hookReportHolds(report.NotEvaluated, phase) {
			continue
		}
		if _, err := fmt.Fprintf(out, "  hook %s: skipped (%s)\n", phase, report.Reasons[phase]); err != nil {
			return 2, err
		}
	}
	if report.Refused != "" {
		if _, err := fmt.Fprintf(out, "  hook %s: refused", report.Refused); err != nil {
			return 2, err
		}
		if report.CommandOutcome != "" {
			// Name both: the hook's own outcome and the Command name it
			// corresponds to, so the correspondence is visible rather than
			// silently applied.
			if _, err := fmt.Fprintf(out, " (%s, command outcome %s)", report.Outcome, report.CommandOutcome); err != nil {
				return 2, err
			}
		} else if report.Outcome != "" {
			if _, err := fmt.Fprintf(out, " (%s)", report.Outcome); err != nil {
				return 2, err
			}
		}
		if _, err := fmt.Fprintln(out); err != nil {
			return 2, err
		}
	}
	return 0, nil
}

func writeReferenceRunText(out io.Writer, run referenceCommandRun) (int, error) {
	if _, err := fmt.Fprintln(out, "mode: reference (no durable effects)"); err != nil {
		return 2, err
	}
	if run.AuthorizationMode != "" {
		if _, err := fmt.Fprintf(out, "authorization: %s\n", run.AuthorizationMode); err != nil {
			return 2, err
		}
	}
	if code, err := writeCommandPlanText(out, run.Plan); err != nil {
		return code, err
	}
	if run.EffectReverted {
		// The change was applied and then put back. Say so where the run is
		// printed, so a reader never takes the reported state for a change that
		// survived the after-change phases.
		if _, err := fmt.Fprintln(out, "effect: reverted (an after-change phase refused after the effect was applied)"); err != nil {
			return 2, err
		}
	}
	if run.OutcomeUndetermined != "" {
		// An outcome nobody determined must not read as "the capability has no
		// outcome". Print the reason where the outcome would have been.
		if _, err := fmt.Fprintf(out, "outcome: not determined (%s)\n", run.OutcomeUndetermined); err != nil {
			return 2, err
		}
	}
	if run.Outcome != nil {
		if _, err := fmt.Fprintf(out, "outcome: %s -> %s\n", run.Outcome.Name, run.Outcome.Payload); err != nil {
			return 2, err
		}
	}
	if run.Effect != nil {
		if _, err := fmt.Fprintf(out, "effect: %s %s\n", run.Effect.Kind, run.Effect.Data); err != nil {
			return 2, err
		}
	}
	if run.Hooks != nil {
		if code, err := writeHookReportText(out, *run.Hooks); err != nil {
			return code, err
		}
	}
	if _, err := fmt.Fprintf(out, "committed: %t (reference unit of work)\n", run.Committed); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintf(out, "persisted: %t (persistence: %s, durability: %s)\n", run.Persisted, run.Persistence, run.Durability); err != nil {
		return 2, err
	}
	// An unresolved difference is shown even when the run succeeded: the
	// declaration did not describe the whole effect, and the reader should not
	// have to open the operation log to notice.
	// Only a declared effect gives the check something to compare against; a
	// command without one has no difference to look for.
	if run.ReportedEffectMissing {
		if _, err := fmt.Fprintln(out, "reported-effect: missing (the capability declares an effect but the executor reported none)"); err != nil {
			return 2, err
		}
	}
	if run.AppliedUnobserved && run.Plan.Effect != nil {
		if _, err := fmt.Fprintln(out, "difference-check: not observed (this executor does not enumerate its operations)"); err != nil {
			return 2, err
		}
	}
	for _, difference := range run.Differences {
		if _, err := fmt.Fprintf(out, "difference: %s (%s %s beyond %s %s)\n",
			difference.Code, difference.Applied.Kind, difference.Applied.Data,
			difference.Declared.Kind, difference.Declared.Data); err != nil {
			return 2, err
		}
	}
	return 0, nil
}

func writeCommandPlanText(out io.Writer, plan applicationview.CommandPlan) (int, error) {
	if _, err := fmt.Fprintf(out, "command %s (%s)\n", plan.Capability, plan.Label); err != nil {
		return 2, err
	}
	if _, err := fmt.Fprintln(out, "inputs:"); err != nil {
		return 2, err
	}
	for _, input := range plan.Inputs {
		line := fmt.Sprintf("  - %s (%s)", input.Name, input.Type)
		if input.Attribute != "" {
			line += fmt.Sprintf(" 驕ｶ鄙ｫ繝ｻ%s", input.Label)
		}
		if input.Provided {
			line += fmt.Sprintf(" = %s", input.Value)
		} else {
			line += " (missing)"
		}
		if _, err := fmt.Fprintln(out, line); err != nil {
			return 2, err
		}
	}
	for _, outcome := range plan.Outcomes {
		if _, err := fmt.Fprintf(out, "outcome %s -> %s\n", outcome.Name, outcome.Payload); err != nil {
			return 2, err
		}
	}
	if plan.Effect != nil {
		if _, err := fmt.Fprintf(out, "effect: %s %s\n", plan.Effect.Kind, plan.Effect.Data); err != nil {
			return 2, err
		}
	}
	if plan.Period != nil {
		if _, err := fmt.Fprintf(out, "period: %s states=%s closed-rejects=%s\n", plan.Period.ID, strings.Join(plan.Period.States, ","), strings.Join(plan.Period.ClosedRejects, ",")); err != nil {
			return 2, err
		}
	}
	if len(plan.Invalid) > 0 {
		if _, err := fmt.Fprintln(out, "invalid:"); err != nil {
			return 2, err
		}
		for _, issue := range plan.Invalid {
			if _, err := fmt.Fprintf(out, "  - %s: %s\n", issue.Input, issue.Message); err != nil {
				return 2, err
			}
		}
	}
	if _, err := fmt.Fprintf(out, "ready: %t\n", plan.Ready); err != nil {
		return 2, err
	}
	if len(plan.Missing) > 0 {
		if _, err := fmt.Fprintf(out, "missing: %s\n", strings.Join(plan.Missing, ", ")); err != nil {
			return 2, err
		}
	}
	return 0, nil
}
