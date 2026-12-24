//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Lines holding a day and a moment are guarded too (#9009). The application's
// session runs in another time zone than the Host's.
func TestTheDeclaredDetailGuardComparesDaysAndMoments(t *testing.T) {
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
		"databases/sales-core/query-realizations/order-line-find-by-order.sql": {"    shipped_on\n", ""},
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
		replacement := edit[0] + edit[1]
		if strings.HasSuffix(path, ".sql") {
			replacement = "    shipped_on,\n    received_at\n"
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), edit[0], replacement, 1)), 0o644); err != nil {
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

	for _, scene := range []struct {
		name, change string
		conflicts    bool
	}{
		{"day and moment unchanged", ``, false},
		{"same moment written in another zone", `update public.order_lines set received_at='2026-12-01 09:00:00.123456+09' where order_line_id=1`, false},
		{"day changed", `update public.order_lines set shipped_on='2026-12-02' where order_line_id=1`, true},
		{"moment changed by one microsecond", `update public.order_lines set received_at='2026-12-01 00:00:00.123457+00' where order_line_id=1`, true},
		{"moment cleared", `update public.order_lines set received_at=null where order_line_id=1`, true},
	} {
		t.Run(scene.name, func(t *testing.T) {
			detailGuardReset(t, db)
			detailGuardExec(t, db, `update public.order_lines set shipped_on='2026-12-01', received_at='2026-12-01 00:00:00.123456+00' where order_line_id=1`)
			body := chain.guardedBody(t)
			if scene.change != "" {
				detailGuardExec(t, db, scene.change)
			}
			before := guardRows(t, independent)
			code, answer := chain.submit(t, chain.appURL, body)
			if scene.conflicts {
				detailGuardConflicted(t, code, answer)
				detailGuardUnchanged(t, independent, before)
				return
			}
			detailGuardApplied(t, independent, before, code, answer)
		})
	}
}
