//go:build !tei_order_only && !tei_repair_only

package main

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func snapshotDirectory(t *testing.T, restore bool, name string) {
	t.Helper()
	args := []string{"exec", os.Getenv("TEI_DIRECTORY"), "pg_dump", "-Fc", "-U", "postgres", "-d", "directory", "-f", "/tmp/" + name}
	if restore {
		args = []string{"exec", os.Getenv("TEI_DIRECTORY"), "pg_restore", "-1", "--clean", "--if-exists", "-U", "postgres", "-d", "directory", "/tmp/" + name}
	}
	if err := exec.CommandContext(t.Context(), "docker", args...).Run(); err != nil {
		t.Fatalf("directory snapshot %s restore=%t: %v", name, restore, err)
	}
}

func directorySQL(t *testing.T, q string) string {
	t.Helper()
	return fixtureSQL(t, "TEI_DIRECTORY", "directory", q)
}

func (p *writerProbe) rewind(t *testing.T, phase string, reject func(string)) {
	const state = `select c.generation,c.revision,a.enabled from directory_clock c join directory_account a using(issuer) where a.subject='00000000-0000-4000-8000-000000000101'`
	initial := directorySQL(t, state)
	if !strings.HasSuffix(initial, "|t") {
		t.Fatal("expected enabled editor")
	}
	snapshotDirectory(t, false, "prior")
	if directorySQL(t, `update directory_account set enabled=false where subject='00000000-0000-4000-8000-000000000101'`) != "UPDATE 1" {
		t.Fatal("disable failed")
	}
	disabled := directorySQL(t, state)
	if !strings.HasSuffix(disabled, "|f") {
		t.Fatal("disable missing")
	}
	snapshotDirectory(t, false, "current")
	snapshotDirectory(t, true, "prior")
	if directorySQL(t, state) != initial {
		t.Fatal("rollback not reproduced")
	}
	issuer := os.Getenv("TEI_OIDC_ISSUER")
	if _, ok := p.authorities.primary.begin(t.Context(), issuer); ok {
		t.Fatal("rolled back clock allowed login")
	}
	var version string
	if !authorityRead(t.Context(), p.authorities.primary.witness, `select generation::text||'|'||revision::text from revisions where issuer=$1 order by generation desc limit 1`, &version, issuer) || version+"|f" != disabled {
		t.Fatal("independent marker missing")
	}
	t.Logf("%s: enabled directory restored to generation %s, disabled commit independently retained at %s", phase, strings.Split(initial, "|")[0], strings.Split(disabled, "|")[0])
	p.rejectStale(t, phase, reject)
	snapshotDirectory(t, true, "current")
	if directorySQL(t, state) != disabled {
		t.Fatal("current snapshot not recovered")
	}
	if directorySQL(t, `update directory_account set enabled=true where subject='00000000-0000-4000-8000-000000000101'`) != "UPDATE 1" {
		t.Fatal("enable failed")
	}
}

func (p *writerProbe) rejectStale(t *testing.T, phase string, reject func(string)) {
	if p.vm != nil {
		var edge vmState
		if p.vm.edge != nil {
			edge = p.vm.edge.state(t, "GET")
		}
		before := p.vm.state(t, "GET")
		reject(phase)
		after := p.vm.state(t, "GET")
		if p.vm.silent {
			p.vm.assertBlocked(t, phase, before, after)
			if p.vm.edge != nil {
				edge.Sample++
				if p.vm.edge.state(t, "GET") != edge {
					t.Fatal("request reached separate edge")
				}
				t.Logf("dual %s: independent edge arrivals unchanged", phase)
			}
		} else if phase == "logout" {
			if after.Refused-before.Refused != 3 {
				t.Fatal("expected guest authority refusals")
			}
		} else if after != before {
			t.Fatal("prior handle reached restored guest")
		}
		return
	}
	before := p.directoryRefusal.Load()
	reject(phase)
	if p.directoryRefusal.Load()-before != 3 {
		t.Fatalf("%s: missing independent refusals", phase)
	}
	t.Logf("%s: both Keycloak nodes allowed 3/3; authority denied 3/3", phase)
}

func (p *writerProbe) testRollback(t *testing.T, reject func(string)) {
	standbyAt(t, false)
	p.rewind(t, "logout", reject)
}

func (p *writerProbe) testSplit(t *testing.T, reject func(string)) {
	const peer = "TEI_STANDBY"
	const old = "TEI_IDENTITY_FIXTURE"
	standbyAt(t, false)
	count := onlineCount(t, old)
	if count < 9 || count != onlineCount(t, peer) {
		t.Fatal("missing sessions before promotion")
	}
	if fixtureSQL(t, peer, "identity", "select pg_promote(true,30)") != "t" {
		t.Fatal("promotion failed")
	}
	// Simulate a revocation on the newly promoted member only.
	if fixtureSQL(t, peer, "identity", `update user_entity set enabled=false where id='00000000-0000-4000-8000-000000000101'`) != "UPDATE 1" {
		t.Fatal("new primary disable failed")
	}
	for _, id := range []string{old, peer} {
		if fixtureSQL(t, id, "identity", "select not pg_is_in_recovery() and current_setting('transaction_read_only')='off'") != "t" {
			t.Fatal("expected two writable primaries")
		}
	}
	if onlineCount(t, old) != count || onlineCount(t, peer) != 0 {
		t.Fatal("split not reproduced")
	}
	t.Logf("simultaneous writers: old eligible sessions=%d, new=0", count)
	p.rejectStale(t, "disable", reject)
	p.rewind(t, "combined", reject)
	id := os.Getenv(peer)
	label, err := exec.CommandContext(t.Context(), "docker", "inspect", "-f", `{{index .Config.Labels "tei.writer-db"}}`, id).Output()
	if err != nil || string(label) != "identity-peer\n" {
		t.Fatal("unexpected peer")
	}
	if err := exec.CommandContext(t.Context(), "docker", "stop", id).Run(); err != nil {
		t.Fatal("failed to isolate fork")
	}
	// Trusted recovery: account explicitly re-enabled and surviving member
	// re-admitted. Old session rows intentionally remain for the dormant probes.
	q := `update directory_clock set generation=generation+1, admitted_at=generation+1,retired=true`
	if directorySQL(t, q) != "UPDATE 1" {
		t.Fatal("admission failed")
	}
	reject("enable")
	p.rejectStale(t, "dormant", reject)
	if onlineCount(t, old) != count {
		t.Fatal("unexpected session cleanup")
	}
	t.Logf("peer stopped, new admission; old online rows retained=%d", count)
}

func TestSingleWriterOrder(t *testing.T) {
	primary := memberObservation{reachable: true, online: true, origin: "a:1"}
	standby := memberObservation{reachable: true, standby: true}
	other := memberObservation{reachable: true, origin: "b:2"}
	for i, tc := range []struct {
		a, b memberObservation
		want int
	}{
		{primary, standby, 200}, {primary, other, 401}, {primary, primary, 401}, {standby, standby, 503},
	} {
		for _, reverse := range []bool{false, true} {
			if reverse {
				tc.a, tc.b = tc.b, tc.a
			}
			if _, status := singleWriter(tc.a, tc.b); status != tc.want {
				t.Fatalf("case %d reverse=%v: %d", i, reverse, status)
			}
		}
	}
}
