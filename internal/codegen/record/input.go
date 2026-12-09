package record

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"tei/internal/core"
)

// InputRecord says what one generation read (#5774). A caller writes it
// beside the output, and the Manifest of that output names its digest in
// Input, so a later reader can tell whether the files it holds still come
// from the inputs they claim.
//
// The record states observations, not acceptance: it has no "accepted" field
// and says nothing about who approved the design. Whether the generation read
// a committed revision or a working tree shows in Commit and Changes. An
// empty Commit means the generation did not know the commit; it is never
// guessed.
type InputRecord struct {
	Schema    string       `json:"schema"`
	Generator GeneratorPin `json:"generator"`
	// Lock is the digest of the lock bytes the generation read. It is empty
	// when the generation read no lock; an unlocked generation does not
	// invent one.
	Lock string `json:"lock,omitempty"`
	// Workspace is the manifest the same Load read, and SourceRevision the
	// managed Source set that Load observed.
	Workspace      WorkspacePin `json:"workspace"`
	SourceRevision string       `json:"sourceRevision"`
	// Rule is the one design element lowered in draft.1.
	Rule SourcePin `json:"rule,omitzero"`
	// Rules are the design elements lowered in multi-rule records, ordered by unique ID.
	Rules []SourcePin `json:"rules,omitempty"`
	// Target names where the output was written.
	Target TargetPin `json:"target"`
	// Commit is the commit of the checkout the generation ran in, empty
	// when unknown.
	Commit string `json:"commit,omitempty"`
	// Changes are the uncommitted paths of that checkout, sorted by path.
	// They are meaningful only with Commit: when Commit is empty the
	// generation did not observe a checkout, and Changes must be empty
	// because there is no tree whose changes could have been listed. An
	// empty list with a Commit means the tree was clean.
	Changes []ChangedFile `json:"changes"`
	// ExternalInputs are inputs read from outside the checkout, sorted by ID.
	ExternalInputs []ExternalInput `json:"externalInputs"`
}

// GeneratorPin names the generator Source and the digest of its bytes.
type GeneratorPin struct {
	ID      string `json:"id"`
	Version string `json:"version"`
	// SourceDigest is omitted in multi-rule records when Source bytes were not observed.
	SourceDigest string `json:"sourceDigest,omitempty"`
}

// WorkspacePin is the Workspace manifest the generation's Load read.
type WorkspacePin struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// SourcePin is the design element the generation lowered, the path of the
// artifact that declares it, the byte range of the definition, and the digest
// of the artifact bytes the range was checked against.
type SourcePin struct {
	Subject      SubjectPin  `json:"subject"`
	ArtifactPath string      `json:"artifactPath"`
	Range        SourceRange `json:"range"`
	Role         string      `json:"role"`
	Digest       string      `json:"digest"`
}

// SubjectPin names the design element by kind and Canonical ID.
type SubjectPin struct {
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// SourceRange is the half-open span [Start, End) of the artifact.
type SourceRange struct {
	Start SourcePosition `json:"start"`
	End   SourcePosition `json:"end"`
}

// SourcePosition is one end of a SourceRange. Offset counts UTF-8 bytes; Line
// and Column are 1-based and Column counts bytes, as in the Source Index.
type SourcePosition struct {
	Offset int `json:"offset"`
	Line   int `json:"line"`
	Column int `json:"column"`
}

// TargetPin describes the effective target settings used by generation.
type TargetPin struct {
	Language string `json:"language"`
	Package  string `json:"package"`
	// Reader is the selected Go reader realization, when one was emitted.
	Reader string `json:"reader,omitempty"`
}

// ChangedFile is one uncommitted path of the checkout. State is one of the
// Change* values; SHA256 is the digest of the bytes on disk and is empty only
// for a deleted path.
type ChangedFile struct {
	Path   string `json:"path"`
	State  string `json:"state"`
	SHA256 string `json:"sha256,omitempty"`
}

// ExternalInput is one input read from outside the checkout, such as a lock
// or a contract file. Version is the declared version when it has one.
type ExternalInput struct {
	ID      string `json:"id"`
	Version string `json:"version,omitempty"`
	Digest  string `json:"digest"`
}

// Change states of ChangedFile.
const (
	ChangeAdded    = "added"
	ChangeModified = "modified"
	ChangeDeleted  = "deleted"
)

var (
	// inputDigestPattern matches the digest form the input record uses.
	inputDigestPattern = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	// commitPattern matches a git object name: SHA-1 or SHA-256.
	commitPattern = regexp.MustCompile(`^([0-9a-f]{40}|[0-9a-f]{64})$`)
	// inputNamePattern matches the role and target language names.
	inputNamePattern = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	// packagePattern matches a Go package clause that can be built.
	packagePattern = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
)

// NewInputRecord returns r with its rules, changes and external inputs sorted, so two
// observations of the same inputs give the same bytes whatever order the
// caller listed them in, and rejects a record that does not validate.
func NewInputRecord(r InputRecord) (InputRecord, error) {
	if r.Rules != nil {
		r.Rules = append([]SourcePin{}, r.Rules...)
		sort.Slice(r.Rules, func(i, j int) bool { return r.Rules[i].Subject.ID < r.Rules[j].Subject.ID })
	}
	r.Changes = append([]ChangedFile(nil), r.Changes...)
	r.ExternalInputs = append([]ExternalInput(nil), r.ExternalInputs...)
	if r.Changes == nil {
		r.Changes = []ChangedFile{}
	}
	if r.ExternalInputs == nil {
		r.ExternalInputs = []ExternalInput{}
	}
	sort.SliceStable(r.Changes, func(i, j int) bool { return r.Changes[i].Path < r.Changes[j].Path })
	sort.SliceStable(r.ExternalInputs, func(i, j int) bool { return r.ExternalInputs[i].ID < r.ExternalInputs[j].ID })
	if err := r.Validate(); err != nil {
		return InputRecord{}, err
	}
	return r, nil
}

// Validate reports the first way r breaks the input record schema, or nil.
func (r InputRecord) Validate() error {
	switch {
	case r.Schema != InputRecordSchema && r.Schema != InputRecordSchemaV2 && r.Schema != InputRecordSchemaV3:
		return fmt.Errorf("unsupported input record schema %q", r.Schema)
	case r.Generator.ID == "":
		return fmt.Errorf("input record has no generator ID")
	case !core.ValidNumericVersion(r.Generator.Version):
		return fmt.Errorf("input record generator %s: version %q must be major.minor.patch", r.Generator.ID, r.Generator.Version)
	case (r.Schema == InputRecordSchema || r.Generator.SourceDigest != "") && !inputDigestPattern.MatchString(r.Generator.SourceDigest):
		return fmt.Errorf("input record generator %s: source digest %q is not sha256:<64 lower-case hex>", r.Generator.ID, r.Generator.SourceDigest)
	case r.Lock != "" && !inputDigestPattern.MatchString(r.Lock):
		return fmt.Errorf("input record lock %q is not sha256:<64 lower-case hex>", r.Lock)
	case r.Workspace.Path == "":
		return fmt.Errorf("input record has no Workspace manifest path")
	case !inputDigestPattern.MatchString(r.Workspace.SHA256):
		return fmt.Errorf("input record Workspace %s: digest %q is not sha256:<64 lower-case hex>", r.Workspace.Path, r.Workspace.SHA256)
	case !inputDigestPattern.MatchString(r.SourceRevision):
		return fmt.Errorf("input record source revision %q is not sha256:<64 lower-case hex>", r.SourceRevision)
	}
	if err := r.validateRules(); err != nil {
		return err
	}
	switch {
	case !inputNamePattern.MatchString(r.Target.Language):
		return fmt.Errorf("input record target language %q does not match %s", r.Target.Language, inputNamePattern)
	case !packagePattern.MatchString(r.Target.Package):
		return fmt.Errorf("input record target package %q is not a Go package name", r.Target.Package)
	case r.Target.Package == "_":
		return fmt.Errorf("input record target package %q cannot be built", r.Target.Package)
	case r.Schema == InputRecordSchemaV3 && (r.Target.Reader == "" || r.Target.Language != "go" || strings.TrimSpace(r.Target.Reader) != r.Target.Reader):
		return fmt.Errorf("input record target reader %q must name a Go reader realization", r.Target.Reader)
	case r.Schema != InputRecordSchemaV3 && r.Target.Reader != "":
		return fmt.Errorf("input record target reader requires draft.3")
	case r.Commit != "" && !commitPattern.MatchString(r.Commit):
		return fmt.Errorf("input record commit %q is not a git object name", r.Commit)
	}
	if err := validateChanges(r.Commit, r.Changes); err != nil {
		return err
	}
	return validateExternalInputs(r.ExternalInputs)
}

func (r InputRecord) validateRules() error {
	if r.Schema == InputRecordSchema {
		if r.Rules != nil {
			return fmt.Errorf("draft.1 input record cannot contain a rules list")
		}
		return r.Rule.validate()
	}
	if r.Rule != (SourcePin{}) || len(r.Rules) == 0 {
		return fmt.Errorf("%s requires a nonempty rules list and no singular rule", r.Schema)
	}
	for i, rule := range r.Rules {
		if err := rule.validate(); err != nil {
			return err
		}
		if i > 0 && r.Rules[i-1].Subject.ID >= rule.Subject.ID {
			return fmt.Errorf("input record rules must be sorted by ID with no repeats: %s after %s", rule.Subject.ID, r.Rules[i-1].Subject.ID)
		}
	}
	return nil
}

func (p SourcePin) validate() error {
	switch {
	case p.Subject.Kind == "":
		return fmt.Errorf("input record rule has no subject kind")
	case p.Subject.ID == "":
		return fmt.Errorf("input record rule has no subject ID")
	case p.ArtifactPath == "":
		return fmt.Errorf("input record rule %s has no artifact path", p.Subject.ID)
	case !inputNamePattern.MatchString(p.Role):
		return fmt.Errorf("input record rule %s: role %q does not match %s", p.Subject.ID, p.Role, inputNamePattern)
	case !inputDigestPattern.MatchString(p.Digest):
		return fmt.Errorf("input record rule %s: digest %q is not sha256:<64 lower-case hex>", p.Subject.ID, p.Digest)
	}
	for _, end := range []SourcePosition{p.Range.Start, p.Range.End} {
		if end.Offset < 0 || end.Line < 1 || end.Column < 1 {
			return fmt.Errorf("input record rule %s: position %+v needs offset >= 0, line and column >= 1", p.Subject.ID, end)
		}
	}
	if p.Range.Start.Offset >= p.Range.End.Offset {
		return fmt.Errorf("input record rule %s: range %+v is empty or reversed", p.Subject.ID, p.Range)
	}
	return nil
}

func validateChanges(commit string, changes []ChangedFile) error {
	if changes == nil {
		return fmt.Errorf("input record has no changes list; a clean checkout lists none")
	}
	if commit == "" && len(changes) != 0 {
		return fmt.Errorf("input record lists %d uncommitted path(s) but no commit; a generation that did not observe a checkout cannot list its changes", len(changes))
	}
	for i, change := range changes {
		switch {
		case change.Path == "":
			return fmt.Errorf("input record change %d has no path", i)
		case i > 0 && changes[i-1].Path >= change.Path:
			return fmt.Errorf("input record changes are not sorted by path with no repeats: %s after %s", change.Path, changes[i-1].Path)
		case change.State != ChangeAdded && change.State != ChangeModified && change.State != ChangeDeleted:
			return fmt.Errorf("input record change %s: state %q is not added, modified or deleted", change.Path, change.State)
		case change.State == ChangeDeleted && change.SHA256 != "":
			return fmt.Errorf("input record change %s: a deleted path has no digest, got %q", change.Path, change.SHA256)
		case change.State != ChangeDeleted && !inputDigestPattern.MatchString(change.SHA256):
			return fmt.Errorf("input record change %s: digest %q is not sha256:<64 lower-case hex>", change.Path, change.SHA256)
		}
	}
	return nil
}

func validateExternalInputs(inputs []ExternalInput) error {
	if inputs == nil {
		return fmt.Errorf("input record has no external inputs list; a generation that read none lists none")
	}
	for i, input := range inputs {
		switch {
		case input.ID == "":
			return fmt.Errorf("input record external input %d has no ID", i)
		case i > 0 && inputs[i-1].ID >= input.ID:
			return fmt.Errorf("input record external inputs are not sorted by ID with no repeats: %s after %s", input.ID, inputs[i-1].ID)
		case !inputDigestPattern.MatchString(input.Digest):
			return fmt.Errorf("input record external input %s: digest %q is not sha256:<64 lower-case hex>", input.ID, input.Digest)
		}
	}
	return nil
}

// Fingerprint returns the digest of content in the "sha256:<hex>" form the
// input record uses for every digest it holds.
func Fingerprint(content []byte) string {
	return "sha256:" + DigestHex(content)
}

// DigestHex returns the lower-case hex SHA-256 of content, the bare form a
// Manifest records.
func DigestHex(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// Bytes returns the record as JSON once Validate accepts it. The bytes are
// canonical: encoding/json writes the fields in declaration order, and
// NewInputRecord fixes the order of the lists, so the same observation
// always gives the same bytes and the same digest.
func (r InputRecord) Bytes() ([]byte, error) {
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return json.Marshal(r)
}

// Digest returns the digest of Bytes in the "sha256:" form, which is what a
// later reader compares.
func (r InputRecord) Digest() (string, error) {
	raw, err := r.Bytes()
	if err != nil {
		return "", err
	}
	return Fingerprint(raw), nil
}

// ManifestInput returns the digest of Bytes in the bare lower-case hex form a
// Manifest records in Input.
func (r InputRecord) ManifestInput() (string, error) {
	raw, err := r.Bytes()
	if err != nil {
		return "", err
	}
	return DigestHex(raw), nil
}
