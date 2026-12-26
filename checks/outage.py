# Review only. Refuse a save before it reaches the Host: Keycloak does not answer, then no session.
# What does the generated screen make of it, and can the row be saved again?
d = "tools/reference-first-web-target/"
def edit(path, *pairs):
    s = open(d + path, encoding="utf-8", newline="").read()
    for old, new, n in pairs:
        assert s.count(old) == n, (path, old, s.count(old))
        s = s.replace(old, new)
    open(d + path, "w", encoding="utf-8", newline="").write(s)
edit("run-writer-pair.sh", ("for scenario in forward reverse legacy; do", "for scenario in forward; do", 2))
import os
go = "declared_writer_pair_test.go" if os.path.exists(d + "declared_writer_pair_test.go") else "declared_update_normal_start_test.go"
edit(go, ('[]string{"forward", "reverse", "legacy"}', '[]string{"forward"}', 1))
scene = r'''
  if (input.oidc) {
    const { execFileSync } = await import("node:child_process");
    const docker = (...a) => execFileSync("docker", a, { encoding: "utf8" }).trim();
    const idp = docker("ps", "-q", "--filter", "publish=" + new URL(input.oidc.issuer).port);
    assert.match(idp, /^[0-9a-f]+$/);
    const say = (step, v) => console.error("RESULT " + step + ": " + JSON.stringify(v));
    const look = async tab => {
      const a = tab.locator("form.operation .operation-answer");
      return { category: await a.count() ? await a.first().getAttribute("data-category") : null, text: await a.count() ? (await a.first().innerText()).replace(/\s+/g, " ").slice(0, 60) : "",
        lookup: await tab.locator("form.operation button.operation-lookup").count(), release: await tab.locator(".operation-release").count(),
        save: await tab.locator('form.operation button[type="submit"]').isEnabled(), price: await tab.locator('form.operation input[name="unit_price"]').inputValue(),
        hints: await tab.evaluate(() => Object.keys(localStorage).filter(k => k.startsWith("tei.resume.")).length) };
    };
    const answered = async (tab, action, path) => {
      const [r] = await Promise.all([tab.waitForResponse(x => x.url() === url.origin + path && x.request().method() === "POST"), action()]);
      return { http: r.status(), type: r.headers()["content-type"], body: (await r.text()).trim().slice(0, 120) };
    };
    for (const why of ["Keycloak does not answer", "no session"]) {
      const c = await login(input.initial);
      const open = await c.newPage();
      await navigate(open, url, input.initial);
      await open.locator('form.operation input[name="unit_price"]').fill("35");
      const kept = await c.cookies();
      if (why === "no session") await c.clearCookies(); else docker("pause", idp);
      try {
        say(why + " | save", await answered(open, () => open.locator('form.operation button[type="submit"]').click(), input.route));
        await open.locator("form.operation .operation-answer[data-category]").waitFor();
        say(why + " | original tab", await look(open));
      } finally { if (why !== "no session") docker("unpause", idp); }
      await c.clearCookies(); await c.addCookies(kept);
      const next = await c.newPage();
      await next.goto(url.href);
      say(why + " | after recovery, new tab", await look(next));
      await open.bringToFront();
      const button = open.locator("form.operation button.operation-lookup:enabled");
      if (await button.count()) {
        say(why + " | after recovery, original tab asks", await answered(open, () => button.first().click(), input.route + "/result"));
        await open.waitForTimeout(500);
        const v = await look(open); say(why + " | original tab after asking", v);
        if (v.release) { await Promise.all([open.waitForEvent("load"), open.locator(".operation-release").click()]); say(why + " | original tab, given up", await look(open)); }
      }
      await next.reload();
      say(why + " | at the end, new tab", await look(next));
      await c.close();
    }
    posts.length = 0;
  }
'''
edit("testdata/writer_recovery.mjs", ("  let context = await login(input.initial);\n", scene.lstrip("\n") + "  let context = await login(input.initial);\n", 1))
