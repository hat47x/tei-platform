package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/codegen/buildclosure"
	"tei/internal/codegen/record"
	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// targetCommand is the name this CLI dispatches the Target Generator under.
const targetCommand = "target"

// targetCLIArgs are the flags the command accepts.
type targetCLIArgs struct {
	workspace string
	out       string
	module    string
	rules     stringList
	build     bool
	replace   bool
	// reader names the declared reader the application reads rows with.
	// Without it a generation that finds exactly one fitting reader uses it,
	// and one that finds several reads a record through its input instead.
	reader string
	// detailReader names the optional second reader behind /detail. detailInputs
	// are repeatable "input=rowAttribute" bindings from that reader's input to
	// the Attribute a list row fills.
	detailReader string
	operations   stringList
	writer       string
	detailInputs stringList
	// detailBindings is parsed from detailInputs before generation.
	detailBindings map[string]string
	// initialFilterPattern names the application browse pattern whose Filter
	// initial values seed the primary reader's generated list screen. It is an
	// explicit screen binding (#6070) and requires -reader.
	initialFilterPattern string
	// atomic replaces the published directory as a whole, so a reader sees the
	// atomic stages the whole generation. The destination can briefly be absent.
	atomic bool
	// noCheckout turns off the checkout observation. The record then names
	// no commit, which a caller outside a repository may want.
	noCheckout bool
	// language selects the target language: "go" (the default) lowers the
	// rules into a Go application, "c" lowers them into a C99 bundle.
	language        string
	sourceInventory bool
	generatorLock   string
	// verify names a file of records and the answers the caller expects the
	// built application to print. It requires -build: the cases are asked of
	// the executable this run built.
	verify string
	// plan reports what this generation would write and how the published
	// generation would change, without writing or building anything.
	plan bool
	// place writes into a Host directory that may already hold files this
	// generation does not manage. Only the member paths are considered.
	place bool
	// requireClosure refuses a build whose dependency closure could not be
	// recorded. It requires -build: a closure is what a build observed.
	requireClosure bool
	// verifyExamples asks the built executable the Workspace's own example
	// records and compares the answers with the expectations those tables
	// state. It requires -build.
	verifyExamples bool
	// trace reads a published generation and reports where each member came
	// from and where each Rule was declared, without generating anything.
	trace bool
	// conformance runs the generator checks in one pass: determinism,
	// formatting, the Workspace's examples, incremental publication and
	// isolation. It requires -build and -module, and writes only temporary
	// directories beside the output directory.
	conformance bool
}

// stringList collects a repeatable flag.
type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }

func (s *stringList) Set(value string) error {
	*s = append(*s, value)
	return nil
}

// targetFlagSet returns the FlagSet the command parses, so the help text and
// the parser cannot drift apart.
func targetFlagSet(args *targetCLIArgs) *flag.FlagSet {
	fs := flag.NewFlagSet(targetCommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory")
	fs.StringVar(&args.out, "out", "", "directory the generated application and its records are written to")
	fs.StringVar(&args.module, "module", "", "module path the generated application is built as")
	fs.Var(&args.rules, "rule", "rule to lower; repeatable; default is every rule the target can realize")
	fs.BoolVar(&args.build, "build", false, "build the generated application and publish its module files and available dependency closure")
	fs.BoolVar(&args.replace, "replace", false, "replace a published generation whose files were changed after it was written")
	fs.StringVar(&args.reader, "reader", "", "declared Contract Query SQL realization the application reads rows with; omit when only one fits")
	fs.StringVar(&args.detailReader, "detail-reader", "", "optional second declared reader exposed under /detail; requires -reader")
	fs.StringVar(&args.writer, "writer", "", "explicit PostgreSQL update target: environment/alias/mapping; requires exactly one -operation")
	fs.Var(&args.operations, "operation", "derived update or create operation (for example order_entry.update.sales.order_line) whose declared http-api route the application serves; repeatable to serve several declared operations from one generated application; requires -reader")
	fs.Var(&args.detailInputs, "detail-input", "detail reader input bound to a list-row Attribute as input=attribute; repeatable with -detail-reader")
	fs.StringVar(&args.initialFilterPattern, "initial-filter-pattern", "", "application browse pattern whose Filter initial values seed the primary list screen; requires -reader")
	fs.BoolVar(&args.atomic, "atomic", false, "replace the whole generated-only directory; unlisted files may be removed and the destination can briefly be absent")
	fs.BoolVar(&args.noCheckout, "no-checkout", false, "do not observe the checkout; the input record then names no commit")
	fs.StringVar(&args.verify, "verify", "", "file of records and the answers the caller expects the built application to print; requires -build")
	fs.BoolVar(&args.plan, "plan", false, "report what this generation would write and how the published generation would change; writes and builds nothing")
	fs.BoolVar(&args.place, "place", false, "write into a Host directory that may hold files this generation does not manage; a conflicting Host path is refused")
	fs.BoolVar(&args.requireClosure, "require-closure", false, "refuse the build unless its dependency closure is recorded; requires -build")
	fs.BoolVar(&args.verifyExamples, "verify-examples", false, "ask the built application the Workspace's example records and compare with the answers the examples state; requires -build")
	fs.BoolVar(&args.trace, "trace", false, "read a published generation at -out and report the Source each member and Rule came from; writes nothing")
	fs.BoolVar(&args.conformance, "conformance", false, "run the generator checks (determinism, formatting, examples, incremental, isolation) in one pass; requires -build and -module")
	fs.StringVar(&args.language, "target", "go", "target language: go (default) or c")
	fs.BoolVar(&args.sourceInventory, "source-inventory", false, "include the managed Source inventory in a C publication (experimental)")
	fs.Func("generator-lock", "verify the running C generator executable against this Plugin Lock (experimental, Linux)", func(path string) error {
		if strings.TrimSpace(path) == "" {
			return fmt.Errorf("generator-lock requires a file path")
		}
		args.generatorLock = path
		return nil
	})
	return fs
}

// targetResult is what the command reports. It states what was generated and
// what was written; it does not claim the application is correct, accepted or
// allowed to run.
type targetResult struct {
	// Workspace is the Workspace the generation read.
	Workspace string `json:"workspace"`
	// Rules lists the rules that were lowered.
	Rules []targetRuleResult `json:"rules"`
	// SkippedRules lists the rules the default selection did not lower, with
	// the generator's reason. It is absent when -rule named every rule.
	SkippedRules []targetSkippedRule `json:"skippedRules,omitempty"`
	// StandardFunctions lists the standard business parts functions the
	// Workspace declares and what this generation does about each one. The Go
	// application target carries Rules, not injected standard functions, so a
	// caller sees their absence rather than inferring it from silence.
	StandardFunctions []targetStandardFunction `json:"standardFunctions,omitempty"`
	// Files lists what was written, with the digest of each.
	Files []record.ManifestFile `json:"files"`
	// InputRecordDigest names the input record written beside the output.
	InputRecordDigest string `json:"inputRecordDigest"`
	// ManifestDigest identifies a C publication with inventory or a generator lock.
	ManifestDigest string `json:"manifestDigest,omitempty"`
	// Diff is the change from the previously published generation.
	Diff targetDiffResult `json:"diff"`
	// Closure is the build closure, when -build was given.
	Closure *buildclosure.Closure `json:"closure,omitempty"`
	// BinaryDigest is the built executable's digest, when -build was given.
	BinaryDigest string `json:"binaryDigest,omitempty"`
	// BinaryPath is the executable's name inside the output directory, when
	// -build was given. It is a name, not a host path: the generation is the
	// output directory, so a caller joins it to whatever it passed to -out.
	BinaryPath string `json:"binaryPath,omitempty"`
	// Reader names the declared reader this application reads rows with, when
	// one was chosen. It is empty when the application reads a record instead.
	Reader string `json:"reader,omitempty"`
	// Examples is the example verification, when -verify-examples was given.
	// Its records and expected answers come from the Workspace's own tables.
	Examples *targetExampleReport `json:"examples,omitempty"`
	// ClosureStatus says whether the dependency closure was recorded: "recorded"
	// when -build observed it, "not-recorded" when the build could not (a
	// generated reader needs an external module), and "not-built" when nothing
	// was built here (a plan or a C bundle).
	ClosureStatus string `json:"closureStatus,omitempty"`
	// Verification is the execution verification, when -verify was given. Its
	// cases are the caller's records and their expected answers, asked of the
	// executable this run built.
	Verification *targetVerificationReport `json:"verification,omitempty"`
	// Conformance is the one-pass generator check report, when -conformance
	// was given. Each check states its own outcome.
	Conformance *targetConformanceReport `json:"conformance,omitempty"`
	// Plan is the pre-publication plan, when -plan was given. It reports the
	// members this generation would write, the change from the published
	// generation, and the stages this command did not run.
	Plan *targetPlanResult `json:"plan,omitempty"`
	// Placement is the Host-directory placement, when -place was given.
	Placement *targetPlacementReport `json:"placement,omitempty"`
	// A warning is not a refusal: the generation succeeded.
	Warnings []string `json:"warnings,omitempty"`
	Boundary string   `json:"boundary"`
}

// targetRuleResult is one lowered rule.
type targetRuleResult struct {
	ID        string `json:"id"`
	Kind      string `json:"kind"`
	Attribute string `json:"attribute"`
	Type      string `json:"type"`
	File      string `json:"file"`
}

// targetSkippedRule is one rule the default selection did not lower. Code is
// the machine-readable reason a caller branches on; Reason is prose for a
// person. A skipped rule is not a rule that answered "undecided": the
// application does not carry it at all, and the caller has to be able to see
// that without matching a sentence.
type targetSkippedRule struct {
	ID     string `json:"id"`
	Code   string `json:"code"`
	Reason string `json:"reason"`
}

// targetStandardFunction is one standard business part function the Workspace
// declares, with the state this generation left it in.
type targetStandardFunction struct {
	Application      string                     `json:"application"`
	Component        string                     `json:"component"`
	ComponentVersion string                     `json:"componentVersion"`
	Function         string                     `json:"function"`
	Intent           string                     `json:"intent"`
	Injection        string                     `json:"injection"`
	Status           string                     `json:"status"`
	Code             string                     `json:"code"`
	Reason           string                     `json:"reason,omitempty"`
	Validations      []targetStandardValidation `json:"validations,omitempty"`
}

// targetStandardValidation is one Validation a standard function names, and
// whether this generation lowered it.
type targetStandardValidation struct {
	ID      string `json:"id"`
	Carried bool   `json:"carried"`
	Code    string `json:"code"`
}

// targetStandardFunctions projects the Workspace standard functions the
// generation read.
func targetStandardFunctions(app targetgen.Application) []targetStandardFunction {
	out := make([]targetStandardFunction, 0, len(app.StandardFunctions))
	for _, function := range app.StandardFunctions {
		entry := targetStandardFunction{
			Application:      function.Application,
			Component:        function.Component,
			ComponentVersion: function.ComponentVersion,
			Function:         function.Function,
			Intent:           function.Intent,
			Injection:        function.Injection,
			Status:           function.Status,
			Code:             function.Code,
			Reason:           function.Reason,
		}
		for _, validation := range function.Validations {
			entry.Validations = append(entry.Validations, targetStandardValidation{
				ID: validation.ID, Carried: validation.Carried, Code: validation.Code,
			})
		}
		out = append(out, entry)
	}
	return out
}

// targetDiffResult is the change from the previously published generation.
type targetDiffResult struct {
	Added   []string `json:"added"`
	Removed []string `json:"removed"`
	Changed []string `json:"changed"`
	Kept    []string `json:"kept"`
}

// targetBoundary states the limit of the result: the generation lowered rules
// and wrote files, which is not acceptance, conformance or execution
// authority.
const targetBoundary = "the rules were lowered and the files were written; this is not Owner acceptance, conformance, execution authority or a deployed application"

// runTargetCommand generates a target application from a Workspace and writes
// it with its input record and manifest.
//
// The command is one turn of the generator: read the Workspace, lower the
// rules, write the generation, and report what changed. It does not accept
// meaning, grant permission to run anything, or replace a published
// generation whose files a person changed unless -replace says so.
func runTargetCommand(args []string, out io.Writer) (int, error) {
	var cli targetCLIArgs
	fs := targetFlagSet(&cli)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, targetCommand)
			return 0, nil
		}
		return resultInvalidArgument(out, targetCommand, err.Error())
	}
	if fs.NArg() != 0 {
		return resultInvalidArgument(out, targetCommand, "target does not accept positional arguments")
	}
	if cli.trace {
		// A trace reads a generation that was already published; it does not
		// generate, build, publish or verify anything. Combining it with those
		// is refused rather than half-run, because a caller would then not know
		// which of the two commands answered.
		if combined := targetTraceConflicts(cli); combined != "" {
			return resultInvalidArgument(out, targetCommand, "-trace cannot be combined with "+combined)
		}
		return runTargetTraceCommand(cli, out)
	}
	if strings.TrimSpace(cli.workspace) == "" {
		return resultInvalidArgument(out, targetCommand, "-workspace is required")
	}
	if strings.TrimSpace(cli.out) == "" {
		return resultInvalidArgument(out, targetCommand, "-out is required")
	}
	if cli.build && strings.TrimSpace(cli.module) == "" {
		return resultInvalidArgument(out, targetCommand, "-module is required with -build")
	}
	switch cli.language {
	case "", "go", "c":
	default:
		return resultInvalidArgument(out, targetCommand, fmt.Sprintf("-target %q is not go or c", cli.language))
	}
	if cli.sourceInventory && cli.language != "c" {
		return resultInvalidArgument(out, targetCommand, "-source-inventory requires -target c")
	}
	if cli.generatorLock != "" && cli.language != "c" {
		return resultInvalidArgument(out, targetCommand, "-generator-lock requires -target c")
	}
	language := cli.language
	if language == "" {
		language = "go"
	}
	if cli.detailReader != "" {
		if strings.TrimSpace(cli.reader) == "" {
			return resultInvalidArgument(out, targetCommand, "-detail-reader requires -reader")
		}
		if language != "go" {
			return resultInvalidArgument(out, targetCommand, "-detail-reader is available for -target go only")
		}
	} else if len(cli.detailInputs) != 0 {
		return resultInvalidArgument(out, targetCommand, "-detail-input requires -detail-reader")
	}
	if cli.writer != "" && len(cli.operations) != 1 {
		return resultInvalidArgument(out, targetCommand, "-writer requires exactly one -operation")
	}
	if len(cli.operations) != 0 && (language != "go" || strings.TrimSpace(cli.reader) == "") {
		return resultInvalidArgument(out, targetCommand, "-operation requires -reader and is available for -target go only")
	}
	if cli.initialFilterPattern != "" {
		if strings.TrimSpace(cli.reader) == "" {
			return resultInvalidArgument(out, targetCommand, "-initial-filter-pattern requires -reader")
		}
		if language != "go" {
			return resultInvalidArgument(out, targetCommand, "-initial-filter-pattern is available for -target go only")
		}
	}
	if len(cli.detailInputs) != 0 {
		bindings := map[string]string{}
		for _, binding := range cli.detailInputs {
			name, attribute, ok := strings.Cut(binding, "=")
			name, attribute = strings.TrimSpace(name), strings.TrimSpace(attribute)
			if !ok || name == "" || attribute == "" {
				return resultInvalidArgument(out, targetCommand, "-detail-input must be input=attribute: "+binding)
			}
			if _, exists := bindings[name]; exists {
				return resultInvalidArgument(out, targetCommand, "duplicate -detail-input for "+name)
			}
			bindings[name] = attribute
		}
		cli.detailBindings = bindings
	}
	// The verification cases are asked of the executable the build produces, so
	// they are only available on the path that has one.
	if strings.TrimSpace(cli.verify) != "" {
		if language != "go" {
			return resultInvalidArgument(out, targetCommand, "-verify is available for -target go only")
		}
		if !cli.build {
			return resultInvalidArgument(out, targetCommand, "-verify requires -build")
		}
	}
	if cli.place && cli.atomic {
		return resultInvalidArgument(out, targetCommand, "-place cannot be combined with -atomic: replacing the whole Host directory would throw the Host away")
	}
	if cli.requireClosure {
		if !cli.build {
			return resultInvalidArgument(out, targetCommand, "-require-closure requires -build")
		}
		if language != "go" {
			return resultInvalidArgument(out, targetCommand, "-require-closure is available for -target go only: the C bundle is not built here")
		}
	}
	if cli.verifyExamples {
		if !cli.build {
			return resultInvalidArgument(out, targetCommand, "-verify-examples requires -build")
		}
		if language != "go" {
			return resultInvalidArgument(out, targetCommand, "-verify-examples is available for -target go only")
		}
		if strings.TrimSpace(cli.verify) != "" {
			return resultInvalidArgument(out, targetCommand, "-verify-examples cannot be combined with -verify: both ask the executable, from different expectations")
		}
	}
	if cli.conformance {
		// The conformance run performs each check itself and writes only
		// temporary directories, so it cannot be combined with the flags that
		// ask a different question about the same generation.
		if language != "go" {
			return resultInvalidArgument(out, targetCommand, "-conformance is available for -target go only")
		}
		if !cli.build {
			return resultInvalidArgument(out, targetCommand, "-conformance requires -build")
		}
		if strings.TrimSpace(cli.module) == "" {
			return resultInvalidArgument(out, targetCommand, "-conformance requires -module")
		}
		if cli.plan || cli.place || cli.atomic {
			return resultInvalidArgument(out, targetCommand, "-conformance cannot be combined with -plan, -place or -atomic")
		}
		if strings.TrimSpace(cli.verify) != "" || cli.verifyExamples {
			return resultInvalidArgument(out, targetCommand, "-conformance performs the example check itself; it cannot be combined with -verify or -verify-examples")
		}
	}
	if cli.plan {
		// A plan is the read-only half of the generation: it must not be
		// combined with the steps that produce or ask an executable, because
		// the caller could then read a "plan" that already wrote something.
		if strings.TrimSpace(cli.verify) != "" {
			return resultInvalidArgument(out, targetCommand, "-plan cannot be combined with -verify")
		}
		if cli.build {
			return resultInvalidArgument(out, targetCommand, "-plan cannot be combined with -build")
		}
	}
	var verificationCases targetgen.VerificationCases
	if strings.TrimSpace(cli.verify) != "" {
		cases, code, err := readVerificationCases(cli.verify)
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, code, err), 2)
		}
		verificationCases = cases
	}
	if language == "c" {
		executable, err := verifyWorkspaceGeneratorExecutable(cli.workspace, generatorPinTargets[language], cli.generatorLock != "")
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeInvalidPluginLock, err), 2)
		}
		if executable != nil && cli.generatorLock != "" {
			return resultInvalidArgument(out, targetCommand, "Workspace generator pin and -generator-lock cannot be used together")
		}
		return runTargetCommandC(cli, out, executable)
	}
	app, code, err := generateGoTarget(cli)
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, code, err), 2)
	}
	if len(verificationCases.Cases) != 0 {
		if err := validateVerificationSubjects(verificationCases, app.Rules); err != nil {
			return resultInvalidArgument(out, targetCommand, err.Error())
		}
	}
	if cli.conformance {
		return runTargetConformanceCommand(cli, app, out)
	}
	if cli.plan {
		// The plan stops here: it reports what the publish below would produce,
		// and nothing in this path writes, builds or runs the application.
		return runTargetPlanCommand(cli, app, out)
	}
	var closure *buildclosure.Closure
	// closureStatus states whether the dependency closure was recorded. A plan
	// or a C bundle has no build here, so it starts as not built and only the
	// Go build path can make it recorded.
	closureStatus := "not-built"
	var binaryDigest string
	var binary []byte
	var goMod, goSum []byte
	if cli.build {
		// The build happens beside the output directory, not inside it: the
		// published generation is the output directory, and a build area
		// inside it would make the directory hold files the manifest does
		// not describe.
		parent := filepath.Dir(filepath.Clean(cli.out))
		if err := os.MkdirAll(parent, 0o755); err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetBuildFailed, err), 1)
		}
		built, err := buildGoTargetInScratch(cli, parent, app)
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetBuildFailed, err), 1)
		}
		if built.Closure.Schema == "" {
			// The build is real but the closure is not: a build that did not
			// record its closure is reported as such, and a caller that
			// requires a closure stops before placing an artifact whose
			// dependencies are unknown. A generated reader's module graph is
			// verified against go.sum, so this branch is a guard rather than
			// the reader's usual path.
			closureStatus = "not-recorded"
			app.Warnings = append(app.Warnings, "build closure not recorded; the build report carries no closure")
			if cli.requireClosure {
				return emitResult(out, resultFailure(targetCommand, resultCodeTargetClosureUnverified,
					fmt.Errorf("the built application's dependency closure was not recorded; a generated reader depends on an external module the closure cannot verify")), 1)
			}
		} else {
			closure = &built.Closure
			closureStatus = "recorded"
		}
		binaryDigest = built.BinaryDigest
		binary = built.Binary
		goMod, goSum = built.GoMod, built.GoSum
	}
	var examples *targetExampleReport
	if cli.verifyExamples {
		// The example tables are the Workspace's own independent expectations:
		// the executable is asked the records the tables state, and the answers
		// are compared with what the tables expect. A generation whose answers
		// disagree is not published.
		loaded, err := workspace.Load(cli.workspace)
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeWorkspaceLoadFailed, err), 2)
		}
		verified, notChecked, err := verifyExamplesWithBuiltApplication(cli, binary, loaded, app)
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetExamplesFailed, err), 1)
		}
		report := targetExampleReport{
			Cases:       verified.Cases,
			Agreeing:    verified.Agreeing,
			NotAgreeing: verified.NotAgreeing,
			NotChecked:  notChecked,
			Boundary:    targetExamplesBoundary,
		}
		examples = &report
		if !verified.Passed() {
			report.Boundary = targetExamplesFailedBoundary
			result := targetResult{
				Workspace: cli.workspace,
				Rules:     targetRuleResults(app.Rules),
				Reader:    targetReaderID(app.Reader),
				Warnings:  app.Warnings,
				Examples:  examples,
				Boundary:  targetExamplesFailedBoundary,
			}
			envelope := cliResultEnvelope{
				SchemaVersion: resultSchemaVersion(targetCommand),
				Mode:          "generate",
				Result:        result,
				Error: &cliFailure{
					Code: resultCodeTargetExamplesFailed,
					Message: fmt.Sprintf("the built application did not answer the Workspace's examples: %d of %d example rows did not agree",
						verified.NotAgreeing, len(verified.Cases)),
				},
			}
			return emitResult(out, envelope, 1)
		}
	}
	var verification *targetVerificationReport
	if strings.TrimSpace(cli.verify) != "" {
		// The executable is asked before the generation is published: an
		// artifact this caller could not confirm is not placed into the
		// output directory, so a later reader cannot mistake it for a
		// generation that answered.
		parent := filepath.Dir(filepath.Clean(cli.out))
		verified, err := verifyBuiltApplication(parent, binary, app.Rules, verificationCases)
		if err != nil {
			return emitResult(out, resultFailure(targetCommand, resultCodeTargetVerificationFailed, err), 1)
		}
		report := targetVerificationReport{
			File:          cli.verify,
			SchemaVersion: targetgen.VerificationCasesSchema,
			Cases:         verified.Cases,
			Agreeing:      verified.Agreeing,
			NotAgreeing:   verified.NotAgreeing,
			Boundary:      targetVerificationBoundary,
		}
		verification = &report
		if !verified.Passed() {
			report.Boundary = targetVerificationFailedBoundary
			result := targetResult{
				Workspace:    cli.workspace,
				Rules:        targetRuleResults(app.Rules),
				Reader:       targetReaderID(app.Reader),
				Warnings:     app.Warnings,
				Verification: verification,
				Boundary:     targetVerificationFailedBoundary,
			}
			envelope := cliResultEnvelope{
				SchemaVersion: resultSchemaVersion(targetCommand),
				Mode:          "generate",
				Result:        result,
				Error: &cliFailure{
					Code: resultCodeTargetVerificationFailed,
					Message: fmt.Sprintf("the built application did not answer the caller's expectations: %d of %d cases did not agree",
						verified.NotAgreeing, len(verified.Cases)),
				},
			}
			return emitResult(out, envelope, 1)
		}
	}
	outcome, err := app.PublishWithOptions(cli.out, targetgen.PublicationOptions{
		Replace: cli.replace, Atomic: cli.atomic, Place: cli.place,
		Closure: closure, Binary: binary, GoMod: goMod, GoSum: goSum,
	})
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, targetPlacementFailureCode(err), err), 1)
	}
	var placement *targetPlacementReport
	if cli.place {
		placement = &targetPlacementReport{
			HostAware: outcome.HostAware,
			Previous:  outcome.Previous,
			Boundary:  targetPlacementBoundary,
		}
	}
	result := targetResult{
		Workspace:         cli.workspace,
		Rules:             targetRuleResults(app.Rules),
		Files:             outcome.Manifest.Files,
		InputRecordDigest: outcome.Manifest.Input,
		Diff: targetDiffResult{
			Added:   outcome.Diff.Added,
			Removed: outcome.Diff.Removed,
			Changed: outcome.Diff.Changed,
			Kept:    outcome.Diff.Kept,
		},
		Closure:       closure,
		BinaryDigest:  binaryDigest,
		BinaryPath:    targetBinaryPath(len(binary) != 0),
		Reader:        targetReaderID(app.Reader),
		Placement:     placement,
		ClosureStatus: closureStatus,
		Warnings:      app.Warnings,
		Verification:  verification,
		Examples:      examples,
		Boundary:      targetResultBoundary(cli.place, cli.verifyExamples),
	}
	result.SkippedRules = targetSkippedRules(app)
	if len(result.SkippedRules) != 0 {
		// The default selection takes every rule the generator can realize and
		// reports the rest: a caller that omitted -rule can see which rules its
		// application does not carry instead of inferring it from the rule list.
		result.Warnings = append(result.Warnings, fmt.Sprintf(
			"%d rule(s) were not lowered because the Go application target does not lower them; see skippedRules",
			len(result.SkippedRules)))
	}
	result.StandardFunctions = targetStandardFunctions(app)
	if len(result.StandardFunctions) != 0 {
		// A Workspace that declares standard business parts is told what the
		// generator did with them: the Go target carries Rules, not injected
		// standard functions, so their absence is a statement rather than a
		// silence a caller has to discover later.
		notCarried := 0
		for _, function := range result.StandardFunctions {
			if function.Code == targetgen.StandardFunctionNotCarried {
				notCarried++
			}
		}
		result.Warnings = append(result.Warnings, fmt.Sprintf(
			"%d standard function(s) are declared by the Workspace but not carried by the Go application target; see standardFunctions",
			notCarried))
	}
	return emitResult(out, resultEnvelope(targetCommand, "generate", result), 0)
}

// Built retains the binary and module bytes. End this run's scratch lifetime
// before reloading examples: the output parent can itself be a managed source.
func buildGoTargetInScratch(cli targetCLIArgs, parent string, app targetgen.Application) (built targetgen.Built, err error) {
	prefix := ".tei-target-build-"
	if cli.conformance {
		prefix = ".tei-conformance-build-"
	}
	if _, statErr := os.Stat(parent); statErr != nil {
		return targetgen.Built{}, buildDirFailure(parent, fmt.Errorf("the parent of -out must exist: %w", statErr))
	}
	dir, err := os.MkdirTemp(parent, prefix)
	if err != nil {
		return targetgen.Built{}, buildDirFailure(parent, err)
	}
	defer func() {
		if cleanupErr := os.RemoveAll(dir); cleanupErr != nil && err == nil && (cli.verifyExamples || cli.conformance) {
			err = fmt.Errorf("remove the temporary build before rereading examples: %w", cleanupErr)
		}
	}()
	return targetgen.Build(targetgen.BuildOptions{Generation: app, Dir: dir, ModulePath: cli.module})
}

// generateGoTarget observes the Workspace and its optional executable pin
// afresh for each generation, including both runs of -conformance.
func generateGoTarget(cli targetCLIArgs) (targetgen.Application, string, error) {
	executable, err := verifyWorkspaceGeneratorExecutable(cli.workspace, generatorPinTargets["go"], false)
	if err != nil {
		return targetgen.Application{}, resultCodeInvalidPluginLock, err
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:  cli.workspace,
		Rules: cli.rules,
		// The command observes the checkout itself: the input record it
		// writes names the commit and the changes that were not committed,
		// which is what makes a generation from a working tree distinguishable
		// from one from a committed revision.
		ObserveCheckout:      !cli.noCheckout,
		ReaderID:             cli.reader,
		DetailReaderID:       cli.detailReader,
		DetailInputFromRow:   cli.detailBindings,
		InitialFilterPattern: cli.initialFilterPattern,
		OperationIDs:         cli.operations,
		Writer:               cli.writer,
	})
	if err != nil {
		var notLowerable targetgen.RuleNotLowerableError
		if errors.As(err, &notLowerable) {
			// The Workspace was read and the caller named this Rule, so the
			// refusal is about the Rule's own declaration. It gets its own code
			// instead of WORKSPACE_LOAD_FAILED, so a caller can tell "the
			// Workspace would not load" from "this target cannot realize the
			// Rule you named".
			return targetgen.Application{}, resultCodeTargetRuleNotLowerable, err
		}
		return targetgen.Application{}, resultCodeWorkspaceLoadFailed, err
	}
	if executable != nil {
		app.Input.ExternalInputs = append(app.Input.ExternalInputs, *executable)
	}
	return app, "", nil
}

// targetSkippedRules projects the Rules the default selection did not lower.
func targetSkippedRules(app targetgen.Application) []targetSkippedRule {
	skipped := make([]targetSkippedRule, 0, len(app.Skipped))
	for _, one := range app.Skipped {
		skipped = append(skipped, targetSkippedRule{ID: one.ID, Code: one.Code, Reason: one.Reason})
	}
	return skipped
}

// targetRuleResults projects the lowered Rules onto the result.
func targetRuleResults(rules []targetgen.Rule) []targetRuleResult {
	out := make([]targetRuleResult, 0, len(rules))
	for _, rule := range rules {
		out = append(out, targetRuleResult{
			ID:        rule.ID,
			Kind:      string(rule.Kind),
			Attribute: rule.Attribute,
			Type:      rule.AttributeType,
			File:      rule.File,
		})
	}
	return out
}

// targetBinaryPath names the published executable, or nothing when -build was
// not given.
func targetBinaryPath(present bool) string {
	if !present {
		return ""
	}
	return targetgen.BinaryName
}

// targetReaderID names the reader a generation used, or nothing when the
// application reads a record through its input.
func targetReaderID(reader *targetgen.Reader) string {
	if reader == nil {
		return ""
	}
	return reader.ID
}
