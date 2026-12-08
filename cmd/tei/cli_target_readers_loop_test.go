package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	_ "github.com/jackc/pgx/v5/stdlib"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"tei/internal/targetgen"
	"testing"
	"time"
)

// declarationReaderID is the reader the shipped declaration files name, so the
// expectation does not come from the listing under test.
const declarationReaderID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"

// The whole loop a user runs: list the declared readers, name one, generate,
// build, serve, and read rows over HTTP. The expected answers come from the
// rule text and from the rows this test inserts.
//
// Every stage is the product's own path: `tei target-readers` chooses the name,
// `tei target -reader` generates, and the generated application answers over
// HTTP. Nothing here is a test-only shortcut.
func TestTheReaderLoopFromListingToRealHTTP(t *testing.T) {
	workspaceRoot := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}

	// Stage 1: the listing names the reader. The declaration file is the
	// authority, so the test checks the listing against it rather than taking
	// the first entry on trust.
	code, listing := runTargetReaders(t, "-workspace", workspaceRoot)
	if code != 0 || !listing.OK {
		t.Fatalf("the listing failed: code=%d error=%v", code, listing.Error)
	}
	named := ""
	for _, reader := range listing.Result.Readers {
		if reader.ID == declarationReaderID {
			named = reader.ID
		}
	}
	if named == "" {
		t.Fatalf("the listing does not name the reader the declaration file names: %q", declarationReaderID)
	}

	// Stage 2: the named reader comes from the listing, not from this test.
	outDir := filepath.Join(t.TempDir(), "app")
	genCode, generated := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-rule", "sales.order_line.line_number_positive",
		"-reader", named,
	)
	if genCode != 0 || !generated.OK {
		t.Fatalf("the generation failed: code=%d error=%v", genCode, generated.Error)
	}
	if generated.Result.Reader != named {
		t.Fatalf("the generation used %q, the listing named %q", generated.Result.Reader, named)
	}

	// Stage 3: the generated application builds and serves.
	app, err := targetgen.Generate(targetgen.Options{
		Root: workspaceRoot,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: named,
	})
	if err != nil {
		t.Fatalf("regenerate for the build: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/reader-loop",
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

	// Stage 4: a real database with rows the declared SQL reads.
	if _, err := os.Stat(filepath.Join(outDir, "reader.go")); err != nil {
		t.Fatalf("the generation wrote no reader.go: %v", err)
	}
	db := loopDatabase(t)
	if _, err := db.Exec(`drop table if exists public.order_lines`); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Exec(`drop table if exists public.order_lines`) })
	if _, err := db.Exec(`create table public.order_lines (
		order_line_id bigint not null primary key,
		line_number bigint not null,
		item_code varchar not null,
		quantity numeric not null,
		unit_price numeric not null,
		shipped_on date,
		order_id bigint not null
	)`); err != nil {
		t.Fatalf("create the table: %v", err)
	}
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, line_number, item_code, quantity, unit_price, order_id)
		values (1, 1, 'A-100', 4, 100, 1001), (2, 2, 'B-200', 0, 250, 1001)`); err != nil {
		t.Fatalf("seed the rows: %v", err)
	}

	addr := loopAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+addr,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the development server: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := loopWait(addr, 20*time.Second); err != nil {
		t.Fatalf("the server did not answer: %v\n%s", err, stderr.String())
	}

	// Stage 5: read the rows over HTTP. The expectations are decided from the
	// rule text ("positive" is greater than zero) and from the two rows above.
	time.Sleep(100 * time.Millisecond)
	response, err := httpGet("http://" + addr + "/read?order_id=1001")
	if err != nil {
		t.Fatalf("GET /read: %v", err)
	}
	if response.status != 200 {
		t.Fatalf("GET /read answered %d: %s", response.status, response.body)
	}
	var answers []map[string]string
	if err := json.Unmarshal([]byte(response.body), &answers); err != nil {
		t.Fatalf("the answer is not JSON: %v (%s)", err, response.body)
	}
	if len(answers) != 2 {
		t.Fatalf("the server answered %d rows, the SQL returns 2: %s", len(answers), response.body)
	}
	for i, want := range []string{"satisfied", "not-satisfied"} {
		if got := answers[i]["sales.order_line.quantity_positive"]; got != want {
			t.Fatalf("row %d: quantity_positive answered %q, want %q (answers: %s)",
				i+1, got, want, response.body)
		}
		if got := answers[i]["sales.order_line.line_number_positive"]; got != "satisfied" {
			t.Fatalf("row %d: line_number_positive answered %q, want satisfied (answers: %s)",
				i+1, got, response.body)
		}
	}
}

// rawResponse is a status and body pair the loop test reads.
type rawResponse struct {
	status int
	body   string
}

// httpGet issues one GET and reads the whole body.
func httpGet(url string) (rawResponse, error) {
	client := &http.Client{Timeout: 30 * time.Second}
	response, err := client.Get(url)
	if err != nil {
		return rawResponse{}, err
	}
	defer response.Body.Close()
	var body bytes.Buffer
	if _, err := body.ReadFrom(response.Body); err != nil {
		return rawResponse{}, err
	}
	return rawResponse{status: response.StatusCode, body: body.String()}, nil
}

// loopDatabase opens the disposable database the loop test is allowed to
// modify, and refuses any other one.
func loopDatabase(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is unset; the reader loop is not run")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != "tei_fixture" {
		t.Fatalf("refusing to modify the database without the disposable-database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	var actual string
	if err := db.QueryRow("select current_database()").Scan(&actual); err != nil {
		t.Fatal(err)
	}
	if actual != "tei_fixture" {
		t.Fatalf("expected tei_fixture, got %q: refusing to modify a database this test does not own", actual)
	}
	return db
}

// loopAddress returns one loopback address to hand to the generated server.
func loopAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	return addr
}

// loopWait waits until the health endpoint answers.
func loopWait(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		response, err := http.Get("http://" + addr + "/healthz")
		if err != nil {
			last = err
			time.Sleep(50 * time.Millisecond)
			continue
		}
		_ = response.Body.Close()
		return nil
	}
	if last == nil {
		last = os.ErrDeadlineExceeded
	}
	return last
}
