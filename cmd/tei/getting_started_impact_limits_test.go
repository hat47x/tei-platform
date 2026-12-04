package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

// `impact` returns a projection whose own authorityLimits are emphatic about what it
// does NOT do: it is not a transitive closure, an edge is not an effect estimate, and
// it does not say what an edit would break. The guide's row listed only what the
// command returns, so a reader could take the edge list for an impact assessment.
//
// These expectations tie the guide's wording to the limits the command actually
// emits, so the two cannot drift.

// impactAuthorityLimits runs impact and returns its authorityLimits.
func impactAuthorityLimits(t *testing.T) []string {
	t.Helper()
	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{
		"impact", "-model", selfModelPath,
		"-subject-kind", "data", "-subject-id", "validationReport",
	}, &out)
	if err != nil {
		t.Fatalf("impact: %v", err)
	}
	if exit != 0 {
		t.Fatalf("impact exited %d: %s", exit, out.String())
	}
	var envelope struct {
		Result struct {
			AuthorityLimits []string `json:"authorityLimits"`
			NotCovered      []string `json:"notCovered"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode impact: %v", err)
	}
	if len(envelope.Result.AuthorityLimits) == 0 {
		t.Fatalf("impact wrote no authorityLimits")
	}
	return envelope.Result.AuthorityLimits
}

// The guide's impact row states the three limits the command declares.
func TestGettingStartedStatesTheImpactLimits(t *testing.T) {
	section := threeElementGuideSection(t, readGettingStarted(t))

	for _, need := range []struct {
		text string
		why  string
	}{
		{"推移閉包ではない", "the command declares impact-is-not-a-transitive-closure"},
		{"Effectの見積もりではなく", "the command declares an-edge-is-not-an-effect-estimate"},
		{"何を壊すか", "the command declares a-referenced-by-edge-does-not-say-what-the-edit-would-break"},
		{"`transitive-dependencies`", "the notCovered values must be named"},
		{"`runtime-consumers`", "the notCovered values must be named"},
	} {
		if !strings.Contains(section, need.text) {
			t.Errorf("the guide does not contain %q (%s)", need.text, need.why)
		}
	}
}

// And the limits the guide states are the ones the command emits, not invented ones.
func TestImpactLimitsInTheGuideMatchTheEmittedLimits(t *testing.T) {
	limits := impactAuthorityLimits(t)

	joined := strings.Join(limits, "\n")
	for _, must := range []string{
		"impact-is-not-a-transitive-closure",
		"an-edge-is-not-an-effect-estimate",
		"a-referenced-by-edge-does-not-say-what-the-edit-would-break",
	} {
		if !strings.Contains(joined, must) {
			t.Errorf("impact does not emit the limit %q that the guide describes; the guide's wording has no basis in the response", must)
		}
	}
}
