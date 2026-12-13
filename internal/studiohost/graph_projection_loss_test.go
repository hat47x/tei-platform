package studiohost

import (
	"encoding/json"
	"testing"

	"tei/internal/graphview"
)

// The host's response is the half of the picture the Studio reads. It carries the
// projection and, when a layout was asked for, the placement — and both types have
// a Losses field. No test checked that a lossy pair actually ships its losses:
// "this figure cannot show these relations" is exactly what a consumer needs to
// display, so a response that dropped them would look like a complete picture.
//
// This test fixes the loss half of the host contract: a figure × layout mismatch
// ships the declared code, a faithful pair ships nothing, and the JSON a consumer
// parses carries the field.

// hostLossCodes is the closed set, written out here as the independent
// expectation: a code the host starts shipping that this list does not name is a
// vocabulary change a person must see.
func hostLossCodes() map[string]bool {
	return map[string]bool{
		"edge-not-drawable":        true,
		"second-parent":            true,
		"relation-not-in-matrix":   true,
		"self-edge":                true,
		"parallel-edge":            true,
		"unresolvable-edge":        true,
		"truncated":                true,
		"node-limit":               true,
		"back-edge":                true,
		"transition-without-event": true,
		"position-missing":         true,
		"time-missing":             true,
	}
}

// hostProjectionAnswer is the part of the response the JSON carries.
type hostProjectionAnswer struct {
	OK    bool `json:"ok"`
	Value *struct {
		Figure string `json:"figure"`
		Losses []struct {
			Code string `json:"code"`
			At   string `json:"at"`
		} `json:"losses"`
	} `json:"value"`
	Placement *struct {
		Layout string `json:"layout"`
		Losses []struct {
			Code string `json:"code"`
			At   string `json:"at"`
		} `json:"losses"`
	} `json:"placement"`
	Failure *struct {
		Code string `json:"code"`
	} `json:"failure"`
}

// hostAnswer projects one figure and layout through the host, serializes the
// response the consumer receives, and parses it back.
func hostAnswer(t *testing.T, host *ReadOnly, figure, layout string) hostProjectionAnswer {
	t.Helper()
	response := host.GraphProjection("workspace-1", figure, layout, 1200, 800)
	raw, err := json.Marshal(response)
	if err != nil {
		t.Fatalf("%s + %s: marshal the host response: %v", figure, layout, err)
	}
	var answer hostProjectionAnswer
	if err := json.Unmarshal(raw, &answer); err != nil {
		t.Fatalf("%s + %s: the host response is not JSON a consumer can read: %v\n%s", figure, layout, err, raw)
	}
	return answer
}

// TestTheHostShipsTheLossOfAMismatchedPair is the lossy half: the hierarchy figure
// drawn with grid cannot show the second-parent edges, and the response says so.
func TestTheHostShipsTheLossOfAMismatchedPair(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	closed := hostLossCodes()
	if len(closed) != 12 {
		t.Fatalf("the declared loss set has %d codes, want 12", len(closed))
	}

	lossy := hostAnswer(t, host, "hierarchy", "grid")
	if !lossy.OK || lossy.Failure != nil {
		t.Fatalf("the host refused a hierarchy+grid projection: %+v", lossy.Failure)
	}
	if lossy.Placement == nil {
		t.Fatal("a placed pair carries no placement")
	}
	// The mismatch is reported by the placement: the layout is the thing that
	// cannot draw the figure faithfully.
	if len(lossy.Placement.Losses) == 0 {
		t.Fatalf("hierarchy + grid shipped no placement loss; the pair is not faithful, so the consumer would see a complete picture")
	}
	seen := false
	for _, loss := range lossy.Placement.Losses {
		if !closed[loss.Code] {
			t.Fatalf("the host shipped an undeclared loss code %q", loss.Code)
		}
		if loss.At == "" {
			t.Fatalf("the host shipped loss %q naming nothing", loss.Code)
		}
		if loss.Code == string(graphview.LossEdgeNotDrawable) {
			seen = true
		}
	}
	if !seen {
		t.Fatalf("hierarchy + grid shipped %v, want edge-not-drawable among them", lossy.Placement.Losses)
	}
	// The projection's own losses are a different list (what the figure cannot
	// represent); whatever is there must also be a declared code.
	for _, loss := range lossy.Value.Losses {
		if !closed[loss.Code] {
			t.Fatalf("the projection shipped an undeclared loss code %q", loss.Code)
		}
	}
}

// TestTheHostShipsNoLossForAFaithfulPair is the other half: a pair the census
// records as faithful ships an empty loss list, so a consumer can read "nothing
// was lost" rather than "the field was not filled".
func TestTheHostShipsNoLossForAFaithfulPair(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	faithful := hostAnswer(t, host, "hierarchy", "layered")
	if !faithful.OK || faithful.Failure != nil {
		t.Fatalf("the host refused a hierarchy+layered projection: %+v", faithful.Failure)
	}
	if faithful.Placement == nil {
		t.Fatal("a placed pair carries no placement")
	}
	if len(faithful.Placement.Losses) != 0 {
		t.Fatalf("hierarchy + layered shipped placement losses %v although the pair is faithful",
			faithful.Placement.Losses)
	}
	if len(faithful.Value.Losses) != 0 {
		t.Fatalf("hierarchy + layered shipped projection losses %v although nothing was dropped",
			faithful.Value.Losses)
	}
}

// A network figure with table-like breadth has no mismatch penalty, so every layout
// is faithful for it: the host must ship no placement loss in any of the six.
func TestTheHostShipsNoLossForTheFiguresEveryLayoutDraws(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	// Only the layouts that place by themselves: geo and timeline are
	// declaration-driven, and the plain entry has no way to name a CRS or a
	// clock, so asking for them without declarations is refused (the declared
	// entry and its own test cover those).
	for _, layout := range []string{"grid", "layered", "radial", "sequence"} {
		layout := layout
		t.Run(layout, func(t *testing.T) {
			answer := hostAnswer(t, host, "network", layout)
			if !answer.OK || answer.Failure != nil {
				t.Fatalf("the host refused network+%s: %+v", layout, answer.Failure)
			}
			if answer.Placement == nil {
				t.Fatalf("network + %s carries no placement", layout)
			}
			if len(answer.Placement.Losses) != 0 {
				t.Fatalf("network + %s shipped placement losses %v although the network figure has no mismatch penalty",
					layout, answer.Placement.Losses)
			}
		})
	}
}
