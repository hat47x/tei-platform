// Real-browser observation of two different operations on one selected row.
// Both forms share the complete target key. The test controls when each
// operation's POST answer reaches the page and observes stale POST/GET results.
import { access } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";

const input = JSON.parse(process.env.TEI_SCREEN_OPERATION_BROWSER_INPUT ?? "{}");
if (!input.base || !path.isAbsolute(input.browser ?? "") || !path.isAbsolute(input.playwrightRoot ?? "") ||
    !input.url || !input.headers || !input.cookie?.name || !input.cookie?.value ||
    !input.olderId || !input.newerId || !["newer-first", "older-first", "reread-failed"].includes(input.mode)) {
  throw new Error("browser adapter input is incomplete");
}
const playwrightEntrypoint = path.join(input.playwrightRoot, "node_modules", "playwright-core", "index.mjs");
await access(playwrightEntrypoint);
const { chromium } = await import(pathToFileURL(playwrightEntrypoint).href);
const browser = await chromium.launch({
  executablePath: input.browser,
  headless: true,
  args: ["--no-sandbox", "--disable-dev-shm-usage"],
});
const report = {
  checks: [], pageErrors: [], posts: [], mode: input.mode,
  snaps: {}, otherKey: null, reselect: null, rereadBody: null,
};
const check = (name, condition) => {
  report.checks.push({ name, ok: Boolean(condition) });
  if (!condition) throw new Error("browser check failed: " + name);
};
const deferred = () => {
  let resolve;
  let reject;
  const promise = new Promise((res, rej) => { resolve = res; reject = rej; });
  return { promise, resolve, reject };
};

const context = await browser.newContext({ extraHTTPHeaders: input.headers });
await context.addCookies([{
  name: input.cookie.name,
  value: input.cookie.value,
  url: new URL(input.url).origin,
}]);
const page = await context.newPage();
page.on("pageerror", (error) => report.pageErrors.push(error.message));
page.on("request", (request) => {
  if (request.method() === "POST") report.posts.push(new URL(request.url()).pathname);
});

const stateOf = (id) => page.evaluate((wanted) => {
  const form = [...document.querySelectorAll("form.operation")]
    .find((item) => item.getAttribute("data-operation-id") === wanted);
  if (!form) return null;
  const slot = form.querySelector(".operation-answer");
  const button = form.querySelector('button[type="submit"]');
  return {
    category: slot.getAttribute("data-category"),
    write: slot.getAttribute("data-write"),
    stale: slot.getAttribute("data-stale"),
    rereadApplied: slot.getAttribute("data-reread-applied"),
    rereadFailed: slot.getAttribute("data-reread-failed"),
    resendAllowed: slot.getAttribute("data-resend-allowed"),
    text: slot.textContent,
    disabled: button ? button.disabled : null,
    body: JSON.parse(form.getAttribute("data-body")),
    target: form.getAttribute("data-target-key"),
    selectedRowText: document.querySelector("[data-screen-rows] tr.selected")?.textContent ?? null,
    selectedBlockText: document.querySelector("[data-screen-selected]")?.textContent ?? null,
    appliedSeq: screenOperationState.appliedSeq,
    completedSeq: screenOperationState.completed[wanted]?.seq ?? null,
    stateSeq: screenOperationState.seq,
  };
}, id);
const waitCategory = (id, category) => page.waitForFunction(({ id, category }) => {
  const form = [...document.querySelectorAll("form.operation")]
    .find((item) => item.getAttribute("data-operation-id") === id);
  const slot = form && form.querySelector(".operation-answer");
  return slot && slot.getAttribute("data-category") === category;
}, { id, category }, { timeout: 20000 });
const waitAnyCategory = (id) => page.waitForFunction((wanted) => {
  const form = [...document.querySelectorAll("form.operation")]
    .find((item) => item.getAttribute("data-operation-id") === wanted);
  const slot = form && form.querySelector(".operation-answer");
  return slot && slot.getAttribute("data-category");
}, id, { timeout: 20000 });
const waitRereadApplied = (id) => page.waitForFunction((wanted) => {
  const form = [...document.querySelectorAll("form.operation")]
    .find((item) => item.getAttribute("data-operation-id") === wanted);
  const slot = form && form.querySelector(".operation-answer");
  return slot && slot.getAttribute("data-reread-applied") === "true";
}, id, { timeout: 20000 });
const formLocator = (id) => page.locator(`form.operation[data-operation-id="${id}"]`);
const clickSubmit = (id) => page.evaluate((wanted) => {
  const form = [...document.querySelectorAll("form.operation")]
    .find((item) => item.getAttribute("data-operation-id") === wanted);
  form.querySelector('button[type="submit"]').click();
}, id);

function holdOperation(operationPath) {
  const fetched = deferred();
  const release = deferred();
  let snapshot = null;
  let settled = false;
  const predicate = (requestURL) => new URL(requestURL).pathname === operationPath;
  const handler = async (route) => {
    try {
      const upstream = await route.fetch();
      snapshot = { status: upstream.status(), headers: upstream.headers(), body: await upstream.text() };
      if (!settled) { settled = true; fetched.resolve(snapshot); }
      await release.promise;
      await route.fulfill({ status: snapshot.status, headers: snapshot.headers, body: snapshot.body });
    } catch (error) {
      if (!settled) { settled = true; fetched.reject(error); }
      throw error;
    }
  };
  return {
    path: operationPath, predicate, handler, fetched: fetched.promise,
    release: () => release.resolve(), snapshot: () => snapshot,
  };
}

try {
  const origin = new URL(input.url).origin;
  await page.goto(origin + "/healthz", { waitUntil: "domcontentloaded" });
  await page.goto(input.url, { waitUntil: "domcontentloaded" });
  const olderForm = formLocator(input.olderId);
  const newerForm = formLocator(input.newerId);
  check("two distinct operations are offered for the one selected row",
    await page.locator("form.operation").count() === 2 &&
    await olderForm.count() === 1 && await newerForm.count() === 1);
  const initialOlder = await stateOf(input.olderId);
  const initialNewer = await stateOf(input.newerId);
  report.initial = { older: initialOlder, newer: initialNewer };
  check("both operation forms target the same complete key",
    initialOlder.target === initialNewer.target && Boolean(initialOlder.target));
  check("both operations start from the same displayed row version and item code",
    initialOlder.body.expectedVersion === "3" && initialNewer.body.expectedVersion === "3" &&
    initialOlder.selectedBlockText.includes("C-300"));

  const olderPath = new URL(await olderForm.getAttribute("action"), input.url).pathname;
  const newerPath = new URL(await newerForm.getAttribute("action"), input.url).pathname;
  check("the two operations use distinct declared routes", olderPath !== newerPath);
  const olderHold = holdOperation(olderPath);
  const newerHold = holdOperation(newerPath);
  await page.route(olderHold.predicate, olderHold.handler);
  await page.route(newerHold.predicate, newerHold.handler);

  await clickSubmit(input.olderId);
  await olderHold.fetched;
  const olderUpstream = olderHold.snapshot();
  report.upstream = { older: olderUpstream };
  check("the older-started operation committed upstream",
    olderUpstream.status === 200 && JSON.parse(olderUpstream.body).status === "applied");

  const rereadWait = () => page.waitForResponse((response) =>
    response.request().method() === "GET" && response.url() === input.url, { timeout: 20000 });
  const startNewerHeld = async () => {
    await clickSubmit(input.newerId);
    await newerHold.fetched;
    const newerUpstream = newerHold.snapshot();
    report.upstream.newer = newerUpstream;
    check("the newer-started operation was answered by the Host without committing again",
      newerUpstream.status === 409 && JSON.parse(newerUpstream.body).status === "rejected");
  };

  if (input.mode === "newer-first") {
    await startNewerHeld();
    newerHold.release();
    await waitCategory(input.newerId, "known-conflict");
    const newerFirst = await stateOf(input.newerId);
    const reread = await (async () => {
      const waiting = rereadWait();
      olderHold.release();
      return waiting;
    })();
    const rereadText = await reread.text();
    report.rereadCarriedCommittedRow = rereadText.includes("C-301");
    check("the old successful POST's GET still carried the committed row",
      reread.status() === 200 && report.rereadCarriedCommittedRow);
    await waitAnyCategory(input.olderId);
    await page.waitForTimeout(100);
    const afterOlder = await stateOf(input.olderId);
    const afterNewer = await stateOf(input.newerId);
    report.snaps.newerFirst = { older: afterOlder, newer: afterNewer, newerBeforeOld: newerFirst };
    check("the older success arriving after a newer conflict is marked stale",
      afterOlder.category === "confirmed" && afterOlder.stale === "true" &&
      afterOlder.rereadApplied === "false" && afterOlder.body.expectedVersion === "3");
    check("the old POST/GET did not overwrite the newer result, its display version, or the row",
      afterNewer.category === "known-conflict" && afterNewer.stale === "false" &&
      afterNewer.write === newerFirst.write && afterNewer.text === newerFirst.text &&
      afterNewer.appliedSeq[afterNewer.target] === afterNewer.completedSeq &&
      afterNewer.body.expectedVersion === "3" && afterOlder.selectedBlockText.includes("C-300"));
  } else if (input.mode === "reread-failed") {
    await page.route(input.url, (route) => route.fulfill({
      status: 503, contentType: "text/plain; charset=utf-8",
      body: "the separate reread failed",
    }));
    olderHold.release();
    await waitCategory(input.olderId, "confirmed-reread-failed");
    await startNewerHeld();
    newerHold.release();
    await waitAnyCategory(input.newerId);
    await page.waitForTimeout(100);
    const afterOlder = await stateOf(input.olderId);
    const afterNewer = await stateOf(input.newerId);
    report.snaps.rereadFailed = { older: afterOlder, newer: afterNewer };
    check("a successful write whose reread failed keeps that class when the newer conflict arrives",
      afterOlder.category === "confirmed-reread-failed" && afterOlder.write === "applied-confirmed" &&
      afterOlder.rereadFailed === "true" && afterOlder.body.expectedVersion === "3" &&
      afterNewer.category === "known-conflict" && afterNewer.stale === "false" &&
      afterOlder.selectedBlockText.includes("C-300"));
    check("the failed reread did not acquire the committed version or overwrite the newer result",
      afterNewer.completedSeq > afterOlder.completedSeq &&
      afterNewer.appliedSeq[afterNewer.target] === afterNewer.completedSeq);
  } else {
    const waiting = rereadWait();
    olderHold.release();
    const reread = await waiting;
    const rereadText = await reread.text();
    report.rereadCarriedCommittedRow = rereadText.includes("C-301");
    check("the successful older result reread the committed row",
      reread.status() === 200 && report.rereadCarriedCommittedRow);
    await waitRereadApplied(input.olderId);
    const beforeNewer = await stateOf(input.olderId);
    check("the older success shows a confirmed result and refreshed version",
      beforeNewer.category === "confirmed" && beforeNewer.rereadApplied === "true" &&
      beforeNewer.body.expectedVersion === "4" && beforeNewer.selectedBlockText.includes("C-301"));
    await startNewerHeld();
    newerHold.release();
    await waitCategory(input.newerId, "known-conflict");
    await page.waitForTimeout(100);
    const afterOlder = await stateOf(input.olderId);
    const afterNewer = await stateOf(input.newerId);
    report.snaps.olderFirst = { older: afterOlder, newer: afterNewer };
    check("a later newer result keeps the refreshed row/version from the earlier success",
      afterOlder.category === "confirmed" && afterOlder.rereadApplied === "true" &&
      afterOlder.body.expectedVersion === "4" && afterNewer.body.expectedVersion === "4" &&
      afterNewer.category === "known-conflict" && afterNewer.stale === "false" &&
      afterOlder.selectedBlockText.includes("C-301"));
    check("the newer-started operation is the current completion for that complete key",
      afterNewer.completedSeq > afterOlder.completedSeq &&
      afterNewer.appliedSeq[afterNewer.target] === afterNewer.completedSeq);

    // Re-select the same row without editing its key. The GET is a new page
    // with fresh forms and no carried-over operation results.
    const postsBeforeReselect = report.posts.length;
    const navigation = page.waitForNavigation({ waitUntil: "domcontentloaded" });
    await page.locator("[data-screen-rows] tr.selected a").first().click();
    const reselectResponse = await navigation;
    await page.waitForSelector("form.operation");
    report.reselect = {
      status: reselectResponse ? reselectResponse.status() : null,
      postsBefore: postsBeforeReselect, postsAfter: report.posts.length,
      forms: await page.locator("form.operation").count(),
      older: await stateOf(input.olderId), newer: await stateOf(input.newerId),
    };
    check("re-selecting the same row resets results and reads the new version for both operations",
      report.reselect.status === 200 && report.reselect.postsAfter === postsBeforeReselect &&
      report.reselect.forms === 2 && report.reselect.older.category === null &&
      report.reselect.newer.category === null &&
      report.reselect.older.target === initialOlder.target &&
      report.reselect.newer.target === initialNewer.target &&
      report.reselect.older.body.expectedVersion === "4" &&
      report.reselect.newer.body.expectedVersion === "4" &&
      report.reselect.older.disabled === false && report.reselect.newer.disabled === false);
  }

  // A different complete key has its own ordering boundary. Exercise the same
  // generated state transition in this real browser page without network.
  report.otherKey = await page.evaluate(() => {
    const before = screenOperationState;
    const make = (id, target) => {
      const form = document.createElement("form");
      form.className = "operation";
      form.setAttribute("data-operation-id", id);
      form.setAttribute("data-target-key", target);
      const slot = document.createElement("div");
      slot.className = "operation-answer";
      form.appendChild(slot);
      const button = document.createElement("button");
      button.type = "submit";
      form.appendChild(button);
      document.body.appendChild(form);
      return form;
    };
    screenOperationState = { seq: 0, pending: {}, appliedSeq: {}, completed: {} };
    const a = make("different-key-a", "key-A");
    const b = make("different-key-b", "key-B");
    screenOperationState.pending["different-key-a"] = { seq: 1, target: "key-A" };
    screenOperationState.pending["different-key-b"] = { seq: 2, target: "key-B" };
    screenOperationAccept(b, "different-key-b", 2, "key-B",
      { status: "rejected", code: "INVALID_REQUEST" }, false, false);
    screenOperationAccept(a, "different-key-a", 1, "key-A",
      { status: "rejected", code: "INVALID_REQUEST" }, false, false);
    const out = {
      aStale: a.querySelector(".operation-answer").getAttribute("data-stale"),
      bStale: b.querySelector(".operation-answer").getAttribute("data-stale"),
      applied: structuredClone(screenOperationState.appliedSeq),
      categories: {
        a: a.querySelector(".operation-answer").getAttribute("data-category"),
        b: b.querySelector(".operation-answer").getAttribute("data-category"),
      },
    };
    a.remove(); b.remove(); screenOperationState = before;
    return out;
  });
  check("a response for a different complete key does not stale or replace this key's result",
    report.otherKey.applied["key-A"] === 1 && report.otherKey.applied["key-B"] === 2 &&
    report.otherKey.aStale === "false" && report.otherKey.bStale === "false" &&
    report.otherKey.categories.a === "known-rejection" &&
    report.otherKey.categories.b === "known-rejection");

  check("exactly the two explicitly submitted operation POSTs reached their routes",
    report.posts.length === 2 && new Set(report.posts).size === 2 &&
    report.posts.includes(olderPath) && report.posts.includes(newerPath));
  check("no page error occurred", report.pageErrors.length === 0);
  process.stdout.write(JSON.stringify(report));
} catch (error) {
  report.failure = String(error && error.stack ? error.stack : error);
  process.stdout.write(JSON.stringify(report));
  process.exitCode = 1;
} finally {
  await browser.close();
}
