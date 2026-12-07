package plugin_test

import (
	"encoding/json"
	"testing"

	"tei/internal/plugin"
)

// #5774's completion condition says a Plugin Lock reader must not drop unknown
// optional fields. The rule has a second half that a single test cannot state:
// the field has to survive a *round trip*, because a reader that keeps the
// value in memory but drops it when writing is the same loss to the next reader.
//
// Measured on 2026-12-07: the behaviour exists (Lock.extensions plus
// Lock.MarshalJSON in internal/plugin/lock_codegen.go) and main accepts a
// format 4 lock carrying an unknown "future" field. A competing change refused
// that field and deleted the one test that asserted survival, so this states it
// again under a name that says what it protects.
//
// This is deliberately narrow: it does not decide whether an unknown field
// should be refused (that is #5774's open judgement). It pins only what main
// does now, so removing it has to be a visible decision rather than a silent
// edit.
func TestPluginLockKeepsUnknownOptionalFieldsAcrossReadAndWrite(t *testing.T) {
	raw := []byte(`{"formatVersion":4,"environments":[{"environment":"test","plugins":[]}],"future":{"flag":true}}`)

	var lock plugin.Lock
	if err := json.Unmarshal(raw, &lock); err != nil {
		t.Fatalf("a format 4 lock with an unknown optional field was refused: %v", err)
	}

	encoded, err := json.Marshal(lock)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(encoded, &fields); err != nil {
		t.Fatal(err)
	}
	if string(fields["future"]) != `{"flag":true}` {
		t.Fatalf("the unknown optional field did not survive the round trip; a later reader would lose it: %s", encoded)
	}

	// The known fields still have to be what they were: keeping an unknown
	// field must not be paid for by changing a known one.
	if string(fields["formatVersion"]) != "4" {
		t.Fatalf("formatVersion changed on the round trip: %s", encoded)
	}
	if string(fields["environments"]) != `[{"environment":"test","plugins":[]}]` {
		t.Fatalf("environments changed on the round trip: %s", encoded)
	}
}
