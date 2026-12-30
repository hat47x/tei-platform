package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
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
	for _, code := range []string{"40001", "23514", "P0001"} {
		t.Run(code, func(t *testing.T) {
			detailGuardExec(t, db, `drop trigger if exists m9512 on public.orders`)
			detailGuardReset(t, db)
			detailGuardExec(t, db,
				`create or replace function m9512() returns trigger language plpgsql as $f$ begin raise exception 'synthetic' using errcode = '`+code+`'; end $f$`,
				`create constraint trigger m9512 after update on public.orders deferrable initially deferred for each row execute function m9512()`)
			t.Cleanup(func() { _, _ = db.Exec(`drop trigger if exists m9512 on public.orders`) })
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
			t.Logf("MEASURE %s: %s", code, out)
			if err != nil {
				t.Fatal(err)
			}
			detailGuardUnchanged(t, independent, before)
		})
	}
}
