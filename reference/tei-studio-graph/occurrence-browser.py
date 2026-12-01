"""Opt-in #6091 real Chromium check of the existing Graph reference.

Requires tsc, Python Playwright, and Chromium. No TEI Host or DB is exercised.
The baseline mode characterizes the old renderer, not a passing RQ-011 test.
"""
import argparse
import os
from pathlib import Path
import subprocess
import tempfile
from playwright.sync_api import sync_playwright


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--source", type=Path, default=Path(__file__).with_name("graph.ts"))
    parser.add_argument("--baseline", action="store_true")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run(["tsc", "--strict", "--target", "es2022", "--module", "esnext",
                        "--lib", "es2022,dom", "--outDir", tmp, str(args.source.resolve())], check=True)
        code = (Path(tmp) / (args.source.stem + ".js")).read_text()
    with sync_playwright() as pw:
        options = {"headless": True}
        if os.getenv("TEI_STUDIO_CHROMIUM"):
            options["executable_path"] = os.environ["TEI_STUDIO_CHROMIUM"]
        browser = pw.chromium.launch(**options)
        try:
            page = browser.new_page(viewport={"width": 900, "height": 600})
            errors = []
            page.on("pageerror", lambda error: errors.append(str(error)))
            page.set_content('<main id="root" style="width:480px"></main>')
            page.add_script_tag(type="module", content=code + "\nwindow.graphAPI={mountReadonlyGraph,normalizeGraph};")
            page.wait_for_function("() => !!window.graphAPI")
            page.evaluate("""() => {
                window.fixture = {width:480,height:300,nodes:[
                    {id:'A',label:'同名',x:70,y:150},{id:'B',label:'同名',x:410,y:150}],
                    edges:[{id:'line-1',source:'A',target:'B',label:'10',via:{x:240,y:70}},
                           {id:'line-2',source:'A',target:'B',label:'10',via:{x:240,y:150}},
                           {id:'line-3',source:'B',target:'A',label:'10',via:{x:240,y:230}}]};
                window.events=[];
                window.view=graphAPI.mountReadonlyGraph(document.querySelector('#root'),fixture,{
                    onSelect:id=>events.push(['node',id]),onSelectEdge:id=>events.push(['edge',id])});
            }""")
            if args.baseline:
                observation = page.evaluate("""() => ({ids:graphAPI.normalizeGraph(fixture).edges.map(e=>e.id),
                    lines:[...document.querySelectorAll('svg line')].map(e=>[e.getAttribute('x1'),e.getAttribute('y1'),e.getAttribute('x2'),e.getAttribute('y2')]),
                    edgeSelection:typeof view.setSelectedEdge, buttons:document.querySelectorAll('svg [role=button]').length,
                    labels:[...document.querySelectorAll('svg > text')].map(e=>[e.getAttribute('x'),e.getAttribute('y'),e.textContent])})""")
                assert observation["ids"] == ["line-1", "line-2", "line-3"], observation
                assert observation["lines"][0] == observation["lines"][1], observation
                assert observation["lines"][2] == ["410", "150", "70", "150"], observation
                assert len({tuple(x) for x in observation["labels"]}) == 1, observation
                assert observation["edgeSelection"] == "undefined" and observation["buttons"] == 2, observation
                print("BASELINE LIMIT CONFIRMED", observation)
            else:
                def edge(id):
                    return page.locator(f'[data-edge-id="{id}"]')

                def selected():
                    return page.evaluate("() => [view.getSelectedNode(),view.getSelectedEdge()]")

                def click_via(x, y):
                    point = page.locator("svg").evaluate("""(svg,xy) => {
                        const p=new DOMPoint(...xy).matrixTransform(svg.getScreenCTM());return {x:p.x,y:p.y};
                    }""", [x, y])
                    page.mouse.click(point["x"], point["y"])

                assert page.locator("[data-edge-id]").count() == 3
                paths = [edge(f"line-{i}").locator("polyline").first.get_attribute("points") for i in (1, 2, 3)]
                assert len(set(paths)) == 3, paths
                # Arrow tip must be near the target and not the source.
                for i, target_x in [(1, 410), (2, 410), (3, 70)]:
                    tip = edge(f"line-{i}").locator("polygon").get_attribute("points").split()[0]
                    x, y = map(float, tip.split(","))
                    assert abs(((x-target_x)**2+(y-150)**2)**0.5-12) < 0.001, tip
                print("PASS independent explicit routes and directed tips")
                click_via(240, 70)
                assert selected() == [None, "line-1"]
                click_via(240, 150)
                assert selected() == [None, "line-2"]
                assert page.evaluate("events") == [["edge", "line-1"], ["edge", "line-2"]]
                assert edge("line-2").get_attribute("aria-pressed") == "true"
                print("PASS real pointer selects either equal-label parallel edge")
                edge("line-3").focus()
                page.keyboard.press("Enter")
                assert selected() == [None, "line-3"]
                page.keyboard.press("Space")
                assert page.evaluate("events.slice(-2)") == [["edge", "line-3"], ["edge", "line-3"]]
                print("PASS keyboard selects reverse edge")
                page.evaluate("""() => {window.oldEdge=document.querySelector('[data-edge-id="line-3"]');
                    view.update({...fixture,edges:[...fixture.edges].reverse().map(e=>e.id==='line-2'?{...e,label:'20'}:e)});}""")
                assert selected() == [None, "line-3"]
                assert page.evaluate("document.activeElement.getAttribute('data-edge-id')") == "line-3"
                assert edge("line-2").locator("text").text_content() == "20"
                assert edge("line-1").locator("text").text_content() == "10"
                page.evaluate("oldEdge.dispatchEvent(new MouseEvent('click',{bubbles:true}))")
                assert page.evaluate("events.length") == 4
                print("PASS reorder, independent labels, focus and stale DOM rejection")
                outcome = page.evaluate("""() => {try {view.update({...fixture,edges:[{...fixture.edges[0],via:{x:70,y:150}}]});} catch(e) {return e.code;}}""")
                assert outcome == "invalid_edge_route" and selected() == [None, "line-3"]
                assert page.locator("[data-edge-id]").count() == 3
                page.evaluate("view.update({...fixture,edges:fixture.edges.slice(0,2)})")
                assert selected() == [None, None]
                assert page.evaluate("document.activeElement.getAttribute('data-graph-reference')") == "read-only"
                print("PASS invalid update and removed selection")
                page.evaluate("view.setSelectedEdge('line-2')")
                assert selected() == [None, "line-2"]
                # Click actual node centre (same label at both endpoints).
                page.locator('svg g:not([data-edge-id]) circle').first.click()
                assert selected() == ["A", None]
                assert page.evaluate("events.slice(-1)") == [["node", "A"]]
                print("PASS node selection remains separate and clears edge selection")
                page.evaluate("""() => {window.disposedEdge=document.querySelector('[data-edge-id="line-2"]');
                    view.dispose(); disposedEdge.dispatchEvent(new MouseEvent('click',{bubbles:true}));}""")
                assert page.locator("svg").count() == 0 and page.evaluate("events.length") == 5
                print("PASS dispose suppresses old edge callback")
                page.evaluate("""() => {window.legacy=graphAPI.mountReadonlyGraph(document.querySelector('#root'),
                    {...fixture,edges:fixture.edges.map(({via,...edge})=>edge)}, {onSelect:id=>events.push(['node',id])});}""")
                assert page.locator("svg line").count() == 3 and page.locator("svg [role=button]").count() == 2
                page.locator("svg g circle").last.click()
                assert page.evaluate("legacy.getSelectedNode()") == "B"
                assert page.evaluate("legacy.getSelectedEdge()") is None
                print("PASS legacy straight-line mode and node callback")
            assert not errors, errors
            print("Chromium", browser.version, "no page errors")
        finally:
            browser.close()


if __name__ == "__main__":
    main()
