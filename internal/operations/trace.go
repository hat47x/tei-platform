package operations

import (
	"fmt"
	"strings"

	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// SubjectSources is a transport-neutral, read-only source trace. It makes no
// claim that the subject is unique or exists in the canonical World.
type SubjectSources struct {
	Subject    sourceindex.Subject     `json:"subject"`
	Artifacts  []sourceindex.Artifact  `json:"artifacts"`
	References []sourceindex.Reference `json:"references"`
}

// TraceSubjectSources obtains source references from one Workspace load and
// one Source Index projection. It does not infer a Canonical Subject from paths.
func TraceSubjectSources(root string, subject sourceindex.Subject) (SubjectSources, error) {
	if err := validateTraceSubject(subject); err != nil {
		return SubjectSources{}, err
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return SubjectSources{}, err
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return SubjectSources{}, err
	}
	return traceSubjectSourcesFromLoad(loaded, idx, subject)
}

// InspectSubjectSourcesFromLoad resolves the canonical subject before
// projecting its read-only navigation sites from the same Load and index.
// A usage alone never proves the attribute exists.
func InspectSubjectSourcesFromLoad(loaded workspace.Result, idx sourceindex.Index, subject sourceindex.Subject) (SubjectSources, error) {
	if _, err := inspectCanonical(loaded.World, subject); err != nil {
		return SubjectSources{}, err
	}
	return traceSubjectSourcesFromLoad(loaded, idx, subject)
}

func traceSubjectSourcesFromLoad(loaded workspace.Result, idx sourceindex.Index, subject sourceindex.Subject) (SubjectSources, error) {
	uses := loaded.MarkdownRuleSubjectUsages(subject)
	// A decision table names its operator, the decisions it waits for, and the
	// rules that derive its inputs in a Markdown comment. Those tokens are
	// navigation sites too, and they are kept out of the recorded index for the
	// same reason as rule operands: a plan must not claim it can rewrite them.
	// Merge them at the consumer so "where is this used" sees the table.
	uses = append(uses, loaded.DecisionSubjectUsages(subject)...)
	// Normalize only these navigation references. The recorded index and
	// the coverage used by edit plans must not acquire Markdown edits.
	local := sourceindex.Index{References: append(uses, idx.ReferencesFor(subject)...)}
	local.Normalize()
	local.Artifacts = idx.Artifacts
	// Bind the ranges and artifact fingerprints to the same Load even if
	// no Markdown usage exists: an added or removed rule is also a revision
	// change. A later edit can move a token without changing its meaning.
	// Validate requests a file again for each reference. Keep one copy
	// per referenced file for this call only, not one per rule or a copy
	// of every managed asset.
	referenced := make(map[string][]byte)
	for _, ref := range local.References {
		referenced[ref.ArtifactPath] = nil
	}
	seen := make(map[string]bool, len(idx.Artifacts))
	if err := local.Validate(func(path string) ([]byte, error) {
		if data := referenced[path]; data != nil {
			return data, nil
		}
		seen[path] = true
		data, err := workspace.ReadSourceFromLoad(loaded, path)
		if _, keep := referenced[path]; keep {
			referenced[path] = data
		}
		return data, err
	}); err != nil {
		return SubjectSources{}, &InspectionError{Code: InspectionStaleSnapshot, Message: err.Error()}
	}
	for _, file := range loaded.ManagedFiles {
		if !seen[file.Path] {
			return SubjectSources{}, &InspectionError{Code: InspectionStaleSnapshot, Message: fmt.Sprintf("source %q is absent from the index", file.Path)}
		}
	}
	if len(uses) == 0 {
		return TraceSubjectSourcesFromIndex(idx, subject)
	}
	return TraceSubjectSourcesFromIndex(local, subject)
}

// TraceSubjectSourcesFromIndex filters only the recorded index. Navigation
// sites that require language-specific Load anchors are not stored there.
func TraceSubjectSourcesFromIndex(idx sourceindex.Index, subject sourceindex.Subject) (SubjectSources, error) {
	if err := validateTraceSubject(subject); err != nil {
		return SubjectSources{}, err
	}
	refs := idx.ReferencesFor(subject)
	paths := make(map[string]bool, len(refs))
	for _, ref := range refs {
		paths[ref.ArtifactPath] = true
	}
	artifacts := make([]sourceindex.Artifact, 0, len(paths))
	for _, artifact := range idx.Artifacts {
		if paths[artifact.Path] {
			artifacts = append(artifacts, artifact)
		}
	}
	return SubjectSources{Subject: subject, Artifacts: artifacts, References: refs}, nil
}

func validateTraceSubject(subject sourceindex.Subject) error {
	if strings.TrimSpace(subject.Kind) == "" || strings.TrimSpace(subject.ID) == "" {
		return fmt.Errorf("subject kind and id are required")
	}
	return nil
}
