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
	previous, _, exists, err := ReadPrevious(dir)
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
		if hostAware {
			if err := conflictsWithHost(dir, gen.Files, previous, false); err != nil {
				return prepared{}, err
			}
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
	if hostAware {
		// Publish owns a directory with a manifest and leaves its member
		// conflicts to its own rules; the physical and record-path checks
		// belong to a placement, which writes into a Host's directory.
		if err := conflictsWithHost(dir, gen.Files, previous, true); err != nil {
			return prepared{}, err
		}
	}
	diff, err := record.CompareManifests(previous, current)
	if err != nil {
		return prepared{}, err
	}
	out.Diff = diff
	out.HostAware = hostAware
	return out, nil
}

// conflictsWithHost refuses a path a placement would write that the destination
// already holds outside a generation, and refuses a path that is not a regular
// file or whose parent directories are not real directories.
//
// The members and the two records written beside them are all checked: a Host
// that already holds input-record.json or codegen-manifest.json but no
// generation manifest is not a directory this placement may adopt, and a
// record path is not exempt because it is not a member.
//
// The check is physical as well as lexical: a symbolic link at the destination,
// at a member path, or at a parent directory is refused, so a placement cannot
// write through a link into a file the Host owns. A hard link cannot be
// distinguished from the file it names by content, so this refusal covers the
// link forms the directory entry states; the ownership it does not prove is not
// claimed.
func conflictsWithHost(dir string, files []record.FileContent, previous record.Manifest, previousExists bool) error {
	owned := make(map[string]bool, len(previous.Files)+2)
	for _, file := range previous.Files {
		owned[filepath.ToSlash(filepath.Clean(file.Path))] = true
	}
	if previousExists {
		// This placement wrote the two records beside the members before, so
		// they are this generation's to replace; a first placement has not.
		owned[InputRecordName] = true
		owned[ManifestName] = true
	}
	paths := make([]string, 0, len(files)+2)
	for _, file := range files {
		paths = append(paths, filepath.ToSlash(filepath.Clean(file.Path)))
	}
	paths = append(paths, InputRecordName, ManifestName)
	conflicts := make([]string, 0, len(paths))
	for _, path := range paths {
		present, err := physicalHostPathConflict(dir, path)
		if err != nil {
			return err
		}
		if present && !owned[path] {
			conflicts = append(conflicts, path)
		}
	}
	if len(conflicts) != 0 {
		sort.Strings(conflicts)
		return fmt.Errorf("%w: %s", ErrConflict, strings.Join(conflicts, ", "))
	}
	return nil
}

// physicalHostPathConflict reports whether dir already holds a regular file at
// path, and refuses a destination, a parent directory or the leaf that is not
// what a placement may write through.
func physicalHostPathConflict(dir, path string) (bool, error) {
	if fi, err := os.Lstat(dir); err == nil {
		if fi.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("%w: the destination %s is a symbolic link", ErrConflict, dir)
		}
		if !fi.IsDir() {
			return false, fmt.Errorf("%w: the destination %s is not a directory", ErrConflict, dir)
		}
	} else if !os.IsNotExist(err) {
		return false, err
	}
	// A parent directory that is a link or a non-directory would send the write
	// somewhere other than the path this generation names.
	parent := filepath.Dir(filepath.FromSlash(path))
	components := strings.Split(filepath.ToSlash(parent), "/")
	prefix := ""
	for _, component := range components {
		if component == "" || component == "." {
			continue
		}
		if prefix == "" {
			prefix = component
		} else {
			prefix = prefix + "/" + component
		}
		at := filepath.Join(dir, filepath.FromSlash(prefix))
		fi, err := os.Lstat(at)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return false, err
		}
		if fi.Mode()&os.ModeSymlink != 0 {
			return false, fmt.Errorf("%w: a parent of %s is a symbolic link: %s", ErrConflict, path, prefix)
		}
		if !fi.IsDir() {
			return false, fmt.Errorf("%w: a parent of %s is not a directory: %s", ErrConflict, path, prefix)
		}
	}
	leaf := filepath.Join(dir, filepath.FromSlash(path))
	fi, err := os.Lstat(leaf)
	if os.IsNotExist(err) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.Mode().IsRegular() {
		return false, fmt.Errorf("%w: %s is not a regular file; a placement does not write through it", ErrConflict, path)
	}
	return true, nil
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
