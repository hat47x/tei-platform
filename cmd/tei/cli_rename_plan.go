package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// renamePlanInputs is what `tei rename-plan` reads. Every field is an input;
// nothing is inferred from the environment.
type renamePlanInputs struct {
	// Workspace is the Workspace the plan reads.
	Workspace string
	// SubjectKind and SubjectID name the subject to plan against. The plan is
	// by subject, not by spelling (#7256), so both are required.
	SubjectKind string
	SubjectID   string
	// To is the new spelling.
	To string
	// Apply, when set, writes the plan to the Source files. Without it the
	// command answers the plan alone and writes nothing: planning and applying
	// are two decisions, and a caller that only wanted to read the plan must
	// not have its Source rewritten.
	Apply bool
}

// runRenamePlanCommand answers where one logical identifier is written, and
// with -apply writes the rename into the Source.
//
// The answer carries the same plan the read-only LSP adapter offers
// (#7256): occurrences with their byte ranges, the artifacts the plan
// touches, the places the index does not cover, and the authority limits.
// With -apply, sourceedit.ApplyRename writes the files, whole-or-nothing:
// a plan that does not match the bytes on disk is refused rather than
// forced.
func runRenamePlanCommand(inputs renamePlanInputs, out io.Writer) (int, error) {
	if strings.TrimSpace(inputs.Workspace) == "" {
		return resultInvalidArgument(out, "rename-plan", "rename-plan requires -workspace")
	}
	if strings.TrimSpace(inputs.SubjectKind) == "" || strings.TrimSpace(inputs.SubjectID) == "" {
		return resultInvalidArgument(out, "rename-plan", "rename-plan requires -subject-kind and -subject-id")
	}
	if strings.TrimSpace(inputs.To) == "" {
		return resultInvalidArgument(out, "rename-plan", "rename-plan requires -new-name")
	}

	loaded, err := workspace.Load(inputs.Workspace)
	if err != nil {
		return resultLoadFailure(out, "rename-plan", err)
	}
	index, err := workspace.BuildSourceIndex(inputs.Workspace, loaded)
	if err != nil {
		return emitResult(out, resultFailure("rename-plan", resultCodeSourceIndexFailed, err), 2)
	}

	subject := sourceindex.Subject{Kind: inputs.SubjectKind, ID: inputs.SubjectID}
	// The plan and the index are built over the same bytes: the loader
	// captured them at Load, and readRenameSources reads the same files back
	// from the pinned root.
	sources, err := readRenameSources(inputs.Workspace, index)
	if err != nil {
		return emitResult(out, resultFailure("rename-plan", resultCodeSourceIndexFailed, err), 2)
	}
	plan, err := sourceedit.PlanRename(sourceedit.RenamePlanInput{
		Sources: sources,
		Index:   index,
	}, subject, inputs.To)
	if err != nil {
		return emitResult(out, resultFailure("rename-plan", "RENAME_PLAN_FAILED", err), 2)
	}

	applied := false
	if inputs.Apply {
		// The plan is applied to a copy first. The Source is written only when the
		// copy loads, introduces no validation error, and every explicit reference
		// of the subject points at the renamed definition and nothing else moved.
		digests, err := sourceedit.VerifyRename(inputs.Workspace, plan)
		if err != nil {
			return emitResult(out, resultFailure("rename-plan", "RENAME_APPLY_REFUSED", err), 1)
		}
		// What was verified is what is on disk now; a Source edited in between is
		// re-planned, not written over. (The check and the write are not atomic.)
		if err := sourceedit.WorkspaceMatchesDigests(inputs.Workspace, digests); err != nil {
			return emitResult(out, resultFailure("rename-plan", "RENAME_APPLY_REFUSED", err), 1)
		}
		if err := sourceedit.ApplyRename(plan, inputs.Workspace); err != nil {
			return emitResult(out, resultFailure("rename-plan", "RENAME_APPLY_REFUSED", err), 1)
		}
		applied = true
	}

	detail := struct {
		Plan    sourceedit.RenamePlan `json:"plan"`
		Applied bool                  `json:"applied"`
	}{Plan: plan, Applied: applied}
	return emitResult(out, resultEnvelope("rename-plan", resultModePlan, detail), 0)
}

// readRenameSources reads every artifact the index lists, from the Workspace
// root. The plan and the apply both work over these bytes, so one read serves
// both and the plan cannot disagree with the index about what is on the page.
func readRenameSources(root string, index sourceindex.Index) (map[string][]byte, error) {
	sources := map[string][]byte{}
	for _, artifact := range index.Artifacts {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(artifact.Path)))
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", artifact.Path, err)
		}
		sources[artifact.Path] = data
	}
	return sources, nil
}
