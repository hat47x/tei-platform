package projectindex

import (
	"sort"

	"tei/internal/core"
)

// Trace is one feature's reading path through the projected feature map.
// It is built from the same Index the whole map uses; it is not a second
// computation and it does not add a dependency that the map did not observe.
type Trace struct {
	Feature      Feature     `json:"feature"`
	Path         []Feature   `json:"path"`
	Children     []Feature   `json:"children"`
	// Incoming contains only edges whose target is this feature (kind=feature).
	// It is not a reverse index of every subject owned by the feature.
	Incoming     []Reference `json:"incoming"`
	Outgoing     []Reference `json:"outgoing"`
	ReadingOrder int         `json:"readingOrder,omitempty"`
	InStartHere  bool        `json:"inStartHere"`
	Findings     []Finding   `json:"findings"`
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
