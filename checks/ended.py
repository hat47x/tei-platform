# Review only. A save commits, then its author cannot be checked any more:
#   outage  : the same save arrives again while Keycloak does not answer
#   disable : the answer is lost and the account is disabled, then enabled again
# Does the screen ever read the later refusal as "the save did not happen"?
import sys
mode = sys.argv[1]
d = "tools/reference-first-web-target/"
def edit(path, *pairs):
    s = open(d + path, encoding="utf-8", newline="").read()
    for old, new, n in pairs:
        assert s.count(old) == n, (path, old, s.count(old))
        s = s.replace(old, new)
    open(d + path, "w", encoding="utf-8", newline="").write(s)
edit("run-writer-pair.sh", ("for scenario in forward reverse legacy; do", "for scenario in forward; do", 2))
steps = '''
		for _, action := range []string{"disable", "enable"} {
			var event struct{ Phase string }
			if err := events.Decode(&event); err != nil || event.Phase != action {
				t.Fatalf("browser at %q, want %q: %v", event.Phase, action, err)
			}
			p.changeAccount(t, action)
			send(action)
		}''' if mode == "disable" else ""
edit("declared_update_normal_start_test.go",
     ('[]string{"forward", "reverse", "legacy"}', '[]string{"forward"}', 1),
     ('\tcheckWriterRecovery(t, p)\n', '\tcheckWriterRecovery(t, p)\n\tif true {\n\t\treturn\n\t}\n', 1),
     ('if action == "disable" && count < 6 {', 'if action == "disable" && count < 2 {', 1),
     ('\tread("lost")\n\tp.drop.Store(false)\n', '\tif true {' + steps + '''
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
common = r'''
  const say = (step, v) => console.error("RESULT " + step + ": " + JSON.stringify(v));
  const look = async tab => {
    const a = tab.locator("form.operation .operation-answer");
    return { category: await a.getAttribute("data-category"), text: (await a.innerText()).replace(/\s+/g, " ").slice(0, 130), lookup: await tab.locator("form.operation button.operation-lookup").count(),
      release: await tab.locator(".operation-release").count(), save: await tab.locator('form.operation button[type="submit"]').isEnabled(), price: await tab.locator('form.operation input[name="unit_price"]').inputValue(),
      hints: await tab.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith("tei.resume.")).length) };
  };
  const post = async (tab, action, route) => {
    const [r] = await Promise.all([tab.waitForResponse(x => x.url() === url.origin + route && x.request().method() === "POST"), action()]);
    return { http: r.status(), body: (await r.text()).trim(), attempt: r.request().headers()["x-tei-attempt"] };
  };
  const result = input.route + "/result";
  const lookupOn = tab => post(tab, () => tab.locator("form.operation button.operation-lookup:enabled").click(), result);
  const searchOn = tab => post(tab, () => tab.locator("button.operation-discover:enabled").click(), result);
  const settled = tab => tab.waitForTimeout(500);
  const context = await login(input.initial);
  const page = await context.newPage();
  await navigate(page, url, input.initial);
'''
outage = r'''
  const { execFileSync } = await import("node:child_process");
  const docker = (...a) => execFileSync("docker", a, { encoding: "utf8" }).trim();
  const idp = docker("ps", "-q", "--filter", "publish=" + new URL(input.oidc.issuer).port);
  assert.match(idp, /^[0-9a-f]+$/);
  const other = await context.newPage();
  await other.goto(url.href);
  await page.locator('form.operation input[name="unit_price"]').fill("35");
  await page.route("**" + input.route, async route => {
    const first = await route.fetch();
    say("first copy", { http: first.status(), body: await first.text() });
    docker("pause", idp);
    await route.fulfill({ response: await route.fetch() });
  });
  try {
    const saved = await post(page, () => page.locator('form.operation button[type="submit"]').click(), input.route);
    say("second copy, Keycloak silent: what the screen gets", saved);
    assert.equal(saved.http, 503);
    await page.locator('.operation-answer[data-category="known-rejection"]').waitFor();
    await page.unroute("**" + input.route);
    say("original tab", await look(page));
    say("lookup during the outage", await lookupOn(page)); await settled(page);
    const during = await look(page); say("original tab after it", during);
    assert.equal(during.release, 0); assert.equal(during.save, false);
    say("other tab, search during the outage", await searchOn(other)); await settled(other);
    say("other tab after it", { ...await look(other), page: (await other.locator("body").innerText()).replace(/\s+/g, " ").match(/[^。]*(未確認|一覧)[^。]*。?/g)?.slice(0, 3) });
  } finally { docker("unpause", idp); }
  const looked = await lookupOn(page); say("lookup after recovery, same session", looked);
  assert.equal(JSON.parse(looked.body).code, "LOOKUP_CONFIRMED");
  await page.locator('.operation-answer[data-category="confirmed"]').waitFor();
  say("original tab at the end", await look(page));
'''
disable = r'''
  const admin = async action => { console.log(JSON.stringify({ phase: action })); assert.equal(await receive(), action); };
  const idle = await login(input.initial);
  const dormant = await idle.newPage();
  await navigate(dormant, url, input.initial);
  await dormant.locator('form.operation input[name="unit_price"]').fill("36");
  let requests = 0; idle.on("request", () => { requests++; });
  await page.locator('form.operation input[name="unit_price"]').fill("35");
  const saved = await post(page, () => page.locator('form.operation button[type="submit"]').click(), input.route);
  say("save, answer lost", saved);
  await page.locator('.operation-answer[data-category="outcome-unknown"]').waitFor();
  await admin("disable");
  say("disabled | lookup", await lookupOn(page)); await settled(page);
  const during = await look(page); say("disabled | original tab", during);
  assert.equal(during.save, false); assert.equal(during.release, 0);
  await admin("enable");
  assert.equal(requests, 0);
  say("enabled | save from the browser that was silent", await post(dormant, () => dormant.locator('form.operation button[type="submit"]').click(), input.route)); await settled(dormant);
  say("enabled | silent browser", await look(dormant));
  say("enabled | lookup with the old session", await lookupOn(page)); await settled(page);
  say("enabled | original tab", await look(page));
  await context.clearCookies();
  const again = await context.newPage();
  await navigate(again, url, input.initial);
  const looked = await lookupOn(page); say("signed in again | original tab, lookup", looked);
  assert.equal(JSON.parse(looked.body).code, "LOOKUP_CONFIRMED");
  await page.locator('.operation-answer[data-category="confirmed"]').waitFor();
  say("signed in again | original tab", await look(page));
  await idle.clearCookies();
  const back = await idle.newPage();
  await navigate(back, url, input.initial);
  say("signed in again | silent browser, new tab", await look(back));
  say("signed in again | silent browser, its refused save", await lookupOn(dormant)); await settled(dormant);
  say("signed in again | silent browser, original tab", await look(dormant));
'''
s = s[:a] + common.lstrip("\n") + (outage if mode == "outage" else disable) + "  assert.deepEqual(errors, []);\n" + s[b:]
open(p, "w", encoding="utf-8", newline="").write(s)
