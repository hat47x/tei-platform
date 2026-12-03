package main

import (
	"io"
	"strings"

	"tei/internal/graphview"
	"tei/internal/operations"
)

// The graph command is the read-only surface of the four view layers: it reads
// the same typed candidate graph `trace` reads, projects it into one figure, and
// optionally lays it out. It never writes a Source, never records acceptance and
// never returns a coordinate as meaning.
//
// Two decisions shape the surface:
//
//   - The projection is always the whole typed graph. A caller selects what to
//     see through the figure, not through a second selector that could disagree
//     with `trace`'s notion of a subject. Rooted selections stay available in the
//     Go package for a future command that can cite a subject the same way
//     `trace` does.
//   - Coordinates are only produced when a layout is requested and a size is
//     given. Without them the answer is the projection alone, so a caller that
//     only wants "what would this figure show" does not have to invent a canvas.
const graphCommandName = "graph"

// graphReport is the command result. It carries the projection and, when a
// layout was requested, the placed view.
type graphReport struct {
	Projection graphview.Projection `json:"projection"`
	Placement  *graphview.Placement `json:"placement,omitempty"`
}

// graphJSON projects a Workspace graph and optionally lays it out.
//
// The figure is required and must be one of the closed set. The layout is
// optional; a layout without positive width and height is refused rather than
// defaulted, because a defaulted canvas would silently place nodes at
// coordinates nobody chose.
func graphJSON(out io.Writer, workspacePath, figure, layout string, width, height, padding float64, extraArgs int) (int, error) {
	if workspacePath == "" {
		return resultInvalidArgument(out, graphCommandName, "graph requires -workspace")
	}
	if figure == "" {
		return resultInvalidArgument(out, graphCommandName, "graph requires -figure")
	}
	if extraArgs != 0 {
		return resultInvalidArgument(out, graphCommandName, "graph does not accept positional arguments")
	}
	if layout != "" {
		if width <= 0 || height <= 0 {
			return resultInvalidArgument(out, graphCommandName, "graph requires positive -width and -height when -layout is given")
		}
		if padding < 0 {
			return resultInvalidArgument(out, graphCommandName, "graph requires a non-negative -padding")
		}
	}
	if !graphview.ValidFigure(graphview.Figure(figure)) {
		return resultInvalidArgument(out, graphCommandName,
			"graph requires -figure to be one of "+strings.Join(graphview.FigureNames(), ", "))
	}
	projected, err := operations.ProjectWorkspaceGraph(workspacePath, graphview.Figure(figure))
	if err != nil {
		return resultLoadFailure(out, graphCommandName, err)
	}
	report := graphReport{Projection: projected}
	if layout != "" {
		placement, err := graphview.Lay(graphview.LayoutRequest{
			Projection: projected,
			Layout:     layout,
			Bounds:     graphview.Bounds{Width: width, Height: height, Padding: padding},
		})
		if err != nil {
			return resultInvalidArgument(out, graphCommandName, err.Error())
		}
		report.Placement = &placement
	}
	return emitResult(out, resultEnvelope(graphCommandName, "", report), 0)
}
