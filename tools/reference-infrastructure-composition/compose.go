package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// Refusal is a closed-code refusal. A caller can tell "the sheet is not
// readable" from "the sheet is readable but names something the tool does not
// support" by the code, and neither is silently turned into an empty plan.
type Refusal struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func (r *Refusal) Error() string { return r.Code + ": " + r.Message }

func refuse(code, format string, args ...any) *Refusal {
	return &Refusal{Code: code, Message: fmt.Sprintf(format, args...)}
}

var (
	componentKinds = []string{"service", "worker", "scheduler"}
	storeKinds     = []string{"relational", "object", "cache"}
	// costTiers is the closed vocabulary of declared billing models.
	costTiers       = []string{"usage-based", "capital", "reserved"}
	requirementCats = []string{"availability", "data-residency", "secret-storage", "throughput", "observability", "audit-retention", "backup", "latency", "security-compliance", "capacity", "cost-tier"}
)

// ParseSheet reads one sheet from pinned bytes. The declared schema identity is
// checked before anything else; a sheet whose schema is not the one this tool
// reads is refused, not guessed.
func ParseSheet(raw []byte) (Sheet, error) {
	// A saved JSON file may carry a UTF-8 byte-order mark. The pin still
	// covers the bytes as saved; only the decoding view drops the mark.
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	var sheet Sheet
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&sheet); err != nil {
		return Sheet{}, refuse("SHEET_UNREADABLE", "decode the NFR sheet: %v", err)
	}
	return sheet, nil
}

// ValidateSheet checks the local structure of one sheet. It does not compare
// the sheet to a target profile; that belongs to Compose.
func ValidateSheet(sheet Sheet) error {
	if sheet.Schema != SheetSchema {
		return refuse("SHEET_SCHEMA_UNKNOWN", "sheet schema is %q, want %q", sheet.Schema, SheetSchema)
	}
	if strings.TrimSpace(sheet.ID) == "" {
		return refuse("SHEET_ID_EMPTY", "sheet id is empty")
	}
	if len(sheet.Components) == 0 && len(sheet.Stores) == 0 {
		return refuse("SHEET_EMPTY", "sheet declares no component and no store")
	}
	seen := map[string]bool{}
	for _, c := range sheet.Components {
		if strings.TrimSpace(c.ID) == "" {
			return refuse("SHEET_COMPONENT_ID_EMPTY", "component id is empty")
		}
		if seen[c.ID] {
			return refuse("SHEET_DUPLICATE_ID", "component id %q appears more than once", c.ID)
		}
		seen[c.ID] = true
		if !contains(componentKinds, c.Kind) {
			return refuse("SHEET_COMPONENT_KIND_UNKNOWN", "component %s kind %q is not one of %v", c.ID, c.Kind, componentKinds)
		}
		if c.Instances < 0 {
			return refuse("SHEET_COMPONENT_INSTANCES_INVALID", "component %s declares a negative instance count", c.ID)
		}
	}
	seenStore := map[string]bool{}
	for _, s := range sheet.Stores {
		if strings.TrimSpace(s.ID) == "" {
			return refuse("SHEET_STORE_ID_EMPTY", "store id is empty")
		}
		if seen[s.ID] || seenStore[s.ID] {
			return refuse("SHEET_DUPLICATE_ID", "store id %q appears more than once", s.ID)
		}
		seenStore[s.ID] = true
		if !contains(storeKinds, s.Kind) {
			return refuse("SHEET_STORE_KIND_UNKNOWN", "store %s kind %q is not one of %v", s.ID, s.Kind, storeKinds)
		}
	}
	if len(sheet.Requirements) == 0 {
		return refuse("SHEET_REQUIREMENTS_EMPTY", "sheet declares no non-functional requirement")
	}
	requirementIDs := map[string]bool{}
	for _, r := range sheet.Requirements {
		if strings.TrimSpace(r.ID) == "" {
			return refuse("SHEET_REQUIREMENT_ID_EMPTY", "requirement id is empty")
		}
		if requirementIDs[r.ID] {
			return refuse("SHEET_DUPLICATE_ID", "requirement id %q appears more than once", r.ID)
		}
		requirementIDs[r.ID] = true
		if !contains(requirementCats, r.Category) {
			return refuse("SHEET_REQUIREMENT_CATEGORY_UNKNOWN", "requirement %s category %q is not one of %v", r.ID, r.Category, requirementCats)
		}
		if strings.TrimSpace(r.Statement) == "" {
			return refuse("SHEET_REQUIREMENT_STATEMENT_EMPTY", "requirement %s has no statement", r.ID)
		}
		if r.PreferredTier != "" {
			if r.Category != "cost-tier" {
				return refuse("SHEET_PREFERRED_TIER_NOT_COST", "requirement %s carries preferredTier outside the cost-tier category", r.ID)
			}
			if !contains(costTiers, r.PreferredTier) {
				return refuse("SHEET_COST_TIER_UNKNOWN", "requirement %s preferredTier %q is not one of %v", r.ID, r.PreferredTier, costTiers)
			}
		}
	}
	for _, c := range sheet.Components {
		for _, need := range c.Needs {
			if !requirementIDs[need] {
				return refuse("SHEET_NEED_UNKNOWN", "component %s needs unknown requirement %q", c.ID, need)
			}
		}
	}
	for _, s := range sheet.Stores {
		for _, need := range s.Needs {
			if !requirementIDs[need] {
				return refuse("SHEET_NEED_UNKNOWN", "store %s needs unknown requirement %q", s.ID, need)
			}
		}
	}
	if len(sheet.RequiredTargets) == 0 {
		return refuse("SHEET_REQUIRED_TARGETS_EMPTY", "sheet declares no required target; the tool does not choose one")
	}
	known := map[string]bool{}
	for _, p := range Profiles() {
		known[p.ID] = true
	}
	seenTarget := map[string]bool{}
	for _, t := range sheet.RequiredTargets {
		if !known[t] {
			return refuse("SHEET_TARGET_UNKNOWN", "required target %q is not one of the built-in profiles", t)
		}
		if seenTarget[t] {
			return refuse("SHEET_DUPLICATE_ID", "required target %q appears more than once", t)
		}
		seenTarget[t] = true
	}
	return nil
}

// Compose derives one deterministic plan from one pinned sheet. Compose does
// not look at an existing asset observation: composing from an observation is
// a separate step this slice does not implement, because the two authorities
// (requirement and observation) must not be merged silently.
func Compose(raw []byte, source SourcePin) (Plan, error) {
	sheet, err := ParseSheet(raw)
	if err != nil {
		return Plan{}, err
	}
	if err := ValidateSheet(sheet); err != nil {
		return Plan{}, err
	}
	plan := Plan{
		Schema:          PlanSchema,
		ID:              sheet.ID,
		Source:          source,
		Components:      sheet.Components,
		Stores:          sheet.Stores,
		Requirements:    sheet.Requirements,
		RequiredTargets: sheet.RequiredTargets,
		AuthorityLimits: AuthorityLimits,
	}
	for _, profile := range Profiles() {
		if !contains(sheet.RequiredTargets, profile.ID) {
			// A plan evaluates only the targets the caller required. Evaluation
			// of an unrequired target is work nobody asked for and would blur
			// "must run on" with "could be placed on".
			continue
		}
		plan.Targets = append(plan.Targets, EvaluateTarget(profile, sheet))
	}
	// Requirements a profile cannot answer are already in each target's
	// requirement verdicts. The plan-level Unresolved list records what the
	// plan itself could not decide. An unknown target is refused by
	// ValidateSheet rather than recorded here, so a typo cannot look like a
	// requirement the environment did not answer.
	plan.Summary = summarizePlan(plan)
	sort.SliceStable(plan.Unresolved, func(i, j int) bool { return plan.Unresolved[i].Code < plan.Unresolved[j].Code })
	return plan, nil
}

// summarizePlan counts the four-value answers across the evaluated targets.
// The counts are derived from Targets and are not an independent judgment.
func summarizePlan(plan Plan) PlanSummary {
	summary := PlanSummary{Targets: len(plan.Targets)}
	for _, target := range plan.Targets {
		for _, quality := range target.Qualities {
			switch quality.Verdict {
			case VerdictSatisfied:
				summary.Satisfied++
			case VerdictUnsatisfied:
				summary.Unsatisfied++
			case VerdictUnsupported:
				summary.Unsupported++
			default:
				summary.Unresolved++
			}
		}
	}
	return summary
}

// PlanFingerprint returns the digest of the plan's canonical JSON. A generation
// record repeats this value so a reader can tell which plan a file came from.
func PlanFingerprint(plan Plan) (string, error) {
	trimmed := plan
	// A fingerprint covers the meaning, not the anchor of the file it was read
	// from: two runs over the same bytes in another path are the same plan.
	trimmed.Source = SourcePin{}
	return digestJSON(trimmed)
}

func contains(list []string, want string) bool {
	for _, v := range list {
		if v == want {
			return true
		}
	}
	return false
}
