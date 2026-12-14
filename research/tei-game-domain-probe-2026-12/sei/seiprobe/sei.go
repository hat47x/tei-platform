// Package seiprobe is a read-only probe of the SEI inquiry records the
// personal-inquiry-continuity dogfood produces.
//
// This is the fourth genre in the game-domain probe series: unlike the game
// domain (actors and ticks), the writing domain (fragments and decisions) and
// the performance domain (aggregates and budgets), the inquiry domain records
// an evidence chain — an inquiry question, captured sources, and records that
// cite those sources.
//
// The fixture is a real dogfood record (actual_dogfood_quiet_infrastructure,
// 2026-09-14) from the sei-cognition repository's evaluation/personal-
// inquiry-decision directory. Its own schema field names the producer
// (sei.personal-inquiry-continuity-dogfood/v0) and its status field says
// "evaluation-only".
package seiprobe

import (
	"encoding/json"
	"fmt"
)

// RecordKinds is the closed set the producer's validator enforces
// (dogfood_core.py: RECORD_KINDS). The validator raises DogfoodStateError for
// anything outside it, so this is a closed set (OPEN_SET_POLICY option A).
var RecordKinds = []string{"observation", "unknown", "conflict", "hypothesis", "recommendation"}

// UnresolvedStatuses is the closed set of statuses an unknown/conflict record
// may carry (dogfood_core.py validator; default "open").
var UnresolvedStatuses = []string{"open", "resolved"}

// KindNeedsSources lists the record kinds that the producer's protocol expects
// to cite at least one source. The check itself lives in this probe: the DSL
// cannot express a relation's minimum cardinality.
var KindNeedsSources = []string{"observation", "hypothesis"}

// KindMayHaveStatus lists the record kinds that may carry an unresolved
// status. The kind-conditional requirement cannot be expressed in the DSL.
var KindMayHaveStatus = []string{"unknown", "conflict"}

// Inquiry is the structure the dogfood inquiry file holds.
type Inquiry struct {
	Schema  string `json:"schema"`
	Status  string `json:"status"`
	Inquiry struct {
		ID        string `json:"id"`
		Question  string `json:"question"`
		CreatedAt string `json:"created_at"`
	} `json:"inquiry"`
	Sources []Source `json:"sources"`
	Records []Record `json:"records"`
}

// Source is one captured document the records cite.
type Source struct {
	ID         string `json:"id"`
	Kind       string `json:"kind"`
	Locator    string `json:"locator"`
	Title      string `json:"title"`
	CapturedAt string `json:"captured_at"`
}

// Record is one observation/unknown/hypothesis/... citing sources.
type Record struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Summary    string   `json:"summary"`
	CapturedAt string   `json:"captured_at"`
	SourceRefs []string `json:"source_refs"`
	Status     string   `json:"status"`
}

// Decode reads one inquiry file.
func Decode(data []byte) (Inquiry, error) {
	var inquiry Inquiry
	if err := json.Unmarshal(data, &inquiry); err != nil {
		return Inquiry{}, fmt.Errorf("inquiry is not JSON: %w", err)
	}
	if inquiry.Schema == "" {
		return Inquiry{}, fmt.Errorf("inquiry states no schema")
	}
	return inquiry, nil
}

// Finding is one statement about the record set. It is a report, never a repair.
type Finding struct {
	Code    string
	Subject string
	Detail  string
}

// Finding codes.
const (
	FindingKindUnrecorded   = "RECORD_KIND_UNRECORDED"
	FindingSourceRefUnknown = "SOURCE_REF_UNKNOWN"
	FindingSourceRefMissing = "SOURCE_REF_MISSING"
	FindingStatusMissing    = "UNRESOLVED_STATUS_MISSING"
)

func contains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}

func kindNeedsSources(kind string) bool { return contains(KindNeedsSources, kind) }

func kindMayHaveStatus(kind string) bool { return contains(KindMayHaveStatus, kind) }

// CheckRecords walks every record and reports what the DSL cannot decide:
// kinds outside the producer's closed set, source refs that name no declared
// source, expected citations that are missing, and unresolved records whose
// status is missing. The checks that the DSL CAN decide (summary presence) are
// left to the declared rule.
func CheckRecords(inquiry Inquiry) []Finding {
	var findings []Finding
	declaredSources := map[string]bool{}
	for _, s := range inquiry.Sources {
		declaredSources[s.ID] = true
	}
	for _, r := range inquiry.Records {
		if !contains(RecordKinds, r.Kind) {
			findings = append(findings, Finding{
				Code:    FindingKindUnrecorded,
				Subject: r.ID,
				Detail:  fmt.Sprintf("kind %q is outside the producer's RECORD_KINDS", r.Kind),
			})
		}
		for _, ref := range r.SourceRefs {
			if !declaredSources[ref] {
				findings = append(findings, Finding{
					Code:    FindingSourceRefUnknown,
					Subject: r.ID,
					Detail:  fmt.Sprintf("source_ref %q names no declared source", ref),
				})
			}
		}
		if kindNeedsSources(r.Kind) && len(r.SourceRefs) == 0 {
			findings = append(findings, Finding{
				Code:    FindingSourceRefMissing,
				Subject: r.ID,
				Detail:  fmt.Sprintf("kind %q is expected to cite a source but cites none", r.Kind),
			})
		}
		if kindMayHaveStatus(r.Kind) && r.Status == "" {
			findings = append(findings, Finding{
				Code:    FindingStatusMissing,
				Subject: r.ID,
				Detail:  fmt.Sprintf("kind %q carries no unresolved status", r.Kind),
			})
		}
	}
	return sortFindings(findings)
}

func sortFindings(findings []Finding) []Finding {
	for i := 0; i < len(findings); i++ {
		for j := i + 1; j < len(findings); j++ {
			if findings[j].Code < findings[i].Code ||
				(findings[j].Code == findings[i].Code && findings[j].Subject < findings[i].Subject) {
				findings[i], findings[j] = findings[j], findings[i]
			}
		}
	}
	return findings
}
