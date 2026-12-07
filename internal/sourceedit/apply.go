package sourceedit

import (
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
)

// artifactOnDisk resolves one Workspace-relative Source path under the root
// the caller named. The caller chooses the root; this helper only joins, and
// refuses a path that would climb out of it.
func artifactOnDisk(root, artifact string) (string, error) {
	path := filepath.Join(root, filepath.FromSlash(artifact))
	cleanRoot, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}
	cleanPath, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("resolve %s: %w", artifact, err)
	}
	if !strings.HasPrefix(cleanPath, cleanRoot+string(filepath.Separator)) && cleanPath != cleanRoot {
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
	// aborts the whole apply before a single file changes.
	rewrites := map[string][]byte{}
	for _, artifact := range artifacts {
		path, err := artifactOnDisk(root, artifact)
		if err != nil {
			return &ApplyError{Reason: ApplyReasonCovered, Detail: err.Error()}
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return &ApplyError{Reason: ApplyReasonStale, Detail: fmt.Sprintf("read %s: %v", artifact, err)}
		}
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
			data = append(data[:occurrence.Start], append([]byte(plan.To), data[occurrence.End:]...)...)
		}
		rewrites[artifact] = data
	}

	// Every file checked. Now write them all.
	for _, artifact := range artifacts {
		path, err := artifactOnDisk(root, artifact)
		if err != nil {
			return &ApplyError{Reason: ApplyReasonCovered, Detail: err.Error()}
		}
		if err := os.WriteFile(path, rewrites[artifact], 0o644); err != nil {
			return &ApplyError{Reason: ApplyReasonStale, Detail: fmt.Sprintf("write %s: %v", artifact, err)}
		}
	}
	return nil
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
