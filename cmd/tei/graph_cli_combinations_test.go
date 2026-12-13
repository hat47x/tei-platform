package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"tei/internal/graphview"
	"tei/internal/operations"
)

// The 54-combination test in this package places the combinations by calling the
// package directly. The CLI is a layer above that: it parses flags, reads the
// declarations file, lays the graph, and writes one JSON envelope. A typo in a
// figure or layout name, a flag that is accepted but dropped, or an envelope that
// loses its losses would all pass the package-level test and fail here.
//
// This test runs every figure × layout through the command and checks the
// envelope: exit 0, a placement with points, and losses whose codes are all in
// the declared twelve.

// cliLossCodes is the closed set written out here, as the independent
// expectation: a code the command starts emitting that this list does not name is
// a vocabulary change a person must see.
func cliLossCodes() map[string]bool {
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

// cliDeclarations writes one declarations file covering every subject of the
// projection: a grid of positions and instants, so the declaration-driven layouts
// have something to place.
func cliDeclarations(t *testing.T, workspace string, figure graphview.Figure) string {
	t.Helper()
	projection, _, err := operations.ProjectWorkspaceGraphInScope(workspace, figure, "default")
	if err != nil {
		t.Fatalf("%s: project for the declarations: %v", figure, err)
	}
	var document struct {
		CRS       string `json:"crs"`
		AxisOrder string `json:"axisOrder"`
		Clock     string `json:"clock"`
		Positions []struct {
			Scope string  `json:"scope"`
			Kind  string  `json:"kind"`
			ID    string  `json:"id"`
			X     float64 `json:"x"`
			Y     float64 `json:"y"`
		} `json:"positions"`
		Instants []struct {
			Scope string  `json:"scope"`
			Kind  string  `json:"kind"`
			ID    string  `json:"id"`
			At    float64 `json:"at"`
		} `json:"instants"`
	}
	document.CRS = "EPSG:4326"
	document.AxisOrder = graphview.AxisOrderLatLon
	document.Clock = "unix-seconds-utc"
	for index, node := range projection.Nodes {
		document.Positions = append(document.Positions, struct {
			Scope string  `json:"scope"`
			Kind  string  `json:"kind"`
			ID    string  `json:"id"`
			X     float64 `json:"x"`
			Y     float64 `json:"y"`
		}{node.Key.Scope, node.Key.Subject.Kind, node.Key.Subject.ID, float64(index), float64(index % 10)})
		document.Instants = append(document.Instants, struct {
			Scope string  `json:"scope"`
			Kind  string  `json:"kind"`
			ID    string  `json:"id"`
			At    float64 `json:"at"`
		}{node.Key.Scope, node.Key.Subject.Kind, node.Key.Subject.ID, float64(index * 10)})
	}
	raw, err := json.MarshalIndent(document, "", "  ")
	if err != nil {
		t.Fatalf("%s: marshal the declarations: %v", figure, err)
	}
	path := filepath.Join(t.TempDir(), "declarations.json")
	if err := os.WriteFile(path, append(raw, '\n'), 0o600); err != nil {
		t.Fatalf("%s: write the declarations: %v", figure, err)
	}
	return path
}

// TestTheCommandAnswersEveryFigureAndLayout runs the 54 combinations through the
// command and checks the envelope.
func TestTheCommandAnswersEveryFigureAndLayout(t *testing.T) {
	closed := cliLossCodes()
	if len(closed) != 12 {
		t.Fatalf("the declared loss set has %d codes, want 12", len(closed))
	}
	const workspace = graphTestWorkspace
	for _, figure := range graphview.Figures {
		// The declarations file is written for every figure: the command refuses a
		// geo or timeline layout without one for ANY figure, not only for the map
		// and time-series ones. One file per figure covers both of its
		// declaration-driven layouts.
		declarationsPath := cliDeclarations(t, workspace, figure)
		figure := figure
		for _, layout := range graphview.Layouts {
			layout := layout
			t.Run(string(figure)+"/"+layout, func(t *testing.T) {
				var out bytes.Buffer
				code, err := graphCommand(&out, graphArgs{
					Workspace:        workspace,
					Figure:           string(figure),
					Layout:           layout,
					Width:            1200,
					Height:           800,
					Padding:          40,
					Scope:            "default",
					DeclarationsPath: declarationsPath,
				})
				if err != nil {
					t.Fatalf("%s + %s: the command returned a process error: %v", figure, layout, err)
				}
				if code != 0 {
					t.Fatalf("%s + %s: exit code = %d, want 0; envelope:\n%s", figure, layout, code, out.String())
				}
				// The envelope is the contract a consumer reads: it must be JSON, it
				// must carry the projection and the placement, and the losses must be
				// declared codes.
				var envelope struct {
					SchemaVersion string `json:"schemaVersion"`
					OK            bool   `json:"ok"`
					Result        *struct {
						Scope                 string               `json:"scope"`
						Projection            graphview.Projection `json:"projection"`
						Placement             *graphview.Placement `json:"placement"`
						DeclarationsUnmatched []string             `json:"declarationsUnmatched"`
					} `json:"result"`
				}
				raw := out.Bytes()
				if err := json.Unmarshal(raw, &envelope); err != nil {
					t.Fatalf("%s + %s: the command did not write JSON: %v\n%s", figure, layout, err, out.String())
				}
				if !envelope.OK {
					t.Fatalf("%s + %s: the envelope is not ok:\n%s", figure, layout, out.String())
				}
				if envelope.Result == nil || envelope.Result.Placement == nil {
					t.Fatalf("%s + %s: the envelope carries no placement:\n%s", figure, layout, out.String())
				}
				if len(envelope.Result.Placement.Points) == 0 {
					t.Fatalf("%s + %s: the placement carries no points", figure, layout)
				}
				for _, loss := range envelope.Result.Placement.Losses {
					if !closed[string(loss.Code)] {
						t.Fatalf("%s + %s: the command reported an undeclared loss code %q",
							figure, layout, loss.Code)
					}
				}
				for _, loss := range envelope.Result.Projection.Losses {
					if !closed[string(loss.Code)] {
						t.Fatalf("%s + %s: the projection reported an undeclared loss code %q",
							figure, layout, loss.Code)
					}
				}
				// Every subject is either placed or named by a placement loss: the
				// command may not drop one silently either.
				placed := map[string]bool{}
				for _, point := range envelope.Result.Placement.Points {
					placed[point.ID] = true
				}
				named := map[string]bool{}
				for _, loss := range envelope.Result.Placement.Losses {
					named[loss.At] = true
				}
				for _, node := range envelope.Result.Projection.Nodes {
					if placed[node.ID] || named[node.ID] {
						continue
					}
					t.Fatalf("%s + %s: subject %q has neither a point nor a loss in the command's answer",
						figure, layout, node.ID)
				}
				// The declaration-driven layouts were given every subject, so the
				// command must report no unmatched declaration for them.
				if layout == "geo" || layout == "timeline" {
					if len(envelope.Result.DeclarationsUnmatched) != 0 {
						t.Fatalf("%s + %s: the command named unmatched declarations: %v",
							figure, layout, envelope.Result.DeclarationsUnmatched)
					}
				}
			})
		}
	}
}
