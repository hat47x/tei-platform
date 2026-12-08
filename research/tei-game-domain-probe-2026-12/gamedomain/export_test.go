package gamedomain_test

import (
	"math/big"
	"os"
	"path/filepath"
	"testing"

	"tei/research/tei-game-domain-probe-2026-12/gamedomain"
)

// The expectations in this file were written from the two export documents by
// hand, before the adapter was run. They are stated as the numbers and events
// the documents contain, so an adapter that silently changes a unit, drops an
// event or rounds a value is caught here rather than in the adapter's own terms.
//
// Both fixtures describe the same game run. The only difference is the engine:
// the Unity export states positions in metres and the Unreal export states them
// in centimetres, so the same game produces the same metre distances through
// the two profiles.

func readExport(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatalf("fixture %s: %v", name, err)
	}
	return raw
}

// Unity states positions in metres: the player moves from (0,0) to (4,0), so
// the distance is exactly 4 metres.
func TestUnityPositionsAreReadAsMetres(t *testing.T) {
	export, err := gamedomain.DecodeExport(readExport(t, "unity-export.json"), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	positions, findings := export.PositionsInMetres(gamedomain.UnityProfile)
	if len(findings) != 0 {
		t.Fatalf("a Unity export needed no conversion finding: %+v", findings)
	}
	start := positions["snap-000/player"]
	end := positions["snap-040/player"]
	if start[0] == nil || end[0] == nil {
		t.Fatalf("positions=%v, want the player at both snapshots", positions)
	}
	got := gamedomain.DistanceBetweenMetres(start, end)
	if got.Cmp(big.NewRat(4, 1)) != 0 {
		t.Fatalf("distance=%s, want 4 metres as the export states", got.RatString())
	}
}

// Unreal states the same movement as 400 centimetres. Decoded through the
// Unreal profile it is 4 metres, and decoded through the Unity profile it is
// 400 "metres": the profiles are not interchangeable, which is why each export
// states its engine and the adapter refuses the other profile.
func TestUnrealCentimetresBecomeTheSameMetres(t *testing.T) {
	export, err := gamedomain.DecodeExport(readExport(t, "unreal-export.json"), gamedomain.UnrealProfile)
	if err != nil {
		t.Fatal(err)
	}
	positions, findings := export.PositionsInMetres(gamedomain.UnrealProfile)
	if len(findings) != 0 {
		t.Fatalf("an Unreal export needed no conversion finding: %+v", findings)
	}
	got := gamedomain.DistanceBetweenMetres(positions["snap-000/player"], positions["snap-040/player"])
	if got.Cmp(big.NewRat(4, 1)) != 0 {
		t.Fatalf("distance=%s, want 4 metres after converting 400 cm", got.RatString())
	}

	// The same bytes read with the other profile are 400 times too large. The
	// number is stated so a future change that hides the unit is visible.
	wrong, _ := export.PositionsInMetres(gamedomain.UnityProfile)
	wrongDistance := gamedomain.DistanceBetweenMetres(wrong["snap-000/player"], wrong["snap-040/player"])
	if wrongDistance.Cmp(big.NewRat(400, 1)) != 0 {
		t.Fatalf("distance read with the Unity profile=%s, want 400", wrongDistance.RatString())
	}
}

// An export states its engine. Reading it with another engine's profile stops
// rather than converting with a unit the export never claimed.
func TestDecodeRefusesTheOtherEnginesExport(t *testing.T) {
	if _, err := gamedomain.DecodeExport(readExport(t, "unreal-export.json"), gamedomain.UnityProfile); err == nil {
		t.Fatal("an Unreal export was decoded as a Unity export")
	}
	if _, err := gamedomain.DecodeExport(readExport(t, "unity-export.json"), gamedomain.UnrealProfile); err == nil {
		t.Fatal("a Unity export was decoded as an Unreal export")
	}
}

// The Unity export holds three actors across three snapshots. Two hold a
// stamina value at snap-040: 100 for the player, none for the dog. The reader
// reports the absent one and reads 50, 0, 100 and 101 as exact decimals.
func TestStaminaIsReadExactlyAndAbsenceIsReported(t *testing.T) {
	export, err := gamedomain.DecodeExport(readExport(t, "unity-export.json"), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	readings, findings := export.StaminaReadings()
	wantPresent := map[string]string{
		"snap-000/player": "50",
		"snap-000/dog":    "0",
		"snap-040/player": "100",
		"snap-041/player": "101",
	}
	for subject, want := range wantPresent {
		value, ok := readings[subject]
		if !ok || value == nil {
			t.Fatalf("%s: stamina was not read", subject)
		}
		if value.RatString() != want {
			t.Fatalf("%s: stamina=%s, want %s", subject, value.RatString(), want)
		}
	}
	if readings["snap-040/dog"] != nil {
		t.Fatalf("the dog holds no stamina at snap-040, but a value was read")
	}
	if len(findings) != 1 || findings[0].Code != gamedomain.FindingStaminaAbsent ||
		findings[0].Subject != "snap-040/dog" {
		t.Fatalf("findings=%+v, want one STAMINA_ABSENT for snap-040/dog", findings)
	}
}

// The rule's interval is [0, 100]. Exactly one actor reading is outside it:
// the player at snap-041 with 101. The endpoints 0 and 100 are inside, which is
// the boundary an implementation can get wrong.
func TestStaminaOutsideTheDeclaredInterval(t *testing.T) {
	export, err := gamedomain.DecodeExport(readExport(t, "unity-export.json"), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	readings, _ := export.StaminaReadings()
	findings := gamedomain.StaminaOutside(readings, big.NewRat(0, 1), big.NewRat(100, 1))
	if len(findings) != 1 || findings[0].Subject != "snap-041/player" ||
		findings[0].Code != gamedomain.FindingStaminaOutOfRange {
		t.Fatalf("findings=%+v, want one STAMINA_OUT_OF_RANGE for snap-041/player", findings)
	}
}

// The export carries five events across two scenes. Three are outside the
// scenes it states: none. Two fall outside: evt-005 at tick 120 is after both
// scenes ended, and no other event is outside. The event at tick 60 is inside
// the town scene, which starts at 41 and ends at 90.
func TestEventsOutsideEveryScene(t *testing.T) {
	export, err := gamedomain.DecodeExport(readExport(t, "unity-export.json"), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	findings := export.EventsOutsideScene()
	if len(findings) != 1 {
		t.Fatalf("findings=%+v, want exactly one event outside every scene", findings)
	}
	if findings[0].Subject != "evt-005" || findings[0].Code != gamedomain.FindingEventOutsideScene {
		t.Fatalf("finding=%+v, want evt-005 outside every scene", findings[0])
	}
}

// The recorded set has seven kinds. The export carries wind_gust, which is not
// one of them, so exactly one event is reported. The other four use recorded
// kinds and one of them is mode_changed, which is in the set.
func TestEventKindsOutsideTheRecordedEnumeration(t *testing.T) {
	export, err := gamedomain.DecodeExport(readExport(t, "unity-export.json"), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	findings := export.EventKindsOutsideEnumeration()
	if len(findings) != 1 || findings[0].Subject != "evt-004" ||
		findings[0].Code != gamedomain.FindingUnknownEventKind {
		t.Fatalf("findings=%+v, want one UNKNOWN_EVENT_KIND for evt-004", findings)
	}
	if len(gamedomain.KindEvent) != 7 {
		t.Fatalf("the recorded enumeration has %d kinds; the expectation states 7", len(gamedomain.KindEvent))
	}
}

// A scene that states no last tick cannot answer where an event falls. The span
// finding is separate from the outside finding, which is why the Unreal scene
// list is read as stated.
func TestSceneWithoutEndIsReportedSeparately(t *testing.T) {
	const document = `{
      "engineId": "unity-open-scene",
      "engine": "Unity",
      "version": "6000.0.23f1",
      "scenes": [{"sceneId": "scene-open", "name": "Open", "firstTick": 0, "lastTick": null}],
      "snapshots": [],
      "events": [{"eventId": "evt-open", "tick": 500, "kind": "mode_changed", "subject": "player", "amount": null, "sceneId": "scene-open"}]
    }`
	export, err := gamedomain.DecodeExport([]byte(document), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	spans := export.ScenesWithoutEnd()
	if len(spans) != 1 || spans[0].Subject != "scene-open" {
		t.Fatalf("span findings=%+v, want one for scene-open", spans)
	}
	if outside := export.EventsOutsideScene(); len(outside) != 0 {
		t.Fatalf("an open-ended scene holds every later tick, but %+v were reported outside", outside)
	}
}

// Findings are ordered so two runs over the same document produce the same
// list, and an adapter cannot pass by reporting a different order each time.
func TestFindingsAreInStableOrder(t *testing.T) {
	const document = `{
      "engineId": "unity-many-findings",
      "engine": "Unity",
      "version": "6000.0.23f1",
      "scenes": [],
      "snapshots": [],
      "events": [
        {"eventId": "z-event", "tick": 1, "kind": "unknown_b", "subject": "a", "amount": null, "sceneId": "s"},
        {"eventId": "a-event", "tick": 1, "kind": "unknown_a", "subject": "a", "amount": null, "sceneId": "s"}
      ]
    }`
	export, err := gamedomain.DecodeExport([]byte(document), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	first := export.EventKindsOutsideEnumeration()
	second := export.EventKindsOutsideEnumeration()
	if len(first) != 2 || len(second) != 2 {
		t.Fatalf("want two findings, got %d and %d", len(first), len(second))
	}
	for i := range first {
		if first[i].Subject != second[i].Subject {
			t.Fatalf("finding order changed between two reads: %q then %q", first[i].Subject, second[i].Subject)
		}
	}
	if first[0].Subject != "a-event" || first[1].Subject != "z-event" {
		t.Fatalf("events are reported %q, %q; sorting by subject states a-event first, which is not the document order",
			first[0].Subject, first[1].Subject)
	}
}

// A document with no engineId is not an export this adapter can place, and a
// document with no version cannot be tied to an engine build.
func TestDecodeRefusesIncompleteExports(t *testing.T) {
	for name, document := range map[string]string{
		"no engine id": `{"engine": "Unity", "version": "1"}`,
		"no version":   `{"engineId": "x", "engine": "Unity"}`,
		"not json":     `{`,
	} {
		if _, err := gamedomain.DecodeExport([]byte(document), gamedomain.UnityProfile); err == nil {
			t.Fatalf("%s: an incomplete export was accepted", name)
		}
	}
}

// A profile that states no position unit cannot convert, and says so instead of
// reading the numbers as metres.
func TestProfileWithoutUnitConvertsNothing(t *testing.T) {
	export, err := gamedomain.DecodeExport(readExport(t, "unity-export.json"), gamedomain.UnityProfile)
	if err != nil {
		t.Fatal(err)
	}
	unitless := gamedomain.EngineProfile{Engine: "Unity"}
	positions, findings := export.PositionsInMetres(unitless)
	if len(positions) != 0 {
		t.Fatalf("a unitless profile converted %d positions", len(positions))
	}
	if len(findings) != 5 {
		t.Fatalf("findings=%+v, want one per actor reading: two at snap-000, two at snap-040, one at snap-041", findings)
	}
	for _, finding := range findings {
		if finding.Code != gamedomain.FindingPositionUnconvertible || finding.EngineRead {
			t.Fatalf("finding=%+v, want POSITION_UNCONVERTIBLE from the probe side", finding)
		}
	}
}
