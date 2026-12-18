package projectindex

import (
	"sort"

	"tei/internal/core"
	"tei/internal/sourceindex"
)

// Trace is one feature's reading path through the projected feature map.
// It is built from the same Index the whole map uses; it is not a second
// computation and it does not add a dependency that the map did not observe.
// Legacy Declares IDs and DeclaredSubjects are sorted independently; duplicate
// bare IDs can occur, so callers must not join the slices by position.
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
	// Declares lists semantic Subject IDs for compatibility. IDs alone do not
	// distinguish subject kinds; use DeclaredSubjects for joins.
	Declares []string `json:"declares"`
	// DeclaredSubjects keeps typed identities to avoid cross-kind collisions.
	// `declares` remains for clients that only need IDs.
	DeclaredSubjects []sourceindex.Subject `json:"declaredSubjects,omitempty"`
	// Readers lists observed non-definition references. It is a projection of
	// this Source Index, not a second dependency model; empty means unobserved,
	// not unused. SubjectKind supports typed joins; Subject remains for clients
	// of the original trace response.
	Readers []SubjectReader `json:"readers"`

	// SubtreeDeclares counts the subjects the units below this one declare. A
	// parent's own files declare little, so its Readers alone read as "nothing
	// changes here" although the rules and data live in its children.
	SubtreeDeclares int `json:"subtreeDeclares,omitempty"`
	// SubtreeReaders lists the places that read those descendants' subjects
	// from outside the subtree. This filters observed reading locations, not
	// the downstream effects of changing a declaration.
	SubtreeReaders []SubjectReader `json:"subtreeReaders,omitempty"`
}

// SubjectReader is one observed place that reads a declared Subject.
type SubjectReader struct {
	SubjectKind string `json:"subjectKind,omitempty"`
	Subject     string `json:"subject"`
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
		Feature:          feature,
		Path:             []Feature{},
		Children:         []Feature{},
		Incoming:         []Reference{},
		Outgoing:         []Reference{},
		Findings:         []Finding{},
		Declares:         []string{},
		DeclaredSubjects: []sourceindex.Subject{},
		Readers:          []SubjectReader{},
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
	seen := map[subjectReaderIdentity]bool{}
	for subject := range declared {
		trace.Declares = append(trace.Declares, subject.ID)
		trace.DeclaredSubjects = append(trace.DeclaredSubjects, subject)
	}
	sort.Strings(trace.Declares)
	sort.Slice(trace.DeclaredSubjects, func(i, j int) bool {
		if trace.DeclaredSubjects[i].Kind != trace.DeclaredSubjects[j].Kind {
			return trace.DeclaredSubjects[i].Kind < trace.DeclaredSubjects[j].Kind
		}
		return trace.DeclaredSubjects[i].ID < trace.DeclaredSubjects[j].ID
	})
	for _, reference := range sources.References {
		if !declared[reference.Subject] || reference.Role == sourceindex.RoleDefinition {
			continue
		}
		key := readerKey(reference.Subject.Kind, reference.Subject.ID, owner[reference.ArtifactPath], reference.ArtifactPath, string(reference.Role), reference.Range)
		if seen[key] {
			continue
		}
		seen[key] = true
		trace.Readers = append(trace.Readers, SubjectReader{
			SubjectKind:  reference.Subject.Kind,
			Subject:      reference.Subject.ID,
			Feature:      owner[reference.ArtifactPath],
			ArtifactPath: reference.ArtifactPath,
			Role:         string(reference.Role),
			Range:        reference.Range,
			HasRange:     reference.Range.Start.Offset != 0 || reference.Range.Start.Line != 0,
		})
	}
	sort.Slice(trace.Readers, func(i, j int) bool {
		return subjectReaderLess(trace.Readers[i], trace.Readers[j])
	})
	// A unit with descendants owns meaning its own files do not declare: the
	// rules and data live in the children. Tracing the parent used to answer
	// "change scope: none", which reads as "changing this subtree affects
	// nothing", while readers of the children's meaning were never shown.
	// The subtree scope lists observed readers outside the descendant set.
	// A reader's location does not bound the effects of changing a declaration.
	below := map[core.CanonicalID]bool{}
	for _, feature := range idx.Features {
		if feature.ID == id {
			continue
		}
		if idx.descendsFrom(feature.ID, id) {
			below[feature.ID] = true
		}
	}
	declaredBelow := map[sourceindex.Subject]bool{}
	for _, reference := range sources.References {
		if reference.Role != sourceindex.RoleDefinition {
			continue
		}
		if below[owner[reference.ArtifactPath]] {
			declaredBelow[reference.Subject] = true
		}
	}
	trace.SubtreeDeclares = len(declaredBelow)
	seenBelow := map[subjectReaderIdentity]bool{}
	for _, reference := range sources.References {
		if !declaredBelow[reference.Subject] || reference.Role == sourceindex.RoleDefinition {
			continue
		}
		if below[owner[reference.ArtifactPath]] {
			continue
		}
		key := readerKey(reference.Subject.Kind, reference.Subject.ID, owner[reference.ArtifactPath], reference.ArtifactPath, string(reference.Role), reference.Range)
		if seenBelow[key] {
			continue
		}
		seenBelow[key] = true
		trace.SubtreeReaders = append(trace.SubtreeReaders, SubjectReader{
			SubjectKind:  reference.Subject.Kind,
			Subject:      reference.Subject.ID,
			Feature:      owner[reference.ArtifactPath],
			ArtifactPath: reference.ArtifactPath,
			Role:         string(reference.Role),
			Range:        reference.Range,
			HasRange:     reference.Range.Start.Offset != 0 || reference.Range.Start.Line != 0,
		})
	}
	sort.Slice(trace.SubtreeReaders, func(i, j int) bool {
		return subjectReaderLess(trace.SubtreeReaders[i], trace.SubtreeReaders[j])
	})
	return trace, true
}

// descendsFrom reports whether the unit is below the named ancestor in the
// projected tree. It follows the declared or directory parent the map already
// decided, so the answer is the same tree the reading order uses.
func (idx Index) descendsFrom(id, ancestor core.CanonicalID) bool {
	seen := map[core.CanonicalID]bool{}
	for current := id; ; {
		if seen[current] {
			return false
		}
		seen[current] = true
		at, ok := idx.byID(current)
		if !ok || at.Parent == nil {
			return false
		}
		if *at.Parent == ancestor {
			return true
		}
		current = *at.Parent
	}
}

func (idx Index) byID(id core.CanonicalID) (Feature, bool) {
	for _, feature := range idx.Features {
		if feature.ID == id {
			return feature, true
		}
	}
	return Feature{}, false
}

type subjectReaderIdentity struct {
	kind, subject, feature, path, role string
	start, end                         sourceindex.Position
}

func readerKey(kind, subject string, feature core.CanonicalID, path, role string, r sourceindex.Range) subjectReaderIdentity {
	return subjectReaderIdentity{
		kind: kind, subject: subject, feature: string(feature), path: path, role: role,
		start: r.Start, end: r.End,
	}
}

func subjectReaderLess(a, b SubjectReader) bool {
	if a.Subject != b.Subject {
		return a.Subject < b.Subject
	}
	if a.SubjectKind != b.SubjectKind {
		return a.SubjectKind < b.SubjectKind
	}
	if a.Feature != b.Feature {
		return a.Feature < b.Feature
	}
	if a.ArtifactPath != b.ArtifactPath {
		return a.ArtifactPath < b.ArtifactPath
	}
	if a.Role != b.Role {
		return a.Role < b.Role
	}
	if a.Range.Start.Offset != b.Range.Start.Offset {
		return a.Range.Start.Offset < b.Range.Start.Offset
	}
	if a.Range.End.Offset != b.Range.End.Offset {
		return a.Range.End.Offset < b.Range.End.Offset
	}
	if a.Range.Start.Line != b.Range.Start.Line {
		return a.Range.Start.Line < b.Range.Start.Line
	}
	if a.Range.Start.Column != b.Range.Start.Column {
		return a.Range.Start.Column < b.Range.Start.Column
	}
	if a.Range.End.Line != b.Range.End.Line {
		return a.Range.End.Line < b.Range.End.Line
	}
	return a.Range.End.Column < b.Range.End.Column
}
