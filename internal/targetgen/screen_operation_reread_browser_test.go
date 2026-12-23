package targetgen_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	webcomposition "tei/reference/web-composition/go-host"
)

// After a committed operation the generated screen reads its page again. These
// cases fix what it may take from that page: the same row's new state, also
// when the row has left the list, for every operation it offers. A page for
// another key, or no screen at all, must not replace what is displayed.
func TestTheGeneratedScreenFollowsTheRereadForEveryOperationInARealBrowser(t *testing.T) {
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; the reread was not observed in a browser")
	}
	browser := screenBrowserBinary(t)
	if browser == "" {
		t.Skip("no browser binary; the reread was not observed in a browser")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available; the reread was not observed in a browser")
	}
	screenURL := func(app, line string) string {
		token, err := json.Marshal(map[string]string{"sales.order_line.order_line_id": line})
		if err != nil {
			t.Fatal(err)
		}
		return "http://" + app + "/?order_id=1001&selected=" + url.QueryEscape(string(token))
	}
	observe := func(t *testing.T, host hostWorld, app string, input map[string]any) {
		t.Helper()
		issued, err := host.csrf.Issue(webcomposition.Principal{
			ProviderID: hostProvider, Issuer: hostIssuer, Subject: "editor", PrincipalID: "principal-editor",
		})
		if err != nil {
			t.Fatal(err)
		}
		input["browser"], input["playwrightRoot"] = browser, playwrightRoot
		input["url"] = screenURL(app, "3")
		input["headers"] = map[string]string{hostHeader: host.token(t, "editor", host.Key), "X-CSRF-Token": issued.Token}
		input["cookie"] = map[string]string{"name": issued.Cookie.Name, "value": issued.Cookie.Value}
		raw, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		command := exec.Command(node, filepath.Join("testdata", "screen_operation_reread_browser.mjs"))
		command.Env = append(os.Environ(), "TEI_SCREEN_OPERATION_BROWSER_INPUT="+string(raw))
		var stdout, stderr bytes.Buffer
		command.Stdout, command.Stderr = &stdout, &stderr
		if err := command.Run(); err != nil {
			t.Fatalf("the browser observation failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
		}
	}
	reset := func(t *testing.T, db *sql.DB) {
		t.Helper()
		if _, err := db.Exec(`update public.order_lines set
			unit_price = case order_line_id when 1 then 100 when 2 then 2 else 5 end,
			item_code = case order_line_id when 3 then 'C-300' else item_code end,
			row_version = 3 where order_line_id in (1, 2, 3)`); err != nil {
			t.Fatal(err)
		}
	}
	assertRow := func(t *testing.T, db *sql.DB, wantPrice, wantCode string, wantVersion int) {
		t.Helper()
		var price, code string
		var version int
		if err := db.QueryRow(`select unit_price::text, item_code, row_version from public.order_lines where order_line_id = 3`).
			Scan(&price, &code, &version); err != nil {
			t.Fatal(err)
		}
		if price != wantPrice || code != wantCode || version != wantVersion {
			t.Fatalf("line 3 is %s/%s/v%d, want %s/%s/v%d", price, code, version, wantPrice, wantCode, wantVersion)
		}
	}

	t.Run("one operation", func(t *testing.T) {
		db := realReaderDatabase(t)
		versionedLineTables(t, db)
		root := screenOperationMaterialWorkspace(t)
		host := startDeclaredHost(t, db, root)
		app := startScreenOperationMaterialApp(t, root, host.URL)
		for _, test := range []struct{ mode, value, otherLine string }{
			{"row-left-list", "0", ""},
			{"other-row", "25", "1"},
			{"other-missing-key", "25", "999"},
			{"not-the-screen", "25", ""},
		} {
			t.Run(test.mode, func(t *testing.T) {
				reset(t, db)
				observe(t, host, app, map[string]any{
					"mode": test.mode, "firstId": "order_entry.update.sales.order_line",
					"value": test.value, "otherUrl": screenURL(app, test.otherLine),
				})
				assertRow(t, db, test.value, "C-300", 4)
			})
		}
	})

	t.Run("two operations", func(t *testing.T) {
		db := realReaderDatabase(t)
		versionedLineTables(t, db)
		root := screenOperationMultiOperationWorkspace(t)
		// Here the second operation starts from the state the first one leaves.
		hold := filepath.Join(root, "applications", "order-entry", "patterns", "hold-item-code-reference.tei")
		raw, err := os.ReadFile(hold)
		if err != nil {
			t.Fatal(err)
		}
		const from = "from C-300 -> C-302"
		if strings.Count(string(raw), from) != 1 {
			t.Fatalf("the second operation does not hold %q once:\n%s", from, raw)
		}
		if err := os.WriteFile(hold, []byte(strings.Replace(string(raw), from, "from C-301 -> C-302", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		// The unit price update offers an input, so its form can hold a typed value.
		contract := filepath.Join(root, "databases", "sales-core", "contracts", "order-line.tei")
		raw, err = os.ReadFile(contract)
		if err != nil {
			t.Fatal(err)
		}
		const write = "    write sales.order_line.item_code\n"
		if strings.Count(string(raw), write) != 1 {
			t.Fatalf("the contract does not hold %q once:\n%s", write, raw)
		}
		if err := os.WriteFile(contract, []byte(strings.Replace(string(raw), write,
			write+"    write sales.order_line.unit_price\n", 1)), 0o644); err != nil {
			t.Fatal(err)
		}
		const unitPriceUpdate = "order_entry.update.sales.order_line"
		host := startDeclaredHostOperations(t, db, root, []declaredHostOperation{
			{OperationID: multiOperationItemCodeAdvance, ActionID: multiOperationItemCodeAdvance},
			{OperationID: multiOperationItemCodeHold, ActionID: multiOperationItemCodeHold},
			{OperationID: unitPriceUpdate, ActionID: hostAction},
		})
		app := startScreenOperationAppWithOperations(t, root, host.URL,
			[]string{multiOperationItemCodeAdvance, multiOperationItemCodeHold, unitPriceUpdate})
		for _, test := range []struct {
			mode, second, wantCode string
			wantVersion            int
		}{
			{"second-operation", multiOperationItemCodeHold, "C-302", 5},
			{"typed-input", unitPriceUpdate, "C-301", 4},
		} {
			t.Run(test.mode, func(t *testing.T) {
				reset(t, db)
				observe(t, host, app, map[string]any{
					"mode": test.mode, "firstId": multiOperationItemCodeAdvance, "secondId": test.second,
				})
				assertRow(t, db, "5", test.wantCode, test.wantVersion)
			})
		}
	})
}
