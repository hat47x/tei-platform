// Package gamedomain is a read-only probe of how far TEI's declared world can
// carry a game or simulation boundary: world state, events, rules and scenes.
//
// The probe reads one TEI Workspace and two synthetic engine exports that have
// the shape Unity and Unreal Engine users export from a build, and answers the
// same questions from both. It never opens a scene, runs an engine, generates
// engine code, or writes to any engine project. TEI is the reader here; the
// engine keeps whatever authority it already has.
//
// What the probe can decide is the same set the product decides: identity,
// names, units, enumerations, relations, capabilities, and the rules written
// as Operator rules with example tables. What it cannot decide — ranges,
// finiteness, time windows, transition legality, absence, arrays — is listed in
// README.md and left to the adapters to report as findings, not repaired here.
package gamedomain

import (
	"encoding/json"
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// Snapshot is a world state exported from an engine at one tick.
//
// The field names are the probe's own. An adapter maps them to whatever its
// engine calls them; nothing here is the engine's schema.
type Snapshot struct {
	SnapshotID string  `json:"snapshotId"`
	Tick       int64   `json:"tick"`
	SceneID    string  `json:"sceneId"`
	Actors     []Actor `json:"actors"`
}

// Actor is one actor's state in one snapshot.
type Actor struct {
	ActorID    string   `json:"actorId"`
	Stamina    *float64 `json:"stamina"`
	Health     *float64 `json:"health"`
	XMetres    float64  `json:"xMetres"`
	YMetres    float64  `json:"yMetres"`
	Mode       string   `json:"mode"`
	StaminaRaw string   `json:"staminaRaw"`
}

// Event is one event in the tick-ordered stream.
type Event struct {
	EventID  string   `json:"eventId"`
	Tick     int64    `json:"tick"`
	Kind     string   `json:"kind"`
	Subject  string   `json:"subject"`
	Amount   *float64 `json:"amount"`
	SceneID  string   `json:"sceneId"`
	IsExport bool     `json:"-"`
}

// Scene is the container a run of ticks happened in.
type Scene struct {
	SceneID   string `json:"sceneId"`
	Name      string `json:"name"`
	FirstTick int64  `json:"firstTick"`
	LastTick  *int64 `json:"lastTick"`
}

// Export is one engine export: snapshots, events and scenes together.
type Export struct {
	EngineID  string     `json:"engineId"`
	Engine    string     `json:"engine"`
	Version   string     `json:"version"`
	Scenes    []Scene    `json:"scenes"`
	Snapshots []Snapshot `json:"snapshots"`
	Events    []Event    `json:"events"`
}

// KindEvent names the event kinds the DSL enumerates. An export that carries
// another kind is not refused: the enumeration is a recorded set, and a kind
// outside it is reported so a person decides whether the set or the export is
// behind. It is never silently accepted as one of the listed kinds.
var KindEvent = []string{
	"actor_spawned",
	"actor_despawned",
	"damage_taken",
	"stamina_recovered",
	"mode_changed",
	"scene_entered",
	"scene_exited",
}

// EngineProfile says how one engine spells the fields the probe reads, and
// which values it can export at all. A field the profile cannot supply is a
// known gap: the probe reports it as not fetched rather than reading a zero.
type EngineProfile struct {
	// Engine is the human name written in the export's engine field.
	Engine string
	// Units converts a position in engine space to metres. A 2D engine whose
	// unit is already a metre states one.
	PositionToMetres *big.Rat
	// StaminaAttribute and HealthAttribute are the engine-side names, recorded
	// so a reader can tell which engine value a finding is about.
	StaminaAttribute string
	HealthAttribute  string
	// ExportsLastTick is false when the engine's export cannot state when a
	// scene ended, so a scene that ended has no last tick to compare.
	ExportsLastTick bool
}

// UnityProfile describes a Unity export as the probe reads it.
var UnityProfile = EngineProfile{
	Engine:           "Unity",
	PositionToMetres: big.NewRat(1, 1),
	StaminaAttribute: "PlayerStats.stamina",
	HealthAttribute:  "PlayerStats.health",
	ExportsLastTick:  true,
}

// UnrealProfile describes an Unreal export as the probe reads it. Unreal's
// default unit is the centimetre, so a position must be converted before it is
// compared with a metre-denominated expectation.
var UnrealProfile = EngineProfile{
	Engine:           "UnrealEngine",
	PositionToMetres: big.NewRat(1, 100),
	StaminaAttribute: "GAS.Attribute.Stamina",
	HealthAttribute:  "GAS.Attribute.Health",
	ExportsLastTick:  true,
}

// GodotProfile describes a Godot export as the probe reads it. Godot's 2D and 3D
// spaces are metre-based, so a position needs no conversion.
//
// The attribute names are the names the VS Bear Simulator uses for the same
// concepts (cognition/bear/typed_decision.gd and local_typed_state_encoder.gd
// carry stamina; the motion feedback carries health). They are recorded here so
// a finding can name the engine-side value it is about.
var GodotProfile = EngineProfile{
	Engine:           "Godot",
	PositionToMetres: big.NewRat(1, 1),
	StaminaAttribute: "BearTypedDecision.stamina",
	HealthAttribute:  "BearMotionFeedback.health",
	ExportsLastTick:  true,
}

// DecodeExport reads one export document and checks that it says what engine
// produced it.
func DecodeExport(data []byte, want EngineProfile) (Export, error) {
	var export Export
	if err := json.Unmarshal(data, &export); err != nil {
		return Export{}, fmt.Errorf("export is not JSON: %w", err)
	}
	if export.EngineID == "" {
		return Export{}, fmt.Errorf("export states no engineId")
	}
	if export.Engine != want.Engine {
		return Export{}, fmt.Errorf("export is from %q, this adapter decodes %q", export.Engine, want.Engine)
	}
	if export.Version == "" {
		return Export{}, fmt.Errorf("export %s states no version", export.EngineID)
	}
	return export, nil
}

// Finding is one statement about an export. It is a report, never a repair.
type Finding struct {
	// Code is stable across exports so a test can count and name findings.
	Code string
	// Subject is the export-side identity the finding is about.
	Subject string
	// Detail states what was read and what it implies.
	Detail string
	// EngineRead is true when the finding compares two engine-side readings;
	// false when the probe itself could not read what it needed.
	EngineRead bool
}

// Finding codes. They name the questions the DSL cannot decide, so a reader
// can tell a finding about the engine from a gap in TEI.
const (
	// FindingStaminaOutOfRange: the export held a stamina value outside the
	// interval the rule names. TEI's declaration cannot state the interval, so
	// the interval is written in the rule and the probe reports the value.
	FindingStaminaOutOfRange = "STAMINA_OUT_OF_RANGE"
	// FindingStaminaAbsent: the export holds no stamina value for an actor. The
	// rule answers the presence question; this finding says which actor.
	FindingStaminaAbsent = "STAMINA_ABSENT"
	// FindingUnknownEventKind: the export carries an event kind the DSL's
	// recorded enumeration does not list.
	FindingUnknownEventKind = "UNKNOWN_EVENT_KIND"
	// FindingEventOutsideScene: an event's tick falls outside every scene the
	// same export states. Ordering across scenes is not expressible in the DSL.
	FindingEventOutsideScene = "EVENT_OUTSIDE_SCENE"
	// FindingSceneSpanUnstated: a scene states no last tick, so an event's
	// position in it cannot be checked.
	FindingSceneSpanUnstated = "SCENE_SPAN_UNSTATED"
	// FindingPositionUnconvertible: the export's position unit cannot be
	// converted to metres by the profile.
	FindingPositionUnconvertible = "POSITION_UNCONVERTIBLE"
)

// SortFindings orders findings by code then subject, so two reads of the same
// data produce the same list. It is exported because a caller comparing
// findings across engines has to order them the way the probe does.
func SortFindings(findings []Finding) []Finding { return sortFindings(findings) }

// Decode findings are ordered by subject so two exports of the same content
// produce the same list.
func sortFindings(findings []Finding) []Finding {
	sort.SliceStable(findings, func(i, j int) bool {
		if findings[i].Code != findings[j].Code {
			return findings[i].Code < findings[j].Code
		}
		return findings[i].Subject < findings[j].Subject
	})
	return findings
}

// ActiveSceneAt returns the scene whose tick span holds the tick, and whether
// one does. A scene with no last tick is open-ended and reported separately.
func (e Export) ActiveSceneAt(tick int64) (Scene, bool) {
	for _, scene := range e.Scenes {
		if tick < scene.FirstTick {
			continue
		}
		if scene.LastTick != nil && tick > *scene.LastTick {
			continue
		}
		return scene, true
	}
	return Scene{}, false
}

// EventKindsOutsideEnumeration reports every event whose kind the recorded set
// does not list. It answers what the closed enumeration can answer, and nothing
// about whether the kind is legitimate upstream.
func (e Export) EventKindsOutsideEnumeration() []Finding {
	recorded := make(map[string]bool, len(KindEvent))
	for _, kind := range KindEvent {
		recorded[kind] = true
	}
	var findings []Finding
	for _, event := range e.Events {
		if recorded[event.Kind] {
			continue
		}
		findings = append(findings, Finding{
			Code:       FindingUnknownEventKind,
			Subject:    event.EventID,
			Detail:     fmt.Sprintf("event kind %q is not in the recorded enumeration; the set is a recorded set, not a closed universe", event.Kind),
			EngineRead: true,
		})
	}
	return sortFindings(findings)
}

// EventsOutsideScene reports events that fall in no scene of the same export.
func (e Export) EventsOutsideScene() []Finding {
	var findings []Finding
	for _, event := range e.Events {
		if _, ok := e.ActiveSceneAt(event.Tick); ok {
			continue
		}
		findings = append(findings, Finding{
			Code:       FindingEventOutsideScene,
			Subject:    event.EventID,
			Detail:     fmt.Sprintf("event at tick %d falls in no scene this export states", event.Tick),
			EngineRead: true,
		})
	}
	return sortFindings(findings)
}

// ScenesWithoutEnd reports scenes that state no last tick.
func (e Export) ScenesWithoutEnd() []Finding {
	var findings []Finding
	for _, scene := range e.Scenes {
		if scene.LastTick != nil {
			continue
		}
		findings = append(findings, Finding{
			Code:       FindingSceneSpanUnstated,
			Subject:    scene.SceneID,
			Detail:     "scene states no last tick; an event's place in it cannot be checked",
			EngineRead: true,
		})
	}
	return sortFindings(findings)
}

// StaminaReadings returns, per actor, the stamina value the export holds, and
// whether it holds one. The value is returned as text so a reader can compare
// it with what the engine wrote without a float round trip hiding a difference.
func (e Export) StaminaReadings() (map[string]*big.Rat, []Finding) {
	readings := make(map[string]*big.Rat, len(e.Snapshots))
	var findings []Finding
	for _, snapshot := range e.Snapshots {
		for _, actor := range snapshot.Actors {
			subject := snapshot.SnapshotID + "/" + actor.ActorID
			text := actor.StaminaRaw
			if text == "" && actor.Stamina != nil {
				text = formatFloat(*actor.Stamina)
			}
			if text == "" {
				findings = append(findings, Finding{
					Code:       FindingStaminaAbsent,
					Subject:    subject,
					Detail:     "export holds no stamina value; the presence rule answers this, this finding names the actor",
					EngineRead: true,
				})
				readings[subject] = nil
				continue
			}
			value, ok := new(big.Rat).SetString(text)
			if !ok {
				findings = append(findings, Finding{
					Code:       FindingPositionUnconvertible,
					Subject:    subject,
					Detail:     fmt.Sprintf("stamina %q is not an exact decimal", text),
					EngineRead: true,
				})
				readings[subject] = nil
				continue
			}
			readings[subject] = value
		}
	}
	return readings, sortFindings(findings)
}

// StaminaOutside reports actors whose stamina falls outside the closed
// interval [low, high]. The interval is the caller's, because TEI's declaration
// cannot state one; the rule that reads it decides the same interval.
func StaminaOutside(readings map[string]*big.Rat, low, high *big.Rat) []Finding {
	var findings []Finding
	for subject, value := range readings {
		if value == nil {
			continue
		}
		if value.Cmp(low) >= 0 && value.Cmp(high) <= 0 {
			continue
		}
		findings = append(findings, Finding{
			Code:       FindingStaminaOutOfRange,
			Subject:    subject,
			Detail:     fmt.Sprintf("stamina %s is outside [%s, %s]", value.RatString(), low.RatString(), high.RatString()),
			EngineRead: true,
		})
	}
	return sortFindings(findings)
}

// PositionsInMetres converts every actor position to metres. It reports the
// actors whose position the profile cannot convert rather than assuming a unit.
func (e Export) PositionsInMetres(profile EngineProfile) (map[string][2]*big.Rat, []Finding) {
	positions := make(map[string][2]*big.Rat, len(e.Snapshots))
	var findings []Finding
	for _, snapshot := range e.Snapshots {
		for _, actor := range snapshot.Actors {
			subject := snapshot.SnapshotID + "/" + actor.ActorID
			if profile.PositionToMetres == nil {
				findings = append(findings, Finding{
					Code:       FindingPositionUnconvertible,
					Subject:    subject,
					Detail:     fmt.Sprintf("%s profile states no position unit", profile.Engine),
					EngineRead: false,
				})
				continue
			}
			x := new(big.Rat).Mul(new(big.Rat).SetFloat64(actor.XMetres), profile.PositionToMetres)
			y := new(big.Rat).Mul(new(big.Rat).SetFloat64(actor.YMetres), profile.PositionToMetres)
			positions[subject] = [2]*big.Rat{x, y}
		}
	}
	return positions, sortFindings(findings)
}

// DistanceBetweenMetres returns the distance between two converted positions.
// It is a plain Euclidean distance in metres; the probe does not claim the
// engine's own collision or navigation distance is the same number.
func DistanceBetweenMetres(a, b [2]*big.Rat) *big.Rat {
	dx := new(big.Rat).Sub(a[0], b[0])
	dy := new(big.Rat).Sub(a[1], b[1])
	squared := new(big.Rat).Add(new(big.Rat).Mul(dx, dx), new(big.Rat).Mul(dy, dy))
	return new(big.Rat).SetFloat64(sqrtRat(squared))
}

// sqrtRat returns the square root of a non-negative rational as a float. A
// distance is compared with a tolerance, so the last bit is not claimed.
func sqrtRat(value *big.Rat) float64 {
	f, _ := value.Float64()
	if f <= 0 {
		return 0
	}
	return sqrtFloat(f)
}

func formatFloat(value float64) string {
	return strings.TrimSuffix(strings.TrimRight(fmt.Sprintf("%.10f", value), "0"), ".")
}
