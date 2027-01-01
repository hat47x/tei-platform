// Headless DOM/RPC characterization of the Studio save_collection digest lane
// (#8364 B5): the parent key comes from the declared businessKey, an explicit
// refresh reads the digest, a stale response is dropped by generation, and a
// digest read for another parent key is refused BEFORE the Host is called.
import test from "node:test";
import assert from "node:assert/strict";
import {readFileSync} from "node:fs";
import {runInNewContext} from "node:vm";
import {createReadOnlyClient} from "../assets/client.mjs";
import {createPreviewScope} from "../assets/preview-scope.mjs";
import {summarizeView} from "../assets/view-format.mjs";
import {describeField, initialValueText, OPERATION_CALLS, planApplicationScreen, planDerivedRun, planOperationForm, planOperationSurface, WRITE_KINDS} from "../assets/operation-form.mjs";

function deferred() {
  let resolve, reject;
  const promise = new Promise((yes, no) => { resolve = yes; reject = no; });
  return {promise, resolve, reject};
}

class Element {
  constructor(id = "", tag = "") {
    this.id = id;
    this.tag = tag;
    this.textContent = "";
    this.value = "";
    this.disabled = true;
    this.children = [];
    this.handlers = new Map();
  }
  addEventListener(event, handler) {
    const list = this.handlers.get(event) || [];
    list.push(handler);
    this.handlers.set(event, list);
  }
  emit(event, arg) {
    return (this.handlers.get(event) || []).map(handler => handler(arg));
  }
  setAttribute(name, value) {
    this.attributes = {...(this.attributes || {}), [name]: String(value)};
  }
  getAttribute(name) {
    return this.attributes ? this.attributes[name] : undefined;
  }
  appendChild(child) { this.children.push(child); }
  replaceChildren(...children) { this.children = children; this.textContent = ""; }
  querySelectorAll(selector) {
    const found = [];
    const matches = node => {
      if (!node || typeof node !== "object") return false;
      const match = selector.match(/([a-zA-Z]*)\[([^\]]+)\]/);
      if (match) {
        if (match[1] && node.tag !== match[1]) return false;
        const attrMatch = match[2].match(/^([^=]+)(?:="?([^"]*)"?)?$/);
        if (!attrMatch) return false;
        if (!node.getAttribute) return false;
        if (attrMatch[2] === undefined) return node.getAttribute(attrMatch[1]) !== undefined;
        return node.getAttribute(attrMatch[1]) === attrMatch[2];
      }
      return node.tag === selector;
    };
    const walk = node => {
      for (const child of node.children || []) {
        if (matches(child)) found.push(child);
        walk(child);
      }
    };
    walk(this);
    return found;
  }
  querySelector(selector) { return this.querySelectorAll(selector)[0] || null; }
}

async function boot() {
  const elements = new Map();
  const get = id => {
    if (!elements.has(id)) elements.set(id, new Element(id.replace(/^#/, "")));
    return elements.get(id);
  };
  get("#workspace").value = "W1";
  get("#operation-id").value = "roster.save_collection.school.course";
  const document = {
    querySelector: get,
    getElementById: id => get("#" + id),
    createElement: tag => new Element("", tag),
  };
  const calls = [];
  const Call = {ByName(method, ...args) {
    if (method.endsWith(".ListWorkspaces")) {
      return Promise.resolve({ok: true, value: [{id: "W1", label: "Alpha"}]});
    }
    const task = deferred();
    calls.push({method, args, ...task});
    return task.promise;
  }};
  const src = readFileSync(new URL("../assets/main.js", import.meta.url), "utf8")
    .replace(/^\uFEFF/, "")
    .replace(/^import .*;\r?\n/gm, "");
  await runInNewContext("(async () => {\n" + src + "\n})()", {
    document, Call, createReadOnlyClient, createPreviewScope, summarizeView,
    describeField, initialValueText, OPERATION_CALLS, planApplicationScreen, planDerivedRun, planOperationForm, planOperationSurface, WRITE_KINDS,
  });
  return {
    calls,
    element: id => get("#" + id),
    form: () => get("#operations-output").children.find(node => node.tag === "form"),
  };
}

const success = value => ({ok: true, value});
const plan = () => ({
  effect: "read-only",
  operation: "roster.save_collection.school.course",
  title: "enrol",
  kind: "save_collection",
  fields: [
    {name: "school.course.course_id", attribute: "school.course.course_id", label: "course", control: "text", required: true, key: true},
    {name: "school.course.enrollments", attribute: "school.course.enrollments", label: "lines", control: "detail-set", role: "detail-set"},
    {name: "detail_digest", label: "digest", control: "text", required: true, readOnly: true, role: "detail-digest"},
  ],
  businessKey: ["school.course.course_id"],
  binding: "roster.course_roster",
  authorityLimits: ["form-is-not-execution-authority"],
});

async function saveFormWith(rawPlan = plan()) {
  const h = await boot();
  const first = h.element("view-operation-form").emit("click")[0];
  assert.equal(h.calls[0].method, "main.StudioBridge.ViewOperationForm");
  h.calls[0].resolve(success(rawPlan));
  await first;
  const form = h.form();
  assert.ok(form, "the form was rendered: state=" + h.element("operations-state").textContent
    + " tags=" + h.element("operations-output").children.map(node => node.tag).join(","));
  const key = form.querySelector('input[data-attribute="school.course.course_id"]');
  const digest = form.querySelector('input[data-digest-input="detail_digest"]');
  const refresh = form.querySelector('button[data-digest-refresh="detail_digest"]');
  assert.ok(key && digest);
  return {h, form, key, digest, refresh};
}

async function saveForm() {
  return saveFormWith(plan());
}

test("the parent key is the declared business key, not the first input in DOM order", async () => {
  const {h, form, key, digest, refresh} = await saveForm();
  // A decoy text input precedes the declared key: the digest request must name
  // the declared business key's value.
  key.value = "17";
  const refreshPromise = refresh.emit("click")[0];
  assert.equal(h.calls[1].method, "main.StudioBridge.StoredDerivedDigest");
  assert.deepEqual(h.calls[1].args.slice(2), ["roster.save_collection.school.course", "17"]);
  h.calls[1].resolve(success({digest: "sha256:one"}));
  await refreshPromise;
  assert.equal(digest.value, "sha256:one");
  assert.equal(digest.getAttribute("data-digest-snapshot-key"), "17");
});

test("a refused value is reported at its field until the field is edited", async () => {
  const {h, form, key} = await saveForm();
  const reported = [];
  let validity = "";
  key.setCustomValidity = message => { validity = message; };
  key.reportValidity = () => { reported.push(validity); };
  key.value = "x";
  form.emit("submit", {preventDefault() {}});
  h.calls[1].resolve({ok: false, failure: {code: "INVALID_COMMAND_INPUT", message: "an integer is expected", input: "school.course.course_id"}});
  await new Promise(resolve => setImmediate(resolve));
  assert.deepEqual(reported, ["an integer is expected"]);
  assert.equal(key.value, "x", "the typed text stays");
  key.emit("input");
  assert.equal(validity, "");
});

test("a save can be sent again only when its result is known", async () => {
  const saved = {operation: "roster.save_collection.school.course", binding: "roster.course_roster", outcome: "saved"};
  for (const [name, reply, held] of [
    ["saved", call => call.resolve(success(saved)), false],
    ["refused", call => call.resolve({ok: false, failure: {code: "INVALID_COMMAND_INPUT", message: "x"}}), false],
    ["the Host does not know", call => call.resolve({ok: false, failure: {code: "DERIVED_OPERATION_EXECUTION_FAILED", message: "x", effectUnknown: true}}), true],
    ["the reply is lost", call => call.reject(new Error("closed")), true],
    ["the reply has no result", call => call.resolve({ok: true}), true],
    ["the result cannot be read", call => call.resolve(success({outcome: "saved"})), true],
  ]) {
    const {h, form} = await saveForm();
    form.emit("submit", {preventDefault() {}});
    const button = form.querySelector("[data-execute-operation]");
    assert.equal(button.disabled, true, name + ": while it runs");
    // requestSubmit() reaches the form even though the button is disabled.
    form.emit("submit", {preventDefault() {}});
    assert.equal(h.calls.length, 2, name + ": sent again while it runs");
    reply(h.calls[1]);
    await new Promise(resolve => setImmediate(resolve));
    const said = h.element("operations-output").querySelector("[data-execute-result]").textContent;
    assert.equal(button.disabled, held, name + ": " + said);
    assert.equal(said.includes("効果は不明"), held, name + ": " + said);
    form.emit("submit", {preventDefault() {}});
    assert.equal(h.calls.length, held ? 2 : 3, name + ": sent again after the answer");
    if (held) assert.equal(h.element("operations-output").querySelector("[data-execute-result]").textContent, said, name + ": the warning stays");
  }
});

test("a form is not shown again while its save is in flight; after the answer it is", async () => {
  const {h, form} = await saveForm();
  const viewForm = h.element("view-operation-form");
  assert.equal(viewForm.disabled, false, "the form can be shown while no save runs");
  form.emit("submit", {preventDefault() {}});
  assert.equal(h.calls.length, 2);
  assert.equal(viewForm.disabled, true, "showing the form again is held while the save runs");
  await viewForm.emit("click")[0];
  assert.equal(h.calls.length, 2, "no form was asked for while the save runs");
  assert.equal(h.form(), form, "the in-flight form stays shown");
  h.calls[1].resolve({ok: false, failure: {code: "DERIVED_OPERATION_EXECUTION_FAILED", message: "x", effectUnknown: true}});
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(viewForm.disabled, false, "after the answer the form can be shown again");
  const shownAgain = viewForm.emit("click")[0];
  assert.equal(h.calls.length, 3);
  assert.equal(h.calls[2].method, "main.StudioBridge.ViewOperationForm");
  h.calls[2].resolve(success(plan()));
  await shownAgain;
  const redisplayed = h.form();
  assert.ok(redisplayed && redisplayed !== form, "a new form is shown");
  assert.ok(redisplayed.querySelector("[data-execute-operation]"), "the new form has its run button");
  assert.equal(redisplayed.saveHeld, undefined, "the new form is not held");
  assert.equal(form.saveHeld, true, "the old form stays held");
});

test("a save is not started while the form is being read", async () => {
  const {h, form} = await saveForm();
  const viewForm = h.element("view-operation-form");
  // Begin showing the form again; the read has not answered yet.
  const reading = viewForm.emit("click")[0];
  assert.equal(h.calls.length, 2);
  assert.equal(h.calls[1].method, "main.StudioBridge.ViewOperationForm");
  form.emit("submit", {preventDefault() {}});
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(h.calls.length, 2, "no save while the display read is pending");
  assert.equal(form.saveHeld, undefined, "the save did not start");
  h.calls[1].resolve(success(plan()));
  await reading;
  assert.notEqual(h.form(), form, "the read's answer is shown after the read");
  assert.equal(viewForm.disabled, false);
});

test("two forms on one screen keep the lane held until both saves answer", async () => {
  const h = await boot();
  const shown = h.element("view-application-screen").emit("click")[0];
  assert.equal(h.calls[0].method, "main.StudioBridge.ViewApplicationScreen");
  const formA = {...plan(), target: "sales.course"};
  const formB = {...plan(), operation: "roster.save_collection.school.course2", target: "sales.course"};
  const raw = {
    application: "order_entry", effect: "read-only", navigation: [], unplaced: [],
    authorityLimits: ["screen-is-composed-from-operation-forms-only", "screen-is-not-execution-authority", "placement-does-not-create-an-operation"],
    screens: [{target: "sales.course", kind: "collection", title: "enrol", operations: [
      {id: formA.operation, kind: "save_collection", binding: "roster.course_roster", form: formA},
      {id: formB.operation, kind: "save_collection", binding: "roster.course_roster2", form: formB},
    ]}],
  };
  h.calls[0].resolve(success(raw));
  await shown;
  const forms = [];
  const walk = node => {
    if (!node) return;
    if (node.tag === "form") forms.push(node);
    for (const child of node.children || []) walk(child);
  };
  for (const child of h.element("operations-output").children) walk(child);
  assert.equal(forms.length, 2, "both forms are shown");
  forms[0].emit("submit", {preventDefault() {}});
  forms[1].emit("submit", {preventDefault() {}});
  assert.equal(h.calls.length, 3, "each form sends its own operation");
  const viewForm = h.element("view-operation-form");
  assert.equal(viewForm.disabled, true, "the lane is held while the saves run");
  const clearing = ["workspace", "application-id", "operation-id"].map(id => h.element(id));
  assert.ok(clearing.every(node => node.disabled), "nothing that clears the forms can be changed");
  // The second form's answer arrives first; the first form's save still runs.
  h.calls[2].resolve(success({operation: formB.operation, binding: "roster.course_roster2", outcome: "saved"}));
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(viewForm.disabled, true, "the first answer does not release the lane");
  assert.equal(h.calls.length, 3, "the lane is not shown again while a save still runs");
  h.calls[1].resolve(success({operation: formA.operation, binding: "roster.course_roster", outcome: "saved"}));
  await new Promise(resolve => setImmediate(resolve));
  assert.equal(viewForm.disabled, false, "the lane is released after both answers");
  assert.ok(clearing.every(node => !node.disabled), "the inputs can be changed again");
  const said = forms.map(form => form.querySelector("[data-execute-result]").textContent);
  assert.ok(said[0].includes("roster.course_roster"), "the first form keeps its answer: " + said[0]);
  assert.ok(said[1].includes("roster.course_roster2"), "the second form keeps its answer: " + said[1]);
});

test("text the declared type cannot hold is kept out, and only a changed value can be saved after it", async () => {
  const raw = plan();
  raw.fields[0].typing = "^[0-9\u{1F600}]{0,2}$";
  const {key} = await saveFormWith(raw);
  let said = "";
  key.setCustomValidity = (message) => { said = message; };
  key.reportValidity = () => {};
  // As a browser does: an "input" event follows only a change it let through.
  const edit = (value, data, inputType = "insertText", next = value + data, start = value.length) => {
    let refused = false;
    Object.assign(key, {value, selectionStart: start, selectionEnd: value.length});
    key.emit("beforeinput", {data, inputType, preventDefault() { refused = true; }});
    if (!refused && next !== value) {
      key.value = next;
      key.emit("input", {});
    }
    return refused;
  };
  assert.equal(edit("1", "\u{1F600}"), false, "a character, not a UTF-16 unit, is counted");
  assert.equal(edit("1", "."), true);
  assert.notEqual(said, "", "saving is refused and the reason is shown");
  assert.equal(edit("1", "0"), true, "1.0 does not become 10");
  key.emit("pointerdown", {});
  key.emit("keydown", {key: "Backspace"});
  edit("1", null, "deleteContentBackward", "1");
  assert.notEqual(said, "", "a click or a Backspace that deletes nothing is no correction");
  assert.equal(edit("1", null, "insertFromPaste"), true, "a paste whose text is unknown is refused");
  assert.equal(edit("1", null, "insertLineBreak", "1"), false, "Enter still submits");
  assert.notEqual(said, "");
  key.value = "1.";
  edit("1", ".");
  key.value = "1.";
  key.emit("input", {});
  assert.equal(key.value, "1", "an insertion that could not be cancelled is taken back");
  assert.notEqual(said, "");
  assert.equal(edit("1", null, "deleteContentBackward", ""), false);
  assert.equal(said, "", "deleting is a correction");
  edit("1", ".");
  assert.equal(edit("1", "2", "insertText", "2", 0), false, "so is typing over the selected value");
  assert.equal(said, "");
  edit("1", ".");
  assert.equal(edit("1", "2", "insertFromPaste"), false, "a paste is judged on its own");
  assert.equal(said, "");
  assert.equal(edit("", "x"), true);
  key.emit("keydown", {key: "Backspace"});
  assert.equal(edit("", "5"), false, "an empty field can be released");
  assert.equal(edit("12345", null, "deleteContentBackward", "1234"), false, "an old value that no longer fits can be shortened");
  key.value = "12";
  key.emit("compositionstart");
  key.value = "12\u3042";
  key.emit("compositionend");
  assert.equal(key.value, "12");
  assert.notEqual(said, "");
  key.emit("compositionstart");
  key.emit("compositionend");
  assert.notEqual(said, "", "a cancelled composition is no correction");
});

test("a digest response for an older read is dropped, not written", async () => {
  const {h, key, digest, refresh} = await saveForm();
  key.value = "17";
  const first = refresh.emit("click")[0];
  key.value = "18";
  const second = refresh.emit("click")[0];
  assert.equal(h.calls.length, 3);
  h.calls[2].resolve(success({digest: "sha256:new"}));
  await second;
  assert.equal(digest.value, "sha256:new");
  assert.equal(digest.getAttribute("data-digest-snapshot-key"), "18");
  // The late answer for key 17 must not overwrite the newer read.
  h.calls[1].resolve(success({digest: "sha256:old"}));
  await first;
  assert.equal(digest.value, "sha256:new");
});

test("a digest read for another parent key is refused before the Host is called", async () => {
  const {h, form, key, digest, refresh} = await saveForm();
  key.value = "17";
  const refreshPromise = refresh.emit("click")[0];
  h.calls[1].resolve(success({digest: "sha256:one"}));
  await refreshPromise;
  key.value = "18";
  form.emit("submit", {preventDefault() {}});
  assert.equal(h.calls.length, 2, "the stale screen must not call the Host");
  assert.match(h.element("operations-output").children.at(-1).textContent, /再取得/);
});

test("editing the detail set does not refetch or move the pinned digest", async () => {
  const {h, form, key, digest, refresh} = await saveForm();
  key.value = "17";
  const refreshPromise = refresh.emit("click")[0];
  h.calls[1].resolve(success({digest: "sha256:one"}));
  await refreshPromise;
  const area = form.querySelector('textarea[data-attribute="school.course.enrollments"]');
  assert.ok(area, "the detail set textarea is rendered");
  area.value = '[{"school.enrollment.student_id":1}]';
  area.emit("input");
  assert.equal(h.calls.length, 2, "editing the detail set must not call the Host");
  assert.equal(digest.value, "sha256:one");
  assert.equal(digest.getAttribute("data-digest-snapshot-key"), "17");
});

test("a failed digest read clears the snapshot so an old claim is not reused", async () => {
  const {h, form, key, digest, refresh} = await saveForm();
  key.value = "17";
  const refreshPromise = refresh.emit("click")[0];
  h.calls[1].resolve({ok: false, failure: {code: "DIGEST_UNSERVICEABLE", kind: "business_rejection", retryable: "not_retryable"}});
  await refreshPromise;
  assert.equal(digest.value, "");
  assert.match(digest.placeholder, /DIGEST_UNSERVICEABLE/);
  assert.equal(digest.getAttribute("data-digest-snapshot-key"), "");
});

test("several many relations are shown as unsupported and get no digest control", async () => {
  const raw = plan();
  raw.fields = [
    ...raw.fields.slice(0, 2),
    {name: "school.course.roster", attribute: "school.course.roster", label: "roster", control: "detail-set", role: "detail-set"},
    ...raw.fields.slice(2),
  ];
  const {h, form, digest, refresh} = await saveFormWith(raw);
  assert.equal(digest.disabled, true);
  assert.match(digest.placeholder, /未対応/);
  assert.equal(refresh, null, "no refresh control is offered for an unsupported ambiguity");
  assert.equal(h.calls.length, 1, "rendering must not fetch a digest for an unsupported detail set");
  const areas = form.querySelectorAll("textarea[data-attribute]");
  assert.equal(areas.length, 2, "both detail-set textareas are still shown");
});

test("a composite business key is named as unsupported instead of guessing one input", async () => {
  const raw = plan();
  raw.fields = [
    ...raw.fields.slice(0, 1),
    {name: "school.course.term", attribute: "school.course.term", label: "term", control: "text", required: true, key: true},
    ...raw.fields.slice(1),
  ];
  raw.businessKey = ["school.course.course_id", "school.course.term"];
  const {h, key, digest, refresh} = await saveFormWith(raw);
  assert.equal(refresh, null, "no refresh control is offered for a composite key");
  key.value = "17";
  assert.equal(digest.value, "");
  // The unsupported state is shown by the renderer before any Host call.
  assert.match(digest.placeholder, /親キーを一つに定められません/);
  assert.equal(h.calls.length, 1, "the digest Host is not called for a composite key");
});

test("two reads of the same key keep the last read even when the first answers later", async () => {
  const {h, key, digest, refresh} = await saveForm();
  key.value = "17";
  const first = refresh.emit("click")[0];
  const second = refresh.emit("click")[0];
  assert.equal(h.calls.length, 3);
  h.calls[2].resolve(success({digest: "sha256:second"}));
  await second;
  assert.equal(digest.value, "sha256:second");
  h.calls[1].resolve(success({digest: "sha256:first"}));
  await first;
  assert.equal(digest.value, "sha256:second", "a late answer for the same key must not replace the newest read");
});

test("changing the business key no longer fetches the digest automatically", async () => {
  const {h, key, digest} = await saveForm();
  key.value = "17";
  key.emit("change");
  key.emit("blur");
  assert.equal(h.calls.length, 1, "no Host digest call is made from change/blur");
  assert.equal(digest.value, "", "the digest stays unset until the caller asks");
});

test("a stale-digest conflict is displayed as the declared business answer", async () => {
  const {h, form, key, refresh} = await saveForm();
  key.value = "17";
  const refreshed = refresh.emit("click")[0];
  h.calls[1].resolve(success({digest: "sha256:one"}));
  await refreshed;

  const submitted = form.emit("submit", {preventDefault() {}})[0];
  assert.equal(h.calls[2].method, "main.StudioBridge.ExecuteDerivedOperation");
  h.calls[2].resolve(success({
    operation: "roster.save_collection.school.course",
    binding: "roster.course_roster",
    outcome: "conflict",
  }));
  // The submit listener does not return the async run (a DOM listener has no
  // return value), so wait for the Host promise and the renderer's continuation.
  await new Promise((resolve) => setTimeout(resolve, 0));
  await submitted;

  const result = h.element("operations-output").children.find(
    (node) => node.getAttribute && node.getAttribute("data-execute-result") === "roster.save_collection.school.course");
  assert.ok(result, "the execute result paragraph is rendered");
  assert.match(result.textContent, /conflict/, "the declared conflict word is shown, not a generic failure");
});

test("a collection save asks for the header version that was read and sends it with the digest", async () => {
  const {h, form, key, digest} = await saveFormWith({
    ...plan(),
    readPreconditions: [{name: "expectedVersion", role: "read-version", required: true, attribute: "school.course.revision"}],
  });
  const version = form.querySelector('input[data-attribute="expectedVersion"]');
  assert.ok(version && version.required, "the version control is offered and required");
  key.value = "17";
  version.value = "3";
  digest.value = "sha256:one";
  form.emit("submit", {preventDefault() {}});
  assert.equal(h.calls[1].method, "main.StudioBridge.ExecuteDerivedOperation");
  assert.equal(h.calls[1].args[3].expectedVersion, "3");
  assert.equal(h.calls[1].args[3].detail_digest, "sha256:one");
});

test("an update of a versioned row asks for the version that was read and sends it", async () => {
  const versioned = {
    effect: "read-only",
    operation: "roster.update.school.course",
    title: "course",
    kind: "update",
    fields: [
      {name: "course_id", attribute: "school.course.course_id", control: "text", required: true, readOnly: true, key: true},
      {name: "course_name", attribute: "school.course.course_name", control: "text"},
      {name: "revision", attribute: "school.course.revision", control: "number"},
    ],
    updateScope: {derived: true, attributes: ["school.course.course_name", "school.course.revision"]},
    readPreconditions: [
      {name: "expected", role: "read-state", required: true},
      {name: "expectedVersion", role: "read-version", required: true, attribute: "school.course.revision"},
    ],
    businessKey: ["course_id"],
    binding: "school.course.save",
    authorityLimits: ["form-is-not-execution-authority"],
  };
  const {readPreconditions, ...unversioned} = versioned;
  for (const [raw, names] of [
    [versioned, ["school.course.course_name", "school.course.course_id", "expectedVersion"]],
    [unversioned, ["school.course.course_name", "school.course.revision", "school.course.course_id"]],
  ]) {
    const h = await boot();
    const shown = h.element("view-operation-form").emit("click")[0];
    h.calls[0].resolve(success(raw));
    await shown;
    const controls = h.form().querySelectorAll("input[data-attribute]");
    assert.deepEqual(controls.map((control) => control.getAttribute("data-attribute")), names);
    for (const control of controls) control.value = "3";
    h.form().emit("submit", {preventDefault() {}});
    assert.equal(h.calls[1].method, "main.StudioBridge.ExecuteDerivedOperation");
    assert.deepEqual(Object.keys(h.calls[1].args[3]).sort(), [...names].sort());
    assert.equal(h.calls[1].args[3][names[2]], "3");
  }
});

test("a value changed by script neither redirects an old form nor drops a running save", async () => {
  const {h, form} = await saveFormWith();
  const application = h.element("application-id");
  application.value = "other"; // no event, as a script would set it
  form.emit("submit", {preventDefault() {}});
  assert.equal(h.calls.length, 1, "the old form is not sent to another application");
  application.value = "";
  const operation = h.element("operation-id"), drawn = operation.value;
  operation.value = "other.operation";
  form.emit("submit", {preventDefault() {}});
  assert.equal(h.calls.length, 1, "nor while another operation is chosen");
  operation.value = drawn;
  form.emit("submit", {preventDefault() {}});
  assert.equal(h.calls.length, 1, "a refused form stays refused after the values are put back");
  h.element("view-operation-form").emit("click");
  h.calls[1].resolve(success(plan()));
  await new Promise(resolve => setImmediate(resolve));
  const shown = h.form();
  assert.notEqual(shown, form);
  shown.querySelector('input[data-attribute="school.course.course_id"]').value = "C-1";
  shown.emit("submit", {preventDefault() {}});
  assert.equal(h.calls.length, 3, "the form shown again is sent");
  application.emit("input", {});
  assert.equal(h.form(), shown, "the running save keeps its form");
  h.calls[2].resolve({ok: false, failure: {code: "OUTCOME_UNKNOWN", message: "unknown", effectUnknown: true}});
  await new Promise(resolve => setImmediate(resolve));
  assert.ok(shown.querySelector("[data-execute-result]").textContent.includes("OUTCOME_UNKNOWN"));
});

test("an update without a version sends the value read for each edited field", async () => {
  const raw = {
    effect: "read-only",
    operation: "roster.update.school.student",
    title: "student",
    kind: "update",
    fields: [
      {name: "student_id", attribute: "school.student.student_id", control: "text", required: true, readOnly: true, key: true},
      {name: "status", attribute: "school.student.status", control: "text"},
      {name: "note", attribute: "school.student.note", control: "text"},
    ],
    updateScope: {derived: true, attributes: ["school.student.status", "school.student.note"]},
    readPreconditions: [{name: "expected", role: "read-state", required: true, fields: ["note", "status"]}],
    businessKey: ["student_id"],
    binding: "school.student.save",
    authorityLimits: ["form-is-not-execution-authority"],
  };
  const h = await boot();
  const shown = h.element("view-operation-form").emit("click")[0];
  h.calls[0].resolve(success(raw));
  await shown;
  const typed = {
    "school.student.status": "active", "expected:school.student.status": "pending",
    "school.student.note": "", "expected:school.student.note": "left over",
    "school.student.student_id": "1",
  };
  const controls = h.form().querySelectorAll("input[data-attribute]");
  assert.deepEqual(controls.map((control) => control.getAttribute("data-attribute")), Object.keys(typed));
  for (const control of controls) control.value = typed[control.getAttribute("data-attribute")];
  const [, note] = h.form().querySelectorAll("input[data-read-null]");
  note.checked = true;
  h.form().emit("submit", {preventDefault() {}});
  assert.equal(JSON.stringify(h.calls[1].args[3]), JSON.stringify({...typed, "expected:school.student.note": null}));
});

test("a read value left blank is not sent as an empty text", async () => {
  const raw = {
    effect: "read-only",
    operation: "roster.update.school.student",
    title: "student",
    kind: "update",
    fields: [
      {name: "student_id", attribute: "school.student.student_id", control: "text", required: true, readOnly: true, key: true},
      {name: "status", attribute: "school.student.status", control: "text"},
      {name: "score", attribute: "school.student.score", control: "number"},
    ],
    updateScope: {derived: true, attributes: ["school.student.status", "school.student.score"]},
    readPreconditions: [{name: "expected", role: "read-state", required: true, fields: ["score", "status"]}],
    businessKey: ["student_id"],
    binding: "school.student.save",
    authorityLimits: ["form-is-not-execution-authority"],
  };
  const status = "expected:school.student.status";
  for (const [checks, sent] of [[[], undefined], [["empty"], ""], [["null"], null], [["empty", "null"], null], [["null", "empty"], ""]]) {
    const h = await boot();
    const shown = h.element("view-operation-form").emit("click")[0];
    h.calls[0].resolve(success(raw));
    await shown;
    // Only a text can have been read as an empty text.
    assert.deepEqual(h.form().querySelectorAll("input[data-read-empty]").map((box) => box.getAttribute("data-read-empty")), [status]);
    for (const kind of checks) {
      const box = h.form().querySelector("input[data-read-" + kind + '="' + status + '"]');
      box.checked = true;
      box.emit("change");
    }
    h.form().emit("submit", {preventDefault() {}});
    const inputs = h.calls[1].args[3];
    assert.equal(inputs["school.student.status"], "");
    assert.equal(Object.hasOwn(inputs, status), sent !== undefined, checks.join());
    assert.equal(inputs[status], sent, checks.join());
    assert.equal(Object.hasOwn(inputs, "expected:school.student.score"), false);
  }
});
