package main

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// The shipped fixtures declare crossReferences. cross-reference does not read those
// declarations (it derives the four arrays from Function.Operations,
// Activities.FunctionIDs and DataElement.Relations; see #6472), so the fixture stays
// truthful only because every declared edge happens to be derivable too. This
// expectation checks that: a fixture edit that declares an edge the derivation cannot
// reach would make the fixture describe a mapping the command never shows.
//
// The declared-vs-projected mismatch itself is pinned in
// cli_three_element_crossref_limit_test.go with a hand-built probe.

// declaredEdgesAppearInProjection reports the declared edges of one fixture that the
// cross-reference projection does not emit.
func declaredEdgesAppearInProjection(t *testing.T, fixture string) []string {
	t.Helper()

	raw, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatalf("read %s: %v", fixture, err)
	}

	var out bytes.Buffer
	exit, err := runThreeElementCommand([]string{"cross-reference", "-model", fixture}, &out)
	if err != nil {
		t.Fatalf("cross-reference %s: %v", fixture, err)
	}
	if exit != 0 {
		t.Fatalf("cross-reference %s exited %d", fixture, exit)
	}

	var envelope struct {
		Result struct {
			BusinessFunction []struct {
				BusinessID string `json:"businessId"`
				FunctionID string `json:"functionId"`
			} `json:"businessFunction"`
			FunctionData []struct {
				FunctionID string `json:"functionId"`
				DataID     string `json:"dataId"`
			} `json:"functionData"`
			DataData []struct {
				SourceID string `json:"sourceId"`
				TargetID string `json:"targetId"`
			} `json:"dataData"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("decode cross-reference: %v", err)
	}

	type pair struct{ from, to string }
	businessToFunction := map[pair]bool{}
	for _, entry := range envelope.Result.BusinessFunction {
		businessToFunction[pair{entry.BusinessID, entry.FunctionID}] = true
	}
	functionToData := map[pair]bool{}
	for _, entry := range envelope.Result.FunctionData {
		functionToData[pair{entry.FunctionID, entry.DataID}] = true
	}
	dataToData := map[pair]bool{}
	for _, entry := range envelope.Result.DataData {
		dataToData[pair{entry.SourceID, entry.TargetID}] = true
	}

	var model struct {
		CrossReferences []struct {
			ID     string `json:"id"`
			Kind   string `json:"kind"`
			FromID string `json:"fromId"`
			ToID   string `json:"toId"`
		} `json:"crossReferences"`
	}
	if err := json.Unmarshal(raw, &model); err != nil {
		t.Fatalf("decode %s: %v", fixture, err)
	}

	var missing []string
	for _, reference := range model.CrossReferences {
		edge := pair{reference.FromID, reference.ToID}
		switch reference.Kind {
		case "business-to-function":
			if !businessToFunction[edge] {
				missing = append(missing, reference.ID)
			}
		case "function-to-data":
			if !functionToData[edge] {
				missing = append(missing, reference.ID)
			}
		case "data-to-data":
			if !dataToData[edge] {
				missing = append(missing, reference.ID)
			}
		case "business-to-data":
			// Not derived directly: business→data goes through a function chain.
			// The fixture declares none, so the edge must not appear here silently.
			missing = append(missing, reference.ID+" (business-to-data is not derived from declarations)")
		}
	}
	return missing
}

// Both shipped fixtures declare only edges the cross-reference projection emits.
func TestShippedFixturesDeclareOnlyProjectedCrossReferences(t *testing.T) {
	for _, name := range []string{
		"../../testdata/three-element/order-system/model.json",
		"../../testdata/three-element/tei-self-model/model.json",
	} {
		missing := declaredEdgesAppearInProjection(t, name)
		if len(missing) > 0 {
			t.Errorf("%s declares cross-references the projection does not emit: %v", name, missing)
		}
	}
}
