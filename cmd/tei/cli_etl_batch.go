package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"strings"

	"tei/internal/artifact"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// batchSchemaVersion is the output contract of the candidate `batch` entry.
const batchSchemaVersion = "tei.cli.batch/v0"

// candidateBatchCommand is the subcommand name this entry would use.
//
// **The name is not adopted (#4410, design ﾂｧ12.4 and O-02).** Design ﾂｧ14 W5's
// stop condition is "do not fix the CLI name into acceptedCommands before the
// Owner decides", so this entry is deliberately absent from acceptedCommands and
// from main.go's dispatch: `tei batch` is still rejected as an unknown command,
// and argv adoption waits for that decision.
//
// The grammar and the report are implemented and tested as a function so the
// two-entry comparison (design ﾂｧ12.3) can be made without adopting the name.
// Adopting it is a one-line change in acceptedCommands plus a dispatch block,
// and the test beside this file names what has to be done at that point.
const candidateBatchCommand = "batch"

// batchReport is the CLI entry's answer. It carries the five columns of design
// ﾂｧ12.3 in the same shape the direct-Go entry uses, so the two answers are
// compared field by field rather than through log prose.
type batchReport struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Mode          string `json:"mode"`

	Verdict string `json:"verdict"`
	Reason  string `json:"reason,omitempty"`

	InputPath       string `json:"inputPath"`
	InputDigest     string `json:"inputDigest"`
	InputRevision   string `json:"inputRevision"`
	MeaningRevision string `json:"meaningRevision"`
	RatesVersion    string `json:"ratesVersion"`
	// Rate provenance: the digest of the rate file's bytes, the business period
	// the run applied, and the currency it converted into. They are reported so
	// "which rate produced this amount" is answerable from the answer itself.
	RateSourceRevision string `json:"rateSourceRevision"`
	RatePeriod         string `json:"ratePeriod"`
	RateBaseCurrency   string `json:"rateBaseCurrency"`
	RulesVersion       string `json:"rulesVersion"`

	ExpectedPath   string `json:"expectedPath,omitempty"`
	ExpectedDigest string `json:"expectedDigest,omitempty"`
	OutputDigest   string `json:"outputDigest,omitempty"`
	OutputPath     string `json:"outputPath,omitempty"`
	// MatchesExpected is true only when both digests exist and are equal.
	MatchesExpected bool `json:"matchesExpected"`

	ManifestDigest   string `json:"manifestDigest,omitempty"`
	ManifestComplete bool   `json:"manifestComplete"`
	Members          []struct {
		Name   string `json:"name"`
		Digest string `json:"digest"`
	} `json:"members,omitempty"`

	Counts struct {
		InputRows     int `json:"inputRows"`
		Accepted      int `json:"accepted"`
		Filtered      int `json:"filtered"`
		Undecided     int `json:"undecided"`
		Rejected      int `json:"rejected"`
		Groups        int `json:"groups"`
		DuplicateKeys int `json:"duplicateKeys"`
	} `json:"counts"`

	// Identity is the CLI's own build identity, read from the toolchain stamp.
	// It is reported separately from the outcome so a matching digest with a
	// different identity is not read as the same executable (N-09).
	Identity artifact.CLIBuildIdentity `json:"identity"`
	// ResumeDecision is present when -resume was given. It carries the answer
	// the journal produced — start, resume, or refuse with the failed
	// conditions named — so a caller reads why the run was refused instead of
	// guessing from the exit code. A run without -resume carries none.
	ResumeDecision *etlbatchslice.ResumeDecision `json:"resumeDecision,omitempty"`
	// Error is set on an argument or run failure, in the same shape the other
	// result-envelope commands use.
	Error *cliFailure `json:"error,omitempty"`
	// SubcommandAdopted is false until the Owner adopts the name. A machine
	// reader must not treat this entry's presence as adoption.
	SubcommandAdopted bool     `json:"subcommandAdopted"`
	Unchecked         []string `json:"unchecked,omitempty"`
	AuthorityLimits   []string `json:"authorityLimits"`
}

// runCandidateBatchCommand is the candidate CLI entry. It parses its own flags
// the way runViewCommand does, calls the same slice function as the direct-Go
// entry, and writes one JSON report.
//
// Exit codes follow the C1 read-only convention: 2 for an argument error, 1 for
// a load/run error, 0 for a complete run, 3 for a run that happened but is not a
// finished result.
func runCandidateBatchCommand(args []string, out io.Writer) (int, error) {
	fs := flag.NewFlagSet(candidateBatchCommand, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	workspacePath := fs.String("workspace", "", "Workspace that declares the Data the input is read through")
	inputPath := fs.String("input", "", "fixed TSV input file")
	outDir := fs.String("out", "", "directory to publish the summary, run record and manifest into")
	expectedPath := fs.String("expected", "", "independent expected summary file to compare the output digest with")
	ratesPath := fs.String("rates", "", "declared conversion-rate TSV, read through etl.rate_row")
	rateFiscalYear := fs.Int("rate-fiscal-year", 0, "fiscal year of the business period the rates apply to")
	rateMonth := fs.Int("rate-month", 0, "month sequence of the business period the rates apply to")
	rateBase := fs.String("rate-base-currency", "", "currency the conversion table converts into")
	asJSON := fs.Bool("json", true, "write one JSON report on stdout")
	// -resume-journal names the append-only journal every published run is
	// recorded in, and -resume asks the resume decision before running: the
	// journal's last record for this run key decides start/resume/refuse
	// (#4411 W7, design §9.2). Without -resume the run starts unconditionally,
	// exactly as before, so existing callers keep working.
	journalPath := fs.String("resume-journal", "", "append-only run journal (JSON lines) to record every published run in; required with -resume")
	resume := fs.Bool("resume", false, "consult the journal's last record for this run key and refuse when the resume conditions do not hold")
	if err := fs.Parse(args); err != nil {
		return batchArgumentError(out, err.Error())
	}
	if fs.NArg() != 0 {
		return batchArgumentError(out, fmt.Sprintf("%s does not take positional arguments: %v",
			candidateBatchCommand, fs.Args()))
	}
	if *resume && strings.TrimSpace(*journalPath) == "" {
		return batchArgumentError(out, "-resume requires -resume-journal, the journal the decision reads")
	}
	if *workspacePath == "" || *inputPath == "" || *outDir == "" || *ratesPath == "" {
		return batchArgumentError(out, candidateBatchCommand+" requires -workspace, -input, -rates and -out")
	}

	input, err := etlbatchslice.ReadInputFile(*inputPath)
	if err != nil {
		return emitBatchReport(out, batchFailure(err), 1)
	}
	rates, err := etlbatchslice.ReadInputFile(*ratesPath)
	if err != nil {
		return emitBatchReport(out, batchFailure(err), 1)
	}
	response, err := etlbatchslice.RunFromWorkspace(etlbatchslice.Request{
		Workspace: *workspacePath,
		Input:     input,
		InputPath: *inputPath,
		Rates:     rates,
		RateOptions: etlbatchslice.RateOptions{
			BaseCurrency:  *rateBase,
			FiscalYear:    *rateFiscalYear,
			MonthSequence: *rateMonth,
		},
		OutDir:        *outDir,
		ResumeJournal: *journalPath,
		Resume:        *resume,
	}, ReadBuildIdentity())
	if err != nil {
		// A resume refusal is a refusal, not a crash: it names the failed
		// conditions in the report so a caller reads why the run did not
		// happen instead of parsing an error string.
		if strings.HasPrefix(err.Error(), "resume refused:") {
			return emitBatchReport(out, batchReport{
				SchemaVersion:     batchSchemaVersion,
				OK:                false,
				Mode:              "cli",
				Verdict:           "refused",
				Reason:            err.Error(),
				InputPath:         *inputPath,
				Identity:          ReadBuildIdentity(),
				SubcommandAdopted: false,
				AuthorityLimits: []string{
					"output-digest-equality-is-not-meaning-acceptance",
					"no-real-database-was-read-or-written",
					"a-verified-manifest-is-not-a-consumer-read",
					"the-subcommand-name-batch-is-not-adopted",
				},
			}, 3)
		}
		return emitBatchReport(out, batchFailure(err), 1)
	}

	report := batchReport{
		SchemaVersion:      batchSchemaVersion,
		OK:                 response.Complete(),
		Mode:               "cli",
		Verdict:            string(response.Record.Verdict),
		Reason:             response.Record.Reason,
		InputPath:          *inputPath,
		InputDigest:        response.Record.InputDigest,
		InputRevision:      response.Record.InputRevision,
		MeaningRevision:    response.Record.MeaningRevision,
		RatesVersion:       response.Record.RatesVersion,
		RateSourceRevision: response.Record.RateSourceRevision,
		RatePeriod:         response.Record.RatePeriod,
		RateBaseCurrency:   response.Record.RateBaseCurrency,
		RulesVersion:       response.Record.RulesVersion,
		ManifestDigest:     response.Manifest.Digest,
		ManifestComplete:   response.Manifest.Complete,
		Identity:           ReadBuildIdentity(),
		SubcommandAdopted:  false,
		Unchecked:          response.Record.Unchecked,
		AuthorityLimits: []string{
			"output-digest-equality-is-not-meaning-acceptance",
			"no-real-database-was-read-or-written",
			"a-verified-manifest-is-not-a-consumer-read",
			"the-subcommand-name-batch-is-not-adopted",
		},
	}
	report.Counts.InputRows = response.Record.Counts.InputRows
	report.Counts.Accepted = response.Record.Counts.Accepted
	report.Counts.Filtered = response.Record.Counts.Filtered
	report.Counts.Undecided = response.Record.Counts.Undecided
	report.Counts.Rejected = response.Record.Counts.Rejected
	report.Counts.Groups = response.Record.Counts.Groups
	report.Counts.DuplicateKeys = response.Record.Counts.DuplicateKeys
	for _, member := range response.Manifest.Members {
		report.Members = append(report.Members, struct {
			Name   string `json:"name"`
			Digest string `json:"digest"`
		}{Name: member.Name, Digest: member.Digest})
	}
	if response.Record.Summary != nil {
		report.OutputDigest = response.Record.Summary.Digest
		report.OutputPath = *outDir
	}
	if *expectedPath != "" {
		expected, readErr := etlbatchslice.ReadInputFile(*expectedPath)
		if readErr != nil {
			return emitBatchReport(out, batchFailure(readErr), 1)
		}
		report.ExpectedPath = *expectedPath
		report.ExpectedDigest = etlbatchslice.DigestOf(expected)
		report.MatchesExpected = report.OutputDigest != "" && report.OutputDigest == report.ExpectedDigest
	}

	if !*asJSON {
		io.WriteString(out, fmt.Sprintf("verdict=%s groups=%d accepted=%d filtered=%d\n",
			report.Verdict, report.Counts.Groups, report.Counts.Accepted, report.Counts.Filtered))
		if report.OutputDigest != "" {
			io.WriteString(out, fmt.Sprintf("output=%s expected=%s matches=%t\n",
				report.OutputDigest, report.ExpectedDigest, report.MatchesExpected))
		}
		if response.Record.Verdict == etlbatchslice.VComplete {
			return 0, nil
		}
		return 3, nil
	}
	code := 0
	if response.Record.Verdict != etlbatchslice.VComplete {
		code = 3
	}
	return emitBatchReport(out, report, code)
}

// batchArgumentError writes the INVALID_ARGUMENT envelope, so the candidate entry
// fails the same way the advertised read-only commands do.
func batchArgumentError(out io.Writer, message string) (int, error) {
	report := batchReport{
		SchemaVersion:     batchSchemaVersion,
		Mode:              "cli",
		SubcommandAdopted: false,
		AuthorityLimits:   []string{"the-subcommand-name-batch-is-not-adopted"},
	}
	report.Error = &cliFailure{Code: resultCodeInvalidArgument, Message: message}
	return emitBatchReport(out, report, 2)
}

func batchFailure(err error) batchReport {
	report := batchReport{
		SchemaVersion:     batchSchemaVersion,
		Mode:              "cli",
		SubcommandAdopted: false,
		AuthorityLimits:   []string{"the-subcommand-name-batch-is-not-adopted"},
	}
	report.Error = &cliFailure{Code: "BATCH_FAILED", Message: err.Error()}
	return report
}

func emitBatchReport(out io.Writer, report batchReport, code int) (int, error) {
	encoder := json.NewEncoder(out)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(report); err != nil {
		return code, err
	}
	return code, nil
}
