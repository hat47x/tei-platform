package studiohost

import (
	"strings"
	"testing"
)

// The Studio can show one Workspace graph as a read-only figure. This file
// fixes what the projection carries on a Workspace built for the test, and
// that the renderer input the graph reference takes is derived from the same
// placement the host returns.
//
// The view is a candidate read-only rendering: it is not an acceptance, and
// the tests state that apart.

func TestStudioGraphProjectionProjectsTheWorkspaceGraph(t *testing.T) {
	root := studioDecisionWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.GraphProjection("workspace-1", "network", "", 0, 0)
	if response.Failure != nil {
		t.Fatalf("failure: %+v", response.Failure)
	}
	if !response.OK {
		t.Fatal("ok = false without a failure")
	}
	if response.Value == nil {
		t.Fatal("no projection was returned")
	}
	if response.Value.Figure != "network" {
		t.Fatalf("figure = %q, want network", response.Value.Figure)
	}
	// The decision workspace declares one data node, so the projection shows
	// at least it.
	if len(response.Value.Nodes) == 0 {
		t.Fatal("the projection shows no node")
	}
	// Without a layout no placement and no renderer input is invented.
	if response.Placement != nil || response.RendererInput != nil {
		t.Fatal("a placement was returned without a layout request")
	}
}

func TestStudioGraphProjectionPlacesAndDerivesTheRendererInput(t *testing.T) {
	root := studioDecisionWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.GraphProjection("workspace-1", "network", "grid", 400, 300)
	if response.Failure != nil {
		t.Fatalf("failure: %+v", response.Failure)
	}
	if response.Placement == nil || response.RendererInput == nil {
		t.Fatalf("placement or renderer input missing: %+v", response)
	}
	// Every point lands inside the canvas the caller named.
	for _, point := range response.Placement.Points {
		if point.X < 0 || point.X > 400 || point.Y < 0 || point.Y > 300 {
			t.Fatalf("point %+v is outside the canvas", point)
		}
	}
	// The renderer input mirrors the placement: one node per point, and the
	// ids are the projection's surface ids.
	if len(response.RendererInput.Nodes) != len(response.Placement.Points) {
		t.Fatalf("renderer input nodes = %d, points = %d",
			len(response.RendererInput.Nodes), len(response.Placement.Points))
	}
}

func TestStudioGraphProjectionRefusesUnknownFigureAndCanvaslessLayout(t *testing.T) {
	root := studioDecisionWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	t.Run("unknown figure", func(t *testing.T) {
		response := host.GraphProjection("workspace-1", "spiral", "", 0, 0)
		if response.OK || response.Failure == nil {
			t.Fatal("an unknown figure must be refused")
		}
		if response.Failure.Code != "INVALID_ARGUMENT" {
			t.Fatalf("code = %q, want INVALID_ARGUMENT", response.Failure.Code)
		}
		if !strings.Contains(response.Failure.Message, "network") {
			t.Fatalf("message %q does not name the closed set", response.Failure.Message)
		}
	})
	t.Run("layout without a canvas", func(t *testing.T) {
		response := host.GraphProjection("workspace-1", "network", "grid", 0, 0)
		if response.OK || response.Failure == nil {
			t.Fatal("a layout without a canvas must be refused")
		}
		if response.Failure.Code != "INVALID_ARGUMENT" {
			t.Fatalf("code = %q, want INVALID_ARGUMENT", response.Failure.Code)
		}
	})
	t.Run("workspace outside the allowlist", func(t *testing.T) {
		response := host.GraphProjection("other-workspace", "network", "", 0, 0)
		if response.OK || response.Failure == nil {
			t.Fatal("a workspace outside the allowlist must be refused")
		}
		if response.Failure.Code != "WORKSPACE_NOT_ALLOWED" {
			t.Fatalf("code = %q, want WORKSPACE_NOT_ALLOWED", response.Failure.Code)
		}
	})
}
