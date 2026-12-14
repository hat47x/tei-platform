package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"tei/internal/targetgen"
)

// targetVerification names the file `-verify` reads and the report it produces.
//
// The command runs the executable it built with the caller's records and compares
// the answers the application printed with the answers the caller expects. It
// does not compare them with the in-process evaluator, does not decide that the
// answers are right, and does not grant execution authority: it reports that this
// executable, built in this run, answered this caller's records as the caller
// expected, or where it did not.
const targetVerificationBoundary = "the executable built in this run was asked with the caller's records and answered as the caller expected; this is not Owner acceptance, conformance or execution authority"

// targetVerificationFailedBoundary states the limit of a failed verification:
// the built application did not answer the caller's expectations, so the
// generation was not published.
const targetVerificationFailedBoundary = "the rules were lowered and built, but the executable did not answer the caller's expectations; the generation was not published"

// targetVerificationReport is the verification part of a target result.
type targetVerificationReport struct {
	// File is the path the caller named with -verify.
	File string `json:"file"`
	// SchemaVersion is the version of the case file that was read.
	SchemaVersion string `json:"schemaVersion"`
	// Cases holds each case in the order the file named them.
	Cases []targetgen.VerificationCaseResult `json:"cases"`
	// Agreeing and NotAgreeing count the cases. They add up to the number of
	// cases; a case that could not be asked is not agreement.
	Agreeing    int    `json:"agreeing"`
	NotAgreeing int    `json:"notAgreeing"`
	Boundary    string `json:"boundary"`
}

// passed reports whether every case agreed.
func (r targetVerificationReport) passed() bool {
	return r.NotAgreeing == 0 && len(r.Cases) != 0
}

// validateVerificationSubjects refuses a case file that expects an answer of a
// Rule this run did not lower.
//
// The check runs before the build: a case that names a Rule the application was
// not built with is the caller's wrong expectation, not a disagreement the
// executable can be asked about, and building an application to find that out
// wastes the caller's time. It is a separate refusal from a case that was asked
// and disagreed, so the exit code and the code in the envelope stay apart.
func validateVerificationSubjects(cases targetgen.VerificationCases, rules []targetgen.Rule) error {
	lowered := make(map[string]targetgen.Rule, len(rules))
	for _, rule := range rules {
		lowered[rule.ID] = rule
	}
	for _, one := range cases.Cases {
		for rule := range one.Expect {
			loweredRule, ok := lowered[rule]
			if !ok {
				return fmt.Errorf("verification case %q expects an answer of Rule %s, which this run does not lower", one.Name, rule)
			}
			// This file holds one record per case, so the executable is asked one
			// record. A rule that answers from the relation as a whole cannot be
			// asked that way: accepting the case would compare a record against an
			// answer that was never produced for it, and a run that asked nothing
			// must not read as agreement.
			if loweredRule.RelationUnique || loweredRule.NoOverlap || loweredRule.RowComparison {
				return fmt.Errorf("verification case %q expects an answer of Rule %s, which answers from the relation as a whole; -verify asks one record per case, so this rule cannot be verified here (name only rules about one record, or omit the expectation)", one.Name, rule)
			}
		}
	}
	return nil
}

// readVerificationCases reads the file the caller named. A path that cannot be
// opened is an input the caller named wrongly; a document the command cannot
// use is an argument that is wrong. The two are kept apart the way the other
// commands in this CLI keep them, so a caller knows whether to fix the path or
// the file.
func readVerificationCases(path string) (targetgen.VerificationCases, string, error) {
	file, err := os.Open(path)
	if err != nil {
		return targetgen.VerificationCases{}, resultCodeInputLoadFailed, fmt.Errorf("open the verification cases %s: %w", path, err)
	}
	defer file.Close()
	cases, err := targetgen.DecodeVerificationCases(file)
	if err != nil {
		return targetgen.VerificationCases{}, resultCodeInvalidArgument, err
	}
	return cases, "", nil
}

// verifyBuiltApplication runs the executable this command built with every case
// and compares the printed answers with the expected ones.
//
// The executable is written to a scratch directory beside the output directory,
// with the platform's executable suffix, and removed after the run. The published
// generation is not touched: the caller's records are not artifacts of the
// generation, and reading the application through a separate executable copy
// keeps the manifest bytes the ones the build produced.
func verifyBuiltApplication(parent string, binary []byte, rules []targetgen.Rule, cases targetgen.VerificationCases) (targetgen.VerificationResult, error) {
	if len(binary) == 0 {
		return targetgen.VerificationResult{}, fmt.Errorf("verification needs the executable the build produced, and the build produced none")
	}
	// The executable is started by its full path: the scratch directory is
	// created below the caller's output directory, and a child that runs with
	// its own working directory could not resolve a relative path the same way
	// this process does.
	absoluteParent, err := filepath.Abs(parent)
	if err != nil {
		return targetgen.VerificationResult{}, fmt.Errorf("resolve the directory for the verification run: %w", err)
	}
	dir, err := os.MkdirTemp(absoluteParent, ".tei-target-verify-")
	if err != nil {
		return targetgen.VerificationResult{}, fmt.Errorf("make a directory for the verification run: %w", err)
	}
	defer os.RemoveAll(dir)

	run, err := builtApplicationRunner(dir, binary)
	if err != nil {
		return targetgen.VerificationResult{}, err
	}
	return targetgen.VerifyCases(rules, run, cases)
}

// builtApplicationRunner writes the built executable into dir and returns the
// function that asks it one record.
//
// The application's command line is `app <record.json>`: it prints one answer
// per Rule and nothing else. The record is written as a separate file per case,
// so one case cannot see another's values.
func builtApplicationRunner(dir string, binary []byte) (func([]byte) (map[string]string, error), error) {
	name := targetgen.BinaryName
	if runtime.GOOS == "windows" {
		// A Windows executable is started by its path; the extension is not
		// part of the generation's file name, so the copy adds it here.
		name += ".exe"
	}
	binaryPath := filepath.Join(dir, name)
	if err := os.WriteFile(binaryPath, binary, 0o755); err != nil {
		return nil, fmt.Errorf("write the built executable for the verification run: %w", err)
	}
	recordFiles := 0
	return func(recordJSON []byte) (map[string]string, error) {
		recordPath := filepath.Join(dir, fmt.Sprintf("record-%d.json", recordFiles))
		recordFiles++
		if err := os.WriteFile(recordPath, recordJSON, 0o600); err != nil {
			return nil, fmt.Errorf("write the record of the verification run: %w", err)
		}
		command := exec.Command(binaryPath, recordPath)
		command.Dir = dir
		var stdout, stderr bytes.Buffer
		command.Stdout = &stdout
		command.Stderr = &stderr
		if err := command.Run(); err != nil {
			var exit *exec.ExitError
			if errors.As(err, &exit) {
				return nil, fmt.Errorf("the built application exited with code %d: %s", exit.ExitCode(), bytes.TrimSpace(stderr.Bytes()))
			}
			return nil, fmt.Errorf("run the built application: %w", err)
		}
		answers, err := targetgen.ParseAnswers(&stdout)
		if err != nil {
			return nil, err
		}
		return answers, nil
	}, nil
}
