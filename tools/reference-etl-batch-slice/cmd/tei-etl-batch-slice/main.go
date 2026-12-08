// Command tei-etl-batch-slice is the direct-Go entry of the first ETL/Batch
// slice (#4410, design §12.3 and §14 W5).
//
// It is one of the two entries the design compares. The other is the CLI entry
// (`tei batch`, a candidate name that is not adopted: O-02 is an Owner decision,
// so this command is not added to cmd/tei's acceptedCommands). Both entries call
// the same function in tools/reference-etl-batch-slice; the comparison below and
// the test beside it keep the five columns of design §12.3 apart:
//
//	Input            the digest of the input file bytes
//	Expected         examples/etl-first-slice/expected/order-summary.tsv (hand-computed)
//	Actual output    the digest of the published order-summary.tsv
//	Artifacts        each manifest member's digest (run.json differs by attempt)
//	Execution        this binary's build identity
//
// A matching output digest is not the acceptance of a business meaning, not a
// real-database claim, and not proof that a Consumer read the output.
//
// Exit codes: 0 complete, 1 error, 3 partial or unavailable (a run happened but
// is not a finished result).
package main

import (
	"debug/buildinfo"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"runtime"
	"strings"

	"tei/internal/artifact"
	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

// SchemaVersion identifies this command's JSON output. It is not the package's
// record schema: a caller reading stdout reads this one.
const SchemaVersion = "tei.reference.etl-batch-slice-cli/v0"

// Report is the JSON answer. Fields mirror design §12.3 so the two-entry
// comparison is read from one document instead of from log prose.
type Report struct {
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
	RulesVersion    string `json:"rulesVersion"`

	// Expected is the declared independent expected file and its digest. It is
	// read from the file, never produced by this run.
	ExpectedPath   string `json:"expectedPath,omitempty"`
	ExpectedDigest string `json:"expectedDigest,omitempty"`
	// OutputDigest is the digest of what this run published. It is compared with
	// ExpectedDigest; neither is compared with the other entry's run.json.
	OutputDigest string `json:"outputDigest,omitempty"`
	OutputPath   string `json:"outputPath,omitempty"`
	// MatchesExpected is true only when both digests are present and equal.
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

	Identity artifact.CLIBuildIdentity `json:"identity"`
	// Unchecked names what this run did not decide, so a green verdict is not
	// read as "the data is valid".
	Unchecked []string `json:"unchecked,omitempty"`
	// Authority limits repeat the non-claims in the machine-readable answer, the
	// way the read-only CLI commands do.
	AuthorityLimits []string `json:"authorityLimits"`
}

func main() {
	workspacePath := flag.String("workspace", "", "Workspace that declares the Data the input is read through")
	inputPath := flag.String("input", "", "fixed TSV input file")
	outDir := flag.String("out", "", "directory to publish the summary, run record and manifest into")
	expectedPath := flag.String("expected", "", "independent expected summary file to compare the output digest with")
	ratesPath := flag.String("rates", "", "declared conversion-rate TSV, read through etl.rate_row")
	rateFiscalYear := flag.Int("rate-fiscal-year", 0, "fiscal year of the business period the rates apply to")
	rateMonth := flag.Int("rate-month", 0, "month sequence of the business period the rates apply to")
	rateBase := flag.String("rate-base-currency", "", "currency the conversion table converts into")
	resume := flag.Bool("resume", false, "consult the journal named by -resume-journal before starting; a refused run names the failed condition")
	resumeJournal := flag.String("resume-journal", "", "append-only journal (run-journal.jsonl) this run appends to and, with -resume, consults before starting")
	asJSON := flag.Bool("json", true, "write one JSON report on stdout")
	flag.Parse()
	if *workspacePath == "" || *inputPath == "" || *outDir == "" || *ratesPath == "" {
		fail(fmt.Errorf("-workspace, -input, -rates and -out are required"), 2)
	}
	if *resume && *resumeJournal == "" {
		fail(fmt.Errorf("-resume requires -resume-journal: there is no history to consult without it"), 2)
	}
	if flag.NArg() != 0 {
		fail(fmt.Errorf("positional arguments are not accepted: %s", strings.Join(flag.Args(), " ")), 2)
	}

	input, err := etlbatchslice.ReadInputFile(*inputPath)
	if err != nil {
		fail(err, 1)
	}
	rates, err := etlbatchslice.ReadInputFile(*ratesPath)
	if err != nil {
		fail(err, 1)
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
		Resume:        *resume,
		ResumeJournal: *resumeJournal,
	}, identity())
	if err != nil {
		// A refused resume is not a program failure: the run was decided, and
		// the decision names the failed condition. The CLI entry reports it the
		// same way (verdict refused, exit 3); mirror that here so both entries
		// answer identically.
		if strings.HasPrefix(err.Error(), "resume refused: ") {
			refused := Report{
				SchemaVersion:   SchemaVersion,
				OK:              false,
				Mode:            "direct-go",
				Verdict:         "refused",
				Reason:          err.Error(),
				InputPath:       *inputPath,
				AuthorityLimits: []string{"the-cli-subcommand-name-batch-is-not-adopted"},
			}
			encoder := json.NewEncoder(os.Stdout)
			encoder.SetIndent("", "  ")
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(refused); err != nil {
				fail(err, 1)
			}
			os.Exit(3)
		}
		fail(err, 1)
	}

	report := Report{
		SchemaVersion:    SchemaVersion,
		OK:               response.Complete(),
		Mode:             "direct-go",
		Verdict:          string(response.Record.Verdict),
		Reason:           response.Record.Reason,
		InputPath:        *inputPath,
		InputDigest:      response.Record.InputDigest,
		InputRevision:    response.Record.InputRevision,
		MeaningRevision:  response.Record.MeaningRevision,
		RatesVersion:     response.Record.RatesVersion,
		RulesVersion:     response.Record.RulesVersion,
		ManifestDigest:   response.Manifest.Digest,
		ManifestComplete: response.Manifest.Complete,
		Identity:         response.Record.Identity,
		Unchecked:        response.Record.Unchecked,
		AuthorityLimits: []string{
			"output-digest-equality-is-not-meaning-acceptance",
			"no-real-database-was-read-or-written",
			"a-verified-manifest-is-not-a-consumer-read",
			"the-cli-subcommand-name-batch-is-not-adopted",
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
		expected, err := os.ReadFile(*expectedPath)
		if err != nil {
			fail(err, 1)
		}
		report.ExpectedPath = *expectedPath
		report.ExpectedDigest = etlbatchslice.DigestOf(expected)
		report.MatchesExpected = report.OutputDigest != "" && report.OutputDigest == report.ExpectedDigest
	}

	if !*asJSON {
		fmt.Fprintf(os.Stdout, "verdict=%s counts=%+v\n", report.Verdict, report.Counts)
		if report.OutputDigest != "" {
			fmt.Fprintf(os.Stdout, "output=%s expected=%s matches=%t\n",
				report.OutputDigest, report.ExpectedDigest, report.MatchesExpected)
		}
	} else {
		encoder := json.NewEncoder(os.Stdout)
		encoder.SetIndent("", "  ")
		encoder.SetEscapeHTML(false)
		if err := encoder.Encode(report); err != nil {
			fail(err, 1)
		}
	}
	switch response.Record.Verdict {
	case etlbatchslice.VComplete:
		os.Exit(0)
	default:
		os.Exit(3)
	}
}

// identity mirrors cmd/tei's cliBuildIdentity: it reports what the toolchain
// stamped into this binary, not what the checkout contains. It is a separate
// implementation because cmd/tei is package main and its helper is not
// importable; the two are compared by the two-entry test, not merged.
func identity() artifact.CLIBuildIdentity {
	id := artifact.CLIBuildIdentity{
		SchemaVersion: "tei.cli.version/v0",
		GoVersion:     runtime.Version(),
		GOOS:          runtime.GOOS,
		GOARCH:        runtime.GOARCH,
		Source:        "unavailable",
	}
	info, err := buildinfo.ReadFile(os.Args[0])
	if err != nil {
		return id
	}
	if info.GoVersion != "" {
		id.GoVersion = info.GoVersion
	}
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			id.VCSRevision = setting.Value
		case "vcs.modified":
			id.VCSModified = setting.Value == "true"
		}
	}
	if id.VCSRevision != "" {
		id.Source = "build-info"
	}
	return id
}

func fail(err error, code int) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(code)
}
