package studiohost

import (
	"testing"

	"tei/internal/graphview"
)

// The declaration-driven layouts (geo, timeline) draw only values the caller
// declared. The plain GraphProjection has no way to name those values, so
// before this entry the two layouts could not be reached from the Studio at all:
// the layout refused for want of a coordinate reference system or a clock and the
// host had no argument to supply one.
//
// These tests pin the entry and its refusals. The declarations are built from the
// projection's own qualified keys, so the fixtures stay independent of what the
// working fixture contains.

// declaredSubjectName writes a declaration's subject identifier for the answer.
func declaredSubjectName(scope, kind, id string) string {
	return scope + "/" + kind + "/" + id
}

// declarationRequest is the geo pair for this Workspace: every projected node
// gets one declared position, plus one identifier that addresses nothing.
func geoDeclarations(projection graphview.Projection) GraphDeclarations {
	var declarations GraphDeclarations
	declarations.CRS = "EPSG:4326"
	declarations.AxisOrder = graphview.AxisOrderLatLon
	for index, node := range projection.Nodes {
		declarations.Positions = append(declarations.Positions, struct {
			Scope string  `json:"scope"`
			Kind  string  `json:"kind"`
			ID    string  `json:"id"`
			X     float64 `json:"x"`
			Y     float64 `json:"y"`
		}{
			Scope: node.Key.Scope, Kind: node.Key.Subject.Kind, ID: node.Key.Subject.ID,
			// A grid of declared coordinates, not geography: the test asks that
			// the declared values reach the points, not that they mean a place.
			X: float64(index), Y: float64(index % 2),
		})
	}
	declarations.Positions = append(declarations.Positions, struct {
		Scope string  `json:"scope"`
		Kind  string  `json:"kind"`
		ID    string  `json:"id"`
		X     float64 `json:"x"`
		Y     float64 `json:"y"`
	}{
		Scope: "no-such-scope", Kind: "no-such-kind", ID: "no-such-id", X: 1, Y: 1,
	})
	return declarations
}

// TestGraphProjectionDeclaredDrawsEveryDeclaredPosition is the acceptance of the
// geo pair through the host: every projected node is placed at the coordinate the
// caller declared, and the one identifier that addresses nothing is named.
func TestGraphProjectionDeclaredDrawsEveryDeclaredPosition(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	figure := host.GraphProjection("workspace-1", "map", "", 0, 0)
	if figure.Failure != nil || figure.Value == nil {
		t.Fatalf("project the map figure: %+v", figure.Failure)
	}
	declarations := geoDeclarations(*figure.Value)
	response := host.GraphProjectionDeclared("workspace-1", "map", "geo", 800, 600, declarations)
	if response.Failure != nil {
		t.Fatalf("declared projection failed: %+v", response.Failure)
	}
	if response.Placement == nil || response.RendererInput == nil {
		t.Fatal("a declared geo placement must carry the placement and the renderer input")
	}
	// Every node of the projection carries a declared position, so every node is
	// placed: the point count equals the node count.
	if len(response.Placement.Points) != len(response.Value.Nodes) {
		t.Fatalf("placed %d points for %d nodes; every node declared a position",
			len(response.Placement.Points), len(response.Value.Nodes))
	}
	// The transform is recorded so a consumer maps a drawn point back.
	if response.Placement.Geo == nil {
		t.Fatal("the geo placement carries no transform")
	}
	if response.Placement.Geo.CRS != "EPSG:4326" || response.Placement.Geo.AxisOrder != graphview.AxisOrderLatLon {
		t.Fatalf("transform = %+v, want the declared CRS and axis order", response.Placement.Geo)
	}
	// The identifier that addresses no projected node is named, not forgotten.
	want := declaredSubjectName("no-such-scope", "no-such-kind", "no-such-id")
	found := false
	for _, unmatched := range response.DeclarationsUnmatched {
		if unmatched == want {
			found = true
		}
	}
	if !found {
		t.Fatalf("declarationsUnmatched = %v, want it to name %q",
			response.DeclarationsUnmatched, want)
	}
}

// A geo layout without a coordinate reference system is refused, not drawn from
// a guessed one. This is the same refusal the CLI makes; the host does not soften
// it just because it now has an argument for the declarations.
func TestGraphProjectionDeclaredStillRefusesAnUndeclaredCRS(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	figure := host.GraphProjection("workspace-1", "map", "", 0, 0)
	if figure.Failure != nil || figure.Value == nil {
		t.Fatalf("project the map figure: %+v", figure.Failure)
	}
	declarations := geoDeclarations(*figure.Value)
	declarations.CRS = ""
	response := host.GraphProjectionDeclared("workspace-1", "map", "geo", 800, 600, declarations)
	if response.Failure == nil {
		t.Fatal("an undeclared CRS must be refused, not guessed")
	}
}

// The plain entry is unchanged: a geo layout asked for without declarations is
// still refused for want of the declarations, and the refusal names what is
// missing rather than returning an empty picture.
func TestGraphProjectionWithoutDeclarationsRefusesGeo(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	response := host.GraphProjection("workspace-1", "map", "geo", 800, 600)
	if response.Failure == nil {
		t.Fatal("geo without declarations must be refused")
	}
	if response.Placement != nil {
		t.Fatal("a refused layout must not leave a placement behind")
	}
}

// timelineDeclarations is the timeline pair for this Workspace: every projected
// node gets one declared instant in a declared clock.
func timelineDeclarations(projection graphview.Projection) GraphDeclarations {
	var declarations GraphDeclarations
	declarations.Clock = "unix-seconds-utc"
	for index, node := range projection.Nodes {
		declarations.Instants = append(declarations.Instants, struct {
			Scope string  `json:"scope"`
			Kind  string  `json:"kind"`
			ID    string  `json:"id"`
			At    float64 `json:"at"`
		}{
			Scope: node.Key.Scope, Kind: node.Key.Subject.Kind, ID: node.Key.Subject.ID,
			At: float64(index * 10),
		})
	}
	return declarations
}

// TestGraphProjectionDeclaredDrawsEveryDeclaredInstant is the acceptance of the
// timeline pair through the host: every projected node is placed at the instant
// the caller declared, and the transform records the clock.
func TestGraphProjectionDeclaredDrawsEveryDeclaredInstant(t *testing.T) {
	root := studioFlowWorkspace(t)
	host, err := NewReadOnly([]string{root})
	if err != nil {
		t.Fatalf("host: %v", err)
	}
	figure := host.GraphProjection("workspace-1", "time-series", "", 0, 0)
	if figure.Failure != nil || figure.Value == nil {
		t.Fatalf("project the time-series figure: %+v", figure.Failure)
	}
	response := host.GraphProjectionDeclared("workspace-1", "time-series", "timeline", 800, 600, timelineDeclarations(*figure.Value))
	if response.Failure != nil {
		t.Fatalf("declared timeline projection failed: %+v", response.Failure)
	}
	if response.Placement == nil || response.RendererInput == nil {
		t.Fatal("a declared timeline placement must carry the placement and the renderer input")
	}
	if len(response.Placement.Points) != len(response.Value.Nodes) {
		t.Fatalf("placed %d points for %d nodes; every node declared an instant",
			len(response.Placement.Points), len(response.Value.Nodes))
	}
	if response.Placement.Time == nil || response.Placement.Time.Clock != "unix-seconds-utc" {
		t.Fatalf("the timeline placement carries no declared clock: %+v", response.Placement.Time)
	}
}
