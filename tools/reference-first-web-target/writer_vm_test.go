//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"tei/tools/reference-first-web-target/vmfence"
)

// Only the Linux guest test supplies this hook.
var syncGuestClock func(int64) error

type vmConfig struct {
	ExtendedProof                                bool
	Upstream, PrivateChannel                     string
	OnlyEdge                                     bool
	Silent                                       bool
	Channel                                      string
	Config                                       declaredUpdateStartupConfig
	Origin, App, Peer                            string
	Identity, Directory, Standby, Witness, Proof string
}
type vmState struct {
	First, Second, Pair, Direct int
	Arrivals                    int
	Sample                      uint64
	Boot                        string
	PID                         uint32
	Generation                  int64
	Ticket, Lost                uint64
	Refused                     int
	Calls                       int
}

// Run only in the disposable initramfs. Keep exact issuer and app URLs.
func TestWriterVMGuest(t *testing.T) {
	if os.Getenv("TEI_GUEST") != "1" || os.Getpid() != 1 || syncGuestClock == nil {
		t.Skip("QEMU guest only")
	}
	var c vmConfig
	f, err := os.Open("/config")
	if err != nil || json.NewDecoder(f).Decode(&c) != nil {
		t.Fatal("guest config")
	}
	f.Close()
	addresses := []string{c.Config.Session.Issuer, c.App, "http://127.0.0.1:" + c.Peer, c.Identity, c.Directory, c.Standby, c.Witness}
	if c.Upstream != "" {
		addresses = []string{c.Identity, c.Witness, c.Standby, c.Proof}
	}
	if c.Upstream == "" && c.Silent && !c.OnlyEdge {
		addresses = append(addresses, c.Proof)
	}
	for _, addr := range addresses {
		u, err := url.Parse(addr)
		if err != nil || u.Hostname() != "127.0.0.1" {
			t.Fatal("fixture endpoint")
		}
		l, err := net.Listen("tcp4", u.Host)
		if err != nil {
			t.Fatal("fixture relay")
		}
		go func() {
			for {
				in, e := l.Accept()
				if e != nil {
					return
				}
				go func() {
					defer in.Close()
					out, e := net.DialTimeout("tcp4", "10.0.2.2:"+u.Port(), 3*time.Second)
					if e != nil {
						return
					}
					defer out.Close()
					go func() { io.Copy(out, in); out.(*net.TCPConn).CloseWrite() }()
					io.Copy(in, out)
				}()
			}
		}()
	}
	a := &writerAuthority{new(writerContinuity), c.Identity, c.Directory, c.Standby, c.Witness, c.Proof, 0}
	// Twelve guests share the CPU during a single nested FDW read.
	// Keep the parent deadline and never retry a failed observation.
	if c.ExtendedProof {
		a.proofTimeout = 12 * time.Second
	}
	w := a.continuity
	boot, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	state := vmState{Boot: strings.TrimSpace(string(boot))}
	var handler http.Handler
	if c.Upstream != "" {
		target, e := url.Parse(c.Upstream)
		if e != nil {
			t.Fatal("upstream")
		}
		proxy := writerGateProxy(target)
		rewrite := proxy.Rewrite
		proxy.Rewrite = func(r *httputil.ProxyRequest) {
			rewrite(r)
			r.Out.Header.Set("Fixture-Channel", c.PrivateChannel)
		}
		handler = proxy
	} else {
		var e error
		handler, e = newAuthorityBrowser(c.Config, c.Origin, c.App, c.Peer, true, &identityObserver{
			authority: func(pair, direct int) {
				w.mu.Lock()
				state.Pair, state.Direct = pair, direct
				if pair == 200 && direct == 401 {
					state.Refused++
				}
				w.mu.Unlock()
			},
			retired: func(bool) {}, checked: func(a, b int) {
				w.mu.Lock()
				state.First, state.Second = a, b
				w.mu.Unlock()
			},
		}, a)
		if e != nil {
			t.Fatal("guest browser")
		}
	}
	inner := handler
	handler = http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		w.mu.Lock()
		state.Calls++
		w.mu.Unlock()
		inner.ServeHTTP(rw, r)
	})
	if c.Silent && !c.OnlyEdge {
		handler = guardWriterVM(handler, a, c.Config.Session.Issuer)
	}
	go http.ListenAndServe(":8091", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if c.Channel == "" || r.Header.Get("Fixture-Channel") != c.Channel {
			rw.WriteHeader(403)
			return
		}
		if r.Method == "POST" {
			http.DefaultTransport.(*http.Transport).CloseIdleConnections()
			w.close()
		}
		if r.Method == "PUT" {
			now, err := strconv.ParseInt(r.Header.Get("Fixture-Time"), 10, 64)
			if err != nil || syncGuestClock(now) != nil {
				rw.WriteHeader(500)
				return
			}
		}
		w.mu.Lock()
		defer w.mu.Unlock()
		state.PID = 0
		if w.conn != nil {
			state.PID = w.conn.PgConn().PID()
		}
		state.Generation, state.Ticket, state.Lost = w.generation, w.serial, w.lost
		json.NewEncoder(rw).Encode(state)
		if c.Silent {
			state.Sample++
		}
	}))
	t.Fatal(http.ListenAndServe(":8090", http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if c.Channel == "" || r.Header.Get("Fixture-Channel") != c.Channel {
			rw.WriteHeader(403)
			return
		}
		r.Header.Del("Fixture-Channel")
		w.mu.Lock()
		state.Arrivals++
		w.mu.Unlock()
		handler.ServeHTTP(rw, r)
	})))
}

type vmProbe struct {
	edge                  *vmProbe
	port                  string
	silent                bool
	gate                  vmfence.Gate
	next                  http.Handler
	control, dir, channel string
	before                vmState
}

func (v *vmProbe) read(method string) (vmState, bool) {
	var s vmState
	r, _ := http.NewRequest(method, v.control, nil)
	r.Header.Set("Fixture-Channel", v.channel)
	if method == "PUT" {
		r.Header.Set("Fixture-Time", strconv.FormatInt(time.Now().UnixNano(), 10))
	}
	timeout := 5 * time.Second
	// A control GET is a single observation. Do not replay it on timeout:
	// sampling advances the guest counter used to prove memory rollback.
	if method == "GET" && os.Getenv("TEI_LEDGER_VM") == "1" {
		timeout = 30 * time.Second
	}
	client := http.Client{Timeout: timeout, Transport: &http.Transport{DisableKeepAlives: true}}
	res, e := client.Do(r)
	if e != nil {
		return s, false
	}
	defer res.Body.Close()
	return s, json.NewDecoder(res.Body).Decode(&s) == nil && s.Boot != ""
}
func (v *vmProbe) state(t *testing.T, method string) vmState {
	t.Helper()
	s, ok := v.read(method)
	if !ok {
		t.Fatal("guest state unavailable")
	}
	return s
}
func (v *vmProbe) monitor(t *testing.T, action string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "python3", "testdata/vm-monitor.py", v.dir, action)
	if cmd.Run() != nil {
		t.Fatalf("VM %s failed", action)
	}
}
func (v *vmProbe) save(t *testing.T) {
	if !v.silent {
		v.gate.Fence()
	}
	if v.edge != nil {
		v.edge.save(t)
	}
	v.before = v.state(t, "GET")
	if v.edge != nil {
		if v.before.Boot == v.edge.before.Boot || v.before.Calls < 9 || v.before.PID != 0 {
			t.Fatal("expected independent gate guest")
		}
		t.Log("dual: distinct guest boot IDs, independent QMP snapshots")
	} else if v.before.PID == 0 || v.before.Ticket < 9 {
		t.Fatal("missing live listener")
	}
	v.monitor(t, "savevm")
	if v.silent {
		v.before.Sample++
		if v.state(t, "GET") != v.before {
			t.Fatal("snapshot sample did not advance")
		}
	}
}
func (v *vmProbe) restore(t *testing.T) {
	if v.silent {
		if v.state(t, "GET").Sample <= v.before.Sample {
			t.Fatal("guest sample did not advance")
		}
	} else if changed := v.state(t, "POST"); changed.PID != 0 || changed.Lost <= v.before.Lost {
		t.Fatal("expected changed guest memory")
	}
	v.monitor(t, "loadvm")
	got := v.state(t, "GET")
	if got != v.before {
		t.Fatal("guest memory not restored")
	}
	if v.edge != nil {
		t.Logf("QEMU gate loadvm: same gate boot, arrivals=%d calls=%d", got.Arrivals, got.Calls)
		return
	}
	t.Logf("QEMU loadvm: same boot, restored listener PID=%d generation=%d ticket=%d lost=%d calls=%d", got.PID, got.Generation, got.Ticket, got.Lost, got.Calls)
}
func (v *vmProbe) reopen(t *testing.T) {
	if v.silent {
		// No admission event. Repeat the same unannounced rollback, now with
		// healthy external records, before even the dormant clients are tested.
		v.restore(t)
		return
	}
	if v.state(t, "GET") != v.before {
		t.Fatal("closed gate forwarded traffic")
	}
	if v.state(t, "POST").PID != 0 {
		t.Fatal("listener reset failed")
	}
	// Restore wall time independently of authorization. Keep the original
	// JWT validation and never treat clock sync as evidence of revocation.
	if v.state(t, "PUT").Boot != v.before.Boot {
		t.Fatal("guest clock recovery failed")
	}
	t.Log("restored guest: idle transports closed, wall clock synchronized, same boot")
	v.gate.Admit(v.next)
}

func startVM(t *testing.T, c vmConfig) *vmProbe {
	if os.Getenv("TEI_DUAL_VM") != "1" {
		return startWriterGuest(t, c)
	}
	c.OnlyEdge = true
	edge := startWriterGuest(t, c)
	gateConfig := vmConfig{Identity: c.Identity, Standby: c.Standby, Witness: c.Witness, Proof: c.Proof, Upstream: "http://10.0.2.2:" + edge.port, PrivateChannel: edge.channel}
	gateConfig.Config.Session.Issuer = c.Config.Session.Issuer
	gate := startWriterGuest(t, gateConfig)
	gate.edge = edge
	edge.state(t, "PUT")
	return gate
}
func startWriterGuest(t *testing.T, c vmConfig) *vmProbe {
	t.Helper()
	port := func() string {
		l, e := net.Listen("tcp4", "127.0.0.1:0")
		if e != nil {
			t.Fatal(e)
		}
		defer l.Close()
		return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	}
	edge, control := port(), port()
	v := &vmProbe{dir: t.TempDir(), control: "http://127.0.0.1:" + control}
	v.port = edge
	v.silent = os.Getenv("TEI_SILENT_VM") == "1"
	c.Silent = v.silent
	c.ExtendedProof = os.Getenv("TEI_SENTINEL_VM") == "1"
	c.Channel = browserRandom()
	v.channel = c.Channel
	raw, e := json.Marshal(c)
	if e != nil {
		t.Fatal("serialize fixture")
	}
	exe, e := os.Executable()
	if e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command("bash", "testdata/vm-guest.sh", v.dir, exe, edge, control)
	cmd.Stdin = bytes.NewReader(raw)
	cmd.Stderr = os.Stderr
	if cmd.Start() != nil {
		t.Fatal("start guest")
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	t.Cleanup(func() {
		// Report only status codes, never guest logs, cookies or credentials.
		if t.Failed() && c.Upstream == "" {
			if s, ok := v.read("GET"); ok {
				t.Logf("last guest checks: first=%d second=%d pair=%d direct=%d", s.First, s.Second, s.Pair, s.Direct)
			}
		}
		// Stop via the private monitor first, including when QEMU has a launcher.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = exec.CommandContext(ctx, "python3", "testdata/vm-monitor.py", v.dir, "quit").Run()
		select {
		case <-done:
		case <-ctx.Done():
			cmd.Process.Kill()
			<-done
		}
	})
	for i := 0; ; i++ {
		if _, ok := v.read("GET"); ok {
			break
		}
		select {
		case err := <-done:
			done <- err
			t.Fatalf("guest exited %v", err)
		case <-time.After(time.Second):
		}
		if i > 80 {
			t.Fatal("guest boot timeout")
		}
	}
	// TCG boot time can also diverge from the external issuer.
	v.state(t, "PUT")
	target, _ := url.Parse("http://127.0.0.1:" + edge)
	v.next = &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
		r.SetURL(target)
		r.Out.Host = r.In.Host
		r.Out.Header.Set("Fixture-Channel", v.channel)
	},
		ModifyResponse: func(r *http.Response) error {
			if r.Request.URL.Path == "/callback" && r.StatusCode != 303 {
				t.Logf("guest login callback status=%d", r.StatusCode)
			}
			return nil
		},
		Transport: &http.Transport{DisableKeepAlives: true}}
	if !v.silent {
		v.gate.Admit(v.next)
	}
	return v
}

func (v *vmProbe) assertBlocked(t *testing.T, phase string, before, after vmState) {
	t.Helper()
	if after.Arrivals-before.Arrivals != 3 || after.Sample-before.Sample != 1 {
		t.Fatalf("%s: missing live gate probes", phase)
	}
	before.Sample = after.Sample
	before.Arrivals = after.Arrivals
	if before != after {
		t.Fatalf("%s: request crossed restored gate", phase)
	}
	t.Logf("silent %s: 3 requests reached guest gate, 0 forwarded to OIDC edge", phase)
}

// Test-only maintenance after all old-client assertions. No admission,
// cookie purge, or session replacement. A real interactive login follows.
func (v *vmProbe) refreshTransport(t *testing.T) {
	if v.edge != nil {
		v.edge.refreshTransport(t)
	}
	if v.state(t, "POST").PID != 0 || v.state(t, "PUT").Boot != v.before.Boot {
		t.Fatal("transport refresh failed")
	}
	t.Log("silent: only after dormant refusals, refreshed idle connections and guest wall time")
}

// A restored network can still be unavailable after the database has recovered.
// Use a separate, cookie-free public GET. Never retry a browser submission.
// No callback transaction exists, so 401 proves the generation read succeeded.
// No private maintenance command, epoch notification or session is involved.
func (v *vmProbe) ready(t *testing.T, origin string) {
	t.Helper()
	before := v.state(t, "GET")
	client := &http.Client{Timeout: 6 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	stable, unavailable := 0, 0
	for i := 0; i < 24 && stable < 3; i++ {
		r, e := client.Get(origin + "/callback")
		if e != nil {
			// Only anonymous readiness probes may retry transport failures.
			stable = 0
			unavailable++
			time.Sleep(500 * time.Millisecond)
			continue
		}
		r.Body.Close()
		switch r.StatusCode {
		case 401:
			stable++
		case 503:
			stable = 0
			unavailable++
			time.Sleep(500 * time.Millisecond)
		default:
			t.Fatalf("guest readiness HTTP %d", r.StatusCode)
		}
	}
	after := v.state(t, "GET")
	if stable < 3 || after.Calls != before.Calls || after.PID != before.PID || after.Ticket != before.Ticket {
		t.Fatal("guest generation reader not ready")
	}
	t.Logf("silent: primary current, guest public checks without cookies: %d unavailable, then 3 stable; no admission or refresh", unavailable)
}

func TestWriterGateConfiguration(t *testing.T) {
	t.Setenv("TEI_WRITER_IDENTITY_DSN", "unused")
	t.Setenv("TEI_WRITER_WITNESS_DSN", "independent")
	t.Setenv("TEI_WRITER_PEER_DSN", "standby")
	t.Setenv("TEI_WRITER_PROOF_DSN", "proof")
	for _, addr := range []string{"http://127.0.0.1:8082", "http://127.0.0.1:8090/path", "http://localhost:8081", "https://example.invalid", ""} {
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		err := runWriterGate(ctx, []string{"--issuer", "https://issuer.invalid/realm", "--upstream", addr})
		cancel()
		if err == nil || !strings.Contains(err.Error(), "distinct private loopback tunnel") {
			t.Fatal("expected fixed private tunnel validation")
		}
	}
}

// Exercise only the anonymous login start, before any browser or save.
// A cold TCG guest may need several seconds to establish its first DB link.
func (v *vmProbe) checkStartup(t *testing.T, origin string) {
	t.Helper()
	v.ready(t, origin)
	client := http.Client{Timeout: 45 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for i := 0; i < 5; i++ {
		r, e := client.Get(origin + "/")
		if e != nil {
			t.Fatal("no private login response")
		}
		r.Body.Close()
		gate, edge := v.state(t, "GET"), v.edge.state(t, "GET")
		t.Logf("dual anonymous login start HTTP=%d gate forwarded=%d edge arrivals=%d listener=%d", r.StatusCode, gate.Calls, edge.Arrivals, edge.PID)
		if r.StatusCode == 302 && len(r.Cookies()) == 1 && r.Cookies()[0].Name == "tei_login" && edge.PID != 0 {
			v.edge.state(t, "PUT")
			v.state(t, "PUT")
			return
		}
		if r.StatusCode != 503 {
			break
		}
		time.Sleep(time.Second)
	}
	t.Fatal("two guests not ready for interactive login")
}
