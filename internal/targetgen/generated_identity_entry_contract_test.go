package targetgen_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/saveunit"
	"tei/internal/targetgen"
	"tei/internal/workspace"
)

// The generated application's identity route is the read artifact a future
// operation entry starts from: it returns the typed key and the displayed
// business version without the row position. This test takes only those values
// from the real generated binary, sends them through the existing Command input
// namespace to the existing Store, and independently reads the row back. It
// exercises two separate explicit operations (an approval-like update and a
// separate cancellation) and a stale replay of the first displayed version. It
// does not claim that the generated application has a write HTTP route yet.
func TestTheGeneratedIdentityKeyAndVersionDriveTheExistingCommandPrecondition(t *testing.T) {
	db := realReaderDatabase(t)
	if _, err := db.Exec(`drop table if exists public.orders cascade`); err != nil {
		t.Fatalf("reset the orders table: %v", err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.orders cascade`) })
	if _, err := db.Exec(`create table public.orders (
		order_id varchar not null primary key,
		customer_id bigint not null,
		ordered_at timestamptz not null,
		status varchar not null,
		total_amount numeric not null,
		external_id varchar,
		ordered_on date,
		row_version bigint not null
	)`); err != nil {
		t.Fatalf("create the orders table: %v", err)
	}
	if _, err := db.Exec(`insert into public.orders
		(order_id, customer_id, ordered_at, status, total_amount, ordered_on, row_version) values
		('P-101', 11, '2025-12-19T09:00:00Z', 'open', 12500.00, '2025-12-19', 7),
		('P-102', 12, '2025-12-18T23:59:59Z', 'open', 8300.00, '2025-12-18', 3)`); err != nil {
		t.Fatalf("seed the open requests: %v", err)
	}

	root := provisionalOrderListWorkspace(t)
	// The generated reader projects the declared version; the existing Command
	// path needs the persistence mapping to name that column as the version.
	persistencePath := filepath.Join(root, "databases", "sales-core", "persistence", "order.tei")
	persistence, err := os.ReadFile(persistencePath)
	if err != nil {
		t.Fatal(err)
	}
	const keyLine = "    primary-key sales.order.order_id\n"
	if strings.Count(string(persistence), keyLine) != 1 {
		t.Fatalf("the order persistence does not hold %q once", keyLine)
	}
	if err := os.WriteFile(persistencePath, []byte(strings.Replace(string(persistence), keyLine, keyLine+"    version sales.order.version\n", 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, root, "semantic/sales/order-actions.tei", `namespace sales

capability update_order_status {
    input order_id sales.order_id
    input status sales.order_status
    outcome updated sales.order
    effect update sales.order
}

capability cancel_order_status {
    input order_id sales.order_id
    input status sales.order_status
    outcome cancelled sales.order
    effect update sales.order
}
`)
	writeTestFile(t, root, "applications/order-entry/patterns/order-update.tei", `pattern order_entry.order_update record {
    data sales.order
    interaction {
        item sales.order.order_id
        item sales.order.status
        command sales.update_order_status {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
	writeTestFile(t, root, "applications/order-entry/patterns/order-cancel.tei", `pattern order_entry.order_cancel record {
    data sales.order
    interaction {
        item sales.order.order_id
        item sales.order.status
        command sales.cancel_order_status {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`)
	// The provisional Query filters by status F. For this test the same real
	// generated identity route must still name the row after the first
	// operation changes its status, so the date filter remains and the status
	// filter is removed in this test-local workspace copy only.
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-find-open.sql")
	sqlText, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(sqlText), "  AND o.status = 'open'\n") != 1 {
		t.Fatalf("the provisional Query does not hold the status filter once")
	}
	if err := os.WriteFile(sqlPath, []byte(strings.Replace(string(sqlText), "  AND o.status = 'open'\n", "", 1)), 0o644); err != nil {
		t.Fatal(err)
	}

	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		ReaderID: "sales_core/sales_core.order/find_open/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate the application: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/identity-entry-app",
	})
	if err != nil {
		t.Fatalf("build the generated application: %v", err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if runtime.GOOS == "windows" {
		binary += ".exe"
	}
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the generated application: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the generated application did not answer: %v\n%s", err, stderr.String())
	}

	readIdentity := func() (string, string) {
		identityBody, status := getScreen(t, "http://"+addr+"/identity?from=2025-12-19")
		if status != 200 {
			t.Fatalf("the generated identity route answered %d: %s", status, identityBody)
		}
		var identity struct {
			Rows []struct {
				Key []struct {
					Attribute string  `json:"attribute"`
					Value     *string `json:"value"`
				} `json:"key"`
				Values []struct {
					Attribute string  `json:"attribute"`
					Value     *string `json:"value"`
				} `json:"values"`
			} `json:"rows"`
		}
		if err := json.Unmarshal([]byte(identityBody), &identity); err != nil {
			t.Fatalf("the generated identity route is not JSON: %v", err)
		}
		var key, version string
		for _, row := range identity.Rows {
			for _, k := range row.Key {
				if k.Attribute == "sales.order.order_id" && k.Value != nil {
					key = *k.Value
				}
			}
			for _, value := range row.Values {
				if value.Attribute == "sales.order.version" && value.Value != nil {
					version = *value.Value
				}
			}
		}
		return key, version
	}
	key, version := readIdentity()
	if key != "P-101" || version != "7" {
		t.Fatalf("generated identity key=%q version=%q, want the typed key P-101 and displayed version 7", key, version)
	}

	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the command workspace: %v", err)
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatalf("derive the command mappings: %v", err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatalf("build the existing PostgreSQL store: %v", err)
	}
	invoker := command.Invoker{
		World:        loaded.World,
		Executor:     command.PostgresDataExecutor{World: loaded.World, Store: store},
		Authorizer:   command.ReferenceAuthorizer{},
		DurableStore: true,
	}
	// The values come from the generated identity route, not from the display
	// position and not from an independent fixture lookup. The command entry
	// extracts the reserved version input into Request.ExpectedVersion.
	_, err = invoker.Invoke(t.Context(), command.Request{
		Application: "order_entry",
		Pattern:     "order_entry.order_update",
		Capability:  "sales.update_order_status",
		Inputs: map[string]string{
			"order_id":         key,
			"status":           "closed",
			"expected_version": version,
		},
	})
	if err != nil {
		t.Fatalf("invoke the existing command with generated identity values: %v", err)
	}
	var statusAfter string
	var versionAfter int64
	if err := db.QueryRow(`select status, row_version from public.orders where order_id = $1`, key).Scan(&statusAfter, &versionAfter); err != nil {
		t.Fatalf("independent readback: %v", err)
	}
	if statusAfter != "closed" || versionAfter != 8 {
		t.Fatalf("stored status=%q version=%d, want closed/8", statusAfter, versionAfter)
	}
	var otherStatus string
	var otherVersion int64
	if err := db.QueryRow(`select status, row_version from public.orders where order_id = 'P-102'`).Scan(&otherStatus, &otherVersion); err != nil {
		t.Fatalf("independent control readback: %v", err)
	}
	if otherStatus != "open" || otherVersion != 3 {
		t.Fatalf("the other order changed: status=%q version=%d", otherStatus, otherVersion)
	}

	// The same displayed version is now stale. A second explicit operation
	// carrying the old generated value must be a business conflict and leave
	// the row at cancelled/8; it must not be rewritten to another operation.
	_, err = invoker.Invoke(t.Context(), command.Request{
		Application: "order_entry",
		Pattern:     "order_entry.order_update",
		Capability:  "sales.update_order_status",
		Inputs: map[string]string{
			"order_id":         key,
			"status":           "reopened",
			"expected_version": version,
		},
	})
	var conflict *saveunit.ExpectedStateConflict
	if !errors.As(err, &conflict) {
		t.Fatalf("error=%v, want the stale displayed version to be a conflict", err)
	}
	if conflict.FailureCode() != "SAVE_EXPECTED_STATE_CONFLICT" {
		t.Fatalf("failure code=%s, want SAVE_EXPECTED_STATE_CONFLICT", conflict.FailureCode())
	}
	if err := db.QueryRow(`select status, row_version from public.orders where order_id = $1`, key).Scan(&statusAfter, &versionAfter); err != nil {
		t.Fatalf("independent readback after stale replay: %v", err)
	}
	if statusAfter != "closed" || versionAfter != 8 {
		t.Fatalf("stale replay changed the row: status=%q version=%d", statusAfter, versionAfter)
	}

	// The second explicit operation is a separate cancellation. It gets the
	// freshly displayed version from the generated identity route and uses its
	// own pattern/capability, not the approval operation with a new meaning.
	keyAgain, versionAgain := readIdentity()
	if keyAgain != key || versionAgain != "8" {
		t.Fatalf("generated identity after the first operation key=%q version=%q, want %q/8", keyAgain, versionAgain, key)
	}
	_, err = invoker.Invoke(t.Context(), command.Request{
		Application: "order_entry",
		Pattern:     "order_entry.order_cancel",
		Capability:  "sales.cancel_order_status",
		Inputs: map[string]string{
			"order_id":         keyAgain,
			"status":           "cancelled",
			"expected_version": versionAgain,
		},
	})
	if err != nil {
		t.Fatalf("invoke the separate cancel operation with the fresh generated version: %v", err)
	}
	if err := db.QueryRow(`select status, row_version from public.orders where order_id = $1`, key).Scan(&statusAfter, &versionAfter); err != nil {
		t.Fatalf("independent readback after cancel: %v", err)
	}
	if statusAfter != "cancelled" || versionAfter != 9 {
		t.Fatalf("stored after cancel status=%q version=%d, want cancelled/9", statusAfter, versionAfter)
	}
}

func writeTestFile(t *testing.T, root, path, content string) {
	t.Helper()
	target := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(target, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
