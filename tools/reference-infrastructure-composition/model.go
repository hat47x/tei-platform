// Command tei-infrastructure-composition is a reference slice for composing
// application and infrastructure placement from non-functional requirements.
//
// It is a reference implementation, not a product runtime. It turns one pinned
// NFR sheet into one deterministic composition plan, draws that plan as
// diagrams, generates target-native artifacts for an explicitly selected
// target and generator, and reads existing infrastructure assets back into an
// observation that states what it did not derive. No step promotes an
// observation, a successful generation, or a placement verdict into accepted
// meaning, measured quality, or execution authority.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Schema identities. A consumer that wants a schema check compares these
// strings; the tool never upgrades one identity silently into another.
const (
	SheetSchema       = "tei.infrastructure.nfr-sheet/v0"
	PlanSchema        = "tei.infrastructure.composition-plan/v0"
	ObservationSchema = "tei.infrastructure.asset-observation/v0"
	RecordSchema      = "tei.infrastructure.generation-record/v0"
)

// Verdict is the closed four-value vocabulary a composition step returns for
// one requirement on one target. It matches the placement vocabulary the
// product design proposes: satisfied, unsatisfied, unsupported, unresolved.
type Verdict string

const (
	// VerdictSatisfied means the target profile declares a placement mechanism
	// for the requirement. It never means the mechanism was measured or that
	// the requirement would be met in operation.
	VerdictSatisfied Verdict = "satisfied"
	// VerdictUnsatisfied means the target profile declares a mechanism but
	// the requirement is beyond the profile's declared limit.
	VerdictUnsatisfied Verdict = "unsatisfied"
	// VerdictUnsupported means the profile has no place for the requirement at
	// all.
	VerdictUnsupported Verdict = "unsupported"
	// VerdictUnresolved means the sheet did not supply enough for a decision,
	// or the profile could not be read. The tool does not guess.
	VerdictUnresolved Verdict = "unresolved"
)

// VerdictRank orders verdicts worst-first for a per-target summary. A smaller
// rank is a stronger refusal, so the worst verdict wins.
func VerdictRank(v Verdict) int {
	switch v {
	case VerdictUnsatisfied:
		return 0
	case VerdictUnsupported:
		return 1
	case VerdictUnresolved:
		return 2
	case VerdictSatisfied:
		return 3
	default:
		return 4
	}
}

// Sheet is one non-functional requirement sheet: the pinned input of one
// composition. It is deliberately small. A sheet that names a requirement kind
// the tool does not know is refused rather than silently dropped.
type Sheet struct {
	Schema       string        `json:"schema"`
	ID           string        `json:"id"`
	Title        string        `json:"title,omitempty"`
	Components   []Component   `json:"components"`
	Stores       []Store       `json:"stores"`
	Requirements []Requirement `json:"requirements"`
	// RequiredTargets lists the targets a caller says the case must run on.
	// The tool evaluates every required target; it does not pick one.
	RequiredTargets []string `json:"requiredTargets"`
}

// Component is one application workload unit.
type Component struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"` // service | worker | scheduler
	Instances int      `json:"instances"`
	Needs     []string `json:"needs,omitempty"` // requirement IDs this component depends on
}

// Store is one persistent or cache store the application uses.
type Store struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"` // relational | object | cache
	Engine string   `json:"engine,omitempty"`
	Needs  []string `json:"needs,omitempty"`
}

// Requirement is one non-functional requirement as a category plus a stated
// value. Categories are a closed set: availability, data-residency,
// secret-storage, throughput. A caller that needs another category must add it
// in code and tests together, not by writing an unknown string.
type Requirement struct {
	ID        string `json:"id"`
	Category  string `json:"category"`
	Statement string `json:"statement"`
	// PreferredTier is the structured cost-tier target. It is read only for
	// the cost-tier category; a prose statement is not parsed into a tier.
	PreferredTier string `json:"preferredTier,omitempty"`
}

// Plan is one deterministic composition derived from one sheet. It holds the
// target verdicts and placements; it does not hold any authority.
type Plan struct {
	Schema          string          `json:"schema"`
	ID              string          `json:"id"`
	Source          SourcePin       `json:"source"`
	Components      []Component     `json:"components,omitempty"`
	Stores          []Store         `json:"stores,omitempty"`
	Requirements    []Requirement   `json:"requirements"`
	RequiredTargets []string        `json:"requiredTargets"`
	Targets         []TargetVerdict `json:"targets"`
	// Summary counts the answers in Targets so a consumer does not have to
	// walk them to answer "how many requirements are satisfied?". It is a
	// count of the same four-value answers, not a score or a quality judgment.
	Summary PlanSummary `json:"summary"`
	// Unresolved names everything the plan could not decide. It is a field,
	// not prose, so a consumer can count it.
	Unresolved []Unresolved `json:"unresolved"`
	// AuthorityLimits states what this plan is not. It is repeated in every
	// public output so a reader cannot read a placement as a measurement.
	AuthorityLimits []string `json:"authorityLimits"`
}

// PlanSummary counts the requirement answers across the evaluated targets.
type PlanSummary struct {
	Targets     int `json:"targets"`
	Satisfied   int `json:"satisfied"`
	Unsatisfied int `json:"unsatisfied"`
	Unsupported int `json:"unsupported"`
	Unresolved  int `json:"unresolved"`
}

// SourcePin names the bytes a plan was derived from.
type SourcePin struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// TargetVerdict is the plan's evaluation of one target.
type TargetVerdict struct {
	Target     string           `json:"target"`
	Verdict    Verdict          `json:"verdict"`
	Qualities  []QualityVerdict `json:"requirements"`
	Placements []Placement      `json:"placements"`
	Reasons    []string         `json:"reasons,omitempty"`
}

// QualityVerdict is one requirement's answer on one target.
type QualityVerdict struct {
	ID        string  `json:"id"`
	Category  string  `json:"category"`
	Statement string  `json:"statement"`
	Verdict   Verdict `json:"verdict"`
	Mechanism string  `json:"mechanism,omitempty"`
	Basis     string  `json:"basis,omitempty"`
	Measured  bool    `json:"measured"`
	Reason    string  `json:"reason,omitempty"`
}

// Placement is one component or store placed on one target service. It names
// the mechanism, never the concrete cloud resource instance.
type Placement struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"` // component | store
	Service   string   `json:"service"`
	Instances int      `json:"instances,omitempty"`
	Notes     []string `json:"notes,omitempty"`
}

// Unresolved is one thing the plan could not decide, with a closed code.
type Unresolved struct {
	Code    string `json:"code"`
	Subject string `json:"subject"`
	Reason  string `json:"reason"`
}

// Observation is what an importer read from an existing infrastructure asset
// file. It never becomes accepted meaning, a plan input, or satisfaction.
type Observation struct {
	Schema          string       `json:"schema"`
	Format          string       `json:"format"`
	Source          SourcePin    `json:"source"`
	Assets          []Asset      `json:"assets"`
	Unresolved      []Unresolved `json:"unresolved"`
	AuthorityLimits []string     `json:"authorityLimits"`
}

// Asset is one infrastructure asset read from an existing file. Only a mapped
// subset carries a Category; an unmapped asset keeps its raw type and stays in
// the Unresolved list as well.
type Asset struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Category string `json:"category,omitempty"` // compute | relational | object | network | secret
	Origin   string `json:"origin"`             // cf.native type name or terraform resource type
}

// Record is the record of one generation: what it read and what it wrote.
type Record struct {
	Schema          string       `json:"schema"`
	PlanFingerprint string       `json:"planFingerprint"`
	Target          string       `json:"target"`
	TargetVerdict   Verdict      `json:"targetVerdict"`
	Generator       string       `json:"generator"`
	Files           []RecordFile `json:"files"`
	// Warnings are facts the generation recorded without refusing: today the
	// unresolved requirement verdicts of the target.
	Warnings        []string `json:"warnings,omitempty"`
	NotEstablished  []string `json:"notEstablished"`
	AuthorityLimits []string `json:"authorityLimits"`
}

// RecordFile is one generated file with its digest.
type RecordFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// AuthorityLimits is the fixed list every public output repeats. The list is
// deliberately about what the tool cannot claim, because a reader is more
// likely to over-read a generated file than an empty one.
var AuthorityLimits = []string{
	"placement-mechanism-is-not-measured-quality",
	"generation-is-not-build-or-deploy",
	"import-is-not-authority-transfer",
	"no-current-grant-or-runtime-authority",
	"no-accepted-meaning",
	"existing-assets-are-not-modified",
}

// digestBytes returns the sha256 of the given bytes with the repository's
// "sha256:" prefix.
func digestBytes(data []byte) string {
	sum := sha256.Sum256(data)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// canonicalJSON marshals one value through encoding/json. The tool's types are
// structs with no maps, so marshalling is deterministic and the digest is a
// stable function of the values, not of the field order a writer happened to
// use.
func canonicalJSON(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}

// digestJSON returns the digest of a value's canonical JSON.
func digestJSON(v any) (string, error) {
	b, err := canonicalJSON(v)
	if err != nil {
		return "", err
	}
	return digestBytes(b), nil
}

// readSource reads one local file and returns its bytes and pin. The pin is
// the identity a plan may repeat later.
func readSource(path string) ([]byte, SourcePin, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, SourcePin{}, fmt.Errorf("resolve %s: %w", path, err)
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return nil, SourcePin{}, fmt.Errorf("read %s: %w", path, err)
	}
	return raw, SourcePin{Path: filepath.ToSlash(abs), SHA256: digestBytes(raw)}, nil
}
