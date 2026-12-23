package targetgen_test

import (
	"bytes"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	webcomposition "tei/reference/web-composition/go-host"
)

// The generated screen is the normal place a person reads a row and then
// submits an explicit operation. The result it shows must be the existing
// result classification (confirmed / conflict / rejected / failed / unknown),
// not raw response text; and showing it must not turn browser reload, Back or
// Forward into a second operation POST. The test observes the real generated
// application, the real Host and real PostgreSQL through a real Chrome.
func TestTheGeneratedScreenShowsTheOperationResultWithoutRePostingInARealBrowser(t *testing.T) {
	playwrightRoot := os.Getenv("TEI_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Skip("TEI_PLAYWRIGHT_ROOT is unset; generated screen result not observed in a browser")
	}
	browser := screenBrowserBinary(t)
	if browser == "" {
		t.Skip("no browser binary; generated screen result not observed in a browser")
	}
	db := realReaderDatabase(t)
	versionedLineTables(t, db)
	for _, statement := range []string{
		`update public.order_lines set unit_price = 100, row_version = 11 where order_line_id = 1`,
		`update public.order_lines set unit_price = 2, row_version = 7 where order_line_id = 2`,
		`update public.order_lines set unit_price = 5, row_version = 3 where order_line_id = 3`,
	} {
		if _, err := db.Exec(statement); err != nil {
			t.Fatalf("seed the screen operation result fixture: %v", err)
		}
	}
	root := screenOperationMaterialWorkspace(t)
	host := startDeclaredHost(t, db, root)
	app := startScreenOperationMaterialApp(t, root, host.URL)

	principal := webcomposition.Principal{
		ProviderID: hostProvider, Issuer: hostIssuer, Subject: "editor", PrincipalID: "principal-editor",
	}
	issued, err := host.csrf.Issue(principal)
	if err != nil {
		t.Fatal(err)
	}
	tokenJSON, err := json.Marshal(map[string]string{"sales.order_line.order_line_id": "3"})
	if err != nil {
		t.Fatal(err)
	}
	pageURL := "http://" + app + "/?order_id=1001&selected=" + url.QueryEscape(string(tokenJSON))

	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is not available; generated screen result was not observed in a browser")
	}
	adapter := filepath.Join("testdata", "screen_operation_result_browser.mjs")
	input := map[string]any{
		"base": "http://" + app, "url": pageURL,
		"browser": browser, "playwrightRoot": playwrightRoot,
		"headers": map[string]string{
			hostHeader:     host.token(t, "editor", host.Key),
			"X-CSRF-Token": issued.Token,
		},
		"cookie": map[string]string{"name": issued.Cookie.Name, "value": issued.Cookie.Value},
	}
	inputRaw, err := json.Marshal(input)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(node, adapter)
	command.Env = append(os.Environ(), "TEI_SCREEN_OPERATION_BROWSER_INPUT="+string(inputRaw))
	var stdout, stderr bytes.Buffer
	command.Stdout = &stdout
	command.Stderr = &stderr
	err = command.Run()
	if err != nil {
		t.Fatalf("real-browser operation result observation failed: %v\nstdout:\n%s\nstderr:\n%s",
			err, stdout.String(), stderr.String())
	}
	var report struct {
		Checks []struct {
			Name string
			OK   bool
		}
		PostCount     int
		PageErrors    []string
		Failure       string
		First         map[string]any
		RereadFailure map[string]any
		Unknown       map[string]any
		UnknownReload map[string]any
		OutOfOrder    map[string]any
	}
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("browser adapter returned invalid JSON: %v\n%s", err, stdout.String())
	}
	if report.Failure != "" || len(report.PageErrors) != 0 {
		t.Fatalf("browser observation failed: %s %v", report.Failure, report.PageErrors)
	}
	if len(report.Checks) == 0 {
		t.Fatal("browser adapter reported no checks")
	}
	for _, check := range report.Checks {
		if !check.OK {
			t.Fatalf("browser check failed: %s", check.Name)
		}
	}
	if report.PostCount != 3 {
		t.Fatalf("browser reported %d POSTs, want 3 explicit operation posts total (no reload/back/resend)", report.PostCount)
	}
}
