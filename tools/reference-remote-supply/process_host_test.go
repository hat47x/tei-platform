package remotesupply

import (
	"context"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	supplyHostReady = "TEI_TEST_SUPPLY_HOST_READY"
	supplyHostToken = "TEI_TEST_SUPPLY_HOST_TOKEN"
)

// startSupplyProcess runs the reference supplier with its own listener,
// memory and credential. The readiness file carries only the bound address.
func startSupplyProcess(t *testing.T, token string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	cmd := exec.Command(exe, "-test.run=^TestSupplyProcessHost$")
	cmd.Env = append(os.Environ(), supplyHostReady+"="+ready, supplyHostToken+"="+token)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start supplier host: %v", err)
	}
	exited := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(exited)
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		<-exited
	})
	timeout := time.NewTimer(10 * time.Second)
	defer timeout.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-exited:
			t.Fatalf("supplier host exited before readiness: %v", waitErr)
		case <-timeout.C:
			t.Fatal("supplier host did not become ready")
		case <-tick.C:
			body, err := os.ReadFile(ready)
			if os.IsNotExist(err) {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			u, err := url.Parse(string(body))
			if err != nil || u.Hostname() != "127.0.0.1" || u.Scheme != "http" || u.Port() == "" {
				t.Fatal("supplier host published an invalid address")
			}
			return u.String()
		}
	}
}

func TestSupplyProcessHost(t *testing.T) {
	ready := os.Getenv(supplyHostReady)
	if ready == "" {
		t.Skip("supplier child process only")
	}
	token := os.Getenv(supplyHostToken)
	if token == "" {
		t.Fatal("missing supplier credential")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	if err := os.WriteFile(ready+".tmp", []byte("http://"+listener.Addr().String()), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(ready+".tmp", ready); err != nil {
		t.Fatal(err)
	}
	supplier := NewServer(token, Inventory{"A-100": {Available: 2, ShipOn: "2026-12-18"}})
	host := &http.Server{Handler: supplier.Handler(), ReadHeaderTimeout: 5 * time.Second}
	t.Fatal(host.Serve(listener))
}

// The project adapter reads the published operation, sends the inquiry, then
// reads the same observed lookup bytes as its local answer contract. The host
// owns its inventory and acceptance records in a different address space.
func TestRemoteProviderAcrossProcessBoundary(t *testing.T) {
	const token = "fixture-process-supplier"
	address := startSupplyProcess(t, token)
	request := supplyInquiry{InquiryID: "PROCESS-1", ItemCode: "A-100", RequestedQuantity: 3}
	want := supplyAnswer{ItemCode: "A-100", AvailableQuantity: 2, ShipOn: "2026-12-18"}
	answer, err := remoteRealization(t, address, token)(context.Background(), request)
	if err != nil || answer != want {
		t.Fatalf("remote answer = %+v, err = %v; want %+v", answer, err, want)
	}
	if answer, err := remoteRealization(t, address, "fixture-other-party")(context.Background(), request); err == nil || !strings.Contains(err.Error(), "status 401") || answer != (supplyAnswer{}) {
		t.Fatal("adapter yielded an answer without the supplier credential")
	}
}
