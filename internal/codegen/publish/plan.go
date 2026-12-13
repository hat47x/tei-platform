package publish

import (
	"fmt"
	"path/filepath"

	"tei/internal/codegen/record"
)

// prepared is one generation checked against the directory it would be written
// to. It is the decision Publish and PublishAtomically both make before they
// write anything, kept apart from the writing so a caller can ask what would
// happen without touching the directory.
type prepared struct {
	// Current is the manifest this generation would publish.
	Current record.Manifest
	// InputJSON and ManifestJSON are the two records written beside it.
	InputJSON    []byte
	ManifestJSON []byte
	// Previous is true when the directory already holds a published generation.
	Previous bool
	// Diff is the change from the previous generation, computed from its
	// recorded members. It is empty on a first publish.
	Diff record.Diff
	// ReplacedEdited is true when the previous generation's files were changed
	// after they were written and Replace overrides the refusal.
	ReplacedEdited bool
}

// prepare checks one generation against dir exactly as Publish does, and
// returns what it would write. It writes nothing: the directory may not exist,
// and a refusal leaves it as it was.
func prepare(dir string, gen Generation) (prepared, error) {
	dir = filepath.Clean(dir)
	if dir == "" || dir == "." {
		return prepared{}, fmt.Errorf("publish needs an output directory")
	}
	if err := validateGeneration(gen); err != nil {
		return prepared{}, err
	}
	inputDigest, err := gen.Input.ManifestInput()
	if err != nil {
		return prepared{}, fmt.Errorf("input record: %w", err)
	}
	current := record.NewManifest(inputDigest, gen.Files, gen.Writer, "")
	if err := current.Validate(); err != nil {
		return prepared{}, fmt.Errorf("manifest of the generation: %w", err)
	}
	inputJSON, err := gen.Input.Bytes()
	if err != nil {
		return prepared{}, err
	}
	manifestJSON, err := jsonMarshalManifest(current)
	if err != nil {
		return prepared{}, err
	}

	out := prepared{Current: current, InputJSON: inputJSON, ManifestJSON: manifestJSON}
	previous, _, exists, err := readPrevious(dir)
	if err != nil {
		return prepared{}, err
	}
	if !exists {
		return out, nil
	}
	out.Previous = true
	if err := previous.Verify(reader(dir)); err != nil {
		if !gen.Replace {
			return prepared{}, fmt.Errorf("%w: %v", ErrEdited, err)
		}
		out.ReplacedEdited = true
	}
	diff, err := record.CompareManifests(previous, current)
	if err != nil {
		return prepared{}, err
	}
	out.Diff = diff
	return out, nil
}

// Plan reports what publishing this generation would answer, without writing
// anything into dir.
//
// The refusals are the same as Publish: a published generation whose files were
// changed after they were written is refused unless gen.Replace says otherwise,
// and a directory that holds no manifest is not adopted. A caller uses the plan
// to see the change and the refusal before deciding to publish; the plan is not
// a reservation, so a concurrent writer can still change the directory between
// the plan and the publish.
func Plan(dir string, gen Generation) (Outcome, error) {
	prepared, err := prepare(dir, gen)
	if err != nil {
		return Outcome{}, err
	}
	return Outcome{
		Diff:           prepared.Diff,
		Manifest:       prepared.Current,
		ManifestDigest: record.Fingerprint(prepared.ManifestJSON),
		ReplacedEdited: prepared.ReplacedEdited,
		Previous:       prepared.Previous,
	}, nil
}
