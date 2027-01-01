// Drives the served create page in headless Chrome over the DevTools protocol.
import {spawn} from "node:child_process";
import {readFileSync, existsSync} from "node:fs";
const [url, header, token, chrome, profile] = process.argv.slice(2);
const browser = spawn(chrome, ["--headless=new", "--no-sandbox", "--remote-debugging-port=0", "--user-data-dir=" + profile, "about:blank"], {stdio: "ignore"});
const sleep = ms => new Promise(r => setTimeout(r, ms));
let failed = false;
try {
  const portFile = profile + "/DevToolsActivePort";
  for (let i = 0; i < 200 && !existsSync(portFile); i++) await sleep(100);
  await sleep(300);
  const port = readFileSync(portFile, "utf8").split("\n")[0];
  const targets = await (await fetch(`http://127.0.0.1:${port}/json/list`)).json();
  const socket = new WebSocket(targets.find(t => t.type === "page").webSocketDebuggerUrl);
  await new Promise((r, j) => { socket.onopen = r; socket.onerror = j; });
  let id = 0; const waiting = new Map();
  socket.onmessage = m => { const data = JSON.parse(m.data); waiting.get(data.id)?.(data); };
  const send = (method, params = {}) => new Promise(r => { waiting.set(++id, r); socket.send(JSON.stringify({id, method, params})); });
  const run = async expression => {
    const reply = await send("Runtime.evaluate", {expression, returnByValue: true, awaitPromise: true});
    if (reply.result.exceptionDetails) throw new Error(JSON.stringify(reply.result.exceptionDetails));
    return reply.result.result.value;
  };
  const until = async (expression, what) => {
    for (let i = 0; i < 100; i++) { if (await run(expression)) { console.log("ok", what); return; } await sleep(100); }
    throw new Error(what + ": " + await run("document.body.innerText + ' | ' + Array.from(document.querySelectorAll('input')).map(e => e.name + '=' + e.value).join(' ')"));
  };
  await send("Network.enable");
  await send("Network.setExtraHTTPHeaders", {headers: {[header]: token}});
  const open = async () => {
    await send("Page.navigate", {url});
    await sleep(500);
    await until("!!document.querySelector('button[data-capability]')", "page served");
  };
  const code = "document.querySelector('[name=\"sales.shelf_note.note_code\"]')";
  const memo = "document.querySelector('[name=\"sales.shelf_note.memo\"]')";
  const pick = v => run(`(()=>{const e=${code}; e.value=${JSON.stringify(v)}; e.dispatchEvent(new Event('input',{bubbles:true})); e.dispatchEvent(new Event('change',{bubbles:true}));})()`);
  const note = "document.querySelector('span.lookup[data-for=\"sales.shelf_note.memo\"]')";
  const click = () => run("document.querySelector('button[data-capability]').click()");
  const saved = "document.querySelector('#create-answer')?.dataset.state === 'saved'";

  await open();
  const ask = tail => `fetch(location.pathname + '?lookup=order_entry.note_template&sales.shelf_note.note_code=N-1&sales.shelf_note.urgent=false${tail}').then(r => r.status)`;
  await until(ask("") + ".then(s => s === 200)", "a complete key is read");
  await until(ask("&x=%ZZ") + ".then(s => s === 400)", "a broken query is refused");
  await pick("N-1"); await until(`${memo}.value === 'from template'`, "proposal from the database");
  await until(`!!${note}`, "the proposal is noted");
  // The same code with the boolean half of the key: false, true, false.
  const urgent = v => run(`(()=>{const e=document.querySelector('[name="sales.shelf_note.urgent"]'); e.checked=${v}; e.dispatchEvent(new Event('input',{bubbles:true})); e.dispatchEvent(new Event('change',{bubbles:true}));})()`);
  await urgent(true); await until(`${memo}.value === 'hurry'`, "checked key reads the true row");
  await urgent(false); await until(`${memo}.value === 'from template'`, "unchecked key reads the false row");
  await pick("N-2"); await until(`${memo}.value === 'second'`, "re-picked key replaces the proposal");
  await pick("Z-9"); await until(`${memo}.value === 'as usual'`, "no row returns the initial value");
  await run(`(()=>{const e=${memo}; e.value='typed'; e.dispatchEvent(new Event('input',{bubbles:true}));})()`);
  await pick("N-1"); await sleep(1500); await until(`${memo}.value === 'typed'`, "typed value is kept");
  await until(`!${note}`, "no proposal note on a typed value");
  await click(); await until(saved, "saved");
  await until(`${memo}.disabled && ${code}.disabled`, "inputs locked after save");

  await open();
  // The answer for N-1 is held back until the test lets it go.
  // So is the answer of the page's second, independent reference (weight -> due).
  await run(`(()=>{const real=window.fetch; const hold=(u,o,name)=>new Promise(r=>{window[name]=()=>r(real(u,o))}); window.fetch=(u,o)=>String(u).includes('note_code=N-1') ? hold(u,o,'release') : String(u).includes('weight_template') ? hold(u,o,'releaseWeight') : real(u,o);})()`);
  const due = "document.querySelector('[name=\"sales.shelf_note.due\"]')";
  const state = "document.querySelector('#create-answer')?.dataset.state";
  await pick("N-1"); await click(); await until("document.querySelector('#create-answer')?.dataset.state === 'not-saved'", "the current question holds the save back");
  await pick("N-2"); await until(`${memo}.value === 'second'`, "proposal on a fresh page");
  await run(`(()=>{const e=document.querySelector('[name="sales.shelf_note.weight"]'); e.value='1.5'; e.dispatchEvent(new Event('input',{bubbles:true})); e.dispatchEvent(new Event('change',{bubbles:true}));})()`);
  await run("delete document.querySelector('#create-answer').dataset.state");
  await click(); await until(`${state} === 'not-saved'`, "another reference still waiting holds the save back");
  await run("window.releaseWeight()"); await until(`${due}.value === '2026-12-01'`, "the second reference proposes");
  await click(); await until(saved, "a superseded question does not hold the save back");
  await run("window.release()"); await sleep(1500); await until(`${memo}.value === 'second'`, "the late answer changes nothing");
  // A key still being typed (real input, not yet committed) has no proposal.
  const type = async v => { await run(`(()=>{const e=${code}; e.focus(); e.select();})()`); await send("Input.insertText", {text: v}); };
  const leave = () => run(`${code}.blur()`);
  await open();
  await type("N-1"); await leave(); await until(`${memo}.value === 'from template'`, "typed key is read");
  await type("N-2"); await until(`${memo}.value === 'as usual' && ${note}.textContent === '未取得'`, "typing drops the old proposal");
  await click(); await until(`${state} === 'not-saved'`, "an uncommitted key holds the save back");
  await leave(); await until(`${memo}.value === 'second'`, "committed key is read");
  await type("N-3"); await type("N-2"); await leave(); await until(`${memo}.value === 'second'`, "typing back the same value reads again");
  await run(`(()=>{const real=window.fetch; window.fetch=(u,o)=>String(u).includes('note_code=N-1') ? new Promise(r=>{window.release=()=>r(real(u,o))}) : real(u,o);})()`);
  await type("N-1"); await leave(); await type("N-2"); await run("window.release()"); await sleep(1500);
  await until(`${memo}.value === 'as usual'`, "a late answer does not cover a key being typed");
  await leave(); await until(`${memo}.value === 'second'`, "the new key is read after it");
  // Two references share the code: typing drops both, and each takes only its last question.
  await open();
  const weigh = () => run(`(()=>{const e=document.querySelector('[name="sales.shelf_note.weight"]'); e.value='1.5'; e.dispatchEvent(new Event('input',{bubbles:true})); e.dispatchEvent(new Event('change',{bubbles:true}));})()`);
  await type("N-2"); await leave(); await weigh();
  await until(`${memo}.value === 'second' && ${due}.value === '2026-12-01'`, "both references propose");
  await type("N-3"); await until(`${memo}.value === 'as usual' && ${due}.value === ''`, "typing the shared key drops both");
  await click(); await until(`${state} === 'not-saved'`, "the shared key being typed holds the save back");
  await leave(); await until(`${memo}.value === 'as usual' && ${due}.value === '2027-03-03'`, "both read the new shared key");
  await run(`(()=>{const real=window.fetch; window.held=[]; window.fetch=(u,o)=>new Promise(r=>{window.held.push({u:String(u), go:()=>r(real(u,o))})});})()`);
  for (const v of ["N-2", "N-3", "N-2"]) { await type(v); await leave(); }
  await until("window.held.length === 6", "A, B, A asked of both");
  await run("window.held[4].go()"); await until(`${memo}.value === 'second'`, "the last question of one reference answers");
  await run("delete document.querySelector('#create-answer').dataset.state");
  await click(); await until(`${state} === 'not-saved'`, "the other reference still waiting holds the save back");
  await run("window.held[5].go()"); await until(`${due}.value === '2026-12-01'`, "the last question of the other answers");
  await run("[3,2,1,0].forEach(i => window.held[i].go())"); await sleep(1500);
  await until(`${memo}.value === 'second' && ${due}.value === '2026-12-01'`, "older answers of A and B change nothing");
} catch (error) {
  console.log("NG", error.message);
  failed = true;
}
browser.kill();
process.exit(failed ? 1 : 0);
