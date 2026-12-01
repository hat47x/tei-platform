"""Opt-in #6091: real Graph callback + existing qualified selection guard.
No Table Consumer, actual Context acquisition, authorization or persistence.
"""
import os
from pathlib import Path
import subprocess
import tempfile
from playwright.sync_api import sync_playwright


def main():
    root = Path(__file__).resolve().parent
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run(["tsc", "--strict", "--target", "es2022", "--module", "esnext",
                        "--lib", "es2022,dom", "--outDir", tmp, str(root / "graph.ts")], check=True)
        graph = (Path(tmp) / "graph.js").read_text()
    guard = (root / "qualified-selection.mjs").read_text()
    # Inline the exact two modules for a local, network-free browser fixture.
    guard = guard.replace('import {normalizeGraph} from "./graph.ts";\n', '', 1)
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
            page.add_script_tag(type="module", content=graph + '\n' + guard + "\nwindow.api={mountReadonlyGraph,createQualifiedSelectionGuard};")
            page.wait_for_function("() => !!window.api")
            page.evaluate("""() => {
              window.source={workspaceId:'W',modelRevision:'R1'};
              window.guard=api.createQualifiedSelectionGuard(); guard.observeSource(source);
              window.fixture={width:480,height:300,nodes:[{id:'line-2',label:'同名',x:70,y:150},{id:'B',label:'同名',x:410,y:150}],edges:[
                {id:'line-1',source:'line-2',target:'B',label:'10',via:{x:240,y:70}},
                {id:'line-2',source:'line-2',target:'B',label:'10',via:{x:240,y:150}}]};
              window.events=[]; window.callbacks=[]; window.view=null;
              window.install=(id, input=fixture)=>{
                const token=guard.stage({...source,bindings:[{viewId:'line-2',scope:'W',kind:'node',id:'A'}],
                  edgeBindings:[{viewId:'line-1',scope:'W',kind:'edge-record',id:'E-1'},
                                {viewId:'line-2',scope:'W',kind:'edge-record',id}]});
                const onSelectEdge=handle=>events.push(guard.selectEdge(token,handle));
                // Capture this render's token; never use a mutable latest token.
                callbacks.push(onSelectEdge);
                return guard.publishGraph(token,{update(normalized){
                  const next=api.mountReadonlyGraph(document.querySelector('#root'),normalized,{onSelectEdge});
                  view?.dispose(); view=next;
                }},input);
              };
              install('E-2');
            }""")
            def click(x, y):
                point = page.locator("svg").evaluate("""(svg,xy)=>{const p=new DOMPoint(...xy).matrixTransform(svg.getScreenCTM());return {x:p.x,y:p.y}}""", [x, y])
                page.mouse.click(point["x"], point["y"])
            click(240, 70)
            click(240, 150)
            assert page.evaluate("events.map(e=>e.ref?.subject.id)") == ["E-1", "E-2"]
            assert page.evaluate("guard.select('line-2').ref.subject.id") == "A"
            print("PASS actual pointer callbacks select distinct scoped edges, independent node namespace")
            page.evaluate("install('E-2',{...fixture,edges:[...fixture.edges].reverse()})")
            page.evaluate("callbacks[0]('line-2')")
            assert page.evaluate("events.at(-1).status") == "stale"
            page.locator('[data-edge-id="line-2"]').focus()
            page.keyboard.press("Enter")
            assert page.evaluate("events.at(-1).ref.subject.id") == "E-2"
            print("PASS replacement with same source and reordered edges rejects delayed old callback")
            outcome = page.evaluate("""() => {try {install('E-2',{...fixture,edges:fixture.edges.slice(0,1)})} catch(e){return e.message}}""")
            assert outcome == "edge_binding_not_selectable"
            assert page.locator('[data-edge-id="line-2"]').count() == 1
            click(240, 150)
            assert page.evaluate("events.at(-1).status") == "stale"
            print("PASS invalid replacement preserves old drawing but retires its semantic selection")
            assert not errors, errors
            print("Chromium", browser.version, "no page errors")
        finally:
            browser.close()


if __name__ == "__main__":
    main()
