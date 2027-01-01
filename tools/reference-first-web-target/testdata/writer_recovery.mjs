// The Go test owns the relay and both DB observers. No response is supplied
// by Playwright. Known-ID refusal probes additionally use the same page's
// credentials and generated HTTP endpoint, without a discoverable button.
import assert from "node:assert/strict";
import path from "node:path";
import { createInterface } from "node:readline";
import { pathToFileURL } from "node:url";

const lines = createInterface({ input: process.stdin })[Symbol.asyncIterator]();
const receive = async () => JSON.parse((await lines.next()).value);
const input = await receive();
const root = process.env.TEI_PLAYWRIGHT_ROOT;
const executablePath = process.env.TEI_BROWSER_BINARY;
if (!root || !executablePath) throw Error("Set TEI_PLAYWRIGHT_ROOT and TEI_BROWSER_BINARY");
const entry = path.join(root, "node_modules", "playwright-core", "index.mjs");
const { chromium } = await import(pathToFileURL(entry).href);
const launch = () => chromium.launch({ executablePath, headless: true, args: ["--no-sandbox", "--disable-dev-shm-usage"] });
let browser = await launch(), device;
const sessions = new Set();
// Closing and opening a browser context has no timeout of its own.
const within = (step, work, timeout = 20000) => {
  let timer;
  return Promise.race([work, new Promise((_, reject) => {
    timer = setTimeout(() => { console.error("browser step did not finish: " + step); reject(Error(step + " did not finish")); }, timeout);
  })]).finally(() => clearTimeout(timer));
};
const navigate = async (page, destination, user, renewals = 0) => {
  if (input.oidc) assert.equal((await page.context().cookies()).length, 0);
  // A new, anonymous VM browser can reach a temporarily unavailable
  // gate. Only repeat the initial GET before any credentials or callback.
  // Do not reuse this path for signed-in reloads or any POST.
  for (let start = 0; ; start++) {
    let unavailable = false;
    try {
      const first = await page.goto(destination.href, input.vm ? {waitUntil: "domcontentloaded", timeout: 90000} : {});
      unavailable = first?.status() === 503 && first.url() === destination.href;
    } catch (err) {
      if (!err.message.includes("net::ERR_HTTP_RESPONSE_CODE_FAILURE")) throw err;
      unavailable = true;
    }
    if (!unavailable) break;
    assert.ok(input.vm && input.oidc && start < 2, "initial login navigation unavailable");
    assert.equal((await page.context().cookies()).length, 0);
    console.error("Anonymous initial navigation unavailable, starting a new GET");
    await new Promise(resolve => setTimeout(resolve, 2000 * (start + 1)));
  }
  if (!input.oidc) return;
  // Never submit credentials to an unexpected form or origin.
  const issuer = new URL(input.oidc.issuer);
  const login = new URL(page.url());
  assert.ok(login.origin === issuer.origin && login.pathname === issuer.pathname + "/protocol/openid-connect/auth");
  const form = page.locator("#kc-form-login");
  assert.ok(new URL(await form.getAttribute("action")).origin === issuer.origin);
  await form.locator("#username").fill(user);
  await form.locator("#password").fill(input.oidc[user]);
  // Only a *completed* code exchange followed by an immediate refusal of
  // the initial document GET may lead to another real sign-in. Never retry
  // the login submission, the callback, or any application POST.
  const [document] = await Promise.all([
    page.waitForResponse(r => r.request().isNavigationRequest() &&
      r.request().method() === "GET" && r.url() === destination.href, {timeout: input.vm ? 90000 : 45000}),
    form.locator("#kc-login").click(input.vm ? {timeout: 90000} : {}),
  ]);
  const from = document.request().redirectedFrom();
  assert.ok(from && new URL(from.url()).origin === destination.origin &&
    new URL(from.url()).pathname === "/callback");
  assert.equal((await from.response()).status(), 303);
  if (document.status() === 302 || document.status() === 503) {
    // Allow a bounded cold start only before the first successful VM login.
    // Each refusal discards the browser session. Never repeat a business request.
    const cold = input.vm && sessions.size === 0 && !device;
    console.error("Initial document refusal HTTP %d, prior renewals %d", document.status(), renewals);
    assert.ok(renewals < (cold ? 3 : 1), "another refusal immediately after fresh login");
    if (document.status() === 302) {
      const target = new URL(document.headers().location);
      assert.ok(target.origin === issuer.origin && target.pathname === login.pathname);
      await page.waitForURL(target.href);
    }
    console.error("Fresh sign-in required after initial document GET HTTP %d", document.status());
    await page.context().clearCookies();
    if (cold) await new Promise(resolve => setTimeout(resolve, 2000 * (renewals + 1)));
    return navigate(page, destination, user, renewals + 1);
  }
  assert.equal(document.status(), 200);
  await page.waitForURL(destination.href);
  const session = (await page.context().cookies(destination.origin)).find(c => c.name === "tei_session");
  assert.ok(session?.httpOnly && session.sameSite === "Lax" && /^[A-Za-z0-9_-]{43}$/.test(session.value));
  assert.ok(!sessions.has(session.value));
  sessions.add(session.value);
  console.error("Keycloak screen login: %s, new HttpOnly session, device %s", user, device ? "B" : "A");
};
try {
  const url = new URL(input.url);
  url.searchParams.set("order_id", "1001");
  url.searchParams.set("selected", JSON.stringify({ "sales.order_line.order_line_id": "3" }));
  const differentOrder = new URL(input.url);
  differentOrder.searchParams.set("order_id", "1002");
  const errors = [], posts = [];
  const login = async ({ headers, cookies }) => {
    const context = await browser.newContext({ extraHTTPHeaders: headers });
    if (!input.oidc) await context.addCookies(Object.entries(cookies).map(([name, value]) => ({ name, value, url: url.origin })));
    // The guest path can include both result lookup and automatic acknowledgement.
    context.setDefaultTimeout(input.vm ? 90000 : 10000);
    // The first navigation can include cold Keycloak initialization.
    if (input.oidc) context.setDefaultNavigationTimeout(45000);
    context.on("page", tab => tab.on("pageerror", error => errors.push(error.message)));
    context.on("request", request => {
      if (request.method() === "POST" && new URL(request.url()).origin === url.origin) posts.push(new URL(request.url()).pathname);
    });
    return context;
  };
  if (input.oidc) {
    // The session at the login entry ends while the screen is open. The entry
    // refuses the save, so signing in again must leave the row ready to save.
    const ended = await login(input.initial);
    const open = await ended.newPage();
    await navigate(open, url, input.initial);
    await open.locator('form.operation input[name="unit_price"]').fill("35");
    await ended.clearCookies();
    const [refusal] = await Promise.all([
      open.waitForResponse(r => r.url() === url.origin + input.route && r.request().method() === "POST"),
      open.locator('form.operation button[type="submit"]').click(),
    ]);
    assert.equal(refusal.status(), 401);
    await open.locator('.operation-answer[data-category="known-rejection"]').waitFor();
    const next = await ended.newPage();
    await navigate(next, url, input.initial);
    assert.equal(await next.locator('form.operation input[name="unit_price"]').inputValue(), "25");
    assert.equal(await next.locator('form.operation button[type="submit"]').isEnabled(), true);
    await ended.close();
    posts.length = 0;
    console.error("ended session: save refused by the login entry, row ready after signing in again");
  }
  let context = await login(input.initial);
  let page = await context.newPage();
  const form = page.locator("form.operation");
  const price = form.locator('input[name="unit_price"]');
  const save = form.locator('button[type="submit"]');
  const lookup = form.locator("button.operation-lookup");
  const unknown = form.locator('.operation-answer[data-category="outcome-unknown"]');
  const click = async (button, route) => {
    const [response] = await Promise.all([
      page.waitForResponse(r => r.url() === url.origin + route && r.request().method() === "POST"),
      button.click(),
    ]);
    return response;
  };
  await navigate(page, url, input.initial);
  assert.equal(await price.inputValue(), "25");
  await price.fill("35");
  const lost = await click(save, input.route);
  const attempt = lost.request().headers()["x-tei-attempt"];
  assert.equal(lost.request().headers()["x-tei-resume-required"], "2");
  const original = lost.request().postDataJSON();
  assert.match(attempt, /^[0-9a-f]{32}$/);
  assert.deepEqual(original, { order_line_id: "3", unit_price: "35", expected: { unit_price: "25" }, expectedVersion: "2" });
  assert.equal(lost.status(), 502);
  assert.equal((await lost.json()).code, "HOST_OUTCOME_UNKNOWN");
  await unknown.waitFor();
  const checkpoint = phase => {
    assert.deepEqual(errors, []);
    console.log(JSON.stringify({ phase, attempt }));
  };
  if (input.inFlight) {
    assert.equal(lost.headers()["x-tei-attempt"], undefined);
    await context.clearCookies();
    await navigate(page, url, input.initial);
  } else await page.reload();
  await unknown.waitFor();
  const current = JSON.parse(await form.getAttribute("data-body"));
  assert.equal(current.expected.unit_price, "35");
  assert.equal(current.expectedVersion, "3");
  assert.equal(await save.isDisabled(), true);
  await lookup.waitFor();
  const resumeKey = "tei.resume.v1." + attempt;
  const checkDurableHint = async () => {
    const storage = await page.evaluate(() => Object.entries(localStorage));
    assert.equal(storage.length, 1);
    assert.equal(storage[0][0], resumeKey);
    const hint = JSON.parse(storage[0][1]);
    assert.deepEqual(Object.keys(hint).sort(), ["row", "source"]);
    assert.match(hint.row, /^[a-f0-9]{64}$/);
    assert.match(hint.source, /^[a-f0-9]{64}$/);
  };
  await checkDurableHint();
  assert.deepEqual(posts, [input.route]);
  checkpoint("lost");
  // Looking for saves must not take away the lookup of an attempt that only this
  // browser still names, nor offer an attempt twice when the Host lists it too.
  const findKeepingHint = async (status, ids) => {
    const response = await click(page.locator("button.operation-discover"), input.route + "/result");
    assert.equal(response.status(), status);
    if (ids) assert.deepEqual((await response.json()).attempts, ids);
    await page.locator("button.operation-discover:enabled").waitFor();
    assert.equal(await page.locator("[data-recovery-list] button.operation-lookup:enabled").count(), 1);
    assert.equal(await page.locator('[data-recovery-list] .operation-answer[data-category="outcome-unknown"]').count(), 1);
    await checkDurableHint();
  };
  const phases = ["same-tab", "same-tab-scope", "other", "copy", ...(input.rebound ? ["rebound"] : []), "missing", "altered", ...(input.oidc ? [] : ["signed-out"]), "revoked", "scope"];
  for (const phase of phases) {
    assert.equal(await receive(), phase);
    const resume = !phase.startsWith("same-tab");
    if (phase === "other") {
      // The original tab no longer shows the selected row.
      await page.goto(differentOrder.href);
      assert.equal(await page.locator("form.operation").count(), 0);
      await page.locator("[data-recovery-list] button.operation-lookup").waitFor();
      await page.close();
      page = await context.newPage();
      // Even with a new tab, the selected row must not offer a second save.
      await page.goto(url.href);
      assert.equal(await page.evaluate(() => sessionStorage.length), 0);
      assert.equal(await page.locator('form.operation button[type="submit"]').isDisabled(), true);
      await page.locator("[data-recovery-list] button.operation-lookup").waitFor();
      await page.goto(differentOrder.href);
    } else if (phase !== "same-tab") {
      await page.reload();
    }
    const panel = resume ? page.locator("[data-recovery-list]") : form;
    if (resume) {
      assert.deepEqual((await page.locator("[data-screen-rows] td.key").allTextContents()).sort(), ["4", "5"]);
      assert.equal(await page.locator("form.operation").count(), 0);
      await panel.locator('.operation-answer[data-category="outcome-unknown"]').waitFor();
      await checkDurableHint();
    }
    if (!input.oidc) await context.setExtraHTTPHeaders(phase === "signed-out" ? {} : input.initial.headers);
    const result = await click(panel.locator("button.operation-lookup"), input.route + "/result");
    assert.equal(result.request().headers()["x-tei-attempt"], attempt);
    if (resume) assert.equal(result.request().headers()["x-tei-lookup"], "1");
    assert.deepEqual(result.request().postDataJSON(), resume ? { resume: true } : original);
    let timer;
    const answer = await Promise.race([
      result.json(),
      new Promise((_, reject) => {
        timer = setTimeout(() => reject(Error(phase + ": lookup response body timed out (HTTP " + result.status() + ")")), 10000);
      }),
    ]).finally(() => clearTimeout(timer));
    assert.equal(result.status(), 502);
    assert.equal(answer.code, ["rebound", "missing", "altered", "scope"].includes(phase) ? "LOOKUP_NOT_RECORDED" : "LOOKUP_UNAVAILABLE");
    await panel.locator('.operation-answer[data-category="outcome-unknown"][data-lookup-failed="true"]').waitFor();
    await checkDurableHint();
    if (!resume) assert.equal(await save.isDisabled(), true);
    // The answer to the save was lost, so no lookup lets it be given up.
    assert.equal(await page.locator(".operation-release").count(), 0);
    if (phase === "other") await findKeepingHint(502);
    if (phase === "missing") await findKeepingHint(200, []);
    checkpoint(phase);
  }
  assert.equal(await receive(), "listed");
  await findKeepingHint(200, [attempt]);
  checkpoint("listed");
  const lookups = phases.length + 3;
  const endpoint = input.route + "/result";
  const assertPosts = n => assert.deepEqual(posts, [input.route, ...Array(n).fill(endpoint)]);
  assertPosts(lookups);
  await page.evaluate(() => { sessionStorage.clear(); localStorage.clear(); });
  await context.clearCookies();
  await context.close();
  await browser.close();
  checkpoint("browser-exited");
  input.relogin = await receive();
  if (input.oidc) {
    const { launchDevice } = await import("./isolated_device.mjs");
    device = await launchDevice({ chromium, ports: [Number(url.port), Number(new URL(input.oidc.issuer).port)] });
    browser = device.browser;
  } else {
    browser = await launch();
  }
  context = null;
  const fresh = async credentials => {
    if (context) {
      await within("clear storage", page.evaluate(() => { sessionStorage.clear(); localStorage.clear(); }));
      await within("clear cookies", context.clearCookies());
      await within("close context", context.close());
    }
    context = await within("open context", login(credentials));
    page = await within("open page", context.newPage());
    await navigate(page, differentOrder, credentials);
    assert.deepEqual(await page.evaluate(() => [localStorage.length, sessionStorage.length]), [0, 0]);
    assert.equal(await page.locator("form.operation, button.operation-lookup").count(), 0);
  };
  const assertRequest = (response, body, id) => {
    const request = response.request();
    assert.equal(request.headers()["x-tei-lookup"], "1");
    assert.equal(request.headers()["x-tei-attempt"], id);
    assert.deepEqual(request.postDataJSON(), body);
  };
  const discover = async ids => {
    const response = await click(page.locator("button.operation-discover"), endpoint);
    assertRequest(response, { pending: true }, undefined);
    const payload = await response.json();
    if (ids === null) {
      assert.equal(response.status(), 502);
      assert.equal(payload.code, "LOOKUP_UNAVAILABLE");
      assert.ok(!JSON.stringify(payload).includes(attempt));
    } else {
      assert.equal(response.status(), 200);
      assert.equal(payload.status, "pending");
      assert.deepEqual(payload.attempts, ids);
    }
    if (!ids?.length) assert.equal(await page.locator("button.operation-lookup").count(), 0);
  };
  let revokedPosts = 0;
  if (input.inFlight) {
    assert.equal(await receive(), "before-outage");
    await fresh(input.relogin);
    await discover([attempt]);
    checkpoint("before-outage");
    assert.equal(await receive(), "outage");
    const blocked = await page.evaluate(async ({endpoint, attempt}) =>
      Promise.all([{pending:true}, {resume:true}, {acknowledge:true}].map(async body => {
        const headers = {"Content-Type":"application/json","X-Tei-Lookup":"1"};
        if (!body.pending) headers["X-Tei-Attempt"] = attempt;
        const response = await fetch(endpoint, {
          method:"POST", credentials:"same-origin", redirect:"error", headers, body:JSON.stringify(body),
        });
        return [response.status, await response.json()];
      })), {endpoint, attempt});
    for (const result of blocked) assert.deepEqual(result, [503, {status:"rejected", code:"HOST_REFUSED"}]);
    checkpoint("outage");
    assert.equal(await receive(), "restored");
    await discover([attempt]);
    checkpoint("restored");
    assert.equal(await receive(), "late-lookup");
    const listing = page.locator("[data-recovery-list]");
    const late = await click(listing.locator("button.operation-lookup"), endpoint);
    assertRequest(late, {resume:true}, attempt);
    assert.equal(late.status(), 502);
    assert.equal(late.headers()["x-tei-attempt"], undefined);
    assert.deepEqual(await late.json(), {status:"unknown", code:"LOOKUP_UNAVAILABLE"});
    await listing.locator('.operation-answer[data-category="outcome-unknown"][data-lookup-failed="true"]').waitFor();
    revokedPosts += 6;
    assertPosts(lookups + revokedPosts);
    checkpoint("late-lookup");
  }
  if (input.oidc) {
    const sessionCookie = async context =>
      (await context.cookies(url.origin)).find(cookie => cookie.name === "tei_session")?.value;
    for (const action of ["logout", "disable"]) {
      assert.equal(await receive(), action + "-ready");
      const active = [], dormant = [], combined = [];
      // Each probe has a separate real login. Only the active group makes
      // requests during disable, so the other cookies cannot be invalidated
      // as a side effect of a failed request during that interval.
      for (const group of action === "disable" ? (input.rollback ? [active, combined, dormant] : [active, dormant]) : [active]) {
        for (const body of [{pending:true}, {resume:true}, {acknowledge:true}]) {
          await fresh(input.relogin);
          await discover([attempt]);
          revokedPosts++;
          const cookie = await sessionCookie(context);
          assert.ok(cookie && sessions.has(cookie));
          const session = {context, page, body, cookie, requests: 0};
          context.on("request", () => { session.requests++; });
          group.push(session);
          context = null;
        }
      }
      checkpoint(action + "-ready");
      const assertDormant = async session => {
        assert.ok((await sessionCookie(session.context)) === session.cookie);
        assert.equal(session.requests, 0);
      };
      const rejectAll = async (phase, group, status = 401) => {
        assert.equal(await receive(), phase);
        for (const session of group) {
          if (group !== active) await assertDormant(session);
          const observed = session.page.waitForRequest(r =>
            r.method() === "POST" && r.url() === url.origin + endpoint);
          const result = await session.page.evaluate(async ({ endpoint, attempt, body }) => {
            const headers = { "Content-Type": "application/json", "X-Tei-Lookup": "1" };
            if (!body.pending) headers["X-Tei-Attempt"] = attempt;
            const response = await fetch(endpoint, {
              method: "POST", credentials: "same-origin", redirect: "error",
              headers, body: JSON.stringify(body),
            });
            return {status: response.status, answer: await response.json()};
          }, {endpoint, attempt, body: session.body});
          if (input.vm) console.error("VM browser %s HTTP %d", phase, result.status);
          assert.deepEqual(result, {status, answer: {status: "rejected", code: "HOST_REFUSED"}});
          const request = await observed;
          if (group !== active || input.custodian && ["partial", "missing-row", "offline"].includes(phase)) {
            if (group !== active) assert.equal(session.requests, 1);
            assert.deepEqual(request.postDataJSON(), session.body);
            const cookies = (await request.headerValue("cookie") || "").split(/;\s*/);
            assert.ok(cookies.includes("tei_session=" + session.cookie));
          }
          revokedPosts++;
        }
        if (group === active) for (const session of dormant) await assertDormant(session);
        checkpoint(phase);
      };
      if (input.partition && action === "logout") {
        await rejectAll("failover", active, 503);
        await rejectAll("recovered", active);
      }
      await rejectAll(action, active, input.vm && action === "disable" ? 503 : 401);
      if (action === "disable") {
        if (input.rollback) await rejectAll("combined", combined, input.vm ? 503 : 401);
        if (input.custodian) {
          for (const phase of ["partial", "missing-row", "offline"]) {
            await rejectAll(phase, active, 503);
          }
        }
        await rejectAll("enable", active);
        await rejectAll("dormant", dormant);
      }
      for (const session of [...active, ...combined, ...dormant]) await session.context.close();
    }
    assert.equal(revokedPosts, input.custodian ? 36 : input.rollback ? 27 : input.partition ? 27 : input.inFlight ? 27 : 21);
  }
  const refused = ["peer", "wrong", "copied", ...(input.rebound ? ["moved"] : []), "denied"];
  for (const phase of refused) {
    assert.equal(await receive(), phase);
    await fresh(phase === "peer" ? input.peer : input.relogin);
    await discover(["peer", "moved"].includes(phase) ? [] : null);
    for (const body of [{ resume: true }, { acknowledge: true }]) {
      const result = await page.evaluate(async ({ endpoint, attempt, body }) => {
        const response = await fetch(endpoint, {
          method: "POST", credentials: "same-origin", redirect: "error",
          headers: { "Content-Type": "application/json", "X-Tei-Lookup": "1", "X-Tei-Attempt": attempt },
          body: JSON.stringify(body),
        });
        return { status: response.status, answer: await response.json() };
      }, { endpoint, attempt, body });
      assert.equal(result.status, 502);
      assert.equal(result.answer.code, body.resume && ["peer", "moved"].includes(phase) ? "LOOKUP_NOT_RECORDED" : "LOOKUP_UNAVAILABLE");
    }
    checkpoint(phase);
  }
  const negativeCount = lookups + revokedPosts + 3 * refused.length;
  assertPosts(negativeCount);
  assert.equal(await receive(), "discover");
  await fresh(input.relogin);
  await discover([attempt]);
  const panel = page.locator("[data-recovery-list]");
  await panel.locator('.operation-answer[data-category="outcome-unknown"]').waitFor();
  assertPosts(negativeCount + 1);
  checkpoint("discover");
  assert.equal(await receive(), "revoked-after-list");
  const revoked = await click(panel.locator("button.operation-lookup"), endpoint);
  assertRequest(revoked, { resume: true }, attempt);
  assert.equal(revoked.status(), 502);
  assert.equal((await revoked.json()).code, "LOOKUP_UNAVAILABLE");
  await panel.locator('.operation-answer[data-category="outcome-unknown"][data-lookup-failed="true"]').waitFor();
  assertPosts(negativeCount + 2);
  checkpoint("revoked-after-list");
  assert.equal(await receive(), "original");
  if (input.vm) page.on("response", response => {
    if (response.url() === url.origin + endpoint && response.request().method() === "POST")
      console.error("VM browser original HTTP %d", response.status());
  });
  const [ack, result] = await Promise.all([
    page.waitForResponse(r => r.url() === url.origin + endpoint && r.request().postDataJSON()?.acknowledge === true),
    click(panel.locator("button.operation-lookup"), endpoint),
  ]);
  assertRequest(result, { resume: true }, attempt);
  assert.equal(result.status(), 200);
  assert.equal((await result.json()).code, "LOOKUP_CONFIRMED");
  assertRequest(ack, { acknowledge: true }, attempt);
  if (input.inFlight) {
    assert.equal(ack.status(), 502);
    assert.equal(ack.headers()["x-tei-attempt"], undefined);
    assert.deepEqual(await ack.json(), {status:"unknown",code:"LOOKUP_UNAVAILABLE"});
    await panel.locator('.operation-answer[data-category="confirmed"][data-acknowledged="false"]').waitFor();
    await context.clearCookies();
    await navigate(page, url, input.relogin);
  } else {
  assert.equal(ack.status(), 200);
  assert.equal(ack.headers()["x-tei-attempt"], attempt);
  assert.equal((await ack.json()).status, "acknowledged");
  await panel.locator('.operation-answer[data-category="confirmed"][data-acknowledged="true"]').waitFor();
  await page.goto(url.href);
  }
  assert.equal(await page.locator('form.operation input[name="unit_price"]').inputValue(), "35");
  assert.equal(await page.locator("button.operation-lookup").count(), 0);
  assert.equal(await page.locator('.operation-answer[data-category="outcome-unknown"]').count(), 0);
  assert.equal(await page.evaluate(id => JSON.stringify(localStorage).includes(id), attempt), false);
  assertPosts(negativeCount + 4);
  checkpoint("original");
  assert.equal(await receive(), "empty");
  await fresh(input.relogin);
  await discover([]);
  assertPosts(negativeCount + 5);
  checkpoint("empty");
} catch (error) {
  // Playwright diagnostics can contain authorization URLs and form values.
  // Print it now: closing the device can fail too and would replace this error.
  if (input.oidc) {
    const failure = Error("OIDC browser failure (" + (error.message?.match(/net::ERR_[A-Z_]+/)?.[0] || error.name) + ") at " + (error.stack?.split("\n").find(line => line.includes("writer_recovery.mjs:"))?.match(/mjs:\d+/)?.[0] || "unknown step"));
    console.error(failure.message);
    throw failure;
  }
  console.error("writer recovery browser failure", error);
  throw error;
} finally {
  // Two sequential Docker cleanup calls each allow 30 s, in addition to CDP close.
  if (device) await within("close device", device.close(), 90000);
  else await browser.close();
}
