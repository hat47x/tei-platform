package sourceedit

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"tei/internal/sourceindex"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// VerifyRename applies the plan to a copy of the Workspace and checks the
// result. It never writes into root. A plan that passes the ApplyRename checks
// can still produce a Source that does not load, fails a rule, or leaves a usage
// pointing at nothing; those are refused here, before the first byte is written.
// Every entry that offers a rename for writing (the CLI, the editor) asks here.
//
// The state before the rename is read from the same copy, so the plan is judged
// against one snapshot: a usage added after the plan was made is refused too.
// The answer is the digest of every file verified, for WorkspaceMatchesDigests.
func VerifyRename(root string, plan RenamePlan) (map[string]string, error) {
	tmp, err := os.MkdirTemp("", "tei-rename-verify-")
	if err != nil {
		return nil, fmt.Errorf("verification_failed: %w", err)
	}
	defer os.RemoveAll(tmp)
	digests, err := digestWorkspace(root, tmp)
	if err != nil {
		return nil, fmt.Errorf("verification_failed: copy the Workspace: %w", err)
	}
	// A Workspace that already fails validation cannot show that the rename did
	// not make it worse: errors of the same code could trade places and still add
	// up. The rename waits until the Source is valid, and the result must be valid.
	beforeIndex, err := validIndex(tmp)
	if err != nil {
		return nil, fmt.Errorf("verification_failed: the Workspace before the rename %w; fix it first so the rename can be checked", err)
	}
	if err := ApplyRename(plan, tmp); err != nil {
		return nil, fmt.Errorf("verification_failed: apply to the copy: %w", err)
	}
	afterIndex, err := validIndex(tmp)
	if err != nil {
		return nil, fmt.Errorf("verification_failed: the renamed Source %w", err)
	}

	// Every explicit reference of the renamed subject must be written as the new
	// identity and resolve to the subject that has the renamed declaration.
	newSubject := sourceindex.Subject{Kind: plan.Subject.Kind, ID: plan.NewID}
	definitions := 0
	for _, r := range afterIndex.References {
		if r.Subject != newSubject {
			continue
		}
		if r.Role == sourceindex.RoleDefinition {
			definitions++
			continue
		}
		content, err := os.ReadFile(filepath.Join(tmp, filepath.FromSlash(r.ArtifactPath)))
		if err != nil || r.Range.Start.Offset < 0 || r.Range.End.Offset > len(content) || r.Range.Start.Offset > r.Range.End.Offset {
			return nil, fmt.Errorf("verification_failed: a place of %s in %s cannot be read back", plan.NewID, r.ArtifactPath)
		}
		if written := string(content[r.Range.Start.Offset:r.Range.End.Offset]); written != plan.NewID {
			return nil, fmt.Errorf("verification_failed: a usage of %s in %s is written %q", plan.NewID, r.ArtifactPath, written)
		}
	}
	if definitions != 1 {
		return nil, fmt.Errorf("verification_failed: %s has %d declarations after the rename, want 1", plan.NewID, definitions)
	}

	// A rename moves no place past another, so each file must list the same
	// subjects in the same order. Counting them would let two places of one file
	// trade subjects unseen.
	was := placeSequence(beforeIndex, func(kind, id string) string { return renamedID(plan, kind, id) })
	now := placeSequence(afterIndex, func(_, id string) string { return id })
	for i := range max(len(was), len(now)) {
		want, got := "nothing", "nothing"
		if i < len(was) {
			want = was[i].label
		}
		if i < len(now) {
			got = now[i].label
		}
		if want != got {
			return nil, fmt.Errorf("verification_failed: after the rename a place reads as %s, want %s", got, want)
		}
	}
	return digests, nil
}

// validIndex loads the copy, requires it to pass validation, and indexes it.
// Its errors complete a sentence that starts with which Source was read, and
// never name the copy's location.
func validIndex(copyRoot string) (sourceindex.Index, error) {
	loaded, err := workspace.Load(copyRoot)
	if err != nil {
		return sourceindex.Index{}, fmt.Errorf("does not load: %s", scrubCopyPath(err.Error(), copyRoot))
	}
	for _, d := range validation.Validate(loaded.World) {
		if d.Severity == validation.Error {
			return sourceindex.Index{}, fmt.Errorf("fails validation (%s: %s)", d.Code, scrubCopyPath(d.Message, copyRoot))
		}
	}
	index, err := workspace.BuildSourceIndex(copyRoot, loaded)
	if err != nil {
		return sourceindex.Index{}, fmt.Errorf("has no index: %s", scrubCopyPath(err.Error(), copyRoot))
	}
	return index, nil
}

type place struct {
	artifact string
	start    int
	label    string
}

// placeSequence lists every indexed place in file order, named by identity.
func placeSequence(index sourceindex.Index, identity func(kind, id string) string) []place {
	out := make([]place, 0, len(index.References))
	for _, r := range index.References {
		out = append(out, place{r.ArtifactPath, r.Range.Start.Offset,
			fmt.Sprintf("%s %s (%s) in %s", r.Subject.Kind, identity(r.Subject.Kind, r.Subject.ID), r.Role, r.ArtifactPath)})
	}
	slices.SortFunc(out, func(a, b place) int {
		if c := strings.Compare(a.artifact, b.artifact); c != 0 {
			return c
		}
		if a.start != b.start {
			return a.start - b.start
		}
		return strings.Compare(a.label, b.label)
	})
	return out
}

// renamedID maps an identity across the rename. The subject itself moves to its
// new identity, and so do the identities that are written under it (the
// attributes of a renamed data), whatever their kind.
func renamedID(plan RenamePlan, kind, id string) string {
	if kind == plan.Subject.Kind && id == plan.Subject.ID {
		return plan.NewID
	}
	if rest, under := strings.CutPrefix(id, plan.Subject.ID+"."); under {
		return plan.NewID + "." + rest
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

// digestWorkspace digests the regular files of one Workspace tree, and copies
// them under copyTo unless it is empty. Anything that is not a regular file (a
// link, a junction) is left out: a Source the loader needs would then be missing
// from the copy and the load would fail, which refuses the rename; one it does
// not need cannot change the answer.
func digestWorkspace(root, copyTo string) (map[string]string, error) {
	digests := map[string]string{}
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			if copyTo == "" {
				return nil
			}
			return os.MkdirAll(filepath.Join(copyTo, rel), 0o755)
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
		if copyTo == "" {
			return nil
		}
		return os.WriteFile(filepath.Join(copyTo, rel), data, 0o644)
	})
	return digests, err
}

// WorkspaceMatchesDigests refuses when a file was changed, added or removed
// since VerifyRename read the Workspace.
func WorkspaceMatchesDigests(root string, digests map[string]string) error {
	now, err := digestWorkspace(root, "")
	if err != nil {
		return fmt.Errorf("verification_failed: the Workspace cannot be read again: %w", err)
	}
	if !maps.Equal(now, digests) {
		return fmt.Errorf("verification_failed: the Workspace changed after it was verified; plan again")
	}
	return nil
}
