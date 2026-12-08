package publish

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/codegen/record"
)

// PublishAtomically writes gen into dir so that a reader never sees a
// half-written generation: the whole set is prepared in a staging directory
// and only then put in place of the published one.
//
// The difference from Publish is what a concurrent reader sees. Publish writes
// members one at a time into the live directory, so a reader in the middle can
// observe the new manifest with some old members, or the old manifest with
// some new ones. PublishAtomically prepares every member first and then
// replaces the directory, so a reader sees either the previous generation or
// the new one.
//
// The replacement itself is a directory swap, which no file system makes
// atomic. The window between moving the published generation aside and moving
// the new one in is the length of one rename. A reader that looks inside that
// window finds no directory at all rather than a mixed generation; a caller
// that needs the destination to be continuously present must not use this.
//
// The refusals of Publish still hold and are checked before anything is moved:
// a generation whose published members were changed after they were written is
// not replaced unless Replace is set, and a directory that holds no manifest is
// not adopted.
func PublishAtomically(dir string, gen Generation) (Outcome, error) {
	dir = filepath.Clean(dir)
	if dir == "" || dir == "." {
		return Outcome{}, fmt.Errorf("publish needs an output directory")
	}
	if err := validateGeneration(gen); err != nil {
		return Outcome{}, err
	}
	inputDigest, err := gen.Input.ManifestInput()
	if err != nil {
		return Outcome{}, fmt.Errorf("input record: %w", err)
	}
	current := record.NewManifest(inputDigest, gen.Files, gen.Writer, "")
	if err := current.Validate(); err != nil {
		return Outcome{}, fmt.Errorf("manifest of the generation: %w", err)
	}
	inputJSON, err := gen.Input.Bytes()
	if err != nil {
		return Outcome{}, err
	}
	manifestJSON, err := jsonMarshalManifest(current)
	if err != nil {
		return Outcome{}, err
	}

	var outcome Outcome
	previous, _, exists, err := readPrevious(dir)
	if err != nil {
		return Outcome{}, err
	}
	if exists {
		if err := previous.Verify(reader(dir)); err != nil {
			if !gen.Replace {
				return Outcome{}, fmt.Errorf("%w: %v", ErrEdited, err)
			}
			outcome.ReplacedEdited = true
		}
		diff, err := record.CompareManifests(previous, current)
		if err != nil {
			return Outcome{}, err
		}
		outcome.Diff = diff
	} else if info, statErr := os.Stat(dir); statErr == nil && !info.IsDir() {
		return Outcome{}, fmt.Errorf("output path %s is not a directory", dir)
	}

	writes := make([]record.FileContent, 0, len(gen.Files)+2)
	writes = append(writes, gen.Files...)
	writes = append(writes,
		record.FileContent{Path: InputRecordName, Content: inputJSON},
		record.FileContent{Path: ManifestName, Content: manifestJSON},
	)
	parent := filepath.Dir(dir)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return Outcome{}, err
	}
	staged, err := os.MkdirTemp(parent, ".tei-publish-*")
	if err != nil {
		return Outcome{}, err
	}
	if err := writeAll(staged, writes); err != nil {
		os.RemoveAll(staged)
		return Outcome{}, err
	}
	// The staged set is the generation that will be published, so it is
	// verified before anything moves: a member that failed to format would
	// otherwise be discovered by the reader, after the swap.
	if err := current.Verify(reader(staged)); err != nil {
		os.RemoveAll(staged)
		return Outcome{}, fmt.Errorf("the staged generation does not match its manifest: %w", err)
	}
	if err := swapIntoPlace(dir, staged); err != nil {
		os.RemoveAll(staged)
		return Outcome{}, err
	}
	outcome.Manifest = current
	outcome.ManifestDigest = record.Fingerprint(manifestJSON)
	return outcome, nil
}

// swapIntoPlace replaces dir with staged, keeping the old generation until the
// new one is in place so a failed swap can put it back.
func swapIntoPlace(dir, staged string) error {
	backup := staged + ".previous"
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return os.Rename(staged, dir)
	}
	if err := os.Rename(dir, backup); err != nil {
		return fmt.Errorf("move the published generation aside: %w", err)
	}
	if err := os.Rename(staged, dir); err != nil {
		// Put the old generation back: a failed swap must leave the
		// directory as it was, not missing.
		if restoreErr := os.Rename(backup, dir); restoreErr != nil {
			return fmt.Errorf("put the new generation in place: %w (and could not restore the previous one: %v)", err, restoreErr)
		}
		return fmt.Errorf("put the new generation in place: %w", err)
	}
	if err := os.RemoveAll(backup); err != nil {
		// The new generation is in place. A leftover backup is noise, not a
		// failure of the publish, so it is reported without undoing the swap.
		return fmt.Errorf("remove the previous generation %s: %w", backup, err)
	}
	return nil
}

// jsonMarshalManifest serializes one manifest the way Publish writes it.
func jsonMarshalManifest(manifest record.Manifest) ([]byte, error) {
	raw, err := json.Marshal(manifest)
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

// ErrStaging marks a publish whose staged generation could not be prepared.
var ErrStaging = errors.New("the generation could not be staged")

// StagingDirectoryPrefix is the prefix of the temporary directory a staged
// publish uses. A reader that lists the parent directory should ignore it.
const StagingDirectoryPrefix = ".tei-publish-"

// IsStagingDirectory reports whether a path names a staged publish directory.
func IsStagingDirectory(path string) bool {
	return strings.HasPrefix(filepath.Base(path), StagingDirectoryPrefix)
}
