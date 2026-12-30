package main

import (
	"bufio"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The application `tei target` generates relays a save to the Host. A SIGTERM
// that arrives while the Host is still saving must not cut the caller off: the
// answer arrives and the application ends cleanly. Past the wait it says so.
func TestTheGeneratedApplicationFinishesASaveBeforeItStops(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot send SIGTERM to a process")
	}
	dest := filepath.Join(t.TempDir(), "app")
	if output, err := exec.Command(sharedCLIBinary(t), "target",
		"-workspace", generatedPostCLIWorkspace(t), "-out", dest,
		"-module", "example.com/serve-stop",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-rule", "sales.order_line.quantity_positive",
		"-operation", "order_entry.update.sales.order_line",
		"-build", "-no-checkout",
	).CombinedOutput(); err != nil {
		t.Fatalf("generate the application: %v\n%s", err, output)
	}

	for _, tc := range []struct {
		name          string
		hostAnswers   bool
		exit          int
		stderrMention string
	}{
		{name: "the Host answers within the wait", hostAnswers: true},
		{name: "the Host outlasts the wait", exit: 1, stderrMention: "their results are unknown"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			saving, finish := make(chan struct{}), make(chan struct{})
			host := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.Copy(io.Discard, r.Body)
				close(saving)
				<-finish
				_, _ = io.WriteString(w, `{"status":"applied"}`)
			}))
			t.Cleanup(host.Close)
			finished := false
			release := func() {
				if !finished {
					finished = true
					close(finish)
				}
			}
			t.Cleanup(release)

			app := exec.Command(filepath.Join(dest, "target-app"), "-serve")
			app.Env = append(os.Environ(), "TEI_TARGET_ADDR=127.0.0.1:0", "TEI_TARGET_HOST_URL="+host.URL)
			pipe, err := app.StderrPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := app.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = app.Process.Kill() })
			stderr := bufio.NewReader(pipe)
			line, err := stderr.ReadString('\n')
			addr, announced := strings.CutPrefix(strings.TrimSpace(line), "serving on ")
			if err != nil || !announced {
				t.Fatalf("the application did not announce its address: %q (%v)", line, err)
			}

			type answer struct {
				status int
				body   string
				err    error
			}
			answered := make(chan answer, 1)
			go func() {
				response, err := (&http.Client{Timeout: 40 * time.Second}).Post("http://"+addr+"/order-lines/unit-price", "application/json",
					strings.NewReader(`{"order_line_id":"1","unit_price":"5","expected":{"unit_price":"4"},"expectedVersion":"1"}`))
				if err != nil {
					answered <- answer{err: err}
					return
				}
				defer response.Body.Close()
				body, err := io.ReadAll(response.Body)
				answered <- answer{response.StatusCode, string(body), err}
			}()
			select {
			case <-saving:
			case got := <-answered:
				t.Fatalf("the save did not reach the Host: %+v", got)
			}
			if err := app.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(20 * time.Millisecond) {
				connection, err := net.DialTimeout("tcp", addr, time.Second)
				if err != nil {
					break
				}
				_ = connection.Close()
				if time.Now().After(deadline) {
					t.Fatal("the application still takes connections after SIGTERM")
				}
			}
			if tc.hostAnswers {
				release()
			}

			got := <-answered
			if tc.hostAnswers && (got.err != nil || got.status != http.StatusOK || !strings.Contains(got.body, `"status":"applied"`)) {
				t.Errorf("the accepted save was not answered: %+v", got)
			}
			if !tc.hostAnswers && got.err == nil {
				t.Errorf("the save has no known result, yet the caller got %+v", got)
			}
			rest, _ := io.ReadAll(stderr)
			_ = app.Wait()
			if code := app.ProcessState.ExitCode(); code != tc.exit || !strings.Contains(string(rest), tc.stderrMention) {
				t.Errorf("exit %d (%s), want %d mentioning %q: %s", code, app.ProcessState, tc.exit, tc.stderrMention, rest)
			}
		})
	}
}
