package ael

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"sort"
	"strings"
	"time"
)

// VerifyKind is the wire identifier of the verification report.
const VerifyKind = "tei.ael.verify/v0"

// Verification statuses.
const (
	VerifyPassed = "passed"
	VerifyFailed = "failed"
	VerifyNotRun = "not-run"
	// VerifyPartial means every selected condition passed, but others were not run.
	VerifyPartial = "partial"
)

// defaultVerificationTimeout bounds one command run when the declaration names
// no timeout. A verification that hangs is a failed verification, not an
// invitation to wait forever.
const defaultVerificationTimeout = 10 * time.Minute

// Bound waits for output pipes inherited by descendants of the command.
// This does not terminate or isolate the entire process tree.
const verificationWaitDelay = time.Second

// maxVerificationOutput is how much of a failed command's output the report
// keeps. The whole output would make the report unbounded.
const maxVerificationOutput = 8 * 1024

// VerificationRun is the result of one verification condition.
type VerificationRun struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Command     string `json:"command,omitempty"`
	Expectation string `json:"expectation"`
	ExitCode    int    `json:"exitCode,omitempty"`
	DurationMs  int64  `json:"durationMs"`
	Detail      string `json:"detail,omitempty"`
	Output      string `json:"output,omitempty"`
}

// VerifySummary counts the outcomes of one verify run.
type VerifySummary struct {
	Total  int `json:"total"`
	Passed int `json:"passed"`
	Failed int `json:"failed"`
	NotRun int `json:"notRun"`
}

// VerifyReport is the answer of one verify run.
type VerifyReport struct {
	Kind string `json:"kind"`
	Root string `json:"root"`
	// Module and Scope are the scan Verify actually judged. verify runs the
	// declared commands in this root, so the report has to say which repository
	// and which read scope the conditions were exercised against.
	Module      string            `json:"module"`
	Scope       ScanScope         `json:"scope"`
	Declaration DeclarationRef    `json:"declaration"`
	Summary     VerifySummary     `json:"summary"`
	Status      string            `json:"status"`
	Results     []VerificationRun `json:"results"`
}

// Verify runs every verification condition in the declaration and reports
// whether each one was observed to hold. test-presence checks that the named
// test exists in the scanned source; command runs the declared argv in the
// repository root, without a shell, and compares the exit code and the
// requested output substring.
//
// only, when not empty, runs exactly the named verification and reports the
// others as not-run. It exists so a reviewer can re-run one condition without
// paying for the whole set.
func Verify(doc *Document, declarationPath, declarationDigest, root, only string) (VerifyReport, error) {
	if len(doc.Verifications) == 0 {
		return VerifyReport{}, fmt.Errorf("no verification conditions declared")
	}
	if only != "" {
		found := false
		for _, verification := range doc.Verifications {
			if verification.ID == only {
				found = true
				break
			}
		}
		if !found {
			return VerifyReport{}, fmt.Errorf("unknown verification ID %q", only)
		}
	}
	graph, err := Scan(root, doc)
	if err != nil {
		return VerifyReport{}, err
	}
	report := VerifyReport{
		Kind:        VerifyKind,
		Root:        graph.Root,
		Module:      graph.Module,
		Scope:       graph.Scope,
		Declaration: DeclarationRef{Path: declarationPath, Digest: declarationDigest, Name: doc.Name},
		Results:     []VerificationRun{},
	}
	for _, verification := range doc.Verifications {
		if only != "" && verification.ID != only {
			report.Results = append(report.Results, VerificationRun{
				ID:          verification.ID,
				Kind:        verification.Kind,
				Status:      VerifyNotRun,
				Expectation: "not selected",
			})
			continue
		}
		report.Results = append(report.Results, runVerification(verification, graph))
	}
	for _, run := range report.Results {
		report.Summary.Total++
		switch run.Status {
		case VerifyPassed:
			report.Summary.Passed++
		case VerifyFailed:
			report.Summary.Failed++
		default:
			report.Summary.NotRun++
		}
	}
	if report.Summary.Failed > 0 {
		report.Status = VerifyFailed
	} else if report.Summary.NotRun > 0 {
		report.Status = VerifyPartial
	} else {
		report.Status = VerifyPassed
	}
	sort.SliceStable(report.Results, func(left, right int) bool {
		return report.Results[left].ID < report.Results[right].ID
	})
	return report, nil
}

func runVerification(verification Verification, graph *Graph) VerificationRun {
	switch verification.Kind {
	case "test-presence":
		return verifyTestPresence(verification, graph)
	case "command":
		return verifyCommand(verification, graph.Root)
	default:
		return VerificationRun{
			ID:          verification.ID,
			Kind:        verification.Kind,
			Status:      VerifyFailed,
			Expectation: "supported verification kind",
			Detail:      fmt.Sprintf("unsupported verification kind %q", verification.Kind),
		}
	}
}

func verifyTestPresence(verification Verification, graph *Graph) VerificationRun {
	run := VerificationRun{
		ID:          verification.ID,
		Kind:        verification.Kind,
		Expectation: fmt.Sprintf("package %s declares test %s", verification.Package, verification.Test),
	}
	pkg := graph.ByImportPath[verification.Package]
	if pkg == nil {
		run.Status = VerifyFailed
		run.Detail = fmt.Sprintf("package %s is not in the scanned source", verification.Package)
		return run
	}
	for _, name := range pkg.TestFunctions {
		if name == verification.Test {
			run.Status = VerifyPassed
			return run
		}
	}
	run.Status = VerifyFailed
	run.Detail = fmt.Sprintf("package %s does not declare test %s", verification.Package, verification.Test)
	return run
}

func verifyCommand(verification Verification, root string) VerificationRun {
	run := VerificationRun{
		ID:          verification.ID,
		Kind:        verification.Kind,
		Command:     strings.Join(append([]string{verification.Command}, verification.Args...), " "),
		Expectation: fmt.Sprintf("exit code %d", verification.ExpectExitCode),
	}
	if verification.ExpectOutputContains != "" {
		run.Expectation += fmt.Sprintf(" and output containing %q", verification.ExpectOutputContains)
	}

	timeout := time.Duration(verification.TimeoutSeconds) * time.Second
	if timeout <= 0 {
		timeout = defaultVerificationTimeout
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	// Execute argv directly, without an implicit shell. Only run trusted
	// declarations: the command inherits the environment and can have side
	// effects. Neither direct argv nor WaitDelay is a sandbox.
	command := exec.CommandContext(ctx, verification.Command, verification.Args...)
	command.Dir = root
	command.WaitDelay = verificationWaitDelay
	output := limitedBuffer{needle: []byte(verification.ExpectOutputContains)}
	command.Stdout = &output
	command.Stderr = &output
	started := time.Now()
	err := command.Run()
	run.DurationMs = time.Since(started).Milliseconds()

	run.ExitCode = 0
	if ctx.Err() == context.DeadlineExceeded {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			run.ExitCode = exit.ExitCode()
		}
		run.Status = VerifyFailed
		run.Detail = fmt.Sprintf("timed out after %s", timeout)
		run.Output = output.tail()
		return run
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		run.Status = VerifyFailed
		run.Detail = "command exited but its output pipes did not close within the wait limit"
		run.Output = output.tail()
		return run
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			run.ExitCode = exit.ExitCode()
		} else {
			run.Status = VerifyFailed
			run.Detail = fmt.Sprintf("could not run %s: %v", verification.Command, err)
			run.Output = output.tail()
			return run
		}
	}
	if run.ExitCode != verification.ExpectExitCode {
		run.Status = VerifyFailed
		run.Detail = fmt.Sprintf("exit code %d, want %d", run.ExitCode, verification.ExpectExitCode)
		run.Output = output.tail()
		return run
	}
	if verification.ExpectOutputContains != "" && !output.matched {
		run.Status = VerifyFailed
		run.Detail = fmt.Sprintf("output does not contain %q", verification.ExpectOutputContains)
		run.Output = output.tail()
		return run
	}
	run.Status = VerifyPassed
	return run
}

// limitedBuffer keeps the actual last maxVerificationOutput bytes for
// diagnostics. Matching is independent of the diagnostic limit and retains
// only the suffix needed to detect a match across successive writes.
type limitedBuffer struct {
	buf       []byte
	truncated bool
	needle    []byte
	carry     []byte
	matched   bool
}

func (b *limitedBuffer) Write(data []byte) (int, error) {
	if len(b.needle) > 0 && !b.matched {
		window := append(b.carry, data...)
		b.matched = bytes.Contains(window, b.needle)
		if b.matched {
			b.carry = nil
		} else {
			keep := min(len(window), len(b.needle)-1)
			b.carry = append(b.carry[:0], window[len(window)-keep:]...)
		}
	}
	if len(data) >= maxVerificationOutput {
		b.truncated = b.truncated || len(b.buf) > 0 || len(data) > maxVerificationOutput
		b.buf = append(b.buf[:0], data[len(data)-maxVerificationOutput:]...)
	} else {
		if overflow := len(b.buf) + len(data) - maxVerificationOutput; overflow > 0 {
			b.truncated = true
			copy(b.buf, b.buf[overflow:])
			b.buf = b.buf[:len(b.buf)-overflow]
		}
		b.buf = append(b.buf, data...)
	}
	return len(data), nil
}

func (b *limitedBuffer) tail() string {
	if b.truncated {
		return "...(truncated)...\n" + string(b.buf)
	}
	return string(b.buf)
}
