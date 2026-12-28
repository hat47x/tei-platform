package appgen

import (
	"os"
	"strings"
	"testing"
	"time"
)

// How much memory a version that never stops making rows takes before the limit.
func TestReviewRowsWithoutEnd(t *testing.T) {
	peak := func() string {
		b, err := os.ReadFile("/proc/self/status")
		if err != nil {
			t.Fatal(err)
		}
		_, after, _ := strings.Cut(string(b), "VmHWM:")
		line, _, _ := strings.Cut(after, "\n")
		return strings.TrimSpace(line)
	}
	for _, limit := range []time.Duration{time.Second, 5 * time.Second, 15 * time.Second} {
		started := time.Now()
		_, err := schemaAfter("sales_core", []MigrationView{{ID: "v1", SchemaSQL: "CREATE TABLE t (a, b)",
			DataSQL: "INSERT INTO t WITH RECURSIVE r(n) AS (SELECT 1 UNION ALL SELECT n + 1 FROM r) SELECT n, hex(zeroblob(200)) FROM r"}}, limit)
		t.Logf("says limit %s took %s peak %s: %v", limit, time.Since(started).Round(time.Millisecond), peak(), err)
	}
}
