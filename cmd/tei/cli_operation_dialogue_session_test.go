package main

import (
	"reflect"
	"strings"
	"testing"

	"tei/internal/operations"
)

func TestOperationDialogueSessionRequiresItsSelectors(t *testing.T) {
	cases := []struct {
		name                                       string
		workspace, application, operation, channel string
		want                                       string
	}{
		{name: "no workspace", application: "app", operation: "op", channel: "cli", want: "-workspace"},
		{name: "no application", workspace: "reference/workspace", operation: "op", channel: "cli", want: "-application"},
		{name: "no operation", workspace: "reference/workspace", application: "app", channel: "cli", want: "-operation"},
		{name: "no channel", workspace: "reference/workspace", application: "app", operation: "op", want: "-dialogue-channel"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := runOperationDialogueSessionCommand(
				testCase.workspace, testCase.application, testCase.operation, testCase.channel, nil, "json", "")
			if err == nil {
				t.Fatal("a missing selector was accepted")
			}
			if !strings.Contains(err.Error(), testCase.want) {
				t.Fatalf("error %q does not name %q", err, testCase.want)
			}
		})
	}
}

// TestParseDialogueAnswersKeepsOrderAndRefusesDuplicates fixes the parsing rule:
// answers are applied to the slot they name, so the order is the order given, and
// one slot answered twice is refused rather than silently overwriting.
func TestParseDialogueAnswersKeepsOrderAndRefusesDuplicates(t *testing.T) {
	got, err := parseDialogueAnswers([]string{"class_id=C1", "name=Ada"})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 2 || got[0][0] != "class_id" || got[1][0] != "name" {
		t.Fatalf("answers=%v, want the given order", got)
	}
	if _, err := parseDialogueAnswers([]string{"class_id=C1", "class_id=C2"}); err == nil {
		t.Fatal("a duplicate answer was accepted")
	} else if !strings.Contains(err.Error(), "class_id") {
		t.Fatalf("error %q does not name the duplicate slot", err)
	}
	// A pair without "=" is an argument error, not a slot with an empty value.
	if _, err := parseDialogueAnswers([]string{"class_id"}); err == nil {
		t.Fatal("a pair without a value separator was accepted")
	}
}

// TestOperationDialogueSessionRefusesAnUndirectableOperation keeps the session
// from collecting values for something that cannot be sent.
//
// The reference workspace's save_collection identity is ambiguous (two
// capabilities accept the same detail set), so #8095 S-8095-ID1 derives no
// operation for it and the session refuses before the channel question is
// reached. The earlier form of this test expected the voice channel's refusal;
// that refusal still exists in the derivation, but this workspace no longer
// derives the operation it would have applied to.
func TestOperationDialogueSessionRefusesAnUndirectableOperation(t *testing.T) {
	err := runOperationDialogueSessionCommand(
		"../../reference/model-driven-pattern/workspace", "roster",
		"roster.save_collection.school.course", "voice", nil, "json", "")
	if err == nil {
		t.Fatal("an underivable operation produced a session")
	}
	if !strings.Contains(err.Error(), "is not derived") {
		t.Fatalf("error %q does not say why the operation cannot be driven", err)
	}
}

// TestRenderDialogueSessionTextNamesState fixes what the text form shows: what
// was answered, what remains, the next turn and the inputs the route accepts.
func TestRenderDialogueSessionTextNamesState(t *testing.T) {
	session := operations.DialogueSession{
		SchemaVersion: "tei.operations.dialogue-session/v0",
		Effect:        "read-only",
		Operation:     "app.create.sales.customer",
		Channel:       "natural-language",
		Filled:        map[string]string{"customer_id": "C-1"},
		Remaining:     []string{"name"},
		Next: &operations.DialogueTurn{
			ID: "ask:name", Kind: "ask", Slot: "name", Prompt: "name を入力する",
		},
	}
	text := renderDialogueSessionText(session)
	for _, want := range []string{
		"app.create.sales.customer / natural-language",
		"答えた:",
		"customer_id = C-1",
		"残り: name",
		"次のターン: ask:name [ask]",
		"prompt: name を入力する",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("session text is missing %q:\n%s", want, text)
		}
	}
	// A partial session shows no command line: a partial set is not executable.
	if strings.Contains(text, "cli:") {
		t.Errorf("a partial session rendered a command line:\n%s", text)
	}

	// The complete session renders the inputs and the command line.
	complete := session
	complete.Filled = map[string]string{"customer_id": "C-1", "name": "Ada"}
	complete.Remaining = nil
	complete.Inputs = map[string]string{"customer_id": "C-1", "name": "Ada"}
	complete.Next = &operations.DialogueTurn{ID: "confirm", Kind: "confirm", Prompt: "よろしいですか"}
	text = renderDialogueSessionText(complete)
	if !strings.Contains(text, "実行に渡す入力:") || !strings.Contains(text, "-input customer_id=C-1") {
		t.Errorf("the complete session does not render its inputs:\n%s", text)
	}
}

// TestOperationDialogueSessionTakesRepeatedAnswers runs the CLI itself, because
// whether -dialogue-answer may repeat is decided before the command function.
func TestOperationDialogueSessionTakesRepeatedAnswers(t *testing.T) {
	ws := ciCopy(t, "../../reference/standard-crud/workspace")
	// One database for sales.order, so the create is derived.
	ciPatch(t, ws, "applications/ledger/application.tei",
		"    database archive {\n        target sales_archive\n        access write\n    }\n", "")
	ciPatch(t, ws, "semantic/sales/order.tei", "attribute status type std.code",
		"attribute status type std.code\n    attribute customerCode type std.code required immutable")
	ciPatch(t, ws, "databases/sales-core/persistence/order.tei", "column sales.order.status -> status storage varchar required",
		"column sales.order.status -> status storage varchar required\n    column sales.order.customer_code -> customer_code storage varchar required")
	session := func(answers ...string) ciRun {
		args := []string{"operation-dialogue-session", "-workspace", ws, "-application", "ledger",
			"-operation", "ledger.create.sales.order", "-dialogue-channel", "gui-form"}
		for _, answer := range answers {
			args = append(args, "-dialogue-answer", answer)
		}
		return ciTei(t, args...)
	}

	t.Run("every slot answered", func(t *testing.T) {
		r := session("order_id=1", "status=F", "customer_code=C1")
		got := ciJSON(t, r)
		want := map[string]any{"order_id": "1", "status": "F", "customer_code": "C1"}
		if r.code != 0 || !reflect.DeepEqual(got["inputs"], want) || !reflect.DeepEqual(got["remaining"], []any{}) {
			t.Fatalf("exit=%d inputs=%v remaining=%v", r.code, got["inputs"], got["remaining"])
		}
	})
	t.Run("required immutable attribute unanswered", func(t *testing.T) {
		r := session("order_id=1", "status=F")
		got := ciJSON(t, r)
		if r.code != 0 || got["inputs"] != nil || !reflect.DeepEqual(got["remaining"], []any{"customer_code"}) {
			t.Fatalf("exit=%d inputs=%v remaining=%v", r.code, got["inputs"], got["remaining"])
		}
	})
	t.Run("same slot twice", func(t *testing.T) {
		r := session("order_id=1", "order_id=2")
		if r.code == 0 || !strings.Contains(r.out, "-dialogue-answer order_id is given more than once") {
			t.Fatalf("exit=%d out=%s", r.code, r.out)
		}
	})
}
