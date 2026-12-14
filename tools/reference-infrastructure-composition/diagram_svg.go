package main

import (
	"fmt"
	"strings"
)

// SVG layout constants. The drawing is a pure function of the plan: columns
// follow the plan's target order, placements follow the order the plan already
// sorted, and every coordinate is an integer, so two runs over the same plan
// produce the same bytes.
const (
	svgMargin          = 24
	svgAppWidth        = 190
	svgAppHeight       = 64
	svgColumnWidth     = 300
	svgHeaderHeight    = 44
	svgRowHeight       = 22
	svgPlacementHeight = 46
	svgColumnGap       = 40
)

// svgColorForVerdict returns the header fill and stroke colour for one verdict.
func svgColorForVerdict(verdict Verdict) (fill, stroke string) {
	switch verdict {
	case VerdictSatisfied:
		return "#e6f4ea", "#2e7d32"
	case VerdictUnsatisfied:
		return "#fce8e6", "#c62828"
	case VerdictUnsupported:
		return "#e8f0fe", "#1565c0"
	default:
		return "#fff4e5", "#e65100"
	}
}

// svgEscape escapes one text node or attribute value.
func svgEscape(s string) string {
	replacer := strings.NewReplacer(
		"&", "&amp;",
		"<", "&lt;",
		">", "&gt;",
		`"`, "&quot;",
		"'", "&#39;",
	)
	return replacer.Replace(s)
}

// svgText writes one left-aligned text run.
func svgText(b *strings.Builder, x, y, size int, fill, content string) {
	fmt.Fprintf(b, "  <text x=%q y=%q font-family=\"sans-serif\" font-size=%q fill=%q>%s</text>\n",
		fmt.Sprint(x), fmt.Sprint(y), fmt.Sprint(size), fill, svgEscape(content))
}

// renderSVG draws one plan as a standalone SVG document. It needs no renderer
// and no network: the file can be opened in a browser or inspected as text.
// The drawing carries the same facts as the Mermaid, DOT and ASCII views.
func renderSVG(plan Plan) string {
	columns := len(plan.Targets)
	// A requirement line and a placement box have different heights, so the
	// column height is measured rather than derived from a row count.
	maxColumnHeight := 0
	for _, tv := range plan.Targets {
		columnHeight := 22 + svgHeaderHeight + 14
		columnHeight += len(tv.Qualities) * svgRowHeight
		if len(tv.Placements) > 0 {
			columnHeight += 4 + len(tv.Placements)*svgPlacementHeight
		}
		if columnHeight > maxColumnHeight {
			maxColumnHeight = columnHeight
		}
	}
	width := svgMargin + svgAppWidth + svgColumnGap + columns*svgColumnWidth + svgMargin
	if columns == 0 {
		width = svgMargin + svgAppWidth + svgMargin
	}
	height := svgMargin + 60 + maxColumnHeight + svgMargin
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	fmt.Fprintf(&b, "<svg xmlns=\"http://www.w3.org/2000/svg\" width=%q height=%q viewBox=\"0 0 %s %s\">\n",
		fmt.Sprint(width), fmt.Sprint(height), fmt.Sprint(width), fmt.Sprint(height))
	fmt.Fprintf(&b, "  <title>%s</title>\n", svgEscape("infrastructure composition "+plan.ID))
	fmt.Fprintf(&b, "  <rect x=\"0\" y=\"0\" width=%q height=%q fill=\"#ffffff\"/>\n",
		fmt.Sprint(width), fmt.Sprint(height))
	svgText(&b, svgMargin, svgMargin+18, 18, "#111111", "infrastructure composition: "+plan.ID)
	svgText(&b, svgMargin, svgMargin+40, 11, "#666666", "source "+plan.Source.SHA256)
	top := svgMargin + 60
	fmt.Fprintf(&b, "  <rect x=%q y=%q width=%q height=%q rx=\"6\" fill=\"#f3f4f6\" stroke=\"#6b7280\"/>\n",
		fmt.Sprint(svgMargin), fmt.Sprint(top), fmt.Sprint(svgAppWidth), fmt.Sprint(svgAppHeight))
	svgText(&b, svgMargin+12, top+26, 13, "#111111", plan.ID)
	svgText(&b, svgMargin+12, top+48, 10, "#666666", fmt.Sprintf("%d targets", columns))
	for i, tv := range plan.Targets {
		x := svgMargin + svgAppWidth + svgColumnGap + i*svgColumnWidth
		fill, stroke := svgColorForVerdict(tv.Verdict)
		svgText(&b, x, top+14, 13, "#111111", tv.Target)
		fmt.Fprintf(&b, "  <rect x=%q y=%q width=%q height=%q rx=\"6\" fill=%q stroke=%q/>\n",
			fmt.Sprint(x), fmt.Sprint(top+22), fmt.Sprint(svgColumnWidth-24), fmt.Sprint(svgHeaderHeight), fill, stroke)
		svgText(&b, x+10, top+22+27, 12, stroke, fmt.Sprintf("%s (%s)", tv.Target, tv.Verdict))
		fmt.Fprintf(&b, "  <polyline points=%q fill=\"none\" stroke=\"#9ca3af\" stroke-width=\"1\"/>\n",
			fmt.Sprintf("%d,%d %d,%d", svgMargin+svgAppWidth, top+svgAppHeight/2, x, top+22+svgHeaderHeight/2))
		y := top + 22 + svgHeaderHeight + 14
		for _, q := range tv.Qualities {
			label := q.ID + ": " + string(q.Verdict)
			if q.Mechanism != "" {
				label += " (" + q.Mechanism + ")"
			}
			svgText(&b, x+4, y, 9, "#374151", svgTruncate(label, 48))
			y += svgRowHeight
		}
		if len(tv.Placements) > 0 {
			y += 4
		}
		for _, p := range tv.Placements {
			fmt.Fprintf(&b, "  <rect x=%q y=%q width=%q height=%q rx=\"4\" fill=\"#fafafa\" stroke=\"#d1d5db\"/>\n",
				fmt.Sprint(x+2), fmt.Sprint(y-12), fmt.Sprint(svgColumnWidth-30), fmt.Sprint(svgPlacementHeight))
			svgText(&b, x+8, y+2, 10, "#111111", svgTruncate(p.ID, 44))
			service := p.Service
			if p.Instances > 1 {
				service += fmt.Sprintf(" x%d", p.Instances)
			}
			svgText(&b, x+8, y+16, 9, "#6b7280", svgTruncate(service, 44))
			y += svgPlacementHeight
		}
	}
	b.WriteString("</svg>\n")
	return b.String()
}

// svgTruncate shortens one text run so it stays inside its column. It never
// drops a placement identity without saying so.
func svgTruncate(s string, limit int) string {
	runes := []rune(s)
	if len(runes) <= limit {
		return s
	}
	return string(runes[:limit-1]) + "…"
}
