package diagrambridge

import (
	"encoding/json"
	"fmt"

	"tei/internal/documentdraft"
)

// diagramOccurrence is one occurrence of a document draft, decoded only as far
// as the diagram read needs.
type diagramOccurrence struct {
	Content struct {
		Diagram *documentdraft.DiagramContent `json:"diagram"`
	} `json:"content"`
}

// diagramDraft is the bare draft shape this package reads.
type diagramDraft struct {
	Occurrences []diagramOccurrence `json:"occurrences"`
}

// DiagramDraftEnvelope is the CLI answer shape whose result slot holds a
// draft. It mirrors the draft's own fields so the envelope decodes without
// recursing into itself.
type DiagramDraftEnvelope struct {
	Ok          *bool               `json:"ok,omitempty"`
	Occurrences []diagramOccurrence `json:"occurrences"`
}

// diagramEnvelopeRoot decodes the top-level {ok, result} shape whose result
// slot holds the draft fields.
type diagramEnvelopeRoot struct {
	Ok     *bool                 `json:"ok"`
	Result *DiagramDraftEnvelope `json:"result"`
}

// ParseDiagramDraft takes the bytes of a document draft — either the bare
// draft or the CLI envelope `model document-draft` writes — and returns the
// first diagram occurrence it carries. An envelope that reports ok=false is
// refused rather than mined for a diagram, and a draft without a diagram
// occurrence is an error, not an empty content: "no diagram" and "a diagram
// with no nodes" are different answers.
//
// This is the shared front of the bridge: the CLI reads a file with it, and a
// Studio host that receives the draft as a string (the path-free option
// recorded in the design doc) reads the same bytes with it, so the two
// entrances cannot disagree about what a draft is.
func ParseDiagramDraft(raw []byte) (documentdraft.DiagramContent, error) {
	// Try the envelope shape first: it has ok and result at the top level.
	var envelope diagramEnvelopeRoot
	if err := json.Unmarshal(raw, &envelope); err == nil && envelope.Result != nil {
		if envelope.Ok != nil && !*envelope.Ok {
			return documentdraft.DiagramContent{}, fmt.Errorf("the draft document reports ok=false")
		}
		content, err := firstDiagram(envelope.Result.Occurrences)
		if err != nil {
			return documentdraft.DiagramContent{}, err
		}
		return content, nil
	}
	// The bare draft shape.
	var draft diagramDraft
	if err := json.Unmarshal(raw, &draft); err != nil {
		return documentdraft.DiagramContent{}, fmt.Errorf("the draft is not a document draft JSON: %w", err)
	}
	return firstDiagram(draft.Occurrences)
}

// firstDiagram returns the content of the first occurrence that carries a
// diagram.
func firstDiagram(occurrences []diagramOccurrence) (documentdraft.DiagramContent, error) {
	for _, occurrence := range occurrences {
		if occurrence.Content.Diagram != nil {
			return *occurrence.Content.Diagram, nil
		}
	}
	return documentdraft.DiagramContent{}, fmt.Errorf("the draft carries no diagram occurrence")
}
