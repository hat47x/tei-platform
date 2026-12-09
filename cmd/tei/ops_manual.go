package main

import (
	"fmt"
	"io"

	"tei/internal/opsmanual"
)

// OpsManualSchemaVersion identifies the read model `tei operations-manual` publishes.
const OpsManualSchemaVersion = "tei.operations.operations-manual/v0"

// opsManualValue is the CLI projection of one read-only operation-manual pass.
//
// It answers four questions in one document: what the manuals say (reading),
// which Workspace was compared with them (design), where the two disagree
// (consistency), and what a generative assistant may answer from (context).
//
// ok:true and exit 0 mean the read and the comparison ran. They are NOT an
// acceptance: every check is an observation, every specification candidate is a
// proposal, every generated test is a proposal that was parsed and not run, and
// a manual gap is a navigation observation rather than a defect verdict.
type opsManualValue struct {
	SchemaVersion   string                `json:"schemaVersion"`
	Effect          string                `json:"effect"`
	Reading         opsmanual.Reading     `json:"reading"`
	Design          opsmanual.DesignFacts `json:"design"`
	Consistency     opsmanual.Report      `json:"consistency"`
	Context         opsmanual.Context     `json:"context"`
	NotEvaluated    []string              `json:"notEvaluated"`
	AuthorityLimits []string              `json:"authorityLimits"`
}

// opsManualJSON is `tei operations-manual`. It reads a directory of operation manuals
// and one Workspace, compares them in both directions and returns the grounds a
// generative assistant may answer from. It performs no network access, starts no
// process and writes no file: the only output is this process's own stdout. No
// message names a path the caller did not type.
func opsManualJSON(out io.Writer, rootPath, workspacePath string, extraArgs int) (int, error) {
	const command = "operations-manual"
	if rootPath == "" {
		return resultInvalidArgument(out, command, "operations-manual requires -root (a directory of .ops.md manuals)")
	}
	if workspacePath == "" {
		return resultInvalidArgument(out, command, "operations-manual requires -workspace (the Workspace the manuals are compared with)")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, command, "operations-manual does not take positional arguments")
	}

	reading, err := opsmanual.Read(rootPath, opsmanual.DefaultOptions())
	if err != nil {
		// The reader returns fixed text with no absolute path; the caller typed
		// the root.
		return resultInvalidArgument(out, command, "operations-manual: "+err.Error())
	}
	design, err := opsmanual.DesignFromWorkspace(workspacePath)
	if err != nil {
		// The Workspace or its Source Index could not be read. The design facts
		// are what the comparison is bound to, so a partial read is not used.
		return emitResult(out, resultFailure(command, resultCodeWorkspaceLoadFailed,
			fmt.Errorf("operations-manual: the Workspace could not be read for comparison")), 2)
	}
	report := opsmanual.Compare(reading, design)
	context := opsmanual.BuildContext(reading, design)

	value := opsManualValue{
		SchemaVersion: OpsManualSchemaVersion,
		Effect:        "read-only",
		Reading:       reading,
		Design:        report.Design,
		Consistency:   report,
		Context:       context,
		NotEvaluated: []string{
			"operation-runtime-not-observed",
			"manual-prose-not-interpreted",
			"generated-tests-not-run",
			"owner-meaning-acceptance-not-recorded",
		},
		AuthorityLimits: report.AuthorityLimits,
	}
	return emitResult(out, resultEnvelopeWithWorkspace(command, "", value, design.Identity), 0)
}
