package main

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/operations"
	"tei/internal/workspace"
)

// The reference UI must not carry its own copy of what can be said: every phrase
// it matches comes from the derivation. This test drives it against the real
// reference workspace and pins that the two agree.
func TestReferenceDialogueUIMatchesTheDerivedPhrases(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	index, err := operations.BuildDialogueIndex(loaded.World, core.CanonicalID("roster"), "natural-language")
	if err != nil {
		t.Fatalf("build the index: %v", err)
	}
	if len(index.Entries) == 0 {
		t.Fatal("the reference workspace produced no entries")
	}
	// Every derived phrase is matched, exactly once, to the operation that
	// published it.
	for _, entry := range index.Entries {
		if !entry.PhraseDerived {
			continue
		}
		matched, err := matchUtterance(index, entry.Phrase)
		if err != nil {
			t.Fatalf("the derived phrase %q was not matched: %v", entry.Phrase, err)
		}
		if matched.Operation != entry.Operation {
			t.Fatalf("phrase %q matched %s, want %s", entry.Phrase, matched.Operation, entry.Operation)
		}
	}
}

// A phrase the derivation does not publish is refused, and the refusal names
// what would have worked. Guessing a near match is the failure a conversational
// UI must not make.
func TestReferenceDialogueUIRefusesAnUnknownPhrase(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	index, err := operations.BuildDialogueIndex(loaded.World, core.CanonicalID("roster"), "natural-language")
	if err != nil {
		t.Fatalf("build the index: %v", err)
	}
	_, err = matchUtterance(index, "注文を見せて")
	if err == nil {
		t.Fatal("an unknown phrase was accepted")
	}
	if !strings.Contains(err.Error(), "この") && !strings.Contains(err.Error(), "can say") {
		t.Fatalf("the refusal does not name the available phrases: %v", err)
	}
	// It must name at least one real phrase, so a caller can learn the
	// vocabulary from the refusal.
	named := false
	for _, entry := range index.Entries {
		if entry.PhraseDerived && strings.Contains(err.Error(), entry.Phrase) {
			named = true
			break
		}
	}
	if !named {
		t.Fatalf("the refusal names none of the available phrases: %v", err)
	}
}

// The voice channel has its own phrases; a natural-language phrase is not
// silently accepted there.
func TestReferenceDialogueUIKeepsTheChannelsApart(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	app := core.CanonicalID("roster")
	natural, err := operations.BuildDialogueIndex(loaded.World, app, "natural-language")
	if err != nil {
		t.Fatalf("build the natural-language index: %v", err)
	}
	voice, err := operations.BuildDialogueIndex(loaded.World, app, "voice")
	if err != nil {
		t.Fatalf("build the voice index: %v", err)
	}
	// The two channels publish different sentences for the same operation:
	// measured on the reference workspace, natural-language says
	// "school.class の一覧を表示する" where voice says "school.class の一覧".
	// Matching one channel against the other index must therefore fail, and
	// the failure must be a refusal rather than a wrong match.
	naturalByOp := map[string]string{}
	for _, entry := range natural.Entries {
		if entry.PhraseDerived {
			naturalByOp[entry.Operation] = entry.Phrase
		}
	}
	voiceByOp := map[string]string{}
	for _, entry := range voice.Entries {
		if entry.PhraseDerived {
			voiceByOp[entry.Operation] = entry.Phrase
		}
	}
	shared := 0
	for operation, naturalPhrase := range naturalByOp {
		voicePhrase, ok := voiceByOp[operation]
		if !ok {
			continue
		}
		shared++
		if naturalPhrase == voicePhrase {
			t.Fatalf("%s publishes the same sentence on both channels: %q", operation, naturalPhrase)
		}
		// The natural-language sentence is not in the voice index, so matching
		// it there is a refusal, not a match to a different operation.
		if matched, err := matchUtterance(voice, naturalPhrase); err == nil {
			t.Fatalf("the voice index matched the natural-language sentence %q to %s",
				naturalPhrase, matched.Operation)
		}
	}
	if shared == 0 {
		t.Fatal("the two channels share no operation; the test proves nothing")
	}
}

// parseAnswers is strict: a pair without "=" is an argument error, and one slot
// answered twice is refused rather than overwriting.
func TestParseAnswersIsStrict(t *testing.T) {
	got, err := parseAnswers("class_id=C1,name=Ada")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(got) != 2 || got[0][0] != "class_id" || got[1][0] != "name" {
		t.Fatalf("answers=%v", got)
	}
	if _, err := parseAnswers("class_id"); err == nil {
		t.Fatal("a pair without a separator was accepted")
	}
	if _, err := parseAnswers("class_id=C1,class_id=C2"); err == nil {
		t.Fatal("a duplicate answer was accepted")
	}
	if got, err := parseAnswers(""); err != nil || got != nil {
		t.Fatalf("an empty answer string: %v %v", got, err)
	}
}

// TestReferenceDialogueUIReportsOnlyAfterCompletion fixes the last turn's
// honesty: the words for a completed run are spoken only after every slot is
// answered. Reporting before that would read as if the run had happened, when
// the reference UI never runs the operation.
func TestReferenceDialogueUIReportsOnlyAfterCompletion(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	app := core.CanonicalID("roster")
	session, err := operations.StartDialogueSession(loaded.World, app, "roster.create.school.student", "voice")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}
	// An incomplete conversation has no report to give.
	if session.Complete() {
		t.Fatal("the create started out complete; the fixture is wrong")
	}
	// Answering every slot completes it, and then the declared outcome's words
	// are available.
	for _, pair := range [][2]string{
		{"student_id", "S9"}, {"class_id", "C1"}, {"full_name", "Ada"},
		{"score", "80"}, {"status", "active"},
	} {
		binding, err := session.Answer(pair[0], pair[1])
		if err != nil {
			t.Fatalf("answer %s: %v", pair[0], err)
		}
		if !binding.Accepted {
			t.Fatalf("%s=%s refused: %s", pair[0], pair[1], binding.Reason)
		}
	}
	if !session.Complete() {
		t.Fatalf("the conversation is not complete: %v", session.Remaining)
	}
	report, err := session.Report("created")
	if err != nil {
		t.Fatalf("report the declared outcome: %v", err)
	}
	if !strings.Contains(report.Message, "created") {
		t.Fatalf("report %q does not carry the outcome", report.Message)
	}
	// An undeclared outcome is refused even after completion.
	if _, err := session.Report("vanished"); err == nil {
		t.Fatal("an undeclared outcome was reported after completion")
	}
}

// TestTheReferenceSpeechEntryKeepsTheConverterContract fixes, in one place,
// the three conditions §11.3 of the design document states for any speech
// converter. The reference entry point is the model a real ASR/TTS/NLU adapter
// would have to keep:
//
//  1. it passes the value through unmodified (the binding, not the entry,
//     accepts or refuses it);
//  2. it never assigns a phrase to an operation by approximation (exact
//     match only, and refusals name the alternatives);
//  3. it speaks the contract's own report words (the session, not the entry,
//     owns the message).
//
// A future speech entry point that violates one of the three would break this
// test first, and the design document names which condition failed.
func TestTheReferenceSpeechEntryKeepsTheConverterContract(t *testing.T) {
	loaded, err := workspace.Load("../../reference/model-driven-pattern/workspace")
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	app := core.CanonicalID("roster")
	index, err := operations.BuildDialogueIndex(loaded.World, app, "voice")
	if err != nil {
		t.Fatalf("build the voice index: %v", err)
	}
	session, err := operations.StartDialogueSession(loaded.World, app, "roster.create.school.student", "voice")
	if err != nil {
		t.Fatalf("start the session: %v", err)
	}

	// Condition 1 — the value passes through unmodified: the entry hands the
	// raw string to the binding, and the binding's decision is the only
	// acceptance there is.
	raw := "  80  "
	binding, err := session.Answer("score", raw)
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	if !binding.Accepted {
		t.Fatalf("a raw number was refused by the binding: %s", binding.Reason)
	}
	if session.Filled["score"] != raw {
		t.Fatalf("the entry normalized the value: %q", session.Filled["score"])
	}

	// Condition 2 — no approximate phrase assignment: a phrase the index does
	// not publish is refused with the published vocabulary, never mapped to a
	// near operation.
	if _, err := matchUtterance(index, "生徒を登録して"); err == nil {
		t.Fatal("an unpublished phrase was matched by approximation")
	}
	if matched, err := matchUtterance(index, "school.student を登録"); err != nil {
		t.Fatalf("the published phrase was refused: %v", err)
	} else if matched.Operation != "roster.create.school.student" {
		t.Fatalf("the published phrase matched %s", matched.Operation)
	}

	// Condition 3 — the report words come from the contract: the entry prints
	// what the session returns, which is the declared outcome's own message.
	for _, pair := range [][2]string{
		{"student_id", "S9"}, {"class_id", "C1"}, {"full_name", "Ada"}, {"status", "active"},
	} {
		if b, err := session.Answer(pair[0], pair[1]); err != nil || !b.Accepted {
			t.Fatalf("answer %s: %v %+v", pair[0], err, b)
		}
	}
	if !session.Complete() {
		t.Fatalf("the conversation is not complete: %v", session.Remaining)
	}
	report, err := session.Report("created")
	if err != nil {
		t.Fatalf("report: %v", err)
	}
	// The message is the contract's own wording; the entry adds no phrasing
	// of its own beyond printing it.
	if report.Message != "created (Student)" {
		t.Fatalf("the report message was reworded: %q", report.Message)
	}
}
