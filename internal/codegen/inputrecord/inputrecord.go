// Package inputrecord builds the input record of a generation from the same
// Workspace Load that supplied the design element (#5774).
//
// The point of the package is the word "same". A generator can write down what
// it read in two ways: re-read the Workspace after generating, or take the
// values out of the Load it already used. The first can report a later state
// than the one that produced the files, so this package only offers the
// second: FromLoad indexes the very Load that the caller lowered.
package inputrecord

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"tei/internal/codegen/record"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// Options are the inputs of one observation besides the Load.
type Options struct {
	// Root is the Workspace directory the Load was made from. The Source
	// bytes are read from it through the same-load index.
	Root string
	// Rule is the Canonical ID of the design element the generation lowered.
	Rule string
	// Rules names all lowered elements for a draft.2 generation.
	Rules []string
	// Generator pins the generator Source. Required.
	Generator record.GeneratorPin
	// Target names where the output is written. Required.
	Target record.TargetPin
	// Lock is the digest of the lock bytes the generation read, when it read
	// one. An unlocked generation leaves it empty.
	Lock string
	// Commit and Changes describe the checkout the generation ran in, when
	// it knew one. They are passed through unchanged.
	Commit  string
	Changes []record.ChangedFile
	// External inputs read outside the checkout, such as the target
	// contract or the authoring binding.
	ExternalInputs []record.ExternalInput
	// ObserveSelectedAuthoring records the selected source's authoring
	// contract, not the query/record Reader of the generated application.
	ObserveSelectedAuthoring bool
	// Kind names the kind of the design element. It defaults to
	// "semantic-validation", the only kind this package currently serves;
	// another kind is refused rather than guessed, so a caller that lowers
	// something else has to extend the mapping here.
	Kind string
}

// FromLoad builds the input record of a generation from loaded, the same
// Workspace Load the caller lowered. It indexes that Load once and resolves
// each rule to its single Source definition. It checks the indexed byte ranges
// against the same loaded bytes before recording the manifest identity,
// managed Source revision and declaring artifact digests.
//
// It does not re-load the Workspace. The caller must lower and record the
// same loaded snapshot.
func FromLoad(loaded workspace.Result, opts Options) (record.InputRecord, error) {
	input, _, err := FromLoadWithObservation(loaded, opts)
	return input, err
}

// FromLoadWithObservation returns the input record and the same observation
// used to build it, for publishers that also retain its Source inventory.
func FromLoadWithObservation(loaded workspace.Result, opts Options) (record.InputRecord, WorkspaceObservation, error) {
	kind := opts.Kind
	if kind == "" {
		kind = "semantic-validation"
	}
	if kind != "semantic-validation" {
		return record.InputRecord{}, WorkspaceObservation{}, fmt.Errorf("input record does not know how to observe design kind %q", kind)
	}
	ids := opts.Rules
	if ids == nil {
		if strings.TrimSpace(opts.Rule) == "" {
			return record.InputRecord{}, WorkspaceObservation{}, fmt.Errorf("input record needs the rule Canonical ID that was lowered")
		}
		ids = []string{opts.Rule}
	} else if opts.Rule != "" || len(ids) == 0 {
		return record.InputRecord{}, WorkspaceObservation{}, fmt.Errorf("input record needs either a singular rule or a nonempty rules list")
	}
	observation, err := ObserveRules(loaded, opts.Root, ids)
	if err != nil {
		return record.InputRecord{}, WorkspaceObservation{}, err
	}
	input := record.InputRecord{
		Schema:         record.InputRecordSchema,
		Generator:      opts.Generator,
		Lock:           opts.Lock,
		Workspace:      observation.Workspace,
		SourceRevision: observation.SourceRevision,
		Target:         opts.Target,
		Commit:         opts.Commit,
		Changes:        opts.Changes,
		ExternalInputs: opts.ExternalInputs,
	}
	if opts.Rules == nil {
		input.Rule = observation.Rules[0]
	} else {
		input.Schema = record.InputRecordSchemaV2
		if opts.Target.Reader != "" {
			input.Schema = record.InputRecordSchemaV3
		}
		input.Rules = observation.Rules
	}
	if opts.ObserveSelectedAuthoring {
		input.ExternalInputs = append([]record.ExternalInput(nil), input.ExternalInputs...)
		selected := make(map[string]bool, len(observation.Rules))
		for _, rule := range observation.Rules {
			selected[rule.ArtifactPath] = true
		}
		for _, read := range loaded.AuthoringSources {
			if !selected[read.Path] {
				continue
			}
			binding, err := json.Marshal(read.Language)
			if err != nil {
				return record.InputRecord{}, WorkspaceObservation{}, err
			}
			input.ExternalInputs = append(input.ExternalInputs, record.ExternalInput{
				ID:      "authoring-binding:" + read.Language.LanguageID + ":" + read.Language.ImplementationID + ":" + read.Path,
				Version: read.Language.ContractVersion,
				Digest:  record.Fingerprint(binding),
			})
		}
	}
	validated, err := record.NewInputRecord(input)
	if err != nil {
		return record.InputRecord{}, WorkspaceObservation{}, err
	}
	return validated, observation, nil
}

// WorkspaceObservation pins the declaring source of each lowered validation
// and the managed source revision in the generation's Workspace load.
type WorkspaceObservation struct {
	Workspace      record.WorkspacePin `json:"workspace"`
	SourceRevision string              `json:"sourceRevision"`
	// SourceArtifacts lists the members of SourceRevision in path order.
	SourceArtifacts []sourceindex.Artifact `json:"sourceArtifacts"`
	Rules           []record.SourcePin     `json:"rules"`
}

// ObserveRules reads pins in canonical rule order from the same loaded
// snapshot used for lowering. The observation does not include the generator
// or toolchain identity.
func ObserveRules(loaded workspace.Result, root string, ids []string) (WorkspaceObservation, error) {
	if strings.TrimSpace(root) == "" {
		return WorkspaceObservation{}, fmt.Errorf("input record needs the Workspace root the Load was made from")
	}
	if len(ids) == 0 {
		return WorkspaceObservation{}, fmt.Errorf("input record needs at least one lowered rule")
	}
	index, err := workspace.BuildSourceIndexFromLoad(root, loaded)
	if err != nil {
		return WorkspaceObservation{}, fmt.Errorf("index the generation's own Load: %w", err)
	}
	manifest := loaded.ManifestIdentity()
	observation := WorkspaceObservation{
		Workspace:       record.WorkspacePin{Path: manifest.Path, SHA256: manifest.SHA256},
		SourceRevision:  sourceindex.ModelRevision(index),
		SourceArtifacts: index.Artifacts,
		Rules:           make([]record.SourcePin, 0, len(ids)),
	}
	seen := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if _, repeated := seen[id]; repeated {
			return WorkspaceObservation{}, fmt.Errorf("input record contains duplicate rule %s", id)
		}
		seen[id] = struct{}{}
		pin, err := pinRule(loaded, index, id)
		if err != nil {
			return WorkspaceObservation{}, err
		}
		observation.Rules = append(observation.Rules, pin)
	}
	sort.Slice(observation.Rules, func(i, j int) bool {
		return observation.Rules[i].Subject.ID < observation.Rules[j].Subject.ID
	})
	return observation, nil
}

func pinRule(loaded workspace.Result, index sourceindex.Index, id string) (record.SourcePin, error) {
	subject := sourceindex.Subject{Kind: "semantic-validation", ID: id}
	// A decision table can name the rule too; only its definition is pinned.
	refs := slices.DeleteFunc(index.ReferencesFor(subject), func(ref sourceindex.Reference) bool {
		return ref.Role == sourceindex.RoleUsage
	})
	if len(refs) != 1 {
		return record.SourcePin{}, fmt.Errorf("input record needs exactly one Source definition for %s, found %d", id, len(refs))
	}
	ref := refs[0]
	if ref.Role != sourceindex.RoleDefinition {
		return record.SourcePin{}, fmt.Errorf("input record found a %s reference for %s, want a definition", ref.Role, id)
	}
	// Read only the artifact that declares the Rule, from the same Load. A
	// real Workspace manages files no domain loader parses (README next to a
	// database, for instance), and those are not what this record is about;
	// requiring every artifact to be parsed would refuse a Workspace for a
	// file the generation never read.
	artifact, err := workspace.ReadSourceFromLoad(loaded, ref.ArtifactPath)
	if err != nil {
		return record.SourcePin{}, fmt.Errorf("read the artifact of %s from the generation's Load: %w", id, err)
	}
	start, end := ref.Range.Start.Offset, ref.Range.End.Offset
	if start < 0 || end > len(artifact) || start >= end || string(artifact[start:end]) != id {
		return record.SourcePin{}, fmt.Errorf("indexed range of %s does not spell the rule ID in %s", id, ref.ArtifactPath)
	}
	return record.SourcePin{
		Subject:      record.SubjectPin{Kind: string(ref.Subject.Kind), ID: ref.Subject.ID},
		ArtifactPath: ref.ArtifactPath,
		Range: record.SourceRange{
			Start: record.SourcePosition{Offset: ref.Range.Start.Offset, Line: ref.Range.Start.Line, Column: ref.Range.Start.Column},
			End:   record.SourcePosition{Offset: ref.Range.End.Offset, Line: ref.Range.End.Line, Column: ref.Range.End.Column},
		},
		Role:   string(ref.Role),
		Digest: record.Fingerprint(artifact),
	}, nil
}
