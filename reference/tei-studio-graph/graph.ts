// PoC C: host-neutral, read-only graph presentation Reference.
// This module makes no TEI semantic, authority, filesystem, or command decisions.
export interface GraphNode {
  readonly id: string;
  readonly label: string;
  readonly x: number;
  readonly y: number;
}

export interface GraphEdge {
  readonly id: string;
  readonly source: string;
  readonly target: string;
  readonly label?: string;
  // Optional display-only bend point supplied by the Consumer.
  readonly via?: {readonly x: number; readonly y: number};
}

export interface GraphInput {
  readonly width: number;
  readonly height: number;
  readonly nodes: readonly GraphNode[];
  readonly edges: readonly GraphEdge[];
}

export interface GraphOptions {
  readonly onSelect?: (nodeId: string) => void;
  readonly onSelectEdge?: (edgeId: string) => void;
}

export interface MountedGraph {
  update(input: unknown): void;
  setSelectedNode(nodeId: string | null): void;
  getSelectedNode(): string | null;
  setSelectedEdge(edgeId: string | null): void;
  getSelectedEdge(): string | null;
  dispose(): void;
}

export class GraphViewError extends Error {
  readonly code: string;
  constructor(code: string) {
    super(code);
    this.code = code;
    this.name = "GraphViewError";
  }
}

const fail = (code: string): never => { throw new GraphViewError(code); };
const record = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);
const exactId = (v: unknown): v is string =>
  typeof v === "string" && v.length > 0 && v === v.trim();
const finite = (v: unknown): v is number =>
  typeof v === "number" && Number.isFinite(v);

// Copy only display fields. Never interpret IDs as authority, source paths,
// command names, HTML, or executable code.
export function normalizeGraph(input: unknown): GraphInput {
  if (!record(input) || !finite(input.width) || input.width <= 0 ||
      !finite(input.height) || input.height <= 0 ||
      !Array.isArray(input.nodes) || !Array.isArray(input.edges)) {
    return fail("invalid_graph");
  }
  const width = input.width;
  const height = input.height;
  const nodes: GraphNode[] = [];
  const edges: GraphEdge[] = [];
  const nodeIDs = new Set<string>();
  const edgeIDs = new Set<string>();

  for (const item of input.nodes) {
    if (!record(item) || !exactId(item.id) || typeof item.label !== "string" ||
        !finite(item.x) || !finite(item.y) ||
        item.x < 0 || item.x > width || item.y < 0 || item.y > height) {
      return fail("invalid_node");
    }
    if (nodeIDs.has(item.id)) return fail("duplicate_node");
    nodeIDs.add(item.id);
    nodes.push({id: item.id, label: item.label, x: item.x, y: item.y});
  }
  for (const item of input.edges) {
    if (!record(item) || !exactId(item.id) || !exactId(item.source) ||
        !exactId(item.target) ||
        (item.label !== undefined && typeof item.label !== "string")) {
      return fail("invalid_edge");
    }
    if (edgeIDs.has(item.id)) return fail("duplicate_edge");
    if (!nodeIDs.has(item.source) || !nodeIDs.has(item.target)) {
      return fail("missing_endpoint");
    }
    // The initial straight-line renderer does not render self-loops faithfully.
    if (item.source === item.target) return fail("unsupported_self_edge");
    let via: GraphEdge["via"];
    if (item.via !== undefined) {
      const point = item.via;
      if (!record(point) || !finite(point.x) || !finite(point.y) ||
          point.x < 0 || point.x > width || point.y < 0 || point.y > height) {
        return fail("invalid_edge_route");
      }
      const from = nodes.find(n => n.id === item.source)!;
      const to = nodes.find(n => n.id === item.target)!;
      if ((from.x === to.x && from.y === to.y) ||
          Math.hypot(point.x - from.x, point.y - from.y) <= 24 ||
          Math.hypot(point.x - to.x, point.y - to.y) <= 24) {
        return fail("invalid_edge_route");
      }
      via = {x: point.x, y: point.y};
    }
    edgeIDs.add(item.id);
    edges.push({
      id: item.id, source: item.source, target: item.target,
      ...(item.label === undefined ? {} : {label: item.label}),
      ...(via === undefined ? {} : {via}),
    });
  }
  return {width, height, nodes, edges};
}

type NodeVisual = {group: SVGGElement; circle: SVGCircleElement};
type BuiltGraph = {
  svg: SVGSVGElement;
  groups: Map<string, NodeVisual>;
  edgeGroups: Map<string, {group: SVGGElement; path: SVGPolylineElement}>;
  fullLabel: HTMLDivElement;
  truncatedLabels: Map<string, string>;
};

// Display-only approximation. Reserve space for an ellipsis at the node's
// horizontal position. Full names are preserved in aria-label and the detail.
function shortLabel(label: string, x: number, width: number): string {
  const budget = Math.max(0, Math.min(x, width - x) * 2 - 28);
  if (budget === 0) return label ? "…" : "";
  let used = 0;
  let displayed = "";
  let consumed = 0;
  for (const codepoint of label) {
    const advance = codepoint.codePointAt(0)! < 128
      ? (/[WM@]/.test(codepoint) ? 14 : /[A-Z]/.test(codepoint) ? 12 : 9)
      : 18;
    if (used + advance + 14 > budget) break;
    displayed += codepoint;
    consumed += codepoint.length;
    used += advance;
  }
  return consumed === label.length ? label : displayed + "…";
}

export function mountReadonlyGraph(
  container: HTMLElement,
  input: unknown,
  options: GraphOptions = {},
): MountedGraph {
  if (!container || !options || typeof options !== "object" ||
      typeof container.appendChild !== "function" ||
      !container.ownerDocument ||
      typeof container.ownerDocument.createElementNS !== "function" ||
      (options.onSelect !== undefined && typeof options.onSelect !== "function") ||
      (options.onSelectEdge !== undefined && typeof options.onSelectEdge !== "function")) {
    return fail("invalid_mount");
  }
  const initial = normalizeGraph(input);
  const doc = container.ownerDocument;
  const ns = "http://www.w3.org/2000/svg";
  const svgElement = <K extends keyof SVGElementTagNameMap>(tag: K): SVGElementTagNameMap[K] =>
    doc.createElementNS(ns, tag);
  const attribute = (el: Element, name: string, value: string | number) =>
    el.setAttribute(name, String(value));
  const holder = doc.createElement("div");
  holder.setAttribute("data-graph-reference", "read-only");
  // Keep this viewport inside narrow grid/flex panels. The graph can scroll
  // horizontally instead of shrinking its labels down to unreadable text.
  holder.style.width = "100%";
  holder.style.maxWidth = "100%";
  holder.style.minWidth = "0";
  holder.style.overflowX = "auto";
  holder.style.overflowY = "hidden";
  holder.setAttribute("tabindex", "0");
  holder.setAttribute("role", "region");
  holder.setAttribute("aria-label", "グラフ表示（左右にスクロール可能）");
  let active: BuiltGraph | null = null;
  let revision = 0;
  let selected: string | null = null;
  let selectedEdge: string | null = null;
  let disposed = false;

  const requireLive = () => { if (disposed) fail("disposed"); };
  const showFullLabel = (id: string | null) => {
    const view = active;
    if (!view) return;
    const full = id === null ? undefined : view.truncatedLabels.get(id);
    view.fullLabel.textContent = full === undefined ? "" : `ラベル全文: ${full}`;
    view.fullLabel.hidden = full === undefined;
  };
  const setSelectedNode = (nodeId: string | null) => {
    requireLive();
    if (nodeId !== null && !active?.groups.has(nodeId)) fail("selection_not_found");
    selected = nodeId;
    if (nodeId !== null) setSelectedEdge(null);
    showFullLabel(selected);
    for (const [id, {group, circle}] of active?.groups ?? []) {
      attribute(group, "aria-pressed", id === selected ? "true" : "false");
      attribute(group, "data-selected", id === selected ? "true" : "false");
      attribute(circle, "stroke-width", id === selected ? 3 : 1.5);
    }
  };

  const setSelectedEdge = (edgeId: string | null) => {
    requireLive();
    if (edgeId !== null && !active?.edgeGroups.has(edgeId)) fail("selection_not_found");
    selectedEdge = edgeId;
    if (edgeId !== null) setSelectedNode(null);
    for (const [id, {group, path}] of active?.edgeGroups ?? []) {
      attribute(group, "aria-pressed", id === selectedEdge ? "true" : "false");
      attribute(group, "data-selected", id === selectedEdge ? "true" : "false");
      attribute(path, "stroke-width", id === selectedEdge ? 3 : 1.5);
    }
  };

  const build = (graph: GraphInput, generation: number): BuiltGraph => {
    const svg = svgElement("svg");
    attribute(svg, "viewBox", `0 0 ${graph.width} ${graph.height}`);
    attribute(svg, "role", "group");
    attribute(svg, "aria-label", "読取り専用グラフ");
    attribute(svg, "width", "100%");
    // 1 viewBox unit is at least 1 CSS pixel. A 480-unit graph in a 240px
    // panel remains >=480px wide and is scrolled within holder, not scaled 50%.
    // Wider panels may scale up; no automatic graph layout is performed.
    svg.style.minWidth = `${graph.width}px`;
    svg.style.maxWidth = "none";
    svg.style.height = "auto";
    svg.style.fontSize = "14px";
    svg.style.display = "block";
    const groups = new Map<string, NodeVisual>();
    const edgeGroups: BuiltGraph["edgeGroups"] = new Map();
    const truncatedLabels = new Map<string, string>();
    const fullLabel = doc.createElement("div");
    fullLabel.setAttribute("data-graph-full-label", "");
    fullLabel.style.width = "100%";
    fullLabel.style.maxWidth = "100%";
    fullLabel.style.overflowWrap = "anywhere";
    fullLabel.style.whiteSpace = "normal";
    fullLabel.style.fontSize = "14px";
    fullLabel.style.position = "sticky";
    fullLabel.style.left = "0";
    fullLabel.hidden = true;
    const byId = new Map(graph.nodes.map(n => [n.id, n]));

    for (const edge of graph.edges) {
      const from = byId.get(edge.source)!;
      const to = byId.get(edge.target)!;
      if (edge.via) {
        // Explicit Consumer geometry only; the legacy straight-line case below
        // remains unchanged. Clip to the node circles and show a directional tip.
        const via = edge.via;
        const startLength = Math.hypot(via.x - from.x, via.y - from.y);
        const endLength = Math.hypot(to.x - via.x, to.y - via.y);
        const ux = (to.x - via.x) / endLength;
        const uy = (to.y - via.y) / endLength;
        const start = {x: from.x + 12 * (via.x - from.x) / startLength,
          y: from.y + 12 * (via.y - from.y) / startLength};
        const end = {x: to.x - 12 * ux, y: to.y - 12 * uy};
        const points = `${start.x},${start.y} ${via.x},${via.y} ${end.x},${end.y}`;
        const group = svgElement("g");
        attribute(group, "role", "button");
        attribute(group, "tabindex", "0");
        attribute(group, "data-edge-id", edge.id);
        attribute(group, "data-source", edge.source);
        attribute(group, "data-target", edge.target);
        const name = `${edge.label ?? edge.id} (${edge.id}: ${edge.source} → ${edge.target})`;
        attribute(group, "aria-label", name);
        const tooltip = svgElement("title");
        tooltip.textContent = name;
        group.appendChild(tooltip);
        const hit = svgElement("polyline");
        for (const [key, value] of Object.entries({points, fill: "none", stroke: "transparent",
          "stroke-width": 12, "pointer-events": "stroke"})) attribute(hit, key, value);
        group.appendChild(hit);
        const path = svgElement("polyline");
        for (const [key, value] of Object.entries({points, fill: "none", stroke: "currentColor",
          "pointer-events": "none"})) attribute(path, key, value);
        group.appendChild(path);
        const tip = svgElement("polygon");
        attribute(tip, "points", `${end.x},${end.y} ${end.x - 9 * ux - 4 * uy},${end.y - 9 * uy + 4 * ux} ${end.x - 9 * ux + 4 * uy},${end.y - 9 * uy - 4 * ux}`);
        attribute(tip, "fill", "currentColor");
        attribute(tip, "pointer-events", "none");
        group.appendChild(tip);
        const caption = svgElement("text");
        attribute(caption, "x", via.x);
        attribute(caption, "y", via.y - 6);
        attribute(caption, "text-anchor", "middle");
        attribute(caption, "pointer-events", "none");
        caption.textContent = edge.label ?? edge.id;
        group.appendChild(caption);
        const notify = () => {
          if (disposed || generation !== revision) return;
          setSelectedEdge(edge.id);
          options.onSelectEdge?.(edge.id);
        };
        group.addEventListener("click", notify);
        group.addEventListener("keydown", event => {
          if (event.key === "Enter" || event.key === " ") {
            event.preventDefault();
            notify();
          }
        });
        edgeGroups.set(edge.id, {group, path});
        svg.appendChild(group);
        continue;
      }
      const line = svgElement("line");
      for (const [key, value] of Object.entries({
        x1: from.x, y1: from.y, x2: to.x, y2: to.y,
        stroke: "currentColor", "stroke-opacity": "0.65",
      })) attribute(line, key, value);
      svg.appendChild(line);
      if (edge.label) {
        const caption = svgElement("text");
        attribute(caption, "x", (from.x + to.x) / 2);
        attribute(caption, "y", (from.y + to.y) / 2 - 6);
        attribute(caption, "text-anchor", "middle");
        caption.textContent = edge.label;
        svg.appendChild(caption);
      }
    }

    for (const node of graph.nodes) {
      const group = svgElement("g");
      attribute(group, "role", "button");
      attribute(group, "tabindex", "0");
      attribute(group, "aria-label", node.label || node.id);
      const tooltip = svgElement("title");
      tooltip.textContent = node.label || node.id;
      group.appendChild(tooltip);
      const circle = svgElement("circle");
      for (const [key, value] of Object.entries({
        // A transparent *painted* fill preserves the outlined appearance but
        // makes the circle interior a pointer target. With fill="none" only
        // the stroke was hittable; the g element has no painted hit area.
        cx: node.x, cy: node.y, r: 12, fill: "transparent",
        "pointer-events": "all", stroke: "currentColor",
      })) attribute(circle, key, value);
      group.appendChild(circle);
      const label = svgElement("text");
      attribute(label, "x", node.x);
      attribute(label, "y", node.y + 29);
      attribute(label, "text-anchor", "middle");
      const preview = shortLabel(node.label, node.x, graph.width);
      label.textContent = preview; // text, never innerHTML
      group.appendChild(label);
      if (preview !== node.label) truncatedLabels.set(node.id, node.label);
      group.addEventListener("focus", () => {
        if (disposed || generation !== revision) return;
        showFullLabel(node.id);
      });
      const notify = () => {
        if (disposed || generation !== revision) return;
        setSelectedNode(node.id);
        options.onSelect?.(node.id);
      };
      group.addEventListener("click", notify);
      group.addEventListener("keydown", event => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          notify();
        }
      });
      groups.set(node.id, {group, circle});
      svg.appendChild(group);
    }
    if (graph.nodes.length === 0) {
      const empty = svgElement("text");
      attribute(empty, "x", graph.width / 2);
      attribute(empty, "y", graph.height / 2);
      attribute(empty, "text-anchor", "middle");
      empty.textContent = "表示するノードがありません";
      svg.appendChild(empty);
    }
    return {svg, groups, edgeGroups, fullLabel, truncatedLabels};
  };

  const replace = (graph: GraphInput) => {
    // The Studio consumer updates the graph synchronously after onSelect.
    // Replacing a focused SVG <g> would otherwise drop keyboard focus to
    // <body>, so Space / the next Tab no longer continue from that node.
    const focusedNode = [...(active?.groups ?? [])].find(
      ([, {group}]) => doc.activeElement === group,
    )?.[0];
    const focusedEdge = [...(active?.edgeGroups ?? [])].find(
      ([, {group}]) => doc.activeElement === group,
    )?.[0];
    const nextRevision = revision + 1;
    const next = build(graph, nextRevision);
    holder.replaceChildren(next.svg, next.fullLabel);
    active = next;
    revision = nextRevision;
    if (selected !== null && !next.groups.has(selected)) selected = null;
    if (selectedEdge !== null && !next.edgeGroups.has(selectedEdge)) selectedEdge = null;
    setSelectedNode(selected);
    setSelectedEdge(selectedEdge);
    if (focusedEdge !== undefined) {
      (next.edgeGroups.get(focusedEdge)?.group ?? holder).focus();
    } else if (focusedNode !== undefined) {
      const nextFocused = next.groups.get(focusedNode)?.group;
      // If the old node was removed, the scrollable region is a safe
      // continuation point. Programmatic updates outside Graph do not steal
      // focus from other controls.
      const destination = nextFocused ?? holder;
      // A retained node may move beyond the narrow viewport after update.
      // Native focus scrolling reveals it instead of leaving invisible focus.
      destination.focus();
    }
  };

  replace(initial);
  container.appendChild(holder);
  return {
    update(nextInput: unknown) {
      requireLive();
      // Invalid updates leave the previous graph and selection untouched.
      replace(normalizeGraph(nextInput));
    },
    setSelectedNode,
    getSelectedNode() { requireLive(); return selected; },
    setSelectedEdge,
    getSelectedEdge() { requireLive(); return selectedEdge; },
    dispose() {
      if (disposed) return;
      disposed = true;
      revision++;
      active = null;
      selected = null;
      selectedEdge = null;
      holder.remove();
    },
  };
}
