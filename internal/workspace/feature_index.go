package workspace

import (
	"path"

	"tei/internal/core"
	"tei/internal/sourceindex"
	"tei/internal/syntax"
)

// featureIndexFileName is the one file name that may carry a feature index.
// The name is part of the contract: a reader that finds it knows the file is
// the unit's entry index, and a feature mark in any other document is refused
// rather than silently treated as an index.
const featureIndexFileName = "index.tei.md"

// FeatureIndexEntry is one `entry` row of a feature index: a document a
// first-time reader should open from this feature, relative to the index
// file's directory, exactly as the row wrote it.
type FeatureIndexEntry struct {
	Path  string
	Range sourceindex.Range
}

// FeatureIndexReference is one `requires` row: a feature id or a semantic
// subject id the feature reads from elsewhere, exactly as the row wrote it.
// Which of the two it is resolved to depends on the other indexes of the
// Workspace, so the distinction is not decided here.
type FeatureIndexReference struct {
	ID    core.CanonicalID
	Range sourceindex.Range
}

// FeatureIndex is one feature unit as its index.tei.md declared it. It is an
// index of the design assets, not a definition of meaning: it adds no World
// element and carries no acceptance.
//
// File and Dir are Workspace-relative paths with slashes. Dir is the directory
// the entries are relative to and the directory whose files the feature owns.
type FeatureIndex struct {
	File string
	Dir  string

	ID      core.CanonicalID
	Title   string
	Summary string

	Parent    core.CanonicalID
	HasParent bool

	Entries  []FeatureIndexEntry
	Requires []FeatureIndexReference

	IDRange      sourceindex.Range
	TitleRange   sourceindex.Range
	SummaryRange sourceindex.Range
	ParentRange  sourceindex.Range
}

// featureIndexOf converts one parsed table into the Load-level declaration. It
// performs no cross-file resolution: parent, entries, and requirements name
// things other sources may declare.
func featureIndexOf(relative string, authoring syntax.FeatureIndexAuthoring) FeatureIndex {
	index := FeatureIndex{
		File:         relative,
		Dir:          path.Dir(relative),
		ID:           authoring.ID,
		Title:        authoring.Title,
		Summary:      authoring.Summary,
		Parent:       authoring.Parent,
		HasParent:    authoring.HasParent,
		IDRange:      sourceRange(authoring.IDSpan),
		TitleRange:   sourceRange(authoring.TitleSpan),
		SummaryRange: sourceRange(authoring.SummarySpan),
	}
	if authoring.HasParent {
		index.ParentRange = sourceRange(authoring.ParentSpan)
	}
	for _, entry := range authoring.Entries {
		index.Entries = append(index.Entries, FeatureIndexEntry{
			Path:  entry.Path,
			Range: sourceRange(entry.Span),
		})
	}
	for _, require := range authoring.Requires {
		index.Requires = append(index.Requires, FeatureIndexReference{
			ID:    require.ID,
			Range: sourceRange(require.Span),
		})
	}
	return index
}
