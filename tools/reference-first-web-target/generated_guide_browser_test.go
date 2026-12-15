//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Run the published generation, digest check and server as one process group.
// Stop it before editing the same workspace again. Only the port changes.
func verifyGeneratedGuide(t *testing.T, attempt, root, dsn, browser, script, fixture, priceRule string) {
	t.Helper()
	const listen = "TEI_TARGET_ADDR=127.0.0.1:8080"
	if strings.Count(script, listen) != 1 {
		t.Fatal("expected one loopback listener in the generated guide")
	}
	address := freeLoopbackAddress(t)
	script = strings.Replace(script, listen, "TEI_TARGET_ADDR="+address, 1)
	web := exec.Command("setsid", "sh", "-eu", "-c", script)
	web.Dir = attempt
	web.Env = append(os.Environ(), "TEI_VIEW_PG_DSN="+dsn, "TEI_FIRST_WORKSPACE="+root, "TMPDIR="+t.TempDir())
	if err := web.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- web.Wait(); close(done) }()
	defer func() {
		group := "-" + strconv.Itoa(web.Process.Pid)
		_ = exec.Command("kill", "-TERM", "--", group).Run()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = exec.Command("kill", "-KILL", "--", group).Run()
			t.Error("generated guide did not stop after SIGTERM")
		}
	}()
	// A cold module cache can require a full build before /healthz opens.
	waitForGuideHTTP(t, address, done, &http.Client{Timeout: 2 * time.Second}, 2*time.Minute)
	const quantityRule = "sales.order_line.quantity_positive"
	// The generated page names each row by the business key the persistence
	// mapping declares, then by the display position. Order 1001's keys happen
	// to equal its positions; order 1002's keys are 4 and 5 at positions 1 and
	// 2, which is why both columns must be shown and checked.
	const keyHeader = "sales.order_line.order_line_id"
	headers := []string{keyHeader, "row number", "sales.order_line.quantity", "sales.order_line.unit_price", quantityRule, priceRule}
	// Each quantity/price pair is unique in seed.sql. Match both displayed
	// values before looking up the fixture key. A row number is never a key.
	type line struct{ id, quantity, price string }
	for _, order := range []struct {
		id    string
		lines []line
	}{
		{"1001", []line{{"1", "2", "100"}, {"2", "0", "250"}, {"3", "5", "0"}}},
		{"1002", []line{{"4", "3", "100"}, {"5", "12", "250"}}},
		{"1003", nil},
	} {
		want := expectedAnswersForOrder(t, fixture, order.id)
		page := readGeneratedGuideDOM(t, browser, "http://"+address+"/?order_id="+order.id)
		if len(want) != len(order.lines) || len(page.Rows) != len(order.lines) {
			t.Fatalf("%s order %s: unexpected fixture or screen row count", priceRule, order.id)
		}
		if len(order.lines) == 0 {
			if page.EmptyText != "No rows." || len(page.Headers) != 0 {
				t.Fatal("empty order did not render the empty state")
			}
		} else if !slices.Equal(page.Headers, headers) || page.EmptyText != "" {
			t.Fatalf("%s order %s: wrong generated headings or empty state", priceRule, order.id)
		}
		for i, l := range order.lines {
			row := page.Rows[i]
			answers := []string{want[l.id][quantityRule], want[l.id][priceRule]}
			// The fixture's first field is the line's own key. The page must
			// name that key and must keep the display position beside it.
			if row.Key != l.id || row.Position != strconv.Itoa(i+1) ||
				!slices.Equal(row.Values, []string{l.quantity, l.price}) ||
				slices.Contains(answers, "") || !slices.Equal(row.Answers, answers) {
				t.Fatalf("%s order %s position %d: the page's key=%q position=%q values=%v answers=%v differ from fixture line %s (quantity %s, price %s, answers %v)",
					priceRule, order.id, i+1, row.Key, row.Position, row.Values, row.Answers, l.id, l.quantity, l.price, answers)
			}
		}
		t.Logf("generated guide Chrome verified %s order %s (%d rows)", priceRule, order.id, len(page.Rows))
	}
}

type generatedGuideDOM struct {
	HTTPStatus          int
	Headers, PageErrors []string
	EmptyText           string
	Rows                []struct {
		Key             string
		Position        string
		Values, Answers []string
	}
}

func readGeneratedGuideDOM(t *testing.T, browser, url string) generatedGuideDOM {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	adapter := filepath.Join(repoRootForGuide(t), "tools", "reference-browse-read-dom", "browse_read_dom.mjs")
	cmd := exec.CommandContext(ctx, "node", adapter, browser, url, os.Getenv("TEI_GUIDE_PLAYWRIGHT_ROOT"), "1280", "800")
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + t.TempDir()}
	data, err := cmd.Output()
	if err != nil {
		t.Fatalf("generated guide Chrome adapter failed: %v (output withheld)", err)
	}
	var page generatedGuideDOM
	if json.Unmarshal(data, &page) != nil || page.HTTPStatus != http.StatusOK || len(page.PageErrors) > 0 {
		t.Fatal("generated guide did not render an error-free HTTP 200 page")
	}
	return page
}
