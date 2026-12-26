//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

// The generated page shows a stored day as its first instant in UTC
// (`formatCell` of the pgx time.Time). A caller can still change that day:
// the expected value is compared as stored, while the written value stays the
// strict YYYY-MM-DD date the form accepts. This is the #9425 date regression
// that unit tests alone did not catch (C01 8085252717).
func theNormalGeneratedPageCanChangeADate(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	root := normalStartWorkspace(t)
	for path, swaps := range map[string][]string{
		"semantic/sales/line-actions.tei":                        {"input unit_price std.money", "input shipped_on std.date"},
		"applications/order-entry/patterns/line-update.tei":      {"unit_price", "shipped_on"},
		"applications/order-entry/patterns/line-update-http.tei": {"input unit_price sales.order_line.unit_price", "input shipped_on sales.order_line.shipped_on"},
		"databases/sales-core/contracts/order-line.tei":          {"write sales.order_line.unit_price", "write sales.order_line.shipped_on"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(raw), swaps[0]) {
			t.Fatalf("%s lacks %q", path, swaps[0])
		}
		if err := os.WriteFile(full, []byte(strings.ReplaceAll(string(raw), swaps[0], swaps[1])), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	hostURL, update, sessionKey, csrfIssuer := normalStartHostAndServer(t, db, root)

	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	cli := filepath.Join(t.TempDir(), "tei")
	if runtime.GOOS == "windows" {
		cli += ".exe"
	}
	build := exec.Command("go", "build", "-o", cli, "./cmd/tei")
	build.Dir = repo
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the normal CLI: %v\n%s", err, out)
	}
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", root, "-out", dest, "-module", "example.com/normal-start-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-operation", normalStartOperationID, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal CLI target -operation: %v\n%s", err, out)
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath == "" {
		t.Fatalf("normal CLI target did not answer an OK envelope: %v\n%s", err, out)
	}
	binary := filepath.Join(dest, envelope.Result.BinaryPath)
	if _, err := os.Stat(binary); err != nil {
		t.Fatalf("the normal CLI binary %s is not present: %v", binary, err)
	}
	contents, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(appBinary, contents, 0o700); err != nil {
		t.Fatal(err)
	}

	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL="+hostURL,
	)
	var stderr bytes.Buffer
	app.Stderr = &stderr
	if err := app.Start(); err != nil {
		t.Fatalf("start the CLI-generated binary: %v", err)
	}
	t.Cleanup(func() {
		_ = app.Process.Kill()
		_, _ = app.Process.Wait()
	})
	normalStartWaitHTTP(t, "http://"+appAddress+"/healthz", 20*time.Second)

	formTag := regexp.MustCompile(`<form class="operation"[^>]*data-operation-id="` + regexp.QuoteMeta(normalStartOperationID) + `"[^>]*>`)
	formBody := regexp.MustCompile(`data-body="([^"]*)"`)
	for _, scene := range []struct {
		name, stored, entered, wantStatus, wantRow string
	}{
		{"a date can be changed", "2026-11-05", "2026-11-06", "200", "2026-11-06 v2"},
		{"a date outside the writable years can be corrected", "10000-01-02", "2026-11-06", "200", "2026-11-06 v2"},
		{"infinity can be corrected", "infinity", "2026-11-06", "200", "2026-11-06 v2"},
		{"a date typed ambiguously is refused", "2026-11-05", "05/11/2026", "400", "2026-11-05 v1"},
		{"a change after the page was shown conflicts", "2026-11-05", "changed after shown", "409", "2026-11-07 v1"},
		{"the page's own shown date is not a writable spelling", "2026-11-05", "as shown", "400", "2026-11-05 v1"},
	} {
		t.Run(scene.name, func(t *testing.T) {
			if _, err := db.Exec(`update public.order_lines set shipped_on = $1::text::date, row_version = 1 where order_line_id = 3`, scene.stored); err != nil {
				t.Fatal(err)
			}
			target := "http://" + appAddress + "/?" + url.Values{"order_id": {"1001"}, "selected": {`{"sales.order_line.order_line_id":"3"}`}}.Encode()
			response, err := http.Get(target)
			if err != nil {
				t.Fatal(err)
			}
			page, _ := io.ReadAll(response.Body)
			response.Body.Close()
			tag := formTag.FindString(string(page))
			found := formBody.FindStringSubmatch(tag)
			if found == nil {
				t.Fatalf("the generated page did not offer the date update form (GET %d)\n%s", response.StatusCode, page)
			}
			var body map[string]any
			if err := json.Unmarshal([]byte(html.UnescapeString(found[1])), &body); err != nil {
				t.Fatal(err)
			}
			switch scene.entered {
			case "as shown":
			case "changed after shown":
				body["shipped_on"] = "2026-11-06"
				if _, err := db.Exec(`update public.order_lines set shipped_on = '2026-11-07' where order_line_id = 3`); err != nil {
					t.Fatal(err)
				}
			default:
				body["shipped_on"] = scene.entered
			}
			raw, _ := json.Marshal(body)
			request, _ := http.NewRequest(http.MethodPost, "http://"+appAddress+update.Route, bytes.NewReader(raw))
			request.Header.Set("Content-Type", "application/json")
			request.Header.Set(normalStartHostHeader, normalStartToken(t, sessionKey, "editor"))
			issued, err := csrfIssuer.Issue(webcomposition.Principal{ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer, Subject: "editor", PrincipalID: "principal-editor"})
			if err != nil {
				t.Fatal(err)
			}
			request.AddCookie(issued.Cookie)
			request.Header.Set("X-CSRF-Token", issued.Token)
			answered, err := http.DefaultClient.Do(request)
			if err != nil {
				t.Fatal(err)
			}
			answer, _ := io.ReadAll(answered.Body)
			answered.Body.Close()
			var after string
			if err := db.QueryRow(`select shipped_on::text || ' v' || row_version from public.order_lines where order_line_id = 3`).Scan(&after); err != nil {
				t.Fatal(err)
			}
			if fmt.Sprint(answered.StatusCode) != scene.wantStatus || after != scene.wantRow {
				t.Fatalf("POST %s: status=%d want=%s, row=%q want=%q, body=%s", scene.entered, answered.StatusCode, scene.wantStatus, after, scene.wantRow, answer)
			}
			t.Logf("stored=%s entered=%s: %d, row %s, answer=%s", scene.stored, scene.entered, answered.StatusCode, after, answer)
		})
	}
}
