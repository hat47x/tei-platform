package graphview_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/subject"
)

// surfaceID derives the surface ID the projection gives a qualified key. It
// mirrors the projection's own derivation (scope/kind/id) so the tests address
// points by the same display key a renderer sees.
func surfaceID(key modelref.Key) string {
	return key.Scope + "/" + key.Subject.Kind + "/" + key.Subject.ID
}

// The geo layout fixture is the projection of viewGraph with a map figure and
// the declared positions below. The expected points are hand-computed from the
// declared coordinates and the bounds, never from the implementation's output.
//
//	declared (CRS units)    interior 1000x500 (padding 0)
//	a (0, 0)                spanX = 10, spanY = 10
//	b (10, 0)               scale = min(1000/10, 500/10) = 50
//	c (10, 10)              offsetX = 500 - 50*5 = 250, offsetY = 250 - 50*5 = 0
//
//	a -> (250, 0)   b -> (750, 0)   c -> (750, 500)
func mapProjection(t *testing.T) graphview.Projection {
	t.Helper()
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureMap, Graph: viewGraph()})
	if err != nil {
		t.Fatalf("project the map figure: %v", err)
	}
	return projection
}

func geoRequest(projection graphview.Projection, positions []graphview.DeclaredPosition) graphview.LayoutRequest {
	return graphview.LayoutRequest{
		Projection: projection,
		Layout:     "geo",
		Bounds:     graphview.Bounds{Width: 1000, Height: 500, Padding: 0},
		Positions:  positions,
		CRS:        "EPSG:4326",
		AxisOrder:  "lat-lon",
	}
}

func declaredPositions() []graphview.DeclaredPosition {
	return []graphview.DeclaredPosition{
		{Key: viewKey("a"), X: 0, Y: 0},
		{Key: viewKey("b"), X: 10, Y: 0},
		{Key: viewKey("c"), X: 10, Y: 10},
	}
}

func pointOf(points []graphview.Point, id string) (graphview.Point, bool) {
	for _, point := range points {
		if point.ID == id {
			return point, true
		}
	}
	return graphview.Point{}, false
}

func lossText(losses []graphview.Loss) string {
	out := ""
	for index, loss := range losses {
		out += fmt.Sprintf("{%s at %s: %s}", loss.Code, loss.At, loss.Detail)
		if index < len(losses)-1 {
			out += " "
		}
	}
	return out
}

func TestGeoLayoutPlacesDeclaredPositionsAndRecordsTheTransform(t *testing.T) {
	projection := mapProjection(t)
	placement, err := graphview.Lay(geoRequest(projection, declaredPositions()))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	want := map[string][2]float64{
		"view-v1/data/a": {250, 0},
		"view-v1/data/b": {750, 0},
		"view-v1/data/c": {750, 500},
	}
	for id, xy := range want {
		point, ok := pointOf(placement.Points, id)
		if !ok {
			t.Fatalf("subject %s has no point: %+v", id, placement.Points)
		}
		if point.X != xy[0] || point.Y != xy[1] {
			t.Fatalf("subject %s = (%g, %g), want (%g, %g)", id, point.X, point.Y, xy[0], xy[1])
		}
	}
	// The recorded transform maps a drawn point back to declared units. Take
	// c, whose declared position is (10, 10).
	drawn, ok := pointOf(placement.Points, "view-v1/data/c")
	if !ok {
		t.Fatalf("subject c has no point: %+v", placement.Points)
	}
	fit := placement.Geo
	if fit == nil {
		t.Fatal("the placement carries no geo fit; a consumer could not map points back to declared units")
	}
	if fit.CRS != "EPSG:4326" || fit.AxisOrder != "lat-lon" {
		t.Fatalf("geo fit = %+v, want the declared CRS and axis order", fit)
	}
	if fit.Scale != 50 || fit.OffsetX != 250 || fit.OffsetY != 0 {
		t.Fatalf("geo fit = %+v, want scale 50 offset (250, 0)", fit)
	}
	if fit.OriginX != 0 || fit.OriginY != 0 {
		t.Fatalf("geo fit origin = (%g, %g), want the declared minimum (0, 0)", fit.OriginX, fit.OriginY)
	}
	// The layout does not round, so the reverse map of the drawn point is the
	// recorded transform's own arithmetic: here the offset, origin and scale
	// are exact, so c's drawn x maps back to exactly 10.
	if back := fit.OriginX + (drawn.X-fit.OffsetX)/fit.Scale; back != 10 {
		t.Fatalf("the reverse map of %g gives %g, want the declared 10", drawn.X, back)
	}
	if len(placement.Losses) != 0 {
		t.Fatalf("losses = %s, want none when every subject has a declared position", lossText(placement.Losses))
	}
	// The layout must not have changed what the projection says.
	if !graphview.EqualProjection(placement.Projection, projection) {
		t.Fatal("the geo layout changed the projection")
	}
}

// A subject the caller declared no position for cannot be shown on a map: it
// gets no point and one position-missing loss each, and the placement carries
// the transform of what was placed.
func TestGeoLayoutNamesTheSubjectsItWasGivenNoPositionFor(t *testing.T) {
	projection := mapProjection(t)
	placement, err := graphview.Lay(geoRequest(projection, declaredPositions()[:2]))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if _, ok := pointOf(placement.Points, "view-v1/data/c"); ok {
		t.Fatal("a subject without a declared position got a point; the layout invented one")
	}
	missing := 0
	for _, loss := range placement.Losses {
		if loss.Code == graphview.LossPositionMissing && loss.At == "view-v1/data/c" {
			missing++
		}
	}
	if missing != 1 {
		t.Fatalf("position-missing losses for c = %d, want exactly one: %+v", missing, placement.Losses)
	}
	// The remaining two are placed by the transform of what was declared:
	// spanX = 10, spanY = 0, so scale = 1000/10 = 100 and the single y is
	// centred at 250.
	if point, _ := pointOf(placement.Points, "view-v1/data/a"); point.X != 0 || point.Y != 250 {
		t.Fatalf("a = (%g, %g), want (0, 250)", point.X, point.Y)
	}
	if point, _ := pointOf(placement.Points, "view-v1/data/b"); point.X != 1000 || point.Y != 250 {
		t.Fatalf("b = (%g, %g), want (1000, 250)", point.X, point.Y)
	}
	if unplaced := placement.UnplacedNodes(); len(unplaced) != 1 || unplaced[0] != "view-v1/data/c" {
		t.Fatalf("unplaced = %v, want exactly c", unplaced)
	}
}

// A renderer input is refused while an edge endpoint lacks a point: a line to a
// subject that has no place would dangle, and a dangling line looks like the
// model has no such relation.
func TestRendererInputRefusesAnEdgeToEndOfUnplacedSubject(t *testing.T) {
	projection := mapProjection(t)
	placement, err := graphview.Lay(geoRequest(projection, declaredPositions()[:2]))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if _, err := graphview.RendererInput(placement); err == nil {
		t.Fatal("the renderer input accepted an edge whose endpoint has no place")
	}
}

// Without any declared position the map places nothing and says so for every
// subject; it does not fall back to a layout the caller did not choose.
func TestGeoLayoutWithoutPositionsPlacesNothingAndSaysSo(t *testing.T) {
	projection := mapProjection(t)
	placement, err := graphview.Lay(geoRequest(projection, nil))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if len(placement.Points) != 0 {
		t.Fatalf("points = %d, want none", len(placement.Points))
	}
	if len(placement.Losses) != 3 {
		t.Fatalf("losses = %d, want one per subject: %v", len(placement.Losses), placement.Losses)
	}
	if placement.Geo == nil || placement.Geo.Scale != 0 {
		t.Fatalf("geo fit = %+v, want scale 0 for nothing placed", placement.Geo)
	}
}

// The geo layout refuses to draw coordinates without a declared CRS, without a
// declared axis order, with an unknown axis order, and with two positions for
// one subject. Each refusal is the design's no-inference rule, not a formality.
func TestGeoLayoutRefusesUndeclaredSpatialMeaning(t *testing.T) {
	projection := mapProjection(t)
	request := geoRequest(projection, declaredPositions())

	withoutCRS := request
	withoutCRS.CRS = ""
	if _, err := graphview.Lay(withoutCRS); err == nil || !strings.Contains(err.Error(), "coordinate reference system") {
		t.Fatalf("a geo layout without a CRS = %v, want a refusal that names the coordinate reference system", err)
	}

	withoutAxisOrder := request
	withoutAxisOrder.AxisOrder = ""
	if _, err := graphview.Lay(withoutAxisOrder); err == nil || !strings.Contains(err.Error(), "axis order") {
		t.Fatalf("a geo layout without an axis order = %v, want a refusal that names the axis order", err)
	}

	unknownAxisOrder := request
	unknownAxisOrder.AxisOrder = "east-north"
	if _, err := graphview.Lay(unknownAxisOrder); err == nil || !strings.Contains(err.Error(), "lon-lat") {
		t.Fatalf("a geo layout with an unknown axis order = %v, want a refusal that names the closed set", err)
	}

	duplicated := append(declaredPositions(), graphview.DeclaredPosition{Key: viewKey("a"), X: 1, Y: 1})
	if _, err := graphview.Lay(geoRequest(projection, duplicated)); err == nil || !strings.Contains(err.Error(), "two positions") {
		t.Fatalf("a geo layout with two positions for one subject = %v, want a refusal", err)
	}
}

// A map drawn by another layout is drawn, but not faithfully: the pair is named
// as a loss instead of being refused, because a caller may deliberately want a
// rough picture.
func TestMapDrawnByAnotherLayoutNamesThePair(t *testing.T) {
	projection := mapProjection(t)
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection,
		Layout:     "grid",
		Bounds:     graphview.Bounds{Width: 1000, Height: 500, Padding: 0},
	})
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	found := false
	for _, loss := range placement.Losses {
		if loss.Code == graphview.LossEdgeNotDrawable && strings.Contains(loss.Detail, "a map is drawn faithfully only by the geo layout") {
			found = true
		}
	}
	if !found {
		t.Fatalf("losses = %+v, want the map/geo pair loss", placement.Losses)
	}
	if placement.Geo != nil {
		t.Fatalf("a grid placement carries a geo fit %+v; the transform belongs to the geo layout", placement.Geo)
	}
}

// The same declared input produces the same bytes, so a diff of two renders
// means a change in the declaration, not in map iteration order.
func TestGeoLayoutIsDeterministic(t *testing.T) {
	projection := mapProjection(t)
	first, err := graphview.Lay(geoRequest(projection, declaredPositions()))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	second, err := graphview.Lay(geoRequest(projection, declaredPositions()))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	firstJSON, err := json.Marshal(first)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	secondJSON, err := json.Marshal(second)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !bytes.Equal(firstJSON, secondJSON) {
		t.Fatalf("the same declared input produced different bytes:\n%s\n%s", firstJSON, secondJSON)
	}
}

// Every declared subject at one point has no span to fit: the transform keeps
// the declared units at a magnification of 1 and centres the one point. The
// centring translation is part of the recorded transform, so this is not a
// no-op even though the scale is 1.
func TestGeoLayoutWithAllSubjectsAtOneDeclaredPointCentresIt(t *testing.T) {
	projection := mapProjection(t)
	placement, err := graphview.Lay(geoRequest(projection, []graphview.DeclaredPosition{
		{Key: viewKey("a"), X: 5, Y: 5},
		{Key: viewKey("b"), X: 5, Y: 5},
		{Key: viewKey("c"), X: 5, Y: 5},
	}))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if placement.Geo == nil || placement.Geo.Scale != 1 {
		t.Fatalf("geo fit = %+v, want scale 1 when there is no span to fit", placement.Geo)
	}
	if placement.Geo.OriginX != 5 || placement.Geo.OriginY != 5 {
		t.Fatalf("geo fit origin = (%g, %g), want the declared point (5, 5)", placement.Geo.OriginX, placement.Geo.OriginY)
	}
	point, ok := pointOf(placement.Points, "view-v1/data/a")
	if !ok || point.X != 500 || point.Y != 250 {
		t.Fatalf("a = (%g, %g), want the interior centre (500, 250)", point.X, point.Y)
	}
}

// The review's counterexample for the transform: two declared subjects almost
// coincide far from the declared origin. Scaling the declared coordinate
// itself would push the first point far outside the bounds through a huge
// intermediate value; scaling the extent relative to the declared minimum
// keeps both points inside, at the ends of the fitted extent. The layout does
// not round, so the drawn points are the transform's own output and the
// reverse map carries no quantization.
func TestGeoLayoutKeepsNearCoincidentFarSubjectsInsideTheBounds(t *testing.T) {
	projection := mapProjection(t)
	near := math.Nextafter(35, 36)
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection,
		Layout:     "geo",
		Bounds:     graphview.Bounds{Width: 1000, Height: 500, Padding: 0},
		Positions: []graphview.DeclaredPosition{
			{Key: viewKey("a"), X: 35, Y: 0},
			{Key: viewKey("b"), X: near, Y: 0},
			{Key: viewKey("c"), X: near, Y: 0},
		},
		CRS:       "EPSG:4326",
		AxisOrder: "lon-lat",
	})
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	a, okA := pointOf(placement.Points, "view-v1/data/a")
	b, okB := pointOf(placement.Points, "view-v1/data/b")
	if !okA || !okB {
		t.Fatalf("points = %+v, want a and b placed", placement.Points)
	}
	// The two ends of the fitted extent land at the canvas edges: the first
	// at (or within floating-point dust of) 0, the second at 1000.
	if a.X > 1e-9 || a.X < 0 {
		t.Fatalf("a.X = %g, want the left edge of the fitted extent", a.X)
	}
	if b.X < 1000-1e-9 || b.X > 1000 {
		t.Fatalf("b.X = %g, want the right edge of the fitted extent (1000)", b.X)
	}
	if a.X < 0 || a.X > 1000 || b.X < 0 || b.X > 1000 {
		t.Fatalf("the near-coincident subjects left the bounds: a=%g b=%g", a.X, b.X)
	}
	fit := placement.Geo
	if fit == nil {
		t.Fatal("the placement carries no geo fit")
	}
	// The reverse map returns the declared positions without quantization:
	// the drawn points are the unrounded transform output.
	for _, want := range []struct {
		point graphview.Point
		x     float64
	}{
		{a, 35},
		{b, near},
	} {
		got := fit.OriginX + (want.point.X-fit.OffsetX)/fit.Scale
		if math.Abs(got-want.x) > 1e-9 {
			t.Fatalf("the reverse map of %g gives %g, want the declared %g", want.point.X, got, want.x)
		}
	}
}

// The canvas limit is "above 2^42": the boundary itself and the width just
// below it are accepted, the width just above it is refused. The test pins the
// exact boundary so the documentation and the implementation cannot drift.
func TestLayCanvasLimitBoundary(t *testing.T) {
	projection := mapProjection(t)
	limit := float64(1 << 42)
	for _, tc := range []struct {
		name    string
		width   float64
		refused bool
	}{
		{name: "just below the limit", width: math.Nextafter(limit, 0)},
		{name: "exactly at the limit", width: limit},
		{name: "just above the limit", width: math.Nextafter(limit, math.MaxFloat64), refused: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := geoRequest(projection, declaredPositions())
			request.Bounds = graphview.Bounds{Width: tc.width, Height: 100, Padding: 0}
			_, err := graphview.Lay(request)
			if tc.refused && (err == nil || !strings.Contains(err.Error(), "round to three decimals")) {
				t.Fatalf("width %g = %v, want a refusal", tc.width, err)
			}
			if !tc.refused && err != nil {
				t.Fatalf("width %g = %v, want it accepted", tc.width, err)
			}
		})
	}
}

// The reverse map of a drawn point carries only the floating-point error of
// the recorded arithmetic: the layout does not round, so there is no
// quantization to add. This exercises fractional offsets and a small scale on
// both axes.
func TestGeoLayoutReverseMapStaysWithinTheFloatingPointError(t *testing.T) {
	projection := mapProjection(t)
	// Asymmetric fractional declared positions; the y extent dominates the
	// fit, so the scale is small and the x offset is fractional.
	declared := []graphview.DeclaredPosition{
		{Key: viewKey("a"), X: 1.2345, Y: 2.3456},
		{Key: viewKey("b"), X: 3.4567, Y: 8.9012},
		{Key: viewKey("c"), X: 2.5000, Y: 5.0000},
	}
	placement, err := graphview.Lay(geoRequest(projection, declared))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	fit := placement.Geo
	if fit == nil || fit.Scale <= 0 {
		t.Fatalf("geo fit = %+v, want a representable transform", fit)
	}
	for _, want := range declared {
		drawn, ok := pointOf(placement.Points, surfaceID(want.Key))
		if !ok {
			t.Fatalf("subject %s has no point", want.Key.Subject.ID)
		}
		reverseX := fit.OriginX + (drawn.X-fit.OffsetX)/fit.Scale
		reverseY := fit.OriginY + (drawn.Y-fit.OffsetY)/fit.Scale
		if math.Abs(reverseX-want.X) > 1e-9 || math.Abs(reverseY-want.Y) > 1e-9 {
			t.Fatalf("subject %s reverse-maps to (%g, %g), want (%g, %g) within the floating-point slack",
				want.Key.Subject.ID, reverseX, reverseY, want.X, want.Y)
		}
	}
}

// The axis order is a declaration, not a transformation: the same declared
// coordinates placed under either closed-set axis order produce the same
// points, and only the recorded label differs. Swapping the axes would redraw
// the geography, so the layout never does it.
func TestGeoLayoutRecordsTheAxisOrderWithoutSwappingAxes(t *testing.T) {
	projection := mapProjection(t)
	asymmetric := []graphview.DeclaredPosition{
		{Key: viewKey("a"), X: 1, Y: 2},
		{Key: viewKey("b"), X: 3, Y: 5},
		{Key: viewKey("c"), X: 2, Y: 8},
	}
	latLon, err := graphview.Lay(geoRequest(projection, asymmetric))
	if err != nil {
		t.Fatalf("lay lat-lon: %v", err)
	}
	lonLatRequest := geoRequest(projection, asymmetric)
	lonLatRequest.AxisOrder = "lon-lat"
	lonLat, err := graphview.Lay(lonLatRequest)
	if err != nil {
		t.Fatalf("lay lon-lat: %v", err)
	}
	if latLon.Geo == nil || lonLat.Geo == nil {
		t.Fatal("a placement carries no geo fit")
	}
	if latLon.Geo.AxisOrder != "lat-lon" || lonLat.Geo.AxisOrder != "lon-lat" {
		t.Fatalf("axis orders = %q and %q, want the declared labels", latLon.Geo.AxisOrder, lonLat.Geo.AxisOrder)
	}
	if len(latLon.Points) != len(lonLat.Points) {
		t.Fatalf("point counts differ: %d and %d", len(latLon.Points), len(lonLat.Points))
	}
	for index := range latLon.Points {
		if latLon.Points[index] != lonLat.Points[index] {
			t.Fatalf("point %d differs between axis orders: %+v and %+v", index, latLon.Points[index], lonLat.Points[index])
		}
	}
}

// A CRS of only whitespace names nothing: it is refused like an empty one,
// because a blank label would let coordinates be read as a place they are not.
func TestGeoLayoutRefusesAWhitespaceOnlyCRS(t *testing.T) {
	projection := mapProjection(t)
	request := geoRequest(projection, declaredPositions())
	request.CRS = "   "
	if _, err := graphview.Lay(request); err == nil || !strings.Contains(err.Error(), "coordinate reference system") {
		t.Fatalf("a whitespace CRS = %v, want a refusal that names the coordinate reference system", err)
	}
}

// A declared extent the fit cannot represent is refused, not drawn: a span so
// small that the scale overflows would place every subject through a value the
// day count cannot hold.
func TestGeoLayoutRefusesATransformItCannotRepresent(t *testing.T) {
	projection := mapProjection(t)
	tiny := math.Nextafter(0, 1)
	request := geoRequest(projection, []graphview.DeclaredPosition{
		{Key: viewKey("a"), X: 0, Y: 0},
		{Key: viewKey("b"), X: tiny, Y: 0},
		{Key: viewKey("c"), X: tiny * 2, Y: 0},
	})
	// width / tiny overflows to +Inf, so the fit is not representable.
	if _, err := graphview.Lay(request); err == nil || !strings.Contains(err.Error(), "cannot be fitted") {
		t.Fatalf("an unrepresentable fit = %v, want a refusal", err)
	}
}

// The review's rounding counterexamples: a fractional width whose scale
// multiplies the span back past the interior, and a width so large that the
// product rounds past it. Both would place an endpoint outside the bounds; the
// fit steps the scale down until the extent fits, so both ends stay inside.
func TestGeoLayoutKeepsTheFittedExtentInsideTheBounds(t *testing.T) {
	projection := mapProjection(t)
	for _, tc := range []struct {
		name   string
		width  float64
		height float64
	}{
		{name: "fractional width", width: 100.0006, height: 100},
		{name: "wide width", width: 1e12, height: 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			placement, err := graphview.Lay(graphview.LayoutRequest{
				Projection: projection,
				Layout:     "geo",
				Bounds:     graphview.Bounds{Width: tc.width, Height: tc.height, Padding: 0},
				Positions: []graphview.DeclaredPosition{
					{Key: viewKey("a"), X: 0, Y: 0},
					{Key: viewKey("b"), X: 5, Y: 0},
					{Key: viewKey("c"), X: 5, Y: 0},
				},
				CRS:       "EPSG:4326",
				AxisOrder: "lon-lat",
			})
			if err != nil {
				t.Fatalf("lay: %v", err)
			}
			a, okA := pointOf(placement.Points, "view-v1/data/a")
			b, okB := pointOf(placement.Points, "view-v1/data/b")
			if !okA || !okB {
				t.Fatalf("points = %+v, want a and b placed", placement.Points)
			}
			if a.X < 0 || a.X > tc.width {
				t.Fatalf("a.X = %g, want inside [0, %g]", a.X, tc.width)
			}
			if b.X < 0 || b.X > tc.width {
				t.Fatalf("b.X = %g, want inside [0, %g]", b.X, tc.width)
			}
		})
	}
}

// The review's rounding counterexample, now fixed by not rounding: at
// B = 3*2^40 the three-decimal chain round(v*1000)/1000 moved a declared
// middle point by 2/2048 px, because the multiply, the integer rounding and
// the divide each round. Without rounding, the drawn middle point is exactly
// the declared v and the reverse map returns it exactly.
func TestGeoLayoutKeepsALargeMiddleCoordinateExact(t *testing.T) {
	projection := mapProjection(t)
	b := 3 * float64(1<<40)
	v := b + 21.0/2048
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection,
		Layout:     "geo",
		Bounds:     graphview.Bounds{Width: b + 1, Height: 100, Padding: 0},
		Positions: []graphview.DeclaredPosition{
			{Key: viewKey("a"), X: 0, Y: 0},
			{Key: viewKey("b"), X: v, Y: 0},
			{Key: viewKey("c"), X: b + 1, Y: 0},
		},
		CRS:       "EPSG:4326",
		AxisOrder: "lon-lat",
	})
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	drawn, ok := pointOf(placement.Points, "view-v1/data/b")
	if !ok {
		t.Fatalf("subject b has no point: %+v", placement.Points)
	}
	if drawn.X != v {
		t.Fatalf("the drawn middle point = %g, want the declared %g exactly; a rounding step moved it", drawn.X, v)
	}
	fit := placement.Geo
	if fit == nil {
		t.Fatal("the placement carries no geo fit")
	}
	if got := fit.OriginX + (drawn.X-fit.OffsetX)/fit.Scale; got != v {
		t.Fatalf("the reverse map of the drawn point gives %g, want the declared %g exactly", got, v)
	}
}

// A canvas the drawing precision cannot round to three decimals is refused at
// the door. The refusal also protects the layouts that still round (grid and
// sequence): at this size their rounding has no bound either.
func TestLayRefusesACanvasTheDrawingPrecisionCannotRound(t *testing.T) {
	projection := mapProjection(t)
	request := geoRequest(projection, declaredPositions())
	request.Bounds = graphview.Bounds{Width: 1e13, Height: 100, Padding: 0}
	if _, err := graphview.Lay(request); err == nil || !strings.Contains(err.Error(), "round to three decimals") {
		t.Fatalf("a canvas past the rounding precision = %v, want a refusal", err)
	}
	// The review's middle-point counterexample (a canvas of
	// 10000000000001) is the same refusal: at that size the three-decimal
	// rounding is not representable, so the honest answer is to refuse the
	// canvas instead of drawing points whose reverse map lies.
	request.Bounds = graphview.Bounds{Width: 10000000000001, Height: 100, Padding: 0}
	if _, err := graphview.Lay(request); err == nil || !strings.Contains(err.Error(), "round to three decimals") {
		t.Fatalf("a 10000000000001-wide canvas = %v, want a refusal", err)
	}
	// The same canvas is refused for every layout, not only geo: the rounding
	// contract belongs to the drawing, not to one layout.
	networkRequest := graphview.LayoutRequest{
		Projection: projection,
		Layout:     "grid",
		Bounds:     graphview.Bounds{Width: 1e13, Height: 100, Padding: 0},
	}
	if _, err := graphview.Lay(networkRequest); err == nil || !strings.Contains(err.Error(), "round to three decimals") {
		t.Fatalf("a grid layout on the same canvas = %v, want a refusal", err)
	}
}

// A canvas of undefined size is refused before anything is placed: a NaN bound
// passes every numeric comparison, so it must be named.
func TestGeoLayoutRefusesANonFiniteCanvas(t *testing.T) {
	projection := mapProjection(t)
	request := geoRequest(projection, declaredPositions())
	request.Bounds = graphview.Bounds{Width: math.NaN(), Height: 100, Padding: 0}
	if _, err := graphview.Lay(request); err == nil || !strings.Contains(err.Error(), "finite") {
		t.Fatalf("a NaN canvas = %v, want a refusal that names finiteness", err)
	}
}

// A declared coordinate that is not a number is refused per axis: the fit and
// every placed point would be meaningless.
func TestGeoLayoutRefusesNonFiniteDeclaredCoordinates(t *testing.T) {
	projection := mapProjection(t)
	for _, tc := range []struct {
		name string
		x    float64
		y    float64
	}{
		{name: "NaN x", x: math.NaN(), y: 1},
		{name: "NaN y", x: 1, y: math.NaN()},
		{name: "+Inf x", x: math.Inf(1), y: 1},
		{name: "-Inf y", x: 1, y: math.Inf(-1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := geoRequest(projection, []graphview.DeclaredPosition{
				{Key: viewKey("a"), X: tc.x, Y: tc.y},
			})
			if _, err := graphview.Lay(request); err == nil || !strings.Contains(err.Error(), "not a finite coordinate") {
				t.Fatalf("a non-finite declared coordinate = %v, want a refusal", err)
			}
		})
	}
}

// The declared position is keyed by the qualified subject, not by the surface
// ID. A position for a subject outside the view is out of scope and ignored,
// and the projection still says the same thing it said before the layout ran.
func TestGeoLayoutIgnoresPositionsOfSubjectsOutsideTheView(t *testing.T) {
	projection := mapProjection(t)
	outside := modelref.Key{Scope: "view-v1", Subject: subject.Subject{Kind: "data", ID: "elsewhere"}}
	placement, err := graphview.Lay(geoRequest(projection, append(declaredPositions(),
		graphview.DeclaredPosition{Key: outside, X: 99, Y: 99})))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if _, ok := pointOf(placement.Points, "view-v1/data/elsewhere"); ok {
		t.Fatal("a subject outside the view got a point")
	}
	if !graphview.EqualProjection(placement.Projection, projection) {
		t.Fatal("the geo layout changed the projection")
	}
}
