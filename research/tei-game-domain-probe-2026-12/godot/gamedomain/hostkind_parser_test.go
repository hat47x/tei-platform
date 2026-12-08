package beargame_test

import (
	"reflect"
	"testing"

	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// The parser that reads the upstream host-kind list is checked here, on the
// exact shape the validator uses, without needing the game's checkout.
func TestHostKindListParserReadsTheValidatorsList(t *testing.T) {
	const body = "var host_kind := String(host.get(\"kind\", \"\"))\n" +
		"\t\tif not [\"scripted\", \"payload\", \"timeline\", \"replay\", \"external\", \"live_stdio\"].has(host_kind):\n" +
		"\t\t\terrors.append(\"host.kind must be scripted, payload, timeline, replay, external or live_stdio\")\n"
	got, ok := beargame.HostKindListIn(body)
	if !ok {
		t.Fatal("the parser did not find the list")
	}
	want := []string{"scripted", "payload", "timeline", "replay", "external", "live_stdio"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// An earlier `if not [...]` in the same file must not be mistaken for the kind
// list. This is the mistake the first version made: it read a list of stop_when
// axes.
func TestHostKindListParserIgnoresEarlierBrackets(t *testing.T) {
	const body = "if not [\"x\", \"y\", \"z\"].has(axis):\n" +
		"\t\t\terrors.append(\"bad axis\")\n" +
		"\t\tif not [\"scripted\", \"timeline\"].has(host_kind):\n"
	got, ok := beargame.HostKindListIn(body)
	if !ok {
		t.Fatal("the parser did not find the list")
	}
	if !reflect.DeepEqual(got, []string{"scripted", "timeline"}) {
		t.Fatalf("got %v, want the host_kind list", got)
	}
}

// A document without the statement says so, rather than returning an empty list
// that would compare equal to nothing and look like agreement.
func TestHostKindListParserRefusesAMissingList(t *testing.T) {
	if _, ok := beargame.HostKindListIn("nothing here"); ok {
		t.Fatal("a document with no host kind list was read as holding one")
	}
}
