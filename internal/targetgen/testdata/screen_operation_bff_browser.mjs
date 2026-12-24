// Real-browser observation of the authenticated same-origin browser path:
// synthetic IdP -> reference BFF -> generated screen/app -> existing Host.
//
// Deliberately no context extraHTTPHeaders and no addCookies: the browser must
// obtain its session/CSRF cookies from HTTP responses and the token from the
// same-origin authenticated endpoint. The only route interception here is a
// deliberate 503 at the token endpoint to observe the non-sending failure.
import { access } from "node:fs/promises";
import path from "node:path";
import { pathToFileURL } from "node:url";

const input = JSON.parse(process.env.TEI_SCREEN_OPERATION_BFF_INPUT ?? "{}");
if (!input.bff || !input.idp || !input.pagePath || !input.attacker || !path.isAbsolute(input.browser ?? "") ||
    !path.isAbsolute(input.playwrightRoot ?? "")) {
  throw new Error("BFF browser adapter input is incomplete");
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
  checks: [],
  operationPosts: [],
  tokenRequests: 0,
  pageErrors: [],
  failure: null,
};
const check = (name, condition) => {
  report.checks.push({ name, ok: Boolean(condition) });
  if (!condition) throw new Error("browser check failed: " + name);
};

const bffOrigin = new URL(input.bff).origin;
const pageURL = bffOrigin + input.pagePath;
const operationPathName = (page, action) => new URL(action, page.url()).pathname;

const context = await browser.newContext({ ignoreHTTPSErrors: true });
context.on("request", (request) => {
  const url = new URL(request.url());
  if (url.origin === bffOrigin && url.pathname === "/_bff/csrf-token" && request.method() === "GET") {
    report.tokenRequests += 1;
  }
  if (request.method() === "POST" && !(url.origin === bffOrigin && url.pathname.startsWith("/_bff/"))) {
    report.operationPosts.push(url.pathname);
  }
});

const watchPage = async (name) => {
  const page = await context.newPage();
  page.on("pageerror", (error) => report.pageErrors.push(name + ": " + error.message));
  return page;
};

const waitCategory = (page, category) => page.waitForFunction((want) => {
  const slot = document.querySelector("form.operation .operation-answer");
  return slot && slot.getAttribute("data-category") === want;
}, category, { timeout: 20000 });

const csrfReady = async (page) => {
  await page.waitForFunction(() => window.screenOperationCSRF && window.screenOperationCSRF.delivery);
  return page.evaluate(() => window.screenOperationCSRF.ready);
};

const loginAs = async (page, subject) => {
  const start = new URL("/_bff/login/start", bffOrigin);
  start.searchParams.set("return_to", input.pagePath);
  const startResponse = await page.goto(start.href, { waitUntil: "domcontentloaded" });
  const landedAtIdP = new URL(page.url());
  check("BFF login start redirects to the synthetic IdP with a state",
    startResponse && startResponse.status() === 200 &&
    landedAtIdP.origin === new URL(input.idp).origin && Boolean(landedAtIdP.searchParams.get("state")));
  const [navigation] = await Promise.all([
    page.waitForNavigation({ waitUntil: "domcontentloaded" }),
    page.locator("#login-" + subject).click(),
  ]);
  check("synthetic IdP login returns to the generated screen as " + subject,
    navigation && navigation.status() === 200 &&
    new URL(page.url()).origin === bffOrigin && new URL(page.url()).pathname === "/" &&
    new URL(page.url()).search === new URL(pageURL).search);
  await page.waitForSelector("form.operation");
};

const readExpectedVersion = async (page) =>
  JSON.parse(await page.locator("form.operation").getAttribute("data-body")).expectedVersion;

const submitOperation = async (page, unitPrice) => {
  await page.locator('form.operation input[name="unit_price"]').fill(String(unitPrice));
  const action = await page.locator("form.operation").getAttribute("action");
  const pathname = operationPathName(page, action);
  const responseWait = page.waitForResponse((response) =>
    response.request().method() === "POST" && new URL(response.url()).pathname === pathname,
  { timeout: 20000 });
  await page.locator('form.operation button[type="submit"]').click();
  return responseWait;
};

let pageA;
let pageB;
let pageC;
let pageD;
let pageG;
let pageF;

try {
  pageA = await watchPage("editor-first");
  await loginAs(pageA, "editor");
  const firstView = await csrfReady(pageA);
  check("the editor page fetched the CSRF token at load", Boolean(firstView && firstView.token && firstView.header));
  const pageHTML = await pageA.evaluate(async () => {
    const response = await fetch(window.location.href, { credentials: "same-origin" });
    return { status: response.status, cache: response.headers.get("cache-control"), text: await response.text() };
  });
  check("the authenticated generated page is served no-store",
    pageHTML.status === 200 && pageHTML.cache === "no-store");
  check("the HTML names the token endpoint but does not contain the token",
    pageHTML.text.includes('name="tei-csrf-delivery"') &&
    !pageHTML.text.includes(firstView.token) && !pageA.url().includes(firstView.token));
  check("the CSRF and BFF session cookies are not readable by page script",
    !(await pageA.evaluate(() => document.cookie)).includes("tei-csrf") &&
    !(await pageA.evaluate(() => document.cookie)).includes("__Host-tei-bff-session"));
  check("the first page displays version 3 and price 5",
    await readExpectedVersion(pageA) === "3" &&
    (await pageA.locator('form.operation input[name="unit_price"]').inputValue()) === "5");
  const operationPath = operationPathName(pageA, await pageA.locator("form.operation").getAttribute("action"));

  let first = await submitOperation(pageA, "25");
  let firstBody = {};
  try { firstBody = await first.json(); } catch {}
  check("the normal browser operation is accepted as applied",
    first.status() === 200 && firstBody.status === "applied");
  check("the browser-supplied X-CSRF-Token was the fetched token",
    first.request().headers()["x-csrf-token"] === firstView.token);
  check("the browser request did not itself contain an internal identity header",
    !("x-tei-identity-token" in first.request().headers()));
  await waitCategory(pageA, "confirmed");
  check("the first operation made exactly one operation POST", report.operationPosts.length === 1);

  if (input.expectRereadRefresh) {
    await pageA.waitForFunction(() => {
      const slot = document.querySelector("form.operation .operation-answer");
      return slot && slot.getAttribute("data-reread-applied") === "true";
    }, { timeout: 10000 });
    const afterRefreshView = await csrfReady(pageA);
    check("the successful re-read keeps the same CSRF token",
      afterRefreshView && afterRefreshView.token === firstView.token);
    check("the successful re-read updates the displayed form version to 4",
      await readExpectedVersion(pageA) === "4");
  }

  const tokenBeforeReload = firstView.token;
  await pageA.reload({ waitUntil: "domcontentloaded" });
  await pageA.waitForSelector("form.operation");
  const reloadView = await csrfReady(pageA);
  check("reload fetched the same session-scoped token", reloadView && reloadView.token === tokenBeforeReload);
  check("reload shows the successful version 4 without a POST", await readExpectedVersion(pageA) === "4");
  check("reload did not POST", report.operationPosts.length === 1);

  pageB = await watchPage("second-tab");
  await pageB.goto(pageURL, { waitUntil: "domcontentloaded" });
  await pageB.waitForSelector("form.operation");
  const secondTabView = await csrfReady(pageB);
  check("a second tab in the same session gets the same token, not a replacement",
    secondTabView && secondTabView.token === tokenBeforeReload);
  check("the second tab displays version 4", await readExpectedVersion(pageB) === "4");

  let second = await submitOperation(pageA, "26");
  let secondBody = {};
  try { secondBody = await second.json(); } catch {}
  check("a second write in the first tab is accepted", second.status() === 200 && secondBody.status === "applied");
  await waitCategory(pageA, "confirmed");
  check("the first tab's write was the second operation POST", report.operationPosts.length === 2);

  let stale = await submitOperation(pageB, "27");
  let staleBody = {};
  try { staleBody = await stale.json(); } catch {}
  check("the other tab's old displayed version reaches the Host as a conflict, not a CSRF failure",
    stale.status() === 409 && staleBody.status === "rejected" &&
    staleBody.code === "SAVE_EXPECTED_STATE_CONFLICT" && staleBody.conflict === "row-version");
  await waitCategory(pageB, "known-conflict");
  check("the stale tab did not add a successful write", report.operationPosts.length === 3);

  // A different browser origin has a page but none of this session's cookies or
  // token. A credentialed cross-origin fetch must not read the token endpoint
  // and must not succeed as an operation; a plain cross-origin form POST also
  // cannot carry the required CSRF header and is refused without a write.
  const attackerPage = await watchPage("other-origin");
  await attackerPage.goto(input.attacker, { waitUntil: "domcontentloaded" });
  const crossTokenRead = await attackerPage.evaluate(async (bffURL) => {
    try {
      const response = await fetch(bffURL + "/_bff/csrf-token", { credentials: "include", mode: "cors" });
      const text = await response.text();
      return { readable: true, status: response.status, hasToken: text.includes('"token"') };
    } catch (error) {
      return { readable: false, status: 0, hasToken: false };
    }
  }, input.bff);
  check("another origin cannot read the authenticated token endpoint",
    !crossTokenRead.hasToken);
  const crossAttempt = await attackerPage.evaluate(async ({ bffURL, route }) => {
    try {
      const response = await fetch(bffURL + route, {
        method: "POST", mode: "cors", credentials: "include",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          order_line_id: "3", unit_price: "30",
          expected: { unit_price: "26" }, expectedVersion: "5",
        }),
      });
      return { sent: true, ok: response.ok, status: response.status };
    } catch (error) {
      return { sent: false, ok: false, status: 0 };
    }
  }, { bffURL: input.bff, route: operationPath });
  check("another origin cannot submit a successful credentialed operation", !crossAttempt.ok);
  const crossNavigationWait = attackerPage.waitForNavigation({ waitUntil: "domcontentloaded", timeout: 10000 }).catch(() => null);
  await attackerPage.evaluate(({ bffURL, route }) => {
    const form = document.createElement("form");
    form.method = "POST";
    form.action = bffURL + route;
    const field = document.createElement("input");
    field.name = "unit_price";
    field.value = "31";
    form.appendChild(field);
    document.body.appendChild(form);
    form.submit();
  }, { bffURL: input.bff, route: operationPath });
  const crossNavigation = await crossNavigationWait;
  check("another origin's plain form POST does not get an accepted operation response",
    crossNavigation && [401, 403].includes(crossNavigation.status()));
  await attackerPage.close();

  // The editor screen is left in history behind an intermediate GET. After
  // the browser switches to viewer, Back must not restore the old editor
  // document with its old token; this depends on the no-store response.
  pageG = await watchPage("history-before-switch");
  await pageG.goto(pageURL, { waitUntil: "domcontentloaded" });
  await pageG.waitForSelector("form.operation");
  const historyEditorView = await csrfReady(pageG);
  await pageG.evaluate(() => { window.__bffHistoryProbe = "editor-document"; });
  const healthResponse = await pageG.goto(bffOrigin + "/healthz", { waitUntil: "domcontentloaded" });
  check("the intermediary health GET used the BFF and was no-store",
    healthResponse && healthResponse.status() === 200 && healthResponse.headers()["cache-control"] === "no-store");

  // Deliberately make the authenticated token endpoint fail. The page still
  // loads (the upstream read succeeds), but no operation POST is sent.
  pageF = await watchPage("token-unavailable");
  await pageF.route((url) => new URL(url).pathname === "/_bff/csrf-token",
    (route) => route.fulfill({ status: 503, contentType: "application/json", body: '{"error":"test"}' }));
  await pageF.goto(pageURL, { waitUntil: "domcontentloaded" });
  await pageF.waitForSelector("form.operation");
  const failedView = await csrfReady(pageF);
  check("a failed token read resolves as unavailable, not as a token", failedView === null);
  const postsBeforeFailure = report.operationPosts.length;
  await pageF.locator('form.operation input[name="unit_price"]').fill("28");
  await pageF.locator('form.operation button[type="submit"]').click();
  await waitCategory(pageF, "not-sent");
  check("a page without a CSRF token makes zero POSTs", report.operationPosts.length === postsBeforeFailure);
  const notSent = await pageF.evaluate(() => {
    const slot = document.querySelector("form.operation .operation-answer");
    const button = document.querySelector('form.operation button[type="submit"]');
    return {
      category: slot && slot.getAttribute("data-category"),
      write: slot && slot.getAttribute("data-write"),
      text: slot && slot.textContent,
      pending: Object.keys(screenOperationState.pending).length,
      buttonDisabled: button && button.disabled,
    };
  });
  check("token failure is a not-sent state, not a write outcome",
    notSent.category === "not-sent" && notSent.write === "not-written" &&
    notSent.text.includes("送信していません") && notSent.pending === 0 && notSent.buttonDisabled === false);
  await pageF.close();
  pageF = null;

  // A fresh editor page is loaded while the editor session is active. Then the
  // same browser logs in as viewer. The old editor tab keeps its old token and
  // DOM, but the BFF session cookie, CSRF cookie and identity are now viewer's.
  pageC = await watchPage("old-editor-tab");
  await pageC.goto(pageURL, { waitUntil: "domcontentloaded" });
  await pageC.waitForSelector("form.operation");
  const oldEditorView = await csrfReady(pageC);
  check("the old editor tab was loaded at version 5", await readExpectedVersion(pageC) === "5");

  pageD = await watchPage("viewer-login");
  await loginAs(pageD, "viewer");
  const viewerView = await csrfReady(pageD);
  check("account switch issues a different CSRF token",
    viewerView && viewerView.token && viewerView.token !== oldEditorView.token);
  check("the pre-switch history tab was loaded with the editor token", historyEditorView.token === oldEditorView.token);

  const backResponse = await pageG.goBack({ waitUntil: "domcontentloaded" });
  await pageG.waitForSelector("form.operation");
  const afterBackView = await csrfReady(pageG);
  check("Back after the account switch reloads with the viewer session, not the old editor session",
    backResponse && backResponse.status() === 200 && afterBackView &&
    afterBackView.token === viewerView.token && afterBackView.token !== oldEditorView.token);
  check("Back did not restore the old editor document from browser memory",
    (await pageG.evaluate(() => typeof window.__bffHistoryProbe)) === "undefined");
  const beforeForwardPosts = report.operationPosts.length;
  const forwardResponse = await pageG.goForward({ waitUntil: "domcontentloaded" });
  check("Forward returns to the intermediary GET without an operation POST",
    forwardResponse && forwardResponse.status() === 200 && report.operationPosts.length === beforeForwardPosts);
  const backAgain = await pageG.goBack({ waitUntil: "domcontentloaded" });
  await pageG.waitForSelector("form.operation");
  const afterBackAgainView = await csrfReady(pageG);
  check("Back through history keeps the current viewer token", backAgain && afterBackAgainView &&
    afterBackAgainView.token === viewerView.token);

  const postsBeforeSwitch = report.operationPosts.length;
  let switched = await submitOperation(pageC, "28");
  let switchedBody = {};
  try { switchedBody = await switched.json(); } catch {}
  check("the old editor tab cannot post with the new viewer session",
    switched.status() === 403 && switchedBody.status === "rejected" && switchedBody.code === "HOST_REFUSED");
  await waitCategory(pageC, "known-rejection");
  check("the account-switch attempt was a new POST that was refused", report.operationPosts.length === postsBeforeSwitch + 1);

  // Use the browser's real viewer page and cookies to perform a CSRF-protected
  // logout. The fetch follows the 303 to a GET / which must now be 401.
  const logoutStatus = await pageD.evaluate(async () => {
    const tokenResponse = await fetch("/_bff/csrf-token", { credentials: "same-origin", cache: "no-store" });
    if (!tokenResponse.ok) return "token-status-" + tokenResponse.status;
    const delivery = await tokenResponse.json();
    const response = await fetch("/_bff/logout", {
      method: "POST", credentials: "same-origin", headers: { [delivery.header]: delivery.token },
    });
    return response.status;
  });
  check("browser logout with the CSRF token invalidates the viewer session", logoutStatus === 401);

  // The viewer DOM still has its old token, but the session cookies are gone.
  const postsBeforeLogout = report.operationPosts.length;
  let afterLogout = await submitOperation(pageD, "29");
  check("an old loaded tab after logout is refused by the BFF", afterLogout.status() === 401);
  check("the logout attempt was a POST with no confirmed write", report.operationPosts.length === postsBeforeLogout + 1);
  await pageD.waitForFunction(() => {
    const slot = document.querySelector("form.operation .operation-answer");
    return slot && slot.getAttribute("data-category");
  });
  const afterLogoutCategory = await pageD.evaluate(() =>
    document.querySelector("form.operation .operation-answer").getAttribute("data-category"));
  check("logout does not present the refused request as a confirmed write",
    afterLogoutCategory !== "confirmed");

  // Log in again as the SAME external subject in the same browser. The old
  // viewer tab keeps its previous session's token while its cookie is now the
  // newly issued one. The Host must refuse that old tab before any write.
  await loginAs(pageD, "viewer");
  const reLoginView = await csrfReady(pageD);
  check("logging in again as the same subject rotates the CSRF token",
    reLoginView && reLoginView.token && reLoginView.token !== viewerView.token);
  const postsBeforeSamePrincipal = report.operationPosts.length;
  let samePrincipalOldTab = await submitOperation(pageG, "30");
  let samePrincipalBody = {};
  try { samePrincipalBody = await samePrincipalOldTab.json(); } catch {}
  check("an old tab from the same-Principal previous session is refused",
    samePrincipalOldTab.status() === 403 && samePrincipalBody.status === "rejected" &&
    samePrincipalBody.code === "HOST_REFUSED");
  await waitCategory(pageG, "known-rejection");
  check("same-Principal re-login old-tab refusal made one new POST",
    report.operationPosts.length === postsBeforeSamePrincipal + 1);

  check("all operation POSTs used the declared generated route",
    report.operationPosts.every((pathname) => pathname === operationPath));
  check("no browser page error occurred", report.pageErrors.length === 0);
  process.stdout.write(JSON.stringify(report));
} catch (error) {
  report.failure = String(error && error.stack ? error.stack : error);
  process.stdout.write(JSON.stringify(report));
  process.exitCode = 1;
} finally {
  if (pageF) await pageF.close().catch(() => {});
  await browser.close();
}
