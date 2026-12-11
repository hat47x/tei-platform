"""Real-Chromium check: does the drawn node sit where the layout placed it?

`placement-coordinates.mjs` answers the same question on Node, inside the module.
This script answers it on a real screen: it mounts the reference renderer in real
Chromium, reads the `cx`/`cy` the SVG carries after mounting, and compares the
renderer's node coordinates with the placement's points.

Why both: the Node check proves the module keeps the value; this one proves the
value survives mounting, where the renderer is free to translate, scale or
animate. A declared-driven layout (geo, timeline) has no second source for its
point, so a drawn point that differs from the placement answers a different
declared value.

Scope limits, stated so a receipt is not read as more than it is:
  - the placement comes from a fixture written by the Go test, not from a product
    Workspace;
  - the SVG carries the coordinates; the pixel position on a monitor is not
    observed (headless, no physical screen);
  - it checks positions only; selection, editing, and legibility are not claimed.

Environment:
  TEI_STUDIO_CHROMIUM  optional path to a Chromium binary
  TEI_TSC              optional command for the TypeScript compiler
                       (default: `tsc`, so a runner must install or expose it)

Run:  python reference/tei-studio-graph/placement-browser.py <placement.json> <out.json>
"""
import json
import os
import shlex
import subprocess
import sys
import tempfile
from pathlib import Path

from playwright.sync_api import sync_playwright

RECEIPT_SCHEMA = "tei.reference.graph-placement-browser-receipt/v0"


def compile_renderer(root: Path) -> str:
    """Compile graph.ts to browser JS and return the module source."""
    tsc = os.getenv("TEI_TSC", "tsc")
    with tempfile.TemporaryDirectory() as tmp:
        # A path is used as-is: shlex would eat the backslashes on Windows.
        # Otherwise the value is a command line, which the runner may supply.
        command = [tsc] if os.path.exists(tsc) else shlex.split(tsc)
        subprocess.run(
            command + [
                "--strict", "--target", "es2022", "--module", "esnext",
                "--lib", "es2022,dom", "--outDir", tmp, str(root / "graph.ts"),
            ],
            check=True,
        )
        return (Path(tmp) / "graph.js").read_text(encoding="utf-8")


def main() -> int:
    if len(sys.argv) != 3:
        print("usage: placement-browser.py <placement.json> <out.json>", file=sys.stderr)
        return 2
    placement_path = Path(sys.argv[1])
    out_path = Path(sys.argv[2])
    placement = json.loads(placement_path.read_text(encoding="utf-8"))

    root = Path(__file__).resolve().parent
    graph = compile_renderer(root)

    # The documented adapter, mirroring renderer-bridge.mjs: coordinates from the
    # placement's points, labels from the projection. Passing the placement's own
    # coordinates — not re-derived ones — is the point: the check must fail if the
    # renderer moves them.
    labels = {node["id"]: node.get("label", "") for node in placement["projection"]["nodes"]}
    points = placement["points"]
    placed_ids = {point["id"] for point in points}
    input_graph = {
        "width": placement["bounds"]["width"],
        "height": placement["bounds"]["height"],
        "nodes": [
            {"id": point["id"], "label": labels.get(point["id"], ""),
             "x": point["x"], "y": point["y"]}
            for point in points
        ],
        "edges": [
            {"id": edge["id"], "source": edge["from"], "target": edge["to"]}
            # A figure with no drawable edge carries JSON null, not []. 0 edges is
            # an answer, not a malformed document.
            for edge in (placement["projection"].get("edges") or [])
            if edge["from"] in placed_ids and edge["to"] in placed_ids
        ],
    }

    width = int(placement["bounds"]["width"]) + 40
    height = int(placement["bounds"]["height"]) + 40

    errors = []
    with sync_playwright() as pw:
        options = {"headless": True}
        if os.getenv("TEI_STUDIO_CHROMIUM"):
            options["executable_path"] = os.environ["TEI_STUDIO_CHROMIUM"]
        browser = pw.chromium.launch(**options)
        try:
            page = browser.new_page(viewport={"width": max(width, 400), "height": max(height, 300)})
            page.on("pageerror", lambda error: errors.append(str(error)))
            page.set_content('<main id="graph" style="display:block"></main>')
            page.add_script_tag(
                type="module",
                content=graph + "\nwindow.api={normalizeGraph,mountReadonlyGraph};",
            )
            page.wait_for_function("() => !!window.api")
            page.evaluate(
                """async (graph) => {
                  const normalized = api.normalizeGraph(graph);
                  window.mounted = api.mountReadonlyGraph(
                    document.querySelector('#graph'), normalized, {});
                }""",
                input_graph,
            )
            rendered = page.evaluate(
                """() => {
                  const svg = document.querySelector('#graph svg');
                  if (!svg) return {svg: false, circles: []};
                  return {
                    svg: true,
                    width: Number(svg.getAttribute('width') ?? NaN),
                    height: Number(svg.getAttribute('height') ?? NaN),
                    circles: [...svg.querySelectorAll('circle')].map(circle => ({
                      cx: Number(circle.getAttribute('cx')),
                      cy: Number(circle.getAttribute('cy')),
                    })),
                  };
                }"""
            )
        finally:
            browser.close()

    placed = [(float(point["x"]), float(point["y"])) for point in points]
    drawn = [(circle["cx"], circle["cy"]) for circle in rendered["circles"]]
    # Compare as multisets: the renderer may order nodes differently, but it must
    # not move one. Exact equality, because the document carries the float the
    # layout computed.
    missing = []
    for coordinate in placed:
        if coordinate in drawn:
            drawn.remove(coordinate)
        else:
            missing.append(coordinate)

    receipt = {
        "schema": RECEIPT_SCHEMA,
        "browser": "real-chrome-headless",
        "layout": placement["layout"],
        "pageErrors": errors,
        "svg": rendered["svg"],
        "nodeCount": len(placed),
        "drawnCircles": len(rendered["circles"]),
        "everyPlacedPointIsDrawn": len(missing) == 0,
        "unmatchedPlacedPoints": missing,
        "unexpectedDrawnPoints": drawn,
    }
    out_path.write_text(json.dumps(receipt, ensure_ascii=False, indent=2), encoding="utf-8")
    print(json.dumps(receipt, ensure_ascii=False))
    return 0 if (receipt["svg"] and receipt["everyPlacedPointIsDrawn"] and not errors) else 1


if __name__ == "__main__":
    sys.exit(main())
