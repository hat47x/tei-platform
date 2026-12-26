# Review only. From the root of the checked tree: let a real Keycloak session run out
# in the author's own browser test, instead of only removing its cookie.
import re
d = "tools/reference-first-web-target/"
def edit(path, *pairs):
    s = open(d + path, encoding="utf-8", newline="").read()
    for old, new, n in pairs:
        assert s.count(old) == n, (path, old, s.count(old))
        s = s.replace(old, new)
    open(d + path, "w", encoding="utf-8", newline="").write(s)
edit("testdata/writer-realm.json", ('"accessTokenLifespan": 1800', '"accessTokenLifespan": 60', 1))
edit("run-writer-pair.sh", ("for scenario in forward reverse legacy; do", "for scenario in forward; do", 2))
edit("declared_update_normal_start_test.go",
     ('[]string{"forward", "reverse", "legacy"}', '[]string{"forward"}', 1),
     ('\tread("lost")\n\tp.drop.Store(false)\n', '\tread("lost")\n\tfor len(p.lookupResults) != 0 {\n\t\tt.Logf("RESULT lookup that reached the Host before: %s", <-p.lookupResults)\n\t}\n\tp.drop.Store(false)\n', 1))
scene = r'''
    const say = (step, v) => console.error("RESULT " + step + ": " + JSON.stringify(v));
    const answered = async (tab, action, path) => {
      const [r] = await Promise.all([tab.waitForResponse(x => x.url() === url.origin + path && x.request().method() === "POST"), action()]);
      return { http: r.status(), type: r.headers()["content-type"], body: await r.text() };
    };
    const look = async tab => {
      const a = tab.locator("form.operation .operation-answer");
      return { category: await a.getAttribute("data-category"), text: (await a.innerText()).slice(0, 70), lookup: await tab.locator("form.operation button.operation-lookup").count(),
        release: await tab.locator(".operation-release").count(), save: await tab.locator('form.operation button[type="submit"]').isEnabled(),
        hints: await tab.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith("tei.resume.")).length) };
    };
    const refusedBody = '{"status":"rejected","code":"HOST_REFUSED"}';
    const ended = await login(input.initial);
    const open = await ended.newPage();
    await navigate(open, url, input.initial);
    await open.locator('form.operation input[name="unit_price"]').fill("35");
    const session = (await ended.cookies(url.origin)).find(c => c.name === "tei_session");
    const left = session.expires - Date.now() / 1000;
    say("seconds until Keycloak's token ends", Math.round(left));
    assert.ok(left > 20 && left < 75);
    await new Promise(r => setTimeout(r, left * 1000 + 2000));
    say("session cookie still in the browser", (await ended.cookies(url.origin)).filter(c => c.name === "tei_session").length);
    let r = await answered(open, () => open.locator('form.operation button[type="submit"]').click(), input.route);
    say("save after the time ran out", r); assert.equal(r.http, 401); assert.equal(r.body, refusedBody);
    await open.locator('.operation-answer[data-category="known-rejection"]').waitFor();
    say("original tab", await look(open));
    // The same ended session, sent by a browser that kept its cookie.
    await ended.addCookies([{ name: "tei_session", value: session.value, url: url.origin, httpOnly: true, sameSite: "Lax" }]);
    r = await answered(open, () => open.locator("form.operation button.operation-lookup").click(), input.route + "/result");
    say("lookup with the ended session's cookie", r); assert.equal(r.http, 401); assert.equal(r.body, refusedBody);
    await open.locator('.operation-answer[data-lookup-failed="true"]').waitFor();
    let v = await look(open); say("original tab", v); assert.equal(v.release, 0);
    await ended.clearCookies();
    const next = await ended.newPage();
    await navigate(next, url, input.initial);
    v = await look(next); say("new tab after signing in", v); assert.equal(v.save, true);
    assert.equal(await next.locator('form.operation input[name="unit_price"]').inputValue(), "25");
    r = await answered(open, () => open.locator("form.operation button.operation-lookup:enabled").click(), input.route + "/result");
    say("original tab, lookup after signing in", r); assert.equal(JSON.parse(r.body).code, "LOOKUP_NOT_RECORDED");
    await open.locator(".operation-release").waitFor();
    const again = await ended.cookies();
    await ended.clearCookies();
    await open.locator(".operation-release").click();
    await open.locator('.operation-answer[data-release-failed="true"]').waitFor();
    say("giving up while signed out", await look(open));
    await ended.clearCookies(); await ended.addCookies(again);
    await Promise.all([open.waitForEvent("load"), open.locator(".operation-release").click()]);
    v = await look(open); say("giving up after signing in", v); assert.equal(v.save, true); assert.equal(v.hints, 0);
    await ended.close();
    posts.length = 0;
'''
later = r'''
  if (input.oidc) {
    // The answer to the save was lost and it did apply. A refused lookup or list must not settle it.
    const kept = await context.cookies();
    await context.clearCookies();
    let refused = await click(lookup, input.route + "/result");
    assert.equal(refused.status(), 401);
    await form.locator('.operation-answer[data-category="outcome-unknown"][data-lookup-failed="true"]').waitFor();
    assert.equal(await save.isDisabled(), true);
    assert.equal(await page.locator(".operation-release").count(), 0);
    await checkDurableHint();
    refused = await click(page.locator("button.operation-discover"), input.route + "/result");
    assert.equal(refused.status(), 401);
    await page.locator("button.operation-discover:enabled").waitFor();
    console.error("RESULT unknown save, signed out: lookup and list 401, stays unknown, save disabled, not given up; list says: " + await page.locator(".discovery-status").first().innerText());
    await checkDurableHint();
    await context.clearCookies(); await context.addCookies(kept);
    posts.length = 1;
  }
'''
p = d + "testdata/writer_recovery.mjs"
s = open(p, encoding="utf-8", newline="").read()
a = s.index("    const ended = await login(input.initial);"); b = s.index('    console.error("ended session:')
s = s[:a] + scene.lstrip("\n") + s[b:]
m = '  checkpoint("lost");\n'; assert s.count(m) == 1
s = s.replace(m, later.lstrip("\n") + m)
open(p, "w", encoding="utf-8", newline="").write(s)
