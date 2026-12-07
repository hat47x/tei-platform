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
	if gotWhitespace, err := parseAnswers("   "); err != nil || gotWhitespace != nil {
		t.Fatalf("a whitespace-only answer string: %v %v", gotWhitespace, err)
	}
}

// TestParseAnswersKeepsTheValueExactlyAsWritten fixes the SH-04 regression the
// work instruction confirmed: `-answer 'score=  80  '` lost the TRAILING two
// spaces, because parseAnswers trimmed the whole -answer string before
// splitting it. The value belongs to the slot's binding, not to the argument
// adapter: the adapter trims the NAME (a name with spaces names no slot) and
// passes the value through untouched, whatever the position of the pair.
//
// The SH-04 cases: the whitespace value alone, and among other pairs at the
// first, middle and last position. Every case must hand the session the same
// string the caller wrote.
func TestParseAnswersKeepsTheValueExactlyAsWritten(t *testing.T) {
	want := "  80  "
	cases := []struct {
		name  string
		raw   string
		field string
	}{
		{name: "alone", raw: "score=  80  ", field: "score"},
		{name: "first of three", raw: "score=  80  ,full_name=Ada,status=active", field: "score"},
		{name: "middle of three", raw: "student_id=S9,score=  80  ,status=active", field: "score"},
		{name: "last of three", raw: "student_id=S9,full_name=Ada,score=  80  ", field: "score"},
	}
	for _, testCase := range cases {
		got, err := parseAnswers(testCase.raw)
		if err != nil {
			t.Fatalf("%s: parse: %v", testCase.name, err)
		}
		var value string
		found := false
		for _, pair := range got {
			if pair[0] == testCase.field {
				value, found = pair[1], true
			}
		}
		if !found {
			t.Fatalf("%s: the %s answer is missing from %v", testCase.name, testCase.field, got)
		}
		if value != want {
			t.Fatalf("%s: the adapter changed the value: got %q (len %d) want %q (len %d)",
				testCase.name, value, len(value), want, len(want))
		}
	}
	// A name with surrounding spaces still names the slot: only the name is
	// trimmed, and the value keeps its own whitespace.
	got, err := parseAnswers(" score = x ")
	if err != nil {
		t.Fatalf("parse a spaced name: %v", err)
	}
	if got[0][0] != "score" || got[0][1] != " x " {
		t.Fatalf("a spaced name: name=%q value=%q", got[0][0], got[0][1])
	}
	// The refusal cases stay refusals even with whitespace.
	if _, err := parseAnswers("score=  80  ,score=  80  "); err == nil {
		t.Fatal("a duplicated whitespace answer was accepted")
	}
	if _, err := parseAnswers("score=  80  ,"); err == nil {
		t.Fatal("a trailing separator with no pair was accepted")
	}
}

// TestMatchUtteranceRefusesAPhraseThatNamesMoreThanOneOperation covers the
// SH-04 negative case the reference workspace alone cannot produce: its
// derived phrases are measured to be unique per operation, so the "more than
// one operation" branch of matchUtterance has no real input. The branch is
// still a promise the entry point makes to its caller, so the test pins it
// with a hand-built index — the same words two operations publish must refuse
// with BOTH operation IDs, and confirm nothing.
func TestMatchUtteranceRefusesAPhraseThatNamesMoreThanOneOperation(t *testing.T) {
	index := operations.DialogueIndex{
		Channel: "voice",
		Entries: []operations.DialogueIndexEntry{
			{Operation: "roster.read.school.class", Kind: "read", Phrase: "school.class を表示", PhraseDerived: true},
			{Operation: "roster.read.school.section", Kind: "read", Phrase: "school.class を表示", PhraseDerived: true},
		},
	}
	_, err := matchUtterance(index, "school.class を表示")
	if err == nil {
		t.Fatal("a phrase naming two operations was accepted")
	}
	// The refusal names BOTH candidates so the caller can pick by ID, and it
	// does not pick one for the caller.
	for _, want := range []string{"roster.read.school.class", "roster.read.school.section"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal does not name the candidate %s: %v", want, err)
		}
	}
	if !strings.Contains(err.Error(), "operation ID") {
		t.Fatalf("the refusal does not say how to disambiguate: %v", err)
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
