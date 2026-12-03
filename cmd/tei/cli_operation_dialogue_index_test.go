package main

import (
	"strings"
	"testing"

	"tei/internal/operations"
)

func TestOperationDialogueIndexRequiresItsSelectors(t *testing.T) {
	cases := []struct {
		name                            string
		workspace, application, channel string
		want                            string
	}{
		{name: "no workspace", application: "roster", channel: "voice", want: "-workspace"},
		{name: "no application", workspace: "reference/workspace", channel: "voice", want: "-application"},
		{name: "no channel", workspace: "reference/workspace", application: "roster", want: "-dialogue-channel"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := runOperationDialogueIndexCommand(
				testCase.workspace, testCase.application, testCase.channel, "json", "")
			if err == nil {
				t.Fatal("a missing selector was accepted")
			}
			if !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error %q does not name %q", err, testCase.want)
			}
		})
	}
}

func TestOperationDialogueIndexRefusesAnUnknownFormat(t *testing.T) {
	err := runOperationDialogueIndexCommand("reference/workspace", "roster", "voice", "xml", "")
	if err == nil {
		t.Fatal("an unknown format was accepted")
	}
	if !strings.Contains(err.Error(), "xml") {
		t.Fatalf("error %q does not name the refused format", err)
	}
}

// TestRenderOperationDialogueIndexTextNamesEverySection fixes what a designer
// reading the text form must see: what can be said, which targets are
// ambiguous, and what cannot be said with the reason.
func TestRenderOperationDialogueIndexTextNamesEverySection(t *testing.T) {
	index := operations.DialogueIndex{
		SchemaVersion: "tei.operations.dialogue-index/v0",
		Effect:        "read-only",
		Application:   "roster",
		Channel:       "natural-language",
		Entries: []operations.DialogueIndexEntry{
			{
				Operation:     "roster.read.school.class",
				Kind:          "read",
				Target:        "school.class",
				Phrase:        "キー class_id で school.class を表示する",
				PhraseDerived: true,
				Slots:         []string{"class_id"},
			},
			{
				Operation:     "roster.save_collection.school.course",
				Kind:          "save_collection",
				Target:        "school.course",
				Phrase:        "school.course と明細を保存する",
				PhraseDerived: true,
				DeferredSlots: []string{"enrollments"},
			},
		},
		AmbiguousTargets: []operations.DialogueTargetAmbiguity{
			{
				Target:     "school.course",
				Operations: []string{"roster.list.school.course", "roster.read.school.course"},
				Kinds:      []string{"list", "read"},
				Reason:     "more than one derived operation names this target",
				ResolvedBy: "the operation kind",
			},
		},
		Unsupported: []operations.DialogueIndexGap{
			{Operation: "roster.create.school.class", Kind: "create", Reason: "no declared capability binds this write"},
		},
	}
	text := renderOperationDialogueIndexText(index)
	for _, want := range []string{
		"roster / natural-language",
		"effect: read-only",
		"言えること:",
		"roster.read.school.class",
		"phrase: キー class_id で school.class を表示する",
		"slots: class_id",
		"screen slots: enrollments",
		"曖昧な対象:",
		"school.course <- list, read",
		"resolve by: the operation kind",
		"言えないこと:",
		"roster.create.school.class (create): no declared capability binds this write",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("index text is missing %q:\n%s", want, text)
		}
	}
}
