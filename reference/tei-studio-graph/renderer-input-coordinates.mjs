// Bridge check: does the renderer input the Studio host ships in its JSON
// response survive the real reference renderer with the placement's coordinates?
//
// The Go bridge (graphview.renderer_bridge_test.go) hands a placement to the
// renderer. This one starts from the document a Studio consumer actually
// receives: the host's response, serialized to JSON, with the `rendererInput`
// field read back out of it. The difference matters because the struct-level
// check cannot see a JSON tag or nesting mistake, while the consumer only ever
// reads the JSON.
//
// It is a reference-side script, not part of the Go build. Run it with:
//   node --experimental-strip-types reference/tei-studio-graph/renderer-input-coordinates.mjs <response.json>
import {normalizeGraph} from "./graph.ts";
import {readFileSync} from "node:fs";

const path = process.argv[2];
if (!path) {
  console.error("usage: renderer-input-coordinates.mjs <response.json>");
  process.exit(2);
}
const document = JSON.parse(readFileSync(path, "utf8"));
// The Studio consumer reads the response's rendererInput field. If the host
// renames or nests it, this is where a consumer would fail, so the script fails
// the same way instead of reading some other field.
const input = document.rendererInput;
if (!input) {
  console.error("the response carries no rendererInput");
  process.exit(1);
}

const normalized = normalizeGraph(input);
const placement = document.placement ?? {};
const points = placement.points ?? [];
const placed = new Map(points.map(point => [point.id, point]));

const missing = [];
for (const node of normalized.nodes) {
  const point = placed.get(node.id);
  if (!point) {
    missing.push(node.id);
    continue;
  }
  // Exact equality: the host ships the float the layout computed, so a host or
  // renderer that rounds would be visible as a difference.
  if (node.x !== point.x || node.y !== point.y) {
    missing.push(node.id + " (" + node.x + "," + node.y + " != " + point.x + "," + point.y + ")");
  }
}

console.log(JSON.stringify({
  accepted: true,
  nodes: normalized.nodes.length,
  edges: normalized.edges.length,
  everyNodeHasPosition: normalized.nodes.every(node =>
    Number.isFinite(node.x) && Number.isFinite(node.y)),
  placementPoints: points.length,
  nodesNotAtTheirPlacedPoint: missing,
  nodeFields: Object.keys(normalized.nodes[0] ?? {}).sort(),
  edgeFields: Object.keys(normalized.edges[0] ?? {}).sort(),
}));
