package dispatch

import (
	"regexp"
	"strings"
)

// Worker unavailability is not a task failure.
//
// A role is a responsibility; the model that carries it is chosen at run time
// (AGENTS.md: モデル → ロール → 作業). When the chosen model cannot start
// because its account is exhausted, its key file is missing, or its credits ran
// out, the *task* did not fail — the worker did. Treating the two the same
// escalates a healthy task to `diagnostician` and marks the issue `blocked`
// for a condition that another eligible model for the same role could have
// carried.
//
// Measured on 2026-12-02, three workers in a row were unavailable for manual
// review in one session:
//
//	codex  exec   → "You've hit your usage limit." (exit 1)
//	step-cc -p    → "No API key found for the selected model." (exit 1)
//	claude-cc -p  → "API Error: 400 You have insufficient credits ..." (exit 1)
//
// None of those is a finding about the code under review. The dispatcher had no
// way to tell them apart from a real failure, so it could only stop.
//
// The signatures below are deliberately narrow: they describe *the worker
// refusing to start*. They must not match a task that reports a problem about
// its own subject ("the test says the account has insufficient credits" is a
// task result, not an unavailable worker). Matching is therefore limited to the
// shapes the CLIs print before any work begins, and every case records which
// pattern matched so the decision is auditable.
var unavailableWorkerPatterns = []struct {
	reason  string
	pattern *regexp.Regexp
}{
	// ChatGPT-subscription CLIs. The trailing detail varies, so match the stem.
	{"usage-limit", regexp.MustCompile(`(?i)you'?ve hit your (usage|rate) limit`)},
	{"usage-limit", regexp.MustCompile(`(?i)usage limit reached`)},
	// Provider account/billing refusals printed by the Anthropic-compatible
	// launchers and by openai-compatible gateways.
	{"insufficient-credits", regexp.MustCompile(`(?i)insufficient credits`)},
	{"insufficient-credits", regexp.MustCompile(`(?i)purchase more credits`)},
	{"quota-exceeded", regexp.MustCompile(`(?i)\bquota exceeded\b`)},
	{"quota-exceeded", regexp.MustCompile(`(?i)\b402\b.*payment required`)},
	// Credential absence: the CLI exits before contacting the model.
	{"missing-credentials", regexp.MustCompile(`(?i)no api key found for the selected model`)},
	{"missing-credentials", regexp.MustCompile(`(?i)invalid api key`)},
	{"missing-credentials", regexp.MustCompile(`(?i)oauth session expired`)},
	{"missing-credentials", regexp.MustCompile(`(?i)failed to authenticate`)},
}

// WorkerUnavailable classifies an execution as "this worker could not run"
// rather than "the task failed". It returns the matched reason and the text
// that matched, so a caller can record why it moved to another model instead of
// reporting an anonymous failure.
//
// The exit code is a required part of the signal, not a detail. A review that
// runs correctly and *reports* "this account has insufficient credits" is a
// finding about its subject; the same words from a CLI that exited non-zero
// before doing any work are a refusal to start. Matching on text alone read
// both as unavailable — found by the negative cases in fallback_test.go, which
// is why they are in the suite.
//
// An empty reason means the output did not show a worker-level refusal; the
// caller must then treat the result as an ordinary result.
func WorkerUnavailable(r *RunResult) (reason string, evidence string) {
	if r == nil {
		return "", ""
	}
	// Only a non-zero exit can be a refusal to start. A worker that finished
	// its task is never "unavailable", whatever its output says.
	if r.ExitCode == 0 {
		return "", ""
	}
	haystack := r.Stderr + "\n" + r.Stdout
	for _, p := range unavailableWorkerPatterns {
		if loc := p.pattern.FindString(haystack); loc != "" {
			return p.reason, strings.TrimSpace(loc)
		}
	}
	return "", ""
}
