package targetgen_test

import (
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// A URL that does not parse, or that names a declared input twice, must be an
// input error before any read. Dropping the broken part or taking the last
// value reads a wider range than the caller stated (#6070). No database runs
// here: an accepted query gets as far as the read and fails there (502 or 503),
// so a 400 shows that the refusal came first. Any other status is a failure:
// a lost route must not pass as an accepted query.
func TestGeneratedURLRefusesABrokenOrRepeatedInputBeforeReading(t *testing.T) {
	app, err := targetgen.Generate(targetgen.Options{
		Root:     filepath.Join(repositoryRoot(t), "reference", "workspace"),
		Rules:    []string{"sales.order_line.quantity_positive", "sales.order.lines.line_number_unique"},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres"})
	if err != nil {
		t.Fatal(err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{Generation: app, Dir: filepath.Join(t.TempDir(), "build"), ModulePath: "example.com/url-query"})
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN=postgres://nobody@127.0.0.1:1/none?sslmode=disable")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/", "/identity", "/read", "/relations"} {
		for query, refused := range map[string]bool{
			"order_id=1":            false,
			"order_id=%ZZ":          true,
			"order_id=1&other=%ZZ":  true,
			"order_id=1;order_id=2": true,
			"order_id=1&order_id=2": true,
			"order_id=1&order_id=1": true,
			"order_id=1&order_id=":  true,
		} {
			response, err := http.Get("http://" + addr + path + "?" + query)
			if err != nil {
				t.Fatal(err)
			}
			body, _ := io.ReadAll(response.Body)
			response.Body.Close()
			ok := response.StatusCode == http.StatusBadGateway || response.StatusCode == http.StatusServiceUnavailable
			if refused {
				ok = response.StatusCode == http.StatusBadRequest
			}
			if !ok {
				t.Errorf("%s?%s: status %d, refused=%v: %.200s", path, query, response.StatusCode, refused, body)
			}
		}
	}
}
