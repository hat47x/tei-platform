package targetgen_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// The development server answers /read from a real database: it runs the
// Workspace's declared SQL and answers every Rule for every row it returns.
//
// The expected answers are decided from the rule text and from the rows the
// test inserted; neither the database nor the server is asked what to expect.
func TestTheGeneratedServerReadsRealRowsOverHTTP(t *testing.T) {
	db := realReaderDatabase(t)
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
		t.Fatalf("create the table the declared SQL reads: %v", err)
	}
	if _, err := db.Exec(`insert into public.order_lines
		(order_line_id, line_number, item_code, quantity, unit_price, order_id)
		values (1, 1, 'A-100', 2, 100, 1001), (2, 2, 'B-200', 0, 250, 1001),
		       (3, 3, 'C-300', -1, 10, 1001)`); err != nil {
		t.Fatalf("seed the rows: %v", err)
	}

	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root: root,
		Rules: []string{
			"sales.order_line.quantity_positive",
			"sales.order_line.line_number_positive",
		},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate with the declared reader: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/served-reader",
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
		t.Fatalf("start the development server: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the development server did not answer: %v\n%s", err, stderr.String())
	}

	// /read takes the declared inputs as query parameters.
	response, err := http.Get("http://" + addr + "/read?order_id=1001")
	if err != nil {
		t.Fatalf("GET /read: %v", err)
	}
	body, err := readAllAndClose(response)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusOK {
		t.Fatalf("GET /read answered %d: %s", response.StatusCode, body)
	}
	var answers []map[string]string
	if err := json.Unmarshal([]byte(body), &answers); err != nil {
		t.Fatalf("the answer is not JSON: %v (%s)", err, body)
	}
	// The declared SQL orders by line_number then order_line_id, so the three
	// rows arrive in this order.
	if len(answers) != 3 {
		t.Fatalf("the server answered %d rows, the SQL returns 3: %s", len(answers), body)
	}
	expect := []struct {
		lineNumber string
		quantity   string
	}{
		{"satisfied", "satisfied"},     // line 1, quantity 2
		{"satisfied", "not-satisfied"}, // line 2, quantity 0
		{"satisfied", "not-satisfied"}, // line 3, quantity -1
	}
	for i, want := range expect {
		if got := answers[i]["sales.order_line.line_number_positive"]; got != want.lineNumber {
			t.Fatalf("row %d: line_number_positive answered %q, want %q (answers: %s)",
				i+1, got, want.lineNumber, body)
		}
		if got := answers[i]["sales.order_line.quantity_positive"]; got != want.quantity {
			t.Fatalf("row %d: quantity_positive answered %q, want %q (answers: %s)",
				i+1, got, want.quantity, body)
		}
	}

	// A required input the request did not carry is refused, and the refusal
	// names the input. Without the connection the failure would be about the
	// connection instead, so the row above proves the read works.
	response, err = http.Get("http://" + addr + "/read")
	if err != nil {
		t.Fatalf("GET /read without the input: %v", err)
	}
	body, err = readAllAndClose(response)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode == http.StatusOK {
		t.Fatalf("a read without a required input answered 200: %s", body)
	}
	if !strings.Contains(body, "order_id") {
		t.Fatalf("the refusal does not name the missing input: %s", body)
	}

	// A method other than GET is refused, so a browser cannot trigger a read
	// by following a link.
	response, err = http.Post("http://"+addr+"/read?order_id=1001", "application/json", strings.NewReader("{}"))
	if err != nil {
		t.Fatalf("POST /read: %v", err)
	}
	_, _ = readAllAndClose(response)
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("POST /read answered %d, want 405", response.StatusCode)
	}
}

// A generated application without a reader does not offer /read: the route is
// emitted only when the Workspace declares a reader for the selected Rules.
func TestTheGeneratedServerWithoutAReaderOffersNoRead(t *testing.T) {
	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:  root,
		Rules: []string{"sales.order_line.quantity_positive"},
	})
	if err != nil {
		t.Skipf("the generation needs a reader choice: %v", err)
	}
	if app.Reader != nil {
		t.Skip("the generation chose a reader; this test needs one without")
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/plain-app",
	})
	if err != nil {
		t.Fatalf("build: %v", err)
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
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatalf("start: %v", err)
	}
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_, _ = cmd.Process.Wait()
	})
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("the server did not answer: %v\n%s", err, stderr.String())
	}
	response, err := http.Get("http://" + addr + "/read?order_id=1001")
	if err != nil {
		t.Fatalf("GET /read: %v", err)
	}
	body, _ := readAllAndClose(response)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("an application without a reader answered /read with %d: %s",
			response.StatusCode, body)
	}
	// /evaluate still works, which is the record-input path.
	response, err = http.Post("http://"+addr+"/evaluate", "application/json",
		strings.NewReader(`{"sales.order_line.quantity":"5"}`))
	if err != nil {
		t.Fatalf("POST /evaluate: %v", err)
	}
	body, _ = readAllAndClose(response)
	if response.StatusCode != http.StatusOK {
		t.Fatalf("POST /evaluate answered %d: %s", response.StatusCode, body)
	}
}
