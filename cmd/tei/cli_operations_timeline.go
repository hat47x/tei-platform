package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"tei/internal/opstimeline"
)

// operationsTimelineArgs is the whole grammar of the operations-timeline
// command. Every path field names a journal; a path left empty means the caller
// did not ask that journal, which the answer reports as not-supplied rather than
// as an empty journal.
type operationsTimelineArgs struct {
	runLog        string
	effectJournal string
	accessJournal string
	issueLog      string
	// operationLog is the reference operation log written by
	// `tei view -execute -operation-log`. It is one JSON array, not JSON Lines.
	operationLog string
	// find is the identifier to diagnose. findKind says which vocabulary it
	// belongs to, because the same text can name a run key in one journal and a
	// capability in another, and joining the two would assert an identity that
	// nothing records.
	findKind string
	find     string
}

// operationsTimelineReport is the command's result. The timeline and the
// diagnosis sit at the same level on purpose: a caller that only wants to know
// what to do next reads `diagnosis`, and a caller that wants to check that
// conclusion reads `timeline`.
type operationsTimelineReport struct {
	Timeline  opstimeline.Timeline   `json:"timeline"`
	Diagnosis *opstimeline.Diagnosis `json:"diagnosis,omitempty"`
	// Identifiers lists what this read can be searched by, so a caller that does
	// not yet know which identifier it needs can see the vocabulary in use.
	Identifiers []opstimeline.Correlation `json:"identifiers"`
}

// operationsTimelineFlagSet builds the command's grammar once, so the help
// listing, the parser and the flag allowlist read the same set.
func operationsTimelineFlagSet(args *operationsTimelineArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("operations-timeline", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.runLog, "run-log", "", "path to a run log (JSON Lines written by the run loop)")
	fs.StringVar(&args.effectJournal, "effect-journal", "", "path to an effect journal (JSON Lines)")
	fs.StringVar(&args.accessJournal, "access-journal", "", "path to an access journal (JSON Lines)")
	fs.StringVar(&args.issueLog, "issue-log", "", "path to an issued-grant log (JSON Lines)")
	fs.StringVar(&args.operationLog, "operation-log", "", "path to a reference operation log (one JSON array)")
	fs.StringVar(&args.findKind, "find-kind", "", "identifier vocabulary for -find: "+joinCorrelationKinds())
	fs.StringVar(&args.find, "find", "", "identifier to diagnose, read with -find-kind")
	return fs
}

// runOperationsTimelineCommand reads the named journals and reports them.
//
// The exit code separates "could not read" from "read and found something an
// operator must act on": exit 2 is an argument failure, exit 1 is a read that
// stopped early (the answer is partial and says so), and exit 0 is a complete
// answer. A diagnosed state is never an exit code: a business refusal and an
// unknown effect are answers, not process failures, and an exit code that
// encoded them would make a shell pipeline treat a correct refusal as a crash.
func runOperationsTimelineCommand(argv []string, out io.Writer) (int, error) {
	var args operationsTimelineArgs
	fs := operationsTimelineFlagSet(&args)
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "operations-timeline")
			return 0, nil
		}
		return resultInvalidArgument(out, "operations-timeline", err.Error())
	}
	return operationsTimelineJSON(out, args, fs.NArg())
}

// operationsTimelineJSON is the command body, separate from argument parsing so
// a test can exercise it without building a process.
func operationsTimelineJSON(out io.Writer, args operationsTimelineArgs, extraArgs int) (int, error) {
	if extraArgs != 0 {
		return resultInvalidArgument(out, "operations-timeline",
			"operations-timeline does not accept positional arguments")
	}
	if args.runLog == "" && args.effectJournal == "" && args.accessJournal == "" && args.issueLog == "" && args.operationLog == "" {
		return resultInvalidArgument(out, "operations-timeline",
			"operations-timeline requires at least one of -run-log, -effect-journal, -access-journal, -issue-log, -operation-log; naming none would answer about journals nobody asked for")
	}
	if (args.find == "") != (args.findKind == "") {
		return resultInvalidArgument(out, "operations-timeline",
			"-find and -find-kind are given together: an identifier without its vocabulary cannot be matched, and a vocabulary without an identifier finds nothing")
	}
	kind := opstimeline.CorrelationKind(args.findKind)
	if args.findKind != "" && !knownCorrelationKind(kind) {
		return resultInvalidArgument(out, "operations-timeline",
			fmt.Sprintf("-find-kind %q is not one of %s", args.findKind, joinCorrelationKinds()))
	}

	timeline, err := opstimeline.Read(opstimeline.Paths{
		RunLog:        args.runLog,
		EffectJournal: args.effectJournal,
		AccessJournal: args.accessJournal,
		IssueLog:      args.issueLog,
		OperationLog:  args.operationLog,
	})
	if err != nil {
		return emitResult(out, resultFailure("operations-timeline", "OPERATIONS_TIMELINE_READ_FAILED", err), 1)
	}
	report := operationsTimelineReport{Timeline: timeline, Identifiers: timeline.Identifiers()}
	if report.Identifiers == nil {
		report.Identifiers = []opstimeline.Correlation{}
	}
	if args.find != "" {
		diagnosis := timeline.Diagnose(kind, args.find)
		report.Diagnosis = &diagnosis
	}
	// A partial read is not a complete answer. The report names the journals
	// that stopped early, and the exit code says the answer is incomplete, so a
	// script cannot read a truncated timeline as the whole one.
	exitCode := 0
	if len(timeline.Gaps) > 0 {
		exitCode = 1
	}
	return emitResult(out, resultEnvelope("operations-timeline", "", report), exitCode)
}

// knownCorrelationKind reports whether the name is one of the identifiers the
// timeline can be searched by.
func knownCorrelationKind(kind opstimeline.CorrelationKind) bool {
	for _, known := range correlationKinds() {
		if kind == known {
			return true
		}
	}
	return false
}

// correlationKinds is the advertised closed set, kept in one place so the
// argument check and the help text cannot disagree.
func correlationKinds() []opstimeline.CorrelationKind {
	return []opstimeline.CorrelationKind{
		opstimeline.CorrelationRunKey,
		opstimeline.CorrelationPlan,
		opstimeline.CorrelationCapability,
		opstimeline.CorrelationRule,
		opstimeline.CorrelationApplication,
		opstimeline.CorrelationPattern,
	}
}

// correlationKindNames is the same closed set as the strings the catalogue
// advertises for -find-kind. It is derived from correlationKinds, so a kind
// added to the check cannot be missing from the advertisement.
func correlationKindNames() []string {
	var names []string
	for _, kind := range correlationKinds() {
		names = append(names, string(kind))
	}
	return names
}

// joinCorrelationKinds renders the closed set for a diagnostic or a help line.
func joinCorrelationKinds() string {
	return strings.Join(correlationKindNames(), "|")
}
