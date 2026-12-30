package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tei/internal/sourceedit"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// renameParams is the parameter of textDocument/rename.
type renameParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
	Position     lspPosition            `json:"position"`
	NewName      string                 `json:"newName"`
}

// prepareRenameParams is the parameter of textDocument/prepareRename.
type prepareRenameParams struct {
	TextDocument textDocumentIdentifier `json:"textDocument"`
	Position     lspPosition            `json:"position"`
}

// renamePlanResult is what this adapter answers a rename request with.
//
// It is NOT a WorkspaceEdit. The adapter is read-only: it computes the plan
// and hands it to the caller, and it never asks the editor to apply it. A
// WorkspaceEdit here would make the editor apply a rename without the review
// and acceptance the plan says it still needs.
//
// The shape follows the language-server protocol loosely enough for an editor
// to show it, but the field names are this adapter's own, because the protocol
// has no shape for "here is a plan that is not yet a change".
type renamePlanResult struct {
	// Subject is the identifier the plan is about.
	Subject sourceindex.Subject `json:"subject"`
	// From is the identifier as it is written now.
	From string `json:"from"`
	// Declared is the spelling the declaration uses. It can differ from the
	// qualified identity (`lineNumber` against `sales.order_line.line_number`).
	Declared string `json:"declared"`
	// To is the proposed new name.
	To string `json:"to"`
	// Occurrences are the places that would have to change.
	Occurrences []renameOccurrenceView `json:"occurrences"`
	// Uncovered are the places that name the identifier but that the Source
	// Index does not list. They are named so the person deciding the rename
	// can see that the occurrence set is not certain.
	Uncovered []renameOccurrenceView `json:"uncovered,omitempty"`
	// Complete is true when the plan covers every place the identifier is
	// written.
	Complete bool `json:"complete"`
	// Applicable is true when the plan may be written: it is complete and passed
	// the same verification the CLI runs before it writes (VerifyRename). An
	// editor writes nothing without it. A plan that is not applicable is still
	// answered, for reading.
	Applicable bool `json:"applicable"`
	// Refusal says why the plan is not applicable.
	Refusal string `json:"refusal,omitempty"`
	// Limits states what this answer does not establish.
	Limits []string `json:"authorityLimits"`
}

// renameOccurrenceView is one place, in the editor's terms.
type renameOccurrenceView struct {
	URI   string `json:"uri"`
	Range struct {
		Start lspPosition `json:"start"`
		End   lspPosition `json:"end"`
	} `json:"range"`
	Text string `json:"text"`
	Role string `json:"role"`
	// Replacement is what an editor writes over the range. It differs per place:
	// a usage keeps its qualifier.
	Replacement string `json:"replacement,omitempty"`
}

// prepareRenameResult answers textDocument/prepareRename.
//
// The protocol allows a Range, a Range with a placeholder, or null meaning
// "a rename is not valid here". This adapter answers with the Range of the
// identifier under the cursor and the text it holds, so an editor can show
// what would be renamed before the person types a new name.
func (s *server) prepareRename(params json.RawMessage) (any, error) {
	var p prepareRenameParams
	if err := json.Unmarshal(params, &p); err != nil {
		return nil, fmt.Errorf("prepareRename params are invalid: %w", err)
	}
	rel, ok := s.relativeURI(p.TextDocument.URI)
	if !ok {
		return nil, nil
	}
	index, artifact, err := s.loadIndexFor(rel)
	if err != nil || s.editorMatchesSaved() != nil || hasBOM(artifact) {
		return nil, nil
	}
	subject, ok := s.subjectAt(index, artifact, rel, p.Position)
	if !ok {
		return nil, nil
	}
	cursor, _ := s.byteOffsetAtPosition(artifact, p.Position.Line, p.Position.Character)
	for _, reference := range index.References {
		if reference.Subject != subject || reference.ArtifactPath != rel {
			continue
		}
		start, end := reference.Range.Start.Offset, reference.Range.End.Offset
		if start < 0 || end > len(artifact) || cursor < start || cursor >= end {
			continue
		}
		return map[string]any{
			// The range is encoded with the negotiated position encoding, from
			// the same bytes the identifier was read from: an editor applies F2
			// at this range, so a unit mismatch would rename the wrong span.
			"range":       s.rangeView(artifact, reference.Range),
			"placeholder": string(artifact[start:end]),
		}, nil
	}
	return nil, nil
}

// computeRenamePlan computes the rename plan one rename request names, with
// the bytes the plan was computed from.
//
// The bytes are part of the answer: the plan's offsets mean those bytes, and
// anything the offsets are projected onto (the editor's ranges) must be
// projected from the same bytes. One read, one meaning.
func (s *server) computeRenamePlan(params json.RawMessage) (sourceedit.RenamePlan, map[string][]byte, error) {
	var p renameParams
	if err := json.Unmarshal(params, &p); err != nil {
		return sourceedit.RenamePlan{}, nil, fmt.Errorf("rename params are invalid: %w", err)
	}
	rel, ok := s.relativeURI(p.TextDocument.URI)
	if !ok {
		return sourceedit.RenamePlan{}, nil, errNotAWorkspaceSource
	}
	index, artifact, err := s.loadIndexFor(rel)
	if err != nil {
		return sourceedit.RenamePlan{}, nil, errNotAWorkspaceSource
	}
	// The position and every range of the answer mean the saved bytes. In a
	// buffer that holds something else the same position is another identifier,
	// so nothing is planned until the two agree.
	if err := s.editorMatchesSaved(); err != nil {
		return sourceedit.RenamePlan{}, nil, err
	}
	if hasBOM(artifact) {
		return sourceedit.RenamePlan{}, nil, errBOM(rel)
	}
	subject, ok := s.subjectAt(index, artifact, rel, p.Position)
	if !ok {
		return sourceedit.RenamePlan{}, nil, errNotAWorkspaceSource
	}

	sources, err := s.sourceBytes(index)
	if err != nil {
		return sourceedit.RenamePlan{}, nil, errNotAWorkspaceSource
	}
	plan, err := sourceedit.PlanRename(sourceedit.RenamePlanInput{
		Sources: sources,
		Index:   index,
	}, subject, p.NewName)
	if err != nil {
		// The protocol says an invalid name is an error. A plan that cannot be
		// made is an error too, and the message says why.
		return sourceedit.RenamePlan{}, nil, err
	}
	for _, occurrence := range plan.Occurrences {
		if hasBOM(sources[occurrence.ArtifactPath]) {
			return sourceedit.RenamePlan{}, nil, errBOM(occurrence.ArtifactPath)
		}
	}
	return plan, sources, nil
}

// editorMatchesSaved refuses while an open document differs from its saved file.
// Every open document counts, not only the one renamed from: an unsaved usage in
// another file is a place the plan cannot know.
func (s *server) editorMatchesSaved() error {
	for uri, doc := range s.docs {
		rel, ok := s.relativeURI(uri)
		if !ok {
			continue
		}
		saved, err := workspace.ReadSource(s.workspace, rel, maxSourceReadBytes)
		if err != nil || editorText(saved) != editorText([]byte(doc.text)) {
			return fmt.Errorf("%s in the editor differs from the saved file; save it and rename again", rel)
		}
	}
	return nil
}

// editorText is content as an editor holds it: without a byte order mark and
// with one kind of line end. Neither moves a line or a column of what remains.
func editorText(content []byte) string {
	return strings.ReplaceAll(strings.TrimPrefix(string(content), "\xef\xbb\xbf"), "\r\n", "\n")
}

// hasBOM reports a leading UTF-8 byte order mark. Editors drop it from the
// buffer, so a column on the first line counts differently on the two sides.
func hasBOM(content []byte) bool { return bytes.HasPrefix(content, []byte("\xef\xbb\xbf")) }

func errBOM(rel string) error {
	return fmt.Errorf("%s starts with a byte order mark, so its editor positions are not certain; save it without one and rename again", rel)
}

// errNotAWorkspaceSource marks a rename request the adapter answers with null:
// the document is outside the Workspace, or nothing recognised sits there.
// rename() maps it to nil, the protocol's "no rename here".
var errNotAWorkspaceSource = fmt.Errorf("not a workspace source with a recognised subject")

// rename computes the rename plan for one identifier.
//
// It does not return a WorkspaceEdit and it does not apply anything. The
// answer is the plan, so a caller can show it and a person can decide. Whether
// it may be written is decided on a temporary copy, outside the Workspace.
func (s *server) rename(params json.RawMessage) (any, error) {
	plan, sources, err := s.computeRenamePlan(params)
	if err != nil {
		if err == errNotAWorkspaceSource {
			return nil, nil
		}
		return nil, err
	}

	result := renamePlanResult{
		Subject:  plan.Subject,
		From:     plan.From,
		Declared: plan.Declared,
		To:       plan.To,
		Complete: plan.Complete,
		Limits:   plan.AuthorityLimits,
	}
	if !plan.Complete {
		result.Refusal = "the plan is partial; read uncovered first"
	} else if _, err := sourceedit.VerifyRename(s.workspace, plan); err != nil {
		result.Refusal = err.Error()
	} else {
		result.Applicable = true
	}
	for _, occurrence := range plan.Occurrences {
		result.Occurrences = append(result.Occurrences, s.renameOccurrenceView(sources[occurrence.ArtifactPath], occurrence))
	}
	for _, occurrence := range plan.Uncovered {
		result.Uncovered = append(result.Uncovered, s.renameOccurrenceView(sources[occurrence.ArtifactPath], sourceedit.RenameOccurrence{
			ArtifactPath: occurrence.ArtifactPath,
			Start:        occurrence.Start,
			End:          occurrence.End,
			Text:         occurrence.Text,
		}))
	}
	return result, nil
}

// renameOccurrenceView projects one planned occurrence into the editor's terms.
//
// The bytes are the ones the plan was computed from, not a fresh read of the
// file: if the file changed between the two reads, the emitted range would
// point into different bytes than the plan's offsets mean, and an editor that
// applies the rename at that range would rewrite the wrong span (#3788 E2
// review). One read, one meaning.
func (s *server) renameOccurrenceView(content []byte, occurrence sourceedit.RenameOccurrence) renameOccurrenceView {
	view := renameOccurrenceView{
		URI:         s.artifactURI(occurrence.ArtifactPath),
		Text:        occurrence.Text,
		Role:        string(occurrence.Role),
		Replacement: occurrence.Replacement,
	}
	if content == nil {
		return view
	}
	if occurrence.Start < 0 || occurrence.End > len(content) || occurrence.End < occurrence.Start {
		return view
	}
	view.Range.Start = s.lspPositionAt(content, occurrence.Start)
	view.Range.End = s.lspPositionAt(content, occurrence.End)
	return view
}

// sourceBytes reads the bytes of every Source the index names.
//
// The plan compares the index against the bytes, so it needs both. A Source
// that cannot be read is an error: a plan built from an index without the
// bytes cannot say whether the two agree.
func (s *server) sourceBytes(index sourceindex.Index) (map[string][]byte, error) {
	sources := make(map[string][]byte, len(index.Artifacts))
	for _, artifact := range index.Artifacts {
		content, err := workspace.ReadSource(s.workspace, artifact.Path, maxSourceReadBytes)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", artifact.Path, err)
		}
		sources[artifact.Path] = content
	}
	return sources, nil
}

// renamePlanIsComplete is a small helper the tests use: it says whether a
// plan covers every place the identifier is written.
func renamePlanIsComplete(plan renamePlanResult) bool {
	return plan.Complete && len(plan.Uncovered) == 0
}

// renameDescription names the plan for a message or a log line.
func renameDescription(plan renamePlanResult) string {
	parts := []string{
		fmt.Sprintf("%s (%s) -> %s", plan.From, plan.Subject.Kind, plan.To),
		fmt.Sprintf("occurrences=%d", len(plan.Occurrences)),
	}
	if !renamePlanIsComplete(plan) {
		parts = append(parts, fmt.Sprintf("uncovered=%d", len(plan.Uncovered)))
	}
	return strings.Join(parts, " ")
}

// sortedOccurrencePaths lists the Sources a plan touches, in path order.
func sortedOccurrencePaths(occurrences []renameOccurrenceView) []string {
	seen := map[string]bool{}
	paths := make([]string, 0, len(occurrences))
	for _, occurrence := range occurrences {
		if seen[occurrence.URI] {
			continue
		}
		seen[occurrence.URI] = true
		paths = append(paths, occurrence.URI)
	}
	sort.Strings(paths)
	return paths
}
