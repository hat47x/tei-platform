package diagrambridge_test

import (
	"encoding/json"
	"testing"

	"tei/internal/modelref/diagrambridge"
)

// ParseDiagramDraft is the shared front of the bridge: the CLI reads a file
// with it, and a Studio host that receives the draft as a string reads the
// same bytes with it. Both the bare draft and the CLI envelope are accepted,
// and the two entrances cannot disagree about what a draft is.
func TestParseDiagramDraftAcceptsBothShapes(t *testing.T) {
	occurrences := []map[string]any{
		{
			"occurrenceId": "occ-diagram-1",
			"kind":         "diagram",
			"content": map[string]any{
				"diagram": map[string]any{
					"modelId": "m1",
					"nodes": []map[string]any{
						{"id": "d1", "layer": "data", "name": "受注"},
					},
					"edges": []map[string]any{},
				},
			},
		},
	}
	t.Run("bare draft", func(t *testing.T) {
		raw, err := json.Marshal(map[string]any{"occurrences": occurrences})
		if err != nil {
			t.Fatal(err)
		}
		content, err := diagrambridge.ParseDiagramDraft(raw)
		if err != nil {
			t.Fatal(err)
		}
		if content.ModelID != "m1" || len(content.Nodes) != 1 {
			t.Fatalf("content = %+v", content)
		}
	})
	t.Run("cli envelope", func(t *testing.T) {
		raw, err := json.Marshal(map[string]any{
			"schemaVersion": "tei.cli.model-document-draft/v0",
			"ok":            true,
			"result":        map[string]any{"occurrences": occurrences},
		})
		if err != nil {
			t.Fatal(err)
		}
		content, err := diagrambridge.ParseDiagramDraft(raw)
		if err != nil {
			t.Fatal(err)
		}
		if content.ModelID != "m1" {
			t.Fatalf("content = %+v", content)
		}
	})
	t.Run("envelope reporting ok=false is refused", func(t *testing.T) {
		raw, err := json.Marshal(map[string]any{
			"ok":     false,
			"result": map[string]any{"occurrences": occurrences},
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := diagrambridge.ParseDiagramDraft(raw); err == nil {
			t.Fatal("an ok=false envelope must be refused, not mined for a diagram")
		}
	})
	t.Run("no diagram occurrence is an error", func(t *testing.T) {
		raw := []byte(`{"occurrences":[{"occurrenceId":"x","kind":"other","content":{}}]}`)
		if _, err := diagrambridge.ParseDiagramDraft(raw); err == nil {
			t.Fatal("a draft without a diagram must be an error, not empty content")
		}
	})
}
