package graphview_test

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/subject"
)

// The timeline fixture is the projection of viewGraph with a time-series
// figure and the declared instants below. The expected points are
// hand-computed from the declared instants and the bounds, never from the
// implementation's output.
//
//	declared (clock units)    interior 1000x100 (padding 0)
//	a at 0                    span = 25
//	b at 10                   scale = 1000/25 = 40
//	c at 25                   offsetX = 0
//
//	a -> (0, 50)   b -> (400, 50)   c -> (1000, 50)
func timelineProjection(t *testing.T) graphview.Projection {
	t.Helper()
	projection, err := graphview.Project(graphview.Request{Figure: graphview.FigureTimeSeries, Graph: viewGraph()})
	if err != nil {
		t.Fatalf("project the time-series figure: %v", err)
	}
	return projection
}

func timelineRequest(projection graphview.Projection, instants []graphview.DeclaredInstant) graphview.LayoutRequest {
	return graphview.LayoutRequest{
		Projection: projection,
		Layout:     "timeline",
		Bounds:     graphview.Bounds{Width: 1000, Height: 100, Padding: 0},
		Instants:   instants,
		Clock:      "unix-seconds-utc",
	}
}

func declaredInstants() []graphview.DeclaredInstant {
	return []graphview.DeclaredInstant{
		{Key: viewKey("a"), At: 0},
		{Key: viewKey("b"), At: 10},
		{Key: viewKey("c"), At: 25},
	}
}

func TestTimelineLayoutPlacesDeclaredInstantsAndRecordsTheTransform(t *testing.T) {
	projection := timelineProjection(t)
	placement, err := graphview.Lay(timelineRequest(projection, declaredInstants()))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	want := map[string][2]float64{
		"view-v1/data/a": {0, 50},
		"view-v1/data/b": {400, 50},
		"view-v1/data/c": {1000, 50},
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
	fit := placement.Time
	if fit == nil {
		t.Fatal("the placement carries no time fit; a consumer could not map points back to declared instants")
	}
	if fit.Clock != "unix-seconds-utc" {
		t.Fatalf("time fit clock = %q, want the declared clock", fit.Clock)
	}
	if fit.Scale != 40 || fit.OffsetX != 0 || fit.OriginAt != 0 {
		t.Fatalf("time fit = %+v, want scale 40 offset 0 origin 0", fit)
	}
	// The layout does not round, so the reverse map of the drawn point is the
	// recorded transform's own arithmetic: b maps back to exactly 10.
	if back := fit.OriginAt + (400-fit.OffsetX)/fit.Scale; back != 10 {
		t.Fatalf("the reverse map of 400 gives %g, want the declared 10", back)
	}
	if len(placement.Losses) != 0 {
		t.Fatalf("losses = %s, want none when every subject has a declared instant", lossText(placement.Losses))
	}
	// The layout must not have changed what the projection says.
	if !graphview.EqualProjection(placement.Projection, projection) {
		t.Fatal("the timeline layout changed the projection")
	}
}

// The axis order is the declared time order, not the identifier order: c is
// declared before a, so c sits left of a on the axis even though c sorts after
// a by identifier. Co-occurring subjects share their instant's x, because
// co-occurrence is what the declaration says.
func TestTimelineAxisOrderIsTheDeclaredTimeOrder(t *testing.T) {
	projection := timelineProjection(t)
	placement, err := graphview.Lay(timelineRequest(projection, []graphview.DeclaredInstant{
		{Key: viewKey("a"), At: 25},
		{Key: viewKey("b"), At: 0},
		{Key: viewKey("c"), At: 0},
	}))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	b, okB := pointOf(placement.Points, "view-v1/data/b")
	c, okC := pointOf(placement.Points, "view-v1/data/c")
	a, okA := pointOf(placement.Points, "view-v1/data/a")
	if !okA || !okB || !okC {
		t.Fatalf("points = %+v, want all three placed", placement.Points)
	}
	if b.X != 0 || c.X != 0 {
		t.Fatalf("the co-occurring subjects sit at %g and %g, want the same x", b.X, c.X)
	}
	if a.X <= b.X {
		t.Fatalf("a (declared later) sits at %g, left of b at %g; the axis order is the declared time order", a.X, b.X)
	}
}

// A subject the caller declared no instant for cannot be shown on a time
// axis: it gets no point and one time-missing loss each, and the placement
// carries the transform of what was placed.
func TestTimelineLayoutNamesTheSubjectsItWasGivenNoInstantFor(t *testing.T) {
	projection := timelineProjection(t)
	placement, err := graphview.Lay(timelineRequest(projection, declaredInstants()[:2]))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if _, ok := pointOf(placement.Points, "view-v1/data/c"); ok {
		t.Fatal("a subject without a declared instant got a point; the layout invented one")
	}
	missing := 0
	for _, loss := range placement.Losses {
		if loss.Code == graphview.LossTimeMissing && loss.At == "view-v1/data/c" {
			missing++
		}
	}
	if missing != 1 {
		t.Fatalf("time-missing losses for c = %d, want exactly one: %+v", missing, placement.Losses)
	}
	if unplaced := placement.UnplacedNodes(); len(unplaced) != 1 || unplaced[0] != "view-v1/data/c" {
		t.Fatalf("unplaced = %v, want exactly c", unplaced)
	}
}

// A renderer input is refused while an edge endpoint lacks a point: a line to
// a subject that has no moment would dangle.
func TestRendererInputRefusesAnEdgeToEndOfUnplacedSubjectOnTimeline(t *testing.T) {
	projection := timelineProjection(t)
	placement, err := graphview.Lay(timelineRequest(projection, declaredInstants()[:2]))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if _, err := graphview.RendererInput(placement); err == nil {
		t.Fatal("the renderer input accepted an edge whose endpoint has no point")
	}
}

// Without any declared instant the view places nothing and says so for every
// subject; it does not fall back to an order the caller did not declare.
func TestTimelineLayoutWithoutInstantsPlacesNothingAndSaysSo(t *testing.T) {
	projection := timelineProjection(t)
	placement, err := graphview.Lay(timelineRequest(projection, nil))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if len(placement.Points) != 0 {
		t.Fatalf("points = %d, want none", len(placement.Points))
	}
	if len(placement.Losses) != 3 {
		t.Fatalf("losses = %d, want one per subject: %v", len(placement.Losses), placement.Losses)
	}
	if placement.Time == nil || placement.Time.Scale != 0 {
		t.Fatalf("time fit = %+v, want scale 0 for nothing placed", placement.Time)
	}
}

// The timeline layout refuses to draw instants without a declared clock,
// with two instants for one subject, and with a non-finite instant. Each
// refusal is the design's no-inference rule, not a formality.
func TestTimelineLayoutRefusesUndeclaredTimeMeaning(t *testing.T) {
	projection := timelineProjection(t)
	request := timelineRequest(projection, declaredInstants())

	withoutClock := request
	withoutClock.Clock = "   "
	if _, err := graphview.Lay(withoutClock); err == nil || !strings.Contains(err.Error(), "clock") {
		t.Fatalf("a timeline without a clock = %v, want a refusal that names the clock", err)
	}

	duplicated := append(declaredInstants(), graphview.DeclaredInstant{Key: viewKey("a"), At: 99})
	if _, err := graphview.Lay(timelineRequest(projection, duplicated)); err == nil || !strings.Contains(err.Error(), "two instants") {
		t.Fatalf("a timeline with two instants for one subject = %v, want a refusal", err)
	}

	nonFinite := timelineRequest(projection, []graphview.DeclaredInstant{
		{Key: viewKey("a"), At: math.NaN()},
	})
	if _, err := graphview.Lay(nonFinite); err == nil || !strings.Contains(err.Error(), "not a finite time") {
		t.Fatalf("a non-finite instant = %v, want a refusal", err)
	}
}

// A time-series drawn by another layout is drawn, but not faithfully: the
// pair is named as a loss instead of being refused, because a caller may
// deliberately want a rough picture.
func TestTimeSeriesDrawnByAnotherLayoutNamesThePair(t *testing.T) {
	projection := timelineProjection(t)
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection,
		Layout:     "grid",
		Bounds:     graphview.Bounds{Width: 1000, Height: 100, Padding: 0},
	})
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	found := false
	for _, loss := range placement.Losses {
		if loss.Code == graphview.LossEdgeNotDrawable && strings.Contains(loss.Detail, "a time-series is drawn faithfully only by the timeline layout") {
			found = true
		}
	}
	if !found {
		t.Fatalf("losses = %+v, want the time-series/timeline pair loss", placement.Losses)
	}
	if placement.Time != nil {
		t.Fatalf("a grid placement carries a time fit %+v; the transform belongs to the timeline layout", placement.Time)
	}
}

// The same declared input produces the same bytes, so a diff of two renders
// means a change in the declaration, not in map iteration order.
func TestTimelineLayoutIsDeterministic(t *testing.T) {
	projection := timelineProjection(t)
	first, err := graphview.Lay(timelineRequest(projection, declaredInstants()))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	second, err := graphview.Lay(timelineRequest(projection, declaredInstants()))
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

// Every declared subject at one instant has no span to fit: the transform
// keeps the declared units at a magnification of 1 and centres the points.
func TestTimelineLayoutWithAllSubjectsAtOneInstantCentresThem(t *testing.T) {
	projection := timelineProjection(t)
	placement, err := graphview.Lay(timelineRequest(projection, []graphview.DeclaredInstant{
		{Key: viewKey("a"), At: 7},
		{Key: viewKey("b"), At: 7},
		{Key: viewKey("c"), At: 7},
	}))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if placement.Time == nil || placement.Time.Scale != 1 {
		t.Fatalf("time fit = %+v, want scale 1 when there is no span to fit", placement.Time)
	}
	if placement.Time.OriginAt != 7 {
		t.Fatalf("time fit origin = %g, want the declared instant 7", placement.Time.OriginAt)
	}
	point, ok := pointOf(placement.Points, "view-v1/data/a")
	if !ok || point.X != 500 || point.Y != 50 {
		t.Fatalf("a = (%g, %g), want the interior centre (500, 50)", point.X, point.Y)
	}
}

// The declared instant is keyed by the qualified subject, not by the surface
// ID. An instant for a subject outside the view is out of scope and ignored,
// and the projection still says the same thing it said before the layout ran.
func TestTimelineLayoutIgnoresInstantsOfSubjectsOutsideTheView(t *testing.T) {
	projection := timelineProjection(t)
	outside := modelref.Key{Scope: "view-v1", Subject: subject.Subject{Kind: "data", ID: "elsewhere"}}
	placement, err := graphview.Lay(timelineRequest(projection, append(declaredInstants(),
		graphview.DeclaredInstant{Key: outside, At: 99})))
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	if _, ok := pointOf(placement.Points, "view-v1/data/elsewhere"); ok {
		t.Fatal("a subject outside the view got a point")
	}
	if !graphview.EqualProjection(placement.Projection, projection) {
		t.Fatal("the timeline layout changed the projection")
	}
}

// The review's rounding counterexample, now fixed by not rounding: at
// B = 3*2^40 the three-decimal chain round(v*1000)/1000 moved a declared
// middle instant by 2/2048 units, because the multiply, the integer rounding
// and the divide each round. Without rounding, the drawn middle point is
// exactly the declared instant and the reverse map returns it exactly.
func TestTimelineLayoutKeepsALargeMiddleInstantExact(t *testing.T) {
	projection := timelineProjection(t)
	b := 3 * float64(1<<40)
	v := b + 21.0/2048
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection,
		Layout:     "timeline",
		Bounds:     graphview.Bounds{Width: b + 1, Height: 100, Padding: 0},
		Instants: []graphview.DeclaredInstant{
			{Key: viewKey("a"), At: 0},
			{Key: viewKey("b"), At: v},
			{Key: viewKey("c"), At: b + 1},
		},
		Clock: "unix-seconds-utc",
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
	fit := placement.Time
	if fit == nil {
		t.Fatal("the placement carries no time fit")
	}
	if got := fit.OriginAt + (drawn.X-fit.OffsetX)/fit.Scale; got != v {
		t.Fatalf("the reverse map of the drawn point gives %g, want the declared %g exactly", got, v)
	}
}

// A declared extent the fit cannot represent is refused, not drawn: a span so
// small that the scale overflows would place every subject through a value the
// clock cannot hold. The review's fractional counterexample for geo applies
// here too: a fractional width whose scale multiplies the span back past the
// interior would place an endpoint outside the bounds.
func TestTimelineLayoutRefusesATransformItCannotRepresent(t *testing.T) {
	projection := timelineProjection(t)
	tiny := math.Nextafter(0, 1)
	request := timelineRequest(projection, []graphview.DeclaredInstant{
		{Key: viewKey("a"), At: 0},
		{Key: viewKey("b"), At: tiny},
		{Key: viewKey("c"), At: tiny * 2},
	})
	// width / tiny overflows to +Inf, so the fit is not representable.
	if _, err := graphview.Lay(request); err == nil || !strings.Contains(err.Error(), "cannot be fitted") {
		t.Fatalf("an unrepresentable fit = %v, want a refusal", err)
	}
}

// The review's rounding counterexample for geo applies to the timeline too: a
// fractional width whose scale multiplies the span back past the interior
// would place an endpoint outside the bounds. The fit steps the scale down
// until the extent fits, so both ends stay inside.
func TestTimelineLayoutKeepsTheFittedExtentInsideTheBounds(t *testing.T) {
	projection := timelineProjection(t)
	placement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: projection,
		Layout:     "timeline",
		Bounds:     graphview.Bounds{Width: 100.0006, Height: 100, Padding: 0},
		Instants: []graphview.DeclaredInstant{
			{Key: viewKey("a"), At: 0},
			{Key: viewKey("b"), At: 5},
			{Key: viewKey("c"), At: 5},
		},
		Clock: "unix-seconds-utc",
	})
	if err != nil {
		t.Fatalf("lay: %v", err)
	}
	a, okA := pointOf(placement.Points, "view-v1/data/a")
	b, okB := pointOf(placement.Points, "view-v1/data/b")
	if !okA || !okB {
		t.Fatalf("points = %+v, want a and b placed", placement.Points)
	}
	if a.X < 0 || a.X > 100.0006 || b.X < 0 || b.X > 100.0006 {
		t.Fatalf("the endpoints left the bounds: a=%g b=%g", a.X, b.X)
	}
}

// A canvas the drawing precision cannot round to three decimals is refused at
// the door, for every layout including the timeline: the rounding layouts'
// error has no bound at that size, and the timeline's canvas-edge adjustment
// would exceed its own ulp budget.
func TestTimelineLayoutRefusesACanvasTheDrawingPrecisionCannotRound(t *testing.T) {
	projection := timelineProjection(t)
	request := timelineRequest(projection, declaredInstants())
	request.Bounds = graphview.Bounds{Width: 1e13, Height: 100, Padding: 0}
	if _, err := graphview.Lay(request); err == nil || !strings.Contains(err.Error(), "round to three decimals") {
		t.Fatalf("a canvas past the rounding precision = %v, want a refusal", err)
	}
}
