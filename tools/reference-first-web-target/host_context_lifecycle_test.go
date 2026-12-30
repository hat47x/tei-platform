//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"
)

// The real combined Web listener and its Command runner must stop when the
// embedding Host lifetime ends.
func TestCombinedWebHostLifetimeStopsListener(t *testing.T) {
	root := referenceWorkspacePath(t)
	reservation, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := reservation.Addr().String()
	if err := reservation.Close(); err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(filepath.Dir(root))
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	done := make(chan error, 1)
	go func() {
		done <- runCombinedWebTarget(ctx, []string{
			"-workspace", root, "-application", "order_entry",
			"-baseline-id", "B", "-baseline-revision", testBaselineRevision,
			"-target-revision", testTargetRevision, "-listen", addr,
			"-legacy-users", filepath.Join(repoRoot, "reference", "legacy-auth", "users.json"),
			"-legacy-authorization", filepath.Join(repoRoot, "reference", "legacy-auth", "authorization.json"),
		})
	}()
	client := &http.Client{Timeout: 300 * time.Millisecond}
	url := "http://" + addr + "/healthz"
	var opened bool
	for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
		select {
		case err := <-done:
			t.Fatalf("Host-bound Web exited before HTTP became ready: %v", err)
		default:
		}
		res, err := client.Get(url)
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				opened = true
				break
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
	if !opened {
		t.Fatal("Host-bound Web did not begin serving the reference workspace")
	}

	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Host cancellation must terminate listener with its cause: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Host cancellation did not stop the running Web listener")
	}
	res, err := client.Get(url)
	if err == nil {
		res.Body.Close()
		t.Fatalf("Host-terminated Web endpoint remained available: status %d", res.StatusCode)
	}
}

// A request that outlives the wait is cut off and reported, not called a clean stop.
func TestStopReportsARequestThatOutlivesTheWait(t *testing.T) {
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	entered, cut := make(chan struct{}), make(chan struct{})
	server := &http.Server{Handler: http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(entered)
		<-r.Context().Done()
		close(cut)
	})}
	stop, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- serveUntilStopped(stop, server, listener, 50*time.Millisecond) }()
	go func() {
		if res, err := http.Get("http://" + listener.Addr().String()); err == nil {
			res.Body.Close()
		}
	}()
	<-entered
	cancel()
	select {
	case err := <-done:
		if err == nil || !strings.HasPrefix(err.Error(), "WEB_TARGET_STOP_INCOMPLETE:") {
			t.Fatalf("a request cut off by the stop was not reported: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the stop did not end after its wait")
	}
	select {
	case <-cut:
	case <-time.After(10 * time.Second):
		t.Fatal("the request kept running after the server gave up on it")
	}
}

// stoppableTarget is one real binary that is already listening.
type stoppableTarget struct {
	process *exec.Cmd
	addr    string
	log     *bytes.Buffer
	exited  chan error
}

func startStoppableTarget(t *testing.T, tags string, args ...string) stoppableTarget {
	t.Helper()
	root := filepath.Dir(filepath.Dir(referenceWorkspacePath(t)))
	binary := filepath.Join(t.TempDir(), "target")
	build := exec.Command("go", "build", "-tags="+tags, "-o", binary, "./tools/reference-first-web-target")
	build.Dir = root
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	reservation, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	target := stoppableTarget{addr: reservation.Addr().String(), log: &bytes.Buffer{}, exited: make(chan error, 1)}
	reservation.Close()
	target.process = exec.Command(binary, append(args, "-listen", target.addr)...)
	target.process.Dir, target.process.Stdout, target.process.Stderr = root, target.log, target.log
	target.process.Env = append(os.Environ(), readDSNEnv+"=")
	if err := target.process.Start(); err != nil {
		t.Fatal(err)
	}
	go func() { target.exited <- target.process.Wait() }()
	t.Cleanup(func() { _ = target.process.Process.Kill() })
	for deadline := time.Now().Add(30 * time.Second); ; time.Sleep(30 * time.Millisecond) {
		conn, err := net.Dial("tcp4", target.addr)
		if err == nil {
			conn.Close()
			return target
		}
		select {
		case exit := <-target.exited:
			t.Fatalf("the target ended before serving: %v\n%s", exit, target.log)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("the target did not begin serving: %v", err)
		}
	}
}

func (target stoppableTarget) signalStop(t *testing.T) {
	t.Helper()
	if err := target.process.Process.Signal(syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
}

func (target stoppableTarget) requireCleanExit(t *testing.T) {
	t.Helper()
	select {
	case err := <-target.exited:
		if err != nil {
			t.Fatalf("the target did not end cleanly: %v\n%s", err, target.log)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("the target did not end")
	}
}

// SIGTERM reaches the real binaries while a submit is half received: new
// connections are refused, the accepted submit still completes, and the process
// ends cleanly.
func TestSIGTERMFinishesTheAcceptedSubmitBeforeExit(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot send SIGTERM to another process")
	}
	for _, tags := range []string{"", "tei_order_only"} {
		t.Run("tags="+tags, func(t *testing.T) {
			t.Parallel()
			target := startStoppableTarget(t, tags, "-application", "order_entry",
				"-baseline-id", "B", "-baseline-revision", testBaselineRevision, "-target-revision", testTargetRevision)
			conn, err := net.Dial("tcp4", target.addr)
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
			const body = `{"loginId":"legacy-order-editor","credential":"editor-secret","from":"2026-09-18T08:30:00Z","row":0}`
			// "Expect" makes the server answer 100 once the handler reads the body,
			// so the submit is known to be in progress before the signal.
			if _, err := fmt.Fprintf(conn, "POST /scenario/submit HTTP/1.1\r\nHost: %s\r\nContent-Type: application/json\r\nContent-Length: %d\r\nExpect: 100-continue\r\n\r\n", target.addr, len(body)); err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewReader(conn)
			if line, err := reader.ReadString('\n'); err != nil || !strings.Contains(line, " 100 ") {
				t.Fatalf("the submit did not start: %q %v", line, err)
			}
			if _, err := reader.ReadString('\n'); err != nil {
				t.Fatal(err)
			}

			target.signalStop(t)
			for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(10 * time.Millisecond) {
				extra, err := net.Dial("tcp4", target.addr)
				if err != nil {
					break
				}
				extra.Close()
				if time.Now().After(deadline) {
					t.Fatal("the stopping target still accepts connections")
				}
			}
			if _, err := io.WriteString(conn, body); err != nil {
				t.Fatal(err)
			}
			res, err := http.ReadResponse(reader, nil)
			if err != nil {
				t.Fatalf("the accepted submit got no answer: %v", err)
			}
			defer res.Body.Close()
			answer, err := io.ReadAll(res.Body)
			if err != nil || res.StatusCode != http.StatusOK || !strings.Contains(string(answer), `"stage": "completed"`) {
				t.Fatalf("the accepted submit did not complete: %d %s %v", res.StatusCode, answer, err)
			}
			target.requireCleanExit(t)
		})
	}
}

// The login edge and the repair-only binary take the same signal.
func TestSIGTERMEndsTheOtherEntriesCleanly(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows cannot send SIGTERM to another process")
	}
	public, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	config := declaredUpdateStartupConfig{OperationID: "o", ActionID: "a", CSRFKey: browserRandom(), Links: map[string]string{"s": "u"}}
	config.Session.HeaderName, config.Session.ProviderID, config.Session.ClientID = "X-Test-Session", "test", "browser"
	config.Session.Issuer, config.Session.KeyID = "https://idp.example/realms/test", "key"
	config.Session.PublicKey = base64.RawURLEncoding.EncodeToString(public)
	raw, err := json.Marshal(config)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	for name, entry := range map[string]struct {
		tags string
		args []string
	}{
		"oidc-browser": {"", []string{"oidc-browser", "-declared-update-config", path, "-origin", "https://app.example", "-app", "http://127.0.0.1:8082"}},
		"repair only": {"tei_repair_only", []string{"-application", "repair_intake",
			"-baseline-id", "B", "-baseline-revision", testBaselineRevision, "-target-revision", testTargetRevision}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			target := startStoppableTarget(t, entry.tags, entry.args...)
			// Any answer shows that it serves, and so that it listens for the signal.
			client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
			res, err := client.Get("http://" + target.addr + "/healthz")
			if err != nil {
				t.Fatal(err)
			}
			res.Body.Close()
			target.signalStop(t)
			target.requireCleanExit(t)
		})
	}
}
