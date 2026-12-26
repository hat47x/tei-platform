# Review only. One save arrives twice at the sign-in entrance: the first copy with
# the session, the second without it. Everything but the repetition is real.
import re
d = "tools/reference-first-web-target/"
def edit(path, *pairs):
    s = open(d + path, encoding="utf-8", newline="").read()
    for old, new, n in pairs:
        assert s.count(old) == n, (path, old, s.count(old))
        s = s.replace(old, new)
    open(d + path, "w", encoding="utf-8", newline="").write(s)
edit("run-writer-pair.sh", ("for scenario in forward reverse legacy; do", "for scenario in forward; do", 2),
     # Only the save of this scene, so one more row than none: 25 to 35 once.
     )
edit("declared_update_normal_start_test.go",
     ('[]string{"forward", "reverse", "legacy"}', '[]string{"forward"}', 1),
     ('\tcheckWriterRecovery(t, p)\n', '\tcheckWriterRecovery(t, p)\n\tif true {\n\t\treturn\n\t}\n', 1),
     ('\tread("lost")\n\tp.drop.Store(false)\n', '''\tif true {
		_ = input.Close()
		if err := cmd.Wait(); err != nil {
			t.Fatal(err)
		}
		for len(p.lookupResults) != 0 {
			t.Logf("RESULT Host, lookup or list: %s", <-p.lookupResults)
		}
		t.Logf("RESULT saves that reached the Host: %d", p.attempts.Load()-before)
		p.assertDB(2)
		return
	}
	read("lost")
	p.drop.Store(false)
''', 1))
p = d + "testdata/writer_recovery.mjs"
s = open(p, encoding="utf-8", newline="").read()
a = s.index("  if (input.oidc) {\n    // The session at the login entry ends"); b = s.index("} catch (error) {\n  // Playwright diagnostics")
scene = r'''
  const say = (step, v) => console.error("RESULT " + step + ": " + JSON.stringify(v));
  const look = async tab => {
    const a = tab.locator("form.operation .operation-answer");
    return { category: await a.getAttribute("data-category"), text: (await a.innerText()).replace(/\s+/g, " ").slice(0, 150), lookup: await tab.locator("form.operation button.operation-lookup").count(),
      release: await tab.locator(".operation-release").count(), save: await tab.locator('form.operation button[type="submit"]').isEnabled(), price: await tab.locator('form.operation input[name="unit_price"]').inputValue(),
      hints: await tab.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith("tei.resume.")).length) };
  };
  const post = async (tab, action, route) => {
    const [r] = await Promise.all([tab.waitForResponse(x => x.url() === url.origin + route && x.request().method() === "POST"), action()]);
    return { http: r.status(), body: await r.text(), attempt: r.request().headers()["x-tei-attempt"] };
  };
  const { request } = await import(pathToFileURL(entry).href);
  const context = await login(input.initial);
  const page = await context.newPage();
  await navigate(page, url, input.initial);
  await page.locator('form.operation input[name="unit_price"]').fill("35");
  const signedOut = await request.newContext();
  await page.route("**" + input.route, async route => {
    const first = await route.fetch();
    say("first copy, with the session", { http: first.status(), body: await first.text() });
    const h = route.request().headers(); delete h.cookie; h.origin = url.origin;
    const second = await signedOut.fetch(route.request().url(), { method: "POST", headers: h, data: route.request().postDataBuffer() });
    await route.fulfill({ response: second });
  });
  const saved = await post(page, () => page.locator('form.operation button[type="submit"]').click(), input.route);
  say("second copy, without it: what the screen gets", saved);
  assert.equal(saved.http, 401);
  await page.locator('.operation-answer[data-category="known-rejection"]').waitFor();
  await page.unroute("**" + input.route);
  say("original tab", await look(page));
  const other = await context.newPage();
  await other.goto(url.href);
  const fresh = await look(other); say("new tab", fresh);
  assert.equal(fresh.price, "35");
  const found = await post(other, () => other.locator("button.operation-discover").click(), input.route + "/result");
  say("new tab, search for own saves", found);
  assert.deepEqual(JSON.parse(found.body).attempts, [saved.attempt]);
  const looked = await post(page, () => page.locator("form.operation button.operation-lookup").click(), input.route + "/result");
  say("original tab, lookup", looked);
  assert.equal(JSON.parse(looked.body).code, "LOOKUP_CONFIRMED");
  await page.locator('.operation-answer[data-category="confirmed"][data-acknowledged="true"]').waitFor();
  const after = await post(other, () => other.locator("button.operation-discover:enabled").click(), input.route + "/result");
  say("search again after it", after);
  assert.deepEqual(JSON.parse(after.body).attempts, []);
  await signedOut.dispose();
  assert.deepEqual(errors, []);
'''
s = s[:a] + scene.lstrip("\n") + s[b:]
open(p, "w", encoding="utf-8", newline="").write(s)
# The author's history check expects two updates; the setup makes the first, this scene the second.
