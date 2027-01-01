//go:build !tei_order_only && !tei_repair_only

package main

import (
	"context"
	"database/sql"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Verification only: real Chrome against the normal Host and a real PostgreSQL,
// for the reference item of a declared create page (#1127).
func TestLiveLookupCreateInChrome(t *testing.T) {
	db := normalStartDB(t)
	run := func(statement string) {
		t.Helper()
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	run(`drop table if exists public.shelf_notes, public.note_permission, public.note_templates`)
	run(`create table public.shelf_notes (note_code varchar(6) primary key, urgent boolean not null, due date, weight numeric(6,2), memo varchar, seen timestamptz, written_by varchar default 'db')`)
	run(`create table public.note_permission (subject varchar primary key, enabled boolean not null)`)
	run(`create table public.note_templates (note_code varchar(6), urgent boolean, memo varchar, primary key (note_code, urgent))`)
	run(`insert into public.note_permission values ('subject-order-editor', true)`)
	run(`insert into public.note_templates values ('N-1',false,'from template'), ('N-2',false,'second'), ('N-1',true,'hurry')`)

	run(`drop table if exists public.weight_templates`)
	run(`create table public.weight_templates (weight numeric(6,2), note_code varchar(6), due date, primary key (weight, note_code))`)
	run(`insert into public.weight_templates values (1.50,'N-2','2026-12-01'), (1.50,'N-3','2027-03-03')`)

	root := liveLookupWorkspace(t)
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	configPath, authzPath, sessionKey, _ := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, configPath, noteOperation, normalStartHostAction)
	setShelfScope(t, configPath, "")
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	write("host-config.json", strings.Replace(string(raw), "{", `{"referenceEnvironment":"development",`, 1))
	configPath = filepath.Join(root, "host-config.json")
	appendRule(t, authzPath, "ORDER_EDITOR", noteOperation, "sales.shelf_note")

	t.Setenv("TEI_WEB_READ_PG_DSN", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	address := freeLoopbackAddress(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTargetWithHost(ctx, webHostWiring{
			hostEffect:    func(context.Context, string, string) error { return nil },
			confirmEffect: func(context.Context, *sql.Tx, string, string) error { return nil },
		}, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", address,
			"-legacy-users", legacyFixturePath(t, "users.json"),
			"-legacy-authorization", authzPath,
			"-serve-read-from-db", "-declared-update-config", configPath,
		})
	}()
	t.Cleanup(func() {
		cancel()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Error("the Host did not stop")
		}
	})
	select {
	case err := <-done:
		t.Fatalf("the Host did not start: %v", err)
	case <-time.After(8 * time.Second):
	}

	// Chrome may still be writing when the test ends, so this is not t.TempDir.
	profile, err := os.MkdirTemp("", "live-chrome-")
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command("node", "testdata/live-lookup.mjs", "http://"+address+noteRoute, normalStartHostHeader,
		normalStartToken(t, sessionKey, "editor"), os.Getenv("TEI_CHROME"), profile)
	output, err := command.CombinedOutput()
	t.Logf("%s", output)
	if err != nil {
		t.Fatal(err)
	}
	var rows string
	if err := db.QueryRow(`select string_agg(concat_ws('|', note_code, '['||memo||']'), ' ' order by note_code) from public.shelf_notes`).Scan(&rows); err != nil {
		t.Fatal(err)
	}
	t.Logf("stored rows: %s", rows)
	var due string
	if err := db.QueryRow(`select concat_ws('|', weight, due) from public.shelf_notes where note_code = 'N-2'`).Scan(&due); err != nil || due != "1.50|2026-12-01" {
		t.Fatalf("the second reference's proposal was not saved: %q (%v)", due, err)
	}
	if rows != "N-1|[typed] N-2|[second]" {
		t.Fatalf("stored: %s", rows)
	}
}

func liveLookupWorkspace(t *testing.T) string {
	t.Helper()
	root := shelfNoteWorkspace(t, "")
	edit := func(path, old, replacement string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil || strings.Count(string(raw), old) != 1 {
			t.Fatalf("%s does not hold %q exactly once (%v)", path, old, err)
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write := func(path, content string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	edit("semantic/sales/shelf-note.tei", "    attribute writtenBy type std.text\n}", `    attribute writtenBy type std.text
    relation template to sales.note_template one
        key sales.shelf_note.note_code -> sales.note_template.note_code
        key sales.shelf_note.urgent -> sales.note_template.urgent
    relation weighting to sales.weight_template one
        key sales.shelf_note.weight -> sales.weight_template.weight
        key sales.shelf_note.note_code -> sales.weight_template.note_code
}

data WeightTemplate {
    candidate-key WeightTemplateKey {
        field sales.weight_template.weight
        field sales.weight_template.note_code
    }
    attribute weight type std.decimal required
    attribute noteCode type sales.note_code required
    attribute due type std.date
}

data NoteTemplate {
    candidate-key NoteTemplateKey {
        field sales.note_template.note_code
        field sales.note_template.urgent
    }
    attribute noteCode type sales.note_code required
    attribute urgent type std.boolean required
    attribute memo type std.text
}`)
	edit("applications/order-entry/patterns/shelf-note-record.tei", "        item sales.shelf_note.note_code\n",
		"        item sales.shelf_note.note_code lookup order_entry.note_template sales.note_template.note_code {\n            output sales.note_template.memo -> sales.shelf_note.memo\n        }\n")
	edit("applications/order-entry/patterns/shelf-note-record.tei", "        item sales.shelf_note.weight\n",
		"        item sales.shelf_note.weight lookup order_entry.weight_template sales.weight_template.weight {\n            output sales.weight_template.due -> sales.shelf_note.due\n        }\n")
	write("applications/order-entry/patterns/weight-template.tei", `pattern order_entry.weight_template reference {
    relation sales.shelf_note.weighting
    datasource sales
    contract-query {
        contract sales_core.weight_template
        query find_by_key
        input sales.weight_template.weight -> weight
        input sales.weight_template.note_code -> note_code
    }
}
`)
	write("databases/sales-core/persistence/weight-template.tei", `persist sales_core.weight_template {
    database sales_core
    semantic sales.weight_template
    table public.weight_templates

    column sales.weight_template.weight -> weight storage decimal required
    column sales.weight_template.note_code -> note_code storage varchar required
    column sales.weight_template.due -> due storage date optional

    primary-key sales.weight_template.weight
    primary-key sales.weight_template.note_code
}
`)
	write("databases/sales-core/contracts/weight-template.tei", `contract sales_core.weight_template v1.0 {
    read sales.weight_template
    query find_by_key {
        input weight type std.decimal
        input note_code type sales.note_code
        result sales.weight_template zero-or-one
    }
}
`)
	write("databases/sales-core/query-realizations/weight-template-find-by-key.tei", `contract-query-sql-realization {
    database sales_core
    contract sales_core.weight_template
    query find_by_key
    sql postgres {
        SELECT weight, note_code, due FROM public.weight_templates WHERE weight = :weight AND note_code = :note_code
    }
    input weight -> weight
    input note_code -> note_code
    result {
        column weight -> sales.weight_template.weight
        column note_code -> sales.weight_template.note_code
        column due -> sales.weight_template.due
    }
}
`)
	write("environments/development/contract-query-executors/weight-template-find-by-key.tei", `contract-query-executor-binding {
    environment development
    instance sales_core.dev
    database sales_core
    contract sales_core.weight_template
    query find_by_key
    executor database.query.postgres
}
`)
	write("applications/order-entry/patterns/note-template.tei", `pattern order_entry.note_template reference {
    relation sales.shelf_note.template
    datasource sales
    contract-query {
        contract sales_core.note_template
        query find_by_key
        input sales.note_template.note_code -> note_code
        input sales.note_template.urgent -> urgent
    }
}
`)
	write("databases/sales-core/persistence/note-template.tei", `persist sales_core.note_template {
    database sales_core
    semantic sales.note_template
    table public.note_templates

    column sales.note_template.note_code -> note_code storage varchar required
    column sales.note_template.urgent -> urgent storage boolean required
    column sales.note_template.memo -> memo storage varchar optional

    primary-key sales.note_template.note_code
    primary-key sales.note_template.urgent
}
`)
	write("databases/sales-core/contracts/note-template.tei", `contract sales_core.note_template v1.0 {
    read sales.note_template
    query find_by_key {
        input note_code type sales.note_code
        input urgent type std.boolean
        result sales.note_template zero-or-one
    }
}
`)
	write("databases/sales-core/query-realizations/note-template-find-by-key.tei", `contract-query-sql-realization {
    database sales_core
    contract sales_core.note_template
    query find_by_key
    sql postgres {
        SELECT note_code, urgent, memo FROM public.note_templates WHERE note_code = :note_code AND urgent = :urgent
    }
    input note_code -> note_code
    input urgent -> urgent
    result {
        column note_code -> sales.note_template.note_code
        column urgent -> sales.note_template.urgent
        column memo -> sales.note_template.memo
    }
}
`)
	write("environments/development/contract-query-executors/note-template-find-by-key.tei", `contract-query-executor-binding {
    environment development
    instance sales_core.dev
    database sales_core
    contract sales_core.note_template
    query find_by_key
    executor database.query.postgres
}
`)
	edit("applications/order-entry/application.tei", "            contract sales_core.order_line ^1\n", "            contract sales_core.order_line ^1\n            contract sales_core.note_template ^1\n            contract sales_core.weight_template ^1\n")

	return root
}
