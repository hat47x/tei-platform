package appgen

import (
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

// What versions that make rows without end use, in memory and on disk.
func TestReviewWhereTheRowsGo(t *testing.T) {
	const endless = " WITH RECURSIVE r(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r) SELECT n, hex(zeroblob(2000)) AS b FROM r"
	free := func() int64 {
		var st syscall.Statfs_t
		if err := syscall.Statfs(os.TempDir(), &st); err != nil {
			t.Fatal(err)
		}
		return int64(st.Bavail) * st.Bsize >> 20
	}
	for _, tc := range []struct {
		name, sql string
		limit     time.Duration
	}{
		{"a table", "CREATE TABLE t (a, b); INSERT INTO t" + endless, 60 * time.Second},
		{"a temporary table", "CREATE TEMP TABLE t (a, b); INSERT INTO t" + endless, 10 * time.Second},
		{"a sort", "CREATE TABLE t AS SELECT * FROM (" + strings.TrimSpace(endless) + ") ORDER BY b, a DESC LIMIT 1 OFFSET 999999999999", 10 * time.Second},
		{"larger pages", "PRAGMA page_size = 65536; CREATE TABLE t (a, b); INSERT INTO t" + endless, 6 * time.Second},
	} {
		if err := os.WriteFile("/proc/self/clear_refs", []byte("5"), 0); err != nil {
			t.Log(err)
		}
		before, lowest, stop, done := free(), int64(1)<<60, make(chan bool), make(chan bool)
		go func() {
			for {
				lowest = min(lowest, free())
				select {
				case <-stop:
					close(done)
					return
				case <-time.After(50 * time.Millisecond):
				}
			}
		}()
		started := time.Now()
		_, err := schemaAfter("sales_core", []MigrationView{{ID: "v1", SchemaSQL: tc.sql}}, tc.limit)
		took := time.Since(started).Round(time.Millisecond)
		close(stop)
		<-done
		status, _ := os.ReadFile("/proc/self/status")
		_, peak, _ := strings.Cut(string(status), "VmHWM:")
		peak, _, _ = strings.Cut(peak, "\n")
		t.Logf("says %s: limit %s took %s, peak memory %s, disk used at most %d MB, left after %d MB: %v", tc.name, tc.limit, took, strings.TrimSpace(peak), before-lowest, before-free(), err)
	}
}
