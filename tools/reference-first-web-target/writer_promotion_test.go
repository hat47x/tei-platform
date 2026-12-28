//go:build !tei_order_only && !tei_repair_only

package main

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"testing"
	"time"
)

// Disposable two-member PostgreSQL fixture. Only a confirmed exit of
// the labelled primary authorizes the watcher to promote its standby.
func promoteOnExit(t *testing.T) {
	t.Helper()
	old, next := os.Getenv("TEI_IDENTITY_FIXTURE"), os.Getenv("TEI_STANDBY")
	label, err := exec.CommandContext(t.Context(), "docker", "inspect", "-f", `{{index .Config.Labels "tei.writer-db"}}`, old).Output()
	if err != nil || string(label) != "identity-fixture\n" || old == next {
		t.Fatal("unexpected primary")
	}
	watcher := exec.CommandContext(t.Context(), "bash", "-ec", `
 test "$(docker wait "$1")" = 0
 docker exec "$2" psql -XAt -v ON_ERROR_STOP=1 -U postgres -d identity -c 'select pg_promote(true,30)' | grep -qx t
 `, "promote", old, next)
	if err := watcher.Start(); err != nil {
		t.Fatal(err)
	}
	// Give docker wait time to subscribe before the --rm fixture exits.
	time.Sleep(time.Second)
	if err := exec.CommandContext(t.Context(), "docker", "stop", old).Run(); err != nil {
		t.Fatal("primary stop failed")
	}
	if err := watcher.Wait(); err != nil {
		t.Fatal("automatic promotion failed")
	}
}

func (p *writerProbe) promoteStale(t *testing.T, reject func(string)) {
	const replica = "TEI_STANDBY"
	const primary = "TEI_IDENTITY_FIXTURE"
	const originSQL = "select current_setting('cluster_name')||':'||left(pg_walfile_name(pg_current_wal_insert_lsn()),8) where not pg_is_in_recovery() and not current_setting('transaction_read_only')::boolean"
	origin := func(key string) string {
		id := fixtureSQL(t, key, "identity", originSQL)
		if !regexp.MustCompile("^[a-f0-9]{32}:[0-9A-F]{8}$").MatchString(id) {
			t.Fatal("missing writable member")
		}
		return id
	}
	old := origin(primary)
	epoch, err := strconv.Atoi(fixtureSQL(t, "TEI_DIRECTORY", "directory", "select generation from directory_clock"))
	if err != nil || epoch <= 0 {
		t.Fatal("missing original generation")
	}
	standbyAt(t, false)
	// Pausing replay alone would still allow promotion to replay received WAL.
	fixtureSQL(t, replica, "identity", "alter system set primary_conninfo=''")
	fixtureSQL(t, replica, "identity", "select pg_reload_conf()")
	for i := 0; i < 40; i++ {
		if fixtureSQL(t, replica, "identity", "select current_setting('primary_conninfo')='' and not exists(select from pg_stat_wal_receiver)") == "t" {
			break
		}
		if i == 39 {
			t.Fatal("WAL receiver still connected")
		}
		time.Sleep(250 * time.Millisecond)
	}
	count := onlineCount(t, replica)
	if count < 6 || onlineCount(t, primary) != count {
		t.Fatal("expected active and dormant sessions")
	}
	p.changeAccount(t, "logout")
	if onlineCount(t, primary) != 0 || onlineCount(t, replica) != count {
		t.Fatal("expected missing revocation")
	}
	t.Logf("before automatic promotion: primary online=0 disconnected standby online=%d", count)
	promoteOnExit(t)
	next := origin(replica)
	if old[:32] == next[:32] || old[33:] == next[33:] || onlineCount(t, replica) != count {
		t.Fatal("expected stale new primary")
	}
	t.Logf("automatic promotion: writable=true timeline %s -> %s, still online=%d", old[33:], next[33:], count)
	// Let JDBC discard connections to the stopped fixture.
	time.Sleep(3 * time.Second)
	before := p.directoryRefusal.Load()
	reject("disable")
	if p.directoryRefusal.Load()-before != 3 {
		t.Fatal("expected three stale positive IdP decisions before admission")
	}
	t.Log("unapproved primary: Keycloak allowed 3/3, edge denied 3/3")
	// Simulate trusted recovery approval outside the lost WAL history.
	// Leave all stale rows in place to isolate the admission generation.
	q := fmt.Sprintf(`update directory_clock set retired=true,identity_origin='%s',generation=generation+1,admitted_at=generation+1
 where identity_origin='%s' and generation=%d returning admitted_at`, next, old, epoch)
	if fixtureSQL(t, "TEI_DIRECTORY", "directory", q) != fmt.Sprintf("%d\nUPDATE 1", epoch+1) {
		t.Fatal("unexpected admission transition")
	}
	before = p.directoryRefusal.Load()
	reject("enable")
	reject("dormant")
	if p.directoryRefusal.Load()-before != 3 || onlineCount(t, replica) != count {
		t.Fatal("stale dormant sessions not isolated")
	}
	t.Logf("approved generation %d: dormant Keycloak allowed 3/3, edge denied 3/3, online=%d", epoch+1, count)
}
