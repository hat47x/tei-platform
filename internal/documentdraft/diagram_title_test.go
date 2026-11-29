package documentdraft

import (
	"strings"
	"testing"

	"tei/internal/threeelement"
)

// #6188: the default title of three-element-diagram was shipped mojibake. The
// original word was not guessed: the literal committed before #6126 equals
// cp932-decoding the UTF-8 bytes of 三要素分析図, and the literal later on main
// equals that decode applied twice. Both comparisons are exact, so 三要素分析図
// is the value the file meant.
//
// These expectations pin the default title and the precedence rules around it,
// because no test looked at the title before.

// The default title names the document kind in readable Japanese and appends
// the model name.
func TestBuildDiagramTitleUsesReadableJapaneseAndTheModelName(t *testing.T) {
	model := threeelement.NewThreeElementModel("sales", "Sales analysis")
	model.Name = "Sales analysis"

	if got, want := buildDiagramTitle("", model), "三要素分析図: Sales analysis"; got != want {
		t.Fatalf("default title = %q, want %q", got, want)
	}
	// The title must be valid UTF-8 with no replacement characters and no
	// private-use or halfwidth-katakana run that a cp932 round trip leaves.
	for _, r := range buildDiagramTitle("", model) {
		if r == '\uFFFD' || (r >= 0xE000 && r <= 0xF8FF) {
			t.Fatalf("default title contains a corrupted rune %U", r)
		}
	}
}

// A caller's title wins, unchanged.
func TestBuildDiagramTitleKeepsARequestedTitle(t *testing.T) {
	model := threeelement.NewThreeElementModel("sales", "Sales analysis")
	if got := buildDiagramTitle("  注文の図  ", model); got != "  注文の図  " {
		t.Fatalf("requested title was changed: %q", got)
	}
}

// An unnamed model falls back to its model ID, so the title is never empty
// after the separator.
func TestBuildDiagramTitleFallsBackToTheModelID(t *testing.T) {
	model := threeelement.NewThreeElementModel("sales", "")
	model.Name = ""

	if got, want := buildDiagramTitle("", model), "三要素分析図: sales"; got != want {
		t.Fatalf("fallback title = %q, want %q", got, want)
	}
}

// The draft the product path builds carries the title: a title is only fixed
// if the real command shape shows it.
func TestThreeElementDiagramDraftCarriesAReadableTitle(t *testing.T) {
	modelPath := writeDiagramModel(t, "title.json", map[string]any{
		"modelId": "title-model",
		"name":    "Title model",
	})
	draft, err := Build(Request{DocumentKind: DocumentKindThreeElementDiagram, ModelPath: modelPath})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if !strings.HasPrefix(draft.Title, "三要素分析図: ") {
		t.Fatalf("draft title = %q", draft.Title)
	}
	if !strings.HasSuffix(draft.Title, "Title model") {
		t.Fatalf("draft title does not name the model: %q", draft.Title)
	}
	if strings.ContainsRune(draft.Title, '\uFFFD') {
		t.Fatalf("draft title contains a replacement character: %q", draft.Title)
	}
}
