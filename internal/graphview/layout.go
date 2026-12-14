package graphview

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"tei/internal/modelref"
)

// This file is the visual half of a view: a layout turns a Projection into
// coordinates. It may not filter, rename or drop a node or an edge. Everything it
// cannot place is returned as a LayoutLoss, never as a silent absence, because a
// layout that quietly omits a node looks like a graph that does not contain it.
//
// A layout is intentionally deterministic: the same projection and bounds
// produce the same points, so a rendered view can be compared byte for byte and
// a diff of two views means a change in the graph, not in map iteration order.

// Bounds is the drawing area a layout places into. Width and Height must be
// positive, finite and no larger than maxRoundableCanvas; Padding must be
// non-negative, finite and leave a usable interior.
type Bounds struct {
	Width   float64 `json:"width"`
	Height  float64 `json:"height"`
	Padding float64 `json:"padding"`
}

// maxRoundableCanvas is the largest canvas this package places into. This is
// an implementation restriction, not a precision guarantee: at 2^42 and above,
// the coordinate's own ulp is 0.0009765625 — past the half-thousandth — and
// the rounding chain round(v*1000)/1000 adds its multiply, integer-round and
// divide errors on top, so the layouts that still round (grid, sequence) have
// no error bound at all there, and the geo layout's canvas-edge adjustment
// would exceed its own ulp budget. The geo layout does not round, so its
// drawn points are the transform output; the limit keeps that output's
// canvas-edge adjustment within one ulp.
const maxRoundableCanvas = 1 << 42

// Point is one node's position. It is the only coordinate shape the layouts
// produce, so a renderer does not need a per-figure coordinate type.
type Point struct {
	ID string  `json:"id"`
	X  float64 `json:"x"`
	Y  float64 `json:"y"`
}

// Placement is the laid-out view: the projection's own nodes and edges, plus one
// point per node. It carries the Projection unchanged so a consumer can render
// the same view in another layout without re-projecting.
type Placement struct {
	SchemaVersion string     `json:"schemaVersion"`
	Layout        string     `json:"layout"`
	Bounds        Bounds     `json:"bounds"`
	Projection    Projection `json:"projection"`
	Points        []Point    `json:"points"`
	// Losses is what the layout could not place. It is separate from the
	// projection's losses so a reader can tell "the figure cannot show this"
	// from "this layout could not place it".
	Losses []Loss `json:"losses"`
	// Geo is present only for the geo layout: what was declared and what
	// transform was applied. A consumer maps a drawn point back to declared
	// units through it instead of guessing.
	Geo *GeoFit `json:"geo,omitempty"`
	// Time is present only for the timeline layout: what was declared and what
	// transform was applied. A consumer maps a drawn point back to declared
	// instants through it instead of guessing.
	Time *TimeFit `json:"time,omitempty"`
	// AuthorityLimits repeats the projection's limits so a saved placement
	// carries them without its projection.
	AuthorityLimits []string `json:"authorityLimits"`
}

// Layouts is the closed set of layouts this package implements. A layout is
// responsible for positions only; which figure a projection declares is
// independent of which layout draws it, and mismatched pairs are reported.
var Layouts = []string{"grid", "layered", "radial", "sequence", "geo", "timeline"}

// AxisOrderLonLat names the axis order whose first axis is longitude; a
// declared position's X is then the longitude and its Y the latitude.
const AxisOrderLonLat = "lon-lat"

// AxisOrderLatLon names the axis order whose first axis is latitude — the
// canonical storage order of EPSG:4326. A declared position's X is then the
// latitude and its Y the longitude.
const AxisOrderLatLon = "lat-lon"

// AxisOrders is the closed set of axis-order declarations a geo layout accepts.
// The order names which declared axis is which, because a coordinate reference
// system's canonical axis order (EPSG:4326 stores latitude first) cannot be
// inferred from the values, the shape or the display order. The layout never
// swaps an axis: it records the declaration and consumes X as the first axis
// and Y as the second, exactly as the caller declared them.
var AxisOrders = []string{AxisOrderLonLat, AxisOrderLatLon}

// DeclaredPosition is one subject's position in the declared coordinate
// reference system, as the caller declared it. The key is the qualified subject
// the position belongs to; the layout resolves it to the projection's surface
// ID, so a caller never has to know one.
type DeclaredPosition struct {
	Key modelref.Key `json:"key"`
	X   float64      `json:"x"`
	Y   float64      `json:"y"`
}

// GeoFit records what the geo layout did to the declared coordinates: the
// coordinate reference system and axis order it was given, and the uniform
// similarity transform it applied to fit them into the bounds. A consumer maps
// a drawn point back to declared units with
//
//	declared = origin + (pixel - offset) / scale
//
// where origin is the declared minimum of the placed subjects. The transform is
// uniform (one scale, no rotation, no axis swap), so relative distances and
// shapes survive; anything else would silently redraw the geography.
//
// Precision: the geo layout does not round the drawn points, so the reverse
// map of a drawn point adds no three-decimal quantization. What it can restore
// still depends on the offset, the scale and the declared range: a declared
// difference smaller than the drawing space's ulp divided by the scale does
// not survive into the drawn points, and the reverse map cannot return it.
// When Scale is 0 nothing was placed and the transform names no drawable
// point: it is out of the reverse map's scope.
type GeoFit struct {
	CRS       string  `json:"crs"`
	AxisOrder string  `json:"axisOrder"`
	Scale     float64 `json:"scale"`
	// Origin is the declared minimum of the placed subjects, in declared units.
	// The transform is written relative to it so a subject far from the
	// declared origin is not scaled through a huge intermediate value.
	OriginX float64 `json:"originX"`
	OriginY float64 `json:"originY"`
	// Offset is the applied pixel offset, at applied precision (not rounded):
	// rounding it would make the recorded transform disagree with the points
	// it produced.
	OffsetX float64 `json:"offsetX"`
	OffsetY float64 `json:"offsetY"`
}

// DeclaredInstant is one subject's instant on the declared clock, as the
// caller declared it. The key is the qualified subject the instant belongs to;
// the layout resolves it to the projection's surface ID, so a caller never has
// to know one.
type DeclaredInstant struct {
	Key modelref.Key `json:"key"`
	At  float64      `json:"at"`
}

// TimeFit records what the timeline layout did to the declared instants: the
// clock they were declared on, and the uniform transform it applied to fit
// them along the time axis. A consumer maps a drawn point back to declared
// instants with
//
//	at = origin + (pixel - offset) / scale
//
// where origin is the declared minimum of the placed subjects. The transform
// is uniform (one scale, no clock conversion), so the drawn order along the
// axis is the declared order.
//
// Precision: the timeline layout does not round the drawn points, so the
// reverse map adds no three-decimal quantization. What it can restore still
// depends on the offset, the scale and the declared range: a declared
// difference smaller than the drawing space's ulp divided by the scale does
// not survive into the drawn points, and the reverse map cannot return it.
// When Scale is 0 nothing was placed and the transform names no drawable
// point: it is out of the reverse map's scope.
type TimeFit struct {
	Clock string  `json:"clock"`
	Scale float64 `json:"scale"`
	// Origin is the declared minimum of the placed subjects, in declared
	// units. The transform is written relative to it so an instant far from
	// the declared origin is not scaled through a huge intermediate value.
	OriginAt float64 `json:"originAt"`
	// Offset is the applied pixel offset, at applied precision (not rounded):
	// rounding it would make the recorded transform disagree with the points
	// it produced.
	OffsetX float64 `json:"offsetX"`
}

// LayoutRequest asks for coordinates. Layout is required.
type LayoutRequest struct {
	Projection Projection `json:"-"`
	Layout     string     `json:"layout"`
	Bounds     Bounds     `json:"bounds"`
	// NodeSpacing is the minimum distance between neighbouring points. Zero
	// means the layout derives it from the bounds and the node count.
	NodeSpacing float64 `json:"nodeSpacing,omitempty"`
	// Positions are the declared positions the geo layout places at. Every
	// other layout ignores them. A position for a subject that is not shown is
	// out of this view's scope and is ignored; two positions for one subject
	// are refused, because the layout cannot know which one the caller meant.
	Positions []DeclaredPosition `json:"positions,omitempty"`
	// CRS names the coordinate reference system the positions are declared in.
	// The geo layout requires it: an undeclared CRS turns coordinates into
	// numbers nobody can safely read as a place.
	CRS string `json:"crs,omitempty"`
	// AxisOrder declares which axis is which, from AxisOrders. The geo layout
	// requires it and never infers it.
	AxisOrder string `json:"axisOrder,omitempty"`
	// Instants are the declared instants the timeline layout places at, in the
	// declared clock. Every other layout ignores them. An instant for a
	// subject that is not shown is out of this view's scope and is ignored;
	// two instants for one subject are refused, because the layout cannot
	// know which one the caller meant.
	Instants []DeclaredInstant `json:"instants,omitempty"`
	// Clock names the clock the instants are declared on. The timeline layout
	// requires it: an instant without a declared clock cannot tell a planned
	// time from an observed one, and the cross-domain plan keeps those apart.
	// The layout records the clock and never interprets or converts it.
	Clock string `json:"clock,omitempty"`
}

// Lay builds a Placement. It never removes a node from the projection; a node it
// cannot place is reported and left without a point.
func Lay(request LayoutRequest) (Placement, error) {
	// A NaN bound passes every numeric comparison, so it must be refused
	// explicitly: a canvas of undefined size would let the layouts place
	// points that no renderer can draw.
	if !isFinite(request.Bounds.Width) || !isFinite(request.Bounds.Height) || !isFinite(request.Bounds.Padding) {
		return Placement{}, fmt.Errorf("graphview: bounds must be finite numbers")
	}
	// This is the implementation restriction maxRoundableCanvas documents, not
	// a precision guarantee: past the limit the rounding layouts' error has no
	// bound and the geo layout's canvas-edge adjustment would exceed its own
	// ulp budget. Such a canvas is refused rather than drawn loosely.
	if request.Bounds.Width > maxRoundableCanvas || request.Bounds.Height > maxRoundableCanvas {
		return Placement{}, fmt.Errorf("graphview: bounds are larger than the drawing precision can round to three decimals")
	}
	if request.Bounds.Width <= 0 || request.Bounds.Height <= 0 || request.Bounds.Padding < 0 {
		return Placement{}, fmt.Errorf("graphview: bounds require positive width and height and a non-negative padding")
	}
	if request.Bounds.Padding*2 >= request.Bounds.Width || request.Bounds.Padding*2 >= request.Bounds.Height {
		return Placement{}, fmt.Errorf("graphview: padding leaves no interior to place into")
	}
	if !validLayout(request.Layout) {
		return Placement{}, fmt.Errorf("graphview: unknown layout %q", request.Layout)
	}
	if request.Layout == "geo" {
		// A map without a declared CRS or axis order would draw coordinates
		// nobody can safely read as a place, and an axis order the layout
		// guessed would be exactly the inference the spatial design forbids.
		// Two positions for one subject are equally malformed: the layout
		// cannot know which one was meant. Non-finite declared coordinates
		// would make the transform and every placement meaningless. All are
		// refused before anything is placed.
		if strings.TrimSpace(request.CRS) == "" {
			return Placement{}, fmt.Errorf("graphview: the geo layout draws declared coordinates; name the coordinate reference system")
		}
		if !validAxisOrder(request.AxisOrder) {
			return Placement{}, fmt.Errorf("graphview: the geo layout does not infer the axis order; declare one of %s", strings.Join(AxisOrders, ", "))
		}
		declared := make(map[modelref.Key]bool, len(request.Positions))
		for _, position := range request.Positions {
			if declared[position.Key] {
				return Placement{}, fmt.Errorf("graphview: two positions were declared for %s; declare one", position.Key.Subject.ID)
			}
			declared[position.Key] = true
			if !isFinite(position.X) || !isFinite(position.Y) {
				return Placement{}, fmt.Errorf("graphview: the declared position for %s is not a finite coordinate", position.Key.Subject.ID)
			}
		}
	}
	if request.Layout == "timeline" {
		// A view without a declared clock cannot tell a planned time from an
		// observed one, and an instant the layout guessed would be exactly
		// that inference. Two instants for one subject are equally malformed:
		// the layout cannot know which one was meant. Non-finite declared
		// instants would make the transform and every placement meaningless.
		// All are refused before anything is placed.
		if strings.TrimSpace(request.Clock) == "" {
			return Placement{}, fmt.Errorf("graphview: the timeline layout draws declared instants; name the clock they are on")
		}
		declared := make(map[modelref.Key]bool, len(request.Instants))
		for _, instant := range request.Instants {
			if declared[instant.Key] {
				return Placement{}, fmt.Errorf("graphview: two instants were declared for %s; declare one", instant.Key.Subject.ID)
			}
			declared[instant.Key] = true
			if !isFinite(instant.At) {
				return Placement{}, fmt.Errorf("graphview: the declared instant for %s is not a finite time", instant.Key.Subject.ID)
			}
		}
	}
	placement := Placement{
		SchemaVersion: SchemaVersion,
		Layout:        request.Layout,
		Bounds:        request.Bounds,
		// Copy the projection so a caller that mutates the placement's copy
		// cannot silently change the caller's own projection. A struct copy is
		// not enough: Nodes, Edges and Losses are slices and would still share
		// their backing arrays with the input.
		Projection:      copyProjection(request.Projection),
		Losses:          []Loss{},
		AuthorityLimits: append([]string(nil), request.Projection.AuthorityLimits...),
	}
	points, losses, geoFit, timeFit, placeErr := request.place()
	if placeErr != nil {
		return Placement{}, placeErr
	}
	placement.Points = points
	placement.Losses = append(placement.Losses, losses...)
	placement.Geo = geoFit
	placement.Time = timeFit
	sortLosses(placement.Losses)
	// A figure and a layout are chosen independently, but some pairs cannot
	// express the figure's claim. The pair is reported instead of refused,
	// because a caller may deliberately want a rough picture.
	if loss := figureLayoutMismatch(request.Projection.Figure, request.Layout); loss != nil {
		placement.Losses = append(placement.Losses, *loss)
		sortLosses(placement.Losses)
	}
	return placement, nil
}

// figureLayoutMismatch names the pairs this package will draw but cannot draw
// faithfully. It returns a Loss, not an error, so the picture is still produced.
func figureLayoutMismatch(figure Figure, layout string) *Loss {
	switch {
	case figure == FigureHierarchy && layout != "layered":
		return &Loss{Code: LossEdgeNotDrawable, At: "layout", Detail: "a hierarchy is drawn faithfully only by the layered layout"}
	case figure == FigureSequence && layout != "sequence":
		return &Loss{Code: LossEdgeNotDrawable, At: "layout", Detail: "a sequence is drawn faithfully only by the sequence layout"}
	case figure == FigureFlow && layout != "sequence":
		return &Loss{Code: LossEdgeNotDrawable, At: "layout", Detail: "a flow is drawn faithfully only by the sequence layout"}
	case figure == FigureState && layout != "layered":
		return &Loss{Code: LossEdgeNotDrawable, At: "layout", Detail: "a state figure is drawn faithfully only by the layered layout"}
	case figure == FigureMatrix && layout != "grid":
		return &Loss{Code: LossEdgeNotDrawable, At: "layout", Detail: "a matrix is drawn faithfully only by the grid layout"}
	case figure == FigureMap && layout != "geo":
		return &Loss{Code: LossEdgeNotDrawable, At: "layout", Detail: "a map is drawn faithfully only by the geo layout"}
	case figure == FigureTimeSeries && layout != "timeline":
		return &Loss{Code: LossEdgeNotDrawable, At: "layout", Detail: "a time-series is drawn faithfully only by the timeline layout"}
	}
	return nil
}

// place dispatches to the layout and returns the points it could place. The
// geo and timeline layouts also return what they were given and the transform
// they applied, so a consumer can map drawn points back to declared units.
func (request LayoutRequest) place() ([]Point, []Loss, *GeoFit, *TimeFit, error) {
	switch request.Layout {
	case "grid":
		points, losses := placeGrid(request)
		return points, losses, nil, nil, nil
	case "layered":
		points, losses := placeLayered(request)
		return points, losses, nil, nil, nil
	case "radial":
		points, losses := placeRadial(request)
		return points, losses, nil, nil, nil
	case "sequence":
		points, losses := placeSequence(request)
		return points, losses, nil, nil, nil
	case "geo":
		return placeGeo(request)
	case "timeline":
		points, losses, timeFit, err := placeTimeline(request)
		return points, losses, nil, timeFit, err
	}
	return nil, []Loss{{Code: LossEdgeNotDrawable, At: "layout", Detail: "no layout named " + request.Layout}}, nil, nil, nil
}

// interior returns the drawing rectangle inside the padding.
func (bounds Bounds) interior() (minX, minY, width, height float64) {
	return bounds.Padding, bounds.Padding,
		bounds.Width - 2*bounds.Padding, bounds.Height - 2*bounds.Padding
}

// placeGrid lays nodes on a square-ish grid in projection order. Projection order
// is canonical key order, so the same graph always yields the same grid.
func placeGrid(request LayoutRequest) ([]Point, []Loss) {
	nodes := request.Projection.Nodes
	minX, minY, width, height := request.Bounds.interior()
	if len(nodes) == 0 {
		return []Point{}, nil
	}
	columns := int(math.Ceil(math.Sqrt(float64(len(nodes)))))
	rows := int(math.Ceil(float64(len(nodes)) / float64(columns)))
	stepX := width / float64(max(columns-1, 1))
	stepY := height / float64(max(rows-1, 1))
	points := make([]Point, 0, len(nodes))
	for position, node := range nodes {
		column, row := position%columns, position/columns
		x := minX + float64(column)*stepX
		y := minY + float64(row)*stepY
		if len(nodes) == 1 {
			x, y = minX+width/2, minY+height/2
		}
		points = append(points, Point{ID: node.ID, X: round(x), Y: round(y)})
	}
	return points, request.spacingLosses(points)
}

// placeLayered lays nodes in layers by longest path from a root, which is what a
// hierarchy figure needs. Nodes in a cycle share a layer, because no longest path
// exists through a cycle; the cycle is reported by the graph operations, not
// hidden here.
func placeLayered(request LayoutRequest) ([]Point, []Loss) {
	nodes := request.Projection.Nodes
	minX, minY, width, height := request.Bounds.interior()
	if len(nodes) == 0 {
		return []Point{}, nil
	}
	layer := layeredDepths(request.Projection)
	maxLayer := 0
	for _, depth := range layer {
		if depth > maxLayer {
			maxLayer = depth
		}
	}
	byLayer := make(map[int][]string, maxLayer+1)
	for _, node := range nodes {
		byLayer[layer[node.ID]] = append(byLayer[layer[node.ID]], node.ID)
	}
	stepY := 0.0
	if maxLayer > 0 {
		stepY = height / float64(maxLayer)
	}
	points := make([]Point, 0, len(nodes))
	var losses []Loss
	for depth := 0; depth <= maxLayer; depth++ {
		ids := byLayer[depth]
		if len(ids) == 0 {
			continue
		}
		stepX := 0.0
		if len(ids) > 1 {
			stepX = width / float64(len(ids)-1)
		}
		for position, id := range ids {
			x := minX + width/2
			if len(ids) > 1 {
				x = minX + float64(position)*stepX
			}
			points = append(points, Point{ID: id, X: round(x), Y: round(minY + float64(depth)*stepY)})
		}
	}
	losses = append(losses, request.spacingLosses(points)...)
	sort.SliceStable(points, func(i, j int) bool { return points[i].ID < points[j].ID })
	return points, losses
}

// layeredDepths computes the longest-path layer of each node. A node on a cycle
// is given the layer at which the search first reached it, and its back edges are
// ignored for layering; the projection already names the cycle as a loss when the
// figure cannot show it.
func layeredDepths(projection Projection) map[string]int {
	layer := make(map[string]int, len(projection.Nodes))
	for _, node := range projection.Nodes {
		layer[node.ID] = 0
	}
	// Longest path by repeated relaxation over the edges in a fixed order. The
	// node count is a bound on the longest simple path, so the loop terminates
	// even with a cycle: a cycle's back edges never improve a node that is
	// already on it.
	outgoing := make(map[string][]string, len(projection.Nodes))
	for _, edge := range projection.Edges {
		outgoing[edge.From] = append(outgoing[edge.From], edge.To)
	}
	for _, ids := range outgoing {
		sort.Strings(ids)
	}
	for pass := 0; pass < len(projection.Nodes); pass++ {
		changed := false
		for _, node := range projection.Nodes {
			for _, target := range outgoing[node.ID] {
				if next := layer[node.ID] + 1; next > layer[target] {
					layer[target] = next
					changed = true
				}
			}
		}
		if !changed {
			break
		}
	}
	return layer
}

// placeRadial places the first node at the centre and the rest on rings by
// shortest distance from it. It is a network layout for views where one subject
// is the focus.
func placeRadial(request LayoutRequest) ([]Point, []Loss) {
	nodes := request.Projection.Nodes
	minX, minY, width, height := request.Bounds.interior()
	if len(nodes) == 0 {
		return []Point{}, nil
	}
	centreX, centreY := minX+width/2, minY+height/2
	points := []Point{{ID: nodes[0].ID, X: round(centreX), Y: round(centreY)}}
	if len(nodes) == 1 {
		return points, nil
	}
	ring := radialRings(request.Projection, nodes[0].ID)
	maxRing := 0
	for _, depth := range ring {
		if depth > maxRing {
			maxRing = depth
		}
	}
	byRing := make(map[int][]string, maxRing)
	for _, node := range nodes[1:] {
		depth := ring[node.ID]
		if depth == 0 {
			// Not reachable from the centre along the shown edges. It is placed
			// on the outermost ring and named, rather than left out.
			depth = maxRing + 1
		}
		byRing[depth] = append(byRing[depth], node.ID)
	}
	radiusStep := math.Min(width, height) / 2 / float64(maxRing+1)
	var losses []Loss
	for depth := 1; depth <= maxRing+1; depth++ {
		ids := byRing[depth]
		sort.Strings(ids)
		for position, id := range ids {
			angle := 2 * math.Pi * float64(position) / float64(len(ids))
			radius := radiusStep * float64(depth)
			points = append(points, Point{
				ID: id,
				X:  round(centreX + radius*math.Cos(angle)),
				Y:  round(centreY + radius*math.Sin(angle)),
			})
		}
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].ID < points[j].ID })
	return points, losses
}

// radialRings returns the shortest distance from the centre along shown edges.
func radialRings(projection Projection, centre string) map[string]int {
	ring := make(map[string]int, len(projection.Nodes))
	for _, node := range projection.Nodes {
		ring[node.ID] = -1
	}
	ring[centre] = 0
	outgoing := make(map[string][]string, len(projection.Nodes))
	for _, edge := range projection.Edges {
		outgoing[edge.From] = append(outgoing[edge.From], edge.To)
	}
	frontier := []string{centre}
	for depth := 1; len(frontier) > 0; depth++ {
		var next []string
		for _, id := range frontier {
			for _, target := range outgoing[id] {
				if ring[target] >= 0 {
					continue
				}
				ring[target] = depth
				next = append(next, target)
			}
		}
		frontier = next
	}
	for id, depth := range ring {
		if depth < 0 {
			ring[id] = 0
		}
	}
	return ring
}

// placeSequence places nodes in one row in projection order. It is the layout a
// sequence figure needs: one axis, no branching.
func placeSequence(request LayoutRequest) ([]Point, []Loss) {
	nodes := request.Projection.Nodes
	minX, minY, width, height := request.Bounds.interior()
	if len(nodes) == 0 {
		return []Point{}, nil
	}
	step := 0.0
	if len(nodes) > 1 {
		step = width / float64(len(nodes)-1)
	}
	points := make([]Point, 0, len(nodes))
	for position, node := range nodes {
		x := minX + float64(position)*step
		if len(nodes) == 1 {
			x = minX + width/2
		}
		points = append(points, Point{ID: node.ID, X: round(x), Y: round(minY + height/2)})
	}
	return points, request.spacingLosses(points)
}

// placeGeo places every subject that the caller declared a position for, at the
// uniform transform of that declared position, and names every subject it was
// given no position for. It never computes a position, never swaps an axis, and
// never applies a non-uniform transform: a map that quietly stretched one axis
// would redraw the geography while looking like the caller's declaration.
//
// The transform is written relative to the declared minimum of the placed
// subjects and scales that relative extent into the bounds' interior, so a
// subject far from the declared origin is not scaled through a huge
// intermediate value. The fit (scale, origin, offset) is recorded in the
// returned GeoFit so a consumer can map a drawn point back to declared units.
// Subjects without a declared position get no point and one position-missing
// loss each; an edge with such an endpoint then has no point at one end, which
// the renderer input refuses rather than drawing a dangling line.
func placeGeo(request LayoutRequest) ([]Point, []Loss, *GeoFit, *TimeFit, error) {
	nodes := request.Projection.Nodes
	minX, minY, width, height := request.Bounds.interior()
	declared := make(map[modelref.Key]DeclaredPosition, len(request.Positions))
	for _, position := range request.Positions {
		declared[position.Key] = position
	}
	// Placed carries the surface ID next to its declared position: resolving
	// the ID again per point would walk the whole node list for each subject.
	type placedPosition struct {
		id       string
		position DeclaredPosition
	}
	points := make([]Point, 0, len(nodes))
	var losses []Loss
	placed := make([]placedPosition, 0, len(nodes))
	for _, node := range nodes {
		position, ok := declared[node.Key]
		if !ok {
			losses = append(losses, Loss{
				Code: LossPositionMissing, At: node.ID,
				Detail: "no position was declared for this subject; the map does not invent one",
			})
			continue
		}
		placed = append(placed, placedPosition{id: node.ID, position: position})
	}
	if len(placed) == 0 {
		return []Point{}, losses, &GeoFit{
			CRS:       request.CRS,
			AxisOrder: request.AxisOrder,
			Scale:     0,
		}, nil, nil
	}
	minDeclX, maxDeclX := placed[0].position.X, placed[0].position.X
	minDeclY, maxDeclY := placed[0].position.Y, placed[0].position.Y
	for _, entry := range placed {
		minDeclX = math.Min(minDeclX, entry.position.X)
		maxDeclX = math.Max(maxDeclX, entry.position.X)
		minDeclY = math.Min(minDeclY, entry.position.Y)
		maxDeclY = math.Max(maxDeclY, entry.position.Y)
	}
	spanX, spanY := maxDeclX-minDeclX, maxDeclY-minDeclY
	var scale float64
	switch {
	case spanX > 0 && spanY > 0:
		scale = math.Min(width/spanX, height/spanY)
	case spanX > 0:
		scale = width / spanX
	case spanY > 0:
		scale = height / spanY
	default:
		// Every declared subject sits at one point: there is no extent to
		// fit, so the transform keeps the declared units and centres the one
		// point. This is a magnification of 1, not a no-op — the centring
		// translation is part of the recorded transform.
		scale = 1
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		// A span so small that the fit overflows, or so extreme that the
		// difference overflows: the transform is not representable, and
		// drawing it would be a lie about the geography. A positive micro
		// span is refused exactly like a zero span would have been mistaken
		// for, because the two mean different geographies.
		return nil, nil, nil, nil, fmt.Errorf("graphview: the declared extent cannot be fitted into these bounds")
	}
	// The rounded division can multiply the span back to a hair above the
	// interior extent, which would put the far end past the bounds. Step the
	// scale down until the fitted extent fits, so every placed point stays
	// inside without clamping the drawing.
	for (spanX > 0 && scale*spanX > width) || (spanY > 0 && scale*spanY > height) {
		scale = math.Nextafter(scale, 0)
		if scale <= 0 {
			return nil, nil, nil, nil, fmt.Errorf("graphview: the declared extent cannot be fitted into these bounds")
		}
	}
	contentW := scale * spanX
	contentH := scale * spanY
	offsetX := minX + (width-contentW)/2
	offsetY := minY + (height-contentH)/2
	for _, entry := range placed {
		// The geo layout does NOT round the drawn point to three decimals.
		// The rounding chain round(v*1000)/1000 multiplies, integer-rounds and
		// divides, and each step rounds: at large coordinates its error
		// exceeds the half-thousandth the reverse map would have to promise,
		// and no bound follows from it. The unrounded transform output is
		// exactly what GeoFit records, so the reverse map carries only the
		// ordinary floating-point error of the recorded arithmetic.
		// Determinism does not need the rounding: the same input computes the
		// same binary64 value on every run.
		x := offsetX + scale*(entry.position.X-minDeclX)
		y := offsetY + scale*(entry.position.Y-minDeclY)
		if !isFinite(x) || !isFinite(y) {
			// A huge declared extent can survive the fit in declared units
			// yet overflow the drawing precision; drawing it would produce a
			// placement no renderer or JSON document can carry.
			return nil, nil, nil, nil, fmt.Errorf("graphview: the fitted coordinates are not representable at drawing precision")
		}
		// Floating-point arithmetic on a canvas at its representational limit
		// can place an edge-of-extent point a fraction of a unit past the
		// canvas edge; pulling it back keeps every drawn point inside the
		// canvas bounds, and the adjustment is within the canvas' own ulp.
		if x < 0 {
			x = 0
		} else if x > request.Bounds.Width {
			x = request.Bounds.Width
		}
		if y < 0 {
			y = 0
		} else if y > request.Bounds.Height {
			y = request.Bounds.Height
		}
		points = append(points, Point{ID: entry.id, X: x, Y: y})
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].ID < points[j].ID })
	losses = append(losses, request.spacingLosses(points)...)
	return points, losses, &GeoFit{
		CRS:       request.CRS,
		AxisOrder: request.AxisOrder,
		Scale:     scale,
		OriginX:   minDeclX,
		OriginY:   minDeclY,
		OffsetX:   offsetX,
		OffsetY:   offsetY,
	}, nil, nil
}

// placeTimeline places every subject that the caller declared an instant for,
// along one time axis in the order the declared clock says, and names every
// subject it was given no instant for. It never computes an instant, never
// converts the clock, and never reorders the axis by anything but the declared
// time: a view that quietly ordered subjects by their identifiers would
// redraw the sequence while looking like the caller's declaration.
//
// The transform is written relative to the declared minimum of the placed
// subjects and scales that relative extent into the bounds' interior, so an
// instant far from the declared origin is not scaled through a huge
// intermediate value. The fit (scale, origin, offset) is recorded in the
// returned TimeFit so a consumer can map a drawn point back to declared
// instants. Subjects without a declared instant get no point and one
// time-missing loss each; an edge with such an endpoint then has no point at
// one end, which the renderer input refuses rather than drawing a dangling
// line. Subjects declared at the same instant share their x: co-occurrence is
// what the declaration says, not a collision to spread apart.
func placeTimeline(request LayoutRequest) ([]Point, []Loss, *TimeFit, error) {
	nodes := request.Projection.Nodes
	minX, minY, width, height := request.Bounds.interior()
	declared := make(map[modelref.Key]DeclaredInstant, len(request.Instants))
	for _, instant := range request.Instants {
		declared[instant.Key] = instant
	}
	type placedInstant struct {
		id      string
		instant DeclaredInstant
	}
	points := make([]Point, 0, len(nodes))
	var losses []Loss
	placed := make([]placedInstant, 0, len(nodes))
	for _, node := range nodes {
		instant, ok := declared[node.Key]
		if !ok {
			losses = append(losses, Loss{
				Code: LossTimeMissing, At: node.ID,
				Detail: "no instant was declared for this subject; the view does not invent one",
			})
			continue
		}
		placed = append(placed, placedInstant{id: node.ID, instant: instant})
	}
	if len(placed) == 0 {
		return []Point{}, losses, &TimeFit{
			Clock: request.Clock,
			Scale: 0,
		}, nil
	}
	minAt, maxAt := placed[0].instant.At, placed[0].instant.At
	for _, entry := range placed {
		minAt = math.Min(minAt, entry.instant.At)
		maxAt = math.Max(maxAt, entry.instant.At)
	}
	span := maxAt - minAt
	var scale float64
	if span > 0 {
		scale = width / span
	} else {
		// Every declared subject sits at one instant: there is no extent to
		// fit, so the transform keeps the declared units and centres the
		// points. This is a magnification of 1, not a no-op — the centring
		// translation is part of the recorded transform.
		scale = 1
	}
	if math.IsNaN(scale) || math.IsInf(scale, 0) || scale <= 0 {
		// A span so small that the fit overflows, or so extreme that the
		// difference overflows: the transform is not representable, and
		// drawing it would be a lie about the sequence. A positive micro span
		// is refused exactly like a zero span would have been mistaken for,
		// because the two mean different sequences.
		return nil, nil, nil, fmt.Errorf("graphview: the declared extent cannot be fitted into these bounds")
	}
	// The rounded division can multiply the span back to a hair above the
	// interior extent, which would put the far end past the bounds. Step the
	// scale down until the fitted extent fits, so every placed point stays
	// inside without clamping the drawing.
	for span > 0 && scale*span > width {
		scale = math.Nextafter(scale, 0)
		if scale <= 0 {
			return nil, nil, nil, fmt.Errorf("graphview: the declared extent cannot be fitted into these bounds")
		}
	}
	contentW := scale * span
	offsetX := minX + (width-contentW)/2
	centerY := minY + height/2
	for _, entry := range placed {
		// The timeline layout does NOT round the drawn point, for the same
		// reason the geo layout does not: the rounding chain has no error
		// bound at large coordinates, and the unrounded transform output is
		// exactly what TimeFit records.
		x := offsetX + scale*(entry.instant.At-minAt)
		if !isFinite(x) {
			return nil, nil, nil, fmt.Errorf("graphview: the fitted coordinates are not representable at drawing precision")
		}
		if x < 0 {
			x = 0
		} else if x > request.Bounds.Width {
			x = request.Bounds.Width
		}
		points = append(points, Point{ID: entry.id, X: x, Y: centerY})
	}
	sort.SliceStable(points, func(i, j int) bool { return points[i].ID < points[j].ID })
	losses = append(losses, request.spacingLosses(points)...)
	return points, losses, &TimeFit{
		Clock:    request.Clock,
		Scale:    scale,
		OriginAt: minAt,
		OffsetX:  offsetX,
	}, nil
}

// spacingLosses reports that points are closer together than the caller asked
// for. It does not move them: a layout that silently re-spaced would make the
// requested spacing meaningless.
func (request LayoutRequest) spacingLosses(points []Point) []Loss {
	if request.NodeSpacing <= 0 || len(points) < 2 {
		return nil
	}
	closest := math.Inf(1)
	for i := 0; i < len(points); i++ {
		for j := i + 1; j < len(points); j++ {
			distance := math.Hypot(points[i].X-points[j].X, points[i].Y-points[j].Y)
			if distance < closest {
				closest = distance
			}
		}
	}
	if closest >= request.NodeSpacing {
		return nil
	}
	return []Loss{{
		Code: LossNodeLimit, At: "layout",
		Detail: fmt.Sprintf("the closest pair is %.1f apart, below the requested %.1f", closest, request.NodeSpacing),
	}}
}

// round trims coordinates to three decimals so the same layout reproduces the
// same text and a comparison of two renders is not defeated by float noise.
func round(value float64) float64 {
	return math.Round(value*1000) / 1000
}

// copyProjection deep-copies the slices of a projection. It exists because a
// Placement embeds a Projection, and a shallow copy would let a caller that
// edits one copy's Nodes change the other's.
func copyProjection(projection Projection) Projection {
	copied := projection
	copied.Nodes = append([]Node(nil), projection.Nodes...)
	copied.Edges = append([]Edge(nil), projection.Edges...)
	copied.Losses = append([]Loss(nil), projection.Losses...)
	copied.Roots = append([]modelref.Key(nil), projection.Roots...)
	copied.SkippedEdges = append([]modelref.SkippedEdge(nil), projection.SkippedEdges...)
	copied.AuthorityLimits = append([]string(nil), projection.AuthorityLimits...)
	return copied
}

// validLayout reports whether a layout name is in the closed set.
func validLayout(layout string) bool {
	for _, known := range Layouts {
		if layout == known {
			return true
		}
	}
	return false
}

// validAxisOrder reports whether the axis-order declaration is in the closed
// set. An unknown order is a malformed request, not a free-form string, so a
// typo cannot silently mean "the layout guessed".
func validAxisOrder(axisOrder string) bool {
	for _, known := range AxisOrders {
		if axisOrder == known {
			return true
		}
	}
	return false
}

// isFinite reports whether the coordinate is a number a placement can carry. A
// NaN or an infinity would make the transform and every placed point meaningless.
func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}

// PointFor returns the point of one node and whether the layout placed it.
func (p Placement) PointFor(id string) (Point, bool) {
	for _, point := range p.Points {
		if point.ID == id {
			return point, true
		}
	}
	return Point{}, false
}

// UnplacedNodes names the nodes the layout produced no point for. An empty list
// means every shown node has a coordinate; it does not mean the layout was
// faithful to the figure.
func (p Placement) UnplacedNodes() []string {
	placed := make(map[string]bool, len(p.Points))
	for _, point := range p.Points {
		placed[point.ID] = true
	}
	var out []string
	for _, node := range p.Projection.Nodes {
		if !placed[node.ID] {
			out = append(out, node.ID)
		}
	}
	return out
}

// RendererInput converts a placement to the shape the read-only SVG reference
// accepts (reference/tei-studio-graph/graph.ts: width, height, nodes with
// id/label/x/y, edges with id/source/target/label). It is an adapter, not a
// renderer: this package never touches a DOM.
//
// The conversion refuses rather than guesses: an edge whose endpoints were not
// both placed would be a dangling line, so the returned error names it.
func RendererInput(placement Placement) (RendererInputValue, error) {
	value := RendererInputValue{
		Width:  placement.Bounds.Width,
		Height: placement.Bounds.Height,
		Nodes:  make([]RendererNode, 0, len(placement.Points)),
		Edges:  make([]RendererEdge, 0, len(placement.Projection.Edges)),
	}
	labels := make(map[string]string, len(placement.Projection.Nodes))
	for _, node := range placement.Projection.Nodes {
		labels[node.ID] = node.Label
	}
	placed := make(map[string]bool, len(placement.Points))
	for _, point := range placement.Points {
		placed[point.ID] = true
		value.Nodes = append(value.Nodes, RendererNode{
			ID:    point.ID,
			Label: labels[point.ID],
			X:     point.X,
			Y:     point.Y,
		})
	}
	sort.SliceStable(value.Nodes, func(i, j int) bool { return value.Nodes[i].ID < value.Nodes[j].ID })
	for _, edge := range placement.Projection.Edges {
		if !placed[edge.From] || !placed[edge.To] {
			return RendererInputValue{}, fmt.Errorf("graphview: edge %s has an endpoint without a point", edge.ID)
		}
		value.Edges = append(value.Edges, RendererEdge{
			ID: edge.ID, Source: edge.From, Target: edge.To, Label: edge.Relation,
		})
	}
	return value, nil
}

// RendererInputValue mirrors the reference renderer's GraphInput. It is a copy of
// that shape on purpose: the reference is a TypeScript module this package must
// not depend on, and a shared type would tie the Go core to a UI reference.
type RendererInputValue struct {
	Width  float64        `json:"width"`
	Height float64        `json:"height"`
	Nodes  []RendererNode `json:"nodes"`
	Edges  []RendererEdge `json:"edges"`
}

// RendererNode is one node as the reference renderer expects it.
type RendererNode struct {
	ID    string  `json:"id"`
	Label string  `json:"label"`
	X     float64 `json:"x"`
	Y     float64 `json:"y"`
}

// RendererEdge is one edge as the reference renderer expects it.
type RendererEdge struct {
	ID     string `json:"id"`
	Source string `json:"source"`
	Target string `json:"target"`
	Label  string `json:"label,omitempty"`
}

// FigureOf returns the figure the projection was built for. It is a convenience
// so a consumer does not reach into the struct for one field.
func (p Projection) FigureOf() Figure { return p.Figure }

// NodeByID looks a node up by surface ID. Surface IDs are unique within one
// projection; the bool distinguishes "no such node" from a zero Node.
func (p Projection) NodeByID(id string) (Node, bool) {
	for _, node := range p.Nodes {
		if node.ID == id {
			return node, true
		}
	}
	return Node{}, false
}

// KeyOf resolves a surface ID back to the qualified key it was derived from. A
// consumer uses this to pass a real Inspect argument; it must never pass the
// surface ID itself. The second return distinguishes a miss from a zero key.
func KeyOf(projection Projection, surfaceID string) (modelref.Key, bool) {
	node, found := projection.NodeByID(surfaceID)
	if !found {
		return modelref.Key{}, false
	}
	return node.Key, true
}

// EqualProjection reports whether two projections say the same thing. It treats
// a nil slice and an empty one as the same view, because they carry the same
// information; reflect.DeepEqual does not, and a layout that copies a slice can
// turn a nil into an empty one without changing what the view says.
//
// It compares the fields a reader sees: the figure, the graph the view came from,
// the shown nodes with their labels and qualified keys, the drawn edges, and the
// losses. It does not compare coordinates, because a projection has none.
func EqualProjection(a, b Projection) bool {
	if a.SchemaVersion != b.SchemaVersion || a.Authority != b.Authority ||
		a.Figure != b.Figure || a.GraphFingerprint != b.GraphFingerprint ||
		a.Direction != b.Direction || a.Depth != b.Depth || a.NodeLimit != b.NodeLimit {
		return false
	}
	if !equalKeys(a.Roots, b.Roots) {
		return false
	}
	if !equalStrings(a.AuthorityLimits, b.AuthorityLimits) {
		return false
	}
	if len(a.Nodes) != len(b.Nodes) || len(a.Edges) != len(b.Edges) || len(a.Losses) != len(b.Losses) {
		return false
	}
	for index := range a.Nodes {
		if a.Nodes[index] != b.Nodes[index] {
			return false
		}
	}
	for index := range a.Edges {
		if a.Edges[index].ID != b.Edges[index].ID ||
			a.Edges[index].From != b.Edges[index].From ||
			a.Edges[index].To != b.Edges[index].To ||
			a.Edges[index].Relation != b.Edges[index].Relation ||
			a.Edges[index].Label != b.Edges[index].Label ||
			a.Edges[index].Source != b.Edges[index].Source ||
			a.Edges[index].Target != b.Edges[index].Target {
			return false
		}
	}
	for index := range a.Losses {
		if a.Losses[index] != b.Losses[index] {
			return false
		}
	}
	return true
}

// equalKeys compares two key slices as sequences, treating nil and empty alike.
func equalKeys(a, b []modelref.Key) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}

// equalStrings compares two string slices as sequences, treating nil and empty
// alike.
func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for index := range a {
		if a[index] != b[index] {
			return false
		}
	}
	return true
}
