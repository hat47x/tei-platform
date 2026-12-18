package main

import (
	"fmt"
	"io"
	"strings"

	"tei/internal/codegen/publish"
)

// The trace mode reads a generation that was already published and reports the
// two directions the generation records close: the Rule a member's header names
// and the Source span that Rule was declared at, and the member each lowered
// Rule's code lives in.
//
// It writes nothing, generates nothing and verifies nothing: it is a reading of
// records that already exist. The boundary says so, so a caller does not read a
// successful trace as acceptance.

// targetTraceBoundary states what a trace does not claim.
const targetTraceBoundary = "the trace reads the published records and members and reports which Source each member and Rule came from; it does not generate, build, publish, verify, accept meaning or grant execution authority, and a matching Source is not a claim that the Rule is correct"

// targetTraceConflictBoundary states the boundary when the Source spans were
// also checked: a mismatch is reported, not silently treated as a trace.
const targetTraceMismatchBoundary = "the trace read the published records, but the Source the record names does not match the bytes the caller has; the members are not tied to this Source as it stands"

// targetTraceConflictBoundary is unused when no conflict exists.

// targetTraceConflicts names the first generation flag combined with -trace, or
// an empty string. The message names the flag so a caller can drop it.
func targetTraceConflicts(cli targetCLIArgs) string {
	switch {
	case cli.build:
		return "-build"
	case cli.plan:
		return "-plan"
	case cli.place:
		return "-place"
	case cli.atomic:
		return "-atomic"
	case cli.replace:
		return "-replace"
	case cli.noCheckout:
		return "-no-checkout"
	case strings.TrimSpace(cli.module) != "":
		return "-module"
	case len(cli.rules) != 0:
		return "-rule"
	case strings.TrimSpace(cli.reader) != "":
		return "-reader"
	case strings.TrimSpace(cli.verify) != "":
		return "-verify"
	case cli.verifyExamples:
		return "-verify-examples"
	case cli.conformance:
		return "-conformance"
	case cli.requireClosure:
		return "-require-closure"
	case cli.sourceInventory:
		return "-source-inventory"
	case strings.TrimSpace(cli.generatorLock) != "":
		return "-generator-lock"
	case cli.language != "" && cli.language != "go":
		return "-target " + cli.language
	}
	return ""
}

// targetTraceResult is what -trace reports.
type targetTraceResult struct {
	// Out is the published generation the trace read.
	Out string `json:"out"`
	// Rules lists each lowered Rule with the Source span the input record
	// names and the members that carry it.
	Rules []targetTracedRule `json:"rules"`
	// Members lists each published member with the Rules its header names.
	Members []targetTracedMember `json:"members"`
	// Unlinked lists members whose header names no Rule this generation
	// recorded. The trace does not attribute them to one.
	Unlinked []string `json:"unlinked"`
	// Uncarried lists Rules no published member names: the records and the
	// bytes disagree rather than the Rule being absent.
	Uncarried []string `json:"uncarried"`
	// Sources is the recorded Source span of each Rule checked against the
	// bytes under -workspace, when the caller named one.
	Sources  []targetTracedSource `json:"sources,omitempty"`
	Boundary string               `json:"boundary"`
}

// targetTracedRule is one lowered Rule and where it came from.
type targetTracedRule struct {
	ID           string   `json:"id"`
	Kind         string   `json:"kind"`
	ArtifactPath string   `json:"artifactPath"`
	Line         int      `json:"line"`
	Column       int      `json:"column"`
	Members      []string `json:"members"`
}

// targetTracedMember is one published member and the design elements its
// header names. A generated file names one element; a hand written member names
// none.
type targetTracedMember struct {
	Path     string   `json:"path"`
	Digest   string   `json:"sha256"`
	Subjects []string `json:"subjects"`
}

// targetTracedSource is the recorded Source span of one Rule, checked against
// the Source bytes the caller has.
type targetTracedSource struct {
	ID           string `json:"id"`
	ArtifactPath string `json:"artifactPath"`
	Line         int    `json:"line"`
	Column       int    `json:"column"`
	Matches      bool   `json:"matches"`
	Reason       string `json:"reason,omitempty"`
}

// runTargetTraceCommand reads the generation at -out and reports the trace. It
// does not require a Workspace: the records name the Source themselves, and
// -workspace only adds the check of the recorded spans against the bytes.
func runTargetTraceCommand(cli targetCLIArgs, out io.Writer) (int, error) {
	trace, err := publish.TraceGeneration(cli.out)
	if err != nil {
		return emitResult(out, resultFailure(targetCommand, resultCodeTargetPublishFailed, err), 1)
	}
	result := targetTraceResult{
		Out:       cli.out,
		Unlinked:  trace.Unlinked,
		Uncarried: trace.Uncarried,
		Boundary:  targetTraceBoundary,
	}
	for _, rule := range trace.Rules {
		result.Rules = append(result.Rules, targetTracedRule{
			ID:           rule.ID,
			Kind:         rule.Kind,
			ArtifactPath: rule.ArtifactPath,
			Line:         rule.Range.Start.Line,
			Column:       rule.Range.Start.Column,
			Members:      rule.Members,
		})
	}
	for _, member := range trace.Members {
		result.Members = append(result.Members, targetTracedMember{
			Path: member.Path, Digest: member.Digest, Subjects: member.Subjects,
		})
	}
	if strings.TrimSpace(cli.workspace) != "" {
		checked := publish.TraceSource(trace, cli.workspace)
		mismatched := 0
		for _, source := range checked {
			result.Sources = append(result.Sources, targetTracedSource{
				ID:           source.ID,
				ArtifactPath: source.ArtifactPath,
				Line:         source.Line,
				Column:       source.Column,
				Matches:      source.Matches,
				Reason:       source.Reason,
			})
			if !source.Matches {
				mismatched++
			}
		}
		if mismatched != 0 {
			// A record whose Source no longer matches the file the caller has
			// is not a trace of that Source: the members are still named, and
			// the mismatch is reported rather than read as agreement.
			result.Boundary = targetTraceMismatchBoundary
			envelope := resultFailure(targetCommand, resultCodeTargetPublishFailed, fmt.Errorf(
				"%d of %d Rule(s) name a Source that is not the file this Workspace holds; the trace is reported, but not as a trace of this Source",
				mismatched, len(checked)))
			envelope.Mode = "trace"
			envelope.Result = result
			return emitResult(out, envelope, 1)
		}
	}
	return emitResult(out, resultEnvelope(targetCommand, "trace", result), 0)
}
