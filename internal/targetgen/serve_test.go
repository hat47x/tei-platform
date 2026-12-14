package targetgen_test

import (
	"bytes"
	"encoding/json"
	"net"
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

// The generated application has a development server: the same application
// the command line runs answers one HTTP request per record, so a UI can talk
// to it without rebuilding it. The expected answers come from the rule text
// and the posted record, not from the response.
func TestTheGeneratedApplicationServesRecordsOverHTTP(t *testing.T) {
	repoRoot := repositoryRoot(t)
	workspaceRoot := filepath.Join(repoRoot, "reference", "workspace")
	if _, err := os.Stat(filepath.Join(workspaceRoot, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	app, err := targetgen.Generate(targetgen.Options{
		Root:  workspaceRoot,
		Rules: []string{"sales.order_line.quantity_positive"},
	})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{
		Generation: app,
		Dir:        filepath.Join(t.TempDir(), "build"),
		ModulePath: "example.com/served-app",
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
	// Pick a free port, then hand it to the application through the
	// environment variable the generated caller reads.
	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr)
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
		select {
		case <-time.After(200 * time.Millisecond):
		}
		t.Fatalf("the development server did not answer: %v\n%s", err, stderr.String())
	}

	// The health endpoint answers without evaluating anything.
	response, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatalf("GET /healthz: %v", err)
	}
	body, err := readAllAndClose(response)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(body, "ok") {
		t.Fatalf("GET /healthz answered %q", body)
	}

	// One POST per record. The answer table is decided by the rule text
	// ("positive" is greater than zero) and by the record.
	for _, trial := range []struct {
		why    string
		record map[string]string
		want   string
	}{
		{why: "a positive quantity satisfies the rule", record: map[string]string{"sales.order_line.quantity": "5"}, want: "satisfied"},
		{why: "zero does not", record: map[string]string{"sales.order_line.quantity": "0"}, want: "not-satisfied"},
		{why: "a negative quantity does not", record: map[string]string{"sales.order_line.quantity": "-3"}, want: "not-satisfied"},
		{why: "a record without the value is undecided", record: map[string]string{}, want: "undecided"},
	} {
		t.Run(trial.why, func(t *testing.T) {
			raw, err := json.Marshal(trial.record)
			if err != nil {
				t.Fatal(err)
			}
			response, err := http.Post("http://"+addr+"/evaluate", "application/json", bytes.NewReader(raw))
			if err != nil {
				t.Fatalf("POST /evaluate: %v", err)
			}
			body, err := readAllAndClose(response)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != http.StatusOK {
				t.Fatalf("POST /evaluate answered %d: %s", response.StatusCode, body)
			}
			var answers map[string]string
			if err := json.Unmarshal([]byte(body), &answers); err != nil {
				t.Fatalf("the answer is not JSON: %v (%s)", err, body)
			}
			if got := answers["sales.order_line.quantity_positive"]; got != trial.want {
				t.Fatalf("the server answered %q, want %q", got, trial.want)
			}
		})
	}

	// Run both entry points of the same binary on identical bytes. Invalid
	// input must never be mistaken for an undecided rule.
	for _, tc := range []struct{ name, input, want string }{
		{"empty", "", ""},
		{"malformed", "not json", ""},
		{"null record", "null", ""},
		{"array", "[]", ""},
		{"number attribute", `{"sales.order_line.quantity":1}`, ""},
		{"two records", `{"sales.order_line.quantity":"5"} {}`, ""},
		{"trailing junk", "{}x", ""},
		{"truncated suffix", "{} {", ""},
		{"missing attribute", "{}", "undecided"},
		{"null attribute", `{"sales.order_line.quantity":null}`, "undecided"},
		{"zero with whitespace", `{"sales.order_line.quantity":"0"}` + "\r\n\t ", "not-satisfied"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "record.json")
			if err := os.WriteFile(path, []byte(tc.input), 0o600); err != nil {
				t.Fatal(err)
			}
			cli := exec.Command(binary, path)
			output, cliErr := cli.Output()
			resp, err := http.Post("http://"+addr+"/evaluate", "application/json", strings.NewReader(tc.input))
			if err != nil {
				t.Fatal(err)
			}
			body, err := readAllAndClose(resp)
			if err != nil {
				t.Fatal(err)
			}
			const rule = "sales.order_line.quantity_positive"
			if tc.want == "" {
				exit, ok := cliErr.(*exec.ExitError)
				if !ok || exit.ExitCode() != 1 || len(output) != 0 || resp.StatusCode != http.StatusBadRequest || strings.Contains(body, rule) {
					t.Fatalf("invalid record: CLI %v %q, HTTP %d %q", cliErr, output, resp.StatusCode, body)
				}
				return
			}
			var answers map[string]string
			if cliErr != nil || string(output) != rule+":"+tc.want+"\n" || resp.StatusCode != http.StatusOK ||
				json.Unmarshal([]byte(body), &answers) != nil || answers[rule] != tc.want {
				t.Fatalf("want %s: CLI %v %q, HTTP %d %q", tc.want, cliErr, output, resp.StatusCode, body)
			}
		})
	}

	// A method other than POST is refused, so a browser cannot read an
	// evaluation by accident.
	response, err = http.Get("http://" + addr + "/evaluate")
	if err != nil {
		t.Fatalf("GET /evaluate: %v", err)
	}
	_, _ = readAllAndClose(response)
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /evaluate answered %d, want 405", response.StatusCode)
	}
}

// freeAddress returns one loopback address the test can hand to the server.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("find a free port: %v", err)
	}
	addr := listener.Addr().String()
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return addr
}

// waitForServer waits until the health endpoint answers or the deadline
// passes.
func waitForServer(addr string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	var last error
	for time.Now().Before(deadline) {
		response, err := http.Get("http://" + addr + "/healthz")
		if err != nil {
			last = err
			time.Sleep(50 * time.Millisecond)
			continue
		}
		_, _ = readAllAndClose(response)
		return nil
	}
	if last == nil {
		last = os.ErrDeadlineExceeded
	}
	return last
}

// readAllAndClose reads a response body and closes it.
func readAllAndClose(response *http.Response) (string, error) {
	defer response.Body.Close()
	var body bytes.Buffer
	if _, err := body.ReadFrom(response.Body); err != nil {
		return "", err
	}
	return body.String(), nil
}
