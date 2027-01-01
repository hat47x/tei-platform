package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"time"
)

// Actual is the observed execution summary. It is evidence, not a new
// expectation.
type Actual struct {
	ExitCode     int    `json:"exitCode"`
	StdoutSHA256 string `json:"stdoutSha256"`
	StderrSHA256 string `json:"stderrSha256"`
	StdoutTail   string `json:"stdoutTail"`
	StderrTail   string `json:"stderrTail"`
	StdoutBytes  int    `json:"stdoutBytes"`
	StderrBytes  int    `json:"stderrBytes"`
}

// CaseResult is one PASS, FAIL, ERROR or NOT RUN.
//
// NOT RUN means the example declared its environment and the machine did not
// supply it. It is neither a pass nor a failure: nothing was observed.
type CaseResult struct {
	CaseID     string   `json:"caseId"`
	Constraint string   `json:"constraint"`
	Kind       string   `json:"kind"`
	Line       int      `json:"line"`
	Status     string   `json:"status"`
	Executed   bool     `json:"executed"`
	DurationMs int64    `json:"durationMs"`
	Argv       []string `json:"argv"`
	Cwd        string   `json:"cwd"`
	Requires   Requires `json:"requires,omitempty"`
	Expected   Expect   `json:"expected"`
	Actual     *Actual  `json:"actual,omitempty"`
	Failures   []string `json:"failures,omitempty"`
	Error      string   `json:"error,omitempty"`
	// NotRunReason names what was missing when the status is NOT RUN.
	NotRunReason string `json:"notRunReason,omitempty"`
}

// Summary counts cases by status.
type Summary struct {
	Total   int `json:"total"`
	Passed  int `json:"passed"`
	Failed  int `json:"failed"`
	Errored int `json:"errored"`
	NotRun  int `json:"notRun"`
	// Executed is the number of cases that actually ran, whatever their
	// result. It exists so a reader can tell "checked" from "not executed".
	Executed int `json:"executed"`
}

// Report is the machine-readable result for one README.
type Report struct {
	Format        string       `json:"format"`
	Readme        string       `json:"readme"`
	SectionLine   int          `json:"sectionLine"`
	SectionSHA256 string       `json:"sectionSha256"`
	Cases         []CaseResult `json:"cases"`
	Summary       Summary      `json:"summary"`
	Authority     string       `json:"authority"`
	SelectedCase  string       `json:"selectedCase,omitempty"`
	ExcludedCases int          `json:"excludedCases,omitempty"`
}

type readmeError struct {
	Readme string `json:"readme"`
	Error  string `json:"error"`
}

type multiReport struct {
	Format    string        `json:"format"`
	Reports   []Report      `json:"reports"`
	Errors    []readmeError `json:"errors"`
	Summary   Summary       `json:"summary"`
	Authority string        `json:"authority"`
}

const authorityNote = "verification-only: 観測した範囲の一致だけを言い、意味受理・配備・認可・副作用の不在を意味しない"

func checkREADME(ctx context.Context, readme, root string, defaultTimeoutSeconds int) (*Report, error) {
	return checkREADMECase(ctx, readme, root, defaultTimeoutSeconds, "", "")
}

func checkREADMECase(ctx context.Context, readme, root string, defaultTimeoutSeconds int, caseID, sectionPin string) (*Report, error) {
	doc, err := parseREADME(readme, root, defaultTimeoutSeconds)
	if err != nil {
		return nil, err
	}
	if sectionPin != "" && doc.SectionSHA256 != sectionPin {
		return nil, fmt.Errorf("README section changed: expected SHA-256 %s, actual %s; list cases again", sectionPin, doc.SectionSHA256)
	}
	cases := doc.Cases
	excluded := 0
	if caseID != "" {
		cases = nil
		for _, c := range doc.Cases {
			if c.CaseID == caseID {
				cases = []ParsedCase{c}
				break
			}
		}
		if len(cases) == 0 {
			return nil, fmt.Errorf("case ID %q was not found", caseID)
		}
		excluded = len(doc.Cases) - 1
	}
	report := &Report{
		Format:        resultFormat,
		Readme:        doc.Path,
		SectionLine:   doc.SectionLine,
		SectionSHA256: doc.SectionSHA256,
		Authority:     authorityNote,
		SelectedCase:  caseID,
		ExcludedCases: excluded,
	}
	for _, parsed := range cases {
		report.Cases = append(report.Cases, runCase(ctx, parsed))
	}
	report.Summary = summarize(report.Cases)
	return report, nil
}

// missingEnvironment names the declared environment variables that the
// machine does not supply. An empty result means the example can run.
func missingEnvironment(requires Requires) []string {
	var missing []string
	for _, name := range requires.Env {
		if name == "" {
			continue
		}
		if strings.TrimSpace(os.Getenv(name)) == "" {
			missing = append(missing, name)
		}
	}
	return missing
}

func runCase(ctx context.Context, parsed ParsedCase) CaseResult {
	result := CaseResult{
		CaseID:     parsed.CaseID,
		Constraint: parsed.Constraint,
		Kind:       parsed.Kind,
		Line:       parsed.Line,
		Argv:       parsed.Argv,
		Cwd:        parsed.CwdAbs,
		Requires:   parsed.Requires,
		Expected:   parsed.Expect,
		Status:     "ERROR",
	}
	if len(parsed.Requires.Env) > 0 {
		if missing := missingEnvironment(parsed.Requires); len(missing) > 0 {
			result.Status = "NOT RUN"
			result.NotRunReason = fmt.Sprintf("%s（未設定: %s）", parsed.Requires.Reason, strings.Join(missing, ", "))
			return result
		}
	}
	timeout := parsed.TimeoutSeconds
	if timeout == 0 {
		timeout = defaultTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeout)*time.Second)
	defer cancel()

	started := time.Now()
	var stdout, stderr cappedBuffer
	stdout.max = 4 << 20
	stderr.max = 4 << 20
	cmd := exec.CommandContext(runCtx, parsed.Argv[0], parsed.Argv[1:]...)
	cmd.Dir = parsed.CwdAbs
	cmd.WaitDelay = time.Second
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	result.Executed = cmd.Process != nil
	result.DurationMs = time.Since(started).Milliseconds()

	sumOut := sha256.Sum256(stdout.Bytes())
	sumErr := sha256.Sum256(stderr.Bytes())
	result.Actual = &Actual{
		ExitCode:     0,
		StdoutSHA256: hex.EncodeToString(sumOut[:]),
		StderrSHA256: hex.EncodeToString(sumErr[:]),
		StdoutTail:   tail(stdout.String(), 2000),
		StderrTail:   tail(stderr.String(), 2000),
		StdoutBytes:  stdout.Len(),
		StderrBytes:  stderr.Len(),
	}
	if len(parsed.Requires.Env) > 0 {
		// Child output may include credentials even when they were not in argv.
		result.Actual.StdoutTail = ""
		result.Actual.StderrTail = ""
	}

	if runCtx.Err() == context.DeadlineExceeded {
		result.Error = fmt.Sprintf("timeout: %d秒を超えた", timeout)
		return result
	}
	if runCtx.Err() != nil {
		result.Error = fmt.Sprintf("command context: %v", runCtx.Err())
		result.Actual.ExitCode = -1
		return result
	}
	if errors.Is(err, exec.ErrWaitDelay) {
		result.Error = "command output pipes did not close within the wait limit"
		result.Actual.ExitCode = -1
		return result
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			result.Actual.ExitCode = exitErr.ExitCode()
			if !exitErr.Exited() || result.Actual.ExitCode < 0 {
				result.Error = "command terminated without a normal exit code"
				return result
			}
		} else {
			result.Error = fmt.Sprintf("コマンドを実行できない: %v", err)
			result.Actual.ExitCode = -1
			return result
		}
	}

	failures := compare(result.Expected, *result.Actual, stdout.String(), stderr.String(), stdout.Truncated(), stderr.Truncated())
	if len(parsed.Requires.Env) > 0 && len(failures) > 0 {
		// Assertion diagnostics can quote child output, including credentials.
		failures = []string{"exit code or output did not match; diagnostics withheld for an environment-dependent case"}
	}
	result.Failures = failures
	if len(failures) == 0 {
		result.Status = "PASS"
	} else {
		result.Status = "FAIL"
	}
	return result
}

func compare(expected Expect, actual Actual, stdout, stderr string, stdoutTruncated, stderrTruncated bool) []string {
	var failures []string
	if expected.ExitCode != nil {
		if actual.ExitCode != *expected.ExitCode {
			failures = append(failures, fmt.Sprintf("exitCode: expected %d, actual %d", *expected.ExitCode, actual.ExitCode))
		}
	}
	if expected.ExitNonZero && actual.ExitCode <= 0 {
		failures = append(failures, fmt.Sprintf("exitNonZero: expected a positive exit code, actual %d", actual.ExitCode))
	}
	if stdoutTruncated || stderrTruncated {
		failures = append(failures, "output: captured output was truncated; reduce output before asserting")
	}
	if len(expected.StdoutJSONSubset) > 0 || len(expected.StdoutJSONArrayContains) > 0 {
		var decoded any
		jsonOK := true
		if err := decodeStrictJSON(strings.TrimSpace(stdout), &decoded); err != nil {
			jsonOK = false
			prefix := "stdoutJSONSubset"
			if len(expected.StdoutJSONSubset) == 0 {
				prefix = "stdoutJSONArrayContains"
			}
			failures = append(failures, fmt.Sprintf("%s: stdout is not JSON: %v; stdout=%q", prefix, err, excerpt(stdout, 300)))
		}
		if jsonOK {
			for _, diff := range compareJSONSubset("$", expected.StdoutJSONSubset, decoded) {
				failures = append(failures, "stdoutJSONSubset: "+diff)
			}
			for _, spec := range expected.StdoutJSONArrayContains {
				for _, diff := range compareJSONArrayContains(spec, decoded) {
					failures = append(failures, "stdoutJSONArrayContains: "+diff)
				}
			}
		}
	}
	for _, want := range expected.StdoutContains {
		if !strings.Contains(stdout, want) {
			failures = append(failures, fmt.Sprintf("stdoutContains: %q not found", want))
		}
	}
	for _, unwanted := range expected.StdoutNotContains {
		if strings.Contains(stdout, unwanted) {
			failures = append(failures, fmt.Sprintf("stdoutNotContains: %q found", unwanted))
		}
	}
	if expected.StdoutEndsWith != "" {
		if !strings.HasSuffix(strings.TrimRight(stdout, " \t\r\n"), expected.StdoutEndsWith) {
			failures = append(failures, fmt.Sprintf("stdoutEndsWith: %q not at end; stdout tail=%q", expected.StdoutEndsWith, tail(stdout, 300)))
		}
	}
	if expected.StdoutEmpty && strings.TrimSpace(stdout) != "" {
		failures = append(failures, fmt.Sprintf("stdoutEmpty: stdout is not empty: %q", excerpt(stdout, 300)))
	}
	for _, want := range expected.StderrContains {
		if !strings.Contains(stderr, want) {
			failures = append(failures, fmt.Sprintf("stderrContains: %q not found; stderr=%q", want, excerpt(stderr, 300)))
		}
	}
	return failures
}

func compareJSONSubset(path string, expected, actual any) []string {
	switch want := expected.(type) {
	case json.Number:
		got, ok := actual.(json.Number)
		if !ok {
			return []string{fmt.Sprintf("%s: expected number, actual %T", path, actual)}
		}
		// Compare the exact decimal values, not binary float approximations.
		// An unsupported magnitude fails closed instead of rounding.
		w, wok := new(big.Rat).SetString(string(want))
		g, gok := new(big.Rat).SetString(string(got))
		if !wok || !gok {
			return []string{fmt.Sprintf("%s: number cannot be compared exactly", path)}
		}
		if w.Cmp(g) != 0 {
			return []string{fmt.Sprintf("%s: expected %s, actual %s", path, want, got)}
		}
		return nil
	case map[string]any:
		got, ok := actual.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s: expected object, actual %T", path, actual)}
		}
		var failures []string
		keys := make([]string, 0, len(want))
		for key := range want {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			actualValue, exists := got[key]
			if !exists {
				failures = append(failures, fmt.Sprintf("%s.%s: expected key is missing", path, key))
				continue
			}
			failures = append(failures, compareJSONSubset(path+"."+key, want[key], actualValue)...)
		}
		return failures
	case []any:
		got, ok := actual.([]any)
		if !ok {
			return []string{fmt.Sprintf("%s: expected array, actual %T", path, actual)}
		}
		if len(got) != len(want) {
			return []string{fmt.Sprintf("%s: expected %d elements, actual %d", path, len(want), len(got))}
		}
		var failures []string
		for i := range want {
			failures = append(failures, compareJSONSubset(fmt.Sprintf("%s[%d]", path, i), want[i], got[i])...)
		}
		return failures
	default:
		if !reflect.DeepEqual(expected, actual) {
			return []string{fmt.Sprintf("%s: expected %v, actual %v", path, expected, actual)}
		}
		return nil
	}
}

// compareJSONArrayContains finds at least one array element matching the
// expected subset. The array's length and order are not part of the
// expectation; the selector fields in Match are.
func compareJSONArrayContains(spec JSONArrayContains, root any) []string {
	value, err := lookupJSONPath(root, spec.Path)
	if err != nil {
		return []string{fmt.Sprintf("%q: %v", spec.Path, err)}
	}
	array, ok := value.([]any)
	if !ok {
		return []string{fmt.Sprintf("%q: expected an array, actual %T", spec.Path, value)}
	}
	var bestDiff []string
	bestIndex := -1
	for i, element := range array {
		diffs := compareJSONSubset(fmt.Sprintf("$.%s[%d]", spec.Path, i), spec.Match, element)
		if len(diffs) == 0 {
			return nil
		}
		if bestIndex < 0 || len(diffs) < len(bestDiff) {
			bestDiff = diffs
			bestIndex = i
		}
	}
	if bestIndex < 0 {
		return []string{fmt.Sprintf("%q: array is empty", spec.Path)}
	}
	detail := bestDiff
	if len(detail) > 3 {
		detail = detail[:3]
	}
	return []string{fmt.Sprintf("%q: no element of %d matches the expected subset; closest element[%d]: %s", spec.Path, len(array), bestIndex, strings.Join(detail, "; "))}
}

func lookupJSONPath(root any, path string) (any, error) {
	current := root
	for _, segment := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("path segment %q is not under an object", segment)
		}
		value, exists := object[segment]
		if !exists {
			return nil, fmt.Errorf("path segment %q is missing", segment)
		}
		current = value
	}
	return current, nil
}

func summarize(cases []CaseResult) Summary {
	s := Summary{Total: len(cases)}
	for _, c := range cases {
		if c.Executed {
			s.Executed++
		}
		switch c.Status {
		case "PASS":
			s.Passed++
		case "FAIL":
			s.Failed++
		case "NOT RUN":
			// Not executed, so not a pass and not a failure. Nothing was
			// observed, so nothing may be claimed.
			s.NotRun++
		default:
			s.Errored++
		}
	}
	return s
}

func mergeSummaries(summaries []Summary) Summary {
	var total Summary
	for _, s := range summaries {
		total.Total += s.Total
		total.Passed += s.Passed
		total.Failed += s.Failed
		total.Errored += s.Errored
		total.NotRun += s.NotRun
		total.Executed += s.Executed
	}
	return total
}

func excerpt(s string, max int) string {
	s = strings.TrimSpace(s)
	if len(s) <= max {
		return s
	}
	return s[:max] + "…"
}

func tail(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return "…" + s[len(s)-max:]
}

type cappedBuffer struct {
	b         strings.Builder
	max       int
	truncated bool
}

func (w *cappedBuffer) Write(p []byte) (int, error) {
	original := len(p)
	if w.b.Len()+len(p) > w.max {
		remaining := w.max - w.b.Len()
		if remaining > 0 {
			w.b.Write(p[:remaining])
		}
		w.truncated = true
		return original, nil
	}
	w.b.Write(p)
	return original, nil
}

func (w *cappedBuffer) Bytes() []byte   { return []byte(w.b.String()) }
func (w *cappedBuffer) String() string  { return w.b.String() }
func (w *cappedBuffer) Len() int        { return w.b.Len() }
func (w *cappedBuffer) Truncated() bool { return w.truncated }
