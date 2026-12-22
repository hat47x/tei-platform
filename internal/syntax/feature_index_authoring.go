package syntax

import (
	"fmt"
	"strings"

	"tei/internal/core"
)

// This file reads the feature index written as a marked Markdown table:
//
//	<!-- tei: feature sales -->
//	| item | value |
//	| --- | --- |
//	| title | 販売 |
//	| summary | 受注と出荷の意味、およびその検証規則をまとめる。 |
//	| parent | commerce |
//	| entry | order.tei.md |
//	| requires | customer.customer |
//
// A feature index names one feature unit of a Workspace, the human title and
// summary a first-time reader starts from, the unit it belongs under, the
// documents to read first, and the subjects or units it reads from elsewhere.
// It is an index of design assets, not a definition of meaning: the table adds
// no Data, Rule, or Operator. A file that carries it must be named
// index.tei.md; the Workspace loader checks that, because an index in an
// arbitrary document would make "where does this feature start" depend on
// searching the corpus.
//
// The table has exactly two columns, `item` and `value`, so that a row can be
// added without growing a wide table and a missing value is visible as an empty
// cell. `title` and `summary` are written once; `entry` and `requires` repeat.
// An unknown item is an error rather than an ignored row: a misspelled
// `requires` would otherwise read as no dependency at all.
//
// What this file does not do:
//   - It does not decide the tree. The parent a mark omits is the nearest
//     enclosing directory's feature, and a declared parent is a semantic
//     override. Both are resolved against the other indexes of the Workspace,
//     after every source is read.
//   - It does not resolve a path or a reference. `entry` is relative to the
//     index file's directory, and `requires` is a feature id or a semantic
//     subject id; whether they exist is a property of the Workspace, not of
//     the table.
//   - It does not accept the index as meaning. The result is an authoring
//     candidate that carries no authority.

// FeatureIndexItem is one accepted item name of a feature index table.
type FeatureIndexItem string

const (
	FeatureIndexItemTitle    FeatureIndexItem = "title"
	FeatureIndexItemSummary  FeatureIndexItem = "summary"
	FeatureIndexItemParent   FeatureIndexItem = "parent"
	FeatureIndexItemEntry    FeatureIndexItem = "entry"
	FeatureIndexItemRequires FeatureIndexItem = "requires"
)

// FeatureIndexItems lists every accepted item in the order a diagnostic names
// them. The set this parser accepts and the set the message names cannot drift.
var FeatureIndexItems = []FeatureIndexItem{
	FeatureIndexItemTitle, FeatureIndexItemSummary, FeatureIndexItemParent,
	FeatureIndexItemEntry, FeatureIndexItemRequires,
}

func featureIndexItemsText() string {
	parts := make([]string, 0, len(FeatureIndexItems))
	for _, item := range FeatureIndexItems {
		parts = append(parts, string(item))
	}
	return strings.Join(parts, ", ")
}

// FeatureIndexEntry is one `entry` row: a document a first-time reader should
// open from this feature, as the row wrote it.
//
// Path is kept exactly as written (trimmed by the Markdown cell reader) so a
// diagnostic can quote the author's text. Resolving it against the feature
// directory belongs to the Workspace reader, which knows the directory.
type FeatureIndexEntry struct {
	Path string
	Span Anchor
}

// FeatureIndexRequire is one `requires` row: a feature id or a semantic
// subject id the feature reads from elsewhere.
type FeatureIndexRequire struct {
	ID   core.CanonicalID
	Text string
	Span Anchor
}

// FeatureIndexAuthoring is one parsed feature index table. Spans are byte
// ranges of the entire document.
type FeatureIndexAuthoring struct {
	ID    core.CanonicalID
	Title string
	// Summary is the prose a first-time reader uses to decide whether this
	// feature is the one they need. It is required: an index with no stated
	// purpose sends the reader back to the file names.
	Summary string
	// Parent is a semantic parent of another feature. HasParent separates
	// "no parent was written" from "the parent cell was empty"; the latter is
	// an error and never becomes an implicit directory parent.
	Parent    core.CanonicalID
	HasParent bool
	Entries   []FeatureIndexEntry
	Requires  []FeatureIndexRequire

	IDSpan      Anchor
	TitleSpan   Anchor
	SummarySpan Anchor
	ParentSpan  Anchor
}

// ParseFeatureIndexTable reads a marked table as a feature index. The result is
// a candidate: it is not accepted meaning and carries no authority.
func ParseFeatureIndexTable(table MarkdownTable) (FeatureIndexAuthoring, error) {
	var out FeatureIndexAuthoring
	markError := func(message string) error {
		return &ParseError{Pos: table.Mark.Start, End: table.Mark.End, Msg: message}
	}
	words := table.Words
	if len(words) == 0 || words[0].Text != "feature" {
		return out, markError("unknown tei mark; a feature index is marked <!-- tei: feature <feature-id> -->")
	}
	if len(words) != 2 {
		return out, markError(fmt.Sprintf(
			"a feature mark takes exactly a feature id; write <!-- tei: feature sales -->, not %d words after tei:", len(words)))
	}
	idWord := words[1]
	id, err := core.ParseCanonicalID(idWord.Text)
	if err != nil {
		return out, cellError(idWord, fmt.Sprintf(
			"feature id %q is not a canonical id: %v", idWord.Text, err))
	}
	out.ID, out.IDSpan = id, idWord.Anchor

	// The header is fixed. A three-column table might read naturally, but a
	// reader would then need a rule for which column wins; two columns keep
	// one row = one statement.
	if len(table.Header) != 2 || table.Header[0].Text != "item" || table.Header[1].Text != "value" {
		return out, markError(`a feature index table has exactly the columns "item" and "value"`)
	}

	seen := map[FeatureIndexItem]Anchor{}
	for _, row := range table.Rows {
		itemCell, valueCell := row[0], row[1]
		item := FeatureIndexItem(itemCell.Text)
		switch item {
		case FeatureIndexItemTitle, FeatureIndexItemSummary, FeatureIndexItemParent,
			FeatureIndexItemEntry, FeatureIndexItemRequires:
		default:
			return out, cellError(itemCell, fmt.Sprintf(
				"unknown feature index item %q; write one of %s", itemCell.Text, featureIndexItemsText()))
		}
		if valueCell.Text == "" {
			return out, cellError(valueCell, fmt.Sprintf(
				"feature index item %q has an empty value; an empty cell means the row was not written, so remove it or state the value", item))
		}
		if item != FeatureIndexItemEntry && item != FeatureIndexItemRequires {
			if prior, duplicate := seen[item]; duplicate {
				return out, cellError(itemCell, fmt.Sprintf(
					"feature index item %q is written more than once; the first is at %d:%d", item, prior.Start.Line, prior.Start.Column))
			}
			seen[item] = itemCell.Anchor
		}
		switch item {
		case FeatureIndexItemTitle:
			out.Title, out.TitleSpan = valueCell.Text, valueCell.Anchor
		case FeatureIndexItemSummary:
			out.Summary, out.SummarySpan = valueCell.Text, valueCell.Anchor
		case FeatureIndexItemParent:
			parent, err := core.ParseCanonicalID(valueCell.Text)
			if err != nil {
				return out, cellError(valueCell, fmt.Sprintf(
					"feature parent %q is not a canonical id: %v", valueCell.Text, err))
			}
			out.Parent, out.ParentSpan, out.HasParent = parent, valueCell.Anchor, true
		case FeatureIndexItemEntry:
			if err := validateFeatureEntryPath(valueCell); err != nil {
				return out, err
			}
			out.Entries = append(out.Entries, FeatureIndexEntry{Path: valueCell.Text, Span: valueCell.Anchor})
		case FeatureIndexItemRequires:
			requireID, err := core.ParseCanonicalID(valueCell.Text)
			if err != nil {
				return out, cellError(valueCell, fmt.Sprintf(
					"feature requirement %q is not a canonical id: %v", valueCell.Text, err))
			}
			out.Requires = append(out.Requires, FeatureIndexRequire{ID: requireID, Text: valueCell.Text, Span: valueCell.Anchor})
		}
	}
	if out.Title == "" {
		return out, markError(`a feature index needs one "title" row; a first-time reader needs the feature's name`)
	}
	if out.Summary == "" {
		return out, markError(`a feature index needs one "summary" row; a first-time reader needs to know what this feature is for`)
	}
	return out, nil
}

// validateFeatureEntryPath accepts a feature-relative document path. The path
// stays inside the feature's directory: a `..` segment could name another
// feature's document while the index still reads as its own, and an absolute
// path would name a file outside the Workspace.
func validateFeatureEntryPath(cell MarkdownCell) error {
	p := cell.Text
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, `\`) {
		return cellError(cell, fmt.Sprintf(
			"feature entry %q is absolute; write it relative to the index file's directory, for example order.tei.md", p))
	}
	if strings.Contains(p, `\`) {
		return cellError(cell, fmt.Sprintf(
			"feature entry %q uses a backslash; write a workspace path with slashes, for example rules/order.tei.md", p))
	}
	for _, segment := range strings.Split(p, "/") {
		switch segment {
		case "":
			return cellError(cell, fmt.Sprintf(
				"feature entry %q has an empty path segment; write one slash between segments", p))
		case "..":
			return cellError(cell, fmt.Sprintf(
				"feature entry %q leaves the feature's directory with \"..\"; an index names the documents it owns, and a parent or child feature is reached through the feature tree", p))
		}
	}
	return nil
}
