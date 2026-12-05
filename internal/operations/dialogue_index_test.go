package operations

import (
	"reflect"
	"strings"
	"testing"
)

// TestDialogueIndexListsWhatAChannelCanSay fixes the boot-time question a voice
// or natural-language UI asks: which phrases exist, which operation each names,
// and which slots the phrase asks for.
func TestDialogueIndexListsWhatAChannelCanSay(t *testing.T) {
	index, err := BuildDialogueIndex(contractWorld(), "app", "natural-language")
	if err != nil {
		t.Fatalf("build the dialogue index: %v", err)
	}
	if index.SchemaVersion != "tei.operations.dialogue-index/v0" {
		t.Fatalf("schemaVersion=%q", index.SchemaVersion)
	}
	if index.Effect != "read-only" {
		t.Fatalf("effect=%q", index.Effect)
	}
	if index.Application != "app" || index.Channel != "natural-language" {
		t.Fatalf("index identity drifted: %+v", index)
	}
	if len(index.Entries) == 0 {
		t.Fatalf("the fixture produced no entries: %+v", index)
	}
	byOperation := map[string]DialogueIndexEntry{}
	for _, entry := range index.Entries {
		byOperation[entry.Operation] = entry
		if entry.Phrase == "" {
			t.Fatalf("entry %s has no phrase", entry.Operation)
		}
		if !strings.Contains(entry.Phrase, entry.Target) {
			t.Fatalf("entry %s phrase %q does not name its target %q",
				entry.Operation, entry.Phrase, entry.Target)
		}
	}
	// A read names its key slot, so a caller knows what to ask for.
	read, ok := byOperation["app.read.sales.customer"]
	if !ok {
		t.Fatalf("the read is not indexed: %+v", index.Entries)
	}
	if len(read.Slots) != 1 || read.Slots[0] != "customer_id" {
		t.Fatalf("read slots=%v, want the business key", read.Slots)
	}
	// A list asks for nothing.
	list, ok := byOperation["app.list.sales.customer"]
	if !ok {
		t.Fatalf("the list is not indexed: %+v", index.Entries)
	}
	if len(list.Slots) != 0 {
		t.Fatalf("list slots=%v, want none", list.Slots)
	}
	// The entries are in operation-ID order, so two derivations compare equal.
	for i := 1; i < len(index.Entries); i++ {
		if index.Entries[i-1].Operation > index.Entries[i].Operation {
			t.Fatalf("entries are not in operation-ID order: %q before %q",
				index.Entries[i-1].Operation, index.Entries[i].Operation)
		}
	}
	for _, limit := range index.AuthorityLimits {
		if limit == "dialogue-index-is-not-execution-authority" {
			return
		}
	}
	t.Fatalf("the index does not state that it is not execution authority: %v", index.AuthorityLimits)
}

// TestDialogueIndexNamesTheAmbiguousTarget fixes the ambiguity an NL UI actually
// faces. It was measured, not assumed: on reference/model-driven-pattern the
// roster application gives school.student four operations (list, read, create,
// update). Exact-sentence collisions were measured at zero, so the read model
// calls out the shared TARGET and says how to resolve it, instead of pretending
// the sentence alone identifies the operation.
func TestDialogueIndexNamesTheAmbiguousTarget(t *testing.T) {
	index, err := BuildDialogueIndex(contractWorld(), "app", "natural-language")
	if err != nil {
		t.Fatalf("build the dialogue index: %v", err)
	}
	// contractWorld derives list/read/create/update on sales.customer, so the
	// target is shared by more than one operation.
	if len(index.AmbiguousTargets) != 1 {
		t.Fatalf("ambiguous targets=%+v; want the one shared target", index.AmbiguousTargets)
	}
	ambiguity := index.AmbiguousTargets[0]
	if ambiguity.Target != "sales.customer" {
		t.Fatalf("target=%q, want sales.customer", ambiguity.Target)
	}
	if len(ambiguity.Operations) < 2 {
		t.Fatalf("ambiguity names %v; want at least two operations", ambiguity.Operations)
	}
	// Every named operation must really be indexed: an ambiguity between an
	// indexed and an unsupported operation is not ambiguous.
	indexed := map[string]bool{}
	for _, entry := range index.Entries {
		indexed[entry.Operation] = true
	}
	for _, operation := range ambiguity.Operations {
		if !indexed[operation] {
			t.Fatalf("ambiguity names %q, which is not indexed", operation)
		}
	}
	// The resolution names the kind, which is what actually distinguishes them.
	if !strings.Contains(ambiguity.ResolvedBy, "kind") {
		t.Fatalf("resolvedBy=%q does not name the distinguishing fact", ambiguity.ResolvedBy)
	}
	if len(ambiguity.Kinds) < 2 {
		t.Fatalf("kinds=%v; want at least two", ambiguity.Kinds)
	}
}

// TestDialogueIndexKeepsUnsupportedOperationsVisible fixes the rule that an
// index never reads as "this application has fewer operations": an operation
// the channel cannot drive is listed with the reason the channel already gave.
func TestDialogueIndexKeepsUnsupportedOperationsVisible(t *testing.T) {
	world := collectionTestWorld(true)
	operationID := ""
	for _, operation := range DeriveOperationSurface(world, "").Operations {
		if operation.Kind == "save_collection" {
			operationID = operation.ID
			break
		}
	}
	if operationID == "" {
		t.Fatalf("the fixture no longer derives a save_collection operation")
	}
	voiceIndex, err := BuildDialogueIndex(world, "order_entry", "voice")
	if err != nil {
		t.Fatalf("build the voice index: %v", err)
	}
	found := false
	for _, gap := range voiceIndex.Unsupported {
		if gap.Operation == operationID {
			found = true
			if gap.Reason == "" {
				t.Fatalf("the gap for %s has no reason", operationID)
			}
		}
	}
	if !found {
		t.Fatalf("the unsupported save_collection is missing from the voice index: %+v", voiceIndex.Unsupported)
	}
	// The same operation is supported for natural language, so the two indexes
	// differ for a reason the read models state, not silently.
	naturalIndex, err := BuildDialogueIndex(world, "order_entry", "natural-language")
	if err != nil {
		t.Fatalf("build the natural-language index: %v", err)
	}
	for _, entry := range naturalIndex.Entries {
		if entry.Operation == operationID {
			return
		}
	}
	t.Fatalf("the natural-language index dropped the save_collection entirely: %+v", naturalIndex.Entries)
}

func TestDialogueIndexRefusesAnUnknownApplication(t *testing.T) {
	if _, err := BuildDialogueIndex(contractWorld(), "no_such_app", "cli"); err == nil {
		t.Fatal("an unknown application produced an empty index instead of an error")
	} else if !strings.Contains(err.Error(), "no_such_app") {
		t.Fatalf("error %q does not name the application", err)
	}
}

func TestDialogueIndexRefusesAnUnknownChannel(t *testing.T) {
	if _, err := BuildDialogueIndex(contractWorld(), "app", "telepathy"); err == nil {
		t.Fatal("an unknown channel produced an index")
	} else if !strings.Contains(err.Error(), "telepathy") {
		t.Fatalf("error %q does not name the channel", err)
	}
}

// TestDialogueIndexIsDeterministic pins the index as a function of the World:
// two derivations produce the same value, order included.
func TestDialogueIndexIsDeterministic(t *testing.T) {
	first, err := BuildDialogueIndex(contractWorld(), "app", "natural-language")
	if err != nil {
		t.Fatalf("first index: %v", err)
	}
	second, err := BuildDialogueIndex(contractWorld(), "app", "natural-language")
	if err != nil {
		t.Fatalf("second index: %v", err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("two indexes of one application differ:\nfirst=%+v\nsecond=%+v", first, second)
	}
}

// TestDialogueIndexPhrasesIdentifyOneOperation pins the invariant that makes a
// speech channel useful: the phrase is built from the kind and the target, and
// the operation ID is exactly kind+target, so one phrase names one operation.
// Measured on reference/model-driven-pattern for both the natural-language and
// voice channels of two applications: 15/15, 14/14, 15/15, 14/14 distinct.
//
// The ambiguity a caller must handle is therefore the TARGET shared by several
// kinds (reported as ambiguousTargets), not the sentence. The sentence itself is
// not ambiguous, and a lookup by phrase is a lookup by operation.
//
// Only the speech channels have utterances. The other three leave Phrase empty
// and say so with PhraseDerived=false, because otherwise the empty string would
// collide across every entry and read as one shared phrase.
func TestDialogueIndexPhrasesIdentifyOneOperation(t *testing.T) {
	for _, channelName := range []string{"natural-language", "voice", "cli", "gui-form", "http-api"} {
		t.Run(channelName, func(t *testing.T) {
			index, err := BuildDialogueIndex(contractWorld(), "app", channelName)
			if err != nil {
				t.Fatalf("build the index: %v", err)
			}
			speaks := channelName == "natural-language" || channelName == "voice"
			byPhrase := map[string]string{}
			derived := 0
			for _, entry := range index.Entries {
				if entry.PhraseDerived != speaks {
					t.Fatalf("%s PhraseDerived=%v for channel %q", entry.Operation, entry.PhraseDerived, channelName)
				}
				if !entry.PhraseDerived {
					if entry.Phrase != "" {
						t.Fatalf("%s has a phrase %q but says it is not derived", entry.Operation, entry.Phrase)
					}
					continue
				}
				derived++
				if previous, seen := byPhrase[entry.Phrase]; seen {
					t.Fatalf("phrase %q names both %s and %s", entry.Phrase, previous, entry.Operation)
				}
				byPhrase[entry.Phrase] = entry.Operation
				// The phrase must carry both facts a reader needs to tell two
				// operations apart, because it is derived from exactly those two.
				if !strings.Contains(entry.Phrase, entry.Target) {
					t.Fatalf("%s phrase %q does not name the target", entry.Operation, entry.Phrase)
				}
			}
			if speaks && derived != len(index.Entries) {
				t.Fatalf("%d entries but only %d derived phrases", len(index.Entries), derived)
			}
			if !speaks && derived != 0 {
				t.Fatalf("non-speech channel derived %d phrases", derived)
			}
		})
	}
}

// TestDialogueIndexCarriesTheParameterNames fixes the boot path: a caller that
// learns what it can say from the index must also learn the name the CLI accepts
// for each differing slot, or it has to derive every channel again to translate.
func TestDialogueIndexCarriesTheParameterNames(t *testing.T) {
	index, err := BuildDialogueIndex(dialogueBoundCommandWorld(), "app", "cli")
	if err != nil {
		t.Fatalf("build the index: %v", err)
	}
	var entry *DialogueIndexEntry
	for i := range index.Entries {
		if index.Entries[i].Operation == "app.create.sales.customer" {
			entry = &index.Entries[i]
		}
	}
	if entry == nil {
		t.Fatalf("the bound create is not indexed: %+v", index.Entries)
	}
	if got := entry.ParameterNames["customer_id"]; got != "customer" {
		t.Fatalf("customer_id -> %q, want customer (map=%v)", got, entry.ParameterNames)
	}
	if _, has := entry.ParameterNames["name"]; has {
		t.Fatalf("an agreeing name is carried: %v", entry.ParameterNames)
	}
	// An index entry for a world with no command binding carries no map, so the
	// empty value keeps meaning "the names agree".
	plain, err := BuildDialogueIndex(contractWorld(), "app", "cli")
	if err != nil {
		t.Fatalf("build the plain index: %v", err)
	}
	for _, candidate := range plain.Entries {
		if candidate.ParameterNames != nil {
			t.Fatalf("an entry with no command binding carries a parameter map: %v", candidate.ParameterNames)
		}
	}
}
