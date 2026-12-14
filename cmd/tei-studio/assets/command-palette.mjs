// Pure projections for the Studio command palette.
//
// The Host derives the palette from the CLI command catalogue
// (`StudioBridge.CommandPalette` returns `[]CommandSurface`), and this module
// only groups, filters and labels the returned surfaces. It has no DOM
// dependency, so its contracts are testable without a browser, and it does not
// decide which commands exist: an entry with no command is dropped rather than
// displayed as a command the Host never returned.
//
// A group's summary is the first non-empty namespaceSummary among its surfaces,
// not a summary invented from the namespace ID. A namespace the catalogue does
// not describe therefore stays summary-less instead of guessing one.

// SEARCH_FIELDS is the closed set of surface fields a query is matched against.
// The Wails surface carries these strings; `requiredFlags` / `optionalFlags`
// are arrays and are not searched.
const SEARCH_FIELDS = Object.freeze([
  "command",
  "surface",
  "namespace",
  "namespaceSummary",
  "object",
  "verb",
]);

function fieldText(value) {
  return typeof value === "string" ? value.trim() : "";
}

// A usable surface names a command. Everything else (null, a non-object, an
// array, an empty command) is a Host shape this module cannot display and is
// skipped instead of rendered as a blank row.
function isCommandSurface(value) {
  return value !== null &&
    typeof value === "object" &&
    !Array.isArray(value) &&
    fieldText(value.command) !== "";
}

function ascending(left, right) {
  return left < right ? -1 : left > right ? 1 : 0;
}

// groupSurfaces groups usable surfaces by namespace.
//
// Each group is `{namespace, namespaceSummary, commands}`. `commands` holds the
// original surface objects sorted by `command`, because the caller renders the
// surface fields (not just the command word). Groups are sorted by namespace;
// an entry without a namespace forms the empty-namespace group rather than
// disappearing.
export function groupSurfaces(surfaces) {
  if (!Array.isArray(surfaces)) return [];
  const groups = new Map();
  for (const surface of surfaces) {
    if (!isCommandSurface(surface)) continue;
    const namespace = fieldText(surface.namespace);
    let group = groups.get(namespace);
    if (!group) {
      group = {namespace, namespaceSummary: "", commands: []};
      groups.set(namespace, group);
    }
    // The catalogue's one-line namespace summary is attached to every surface
    // in the namespace. The first non-empty value wins; a later entry does not
    // overwrite it, and an empty one never erases it.
    if (!group.namespaceSummary) {
      const summary = fieldText(surface.namespaceSummary);
      if (summary) group.namespaceSummary = summary;
    }
    group.commands.push(surface);
  }
  const ordered = [...groups.values()].sort((left, right) => ascending(left.namespace, right.namespace));
  for (const group of ordered) {
    group.commands.sort((left, right) => ascending(fieldText(left.command), fieldText(right.command)));
  }
  return ordered;
}

// filterSurfaces keeps the usable surfaces whose command, surface, namespace,
// namespace summary, verb or object contains the query, case-insensitively.
// An absent, empty or whitespace-only query returns every usable surface, in
// input order; it is not treated as a query that matches nothing.
export function filterSurfaces(surfaces, query) {
  if (!Array.isArray(surfaces)) return [];
  const needle = fieldText(query).toLowerCase();
  const matches = [];
  for (const surface of surfaces) {
    if (!isCommandSurface(surface)) continue;
    if (!needle) {
      matches.push(surface);
      continue;
    }
    for (const field of SEARCH_FIELDS) {
      if (fieldText(surface[field]).toLowerCase().includes(needle)) {
        matches.push(surface);
        break;
      }
    }
  }
  return matches;
}

// surfaceAriaLabel renders one display line for a surface:
// `CatalogWorkspace — model catalog (model)`.
//
// The Studio method name and the CLI command are both named when they differ,
// because a reader looking for either word must find the row. A field the Host
// omitted (namespaceSummary has `omitempty`, for example) is left out instead of
// being rendered as `undefined`. A surface with no name fields at all yields
// the empty string, which the caller may skip.
export function surfaceAriaLabel(surface) {
  if (surface === null || typeof surface !== "object" || Array.isArray(surface)) return "";
  const surfaceName = fieldText(surface.surface);
  const command = fieldText(surface.command);
  const verb = fieldText(surface.verb);
  const namespace = fieldText(surface.namespace);
  // When the Host did not attach a declared Studio surface name, it repeats the
  // command as the surface. Naming it twice would read as a duplicate, so only
  // differing names are joined.
  const name = surfaceName && command && surfaceName !== command
    ? `${surfaceName} — ${command}`
    : surfaceName || command || verb;
  if (!name) return "";
  return namespace ? `${name} (${namespace})` : name;
}
