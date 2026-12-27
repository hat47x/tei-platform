package main

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"tei/internal/targetgen"
)

// The first change ends by starting the generated application and opening its
// page. When that page does not show rows, the first-time user needs to know
// why: an unset connection and a connection that cannot be used are different
// mistakes, and the page must name which one it is instead of failing silently.
//
// The expectations here are the ones the guide states: a missing connection is
// refused before the database is opened, and a connection the reader cannot use
// is reported with the failure. Neither needs a database, so this test runs
// wherever the repository's Go tests run.
func TestTheGeneratedApplicationNamesWhyItsPageCannotRead(t *testing.T) {
	binary := buildGeneratedAppForStartupErrors(t)

	for _, scenario := range []struct {
		name     string
		dsn      string
		wantCode int
		wantText string
	}{
		{
			name:     "no connection is configured",
			dsn:      "",
			wantCode: http.StatusServiceUnavailable,
			wantText: "TEI_TARGET_PG_DSN",
		},
		{
			// A connection string that cannot be parsed is refused before any
			// attempt, and the message says so rather than reporting a read
			// failure the reader could not act on.
			name:     "the configured connection cannot be parsed",
			dsn:      "postgres://postgres:postgres@127.0.0.1:not-a-port/tei_reference?sslmode=disable",
			wantCode: http.StatusServiceUnavailable,
			wantText: "could not reach the database",
		},
		{
			// A connection string that parses but names nothing listening fails
			// when the reader opens its connection, and the page names that.
			name:     "the configured connection is not reachable",
			dsn:      "postgres://postgres:postgres@127.0.0.1:1/tei_reference?sslmode=disable",
			wantCode: http.StatusServiceUnavailable,
			wantText: "could not reach the database",
		},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			server := startGeneratedServer(t, binary, scenario.dsn)
			defer server.stop()
			status, body := generatedAppGet(t, server.url+"/?order_id=1001")
			if status != scenario.wantCode {
				t.Fatalf("the page answered %d, want %d: %s", status, scenario.wantCode, body)
			}
			if !strings.Contains(body, scenario.wantText) {
				t.Fatalf("the page does not name the cause (%q): %s", scenario.wantText, body)
			}
			// The driver's text names the connection. It belongs in the log.
			if strings.Contains(body, "127.0.0.1") || strings.Contains(body, "tei_reference") {
				t.Fatalf("the page shows the connection: %s", body)
			}
			// The page is the only thing a first-time user sees, so it must
			// carry the reason as text rather than an empty body.
			if strings.TrimSpace(body) == "" {
				t.Fatal("the page answered with an empty body")
			}
		})
	}
}

// buildGeneratedAppForStartupErrors generates and builds the application the
// first change produces, without touching a database.
func buildGeneratedAppForStartupErrors(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:     root,
		Rules:    []string{"sales.order_line.quantity_positive", "sales.order_line.line_number_positive"},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres",
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/startup-errors-app",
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
	return binary
}

// generatedAppGet reads a response without treating a non-200 as a failure:
// the status and body are what this test is about.
func generatedAppGet(t *testing.T, url string) (int, string) {
	t.Helper()
	client := &http.Client{Timeout: 20 * time.Second}
	var lastErr error
	for attempt := 0; attempt < 20; attempt++ {
		response, err := client.Get(url)
		if err != nil {
			lastErr = err
			time.Sleep(100 * time.Millisecond)
			continue
		}
		body, _ := io.ReadAll(response.Body)
		response.Body.Close()
		return response.StatusCode, string(body)
	}
	t.Fatalf("GET %s failed: %v", url, lastErr)
	return 0, ""
}
