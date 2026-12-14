// Bridge check: does the placement the Go layer produces survive the real
// reference renderer with the same coordinates?
//
// renderer-bridge.mjs answers "does the renderer accept the document". This
// script answers the next question: "does the renderer keep the point the layout
// computed". A renderer that silently re-places, rounds, or drops a node would
// pass an acceptance check and still draw a different picture — which is exactly
// the failure a declared-driven layout (geo, timeline) cannot afford, because the
// drawn point is the only record of the declared value.
//
// It is a reference-side script, not part of the Go build. Run it with:
//   node --experimental-strip-types reference/tei-studio-graph/placement-coordinates.mjs <placement.json>
import {normalizeGraph} from "./graph.ts";
import {readFileSync} from "node:fs";

const path = process.argv[2];
if (!path) {
  console.error("usage: placement-coordinates.mjs <placement.json>");
  process.exit(2);
}
const placement = JSON.parse(readFileSync(path, "utf8"));

// The documented adapter: coordinates from points, labels and ids from the
// projection. This mirrors the Go adapter (`graphview.RendererInput`).
const labels = new Map(placement.projection.nodes.map(node => [node.id, node.label]));
const placed = new Set(placement.points.map(point => point.id));
const input = {
  width: placement.bounds.width,
  height: placement.bounds.height,
  nodes: placement.points.map(point => ({
    id: point.id,
    label: labels.get(point.id) ?? "",
    x: point.x,
    y: point.y,
  })),
  edges: placement.projection.edges
    .filter(edge => placed.has(edge.from) && placed.has(edge.to))
    .map(edge => ({id: edge.id, source: edge.from, target: edge.to})),
};

const normalized = normalizeGraph(input);
const layout = placement.layout;
console.log(JSON.stringify({
  accepted: true,
  layout,
  nodes: normalized.nodes.map(node => ({id: node.id, x: node.x, y: node.y})),
  nodeCount: normalized.nodes.length,
  edgeCount: normalized.edges.length,
  everyNodeHasPosition: normalized.nodes.every(node =>
    Number.isFinite(node.x) && Number.isFinite(node.y)),
  droppedPoints: [...placed].filter(id => !normalized.nodes.some(node => node.id === id)),
  nodeFields: Object.keys(normalized.nodes[0] ?? {}).sort(),
  edgeFields: Object.keys(normalized.edges[0] ?? {}).sort(),
}));
