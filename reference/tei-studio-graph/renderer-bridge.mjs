// Bridge check: does the placement the Go layer produces satisfy the real
// reference renderer's input contract?
//
// The Go adapter (`graphview.RendererInput`) already refuses an edge whose
// endpoint has no point, and its unit test checks the shape it emits. This script
// asks the question from the other side: take a placement document, write the
// renderer input the way the adapter documents, and confirm that the TypeScript
// module's own validator — `normalizeGraph` in `graph.ts` — accepts it.
//
// Without this, the Go test and the renderer can each be self-consistent and
// still disagree: a field the renderer requires but the adapter omits would leave
// every Go test green and the picture empty.
//
// It is a reference-side script, not part of the Go build. Run it with:
//   node --experimental-strip-types reference/tei-studio-graph/renderer-bridge.mjs <placement.json>
import {normalizeGraph} from "./graph.ts";
import {readFileSync} from "node:fs";

const path = process.argv[2];
if (!path) {
  console.error("usage: renderer-bridge.mjs <placement.json>");
  process.exit(2);
}
const placement = JSON.parse(readFileSync(path, "utf8"));

// This is the documented adapter: coordinates from points, labels and ids from
// the projection. An edge whose endpoints are not both placed is dropped here
// exactly as the Go adapter refuses it, so a mismatch shows up as a count that
// does not match rather than as a silent omission.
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
console.log(JSON.stringify({
  accepted: true,
  nodes: normalized.nodes.length,
  edges: normalized.edges.length,
  everyNodeHasPosition: normalized.nodes.every(node =>
    Number.isFinite(node.x) && Number.isFinite(node.y)),
  // The renderer copies display fields only. It must not have gained a field
  // that reads as meaning, such as a node's qualified key or a verdict.
  nodeFields: Object.keys(normalized.nodes[0] ?? {}).sort(),
  edgeFields: Object.keys(normalized.edges[0] ?? {}).sort(),
}));