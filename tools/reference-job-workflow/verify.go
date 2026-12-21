package jobflow

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	etlbatchslice "tei/tools/reference-etl-batch-slice"
)

func samePath(first, second string) bool {
	firstAbs, err := filepath.Abs(first)
	if err != nil {
		firstAbs = first
	}
	secondAbs, err := filepath.Abs(second)
	if err != nil {
		secondAbs = second
	}
	firstClean := filepath.Clean(firstAbs)
	secondClean := filepath.Clean(secondAbs)
	if firstClean == secondClean || runtime.GOOS != "windows" {
		return firstClean == secondClean
	}
	if !strings.EqualFold(firstClean, secondClean) {
		return false
	}
	// On Windows, ask the filesystem whether the existing names identify the
	// same object. Some NTFS directories are case-sensitive; folding every
	// path unconditionally can otherwise accept distinct files.
	firstInfo, firstErr := os.Stat(firstClean)
	secondInfo, secondErr := os.Stat(secondClean)
	if firstErr != nil || secondErr != nil {
		return false
	}
	return os.SameFile(firstInfo, secondInfo)
}

// VerifySchemaVersion is the verify report's envelope version.
const VerifySchemaVersion = "tei.reference.job-workflow.verify/v0"

// VerifyOptions names what to verify. A run key selects the journal record; a
// run directory selects the attempt directly. Both may be given, in which case
// the two must agree.
type VerifyOptions struct {
	SpecPath    string
	JournalPath string
	RunKey      string
	RunDir      string
	BaseDir     string
}

// Check is one independently readable assertion. Checks are not folded into a
// single "verified": a reader sees which condition held.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// VerifyReport is the answer to "is what this run reported still what is on
// disk, and did it publish a set that reads back?".
type VerifyReport struct {
	SchemaVersion   string   `json:"schemaVersion"`
	Mode            string   `json:"mode"`
	OK              bool     `json:"ok"`
	RunKey          string   `json:"runKey"`
	Attempt         int      `json:"attempt"`
	SpecID          string   `json:"specId"`
	SpecRevision    string   `json:"specRevision"`
	SpecDigest      string   `json:"specDigest"`
	Verdict         string   `json:"verdict"`
	Checks          []Check  `json:"checks"`
	Problems        []string `json:"problems,omitempty"`
	Unchecked       []string `json:"unchecked,omitempty"`
	AuthorityLimits []string `json:"authorityLimits"`
	Error           *Failure `json:"error,omitempty"`
}

func verifyFailure(code, format string, args ...any) VerifyReport {
	return VerifyReport{
		SchemaVersion:   VerifySchemaVersion,
		Mode:            "verify",
		Error:           &Failure{Code: code, Message: fmt.Sprintf(format, args...)},
		AuthorityLimits: authorityLimits,
	}
}

// Verify re-reads a recorded attempt. The run record is the claim; this
// function only reports what it could observe now.
func Verify(options VerifyOptions) (VerifyReport, error) {
	if options.JournalPath == "" || options.RunKey == "" {
		return verifyFailure("VERIFY_INPUT_REQUIRED", "verify needs -journal and -run-key; a run directory alone carries no claim to verify"), fmt.Errorf("verify needs -journal and -run-key")
	}
	report := VerifyReport{
		SchemaVersion:   VerifySchemaVersion,
		Mode:            "verify",
		RunKey:          options.RunKey,
		AuthorityLimits: authorityLimits,
	}
	if options.SpecPath == "" {
		report.Unchecked = append(report.Unchecked, "definition-not-compared")
	}
	var record RunRecord
	var found bool
	if options.JournalPath != "" && options.RunKey != "" {
		journal := OpenJournal(options.JournalPath)
		last, ok, err := journal.LastForRunKey(options.RunKey)
		if err != nil {
			report.Error = &Failure{Code: "JOURNAL_UNREADABLE", Message: err.Error()}
			return report, err
		}
		if !ok {
			report.Error = &Failure{Code: "RUN_NOT_FOUND", Message: fmt.Sprintf("run %q is not in the journal %q", options.RunKey, options.JournalPath)}
			return report, fmt.Errorf("run %q is not in the journal", options.RunKey)
		}
		record = last
		found = true
		report.RunKey = record.RunKey
		report.Attempt = record.Attempt
		report.SpecID = record.SpecID
		report.SpecRevision = record.SpecRevision
		report.SpecDigest = record.SpecDigest
		report.Verdict = record.Verdict
		report.Checks = append(report.Checks, Check{Name: "journal-record", OK: true,
			Detail: fmt.Sprintf("attempt %d, verdict %s, recorded at %s", record.Attempt, record.Verdict, record.FinishedAt.Format(time.RFC3339))})
	}
	if found {
		report = verifyRecord(report, record, options)
	}
	report.OK = len(report.Problems) == 0 && allChecksOK(report.Checks) && report.Error == nil
	return report, nil
}

func allChecksOK(checks []Check) bool {
	for _, check := range checks {
		if !check.OK {
			return false
		}
	}
	return true
}

func verifyRecord(report VerifyReport, record RunRecord, options VerifyOptions) VerifyReport {
	// 0. The attempt must have been a completed attempt. Verifying the
	// artifacts of a failed or running attempt is useful, but the answer is
	// not "ok".
	if record.Verdict != VerdictComplete {
		report.Checks = append(report.Checks, Check{Name: "attempt-verdict-complete", OK: false,
			Detail: fmt.Sprintf("the recorded verdict is %s", record.Verdict)})
		report.Problems = append(report.Problems, fmt.Sprintf("the attempt did not complete (verdict %s); its outputs are not a finished result", record.Verdict))
	} else {
		report.Checks = append(report.Checks, Check{Name: "attempt-verdict-complete", OK: true, Detail: VerdictComplete})
	}
	// 0b. A named run directory must be the one the attempt recorded.
	if options.RunDir != "" {
		if record.RunDir == "" {
			report.Checks = append(report.Checks, Check{Name: "run-directory-matches", OK: false,
				Detail: "the record carries no run directory"})
			report.Problems = append(report.Problems, "the record carries no run directory to compare with")
		} else if !samePath(record.RunDir, options.RunDir) {
			report.Checks = append(report.Checks, Check{Name: "run-directory-matches", OK: false,
				Detail: fmt.Sprintf("record %s, supplied %s", record.RunDir, options.RunDir)})
			report.Problems = append(report.Problems, "the supplied run directory is not the one the attempt recorded")
		} else {
			report.Checks = append(report.Checks, Check{Name: "run-directory-matches", OK: true, Detail: record.RunDir})
		}
	}
	// 1. The definition the run claims to have used is still the one the
	// caller named, when a caller names one.
	if options.SpecPath != "" {
		spec, _, path, err := loadFrom(Options{SpecPath: options.SpecPath, BaseDir: options.BaseDir})
		if err != nil {
			report.Checks = append(report.Checks, Check{Name: "definition-readable", OK: false, Detail: err.Error()})
			report.Problems = append(report.Problems, "definition: "+err.Error())
		} else {
			digest, digestErr := spec.Digest()
			if digestErr != nil {
				report.Checks = append(report.Checks, Check{Name: "definition-readable", OK: false, Detail: digestErr.Error()})
				report.Problems = append(report.Problems, "definition digest: "+digestErr.Error())
			} else if digest != record.SpecDigest {
				report.Checks = append(report.Checks, Check{Name: "definition-revision-matches", OK: false,
					Detail: fmt.Sprintf("record digest %s, current definition %s (%s)", record.SpecDigest, digest, path)})
				report.Problems = append(report.Problems, "the current definition is not the one the attempt used")
			} else {
				report.Checks = append(report.Checks, Check{Name: "definition-revision-matches", OK: true, Detail: digest})
			}
		}
	}
	// 2. Every output the attempt reported is still the same bytes.
	outputsOK := true
	outputCount := 0
	for _, step := range record.Steps {
		for _, output := range step.Outputs {
			outputCount++
			observed, err := observeOutput(output.Name, output.Path)
			if err != nil {
				outputsOK = false
				report.Problems = append(report.Problems, fmt.Sprintf("step %q output %q: %v", step.ID, output.Name, err))
				continue
			}
			if observed.Digest != output.Digest || observed.Bytes != output.Bytes {
				outputsOK = false
				report.Problems = append(report.Problems, fmt.Sprintf("step %q output %q changed: recorded %s/%d, now %s/%d",
					step.ID, output.Name, output.Digest, output.Bytes, observed.Digest, observed.Bytes))
			}
		}
	}
	report.Checks = append(report.Checks, Check{Name: "reported-outputs-unchanged", OK: outputsOK,
		Detail: fmt.Sprintf("%d outputs re-observed", outputCount)})
	// 2b. A fan-out step's aggregate record names the per-item stdout/stderr
	// digests it observed. Re-observe them: the aggregate's own digest is
	// checked above, but an item stream can change without changing it.
	for _, step := range record.Steps {
		for _, output := range step.Outputs {
			if output.Name != "items" || step.Kind != KindFanout {
				continue
			}
			ok, detail, problems := verifyFanoutItems(step.ID, output.Path)
			for _, problem := range problems {
				report.Problems = append(report.Problems, problem)
			}
			report.Checks = append(report.Checks, Check{Name: "fanout-items:" + step.ID, OK: ok, Detail: detail})
		}
	}
	hasPublication := false
	for _, step := range record.Steps {
		if step.PublicationDir != "" {
			hasPublication = true
		}
	}
	if outputCount == 0 && !hasPublication {
		// A "verified" answer with nothing observed would be an empty success.
		report.Problems = append(report.Problems, "the attempt reports no output and no publication; there is nothing to verify")
		report.Checks = append(report.Checks, Check{Name: "evidence-present", OK: false,
			Detail: "no output or publication was recorded"})
	} else {
		report.Checks = append(report.Checks, Check{Name: "evidence-present", OK: true,
			Detail: fmt.Sprintf("%d outputs, publication=%t", outputCount, hasPublication)})
	}
	// 3. Every ETL step published a set that still reads back. The check
	// calls the producer's own verifier; this function does not reimplement
	// the manifest rules.
	for _, step := range record.Steps {
		if step.PublicationDir == "" {
			continue
		}
		if step.Status != StepSucceeded {
			report.Checks = append(report.Checks, Check{Name: "publication:" + step.ID, OK: false,
				Detail: "the step did not succeed; its publication is not verified as a complete set"})
			report.Problems = append(report.Problems, fmt.Sprintf("step %q did not succeed, so its publication is not a complete set", step.ID))
			continue
		}
		verification, err := etlbatchslice.VerifyPublished(step.PublicationDir)
		if err != nil {
			report.Checks = append(report.Checks, Check{Name: "publication:" + step.ID, OK: false, Detail: err.Error()})
			report.Problems = append(report.Problems, fmt.Sprintf("step %q publication: %v", step.ID, err))
			continue
		}
		if len(verification.Problems) > 0 {
			sorted := append([]string(nil), verification.Problems...)
			sort.Strings(sorted)
			report.Checks = append(report.Checks, Check{Name: "publication:" + step.ID, OK: false, Detail: strings.Join(sorted, "; ")})
			report.Problems = append(report.Problems, fmt.Sprintf("step %q publication: %s", step.ID, strings.Join(sorted, "; ")))
			continue
		}
		report.Checks = append(report.Checks, Check{Name: "publication:" + step.ID, OK: true, Detail: "manifest members, generation and record binding agree"})
	}
	// 4. The attempt's verdict and the journal must agree with the submission
	// itself: a "complete" attempt with a failed step is contradictory.
	consistent := true
	for _, step := range record.Steps {
		if record.Verdict == VerdictComplete && step.Status != StepSucceeded {
			consistent = false
			report.Problems = append(report.Problems, fmt.Sprintf("the attempt is recorded complete but step %q is %s", step.ID, step.Status))
		}
	}
	report.Checks = append(report.Checks, Check{Name: "attempt-verdict-consistent", OK: consistent, Detail: record.Verdict})
	sort.Strings(report.Unchecked)
	return report
}
