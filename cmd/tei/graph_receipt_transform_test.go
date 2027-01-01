package main

import (
	"fmt"
	"strings"
	"testing"

	"tei/internal/graphview"
	"tei/internal/modelref"
	"tei/internal/operations"
	"tei/internal/subject"
	"tei/tools/reference-graph-declarations"
)

// The receipt records the declaration values a document was made from; the
// placement records the values it applied. Nothing compared the two, so a run
// could hold a receipt saying "EPSG:4326" while the picture was drawn with
// something else and both documents would look right on their own.
//
// These tests close that link: a helper compares the receipt's declared values
// with the transform the layout recorded, and the tests prove the helper accepts
// a consistent run and names the field that differs otherwise.

// checkReceiptMatchesTransform compares what the receipt recorded with what the
// layout applied, returning the first disagreement. It reads the transform, not
// the request: a layout that recorded a different value than it was given would
// otherwise agree with a caller who repeated their own request.
func checkReceiptMatchesTransform(receipt graphdecls.Receipt, placement graphview.Placement) error {
	switch placement.Layout {
	case "geo":
		if placement.Geo == nil {
			return fmt.Errorf("a geo placement carries no transform, so the receipt cannot be checked against it")
		}
		if placement.Geo.CRS != receipt.Declarations.CRS {
			return fmt.Errorf("the receipt declares CRS %q, the placement applied %q",
				receipt.Declarations.CRS, placement.Geo.CRS)
		}
		if placement.Geo.AxisOrder != receipt.Declarations.AxisOrder {
			return fmt.Errorf("the receipt declares axis order %q, the placement applied %q",
				receipt.Declarations.AxisOrder, placement.Geo.AxisOrder)
		}
	case "timeline":
		if placement.Time == nil {
			return fmt.Errorf("a timeline placement carries no transform, so the receipt cannot be checked against it")
		}
		if placement.Time.Clock != receipt.Declarations.Clock {
			return fmt.Errorf("the receipt declares clock %q, the placement applied %q",
				receipt.Declarations.Clock, placement.Time.Clock)
		}
	default:
		// A layout that places by itself has no declared value to record, so a
		// receipt for it declares none and there is nothing to compare.
		if receipt.Declarations.CRS != "" || receipt.Declarations.AxisOrder != "" || receipt.Declarations.Clock != "" {
			return fmt.Errorf("the receipt declares %q/%q/%q for a %s placement, which applies no declared value",
				receipt.Declarations.CRS, receipt.Declarations.AxisOrder, receipt.Declarations.Clock, placement.Layout)
		}
	}
	return nil
}

// declaredDocument builds one document for a projection: a grid of positions and
// instants, with the declarations the layouts require.
func declaredDocument(projection graphview.Projection) graphdecls.Document {
	var document graphdecls.Document
	document.CRS = "EPSG:4326"
	document.AxisOrder = graphview.AxisOrderLatLon
	document.Clock = "unix-seconds-utc"
	for index, node := range projection.Nodes {
		document.Positions = append(document.Positions, graphdecls.Position{
			Scope: node.Key.Scope, Kind: node.Key.Subject.Kind, ID: node.Key.Subject.ID,
			X: float64(index), Y: float64(index % 10),
		})
		document.Instants = append(document.Instants, graphdecls.Instant{
			Scope: node.Key.Scope, Kind: node.Key.Subject.Kind, ID: node.Key.Subject.ID,
			At: float64(index * 10),
		})
	}
	document.Sort()
	return document
}

// TestTheReceiptAgreesWithTheTransformTheLayoutApplied is the acceptance of the
// link: a run whose receipt and transform agree passes the check.
func TestTheReceiptAgreesWithTheTransformTheLayoutApplied(t *testing.T) {
	mapProjection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureMap, "default")
	if err != nil {
		t.Fatalf("project the map figure: %v", err)
	}
	timeSeriesProjection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureTimeSeries, "default")
	if err != nil {
		t.Fatalf("project the time-series figure: %v", err)
	}
	document := declaredDocument(mapProjection)
	receipt, err := graphdecls.MakeReceipt(document, graphdecls.SourceIdentity{Kind: graphdecls.SourceTSV, Name: "declarations.tsv"})
	if err != nil {
		t.Fatalf("make the receipt: %v", err)
	}

	// The geo pair: the placement applies the CRS and axis order the receipt
	// recorded.
	geoRequest := graphview.LayoutRequest{
		Projection: mapProjection,
		Layout:     "geo",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
		CRS:        document.CRS,
		AxisOrder:  document.AxisOrder,
	}
	for _, position := range document.Positions {
		geoRequest.Positions = append(geoRequest.Positions, graphview.DeclaredPosition{
			Key: modelref.Key{Scope: position.Scope, Subject: subject.Subject{Kind: position.Kind, ID: position.ID}},
			X:   position.X, Y: position.Y,
		})
	}
	geoPlacement, err := graphview.Lay(geoRequest)
	if err != nil {
		t.Fatalf("lay geo: %v", err)
	}
	if err := checkReceiptMatchesTransform(receipt, geoPlacement); err != nil {
		t.Fatalf("a consistent geo run was refused: %v", err)
	}

	// The timeline pair: the same receipt's clock is the one applied.
	timelineRequest := graphview.LayoutRequest{
		Projection: timeSeriesProjection,
		Layout:     "timeline",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
		Clock:      document.Clock,
	}
	for _, instant := range document.Instants {
		timelineRequest.Instants = append(timelineRequest.Instants, graphview.DeclaredInstant{
			Key: modelref.Key{Scope: instant.Scope, Subject: subject.Subject{Kind: instant.Kind, ID: instant.ID}},
			At:  instant.At,
		})
	}
	timelinePlacement, err := graphview.Lay(timelineRequest)
	if err != nil {
		t.Fatalf("lay timeline: %v", err)
	}
	if err := checkReceiptMatchesTransform(receipt, timelinePlacement); err != nil {
		t.Fatalf("a consistent timeline run was refused: %v", err)
	}

	// A layout that places by itself applies no declared value, so a receipt that
	// declares one for it cannot be checked and is refused rather than silently
	// accepted.
	gridPlacement, err := graphview.Lay(graphview.LayoutRequest{
		Projection: mapProjection,
		Layout:     "grid",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
	})
	if err != nil {
		t.Fatalf("lay grid: %v", err)
	}
	if err := checkReceiptMatchesTransform(receipt, gridPlacement); err == nil {
		t.Fatal("a receipt that declares values for a grid placement was accepted")
	}
}

// TestTheCheckNamesTheFieldThatDiffers proves the check has teeth: a placement
// given a different clock than the receipt declares is refused, and the refusal
// names both values.
func TestTheCheckNamesTheFieldThatDiffers(t *testing.T) {
	projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureTimeSeries, "default")
	if err != nil {
		t.Fatalf("project the time-series figure: %v", err)
	}
	document := declaredDocument(projection)
	receipt, err := graphdecls.MakeReceipt(document, graphdecls.SourceIdentity{Kind: graphdecls.SourceTSV, Name: "declarations.tsv"})
	if err != nil {
		t.Fatalf("make the receipt: %v", err)
	}
	// The layout is given a clock the receipt does not declare: the caller used
	// one value to record and another to draw.
	request := graphview.LayoutRequest{
		Projection: projection,
		Layout:     "timeline",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
		Clock:      "unix-milliseconds-utc",
	}
	for _, instant := range document.Instants {
		request.Instants = append(request.Instants, graphview.DeclaredInstant{
			Key: modelref.Key{Scope: instant.Scope, Subject: subject.Subject{Kind: instant.Kind, ID: instant.ID}},
			At:  instant.At,
		})
	}
	placement, err := graphview.Lay(request)
	if err != nil {
		t.Fatalf("lay timeline: %v", err)
	}
	err = checkReceiptMatchesTransform(receipt, placement)
	if err == nil {
		t.Fatal("a placement drawn with a clock the receipt does not declare was accepted")
	}
	message := err.Error()
	if !strings.Contains(message, "unix-seconds-utc") || !strings.Contains(message, "unix-milliseconds-utc") {
		t.Fatalf("the refusal does not name both clocks: %v", err)
	}
}

// The same check for the geo declarations: a different axis order is refused and
// named.
func TestTheCheckNamesTheAxisOrderThatDiffers(t *testing.T) {
	projection, _, err := operations.ProjectWorkspaceGraphInScope(realGraphWorkspace, graphview.FigureMap, "default")
	if err != nil {
		t.Fatalf("project the map figure: %v", err)
	}
	document := declaredDocument(projection)
	receipt, err := graphdecls.MakeReceipt(document, graphdecls.SourceIdentity{Kind: graphdecls.SourceTSV, Name: "declarations.tsv"})
	if err != nil {
		t.Fatalf("make the receipt: %v", err)
	}
	request := graphview.LayoutRequest{
		Projection: projection,
		Layout:     "geo",
		Bounds:     graphview.Bounds{Width: 1200, Height: 800, Padding: 40},
		CRS:        document.CRS,
		AxisOrder:  graphview.AxisOrderLonLat, // the receipt declares lat-lon
	}
	for _, position := range document.Positions {
		request.Positions = append(request.Positions, graphview.DeclaredPosition{
			Key: modelref.Key{Scope: position.Scope, Subject: subject.Subject{Kind: position.Kind, ID: position.ID}},
			X:   position.X, Y: position.Y,
		})
	}
	placement, err := graphview.Lay(request)
	if err != nil {
		t.Fatalf("lay geo: %v", err)
	}
	err = checkReceiptMatchesTransform(receipt, placement)
	if err == nil {
		t.Fatal("a placement drawn with an axis order the receipt does not declare was accepted")
	}
	message := err.Error()
	if !strings.Contains(message, graphview.AxisOrderLatLon) || !strings.Contains(message, graphview.AxisOrderLonLat) {
		t.Fatalf("the refusal does not name both axis orders: %v", err)
	}
}
