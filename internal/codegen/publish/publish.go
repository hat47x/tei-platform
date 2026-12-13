// Package publish writes one generation into an output directory and refuses
// to replace a directory a person has changed since it was generated (#5774).
//
// It joins the parts that until now were separate: record.InputRecord says
// what was read, record.Manifest lists what was written, and
// record.CompareManifests says how a new generation differs from the last one.
// This package puts them on disk together and makes the replacement decision
// from them.
//
// A published directory holds:
//
//	codegen-manifest.json  the file list with each digest (record.Manifest)
//	input-record.json      what the generation read (record.InputRecord)
//	<generated files>      the generation's own output
package publish

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/codegen/record"
)

// ManifestName and InputRecordName are the files Publish writes beside the
// generation's own output.
const (
	ManifestName    = "codegen-manifest.json"
	InputRecordName = "input-record.json"
)

// Generation is one generation to publish.
type Generation struct {
	// Files are the generated files. Their paths are relative to the output
	// directory and must not name the two record files.
	Files []record.FileContent
	// Input is what the generation read. It must validate.
	Input record.InputRecord
	// Writer names the generator in every manifest member.
	Writer string
	// Replace overwrites even when the previous generation was changed
	// after it was written. It is false by default: a person's edit is not
	// something a generation may throw away unless the caller says so.
	Replace bool
}

// Outcome says what one publish did.
type Outcome struct {
	// Diff is the change from the previously published generation. It is
	// empty on a first publish.
	Diff record.Diff
	// Manifest is the manifest now on disk.
	Manifest record.Manifest
	// ManifestDigest identifies the exact manifest bytes selected for publication.
	ManifestDigest string
	// ReplacedEdited is true when Replace was set and the previous
	// generation had been changed after it was written.
	ReplacedEdited bool
}

// ErrEdited marks a refusal to replace a generation whose files were changed
// after the previous publish.
var ErrEdited = errors.New("published generation was changed after it was written")

// ErrUnowned marks a refusal to write into a directory that exists without a
// manifest, so Publish cannot tell whether its contents are a generation's.
var ErrUnowned = errors.New("output directory holds no generation manifest")

// Publish writes gen into dir.
//
// It refuses in three cases, leaving dir untouched:
//
//   - a file the previous manifest lists no longer has the bytes it recorded
//     (someone edited the generation) and Replace is false;
//   - dir exists but holds no manifest (Publish cannot tell what it owns);
//   - dir exists as something other than a directory.
//
// Publish does not delete a file the previous generation wrote and this one no
// longer does. Deleting is destructive and a stale member is visible in
// Outcome.Diff.Removed, which is what the caller reports before deciding. A
// generation that must not keep a stale member publishes into a new directory
// instead (#5774).
func Publish(dir string, gen Generation) (Outcome, error) {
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
	} else if err := os.MkdirAll(dir, 0o755); err != nil {
		return Outcome{}, err
	}

	// The manifest goes last, so a directory interrupted mid-publish still
	// carries the previous manifest and the next publish reports the half
	// written files as changed.
	writes := make([]record.FileContent, 0, len(gen.Files)+2)
	writes = append(writes, gen.Files...)
	writes = append(writes,
		record.FileContent{Path: InputRecordName, Content: inputJSON},
		record.FileContent{Path: ManifestName, Content: manifestJSON},
	)
	if err := writeAll(dir, writes); err != nil {
		return Outcome{}, err
	}
	outcome.Manifest = current
	outcome.ManifestDigest = record.Fingerprint(manifestJSON)
	return outcome, nil
}

// ReadPrevious returns the records of a directory published earlier. exists is
// false when the directory itself does not exist. A directory that exists
// without a manifest is an error wrapping ErrUnowned.
func ReadPrevious(dir string) (manifest record.Manifest, input record.InputRecord, exists bool, err error) {
	return readPrevious(dir)
}

func validateGeneration(gen Generation) error {
	if gen.Writer == "" {
		return fmt.Errorf("a generation must name its writer")
	}
	if len(gen.Files) == 0 {
		return fmt.Errorf("a generation with no files cannot be published")
	}
	if err := gen.Input.Validate(); err != nil {
		return err
	}
	seen := make(map[string]bool, len(gen.Files))
	for _, file := range gen.Files {
		clean := filepath.ToSlash(filepath.Clean(file.Path))
		switch {
		case file.Path == "" || clean == "." || strings.HasPrefix(clean, "../"):
			return fmt.Errorf("generated file path %q must be relative to the output directory", file.Path)
		case clean == ManifestName || clean == InputRecordName:
			return fmt.Errorf("generated file %q would overwrite the generation's own record", file.Path)
		case seen[clean]:
			return fmt.Errorf("generated file %q is listed twice", file.Path)
		}
		seen[clean] = true
	}
	return nil
}

func readPrevious(dir string) (record.Manifest, record.InputRecord, bool, error) {
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return record.Manifest{}, record.InputRecord{}, false, nil
		}
		return record.Manifest{}, record.InputRecord{}, false, err
	}
	if !info.IsDir() {
		return record.Manifest{}, record.InputRecord{}, false, fmt.Errorf("output path %s is not a directory", dir)
	}
	raw, err := os.ReadFile(filepath.Join(dir, ManifestName))
	if err != nil {
		if os.IsNotExist(err) {
			return record.Manifest{}, record.InputRecord{}, false, fmt.Errorf("%w: %s", ErrUnowned, dir)
		}
		return record.Manifest{}, record.InputRecord{}, false, err
	}
	var manifest record.Manifest
	if err := unmarshalStrict(raw, &manifest); err != nil {
		return record.Manifest{}, record.InputRecord{}, false, fmt.Errorf("%s in %s: %w", ManifestName, dir, err)
	}
	if err := manifest.Validate(); err != nil {
		return record.Manifest{}, record.InputRecord{}, false, fmt.Errorf("%s in %s: %w", ManifestName, dir, err)
	}
	var input record.InputRecord
	rawInput, err := os.ReadFile(filepath.Join(dir, InputRecordName))
	switch {
	case err == nil:
		if err := unmarshalStrict(rawInput, &input); err != nil {
			return record.Manifest{}, record.InputRecord{}, false, fmt.Errorf("%s in %s: %w", InputRecordName, dir, err)
		}
		if err := input.Validate(); err != nil {
			return record.Manifest{}, record.InputRecord{}, false, fmt.Errorf("%s in %s: %w", InputRecordName, dir, err)
		}
		if manifest.Input != record.DigestHex(rawInput) {
			return record.Manifest{}, record.InputRecord{}, false, fmt.Errorf("%s in %s does not name the input record beside it", ManifestName, dir)
		}
	case os.IsNotExist(err):
		if manifest.Input != "" {
			return record.Manifest{}, record.InputRecord{}, false, fmt.Errorf("%s in %s names a missing input record: %w", ManifestName, dir, err)
		}
		// A generation written before the input record existed. Verify
		// still works; the caller learns that the record is missing from
		// the zero value.
	default:
		return record.Manifest{}, record.InputRecord{}, false, err
	}
	return manifest, input, true, nil
}

// unmarshalStrict reads exactly one record and refuses unknown fields.
func unmarshalStrict(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra json.RawMessage
	switch err := decoder.Decode(&extra); {
	case err == io.EOF:
		return nil
	case err != nil:
		return err
	default:
		return fmt.Errorf("unexpected data after the first JSON record")
	}
}

func reader(dir string) func(string) ([]byte, error) {
	return func(name string) ([]byte, error) {
		return os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
	}
}

// MemberPaths lists the files a published directory should hold, sorted. It is
// the set Publish wrote, without reading the generation's own output.
func MemberPaths(manifest record.Manifest) []string {
	paths := make([]string, 0, len(manifest.Files))
	for _, file := range manifest.Files {
		paths = append(paths, file.Path)
	}
	sort.Strings(paths)
	return paths
}

func writeAll(dir string, files []record.FileContent) error {
	for _, file := range files {
		target := filepath.Join(dir, filepath.FromSlash(file.Path))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		mode := os.FileMode(0o644)
		if file.Executable {
			// A published program is run from the generation directory as-is, so
			// the file carries the execute permission on the hosts that check it.
			mode = 0o755
		}
		if err := os.WriteFile(target, file.Content, mode); err != nil {
			return err
		}
	}
	return nil
}
