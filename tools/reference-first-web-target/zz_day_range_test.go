package main

import (
	"bytes"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
)

func TestZZDayRange(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	detailGuardExec(t, db, `alter table public.order_lines add column received_at timestamptz`)
	independent := guardIndependentDB(t)
	build := buildDetailGuardBinaries(t)
	root := detailGuardWorkspace(t, true, false)
	for path, edit := range map[string][2]string{
		"semantic/sales/order.tei": {"    attribute shippedOn type std.date\n", "    attribute receivedAt type std.datetime\n"},
		"databases/sales-core/persistence/order-line.tei": {"    column sales.order_line.shipped_on -> shipped_on storage date optional\n",
			"    column sales.order_line.received_at -> received_at storage datetime-tz optional\n"},
		"databases/sales-core/query-realizations/order-line-find-by-order.sql": {"    shipped_on,\n", "    received_at,\n"},
		"databases/sales-core/query-realizations/order-line-find-by-order.tei": {"        column shipped_on -> sales.order_line.shipped_on\n",
			"        column received_at -> sales.order_line.received_at\n"},
	} {
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), edit[0]) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, edit[0])
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), edit[0], edit[0]+edit[1], 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	host := build.hostCommand(t, root, os.Getenv("TEI_TEST_POSTGRES_DSN"))
	startDetailGuardProcess(t, host.cmd, host.address, host.stderr)
	parsed, err := url.Parse(os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal("TEI_TEST_POSTGRES_DSN is not a URL")
	}
	query := parsed.Query()
	query.Set("timezone", "Asia/Tokyo")
	parsed.RawQuery = query.Encode()
	address := freeLoopbackAddress(t)
	cmd := exec.Command(build.generate(t, root), "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+address, "TEI_TARGET_PG_DSN="+parsed.String(), "TEI_TARGET_HOST_URL=http://"+host.address)
	stderr := &bytes.Buffer{}
	cmd.Stderr = stderr
	startDetailGuardProcess(t, cmd, address, stderr)
	chain := detailGuardChain{appURL: "http://" + address, hostURL: "http://" + host.address, host: host}

	why := regexp.MustCompile(`the (?:detail|header) rows? could not be [^<]{0,260}`)
	for _, scene := range []struct{ name, set, later string }{
		{"line date 2026", `update public.order_lines set shipped_on='2026-12-01' where order_line_id=1`, ""},
		{"line date 0001-01-01", `update public.order_lines set shipped_on='0001-01-01' where order_line_id=1`, ""},
		{"line date 9999-12-31", `update public.order_lines set shipped_on='9999-12-31' where order_line_id=1`, ""},
		{"line date 10000-01-02", `update public.order_lines set shipped_on='10000-01-02' where order_line_id=1`, ""},
		{"line date BC", `update public.order_lines set shipped_on='0001-12-31 BC' where order_line_id=1`, ""},
		{"line date infinity", `update public.order_lines set shipped_on='infinity' where order_line_id=1`, ""},
		{"line moment 10000", `update public.order_lines set received_at='10000-01-02 00:00:00+00' where order_line_id=1`, ""},
		{"line moment infinity", `update public.order_lines set received_at='infinity' where order_line_id=1`, ""},
		{"header date 10000-01-02", `update public.orders set ordered_on='10000-01-02' where order_id=1001`, ""},
		{"header date infinity", `update public.orders set ordered_on='infinity' where order_id=1001`, ""},
		{"changed 10000 to 10001 after shown", `update public.order_lines set shipped_on='10000-01-02' where order_line_id=1`, `update public.order_lines set shipped_on='10001-01-02' where order_line_id=1`},
		{"changed 2026 to 10000 after shown", `update public.order_lines set shipped_on='2026-12-01' where order_line_id=1`, `update public.order_lines set shipped_on='10000-01-02' where order_line_id=1`},
	} {
		t.Run(scene.name, func(t *testing.T) {
			detailGuardReset(t, db)
			detailGuardExec(t, db, scene.set)
			page := chain.detailPage(t)
			tag := detailGuardFormTag.FindString(page)
			if !strings.Contains(tag, "data-detail-guard") {
				t.Logf("ZZ %s | page shown, no save form | %s", scene.name, why.FindString(page))
				return
			}
			body := chain.guardedBody(t)
			if scene.later != "" {
				detailGuardExec(t, db, scene.later)
			}
			before := guardRows(t, independent)
			code, answer := chain.submit(t, chain.appURL, body)
			t.Logf("ZZ %s | save %d %s %s | rows changed %v", scene.name, code, answer.Status, answer.Code, !reflect.DeepEqual(before, guardRows(t, independent)))
		})
	}
}
