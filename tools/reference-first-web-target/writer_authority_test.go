//go:build !tei_order_only && !tei_repair_only

package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

type authorityFixture struct {
	primary *writerAuthority
	standby string
}

func takeAuthorityFixture(t *testing.T) *authorityFixture {
	if os.Getenv("TEI_STANDBY") == "" {
		return nil
	}
	primary, err := configuredAuthority(os.Getenv("TEI_LIVE_MERGE") == "1")
	if err != nil || os.Getenv("TEI_PERSISTENT") != "1" || os.Getenv("TEI_REPLAY_DSN") == "" {
		t.Fatal("missing primary or standby configuration")
	}
	// Never pause recovery or change directory state outside this run's isolated network.
	var network string
	for _, key := range []string{"TEI_IDENTITY_FIXTURE", "TEI_STANDBY", "TEI_DIRECTORY", "TEI_WITNESS_FIXTURE"} {
		id := os.Getenv(key)
		if !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(id) {
			t.Fatal("invalid fixture ID")
		}
		raw, err := exec.CommandContext(t.Context(), "docker", "inspect", "-f", `{{range $name, $_ := .NetworkSettings.Networks}}{{$name}}{{end}}`, id).Output()
		name := strings.TrimSpace(string(raw))
		if err != nil || !regexp.MustCompile("^tei-idp-[a-f0-9]{16}$").MatchString(name) || network != "" && name != network {
			t.Fatal("unexpected authority fixture network")
		}
		network = name
	}
	f := &authorityFixture{primary, os.Getenv("TEI_REPLAY_DSN")}
	for _, k := range []string{"TEI_WRITER_IDENTITY_DSN", "TEI_WRITER_DIRECTORY_DSN", "TEI_REPLAY_DSN", "TEI_WRITER_PEER_DSN", "TEI_WRITER_WITNESS_DSN", "TEI_WRITER_PROOF_DSN"} {
		t.Setenv(k, "")
	}
	return f
}

func fixtureSQL(t *testing.T, key, db, q string) string {
	t.Helper()
	id := os.Getenv(key)
	if !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(id) {
		t.Fatal("invalid SQL fixture")
	}
	out, err := exec.CommandContext(t.Context(), "docker", "exec", id, "psql", "-XAt", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", db, "-c", q).Output()
	if err != nil {
		t.Fatalf("%s observation failed", key)
	}
	return strings.TrimSpace(string(out))
}

func onlineCount(t *testing.T, node string) int {
	n, err := strconv.Atoi(fixtureSQL(t, node, "identity", `select count(*) from writer_online where realm='writer' and subject='00000000-0000-4000-8000-000000000101'`))
	if err != nil {
		t.Fatal("missing identity count")
	}
	return n
}

func standbyAt(t *testing.T, paused bool) {
	q := "select pg_get_wal_replay_pause_state()='paused'"
	if !paused {
		lsn := fixtureSQL(t, "TEI_IDENTITY_FIXTURE", "identity", "select pg_current_wal_lsn()")
		q = fmt.Sprintf("select pg_is_in_recovery() and pg_last_wal_replay_lsn()>='%s'", lsn)
	}
	for i := 0; i < 60; i++ {
		if fixtureSQL(t, "TEI_STANDBY", "identity", q) == "t" {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
	t.Fatal("standby state timeout")
}

func (p *writerProbe) delayedReplay(t *testing.T, reject func(string)) {
	standbyAt(t, false)
	fixtureSQL(t, "TEI_STANDBY", "identity", "select pg_wal_replay_pause()")
	resumed := false
	defer func() {
		if !resumed {
			fixtureSQL(t, "TEI_STANDBY", "identity", "select pg_wal_replay_resume()")
		}
	}()
	standbyAt(t, true)
	count := onlineCount(t, "TEI_STANDBY")
	if count < 3 || onlineCount(t, "TEI_IDENTITY_FIXTURE") != count {
		t.Fatal("missing editor sessions before lag")
	}
	// The replica is reachable by the reader and still has active rows.
	var rows int
	replica := *p.authorities.primary
	replica.identity = p.authorities.standby
	if !authorityRead(t.Context(), replica.identity, "select count(*) from public.writer_online where pg_is_in_recovery()", &rows) || rows < count {
		t.Fatal("standby reader missing")
	}
	probe := browserSession{generation: 1, loginID: "unissued"}
	probe.principal.Subject = os.Getenv("TEI_OIDC_EDITOR_SUB")
	probe.principal.Issuer = os.Getenv("TEI_OIDC_ISSUER")
	if p.authorities.primary.verify(t.Context(), probe) != 401 || replica.verify(t.Context(), probe) != 503 {
		t.Fatal("replay endpoint did not fail closed")
	}
	t.Log("reader sees online rows on standby; same verifier refuses standby with 503")
	before := p.directRefusal.Load()
	p.changeAccount(t, "logout")
	reject("logout")
	if p.directRefusal.Load()-before != 3 || onlineCount(t, "TEI_STANDBY") != count || onlineCount(t, "TEI_IDENTITY_FIXTURE") != 0 {
		t.Fatal("expected three direct refusals under replay lag")
	}
	t.Logf("paused WAL: standby still permits %d editor sessions, primary 0; direct check denied 3/3", count)
	fixtureSQL(t, "TEI_STANDBY", "identity", "select pg_wal_replay_resume()")
	resumed = true
	standbyAt(t, false)
	if onlineCount(t, "TEI_STANDBY") != 0 {
		t.Fatal("standby failed to converge")
	}
	t.Log("standby caught up: editor sessions 0")
}

func (p *writerProbe) directoryOnly(t *testing.T, reject func(string)) {
	count := onlineCount(t, "TEI_IDENTITY_FIXTURE")
	if count < 6 {
		t.Fatal("missing active and dormant sessions")
	}
	generation := func(active bool) int64 {
		raw := fixtureSQL(t, "TEI_DIRECTORY", "directory", fmt.Sprintf("select generation from directory_account where subject='00000000-0000-4000-8000-000000000101' and enabled=%t", active))
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 1 {
			t.Fatal("missing account generation")
		}
		return n
	}
	previous := generation(true)
	for _, phase := range []string{"disable", "enable"} {
		enabled := phase == "enable"
		change := fixtureSQL(t, "TEI_DIRECTORY", "directory", fmt.Sprintf(`update directory_account set enabled=%t where subject='00000000-0000-4000-8000-000000000101' and enabled<>%t`, enabled, enabled))
		if change != "UPDATE 1" {
			t.Fatal("directory transition failed")
		}
		next := generation(enabled)
		if next <= previous {
			t.Fatal("directory generation did not advance")
		}
		t.Logf("directory SQL %s enabled=%t generation=%d -> %d", phase, enabled, previous, next)
		previous = next
		before := p.directoryRefusal.Load()
		reject(phase)
		if enabled {
			reject("dormant")
		}
		if p.directoryRefusal.Load()-before != 3 {
			t.Fatal("expected three refusals despite two live Keycloak decisions")
		}
		assertIdentityFixture(t, "directory "+phase, true, count)
		t.Logf("directory %s only: both peers allowed 3/3, direct check denied 3/3; Keycloak enabled with %d sessions", phase, count)
	}
}

func TestWriterAuthorityRequired(t *testing.T) {
	t.Setenv("TEI_WRITER_PEER_DSN", "peer")
	t.Setenv("TEI_WRITER_WITNESS_DSN", "witness")
	t.Setenv("TEI_WRITER_IDENTITY_DSN", "identity")
	t.Setenv("TEI_WRITER_DIRECTORY_DSN", "directory")
	if _, err := configuredAuthority(false); err == nil {
		t.Fatal("missing cluster gate")
	}
	a, err := configuredAuthority(true)
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range []string{"", " ", "identity"} {
		t.Setenv("TEI_WRITER_DIRECTORY_DSN", invalid)
		if _, err := configuredAuthority(true); err == nil {
			t.Fatal("invalid directory config")
		}
	}
	s := browserSession{generation: 1}
	s.principal.Subject = "editor"
	if a.verify(t.Context(), s) != 401 {
		t.Fatal("missing signed sid")
	}
	s.loginID = "unissued"
	s.generation = 0
	if a.verify(t.Context(), s) != 401 {
		t.Fatal("missing generation")
	}
	s.generation = 1
	// Syntactically invalid connection strings never reach the network.
	if a.verify(t.Context(), s) != 503 {
		t.Fatal("unavailable identity database")
	}
	if _, ok := a.begin(t.Context(), "issuer"); ok {
		t.Fatal("unavailable directory")
	}
}
