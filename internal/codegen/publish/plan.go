package publish

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/codegen/record"
)

// prepared is one generation checked against the directory it would be written
// to. It is the decision Publish and PublishAtomically both make before they
// write anything, kept apart from the writing so a caller can ask what would
// happen without touching the directory.
type prepared struct {
	// Current is the manifest this generation would publish.
	Current record.Manifest
	// Files are the generated members themselves, as the writer produced them.
	Files []record.FileContent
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
	// HostAware is true when the directory may hold files the generation does
	// not manage. The manifest of the placement does not claim those files.
	HostAware bool
}

// ErrConflict marks a refusal to write a member path that the destination
// already holds outside a generation. A generated file is never written over a
// file the generation did not write, with or without Replace: adoption of a
// hand-written file is a separate decision its owner makes, not a publish
// option.
var ErrConflict = errors.New("destination holds a file this generation did not write")

// prepare checks one generation against dir exactly as Publish does, and
// returns what it would write. It writes nothing: the directory may not exist,
// and a refusal leaves it as it was.
//
// hostAware allows dir to hold files the generation does not manage. Publish
// owns the whole directory and refuses a directory it cannot account for;
// placement writes into a Host that already has its own files, so only the
// member paths are considered. An unrelated file is left alone. A member path
// the directory already holds outside a generation is refused with ErrConflict.
func prepare(dir string, gen Generation, hostAware bool) (prepared, error) {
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

	out := prepared{Current: current, Files: gen.Files, InputJSON: inputJSON, ManifestJSON: manifestJSON}
	previous, _, exists, err := readPrevious(dir)
	if err != nil {
		// In a Host directory the absence of a generation manifest is the
		// normal state: the Host had its own files before this placement. The
		// absence is only information for a placement; a refusal in that case
		// would make it impossible to place anything beside a Host's files.
		if !hostAware || !errors.Is(err, ErrUnowned) {
			return prepared{}, err
		}
		previous = record.Manifest{}
		exists = false
		out.Previous = false
	}
	if !exists {
		if err := conflictsWithHost(dir, gen.Files, previous); err != nil {
			return prepared{}, err
		}
		out.HostAware = hostAware
		return out, nil
	}
	out.Previous = true
	if err := previous.Verify(reader(dir)); err != nil {
		if !gen.Replace {
			return prepared{}, fmt.Errorf("%w: %v", ErrEdited, err)
		}
		out.ReplacedEdited = true
	}
	if err := conflictsWithHost(dir, gen.Files, previous); err != nil {
		return prepared{}, err
	}
	diff, err := record.CompareManifests(previous, current)
	if err != nil {
		return prepared{}, err
	}
	out.Diff = diff
	out.HostAware = hostAware
	return out, nil
}

// conflictsWithHost refuses a member path that the destination already holds
// outside the previous generation. The previous manifest lists the paths this
// generation wrote before, so a path in it is up for replacement; a path the
// directory holds without that record belongs to someone else.
func conflictsWithHost(dir string, files []record.FileContent, previous record.Manifest) error {
	owned := make(map[string]bool, len(previous.Files))
	for _, file := range previous.Files {
		owned[file.Path] = true
	}
	var conflicts []string
	for _, file := range files {
		path := filepath.ToSlash(filepath.Clean(file.Path))
		if owned[path] {
			continue
		}
		if _, err := os.Lstat(filepath.Join(dir, filepath.FromSlash(path))); err == nil {
			conflicts = append(conflicts, path)
		} else if !os.IsNotExist(err) {
			return err
		}
	}
	if len(conflicts) != 0 {
		sort.Strings(conflicts)
		return fmt.Errorf("%w: %s", ErrConflict, strings.Join(conflicts, ", "))
	}
	return nil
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
	prepared, err := prepare(dir, gen, false)
	if err != nil {
		return Outcome{}, err
	}
	return outcomeOf(prepared), nil
}

// PlanPlace reports what Place would answer, without writing anything into a
// Host directory.
//
// The Host may hold its own files. Only the member paths are considered: an
// unrelated file is left alone, a member path the Host already holds outside a
// generation is refused with ErrConflict, and a member the previous placement
// wrote is replaceable after the same edited-file check Publish makes.
func PlanPlace(dir string, gen Generation) (Outcome, error) {
	prepared, err := prepare(dir, gen, true)
	if err != nil {
		return Outcome{}, err
	}
	return outcomeOf(prepared), nil
}

// Place writes gen into a Host directory that may already hold files this
// generation does not manage.
//
// It differs from Publish in one decision: a directory without a generation
// manifest is not refused, because a Host has its own files before a placement.
// The member paths are checked instead: a path the Host holds outside a
// generation is refused with ErrConflict before anything is written, and an
// unrelated file is never read, moved or removed. The manifest written beside
// the members lists only the files this generation owns, so the next placement
// replaces those and leaves the rest of the Host alone.
func Place(dir string, gen Generation) (Outcome, error) {
	prepared, err := prepare(dir, gen, true)
	if err != nil {
		return Outcome{}, err
	}
	return writeGeneration(dir, prepared)
}

// outcomeOf projects a checked generation onto the outcome a publish or plan
// reports.
func outcomeOf(prepared prepared) Outcome {
	return Outcome{
		Diff:           prepared.Diff,
		Manifest:       prepared.Current,
		ManifestDigest: record.Fingerprint(prepared.ManifestJSON),
		ReplacedEdited: prepared.ReplacedEdited,
		Previous:       prepared.Previous,
		HostAware:      prepared.HostAware,
	}
}
