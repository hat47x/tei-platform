package sourceedit

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ApplyError reports why a plan was not applied. The design keeps the reasons
// apart because they call for different responses: a stale plan can be
// re-planned, an incomplete plan needs the uncovered places read first, and a
// refusal of a single occurrence means the Source moved under the caller.
type ApplyError struct {
	// Reason is a closed string, one of the Reasons below.
	Reason string
	// Detail says what the caller can do about it, in the same terms the plan
	// itself uses.
	Detail string
}

func (e *ApplyError) Error() string { return e.Reason + ": " + e.Detail }

// The closed set of reasons a plan is not applied.
const (
	// ApplyReasonIncomplete means the plan itself said it is a partial view.
	// The caller must read Uncovered first; applying a partial plan would
	// leave the uncovered places behind.
	ApplyReasonIncomplete = "incomplete_plan"
	// ApplyReasonStale means an occurrence's recorded text no longer matches
	// the bytes on disk. The plan was made against a different Source; the
	// caller re-plans rather than forces the old offsets onto new bytes.
	ApplyReasonStale = "stale_plan"
	// ApplyReasonCovered means the plan names an artifact outside its own
	// artifact list. A plan that could reach outside the files it declared
	// would be a plan nobody reviewed.
	ApplyReasonCovered = "artifact_outside_plan"
	// ApplyReasonWriteFailed means the write phase hit an I/O failure. It is
	// not a stale plan (re-planning cannot fix a full disk or a missing write
	// grant), so it answers with its own reason. The files the phase had
	// already changed are put back before this reason is returned; the detail
	// says whether the undo succeeded, and names the files it could not undo.
	ApplyReasonWriteFailed = "write_failed"
	// ApplyReasonNoReplacement means an occurrence carries no replacement text.
	// The apply writes what the plan says and never a guess, so a plan that does
	// not say what goes there is refused.
	ApplyReasonNoReplacement = "no_replacement"
)

// artifactOnDisk resolves one Workspace-relative Source path under the root
// the caller named. The caller chooses the root; this helper only joins, and
// refuses a path that would climb out of it.
//
// The boundary is judged on the real path: a literal prefix check cannot see a
// symlink inside the tree pointing outside it, so both the root and the
// artifact are resolved with EvalSymlinks before the comparison (#3788 #5
// 協調追補). The returned path stays the literal one — the caller reads and
// writes it, and a link that survived the check points inside the Workspace.
func artifactOnDisk(root, artifact string) (string, error) {
	path := filepath.Join(root, filepath.FromSlash(artifact))
	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}
	resolvedRoot, err := filepath.EvalSymlinks(cleanRoot)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}
	cleanPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", artifact, err)
	}
	resolvedPath, err := filepath.EvalSymlinks(cleanPath)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", artifact, err)
	}
	if !strings.HasPrefix(resolvedPath, resolvedRoot+string(filepath.Separator)) && resolvedPath != resolvedRoot {
		return "", fmt.Errorf("%s climbs out of the Workspace root", artifact)
	}
	return cleanPath, nil
}

// ApplyRename writes the rename a plan proposes into the Source files.
//
// The design's rule is that a plan is applied or it is not: a partially
// applied rename would leave a Source that names the subject two ways, which
// is worse than not renaming at all. So the whole plan is checked before the
// first byte is written, and any failure leaves every file exactly as it was.
//
// The bytes are read fresh from disk and compared occurrence by occurrence
// with the text the plan recorded. A plan made against bytes that have since
// changed refuses rather than guesses where the identifier went.
func ApplyRename(plan RenamePlan, root string) error {
	if !plan.Complete {
		return &ApplyError{
			Reason: ApplyReasonIncomplete,
			Detail: "the plan is a partial view; read uncovered before applying",
		}
	}
	if plan.To == plan.Declared {
		return &ApplyError{
			Reason: ApplyReasonStale,
			Detail: "the new spelling equals the declared one; nothing to apply",
		}
	}

	for _, occurrence := range plan.Occurrences {
		if occurrence.Replacement == "" || occurrence.Replacement == occurrence.Text {
			return &ApplyError{
				Reason: ApplyReasonNoReplacement,
				Detail: fmt.Sprintf("%s: the occurrence of %q at [%d,%d) has no new spelling", occurrence.ArtifactPath, occurrence.Text, occurrence.Start, occurrence.End),
			}
		}
	}

	// Group the occurrences by artifact, so each file is read once.
	byArtifact := map[string][]RenameOccurrence{}
	for _, occurrence := range plan.Occurrences {
		byArtifact[occurrence.ArtifactPath] = append(byArtifact[occurrence.ArtifactPath], occurrence)
	}

	// The artifact list is the plan's own boundary. Reaching outside it would
	// write a file the plan never declared.
	artifacts := make([]string, 0, len(byArtifact))
	for artifact := range byArtifact {
		artifacts = append(artifacts, artifact)
	}
	sort.Strings(artifacts)
	for _, artifact := range artifacts {
		if !containsArtifact(plan.Artifacts, artifact) {
			return &ApplyError{
				Reason: ApplyReasonCovered,
				Detail: fmt.Sprintf("occurrence in %s is outside the plan's artifact list", artifact),
			}
		}
	}

	// Read every file and rewrite it in memory first. Any mismatch found here
	// aborts the whole apply before a single file changes. The bytes as they
	// were on disk are kept: the write phase below needs them to undo the
	// writes it managed before a failure.
	rewrites := map[string][]byte{}
	originals := map[string][]byte{}
	for _, artifact := range artifacts {
		path, err := artifactOnDisk(root, artifact)
		if err != nil {
			return &ApplyError{Reason: ApplyReasonCovered, Detail: err.Error()}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return &ApplyError{Reason: ApplyReasonStale, Detail: fmt.Sprintf("read %s: %v", artifact, err)}
		}
		originals[artifact] = append([]byte(nil), data...)
		occurrences := byArtifact[artifact]
		// Occurrences arrive ordered by offset; walk the bytes once, from the
		// end, so an earlier replacement cannot shift a later offset.
		sort.Slice(occurrences, func(i, j int) bool { return occurrences[i].Start > occurrences[j].Start })
		for _, occurrence := range occurrences {
			if occurrence.Start < 0 || occurrence.End > len(data) || occurrence.Start > occurrence.End {
				return &ApplyError{
					Reason: ApplyReasonStale,
					Detail: fmt.Sprintf("%s: occurrence [%d,%d) is outside the %d bytes on disk", artifact, occurrence.Start, occurrence.End, len(data)),
				}
			}
			if string(data[occurrence.Start:occurrence.End]) != occurrence.Text {
				return &ApplyError{
					Reason: ApplyReasonStale,
					Detail: fmt.Sprintf("%s: bytes at [%d,%d) are %q, the plan recorded %q", artifact, occurrence.Start, occurrence.End, string(data[occurrence.Start:occurrence.End]), occurrence.Text),
				}
			}
			data = append(data[:occurrence.Start], append([]byte(occurrence.Replacement), data[occurrence.End:]...)...)
		}
		rewrites[artifact] = data
	}

	// Every file checked. Now write them all, in the plan's sorted order. A
	// write that fails partway is undone before the error returns: the files
	// the phase already changed are written back with the bytes the pre-check
	// read, so the promise "any failure leaves every file exactly as it was"
	// survives a failure in the middle of the write phase (#3788 #5協調追補).
	// A failure of the undo itself is named in the error — those files still
	// hold the new spelling and the caller must look at them.
	written := []string{}
	for _, artifact := range artifacts {
		path, err := artifactOnDisk(root, artifact)
		if err != nil {
			detail := restoreWritten(root, written, originals, err.Error())
			return &ApplyError{Reason: ApplyReasonWriteFailed, Detail: detail}
		}
		if err := os.WriteFile(path, rewrites[artifact], 0o644); err != nil {
			// This write may have cut the file short before it failed, so the
			// file itself is part of the undo.
			detail := restoreWritten(root, append(written, artifact), originals, fmt.Sprintf("write %s: %v", artifact, err))
			return &ApplyError{Reason: ApplyReasonWriteFailed, Detail: detail}
		}
		written = append(written, artifact)
	}
	return nil
}

// restoreWritten writes the original bytes back over the files an aborted
// apply already changed, and answers the error detail to return. The detail
// always carries the cause; it ends by saying whether every earlier write was
// undone, and names the files the undo could not reach.
func restoreWritten(root string, written []string, originals map[string][]byte, cause string) string {
	var stuck []string
	for _, artifact := range written {
		path, err := artifactOnDisk(root, artifact)
		if err != nil {
			stuck = append(stuck, artifact)
			continue
		}
		// A write that never opened its file left it alone; there is nothing
		// to undo, and writing again would fail for the same reason.
		if current, err := os.ReadFile(path); err == nil && bytes.Equal(current, originals[artifact]) {
			continue
		}
		if err := os.WriteFile(path, originals[artifact], 0o644); err != nil {
			stuck = append(stuck, artifact)
			continue
		}
	}
	if len(stuck) == 0 {
		return fmt.Sprintf("%s; the writes before the failure were undone, every file is as it was", cause)
	}
	return fmt.Sprintf("%s; the undo failed for %s, which may hold the new spelling or be cut short and must be looked at",
		cause, strings.Join(stuck, ", "))
}

// containsArtifact reports whether the plan's artifact list names the path.
func containsArtifact(artifacts []string, artifact string) bool {
	for _, listed := range artifacts {
		if listed == artifact {
			return true
		}
	}
	return false
}
