//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// The browser stops between lookups. Change only the relay or the test data
// across a reload and then a new tab on a different order with no form.
func checkWriterRecovery(t *testing.T, p *writerProbe) {
	t.Helper()
	before := p.attempts.Load()
	p.drop.Store(true)
	headers := map[string]string{}
	for name := range p.headers {
		if !strings.EqualFold(name, "Cookie") {
			headers[name] = p.headers.Get(name)
		}
	}
	cookies := map[string]string{}
	for _, c := range (&http.Request{Header: p.headers}).Cookies() {
		cookies[c.Name] = c.Value
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, "node", filepath.Join("testdata", "writer_recovery.mjs"))
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = input.Close()
		if cmd.ProcessState == nil {
			_ = cmd.Wait()
		}
	}()
	send := func(value any) {
		t.Helper()
		if err := json.NewEncoder(input).Encode(value); err != nil {
			t.Fatal(err)
		}
	}
	send(map[string]any{"url": p.appURL, "route": p.route, "headers": headers, "cookies": cookies, "rebound": p.reboundHost != ""})
	events := json.NewDecoder(output)
	var attempt string
	read := func(phase string) {
		t.Helper()
		var event struct{ Phase, Attempt string }
		if err := events.Decode(&event); err != nil || event.Phase != phase {
			t.Fatalf("browser at %q, want %q: %v", event.Phase, phase, err)
		}
		if attempt == "" {
			attempt = event.Attempt
		}
		if event.Attempt != attempt || !regexp.MustCompile("^[0-9a-f]{32}$").MatchString(attempt) {
			t.Fatal("browser did not preserve its save attempt")
		}
		if p.attempts.Load() != before+1 || p.dropped.Load() != 1 {
			t.Fatal("missing save, retry, or response not dropped")
		}
		p.assertDB(2)
	}
	read("lost")
	p.drop.Store(false)
	t.Log("browser: one POST, applied reply dropped, HTTP 502 HOST_OUTCOME_UNKNOWN; reload shows 35/v3, still unknown")
	const record = "select to_jsonb(r)::text from public.tei_update_receipts r where operation_id=$1"
	var saved string
	if err := p.selectedDB.QueryRow(record, attempt).Scan(&saved); err != nil {
		t.Fatal(err)
	}
	// Use the whole stored row, including timestamp and payload, as the
	// counterexample. No reconstruction of the Host's binding in this test.
	insert := func(db *sql.DB) {
		t.Helper()
		if _, err := db.Exec("insert into public.tei_update_receipts select * from jsonb_populate_record(null::public.tei_update_receipts,$1::jsonb)", saved); err != nil {
			t.Fatal(err)
		}
	}
	remove := func(db *sql.DB) {
		t.Helper()
		var deleted string
		if err := db.QueryRow("delete from public.tei_update_receipts r where operation_id=$1 returning to_jsonb(r)::text", attempt).Scan(&deleted); err != nil || deleted != saved {
			t.Fatalf("expected identical receipt: %v", err)
		}
	}
	expectedReceipt := saved
	expect := func(db *sql.DB, present bool) {
		t.Helper()
		var got string
		err := db.QueryRow(record, attempt).Scan(&got)
		if !present && err == sql.ErrNoRows {
			return
		}
		if !present || err != nil || got != expectedReceipt {
			t.Fatalf("unexpected receipt, want present=%v: %v", present, err)
		}
	}
	lookup := func(phase, want string, original, other bool) {
		t.Helper()
		expect(p.selectedDB, original)
		expect(p.otherDB, other)
		send(phase)
		read(phase)
		select {
		case got := <-p.lookupResults:
			if strings.TrimSpace(got) != want {
				t.Fatalf("%s: Host answered %q, want %q", phase, got, want)
			}
			t.Logf("browser: %s, Host %s, selected/other receipt present=%t/%t, no save retry", phase, want, original, other)
		default:
			t.Fatal("lookup never reached Host")
		}
		expect(p.selectedDB, original)
		expect(p.otherDB, other)
	}
	// Replay neither the update nor its current version. Each negative probe
	// asks the real generated endpoint for a differently bound attempt.
	for _, change := range []struct{ field, value string }{
		{"unit_price", "36"}, {"expectedVersion", "3"}, {"expected", "26"},
	} {
		body := map[string]any{"order_line_id": "3", "unit_price": "35", "expectedVersion": "2", "expected": map[string]string{"unit_price": "25"}}
		if change.field == "expected" {
			body["expected"] = map[string]string{"unit_price": change.value}
		} else {
			body[change.field] = change.value
		}
		raw, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r, err := http.NewRequestWithContext(ctx, "POST", p.appURL+p.route+"/result", strings.NewReader(string(raw)))
		if err != nil {
			t.Fatal(err)
		}
		r.Header = p.headers.Clone()
		r.Header.Set("X-Tei-Attempt", attempt)
		r.Header.Set("X-Tei-Lookup", "1")
		response, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		select {
		case status := <-p.lookupResults:
			if response.StatusCode != 502 || status != "409 LOOKUP_NOT_RECORDED" {
				t.Fatalf("altered %s confirmed or wrong refusal: %s / %s", change.field, response.Status, status)
			}
		default:
			t.Fatal("altered input did not reach Host")
		}
		p.assertDB(2)
		t.Logf("changed %s with same attempt refused", change.field)
	}
	p.target.Store(p.otherHost)
	lookup("same-tab", "409 WRITER_MISMATCH", true, false)
	p.target.Store(p.outOfScopeHost)
	lookup("same-tab-scope", "403 TARGET_OUT_OF_SCOPE", true, false)
	p.target.Store(p.otherHost)
	lookup("other", "409 WRITER_MISMATCH", true, false)
	t.Log("browser: closed original tab, resumed the same attempt on order 1002 without a form or plaintext business input")
	insert(p.otherDB)
	lookup("copy", "409 WRITER_MISMATCH", true, true)
	// A valid deployment of the original writer against a different database
	// passes the route check. Its identical receipt must still be insufficient.
	if p.reboundHost != "" {
		p.target.Store(p.reboundHost)
		lookup("rebound", "409 LOOKUP_NOT_RECORDED", true, true)
	}
	p.target.Store(p.selectedHost)
	remove(p.selectedDB)
	lookup("missing", "409 LOOKUP_NOT_RECORDED", false, true)
	insert(p.selectedDB)
	remove(p.otherDB)
	// Preserve the stored identity, owner and result. Only the request used
	// to recover the original input is changed to another valid unit price.
	const alterPrice = `update public.tei_update_receipts r
		set resume_request=convert_to(jsonb_set(convert_from(resume_request,'UTF8')::jsonb,
			'{unit_price}', '"36"'::jsonb, false)::text,'UTF8')
		where operation_id=$1 and convert_from(resume_request,'UTF8')::jsonb->>'unit_price'='35'
		returning to_jsonb(r)::text`
	if err := p.selectedDB.QueryRow(alterPrice, attempt).Scan(&expectedReceipt); err != nil || expectedReceipt == saved {
		t.Fatalf("could not change the stored unit price: %v", err)
	}
	lookup("altered", "409 LOOKUP_NOT_RECORDED", true, false)
	if _, err := p.selectedDB.Exec(`update public.tei_update_receipts
		set resume_request=(jsonb_populate_record(null::public.tei_update_receipts,$2::jsonb)).resume_request
		where operation_id=$1`, attempt, saved); err != nil {
		t.Fatal(err)
	}
	expectedReceipt = saved
	lookup("signed-out", "401", true, false)
	p.target.Store(p.deniedHost)
	lookup("revoked", "403", true, false)
	p.target.Store(p.outOfScopeHost)
	// A resume request has no row key. A changed scope already fails the
	// receipt owner check, before the original row could be reconstructed.
	lookup("scope", "409 LOOKUP_NOT_RECORDED", true, false)
	p.target.Store(p.selectedHost)
	lookup("original", "200 LOOKUP_CONFIRMED", true, false)
	_ = input.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("browser: %v", err)
	}
	if p.attempts.Load() != before+1 || len(p.lookupResults) != 0 {
		t.Fatal("extra save or lookup")
	}
	t.Log("browser: only authorized lookup on original target confirmed the saved operation; reopening order 1001 showed 35 without a pending lookup")
}
