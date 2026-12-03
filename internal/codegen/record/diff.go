package record

import (
	"fmt"
	"sort"
)

// Diff is what changed between two Manifests of generated files. It answers
// the question a regeneration asks before it writes anything: which members
// the previous generation wrote that this one no longer does, which ones it
// adds, which ones it rewrites, and which ones stay byte-identical.
//
// It compares manifests, not directories. A file that a person edited after
// generation is still "kept" here when the generator would write the same
// bytes again; whether the bytes on disk still match the manifest is a
// separate observation (see Verify).
type Diff struct {
	// Added are paths in current that previous does not list, sorted.
	Added []string
	// Removed are paths in previous that current does not list, sorted.
	Removed []string
	// Changed are paths both list with different digests, sorted.
	Changed []string
	// Kept are paths both list with the same digest, sorted.
	Kept []string
}

// Empty reports whether the two manifests describe the same files with the
// same bytes.
func (d Diff) Empty() bool {
	return len(d.Added) == 0 && len(d.Removed) == 0 && len(d.Changed) == 0
}

// String renders the diff as one line per non-empty group, for a report.
func (d Diff) String() string {
	groups := []struct {
		name  string
		paths []string
	}{{"added", d.Added}, {"removed", d.Removed}, {"changed", d.Changed}, {"kept", d.Kept}}
	out := ""
	for _, group := range groups {
		for _, path := range group.paths {
			if out != "" {
				out += "\n"
			}
			out += group.name + " " + path
		}
	}
	return out
}

// CompareManifests diffs two manifests by path and SHA-256. Both must be well
// formed, so a caller cannot compare a manifest that would not have been
// written. The result lists every path once, in one of the four groups.
//
// A member whose Writer or Hook differs but whose bytes agree is Kept: the
// bytes are what a reader consumes, and the provenance fields describe the
// generation, not the artifact. Callers that need provenance changes must
// compare those fields themselves.
func CompareManifests(previous, current Manifest) (Diff, error) {
	if err := previous.Validate(); err != nil {
		return Diff{}, fmt.Errorf("previous manifest: %w", err)
	}
	if err := current.Validate(); err != nil {
		return Diff{}, fmt.Errorf("current manifest: %w", err)
	}
	before := make(map[string]string, len(previous.Files))
	for _, file := range previous.Files {
		before[file.Path] = file.SHA256
	}
	after := make(map[string]string, len(current.Files))
	for _, file := range current.Files {
		after[file.Path] = file.SHA256
	}
	diff := Diff{Added: []string{}, Removed: []string{}, Changed: []string{}, Kept: []string{}}
	for path, digest := range after {
		prior, ok := before[path]
		switch {
		case !ok:
			diff.Added = append(diff.Added, path)
		case prior != digest:
			diff.Changed = append(diff.Changed, path)
		default:
			diff.Kept = append(diff.Kept, path)
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			diff.Removed = append(diff.Removed, path)
		}
	}
	sort.Strings(diff.Added)
	sort.Strings(diff.Removed)
	sort.Strings(diff.Changed)
	sort.Strings(diff.Kept)
	return diff, nil
}

// Verify reports the first member of the manifest whose bytes on disk differ
// from the digest the manifest records, or nil when all agree. read returns
// the bytes of a member path.
//
// It observes the files a manifest lists; it does not say that the directory
// holds nothing else. A stale file the manifest never listed is not found
// here, which is why a generation that replaces a directory compares the
// whole member set (see CompareManifests) rather than only verifying.
func (m Manifest) Verify(read func(path string) ([]byte, error)) error {
	if err := m.Validate(); err != nil {
		return err
	}
	for _, file := range m.Files {
		content, err := read(file.Path)
		if err != nil {
			return fmt.Errorf("manifest member %s: %w", file.Path, err)
		}
		if got := DigestHex(content); got != file.SHA256 {
			return fmt.Errorf("manifest member %s: bytes on disk have digest %s, manifest records %s", file.Path, got, file.SHA256)
		}
	}
	return nil
}
