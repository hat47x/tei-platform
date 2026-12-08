// The Studio host derives the renderer input from a Go placement (the
// `graphview.RendererInput` adapter). This test mounts the reference renderer
// over an input derived the way the adapter documents it — coordinates from
// points, labels and ids from the projection — so the Go side and this
// component are exercised against the same real shape, not only against
// hand-written fixtures.
//
// The input below is the renderer input the Go adapter documents: it names the
// canvas, one node per placed point with its label, and one edge per drawn
// edge with both endpoints placed. It is deliberately realistic (labels with
// dots, an edge set that would collapse if endpoints were mixed up).
//
// It is a local DOM substitute test, not a browser: rendering correctness on
// a real screen belongs to the component's own acceptance.
import test from "node:test";
import assert from "node:assert/strict";
import {mountReadonlyGraph, GraphViewError} from "./graph.ts";

// The shape graphview.RendererInput documents, over a small deterministic
// placement (two figures worth of nodes, one edge each way is absent because
// the flow figure would have refused it).
const rendererInput = {
  width: 400,
  height: 300,
  nodes: [
    {id: "reference-observation/semantic-data/sales.order", label: "sales.order", x: 40, y: 40},
    {id: "reference-observation/semantic-data/sales.order-line", label: "sales.order-line", x: 240, y: 40},
    {id: "reference-observation/semantic-relation/sales.order.customer", label: "sales.order.customer", x: 40, y: 200},
  ],
  edges: [
    {
      id: "edge-0",
      source: "reference-observation/semantic-data/sales.order",
      target: "reference-observation/semantic-data/sales.order-line",
      label: "reads",
    },
    {
      id: "edge-1",
      source: "reference-observation/semantic-data/sales.order",
      target: "reference-observation/semantic-relation/sales.order.customer",
      label: "declares",
    },
  ],
};

function container() {
  const doc = {
    activeElement: null,
    createElement(tag) { return make(tag, doc); },
    createElementNS(_ns, tag) { return make(tag, doc); },
  };
  function make(tag, owner) {
    return {
      tagName: tag,
      ownerDocument: owner,
      parentNode: null,
      children: [],
      attributes: new Map(),
      listeners: new Map(),
      style: {},
      textContent: "",
      setAttribute(name, value) { this.attributes.set(name, String(value)); },
      getAttribute(name) { return this.attributes.get(name) ?? null; },
      addEventListener(name, listener) {
        const list = this.listeners.get(name) ?? [];
        list.push(listener);
        this.listeners.set(name, list);
      },
      appendChild(element) {
        element.remove();
        element.parentNode = this;
        this.children.push(element);
        return element;
      },
      replaceChildren(...elements) {
        for (const child of this.children) child.parentNode = null;
        this.children = [];
        for (const child of elements) this.appendChild(child);
      },
      remove() {
        if (!this.parentNode) return;
        const parent = this.parentNode;
        parent.children = parent.children.filter(child => child !== this);
        this.parentNode = null;
      },
      focus() { doc.activeElement = this; },
      dispatch(name, key) {
        const event = {key, preventDefault() {}};
        for (let current = this; current; current = current.parentNode) {
          for (const listener of current.listeners.get(name) ?? []) listener(event);
        }
      },
    };
  }
  return make("main", doc);
}

function texts(root, tag) {
  const out = [];
  const walk = element => {
    if (element.tagName === tag) out.push(element.textContent);
    for (const child of element.children) walk(child);
  };
  walk(root);
  return out;
}

test("the adapter's renderer input mounts and shows the projection's labels", () => {
  const root = container();
  const view = mountReadonlyGraph(root, rendererInput);
  // The renderer may shorten a visible label to fit the node's width budget,
  // so the full names are asserted through the accessible names the component
  // keeps for that purpose (aria-label on each node group).
  const accessible = allAttributes(root, "aria-label");
  for (const node of rendererInput.nodes) {
    assert.ok(accessible.includes(node.label), `label ${node.label} is accessible`);
  }
  // The dot-separated surface ids are copied as display state only: they are
  // rendered, but the component gains no field that reads back as meaning.
  assert.deepEqual(view.getSelectedNode(), null);
  view.setSelectedNode(rendererInput.nodes[0].id);
  assert.equal(view.getSelectedNode(), rendererInput.nodes[0].id);
  view.dispose();
});

function allAttributes(root, name) {
  const out = [];
  const walk = element => {
    const value = element.getAttribute(name);
    if (value !== null && value !== undefined) out.push(value);
    for (const child of element.children) walk(child);
  };
  walk(root);
  return out;
}

test("an edge whose endpoint is missing is the adapter's refusal, mirrored here", () => {
  const root = container();
  const broken = {
    ...rendererInput,
    edges: [...rendererInput.edges, {
      id: "edge-x",
      source: rendererInput.nodes[0].id,
      target: "reference-observation/semantic-data/not-placed",
      label: "reads",
    }],
  };
  assert.throws(() => mountReadonlyGraph(root, broken), err => err instanceof GraphViewError);
});
