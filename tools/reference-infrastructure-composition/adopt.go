package main

import (
	"cmp"
	"encoding/hex"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
)

// adoptionDraftSchema names the composition-side draft. It is not the
// `internal/adoption` contract: it carries no adoption decision, no plan and no
// requirement, only the category inventory read from existing assets.
const adoptionDraftSchema = "tei.infrastructure.adoption-draft/v0"

// adoptionNotDerived names what a draft does not decide. Every entry is a
// field-level non-claim, not a caveat in prose.
var adoptionNotDerived = []string{
	"requirements-not-derived",
	"placement-service-and-instances-not-derived",
	"asset-identity-configuration-relationships-currentness-not-compared",
	"draft-is-not-a-plan-or-acceptance",
	"existing-assets-are-not-modified",
}

// adoptionSource is one observation the draft read. The source pin is the
// digest of the asset file, not the observation file, so the draft never
// embeds a local path.
type adoptionSource struct {
	Format string `json:"format"`
	SHA256 string `json:"sha256,omitempty"`
	Assets int    `json:"assets"`
}

// adoptionCategory is one category and the candidate asset IDs under it. The
// category was written by the importer's mapping, not chosen by this draft.
type adoptionCategory struct {
	Category   string   `json:"category"`
	Candidates []string `json:"candidates"`
}

// adoptionDraft is the whole composition-side inventory. It deliberately has
// no requirements, no placements and no plan fingerprint: a draft is not a
// plan, and a plan is the only place requirements meet placements.
type adoptionDraft struct {
	Schema          string             `json:"schema"`
	Target          string             `json:"target"`
	Sources         []adoptionSource   `json:"sources"`
	Categories      []adoptionCategory `json:"categories"`
	UnresolvedCodes []string           `json:"unresolvedCodes,omitempty"`
	NotDerived      []string           `json:"notDerived"`
	AuthorityLimits []string           `json:"authorityLimits"`
}

// observationContentDigest compares the reported assets and unresolved diagnostics,
// not the original bytes, filesystem path, or authority of the observation.
// Preserve multiplicity and sort typed values before encoding; delimiter joining
// would allow different field tuples to produce the same hash input.
func observationContentDigest(observation Observation) (string, error) {
	assets := append([]Asset{}, observation.Assets...)
	sort.Slice(assets, func(i, j int) bool {
		a, b := assets[i], assets[j]
		return cmp.Or(cmp.Compare(a.ID, b.ID), cmp.Compare(a.Type, b.Type),
			cmp.Compare(a.Category, b.Category), cmp.Compare(a.Origin, b.Origin)) < 0
	})
	unresolved := append([]Unresolved{}, observation.Unresolved...)
	sort.Slice(unresolved, func(i, j int) bool {
		a, b := unresolved[i], unresolved[j]
		return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.Subject, b.Subject),
			cmp.Compare(a.Reason, b.Reason)) < 0
	})
	return digestJSON(struct {
		Assets     []Asset      `json:"assets"`
		Unresolved []Unresolved `json:"unresolved"`
	}{assets, unresolved})
}

// A well-formed source pin does not prove that the reported observation came
// from those source bytes. Adopt does not re-read the original asset file.
func validAdoptionSourceDigest(pin string) bool {
	raw, ok := strings.CutPrefix(pin, "sha256:")
	if !ok || len(raw) != 64 || raw != strings.ToLower(raw) {
		return false
	}
	_, err := hex.DecodeString(raw)
	return err == nil
}

// Adopt builds a draft from imported observations. It unions the categories the
// importers already mapped, keeps every candidate ID, and refuses an unknown
// target. It does not derive requirements, choose a placement service, infer
// counts, or compare identity/configuration/currentness.
func Adopt(observations []Observation, target string) (adoptionDraft, error) {
	knownTarget := false
	for _, profile := range Profiles() {
		if profile.ID == target {
			knownTarget = true
			break
		}
	}
	if !knownTarget {
		return adoptionDraft{}, refuse("ADOPT_TARGET_UNKNOWN", "target %q is not a declared target profile", target)
	}
	if len(observations) == 0 {
		return adoptionDraft{}, refuse("ADOPT_NO_OBSERVATION", "adopt needs at least one imported observation")
	}
	draft := adoptionDraft{
		Schema:          adoptionDraftSchema,
		Target:          target,
		NotDerived:      adoptionNotDerived,
		AuthorityLimits: AuthorityLimits,
	}
	type sourceKey struct{ format, sha string }
	seenSources := map[sourceKey]int{}
	seenContent := map[sourceKey]string{}
	candidatesByCategory := map[string]map[string]bool{}
	unresolvedCodes := map[string]bool{}
	for _, observation := range observations {
		if observation.Schema != ObservationSchema {
			return adoptionDraft{}, refuse("ADOPT_OBSERVATION_UNREADABLE", "observation schema is %q, want %q", observation.Schema, ObservationSchema)
		}
		if observation.Format == "" {
			return adoptionDraft{}, refuse("ADOPT_OBSERVATION_UNREADABLE", "observation has no format")
		}
		if !validAdoptionSourceDigest(observation.Source.SHA256) {
			return adoptionDraft{}, refuse("ADOPT_OBSERVATION_UNREADABLE", "observation has no valid source digest")
		}
		key := sourceKey{format: observation.Format, sha: observation.Source.SHA256}
		contentDigest, contentErr := observationContentDigest(observation)
		if contentErr != nil {
			return adoptionDraft{}, contentErr
		}
		if previous, seen := seenSources[key]; seen {
			if previous != len(observation.Assets) {
				return adoptionDraft{}, refuse("ADOPT_OBSERVATION_CONFLICTING_PIN",
					"observations with the same format and digest report different asset counts")
			}
			if seenContent[key] != contentDigest {
				return adoptionDraft{}, refuse("ADOPT_OBSERVATION_CONTENT_CONFLICT",
					"observations with the same format and digest report different asset content or unresolved diagnostics")
			}
		} else {
			seenSources[key] = len(observation.Assets)
			seenContent[key] = contentDigest
			draft.Sources = append(draft.Sources, adoptionSource{
				Format: observation.Format,
				SHA256: observation.Source.SHA256,
				Assets: len(observation.Assets),
			})
		}
		for _, asset := range observation.Assets {
			if asset.Category == "" {
				// An unmapped asset is a candidate for no category; its reason
				// stays in the importer's unresolved list.
				continue
			}
			if candidatesByCategory[asset.Category] == nil {
				candidatesByCategory[asset.Category] = map[string]bool{}
			}
			candidatesByCategory[asset.Category][asset.ID] = true
		}
		for _, unresolved := range observation.Unresolved {
			unresolvedCodes[unresolved.Code] = true
		}
	}
	for category, candidates := range candidatesByCategory {
		ids := make([]string, 0, len(candidates))
		for id := range candidates {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		draft.Categories = append(draft.Categories, adoptionCategory{Category: category, Candidates: ids})
	}
	sort.SliceStable(draft.Sources, func(i, j int) bool {
		if draft.Sources[i].Format != draft.Sources[j].Format {
			return draft.Sources[i].Format < draft.Sources[j].Format
		}
		return draft.Sources[i].SHA256 < draft.Sources[j].SHA256
	})
	sort.SliceStable(draft.Categories, func(i, j int) bool { return draft.Categories[i].Category < draft.Categories[j].Category })
	for code := range unresolvedCodes {
		draft.UnresolvedCodes = append(draft.UnresolvedCodes, code)
	}
	sort.Strings(draft.UnresolvedCodes)
	return draft, nil
}

// adoptionResult wraps the draft for the CLI envelope.
type adoptionResult struct {
	OutPath string        `json:"outPath,omitempty"`
	Draft   adoptionDraft `json:"draft"`
}

// observationFlags collects repeated -observation arguments.
type observationFlags []string

func (f *observationFlags) String() string { return strings.Join([]string(*f), ",") }

func (f *observationFlags) Set(value string) error {
	*f = append(*f, value)
	return nil
}

// runAdopt is the CLI entry for the composition-side draft.
func runAdopt(args []string) envelope {
	fs := flag.NewFlagSet("adopt", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	observationPaths := observationFlags{}
	fs.Var(&observationPaths, "observation", "path to an observation produced by import -out (repeatable)")
	target := fs.String("target", "", "target profile the draft is named for (aws, gcp or onprem)")
	outPath := fs.String("out", "", "write the draft here instead of stdout")
	if err := fs.Parse(args); err != nil {
		return failEnvelope("adopt", refuse("INVALID_ARGUMENT", "%v", err))
	}
	if *target == "" || len(observationPaths) == 0 {
		return failEnvelope("adopt", refuse("INVALID_ARGUMENT", "adopt needs -target and at least one -observation"))
	}
	observations := make([]Observation, 0, len(observationPaths))
	for _, path := range observationPaths {
		observation, err := readObservationFile(path)
		if err != nil {
			return failEnvelope("adopt", err)
		}
		observations = append(observations, observation)
	}
	draft, err := Adopt(observations, *target)
	if err != nil {
		return failEnvelope("adopt", err)
	}
	result := adoptionResult{OutPath: *outPath, Draft: draft}
	if *outPath != "" {
		raw, encodeErr := canonicalJSON(draft)
		if encodeErr != nil {
			return failEnvelope("adopt", refuse("ADOPT_ENCODE_FAILED", "%v", encodeErr))
		}
		if err := writeText(*outPath, string(raw)); err != nil {
			return failEnvelope("adopt", err)
		}
	}
	return envelope{SchemaVersion: cliSchemaVersion, OK: true, Command: "adopt", Result: result}
}

var _ = fmt.Sprintf
