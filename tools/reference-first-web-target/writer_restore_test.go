//go:build !tei_order_only && !tei_repair_only

package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A real selective restore recreates the table without replaying account
// change events. The independent revision store is a separate PG instance.
func restoreFixtureImage(t *testing.T, load bool, db, name string) {
	t.Helper()
	key := "TEI_WITNESS_FIXTURE"
	if db == "directory" {
		key = "TEI_DIRECTORY"
	}
	filename := "/tmp/" + name
	args := []string{"exec", os.Getenv(key), "pg_dump", "-Fc", "-U", "postgres", "-d", db, "-f", filename}
	if db == "directory" {
		args = append(args, "-t", "public.directory_account")
	}
	if load {
		args = []string{"exec", os.Getenv(key), "pg_restore", "-1", "--clean", "--if-exists", "-U", "postgres", "-d", db, filename}
	}
	if err := exec.CommandContext(t.Context(), "docker", args...).Run(); err != nil {
		t.Fatalf("snapshot %s restore=%t failed", name, load)
	}
}

func (p *writerProbe) testRestore(t *testing.T, reject func(string)) {
	const subject = "00000000-0000-4000-8000-000000000101"
	const row = "select generation,enabled from directory_account where subject='" + subject + "'"
	const clock = "select generation,revision from directory_clock"
	const last = "select generation,revision from revisions order by generation desc limit 1"
	witness := func() string { return fixtureSQL(t, "TEI_WITNESS_FIXTURE", "witness", last) }
	old := directorySQL(t, clock)
	prior := directorySQL(t, row)
	count := onlineCount(t, "TEI_IDENTITY_FIXTURE")
	if count < 9 || old != witness() || !strings.HasSuffix(prior, "|t") {
		t.Fatal("missing enabled baseline")
	}
	snapshotDirectory(t, false, "beforeBoth")
	restoreFixtureImage(t, false, "directory", "account")
	restoreFixtureImage(t, false, "witness", "prior")
	if directorySQL(t, "update directory_account set enabled=false where subject='"+subject+"'") != "UPDATE 1" {
		t.Fatal("missing disable")
	}
	current := directorySQL(t, clock)
	disabled := directorySQL(t, row)
	if current == old || current != witness() || !strings.HasSuffix(disabled, "|f") {
		t.Fatal("uncommitted disable")
	}
	snapshotDirectory(t, false, "afterBoth")
	restoreFixtureImage(t, false, "witness", "latest")
	// Neither the clock nor the revision DB changed during the partial restore.
	restoreFixtureImage(t, true, "directory", "account")
	if directorySQL(t, row) != prior || directorySQL(t, clock) != current || witness() != current {
		t.Fatal("partial restore not isolated")
	}
	sealMatch := func(subject string) bool {
		var query string
		if subject == "" {
			query = "select encode(seal_state(to_jsonb(c)),'hex') from directory_clock c"
		} else {
			query = "select encode(seal_state(to_jsonb(a)),'hex') from directory_account a where subject='" + subject + "'"
		}
		latest := fixtureSQL(t, "TEI_IDENTITY_FIXTURE", "identity", fmt.Sprintf("select encode(seal,'hex') from writer_seal where subject='%s' order by generation desc limit 1", subject))
		if len(latest) != 64 {
			t.Fatal("missing independent seal")
		}
		return directorySQL(t, query) == latest
	}
	if !sealMatch("") || sealMatch(subject) {
		t.Fatal("expected isolated account mismatch")
	}
	t.Logf("partial restore: account=%s, clock and witness=%s, only account seal differs", prior, strings.Split(current, "|")[0])
	p.rejectStale(t, "disable", reject)
	// Restore both databases to the same old revision while all browser
	// sessions in the next group have made zero requests since listing.
	snapshotDirectory(t, true, "beforeBoth")
	restoreFixtureImage(t, true, "witness", "prior")
	if directorySQL(t, row) != prior || directorySQL(t, clock) != old || witness() != old || sealMatch("") || sealMatch(subject) {
		t.Fatal("joint rollback not reproduced")
	}
	if _, ok := p.authorities.primary.begin(t.Context(), os.Getenv("TEI_OIDC_ISSUER")); ok {
		t.Fatal("joint rollback allowed login start")
	}
	t.Logf("joint restore: clock and witness=%s, identity seals remain at %s, login start refused", strings.Split(old, "|")[0], strings.Split(current, "|")[0])
	p.rejectStale(t, "combined", reject)
	restoreFixtureImage(t, true, "witness", "latest")
	snapshotDirectory(t, true, "afterBoth")
	if directorySQL(t, row) != disabled || directorySQL(t, clock) != current || witness() != current || !sealMatch("") || !sealMatch(subject) {
		t.Fatal("recovery did not restore disabled state")
	}
	if directorySQL(t, "update directory_account set enabled=true where subject='"+subject+"'") != "UPDATE 1" || directorySQL(t, clock) == current || directorySQL(t, clock) != witness() || !sealMatch("") || !sealMatch(subject) {
		t.Fatal("missing new activation")
	}
	reject("enable")
	p.rejectStale(t, "dormant", reject)
	if onlineCount(t, "TEI_IDENTITY_FIXTURE") != count {
		t.Fatal("old login rows disappeared")
	}
	t.Logf("restored disabled state then re-enabled; retained %d online sessions", count)
}
