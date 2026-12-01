import {normalizeGraph} from "./graph.ts";

// Read-only Consumer binding for qualified selection snapshots.
// Model identities are qualified and never inferred from a view ID or label.
// This is not Source Acceptance, a permission check, or an authoritative cache.

const exact = value => typeof value === "string" && value.length > 0 &&
  value.trim() === value && !/[\r\n\t]/.test(value);

function requireSource(value) {
  if (!value || typeof value !== "object" || !exact(value.workspaceId) ||
      !exact(value.modelRevision)) {
    throw new TypeError("invalid_source_snapshot");
  }
  return {workspaceId: value.workspaceId, modelRevision: value.modelRevision};
}

function sameSource(left, right) {
  return left?.workspaceId === right?.workspaceId &&
    left?.modelRevision === right?.modelRevision;
}

function qualifiedKey(value) {
  if (!value || typeof value !== "object" ||
      !exact(value.scope) || !exact(value.kind) || !exact(value.id) ||
      (value.version !== undefined && !exact(value.version))) {
    throw new TypeError("invalid_qualified_key");
  }
  return Object.freeze({
    scope: value.scope,
    subject: Object.freeze({kind: value.kind, id: value.id}),
    ...(value.version === undefined ? {} : {version: value.version}),
  });
}

function bindingMap(entries) {
  const bindings = new Map();
  for (const entry of entries) {
    if (!entry || typeof entry !== "object" || !exact(entry.viewId)) {
      throw new TypeError("invalid_view_id");
    }
    if (bindings.has(entry.viewId)) {
      throw new TypeError("duplicate_view_id");
    }
    bindings.set(entry.viewId, qualifiedKey(entry));
  }
  return bindings;
}

function buildBindings(input) {
  if (!input || typeof input !== "object" || !Array.isArray(input.bindings)) {
    throw new TypeError("invalid_selection_snapshot");
  }
  const source = requireSource(input);
  if (input.edgeBindings !== undefined && !Array.isArray(input.edgeBindings)) {
    throw new TypeError("invalid_edge_bindings");
  }
  return {source, bindings: bindingMap(input.bindings),
    edgeBindings: bindingMap(input.edgeBindings ?? [])};
}

// A render callback must use an atomic Graph replacement: either it succeeds
// or it leaves the old visible diagram unchanged. Never publish a pending map
// merely because a render attempt was requested.
export function createQualifiedSelectionGuard() {
  let source = null;
  let generation = 0;
  let active = null;
  let disposed = false;
  let rendering = false;
  const pending = new WeakMap();

  function live() {
    if (disposed) throw new Error("selection_guard_disposed");
  }

  function commitCandidate(candidate, render) {
    if (typeof render !== "function") {
      active = null;
      generation++;
      throw new TypeError("invalid_render");
    }
    if (candidate.generation !== generation ||
        !sameSource(source, candidate.snapshot.source)) {
      return {status: "stale"};
    }
    // Fail closed on any renderer failure. A general callback cannot prove
    // that a partially changed DOM still corresponds to the previous map.
    // Retire old selections before rendering, including synchronous callbacks.
    active = null;
    const publicationGeneration = ++generation;
    rendering = true;
    try {
      const result = render();
      if (result && typeof result.then === "function") {
        throw new TypeError("async_render_unsupported");
      }
      if (publicationGeneration !== generation ||
          !sameSource(source, candidate.snapshot.source)) {
        return {status: "stale"};
      }
      active = {...candidate.snapshot, token: candidate.token};
      return {status: "published"};
    } catch (error) {
      active = null;
      throw error;
    } finally {
      // Candidates staged by a synchronous render callback belong to an
      // unfinished publication. Retire them on every exit, even on success.
      rendering = false;
      generation++;
    }
  }

  function consumeCandidate(token) {
    live();
    const candidate = token && pending.get(token);
    if (!candidate) throw new Error("unknown_selection_candidate");
    pending.delete(token);
    return candidate;
  }

  return Object.freeze({
    observeSource(next) {
      live();
      if (next === null) {
        source = null;
        active = null;
        generation++;
        return;
      }
      const observed = requireSource(next);
      if (!sameSource(source, observed)) {
        source = observed;
        active = null;
        generation++;
      }
    },

    stage(input) {
      live();
      const snapshot = buildBindings(input);
      if (!source || !sameSource(source, snapshot.source)) {
        throw new Error("stale_selection_snapshot");
      }
      // Opaque token; bindings cannot be forged or changed after staging.
      const token = Object.freeze({});
      pending.set(token, {snapshot, generation, token});
      return token;
    },

    // Generic low-level primitive. A successful callback alone is NOT proof
    // that its binding IDs match the displayed Graph nodes.
    publish(token, render) {
      const candidate = consumeCandidate(token);
      if (rendering || candidate.generation !== generation || !sameSource(source, candidate.snapshot.source)) {
        return {status: "stale"};
      }
      if (candidate.snapshot.edgeBindings.size) {
        active = null;
        generation++;
        throw new Error("edge_binding_requires_graph");
      }
      return commitCandidate(candidate, render);
    },

    // Binds nodes and explicitly routed (selectable) edges in separate maps.
    // IDs must be present in the same validated input passed to Graph.update.
    // A rendered node may remain unbound (selection then returns "unbound").
    publishGraph(token, graphView, graphInput) {
      const candidate = consumeCandidate(token);
      if (rendering || candidate.generation !== generation || !sameSource(source, candidate.snapshot.source)) {
        return {status: "stale"};
      }
      if (!graphView || typeof graphView.update !== "function") {
        active = null;
        generation++;
        throw new TypeError("invalid_graph_view");
      }
      let normalized;
      try {
        normalized = normalizeGraph(graphInput);
        const rendered = new Set(normalized.nodes.map(node => node.id));
        for (const viewId of candidate.snapshot.bindings.keys()) {
          if (!rendered.has(viewId)) {
            throw new Error("binding_not_rendered");
          }
        }
        const selectableEdges = new Set(normalized.edges.filter(edge => edge.via).map(edge => edge.id));
        for (const viewId of candidate.snapshot.edgeBindings.keys()) {
          if (!selectableEdges.has(viewId)) {
            throw new Error("edge_binding_not_selectable");
          }
        }
      } catch (error) {
        active = null;
        generation++;
        throw error;
      }
      return commitCandidate(candidate, () => graphView.update(normalized));
    },

    select(viewId) {
      live();
      if (!active || !source || !sameSource(source, active.source)) {
        return {status: "stale"};
      }
      const ref = active.bindings.get(viewId);
      return ref ? {status: "resolved", ref} : {status: "unbound"};
    },

    // Token-aware counterpart of the legacy select(viewId). Generic table
    // consumers must bind the token to the actual rendered row callbacks.
    // This does not prove that the generic render produced those rows.
    selectAt(token, viewId) {
      live();
      if (!active || token !== active.token || !sameSource(source, active.source)) {
        return {status: "stale"};
      }
      const ref = active.bindings.get(viewId);
      return ref ? {status: "resolved", ref} : {status: "unbound"};
    },

    // Capture the stage token in the callback for the actual mounted render.
    // Never look up a mutable latest token when an older callback fires.
    selectEdge(token, viewId) {
      live();
      if (!active || token !== active.token || !sameSource(source, active.source)) {
        return {status: "stale"};
      }
      const ref = active.edgeBindings.get(viewId);
      return ref ? {status: "resolved", ref} : {status: "unbound"};
    },

    invalidate() {
      live();
      source = null;
      active = null;
      generation++;
    },

    dispose() {
      disposed = true;
      source = null;
      active = null;
      generation++;
    },
  });
}
