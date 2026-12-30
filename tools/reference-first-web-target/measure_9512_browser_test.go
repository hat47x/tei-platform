package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

// Measurement for #9512: what a real browser shows on the generated page when
// the database refuses the COMMIT with a code.
func TestMeasure9512TypedCommitRefusalInBrowser(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	chain := buildDetailGuardBinaries(t).start(t, detailGuardWorkspace(t, true, false))
	// A real unique constraint: every update of an order claims the value
	// another row already holds, checked at COMMIT or at the UPDATE itself.
	for _, c := range []struct{ name, timing string }{
		{"deferred-at-commit", "deferrable initially deferred"},
		{"immediate", "not deferrable"},
	} {
		t.Run(c.name, func(t *testing.T) {
			drop := []string{
				`drop trigger if exists m9512 on public.orders`,
				`alter table public.orders drop column if exists m9512`,
			}
			detailGuardExec(t, db, drop...)
			detailGuardReset(t, db)
			detailGuardExec(t, db,
				`alter table public.orders add column m9512 bigint`,
				`insert into public.orders (order_id, customer_id, ordered_at, status, total_amount, m9512) values (999999, 1, now(), 'open', 0, 1)`,
				`alter table public.orders add constraint m9512_unique unique (m9512) `+c.timing,
				`create or replace function m9512() returns trigger language plpgsql as $f$ begin new.m9512 := 1; return new; end $f$`,
				`create trigger m9512 before update on public.orders for each row execute function m9512()`)
			t.Cleanup(func() { detailGuardExec(t, db, drop...) })
			before := guardRows(t, independent)
			issued, err := chain.host.wiring.csrfIssuer.Issue(webcomposition.Principal{
				ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
				Subject: "editor", PrincipalID: "principal-editor",
			})
			if err != nil {
				t.Fatal(err)
			}
			input, err := json.Marshal(map[string]any{
				"url":    chain.appURL + "/detail?order_id=1001",
				"route":  detailGuardRoute,
				"headers": map[string]string{normalStartHostHeader: normalStartToken(t, chain.host.wiring.sessionKey, "editor"), "X-CSRF-Token": issued.Token},
				"cookies": map[string]string{issued.Cookie.Name: (&http.Cookie{Value: issued.Cookie.Value}).Value},
			})
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
			defer cancel()
			cmd := exec.CommandContext(ctx, "node", filepath.Join("testdata", "m9512.mjs"), string(input))
			cmd.Stderr = os.Stderr
			out, err := cmd.Output()
			t.Logf("MEASURE %s: %s", c.name, out)
			if strings.Contains(string(out), "m9512") {
				t.Errorf("the answer or the page names the constraint: %s", out)
			}
			if err != nil {
				t.Fatal(err)
			}
			detailGuardUnchanged(t, independent, before)
		})
	}
}
