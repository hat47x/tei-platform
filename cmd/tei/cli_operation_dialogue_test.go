package main

import (
	"strings"
	"testing"

	"tei/internal/operations"
)

func TestOperationDialogueCommandRequiresItsSelectors(t *testing.T) {
	cases := []struct {
		name                              string
		workspace, application, operation string
		want                              string
	}{
		{name: "no workspace", application: "app", operation: "app.create.sales.customer", want: "-workspace"},
		{name: "no application", workspace: "reference/workspace", operation: "app.create.sales.customer", want: "-application"},
		{name: "no operation", workspace: "reference/workspace", application: "app", want: "-operation"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := runOperationDialogueCommand(testCase.workspace, testCase.application, testCase.operation, "", "json", "")
			if err == nil {
				t.Fatal("a missing selector was accepted")
			}
			if !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error %q does not name %q", err, testCase.want)
			}
		})
	}
}

func TestOperationDialogueCommandRefusesAnUnknownFormat(t *testing.T) {
	err := runOperationDialogueCommand("reference/workspace", "app", "app.create.sales.customer", "", "xml", "")
	if err == nil {
		t.Fatal("an unknown format was accepted")
	}
	if !strings.Contains(err.Error(), "xml") {
		t.Fatalf("error %q does not name the refused format", err)
	}
}

// TestOperationDialogueTextNamesSlotsAndChannels fixes what the text form must
// show a designer: the slots to obtain, what each channel is called, and
// whether a channel can drive the operation.
func TestOperationDialogueTextNamesSlotsAndChannels(t *testing.T) {
	channel := operations.DialogueChannel{
		SchemaVersion: "tei.operations.dialogue-channel/v0",
		Effect:        "read-only",
		Operation:     "roster.save_collection.roster.course",
		Kind:          "save_collection",
		Target:        "roster.course",
		Slots: []operations.DialogueSlot{
			{Name: "course_id", Label: "講座ID", Required: true, Key: true, Prompt: "講座ID を入力する"},
			{Name: "students", Label: "受講者", Role: "detail-set", Required: true, Prompt: "明細の集合は画面で指定する（受講者）"},
		},
		Utterances: []operations.DialogueUtterance{
			{Channel: "natural-language", Template: "roster.course と明細を保存する"},
			{Channel: "voice", Template: "roster.course を保存"},
		},
		Outcomes: []operations.DialogueOutcome{
			{Outcome: "saved", Message: "saved (roster.course)", Confirmation: "saved (roster.course)。よろしいですか"},
		},
		Projections: []operations.ChannelProjection{
			{Channel: "gui-form", Name: "tei operation-form -operation roster.save_collection.roster.course", Support: "derived"},
			{Channel: "cli", Name: "tei view -command roster.save_collection.roster.course -input <name>=<value>", Support: "derived"},
			{Channel: "http-api", Name: "roster.save_collection.roster.course", Support: "derived", Reason: "the HTTP route and method are not decided"},
			{Channel: "natural-language", Name: "roster.save_collection.roster.course", Support: "derived", DeferredSlots: []string{"students"}},
			{Channel: "voice", Name: "roster.save_collection.roster.course", Support: "unsupported", Reason: "a voice channel cannot supply students; use the screen for those slots", DeferredSlots: []string{"students"}},
		},
	}
	text := renderOperationDialogueText(channel)
	for _, want := range []string{
		"roster.save_collection.roster.course",
		"スロット:",
		"course_id",
		"必須",
		"[key]",
		"prompt: 明細の集合は画面で指定する（受講者）",
		"発話:",
		"- natural-language: roster.course と明細を保存する",
		"確定結果:",
		"チャネル:",
		"- gui-form: derived",
		"- cli: derived",
		"- http-api: derived",
		"- natural-language: derived",
		"- voice: unsupported",
		"a voice channel cannot supply students",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("text output is missing %q:\n%s", want, text)
		}
	}
}

// TestRenderDialogueTurnPlanTextNamesEachTurn fixes what the turn-plan text
// form must show: the slot each ask names, the confirmation, and the declared
// outcomes, with the reason each turn exists.
func TestRenderDialogueTurnPlanTextNamesEachTurn(t *testing.T) {
	plan := operations.DialogueTurnPlan{
		SchemaVersion: "tei.operations.dialogue-turn-plan/v0",
		Effect:        "read-only",
		Operation:     "app.create.sales.customer",
		Channel:       "natural-language",
		Turns: []operations.DialogueTurn{
			{ID: "ask:customer_id", Kind: "ask", Slot: "customer_id", Prompt: "customerId を入力する", Why: "the contract declares this slot; it identifies the row"},
			{ID: "ask:name", Kind: "ask", Slot: "name", Prompt: "name を入力する", Why: "the contract declares this slot"},
			{ID: "confirm", Kind: "confirm", Prompt: "created (customer)。よろしいですか", Why: "a write is confirmed before it is sent"},
			{ID: "report:created", Kind: "report", Prompt: "created (customer)", Why: "the contract declares this confirmed outcome"},
		},
	}
	text := renderDialogueTurnPlanText(plan)
	for _, want := range []string{
		"app.create.sales.customer / natural-language",
		"effect: read-only",
		"ターン:",
		"ask:customer_id [ask] slot=customer_id",
		"prompt: customerId を入力する",
		"why: the contract declares this slot",
		"confirm [confirm]",
		"report:created [report]",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("turn plan text is missing %q:\n%s", want, text)
		}
	}
}
