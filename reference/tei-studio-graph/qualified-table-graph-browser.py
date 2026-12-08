"""#6091: native HTML table fixture + existing Graph/selection guard.
The read snapshot and SQLite writer are synthetic. No product Table, Provider, authority or coverage proof.
"""
import os
from pathlib import Path
import subprocess
import tempfile
from playwright.sync_api import sync_playwright
from parallel_edge_write_probe import exercise_selected_edit


def main():
    root = Path(__file__).resolve().parent
    with tempfile.TemporaryDirectory() as tmp:
        subprocess.run(["tsc", "--strict", "--target", "es2022", "--module", "esnext",
                        "--lib", "es2022,dom", "--outDir", tmp, str(root / "graph.ts")], check=True)
        graph = (Path(tmp) / "graph.js").read_text()
    guard = (root / "qualified-selection.mjs").read_text()
    guard = guard.replace('import {normalizeGraph} from "./graph.ts";\n', '', 1)
    with sync_playwright() as pw:
        options = {"headless": True}
        if os.getenv("TEI_STUDIO_CHROMIUM"):
            options["executable_path"] = os.environ["TEI_STUDIO_CHROMIUM"]
        browser = pw.chromium.launch(**options)
        try:
            page = browser.new_page(viewport={"width": 900, "height": 700})
            errors = []
            page.on("pageerror", lambda e: errors.append(str(e)))
            page.set_content('<p id="publication"></p><p id="coverage"></p><table><tbody id="rows"></tbody></table><main id="graph" style="width:480px"></main>')
            page.add_script_tag(type="module", content=graph + '\n' + guard + '\nwindow.api={mountReadonlyGraph,createQualifiedSelectionGuard};')
            page.wait_for_function("() => !!window.api")
            page.evaluate('''() => {
              const source={workspaceId:'W',modelRevision:'R1'};
              const tableGuard=api.createQualifiedSelectionGuard();
              const graphGuard=api.createQualifiedSelectionGuard();
              window.events=[]; window.oldCallbacks=[]; let view=null; let activeAttempt=null;
              window.read={revision:'B1',coverage:'unestablished',rows:[
                {id:'E-1',version:'v1',from:'A',to:'B',weight:10,row:'row-a',line:'line-1',y:65},
                {id:'E-2',version:'v1',from:'A',to:'B',weight:10,row:'row-b',line:'line-2',y:150}]};
              const binding=(r,viewId)=>({viewId,scope:'W',kind:'edge-record',id:r.id,version:r.version});
              window.install=(read, reverse=false, probeDuring=false, swapTable=false, swapGraph=false)=>{
                const attempt={}; activeAttempt=null;
                document.querySelector('#publication').textContent='pending';
                document.querySelector('#coverage').textContent='';
                try {
                // Every read replacement retires both views before publishing.
                // This is a fixture lifecycle, not automatic Context qualification.
                tableGuard.invalidate(); graphGuard.invalidate();
                tableGuard.observeSource(source); graphGuard.observeSource(source);
                const rows=reverse?[...read.rows].reverse():read.rows;
                const swapped=(r,swap)=>swap?{...r,id:r.id==='E-1'?'E-2':'E-1'}:r;
                const t=tableGuard.stage({...source,bindings:rows.map(r=>binding(swapped(r,swapTable),r.row))});
                const g=graphGuard.stage({...source,bindings:[],edgeBindings:rows.map(r=>binding(swapped(r,swapGraph),r.line))});
                const emit=(medium,resolve)=>events.push({medium,read:read.revision,...(activeAttempt===attempt?resolve():{status:'stale'})});
                const tableResult=tableGuard.publish(t,()=>{
                  const tbody=document.querySelector('#rows');
                  tbody.replaceChildren(...rows.map(r=>{
                    const tr=document.createElement('tr'), td=document.createElement('td'), button=document.createElement('button');
                    button.dataset.rowId=r.row; button.textContent=String(r.weight);
                    const cb=()=>emit('table',()=>tableGuard.selectAt(t,r.row));
                    oldCallbacks.push(cb); button.addEventListener('click',cb);
                    td.append(button); tr.append(td); return tr;
                  }));
                });
                const input={width:480,height:300,nodes:[{id:'A',label:'同名',x:70,y:150},{id:'B',label:'同名',x:410,y:150}],
                  edges:rows.map(r=>({id:r.line,source:r.from,target:r.to,label:String(r.weight),via:{x:240,y:r.y}}))};
                const graphResult=graphGuard.publishGraph(g,{update(normalized){
                  if(probeDuring) document.querySelector('#rows button').click();
                  const next=api.mountReadonlyGraph(document.querySelector('#graph'),normalized,{onSelectEdge:handle=>emit('graph',()=>graphGuard.selectEdge(g,handle))});
                  view?.dispose(); view=next;
                }},input);
                if(tableResult.status!=='published'||graphResult.status!=='published') throw Error('incomplete_view_publication');
                document.querySelector('#coverage').textContent=read.coverage;
                activeAttempt=attempt;
                document.querySelector('#publication').textContent='published';
                } catch(error) {
                  activeAttempt=null; tableGuard.invalidate(); graphGuard.invalidate();
                  document.querySelector('#publication').textContent='unavailable';
                  document.querySelector('#coverage').textContent='';
                  throw error;
                }
              };
              install(read);
            }''')

            def click_edge(x, y):
                point = page.locator("svg").evaluate("""(svg,xy)=>{const p=new DOMPoint(...xy).matrixTransform(svg.getScreenCTM());return {x:p.x,y:p.y}}""", [x, y])
                page.mouse.click(point["x"], point["y"])

            page.locator('[data-row-id="row-b"]').click()
            click_edge(240, 150)
            expected = {"scope": "W", "subject": {"kind": "edge-record", "id": "E-2"}, "version": "v1"}
            assert page.evaluate("events.map(e=>e.ref)") == [expected, expected]
            assert page.locator('#coverage').inner_text() == 'unestablished'
            print('PASS real table and graph clicks resolve the same independent expected E-2; coverage remains unestablished')
            page.evaluate('install(read,true); oldCallbacks[1]()')
            assert page.evaluate('events.at(-1).status') == 'stale'
            assert page.locator('tbody button').first.get_attribute('data-row-id') == 'row-b'
            page.locator('[data-row-id="row-b"]').click()
            assert page.evaluate('events.at(-1).ref') == expected
            print('PASS reordered table keeps target and rejects old callback')
            page.evaluate("install({...read,revision:'B2',coverage:'partial',rows:[read.rows[0]]}); oldCallbacks[1]()")
            assert page.locator('[data-row-id="row-b"]').count() == 0
            assert page.locator('[data-edge-id="line-2"]').count() == 0
            assert page.evaluate('events.at(-1).status') == 'stale'
            assert page.locator('#coverage').inner_text() == 'partial'
            page.locator('[data-row-id="row-a"]').click()
            click_edge(240, 65)
            assert page.evaluate('events.slice(-2).map(e=>[e.read,e.ref.subject.id])') == [['B2', 'E-1'], ['B2', 'E-1']]
            print('PASS partial refresh retires E-2 selection; only observed E-1 is selectable, no deletion inferred')
            # Fail after publishing the table, before replacing the graph.
            outcome = page.evaluate("""() => {try {install({...read,revision:'B3',rows:[read.rows[0],{...read.rows[1],to:'absent'}]}); return 'unexpected'} catch(e){return e.code}}""")
            assert outcome == 'missing_endpoint'
            assert page.locator('#publication').inner_text() == 'unavailable'
            assert page.locator('#coverage').inner_text() == ''
            assert page.locator('[data-row-id="row-b"]').count() == 1
            assert page.locator('[data-edge-id="line-2"]').count() == 0
            page.locator('[data-row-id="row-b"]').click()
            assert page.evaluate('events.at(-1).status') == 'stale', 'table must not resolve after graph publication failed'
            click_edge(240, 65)
            assert page.evaluate('events.at(-1).status') == 'stale'
            print('PASS split publication failure blocks both visible views')
            page.evaluate("install({...read,revision:'B4'},false,true)")
            assert page.evaluate('events.at(-1).status') == 'stale', 'no selection during split publication'
            page.locator('[data-row-id="row-b"]').click()
            click_edge(240, 150)
            assert page.evaluate('events.slice(-2).map(e=>[e.read,e.ref.subject.id])') == [['B4', 'E-2'], ['B4', 'E-2']]
            assert page.locator('#coverage').inner_text() == 'unestablished'
            assert page.locator('#publication').inner_text() == 'published'
            print('PASS selection during publication is stale; fresh read restores both selection paths')
            controls = detected = pair_misses = 0
            for reverse in (False, True):
                for st in (False, True):
                    for sg in (False, True):
                        page.evaluate("args=>install(read,...args)", [reverse, False, st, sg])
                        before_stale = page.evaluate('events.length')
                        page.evaluate('oldCallbacks[1]()')
                        stale = page.evaluate('n=>events.slice(n)', before_stale)
                        assert len(stale) == 1 and stale[0]["status"] == "stale", stale
                        assert "ref" not in stale[0], stale
                        for row, y, target in [('row-a', 65, 'E-1'), ('row-b', 150, 'E-2')]:
                            before = page.evaluate('events.length')
                            page.locator(f'[data-row-id="{row}"]').click()
                            click_edge(240, y)
                            emitted = page.evaluate('n=>events.slice(n)', before)
                            assert len(emitted) == 2, emitted
                            assert [e["medium"] for e in emitted] == ["table", "graph"]
                            assert [e["read"] for e in emitted] == ["B1", "B1"]
                            assert [e["status"] for e in emitted] == ["resolved", "resolved"]
                            actual = [e["ref"] for e in emitted]
                            oracle = {"scope": "W", "subject": {"kind": "edge-record", "id": target}, "version": "v1"}
                            other = {"scope": "W", "subject": {"kind": "edge-record", "id": "E-2" if target == "E-1" else "E-1"}, "version": "v1"}
                            assert actual == [other if st else oracle, other if sg else oracle]
                            if st or sg:
                                assert actual != [oracle, oracle]
                                detected += 1
                                pair_misses += int(actual[0] == actual[1])
                            else:
                                assert actual == [oracle, oracle]
                                controls += 1
            assert (controls, detected, pair_misses) == (4, 12, 4)
            print('PASS independent oracle mutation matrix', controls, detected, pair_misses)
            # Reference-only round trip: actual selected ref -> SQLite CAS ->
            # independent reopen -> new table and graph publication.
            clean_writes = wrong_writes = 0
            for reverse in (False, True):
                for medium in ('table', 'graph'):
                    for wrong in (False, True):
                        for target, row, y in [('E-1', 'row-a', 65), ('E-2', 'row-b', 150)]:
                            page.evaluate("args=>install(read,...args)",
                                          [reverse, False, wrong and medium == 'table', wrong and medium == 'graph'])
                            before = page.evaluate('events.length')
                            if medium == 'table':
                                page.locator(f'[data-row-id="{row}"]').click()
                            else:
                                click_edge(240, y)
                            emitted = page.evaluate('n=>events.slice(n)', before)
                            assert len(emitted) == 1, emitted
                            event = emitted[0]
                            assert (event['medium'], event['read'], event['status']) == (medium, 'B1', 'resolved'), event
                            # Execute even deliberately wrong refs in this isolated test DB.
                            # Never use the intended target to choose the actual SQL row.
                            differences, observed = exercise_selected_edit(event['ref'], target)
                            other = 'E-2' if target == 'E-1' else 'E-1'
                            actual_id = other if wrong else target
                            assert event['ref']['subject']['id'] == actual_id, event
                            assert len(differences) == (2 if wrong else 0), differences
                            wrong_writes += int(wrong)
                            clean_writes += int(not wrong)
                            rows = []
                            for ident, row_id, line, ypos in [('E-1', 'row-a', 'line-1', 65), ('E-2', 'row-b', 'line-2', 150)]:
                                src, dst, weight, version = observed[('W', ident)]
                                rows.append(dict(id=ident, row=row_id, line=line, y=ypos,
                                                 weight=weight, version=f'v{version}', **{'from': src, 'to': dst}))
                            page.evaluate("(args)=>install(args.read,args.reverse)",
                                          dict(read=dict(revision='B5', coverage='unestablished', rows=rows), reverse=reverse))
                            assert page.locator('#coverage').inner_text() == 'unestablished'
                            for ident, row_id, line, ypos in [('E-1', 'row-a', 'line-1', 65), ('E-2', 'row-b', 'line-2', 150)]:
                                weight = 20 if ident == actual_id else 10
                                version = 'v2' if ident == actual_id else 'v1'
                                assert page.locator(f'[data-row-id="{row_id}"]').inner_text() == str(weight)
                                edge = page.locator(f'[data-edge-id="{line}"]')
                                assert edge.locator('text').inner_text() == str(weight)
                                assert edge.get_attribute('data-source') == 'A'
                                assert edge.get_attribute('data-target') == 'B'
                                start = page.evaluate('events.length')
                                page.locator(f'[data-row-id="{row_id}"]').click()
                                click_edge(240, ypos)
                                actual = page.evaluate('n=>events.slice(n)', start)
                                expected_ref = dict(scope='W', subject=dict(kind='edge-record', id=ident), version=version)
                                assert actual == [dict(medium=m, read='B5', status='resolved', ref=expected_ref)
                                                  for m in ('table', 'graph')], actual
            assert (clean_writes, wrong_writes) == (8, 8)
            print('PASS reference write/reopen/republish matrix', clean_writes, wrong_writes)
            assert not errors, errors
            print('Chromium', browser.version, 'no page errors')
        finally:
            browser.close()


if __name__ == '__main__':
    main()
