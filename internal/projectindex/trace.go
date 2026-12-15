package projectindex

import (
	"sort"
	"strconv"

	"tei/internal/core"
	"tei/internal/sourceindex"
)

// Trace is one feature's reading path through the projected feature map.
// It is built from the same Index the whole map uses; it is not a second
// computation and it does not add a dependency that the map did not observe.
type Trace struct {
	Feature  Feature   `json:"feature"`
	Path     []Feature `json:"path"`
	Children []Feature `json:"children"`
	// Incoming contains only edges whose target is this feature (kind=feature).
	// It is not a reverse index of every subject owned by the feature.
	Incoming     []Reference `json:"incoming"`
	Outgoing     []Reference `json:"outgoing"`
	ReadingOrder int         `json:"readingOrder,omitempty"`
	InStartHere  bool        `json:"inStartHere"`
	Findings     []Finding   `json:"findings"`
	// Declares lists the semantic Subject IDs this feature's files declare in
	// the Source Index. It answers "what meaning would a change here touch".
	Declares []string `json:"declares"`
	// Readers lists the non-definition references to those subjects, including
	// readers in the same feature and in other features. It is the change-scope
	// projection of the Source Index, not a second dependency model.
	Readers []SubjectReader `json:"readers"`
}

// SubjectReader is one place that reads a Subject this feature declares.
type SubjectReader struct {
	Subject string `json:"subject"`
	// Feature is the unit that owns the reading file; empty means the file is
	// managed but no feature owns it.
	Feature      core.CanonicalID  `json:"feature,omitempty"`
	ArtifactPath string            `json:"artifactPath"`
	Role         string            `json:"role"`
	Range        sourceindex.Range `json:"range,omitempty"`
	HasRange     bool              `json:"hasRange,omitempty"`
}

// TraceFeature returns the reading path of one feature. Found is false when the
// feature is not in the map; the caller must not invent a unit for an unknown
// ID. The trace contains only the map's existing features and references.
func (idx Index) TraceFeature(id core.CanonicalID) (Trace, bool) {
	var feature Feature
	byID := map[core.CanonicalID]Feature{}
	for _, candidate := range idx.Features {
		byID[candidate.ID] = candidate
	}
	feature, found := byID[id]
	if !found {
		return Trace{}, false
	}

	out := Trace{
		Feature:  feature,
		Path:     []Feature{},
		Children: []Feature{},
		Incoming: []Reference{},
		Outgoing: []Reference{},
		Findings: []Finding{},
		Declares: []string{},
		Readers:  []SubjectReader{},
	}

	// The path is root -> parents -> feature. A declared parent can point to a
	// unit in another directory; the path says so rather than making the
	// directory layout the hierarchy.
	current := feature
	seen := map[core.CanonicalID]bool{current.ID: true}
	out.Path = append(out.Path, current)
	for current.Parent != nil {
		parent, ok := byID[*current.Parent]
		if !ok || seen[parent.ID] {
			break
		}
		seen[parent.ID] = true
		out.Path = append([]Feature{parent}, out.Path...)
		current = parent
	}

	for _, candidate := range idx.Features {
		if candidate.Parent != nil && *candidate.Parent == id {
			out.Children = append(out.Children, candidate)
		}
	}
	sort.Slice(out.Children, func(i, j int) bool { return out.Children[i].ID < out.Children[j].ID })

	for _, reference := range idx.References {
		if reference.From == id {
			out.Outgoing = append(out.Outgoing, reference)
		}
		if reference.Kind == "feature" && reference.To == string(id) {
			out.Incoming = append(out.Incoming, reference)
		}
	}
	sort.Slice(out.Outgoing, func(i, j int) bool {
		if out.Outgoing[i].Kind != out.Outgoing[j].Kind {
			return out.Outgoing[i].Kind < out.Outgoing[j].Kind
		}
		return out.Outgoing[i].To < out.Outgoing[j].To
	})
	sort.Slice(out.Incoming, func(i, j int) bool {
		if out.Incoming[i].From != out.Incoming[j].From {
			return out.Incoming[i].From < out.Incoming[j].From
		}
		return out.Incoming[i].To < out.Incoming[j].To
	})

	for i, step := range idx.StartHere {
		if step.ID == id {
			out.InStartHere = true
			out.ReadingOrder = i + 1
			break
		}
	}

	// Keep path-local findings and all index errors. A duplicate ID may
	// have its finding on the rejected index, outside the projected path.
	// An error elsewhere is not a finding about the selected feature.
	pathFiles := map[string]bool{}
	for _, step := range out.Path {
		pathFiles[step.File] = true
	}
	for _, finding := range idx.Findings {
		if pathFiles[finding.Path] || finding.Severity == SeverityError {
			out.Findings = append(out.Findings, finding)
		}
	}
	return out, true
}

// TraceFeatureWithSources adds the change scope of the feature's declared
// Subjects from the Source Index of the same Load. The plain TraceFeature
// remains available for a caller that has only the map; this method does not
// rebuild the map and does not infer a reference the Source Index did not see.
func (idx Index) TraceFeatureWithSources(id core.CanonicalID, sources sourceindex.Index) (Trace, bool) {
	trace, found := idx.TraceFeature(id)
	if !found {
		return Trace{}, false
	}

	owner := map[string]core.CanonicalID{}
	for _, feature := range idx.Features {
		for _, file := range feature.Files {
			owner[file] = feature.ID
		}
	}
	declared := map[sourceindex.Subject]bool{}
	for _, reference := range sources.References {
		if reference.Role != sourceindex.RoleDefinition {
			continue
		}
		if owner[reference.ArtifactPath] == id {
			declared[reference.Subject] = true
		}
	}
	seen := map[string]bool{}
	for subject := range declared {
		trace.Declares = append(trace.Declares, subject.ID)
	}
	sort.Strings(trace.Declares)
	for _, reference := range sources.References {
		if !declared[reference.Subject] || reference.Role == sourceindex.RoleDefinition {
			continue
		}
		key := reference.Subject.Kind + "\x00" + reference.Subject.ID + "\x00" + reference.ArtifactPath +
			"\x00" + string(reference.Role) + "\x00" + rangeKey(reference.Range)
		if seen[key] {
			continue
		}
		seen[key] = true
		trace.Readers = append(trace.Readers, SubjectReader{
			Subject:      reference.Subject.ID,
			Feature:      owner[reference.ArtifactPath],
			ArtifactPath: reference.ArtifactPath,
			Role:         string(reference.Role),
			Range:        reference.Range,
			HasRange:     reference.Range.Start.Offset != 0 || reference.Range.Start.Line != 0,
		})
	}
	sort.Slice(trace.Readers, func(i, j int) bool {
		if trace.Readers[i].Subject != trace.Readers[j].Subject {
			return trace.Readers[i].Subject < trace.Readers[j].Subject
		}
		if trace.Readers[i].Feature != trace.Readers[j].Feature {
			return trace.Readers[i].Feature < trace.Readers[j].Feature
		}
		if trace.Readers[i].ArtifactPath != trace.Readers[j].ArtifactPath {
			return trace.Readers[i].ArtifactPath < trace.Readers[j].ArtifactPath
		}
		return trace.Readers[i].Range.Start.Offset < trace.Readers[j].Range.Start.Offset
	})
	return trace, true
}

func rangeKey(r sourceindex.Range) string {
	return strconv.Itoa(r.Start.Offset) + ":" + strconv.Itoa(r.End.Offset)
}
