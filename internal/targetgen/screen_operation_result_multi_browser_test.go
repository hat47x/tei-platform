package targetgen_test

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	webcomposition "tei/reference/web-composition/go-host"
)

const (
	multiOperationItemCodeAdvance = "order_entry.advance_item_code_reference"
	multiOperationItemCodeHold    = "order_entry.hold_item_code_reference"
)

// Two named update operations share the selected order_line key and row
// version, but have their own capabilities, command actions and routes. The
// row starts with item_code C-300; one action advances it and the other holds
// it, so both can be offered by one generated screen before either changes the
// row.
func screenOperationMultiOperationWorkspace(t *testing.T) string {
	t.Helper()
	root := screenOperationMaterialWorkspace(t)
	contractPath := "databases/sales-core/contracts/order-line.tei"
	contract, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(contractPath)))
	if err != nil {
		t.Fatal(err)
	}
	const originalWrite = "    write sales.order_line.unit_price\n"
	if count := strings.Count(string(contract), originalWrite); count != 1 {
		t.Fatalf("order-line contract does not hold %q once: count=%d", originalWrite, count)
	}
	if err := os.WriteFile(filepath.Join(root, filepath.FromSlash(contractPath)),
		[]byte(strings.Replace(string(contract), originalWrite, "    write sales.order_line.item_code\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root, "semantic/sales/item-code-actions.tei", `namespace sales

capability item_code_advance_reference {
    input order_line_id sales.order_line_id
    input item_code std.code
    outcome advanced sales.order_line
    effect update sales.order_line
}

capability item_code_hold_reference {
    input order_line_id sales.order_line_id
    input item_code std.code
    outcome held sales.order_line
    effect update sales.order_line
}
`)
	writeTestFile(t, root, "applications/order-entry/patterns/advance-item-code-reference.tei", `pattern order_entry.advance_item_code_reference command {
    capability sales.item_code_advance_reference
    transition sales.order_line.item_code from C-300 -> C-301
    interaction {
        command sales.item_code_advance_reference {
            input order_line_id sales.order_line.order_line_id
            input item_code sales.order_line.item_code
            bind http-api {
                route "/order-lines/item-code-advance"
                method post
                body json
            }
        }
    }
}
`)
	writeTestFile(t, root, "applications/order-entry/patterns/advance-item-code-record.tei", `pattern order_entry.advance_item_code_record record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        item sales.order_line.item_code
        command sales.item_code_advance_reference {
            input order_line_id sales.order_line.order_line_id
            input item_code sales.order_line.item_code
        }
    }
}
`)
	writeTestFile(t, root, "applications/order-entry/patterns/hold-item-code-record.tei", `pattern order_entry.hold_item_code_record record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        item sales.order_line.item_code
        command sales.item_code_hold_reference {
            input order_line_id sales.order_line.order_line_id
            input item_code sales.order_line.item_code
        }
    }
}
`)
	writeTestFile(t, root, "applications/order-entry/patterns/hold-item-code-reference.tei", `pattern order_entry.hold_item_code_reference command {
    capability sales.item_code_hold_reference
    transition sales.order_line.item_code from C-300 -> C-302
    interaction {
        command sales.item_code_hold_reference {
            input order_line_id sales.order_line.order_line_id
            input item_code sales.order_line.item_code
            bind http-api {
                route "/order-lines/item-code-hold"
                method post
                body json
            }
        }
    }
}
`)
	writeTestFile(t, root, "applications/order-entry/realizations/advance-item-code-reference.tei", "realize sales.item_code_advance_reference with custom go\n")
	writeTestFile(t, root, "applications/order-entry/realizations/hold-item-code-reference.tei", "realize sales.item_code_hold_reference with custom go\n")
	return root
}

// The generated screen offers two distinct declared operations on one selected
// row. Start order belongs to the forms; arrival order belongs to the browser
// and its transport. A late older POST and its later GET must not replace the
// newer result or its display, and a newer result arriving after an older
// success must still be the current completion for that complete key.
func TestTheGeneratedMultiOperationScreenKeepsSameKeyArrivalOrderInARealBrowser(t *testing.T) {
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; multi-operation ordering was not observed in a browser")
	}
	browser := screenBrowserBinary(t)
	if browser == "" {
		t.Skip("no browser binary; multi-operation ordering not observed in a browser")
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available; multi-operation ordering not observed in a browser")
	}

	for _, mode := range []string{"newer-first", "older-first", "reread-failed"} {
		t.Run(mode, func(t *testing.T) {
			db := realReaderDatabase(t)
			versionedLineTables(t, db)
			if _, err := db.Exec(`update public.order_lines set unit_price = 5, item_code = 'C-300', row_version = 3 where order_line_id = 3`); err != nil {
				t.Fatal(err)
			}
			root := screenOperationMultiOperationWorkspace(t)
			host := startDeclaredHostOperations(t, db, root, []declaredHostOperation{
				{OperationID: multiOperationItemCodeAdvance, ActionID: multiOperationItemCodeAdvance},
				{OperationID: multiOperationItemCodeHold, ActionID: multiOperationItemCodeHold},
			})
			app := startScreenOperationAppWithOperations(t, root, host.URL,
				[]string{multiOperationItemCodeAdvance, multiOperationItemCodeHold})
			selected, err := json.Marshal(map[string]string{"sales.order_line.order_line_id": "3"})
			if err != nil {
				t.Fatal(err)
			}
			principal := webcomposition.Principal{
				ProviderID: hostProvider, Issuer: hostIssuer, Subject: "editor", PrincipalID: "principal-editor",
			}
			issued, err := host.csrf.Issue(principal)
			if err != nil {
				t.Fatal(err)
			}
			input := map[string]any{
				"base": "http://" + app, "browser": browser, "playwrightRoot": playwrightRoot,
				"url": "http://" + app + "/?order_id=1001&selected=" + url.QueryEscape(string(selected)),
				"headers": map[string]string{
					hostHeader: host.token(t, "editor", host.Key), "X-CSRF-Token": issued.Token,
				},
				"cookie":  map[string]string{"name": issued.Cookie.Name, "value": issued.Cookie.Value},
				"olderId": multiOperationItemCodeAdvance, "newerId": multiOperationItemCodeHold, "mode": mode,
			}
			raw, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			command := exec.Command(node, filepath.Join("testdata", "screen_operation_multi_browser.mjs"))
			command.Env = append(os.Environ(), "TEI_SCREEN_OPERATION_BROWSER_INPUT="+string(raw))
			var stdout, stderr bytes.Buffer
			command.Stdout = &stdout
			command.Stderr = &stderr
			if err := command.Run(); err != nil {
				t.Fatalf("real-browser multi-operation observation failed: %v\nstdout:\n%s\nstderr:\n%s",
					err, stdout.String(), stderr.String())
			}
			var report struct {
				Checks []struct {
					Name string
					OK   bool
				}
				PageErrors []string
				Failure    string
			}
			if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
				t.Fatalf("browser adapter returned invalid JSON: %v\n%s", err, stdout.String())
			}
			if report.Failure != "" || len(report.PageErrors) != 0 {
				t.Fatalf("browser observation failed: %s %v", report.Failure, report.PageErrors)
			}
			if len(report.Checks) == 0 {
				t.Fatal("browser adapter reported no checks")
			}
			for _, check := range report.Checks {
				if !check.OK {
					t.Fatalf("browser check failed: %s", check.Name)
				}
			}
			if got := host.Reached.Load(); got != 2 {
				t.Fatalf("Host reached the operation boundary %d times, want two POSTs for the two forms", got)
			}
			var itemCode, unitPrice string
			var version int
			if err := db.QueryRow(`select item_code, unit_price::text, row_version from public.order_lines where order_line_id = 3`).
				Scan(&itemCode, &unitPrice, &version); err != nil {
				t.Fatal(err)
			}
			if itemCode != "C-301" || unitPrice != "5" || version != 4 {
				t.Fatalf("the committed row is item_code=%q unit_price=%q version=%d, want C-301 / 5 / 4 once", itemCode, unitPrice, version)
			}
		})
	}
}
