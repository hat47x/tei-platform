//go:build !tei_order_only && !tei_repair_only

package main

import (
	"encoding/json"
	"os"
	"testing"
)

// The workload record feeds #2018's comparison, so a field that claims a
// remedy must say whether the remedy exists and where. A record that lists
// obstacles without that distinction would read as a product that already
// works unattended, which is exactly what the guides do not establish.
//
// The expectations are written from what a reader of the record needs: every
// obstacle names its stage and symptom, its status is one of the three the
// record defines, and a fixed obstacle names its fix. The check does not
// verify the fixes themselves; the suites that do are named beside them.
func TestTheMeasuredObstaclesSayWhetherEachWasFixed(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/destination-order-change/workload.json")
	if err != nil {
		t.Fatalf("read the workload record: %v", err)
	}
	var record struct {
		MeasuredObstacles struct {
			Scope     string `json:"scope"`
			Date      string `json:"date"`
			Obstacles []struct {
				Stage         string `json:"stage"`
				Symptom       string `json:"symptom"`
				FirstUserRisk string `json:"firstUserRisk"`
				Remedy        string `json:"remedy"`
				Status        string `json:"status"`
				Fix           string `json:"fix"`
			} `json:"obstacles"`
			NotCovered []string `json:"notCovered"`
		} `json:"measuredObstacles"`
	}
	if err := json.Unmarshal(raw, &record); err != nil {
		t.Fatalf("decode the workload record: %v", err)
	}
	section := record.MeasuredObstacles
	if len(section.Obstacles) == 0 {
		t.Fatal("the record names no measured obstacle")
	}
	if section.Scope == "" || section.Date == "" {
		t.Fatalf("the measured obstacles do not say what they measure or when: %+v", section)
	}
	// The three statuses are the whole vocabulary. "fixed" is the only one that
	// claims the trial passes now, so it is the only one that must name its fix.
	allowed := map[string]bool{"fixed": true, "documented-caveat": true, "open": true}
	fixed := 0
	for i, obstacle := range section.Obstacles {
		for name, value := range map[string]string{
			"stage": obstacle.Stage, "symptom": obstacle.Symptom,
			"firstUserRisk": obstacle.FirstUserRisk, "remedy": obstacle.Remedy,
		} {
			if value == "" {
				t.Fatalf("obstacle %d does not state %s", i+1, name)
			}
		}
		if !allowed[obstacle.Status] {
			t.Fatalf("obstacle %d has status %q, want one of fixed, documented-caveat, open", i+1, obstacle.Status)
		}
		if obstacle.Status == "fixed" {
			fixed++
			if obstacle.Fix == "" {
				t.Fatalf("obstacle %d is marked fixed but names no fix", i+1)
			}
		}
	}
	if fixed == 0 {
		t.Fatal("no obstacle is marked fixed; the record would not say what this trial changed")
	}
	// What the record does not cover must stay stated: a measurement that
	// silently omits its gaps can be read as covering them.
	if len(section.NotCovered) == 0 {
		t.Fatal("the record does not state what the measured obstacles leave out")
	}
}
