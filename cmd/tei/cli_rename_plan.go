package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
	"tei/internal/validation"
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
		return resultInvalidArgument(out, "rename-plan", "rename-plan requires -to")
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
		digests, err := verifyRenameOnCopy(inputs.Workspace, plan, loaded, index)
		if err != nil {
			return emitResult(out, resultFailure("rename-plan", "RENAME_APPLY_REFUSED", err), 1)
		}
		// What was verified is what is on disk now; a Source edited in between is
		// re-planned, not written over. (The check and the write are not atomic.)
		if err := workspaceMatchesDigests(inputs.Workspace, digests); err != nil {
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

// verifyRenameOnCopy applies the plan to a copy of the Workspace and checks the
// result. It never touches root. A plan that passes the sourceedit checks can
// still produce a Source that does not load, fails a rule, or leaves a usage
// pointing at nothing; those are refused here, before the first byte is written.
func verifyRenameOnCopy(root string, plan sourceedit.RenamePlan, before workspace.Result, beforeIndex sourceindex.Index) (map[string]string, error) {
	tmp, err := os.MkdirTemp("", "tei-rename-verify-")
	if err != nil {
		return nil, fmt.Errorf("verification_failed: %w", err)
	}
	defer os.RemoveAll(tmp)
	digests, err := copyWorkspaceFiles(root, tmp)
	if err != nil {
		return nil, fmt.Errorf("verification_failed: copy the Workspace: %w", err)
	}
	if err := sourceedit.ApplyRename(plan, tmp); err != nil {
		return nil, fmt.Errorf("verification_failed: apply to the copy: %w", err)
	}
	after, err := workspace.Load(tmp)
	if err != nil {
		return nil, fmt.Errorf("verification_failed: the renamed Source does not load: %s", scrubCopyPath(err.Error(), tmp))
	}
	// A Workspace that already fails validation cannot show that the rename did
	// not make it worse: errors of the same code could trade places and still add
	// up. The rename waits until the Source is valid, and the result must be valid.
	for _, d := range validation.Validate(before.World) {
		if d.Severity == validation.Error {
			return nil, fmt.Errorf("verification_failed: the Workspace fails validation before the rename (%s: %s); fix it first so the rename can be checked", d.Code, d.Message)
		}
	}
	for _, d := range validation.Validate(after.World) {
		if d.Severity == validation.Error {
			return nil, fmt.Errorf("verification_failed: the renamed Source fails validation: %s: %s", d.Code, scrubCopyPath(d.Message, tmp))
		}
	}
	afterIndex, err := workspace.BuildSourceIndex(tmp, after)
	if err != nil {
		return nil, fmt.Errorf("verification_failed: the renamed Source has no index: %w", err)
	}
	// A place is counted per file as well, so a place that moved from one file to
	// another cannot cancel against one that moved the other way.
	type key struct {
		kind, id, artifact string
		role               sourceindex.Role
	}
	count := func(index sourceindex.Index) map[key]int {
		out := map[key]int{}
		for _, r := range index.References {
			out[key{r.Subject.Kind, r.Subject.ID, r.ArtifactPath, r.Role}]++
		}
		return out
	}
	was, now := count(beforeIndex), count(afterIndex)
	// Every explicit reference of the renamed subject must be written as the new
	// identity and resolve to the subject that has the renamed declaration.
	newSubject := sourceindex.Subject{Kind: plan.Subject.Kind, ID: plan.NewID}
	definitions := 0
	for _, r := range afterIndex.References {
		if r.Subject != newSubject {
			continue
		}
		content, err := os.ReadFile(filepath.Join(tmp, filepath.FromSlash(r.ArtifactPath)))
		if err != nil || r.Range.Start.Offset < 0 || r.Range.End.Offset > len(content) || r.Range.Start.Offset > r.Range.End.Offset {
			return nil, fmt.Errorf("verification_failed: a place of %s in %s cannot be read back", plan.NewID, r.ArtifactPath)
		}
		written := string(content[r.Range.Start.Offset:r.Range.End.Offset])
		if r.Role == sourceindex.RoleDefinition {
			definitions++
			continue
		}
		if written != plan.NewID {
			return nil, fmt.Errorf("verification_failed: a usage of %s in %s is written %q", plan.NewID, r.ArtifactPath, written)
		}
	}
	if definitions != 1 {
		return nil, fmt.Errorf("verification_failed: %s has %d declarations after the rename, want 1", plan.NewID, definitions)
	}
	for k, n := range was {
		target := k
		target.id = renamedID(plan, k.kind, k.id, true)
		if now[target] != n {
			return nil, fmt.Errorf("verification_failed: %s %s has %d %s place(s) before and %d after the rename (looked up as %s)", k.kind, k.id, n, k.role, now[target], target.id)
		}
	}
	for k, n := range now {
		source := k
		source.id = renamedID(plan, k.kind, k.id, false)
		if was[source] != n {
			return nil, fmt.Errorf("verification_failed: %s %s gained %d %s place(s) it did not have", k.kind, k.id, n-was[source], k.role)
		}
	}
	return digests, nil
}

// renamedID maps an identity across the rename. The subject itself moves to its
// new identity, and so do the identities that are written under it (the
// attributes of a renamed data), whatever their kind. forward maps old to new;
// otherwise new to old.
func renamedID(plan sourceedit.RenamePlan, kind, id string, forward bool) string {
	from, to := plan.Subject.ID, plan.NewID
	if !forward {
		from, to = to, from
	}
	if kind == plan.Subject.Kind && id == from {
		return to
	}
	if strings.HasPrefix(id, from+".") {
		return to + id[len(from):]
	}
	return id
}

// scrubCopyPath keeps the verification copy's location out of a message: the
// caller never sees that directory.
func scrubCopyPath(message, copyRoot string) string {
	for _, spelling := range []string{copyRoot, filepath.ToSlash(copyRoot)} {
		message = strings.ReplaceAll(message, spelling, "<verification copy>")
	}
	return message
}

// copyWorkspaceFiles copies the regular files of one Workspace tree and returns
// each file's digest. Anything that is not a regular file (a link, a junction)
// is left out: a Source the loader needs would then be missing from the copy and
// the load would fail, which refuses the rename; one it does not need cannot
// change the answer.
func copyWorkspaceFiles(from, to string) (map[string]string, error) {
	digests := map[string]string{}
	err := filepath.WalkDir(from, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(from, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(to, rel), 0o755)
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		sum := sha256.Sum256(data)
		digests[filepath.ToSlash(rel)] = hex.EncodeToString(sum[:])
		return os.WriteFile(filepath.Join(to, rel), data, 0o644)
	})
	return digests, err
}

// workspaceMatchesDigests refuses when a file the verification read has changed.
func workspaceMatchesDigests(root string, digests map[string]string) error {
	for rel, want := range digests {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			return fmt.Errorf("verification_failed: %s was read for the verification and cannot be read now: %w", rel, err)
		}
		sum := sha256.Sum256(data)
		if hex.EncodeToString(sum[:]) != want {
			return fmt.Errorf("verification_failed: %s changed after it was verified; plan again", rel)
		}
	}
	return nil
}
