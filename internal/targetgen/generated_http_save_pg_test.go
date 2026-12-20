package targetgen_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/command"
	"tei/internal/saveunit"
	"tei/internal/targetgen"
	"tei/internal/workspace"
	interfaceadapter "tei/reference/interface-adapter"
)

// #9138: the generated binary itself answers POST /operation/<id> over HTTP and
// saves one unit price of one order line. Every request below goes through the
// real generated executable; the existing Command/Store sits behind the
// interface-adapter HTTP contract. The expected rows are written from the
// public seed (testdata/destination-order-change/seed.sql) and checked through
// a connection that the executor and the generated binary do not share.

const lineSaveRevision = "r9138"

func TestTheGeneratedAppSavesOnlyTheNamedKeyAndUnitPriceOverHTTP(t *testing.T) {
	db := realReaderDatabase(t)
	verify := openSecondConnection(t)
	for _, order := range []string{"default order [1,2,3]", "price order [1,3,2]"} {
		t.Run(order, func(t *testing.T) {
			resetLineTables(t, db)
			orderBy := "ORDER BY line_number, order_line_id"
			if strings.Contains(order, "price") {
				orderBy = "ORDER BY line_number, unit_price, order_line_id"
			}
			root := lineSaveWorkspace(t, orderBy)
			executor := startLineExecutor(t, db, root)
			app := startLineApp(t, root, executor.URL+"/commands/invoke")
			if strings.Contains(order, "price") {
				if got := displayedKeys(t, app); !reflect.DeepEqual(got, []string{"1", "3", "2"}) {
					t.Fatalf("displayed order=%v, want [1 3 2]", got)
				}
			} else if got := displayedKeys(t, app); !reflect.DeepEqual(got, []string{"1", "2", "3"}) {
				t.Fatalf("displayed order=%v, want [1 2 3]", got)
			}
			key, price := readLine(t, app, "3") // typed key and value from the generated read
			if key != "3" || price != "0" {
				t.Fatalf("generated read of key 3: key=%q unit_price=%q, want 3 and 0", key, price)
			}

			// Hand-written from seed.sql: order 1001 has keys 1,2,3 (the last two
			// both display line 2), 1002 has 4 and 5. Prices are 100,250,0,100,250.
			base := lineRows{"1|1001|1|A-100|2|100", "2|1001|2|B-200|0|250", "3|1001|2|C-300|5|0", "4|1002|1|A-100|3|100", "5|1002|2|B-200|12|250"}
			assertRows(t, verify, base)

			editor := map[string]string{"Authorization": "Bearer editor-token", "X-CSRF-Fixture": "matching"}
			save := func(headers map[string]string, body string) (int, operationReply) {
				return postOperation(t, app, headers, body)
			}
			good := `{"key":{"order_line_id":"3"},"expected":{"unit_price":"0"},"set":{"unit_price":"25"}}`

			// Refusals leave every row as seeded.
			refusals := []struct {
				name    string
				headers map[string]string
				body    string
				status  int
				code    string
			}{
				{"no session", nil, good, 401, "EXECUTOR_REFUSED"},
				{"viewer role", map[string]string{"Authorization": "Bearer viewer-token", "X-CSRF-Fixture": "matching"}, good, 403, "EXECUTOR_REFUSED"},
				{"stale expected value", editor, `{"key":{"order_line_id":"3"},"expected":{"unit_price":"250"},"set":{"unit_price":"25"}}`, 409, ""},
				{"field outside the declaration", editor, `{"key":{"order_line_id":"3"},"expected":{"unit_price":"0","quantity":"5"},"set":{"unit_price":"25","quantity":"6"}}`, 422, "OUT_OF_SCOPE"},
				{"only the quantity", editor, `{"key":{"order_line_id":"3"},"expected":{"quantity":"5"},"set":{"quantity":"6"}}`, 422, "OUT_OF_SCOPE"},
				{"no expected value", editor, `{"key":{"order_line_id":"3"},"expected":{},"set":{"unit_price":"25"}}`, 422, "PRECONDITION_REQUIRED"},
				{"displayed line number as key", editor, `{"key":{"line_number":"2"},"expected":{"unit_price":"0"},"set":{"unit_price":"25"}}`, 422, "KEY_INCOMPLETE"},
				{"version where none is declared", editor, `{"key":{"order_line_id":"3"},"expectedVersion":"1","expected":{"unit_price":"0"},"set":{"unit_price":"25"}}`, 422, "VERSION_MISMATCH_IN_REQUEST"},
				{"key that no row has", editor, `{"key":{"order_line_id":"99"},"expected":{"unit_price":"0"},"set":{"unit_price":"25"}}`, 0, ""},
			}
			for _, refusal := range refusals {
				status, reply := save(refusal.headers, refusal.body)
				if status < 400 || reply.Status != "rejected" {
					t.Fatalf("%s: status=%d reply=%+v, want a rejection", refusal.name, status, reply)
				}
				if refusal.status != 0 && status != refusal.status {
					t.Fatalf("%s: status=%d, want %d (reply %+v)", refusal.name, status, refusal.status, reply)
				}
				if refusal.code != "" && reply.Code != refusal.code {
					t.Fatalf("%s: code=%q, want %q", refusal.name, reply.Code, refusal.code)
				}
				t.Logf("refused %-34s HTTP %d code=%s", refusal.name, status, reply.Code)
				assertRows(t, verify, base)
			}
			if executor.Server.Invocations() == 0 {
				t.Fatal("no request reached the executor")
			}

			// The success case: only key 3's unit_price moves, 0 -> 25.
			status, reply := save(editor, good)
			if status != 200 || reply.Status != "applied" {
				t.Fatalf("save: status=%d reply=%+v, want applied", status, reply)
			}
			after := lineRows{"1|1001|1|A-100|2|100", "2|1001|2|B-200|0|250", "3|1001|2|C-300|5|25", "4|1002|1|A-100|3|100", "5|1002|2|B-200|12|250"}
			assertRows(t, verify, after)
			assertOrders(t, verify)

			// Sending the same request again carries the old value and is refused.
			status, reply = save(editor, good)
			if status != 409 || reply.Status != "rejected" {
				t.Fatalf("replay: status=%d reply=%+v, want a 409 rejection", status, reply)
			}
			assertRows(t, verify, after)
		})
	}
}

// With no executor configured nothing may be written, even for a request the
// declaration accepts.
func TestTheGeneratedSaveRouteStartsNoWriteWithoutAnExecutor(t *testing.T) {
	db := realReaderDatabase(t)
	verify := openSecondConnection(t)
	resetLineTables(t, db)
	root := lineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	app := startLineApp(t, root, "")
	status, reply := postOperation(t, app, map[string]string{"Authorization": "Bearer editor-token", "X-CSRF-Fixture": "matching"},
		`{"key":{"order_line_id":"3"},"expected":{"unit_price":"0"},"set":{"unit_price":"25"}}`)
	if status != 503 || reply.Code != "EXECUTOR_NOT_CONFIGURED" {
		t.Fatalf("status=%d reply=%+v, want 503 EXECUTOR_NOT_CONFIGURED", status, reply)
	}
	assertRows(t, verify, lineRows{"1|1001|1|A-100|2|100", "2|1001|2|B-200|0|250", "3|1001|2|C-300|5|0", "4|1002|1|A-100|3|100", "5|1002|2|B-200|12|250"})
}

// An executor that never answers leaves the outcome unknown: the route says so
// and makes exactly one attempt.
func TestTheGeneratedSaveRouteReportsAnUnknownOutcomeAndDoesNotResend(t *testing.T) {
	db := realReaderDatabase(t)
	resetLineTables(t, db)
	root := lineSaveWorkspace(t, "ORDER BY line_number, order_line_id")
	attempts := 0
	silent := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		_ = conn.Close() // the connection drops after the request was read
	}))
	defer silent.Close()
	app := startLineApp(t, root, silent.URL)
	status, reply := postOperation(t, app, nil, `{"key":{"order_line_id":"3"},"expected":{"unit_price":"0"},"set":{"unit_price":"25"}}`)
	if status != 502 || reply.Status != "unknown" {
		t.Fatalf("status=%d reply=%+v, want 502 unknown", status, reply)
	}
	if attempts != 1 {
		t.Fatalf("executor attempts=%d, want exactly one", attempts)
	}
}

type operationReply struct {
	Status  string `json:"status"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

type lineRows []string

type lineExecutor struct {
	URL    string
	Server *interfaceadapter.HTTPServer
}

func openSecondConnection(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", os.Getenv("TEI_TEST_POSTGRES_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func resetLineTables(t *testing.T, db *sql.DB) {
	t.Helper()
	for _, statement := range []string{
		`drop table if exists public.order_lines`, `drop table if exists public.orders`,
		`create table public.orders (order_id bigint primary key, customer_id bigint not null, ordered_at timestamptz not null, status varchar not null, total_amount numeric not null)`,
		`create table public.order_lines (order_line_id bigint primary key, order_id bigint not null, line_number bigint not null, item_code varchar not null, quantity numeric not null, unit_price numeric not null, shipped_on date)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.order_lines`)
		_, _ = db.Exec(`drop table if exists public.orders`)
	})
	fixtures := filepath.Join(repositoryRoot(t), "testdata", "destination-order-change")
	for _, seed := range []string{"seed-orders.sql", "seed.sql"} {
		content, err := os.ReadFile(filepath.Join(fixtures, seed))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec(string(content)); err != nil {
			t.Fatalf("seed %s: %v", seed, err)
		}
	}
}

func assertRows(t *testing.T, db *sql.DB, want lineRows) {
	t.Helper()
	rows, err := db.Query(`select order_line_id, order_id, line_number, item_code, quantity::text, unit_price::text from public.order_lines order by order_line_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got lineRows
	for rows.Next() {
		var id, order, line int64
		var item, quantity, price string
		if err := rows.Scan(&id, &order, &line, &item, &quantity, &price); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%d|%d|%d|%s|%s|%s", id, order, line, item, strings.TrimSuffix(quantity, ".00"), strings.TrimSuffix(price, ".00")))
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("order_lines (independent connection)\n got %v\nwant %v", got, want)
	}
}

func assertOrders(t *testing.T, db *sql.DB) {
	t.Helper()
	var summary string
	if err := db.QueryRow(`select string_agg(order_id||'|'||status||'|'||total_amount::text, ',' order by order_id) from public.orders`).Scan(&summary); err != nil {
		t.Fatal(err)
	}
	if summary != "1001|draft|12500.00,1002|draft|8300.00,1003|draft|6200.00" {
		t.Fatalf("orders changed: %s", summary)
	}
}

// lineSaveWorkspace copies the reference Workspace and adds, in the copy only,
// the update capability and pattern the existing contract tests add (the
// reference Workspace declares no order-line update), plus the read order.
func lineSaveWorkspace(t *testing.T, orderBy string) string {
	t.Helper()
	root := t.TempDir()
	copyTree(t, filepath.Join(repositoryRoot(t), "reference", "workspace"), root)
	writeTestFile(t, root, "semantic/sales/line-actions.tei", `namespace sales

capability update_line {
    input order_line_id sales.order_line_id
    input unit_price std.money
    outcome updated sales.order_line
    effect update sales.order_line
}
`)
	writeTestFile(t, root, "applications/order-entry/patterns/line-update.tei", `pattern order_entry.line_update record {
    data sales.order_line
    interaction {
        item sales.order_line.order_line_id
        item sales.order_line.unit_price
        command sales.update_line {
            input order_line_id sales.order_line.order_line_id
            input unit_price sales.order_line.unit_price
        }
    }
}
`)
	sqlPath := filepath.Join(root, "databases", "sales-core", "query-realizations", "order-line-find-by-order.sql")
	text, err := os.ReadFile(sqlPath)
	if err != nil {
		t.Fatal(err)
	}
	const original = "ORDER BY line_number, order_line_id"
	if !strings.Contains(string(text), original) {
		t.Fatal("the order-line Query no longer has the expected ORDER BY")
	}
	if err := os.WriteFile(sqlPath, []byte(strings.Replace(string(text), original, orderBy, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func startLineExecutor(t *testing.T, db *sql.DB, root string) lineExecutor {
	t.Helper()
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load the command workspace: %v", err)
	}
	mappings, err := command.PostgresMappingsFromWorld(loaded.World)
	if err != nil {
		t.Fatal(err)
	}
	store, err := saveunit.NewPostgresStore(db, command.WorldSemantics{World: loaded.World}, mappings)
	if err != nil {
		t.Fatal(err)
	}
	core := interfaceadapter.Core{
		World:    loaded.World,
		Revision: lineSaveRevision,
		Invoker: command.Invoker{
			World:        loaded.World,
			Executor:     command.PostgresDataExecutor{World: loaded.World, Store: store},
			Authorizer:   command.ReferenceAuthorizer{},
			DurableStore: true,
		},
	}
	server, err := interfaceadapter.NewHTTPServer(interfaceadapter.HTTPOptions{
		Core: core, Path: "/commands/invoke", ActionID: "sales.update_line",
		ProviderID: "fixture", Issuer: "fixture:issuer",
		Tokens: map[string]interfaceadapter.HTTPIdentity{
			"editor-token": {Subject: "user-1", Role: "editor"},
			"viewer-token": {Subject: "user-2", Role: "viewer"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server.Handler())
	t.Cleanup(httpServer.Close)
	return lineExecutor{URL: httpServer.URL, Server: server}
}

// startLineApp generates, builds and starts the application binary. The
// executor URL is the only wiring; an empty one leaves it unset.
func startLineApp(t *testing.T, root, executorURL string) string {
	t.Helper()
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		Operation: &targetgen.Operation{
			ID:          "update-unit-price",
			Application: "order_entry",
			Pattern:     "order_entry.line_update",
			Capability:  "sales.update_line",
			Key:         []string{"order_line_id"},
			Mutable:     map[string]string{"unit_price": "sales.order_line.unit_price"},
		},
	})
	if err != nil {
		t.Fatalf("generate the application: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/line-save-app",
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
	t.Logf("generated binary digest=%s", built.BinaryDigest)
	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_EXECUTOR_URL="+executorURL,
		"TEI_TARGET_EXECUTOR_REVISION="+lineSaveRevision)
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
	return addr
}

type identityRows struct {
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

func identity(t *testing.T, addr string) identityRows {
	t.Helper()
	body, status := getScreen(t, "http://"+addr+"/identity?order_id=1001")
	if status != 200 {
		t.Fatalf("identity answered %d: %s", status, body)
	}
	var rows identityRows
	if err := json.Unmarshal([]byte(body), &rows); err != nil {
		t.Fatal(err)
	}
	return rows
}

func displayedKeys(t *testing.T, addr string) []string {
	t.Helper()
	var keys []string
	for _, row := range identity(t, addr).Rows {
		for _, key := range row.Key {
			if key.Attribute == "sales.order_line.order_line_id" && key.Value != nil {
				keys = append(keys, *key.Value)
			}
		}
	}
	return keys
}

// readLine returns the typed key and the unit_price the generated read shows
// for the row with that key.
func readLine(t *testing.T, addr, want string) (string, string) {
	t.Helper()
	for _, row := range identity(t, addr).Rows {
		for _, key := range row.Key {
			if key.Attribute == "sales.order_line.order_line_id" && key.Value != nil && *key.Value == want {
				for _, value := range row.Values {
					if value.Attribute == "sales.order_line.unit_price" && value.Value != nil {
						return *key.Value, *value.Value
					}
				}
			}
		}
	}
	t.Fatalf("the generated read has no row with key %s", want)
	return "", ""
}

func postOperation(t *testing.T, addr string, headers map[string]string, body string) (int, operationReply) {
	t.Helper()
	request, err := http.NewRequest(http.MethodPost, "http://"+addr+"/operation/update-unit-price", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := (&http.Client{Timeout: 60 * time.Second}).Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	raw, _ := io.ReadAll(response.Body)
	var reply operationReply
	if err := json.Unmarshal(raw, &reply); err != nil {
		t.Fatalf("not JSON (%d): %s", response.StatusCode, raw)
	}
	return response.StatusCode, reply
}
