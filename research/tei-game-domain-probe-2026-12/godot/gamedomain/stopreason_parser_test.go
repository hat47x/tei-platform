package beargame_test

import (
	"reflect"
	"testing"

	beargame "tei/research/tei-game-domain-probe-2026-12/godot/gamedomain"
)

// The scheduler's constant is checked here, on the exact shape it uses, without
// needing the game's checkout.
func TestStopReasonListParserReadsTheSchedulersConstant(t *testing.T) {
	const body = "const STOP_REASONS: Array[StringName] = [&\"requested\", &\"event\", &\"outcome\", &\"error\"]\n"
	got, ok := beargame.StopReasonListIn(body)
	if !ok {
		t.Fatal("the parser did not find the constant")
	}
	want := []string{"requested", "event", "outcome", "error"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

// The type annotation's own bracket must not be read as the list. This is the
// mistake the first version made: it took `Array[StringName]` as the list and
// found no values in it.
func TestStopReasonListParserIgnoresTheTypeAnnotation(t *testing.T) {
	const body = "const STOP_REASONS: Array[StringName] = [&\"a\", &\"b\"]\n"
	got, ok := beargame.StopReasonListIn(body)
	if !ok {
		t.Fatal("the parser did not find the constant")
	}
	if !reflect.DeepEqual(got, []string{"a", "b"}) {
		t.Fatalf("got %v, want the assigned list", got)
	}
}

// A file without the constant says so rather than returning an empty list.
func TestStopReasonListParserRefusesAMissingConstant(t *testing.T) {
	if _, ok := beargame.StopReasonListIn("nothing here"); ok {
		t.Fatal("a file with no STOP_REASONS constant was read as holding one")
	}
}
