package remotesupply

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"tei/internal/composition"
)

const (
	supplyHostReady = "TEI_TEST_SUPPLY_HOST_READY"
	supplyHostToken = "TEI_TEST_SUPPLY_HOST_TOKEN"
)

// startSupplyProcess runs the reference supplier with its own listener,
// memory and credential. The readiness line carries only the bound address.
func startSupplyProcess(t *testing.T, token string) string {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestSupplyProcessHost$")
	cmd.Env = append(os.Environ(), supplyHostReady+"=1", supplyHostToken+"="+token)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start supplier host: %v", err)
	}
	line := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stdout)
		scanner.Scan()
		line <- scanner.Text()
	}()
	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
	})
	timeout := time.NewTimer(15 * time.Second)
	defer timeout.Stop()
	select {
	case address := <-line:
		u, err := url.Parse(address)
		if err != nil || u.Hostname() != "127.0.0.1" || u.Scheme != "http" || u.Port() == "" {
			t.Fatal("supplier host did not publish a valid address")
		}
		return u.String()
	case <-timeout.C:
		t.Fatal("supplier host did not become ready")
		return ""
	}
}

func TestSupplyProcessHost(t *testing.T) {
	if os.Getenv(supplyHostReady) != "1" {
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
	supplier := NewServer(token, Inventory{"A-100": {Available: 2, ShipOn: "2026-12-18"}})
	host := &http.Server{Handler: supplier.Handler(), ReadHeaderTimeout: 5 * time.Second}
	if _, err := fmt.Fprintln(os.Stdout, "http://"+listener.Addr().String()); err != nil {
		t.Fatal(err)
	}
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
	ctx := context.Background()
	registry := composition.NewRegistry()
	contract := supplyContract()
	const providerID = "separate-supplier"
	const scope = "process-test"
	if _, err := registry.Apply(0, []composition.Provider{{ID: providerID, Scope: scope, Offers: contract}}, nil); err != nil {
		t.Fatal(err)
	}
	selected, err := registry.Select(providerID, scope)
	if err != nil {
		t.Fatal(err)
	}
	binding := composition.Binding{
		ContractID: contract.ID, ContractVersion: contract.Version, ProviderID: providerID,
		ArtifactDigest: "sha256:" + strings.Repeat("a", 64), Generation: 1,
	}
	service, err := composition.NewService(ctx, registry, selected, binding,
		func(composition.Binding) error { return nil }, remoteRealization(t, address, token), composition.Lifecycle{
			Prepare: func(context.Context, *composition.Scope) error { return nil },
			Ready:   func(context.Context, composition.Binding) error { return nil },
		})
	if err != nil {
		t.Fatal(err)
	}
	answer, used, err := service.Invoke(ctx, request)
	if used != binding {
		t.Fatalf("provider binding = %+v, want %+v", used, binding)
	}
	if err != nil || answer != want {
		t.Fatalf("remote answer = %+v, err = %v; want %+v", answer, err, want)
	}
	if answer, err := remoteRealization(t, address, "fixture-other-party")(context.Background(), request); err == nil || !strings.Contains(err.Error(), "status 401") || answer != (supplyAnswer{}) {
		t.Fatal("adapter yielded an answer without the supplier credential")
	}
}
