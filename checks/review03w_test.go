//go:build !tei_order_only && !tei_repair_only

package main

// Review only (not for merge). The request kept for a later lookup: when it is kept,
// what it holds, in which transaction, and who can have it answered. The Host is the
// normal one; rows and receipts are read on a separate connection.

import (
	"encoding/json"
	"os"
	"sort"
	"strings"
	"testing"
)

func TestReview03WResumableReceipt(t *testing.T) {
	var authz string
	h := review03hStart(t, normalStartWorkspace(t), normalStartOperationID, normalStartHostAction, "/order-lines/unit-price",
		"development/sales/sales_core.order_line", webHostWiring{}, func(_ map[string]any, path string) { authz = path })
	allowed, err := os.ReadFile(authz)
	if err != nil {
		t.Fatal(err)
	}
	const table = review03hReceipts
	column := `alter table ` + table + ` add column if not exists resume_request bytea`
	h.exec(t, column)
	const asked = "X-Tei-Resume-Required"
	resume := map[string]any{"resume": true}
	b := map[string]any{"order_line_id": "3", "unit_price": "7351.25", "expected": map[string]string{"unit_price": "4826.50"}, "expectedVersion": "1"}
	n := 0
	reset := func() string {
		h.headers = nil
		h.exec(t, `update public.order_lines set unit_price=4826.50, row_version=1`, `delete from `+table)
		n++
		return review03hAttempt(1000 + n)
	}
	save := func(person, id string, keep bool, body map[string]any) review03hAnswer {
		h.headers = nil
		if keep {
			h.headers = map[string]string{asked: "1"}
		}
		defer func() { h.headers = nil }()
		return h.post(t, person, id, false, body)
	}
	kept := func() string {
		return h.one(t, `select coalesce(string_agg(coalesce(convert_from(resume_request,'UTF8'),'NULL'),' ; '),'no receipt') from `+table)
	}
	untouched := func(what string) {
		t.Helper()
		if h.line(t, "3") != "4826.50 v1" || h.receipts(t) != "0" {
			t.Errorf("%s: line %s, receipts %s", what, h.line(t, "3"), h.receipts(t))
		}
	}
	unknown := func(what, person, id string, body map[string]any) {
		t.Helper()
		got := h.post(t, person, id, true, body)
		review03hWant(t, what, got, 409, "unknown", "LOOKUP_NOT_RECORDED")
	}

	// Kept only when asked for, and only the checked business document.
	id := reset()
	review03hWant(t, "save without the header", save("editor", id, false, b), 200, "applied", "")
	t.Logf("RESULT kept without the header: %s", kept())
	if kept() != "NULL" {
		t.Error("kept without being asked")
	}
	unknown("resume of a save that kept nothing", "editor", id, resume)
	review03hWant(t, "lookup of it with the original request", h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")

	id = reset()
	review03hWant(t, "save with the header", save("editor", id, true, b), 200, "applied", "")
	var document map[string]any
	if err := json.Unmarshal([]byte(kept()), &document); err != nil {
		t.Fatal(err)
	}
	fields := []string{}
	for k := range document {
		fields = append(fields, k)
	}
	sort.Strings(fields)
	t.Logf("RESULT kept with the header: fields %v, %d bytes", fields, len(kept()))
	if strings.Join(fields, ",") != "key,requestDigest" {
		t.Errorf("kept something else: %v", fields)
	}
	key, _ := document["key"].(map[string]any)
	digest, _ := document["requestDigest"].(string)
	t.Logf("RESULT the kept document: %s", kept())
	if len(key) != 1 || key["order_line_id"] != "3" || len(digest) != 64 {
		t.Error("not the key and a digest")
	}
	row := h.one(t, `select to_jsonb(r)::text||convert_from(resume_request,'UTF8') from `+table+` r`)
	for _, value := range []string{"7351", "4826", "expected", h.revision} {
		if strings.Contains(row, value) {
			t.Errorf("the whole receipt still holds %s: %s", value, row)
		}
	}
	t.Logf("RESULT the receipt's own list of changes: %s", h.one(t, `select applied::text from `+table))
	same := h.one(t, `select ((select xmin::text from public.order_lines where order_line_id=3) = (select xmin::text from `+table+`))::text`)
	t.Logf("RESULT row and receipt in one transaction: %s", same)
	if same != "true" {
		t.Error("the receipt was written in another transaction")
	}
	got := h.post(t, "editor", id, true, resume)
	review03hWant(t, "resume by the same person", got, 200, "applied", "LOOKUP_CONFIRMED")
	t.Logf("RESULT its whole answer: %s", strings.TrimSpace(got.raw))
	if strings.Contains(got.raw, "7351") || strings.Contains(got.raw, "unit_price") {
		t.Error("the answer holds the kept request")
	}
	h.exec(t, `update public.order_lines set unit_price=99, row_version=7 where order_line_id=3`)
	review03hWant(t, "resume after another change of the row", h.post(t, "editor", id, true, resume), 200, "applied", "LOOKUP_CONFIRMED")

	// Who may have it answered.
	unknown("resume by another person with the same permission", "editor2", id, resume)
	if err := os.WriteFile(authz, []byte(strings.ReplaceAll(string(allowed), `"ORDER_EDITOR"`, `"NOBODY"`)), 0o600); err != nil {
		t.Fatal(err)
	}
	refused := h.post(t, "editor", id, true, resume)
	t.Logf("RESULT resume after the permission was withdrawn: %s", refused)
	if refused.status != 403 || refused.answer.Status == "applied" {
		t.Errorf("withdrawn permission: %s", refused.raw)
	}
	next := review03hAttempt(2000)
	refused = save("editor", next, true, map[string]any{"order_line_id": "3", "unit_price": "31", "expected": map[string]string{"unit_price": "99"}, "expectedVersion": "7"})
	t.Logf("RESULT save without permission: %s", refused)
	if refused.status != 403 || h.receipts(t) != "1" || strings.Contains(kept(), `"31"`) {
		t.Errorf("a refused save left something: %s, %s", refused.raw, kept())
	}
	if err := os.WriteFile(authz, allowed, 0o600); err != nil {
		t.Fatal(err)
	}
	review03hWant(t, "resume with the permission back", h.post(t, "editor", id, true, resume), 200, "applied", "LOOKUP_CONFIRMED")
	revision := h.revision
	h.revision = strings.Repeat("0", len(revision))
	got = h.post(t, "editor", id, true, resume)
	h.revision = revision
	t.Logf("RESULT resume from another generation: %s", got)
	if got.status < 400 || got.answer.Status == "applied" {
		t.Error("another generation was confirmed")
	}
	for name, body := range map[string]map[string]any{
		"a key beside resume": {"resume": true, "order_line_id": "4"}, "resume false": {"resume": false}, "resume as text": {"resume": "true"},
	} {
		got := h.post(t, "editor", id, true, body)
		t.Logf("RESULT resume with %s: %s", name, got)
		if got.status < 400 || got.answer.Status == "applied" {
			t.Errorf("%s was confirmed", name)
		}
	}

	// A changed, copied or removed record.
	original := h.one(t, `select encode(resume_request,'hex') from `+table)
	applied := h.one(t, `select encode(convert_to(applied::text,'UTF8'),'hex') from `+table)
	other := map[string]any{"order_line_id": "3", "unit_price": "7351.26", "expected": map[string]string{"unit_price": "4826.50"}, "expectedVersion": "1"}
	unknown("lookup with the original key and another value", "editor", id, other)
	unknown("lookup with another precondition", "editor", id, map[string]any{"order_line_id": "3", "unit_price": "7351.25", "expected": map[string]string{"unit_price": "4826.51"}, "expectedVersion": "1"})
	for _, change := range []struct{ name, sql string }{
		{"another digest", `update ` + table + ` set resume_request=convert_to(jsonb_set(convert_from(resume_request,'UTF8')::jsonb,'{requestDigest}',to_jsonb(repeat('0',64)))::text,'UTF8')`},
		{"another row", `update ` + table + ` set resume_request=convert_to(replace(convert_from(resume_request,'UTF8'),'"order_line_id":"3"','"order_line_id":"4"'),'UTF8')`},
		{"another row, in the list of changes too", `update ` + table + ` set applied=replace(applied::text,'3','4')::jsonb, resume_request=convert_to(replace(convert_from(resume_request,'UTF8'),'"order_line_id":"3"','"order_line_id":"4"'),'UTF8')`},
		{"no key", `update ` + table + ` set resume_request=convert_to((convert_from(resume_request,'UTF8')::jsonb-'key')::text,'UTF8')`},
		{"the format of 97a2ab46fd", `update ` + table + ` set resume_request=convert_to('{"order_line_id":"3","unit_price":"7351.25","expected":{"unit_price":"4826.50"},"expectedVersion":"1","workspaceRevision":"` + h.revision + `"}','UTF8')`},
		{"not JSON", `update ` + table + ` set resume_request='\x00ff'`},
		{"empty", `update ` + table + ` set resume_request=''`},
		{"over 64 KiB", `update ` + table + ` set resume_request=convert_to(convert_from(resume_request,'UTF8')||repeat(' ',70000),'UTF8')`},
	} {
		h.exec(t, change.sql)
		if h.one(t, `select encode(resume_request,'hex') from `+table) == original {
			t.Fatalf("%s changed nothing", change.name)
		}
		unknown("resume of a changed record, "+change.name, "editor", id, resume)
		h.exec(t, `update `+table+` set applied=convert_from(decode('`+applied+`','hex'),'UTF8')::jsonb, resume_request=decode('`+original+`','hex')`)
		review03hWant(t, "resume with the record put back", h.post(t, "editor", id, true, resume), 200, "applied", "LOOKUP_CONFIRMED")
	}
	copied := review03hAttempt(3000)
	h.exec(t, `insert into `+table+` (operation_id, owner, generation, application, pattern, applied, resume_request) select '`+copied+`', owner, generation, application, pattern, applied, resume_request from `+table)
	unknown("resume of a record copied to another attempt", "editor", copied, resume)
	// The clearing statement of the README, word for word.
	expire := `UPDATE public.tei_update_receipts SET resume_request = NULL
WHERE resume_request IS NOT NULL AND recorded_at < now() - interval '30 days'`
	h.exec(t, expire)
	review03hWant(t, "resume after the README's statement, 0 days old", h.post(t, "editor", id, true, resume), 200, "applied", "LOOKUP_CONFIRMED")
	h.exec(t, `update `+table+` set recorded_at=now()-interval '31 days'`, expire)
	t.Logf("RESULT receipts and kept requests after it, 31 days old: %s", h.one(t, `select count(*)||' '||count(resume_request) from `+table))
	unknown("resume after only the kept request was removed", "editor", id, resume)
	review03hWant(t, "lookup with the original request after that", h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")
	h.exec(t, `delete from `+table)
	unknown("resume after the record was removed", "editor", id, resume)

	// Nothing is left by a save that did not commit, or that the Host refuses.
	id = reset()
	h.exec(t, `alter table `+table+` add constraint review03w check (false)`)
	got = save("editor", id, true, b)
	h.exec(t, `alter table `+table+` drop constraint review03w`)
	t.Logf("RESULT the record is refused by the database: %s | %s", got, strings.TrimSpace(got.raw))
	if got.status != 400 || strings.Contains(got.raw, "Failing row") {
		t.Errorf("refused record: %s", got.raw)
	}
	untouched("refused record")
	unknown("resume after it", "editor", id, resume)
	for name, body := range map[string]map[string]any{
		"an undeclared field": {"order_line_id": "3", "unit_price": "7351.25", "expected": map[string]string{"unit_price": "4826.50"}, "expectedVersion": "1", "password": "ACME-secret"},
		"70000 more bytes":    {"order_line_id": "3", "unit_price": "7351.25", "expected": map[string]string{"unit_price": "4826.50"}, "expectedVersion": strings.Repeat(" ", 70000) + "1"},
	} {
		got := save("editor", reset(), true, body)
		t.Logf("RESULT save with %s: %s", name, got)
		if got.status < 400 {
			t.Errorf("%s was saved", name)
		}
		untouched(name)
	}
	for _, value := range []string{"0", "true", ""} {
		id := reset()
		h.headers = map[string]string{asked: value}
		got := h.post(t, "editor", id, false, b)
		t.Logf("RESULT save with the header as %q: %s", value, got)
		if got.status < 400 {
			t.Errorf("header %q was accepted: kept %s", value, kept())
		}
	}
	got = func() review03hAnswer { reset(); return save("editor", "", true, b) }()
	t.Logf("RESULT the header without an attempt: %s", got)
	untouched("the header without an attempt")

	// A table from before the change.
	for _, schema := range []struct{ name, sql string }{{"no column", ``}, {"a text column", `alter table ` + table + ` add column resume_request text`}} {
		id = reset()
		h.exec(t, `alter table `+table+` drop column if exists resume_request`)
		if schema.sql != "" {
			h.exec(t, schema.sql)
		}
		got = save("editor", id, true, b)
		t.Logf("RESULT %s, save with the header: %s", schema.name, got)
		if got.status != 503 || got.answer.Code != "RECEIPT_UNAVAILABLE" {
			t.Errorf("%s: %s", schema.name, got.raw)
		}
		untouched(schema.name)
		review03hWant(t, schema.name+", save without the header", save("editor", id, false, b), 200, "applied", "")
		got = h.post(t, "editor", id, true, resume)
		t.Logf("RESULT %s, resume: %s", schema.name, got)
		if got.answer.Status != "unknown" {
			t.Errorf("%s: %s", schema.name, got.raw)
		}
		review03hWant(t, schema.name+", lookup with the original request", h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")
	}
	// The column is added while the Host is running, as the README has it.
	h.exec(t, `alter table `+table+` drop column resume_request`)
	id = reset()
	if got = save("editor", id, true, b); got.status != 503 {
		t.Errorf("no column: %s", got.raw)
	}
	review03hWant(t, "a save that keeps nothing before the change", save("editor", id, false, b), 200, "applied", "")
	h.exec(t, column)
	for i := range 3 {
		t.Logf("RESULT resume of that older record after the column was added, %d: %s", i, h.post(t, "editor", id, true, resume))
	}
	review03hWant(t, "lookup of it with the original request after the change", h.post(t, "editor", id, true, b), 200, "applied", "LOOKUP_CONFIRMED")
	id = reset()
	review03hWant(t, "save after the change, same Host", save("editor", id, true, b), 200, "applied", "")
	for range 2 {
		review03hWant(t, "resume after the change, same Host", h.post(t, "editor", id, true, resume), 200, "applied", "LOOKUP_CONFIRMED")
	}
}
