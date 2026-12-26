// node chrome.mjs <chrome> <url> <field> <new value or ""> <png>: open the generated page as a person does,
// optionally retype one field, press the button, and report what the page shows.
import { spawn } from "node:child_process";
import { mkdtempSync, writeFileSync } from "node:fs";
const [, , chrome, url, field, entered, png] = process.argv;
const dir = mkdtempSync("/tmp/chrome-");
const p = spawn(chrome, ["--headless=new", "--no-sandbox", "--disable-gpu", "--remote-debugging-port=0", "--window-size=1100,900", "--user-data-dir=" + dir, "about:blank"]);
const port = await new Promise((ok, no) => {
  let text = ""; setTimeout(() => no(new Error("chrome did not start: " + text)), 20000);
  p.stderr.on("data", d => { text += d; const m = text.match(/ws:\/\/127\.0\.0\.1:(\d+)/); if (m) ok(m[1]); });
});
const tab = (await (await fetch(`http://127.0.0.1:${port}/json/list`)).json()).find(t => t.type === "page");
const ws = new WebSocket(tab.webSocketDebuggerUrl); await new Promise(r => ws.onopen = r);
let id = 0; const wait = new Map();
ws.onmessage = e => { const m = JSON.parse(e.data); if (m.id) { wait.get(m.id)(m); wait.delete(m.id); } };
const send = (method, params = {}) => new Promise(r => { wait.set(++id, r); ws.send(JSON.stringify({ id, method, params })); });
const js = async expression => { const m = await send("Runtime.evaluate", { expression, returnByValue: true }); if (m.result.exceptionDetails) throw new Error(JSON.stringify(m.result.exceptionDetails)); return m.result.result.value; };
const until = async expression => { for (let i = 0; i < 100; i++) { if (await js(expression)) return; await new Promise(r => setTimeout(r, 100)); } throw new Error("timeout: " + expression); };
await send("Page.enable"); await send("Page.navigate", { url });
const input = `document.querySelector('form.operation input[name="${field}"]')`;
await until(`document.readyState === "complete" && !!${input}`);
const shown = await js(input + ".value");
const cell = await js(`[...document.querySelectorAll("tr.selected td")].map(c => c.textContent).join(" | ")`);
if (entered) { await js(`${input}.focus(); ${input}.select()`); await send("Input.insertText", { text: entered }); }
const box = await js(`(() => { const b = document.querySelector("form.operation button"); b.scrollIntoView({block: "center"}); const r = b.getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2]; })()`);
for (const type of ["mousePressed", "mouseReleased"]) await send("Input.dispatchMouseEvent", { type, x: box[0], y: box[1], button: "left", clickCount: 1 });
const slot = `(document.querySelector("form.operation .operation-answer")?.innerText || "")`;
await until(`${slot} !== "" && !${slot}.includes("送信中")`);
const answer = await js(slot);
const after = await js(input + "?.value");
const shot = await send("Page.captureScreenshot", { format: "png" }); writeFileSync(png, Buffer.from(shot.result.data, "base64"));
console.log(JSON.stringify({ shown, cell, answer: answer.replace(/\s+/g, " ").slice(0, 400), after }));
ws.close(); p.kill(); process.exit(0);
