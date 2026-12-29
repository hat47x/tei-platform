package targetgen_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

func zzWorkspace(t *testing.T, toSuffix string) string {
	t.Helper()
	root := defaultFromSettingsWorkspace(t)
	db := filepath.Join(root, "databases", "sales-core")
	replaceOnce(t, filepath.Join(db, "contracts", "order.tei"), "input from type std.date",
		"input from type std.date\n        input to type std.date"+toSuffix)
	replaceOnce(t, filepath.Join(db, "query-realizations", "order-find-open.tei"), "input from -> from",
		"input from -> from\n    input to -> to")
	// :to is written first on purpose: the placeholder order differs from the
	// declaration order.
	replaceOnce(t, filepath.Join(db, "query-realizations", "order-find-open.sql"), "o.ordered_on >= :from",
		"o.ordered_on < :to AND o.ordered_on >= :from")
	return root
}

func TestZZProbeRangeSearch(t *testing.T) {
	const readerID = "sales_core/sales_core.order/find_open/sql/postgres"
	db := seedDefaultFromOrders(t)
	if _, err := db.Exec(`insert into public.orders
		(order_id, customer_id, ordered_at, status, total_amount, ordered_on, row_version) values
		('R-704', 14, '2031-03-16T00:00:00Z', 'open', 100.00, '2031-03-16', 1)`); err != nil {
		t.Fatal(err)
	}

	for _, suffix := range []string{" optional", " nullable"} {
		_, err := targetgen.Generate(targetgen.Options{Root: zzWorkspace(t, suffix), ReaderID: readerID})
		t.Logf("PROBE declare%q err=%v", suffix, err)
	}

	app, err := targetgen.Generate(targetgen.Options{Root: zzWorkspace(t, ""), ReaderID: readerID})
	if err != nil {
		t.Fatalf("generate the range reader: %v", err)
	}
	reader := generatedFile(t, app, "reader.go")
	for _, line := range strings.Split(reader, "\n") {
		if strings.Contains(line, "readerInputs = ") || strings.Contains(line, "$1") {
			t.Logf("PROBE reader %s", strings.TrimSpace(line))
		}
	}
	binary := defaultFromBinary(t, app)
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN="+dsn)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatal(err)
	}

	all := []string{"R-701", "R-702", "R-703", "R-704"}
	only := func(label, body string, want ...string) {
		t.Helper()
		for _, key := range all {
			expected := false
			for _, w := range want {
				expected = expected || w == key
			}
			if strings.Contains(body, key) != expected {
				t.Errorf("%s: %s present=%t want=%t\n%s", label, key, !expected, expected, body)
			}
		}
	}
	// Half-open [from, to), decided by hand.
	for _, c := range []struct {
		from, to string
		want     []string
	}{
		{"2031-03-14", "2031-03-15", []string{"R-702"}},
		{"2031-03-15", "2031-03-16", []string{"R-701"}},
		{"2031-03-14", "2031-03-17", []string{"R-701", "R-702", "R-704"}},
		{"2031-03-16", "2031-03-14", nil},
	} {
		label := "from=" + c.from + " to=" + c.to
		page, status := getScreen(t, "http://"+addr+"/?from="+c.from+"&to="+c.to)
		t.Logf("PROBE screen %s status=%d", label, status)
		only("screen "+label, page, c.want...)
		body, status := getScreen(t, "http://"+addr+"/read?to="+c.to+"&from="+c.from)
		t.Logf("PROBE /read %s status=%d body=%.400s", label, status, body)
		run := exec.Command(binary, "-read", "to="+c.to, "from="+c.from)
		run.Env = append(os.Environ(), "TEI_TARGET_PG_DSN="+dsn)
		out, err := run.CombinedOutput()
		t.Logf("PROBE -read %s err=%v out=%.400s", label, err, out)
	}
	for _, query := range []string{"/?from=2031-03-14", "/?from=2031-03-14&to=", "/read?from=2031-03-14&to=", "/read?from=2031-03-14"} {
		body, status := getScreen(t, "http://"+addr+query)
		t.Logf("PROBE omitted %s status=%d body=%.300s", query, status, body)
	}
}
