//go:build !tei_order_only && !tei_repair_only

package main

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// A real selective restore recreates the table without replaying account
// change events. The independent revision store is a separate PG instance.
func restoreFixtureImage(t *testing.T, load bool, db, name string) {
	t.Helper()
	key := "TEI_WITNESS_FIXTURE"
	if db == "guard" {
		key = "TEI_SURVIVOR_FIXTURE"
	}
	if db == "fence" {
		key = "TEI_FENCE_FIXTURE"
	}
	if db == "proof" {
		key = "TEI_PROOF_FIXTURE"
	}
	if db == "directory" {
		key = "TEI_DIRECTORY"
	}
	if db == "identity" {
		key = "TEI_IDENTITY_FIXTURE"
	}
	if (db == "custodian" && os.Getenv("TEI_CUSTODIAN_VM") == "1") || (db == "scribe" && os.Getenv("TEI_SCRIBE_VM") == "1") || (db == "recorder" && os.Getenv("TEI_RECORDER_VM") == "1") || (db == "attestor" && os.Getenv("TEI_ATTESTOR_VM") == "1") || (db == "sentinel" && os.Getenv("TEI_SENTINEL_VM") == "1") || (db == "keeper" && os.Getenv("TEI_KEEPER_VM") == "1") || (db == "watcher" && os.Getenv("TEI_WATCHER_VM") == "1") || (db == "receipt" && os.Getenv("TEI_RECEIPT_VM") == "1") || (db == "history" && os.Getenv("TEI_HISTORY_VM") == "1") || (db == "volume" && os.Getenv("TEI_VOLUME_VM") == "1") || (db == "issuer" && os.Getenv("TEI_ISSUER_VM") == "1") || (db == "witness" && os.Getenv("TEI_MEMORY_VM") == "1") || (db == "fence" && os.Getenv("TEI_SURVIVOR_VM") == "1") {
		dir := os.Getenv("TEI_MEMORY_DIR")
		if db == "fence" {
			dir = os.Getenv("TEI_FENCE_DIR")
		}
		if db == "issuer" {
			dir = os.Getenv("TEI_ISSUER_DIR")
		}
		if db == "volume" {
			dir = os.Getenv("TEI_VOLUME_DIR")
		}
		if db == "custodian" {
			dir = os.Getenv("TEI_CUSTODIAN_DIR")
		}
		if db == "scribe" {
			dir = os.Getenv("TEI_SCRIBE_DIR")
		}
		if db == "recorder" {
			dir = os.Getenv("TEI_RECORDER_DIR")
		}
		if db == "attestor" {
			dir = os.Getenv("TEI_ATTESTOR_DIR")
		}
		if db == "sentinel" {
			dir = os.Getenv("TEI_SENTINEL_DIR")
		}
		if db == "keeper" {
			dir = os.Getenv("TEI_KEEPER_DIR")
		}
		if db == "watcher" {
			dir = os.Getenv("TEI_WATCHER_DIR")
		}
		if db == "receipt" {
			dir = os.Getenv("TEI_RECEIPT_DIR")
		}
		if db == "history" {
			dir = os.Getenv("TEI_HISTORY_DIR")
		}
		tag := "before"
		if name == "latest" {
			tag = "latest"
		} else if name != "prior" {
			t.Fatal("unknown memory image")
		}
		action := "savevm"
		if load {
			action = "loadvm"
		}
		if err := exec.CommandContext(t.Context(), "python3", "testdata/vm-monitor.py", dir, action, tag).Run(); err != nil {
			if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 124 {
				t.Fatalf("%s %s %s timed out awaiting snapshot response; not replayed", db, action, tag)
			}
			t.Fatalf("%s %s %s failed", db, action, tag)
		}
		t.Logf("%s QEMU %s %s", db, action, tag)
		return
	}
	database := db
	if db == "notary" {
		key = "TEI_NOTARY_FIXTURE"
		database = "issuer"
	}
	if db == "anchor" {
		key = "TEI_ANCHOR_FIXTURE_DB"
		database = "issuer"
	}
	if db == "ledger" {
		key = "TEI_LEDGER_FIXTURE"
		database = "issuer"
	}
	if db == "register" {
		key = "TEI_REGISTER_FIXTURE"
		database = "issuer"
	}
	if db == "frontier" {
		key = "TEI_FRONTIER_FIXTURE"
		database = "issuer"
	}
	if db == "watermark" {
		key = "TEI_WATERMARK_FIXTURE"
		database = "issuer"
	}
	if db == "summit" {
		key = "TEI_SUMMIT_FIXTURE"
		database = "issuer"
	}
	if db == "tip" {
		key = "TEI_TIP_FIXTURE"
		database = "issuer"
	}
	joint := db == "summit" || db == "tip" || db == "watermark" || db == "frontier" || db == "register" || db == "ledger" || db == "anchor" || db == "notary" || db == "guard" || db == "fence" || db == "proof" || db == "witness" && os.Getenv("TEI_JOINT_VM") == "1"
	if joint || (db == "identity" && os.Getenv("TEI_PHYSICAL_VM") == "1") {
		if joint {
			switch name {
			case "prior":
				name = "sealsBefore"
			case "latest":
				name = "sealsAfter"
			default:
				t.Fatal("unknown witness image")
			}
		}
		action := ""
		switch {
		case !load && name == "sealsBefore":
			action = "save"
		case !load && name == "sealsAfter":
			return // keep the stopped latest directory on rewind
		case load && name == "sealsBefore":
			action = "rewind"
			if !joint && os.Getenv("TEI_TOTAL_VM") != "1" && os.Getenv("TEI_OUTSIDE_VM") != "1" {
				t.Cleanup(func() { _ = exec.Command("bash", "testdata/writer-physical.sh", "resume").Run() })
			}
		case load && name == "sealsAfter":
			action = "recover"
		default:
			t.Fatal("unknown physical phase")
		}
		const probe = "select system_identifier::text||'|'||pg_postmaster_start_time()::text from pg_control_system()"
		before := strings.Split(fixtureSQL(t, key, database, probe), "|")
		cmd := exec.CommandContext(t.Context(), "bash", "testdata/writer-physical.sh", action)
		cmd.Args = append(cmd.Args, db)
		if err := cmd.Run(); err != nil {
			t.Fatalf("physical %s failed: %v", action, err)
		}
		after := strings.Split(fixtureSQL(t, key, database, probe), "|")
		if joint && action == "save" {
			if len(before) != 2 || strings.Join(before, "|") != strings.Join(after, "|") {
				t.Fatal("witness backup changed process")
			}
			t.Logf("%s save: verified full pg_basebackup of admitted running postmaster", db)
			return
		}
		if len(before) != 2 || len(after) != 2 || before[0] != after[0] || before[1] == after[1] {
			t.Fatal("expected restarted original cluster")
		}
		if joint {
			t.Logf("%s %s: complete PGDATA, same system identifier, new postmaster", db, action)
			return
		}
		t.Logf("physical %s: complete PGDATA, same system identifier, new postmaster", action)
		return
	}
	filename := "/tmp/" + name
	args := []string{"exec", os.Getenv(key), "pg_dump", "-Fc", "-U", "postgres", "-d", db, "-f", filename}
	if db == "witness" {
		args = append(args, "-t", "public.revisions")
	}
	if db == "directory" {
		args = append(args, "-t", "public.directory_account")
	}
	if db == "identity" {
		args = append(args, "-t", "public.writer_seal")
		if os.Getenv("TEI_DUAL_VM") == "1" {
			args = append(args, "-t", "public.writer_incarnation")
		}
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
	silent := p.vm != nil && p.vm.silent
	anchor := func() string {
		return fixtureSQL(t, "TEI_IDENTITY_FIXTURE", "identity", "select generation,incarnation from writer_incarnation")
	}
	dual := silent && p.vm.edge != nil
	numbers := func() string {
		return fixtureSQL(t, "TEI_IDENTITY_FIXTURE", "identity", "select cut_number,last_value from writer_incarnation cross join writer_cut_number")
	}
	physical := os.Getenv("TEI_PHYSICAL_VM") == "1"
	checkpoint := func() string {
		return fixtureSQL(t, "TEI_WITNESS_FIXTURE", "witness", "select cut_number,incarnation from writer_checkpoint")
	}
	joint := os.Getenv("TEI_JOINT_VM") == "1"
	boot := func() string {
		return fixtureSQL(t, "TEI_WITNESS_FIXTURE", "witness", "select boot,boot=current_setting('cluster_name'),started=pg_postmaster_start_time() from writer_boot")
	}
	memory := os.Getenv("TEI_MEMORY_VM") == "1"
	control := func() string {
		return fixtureSQL(t, "TEI_WITNESS_FIXTURE", "witness", "select pid,backend_start,pg_postmaster_start_time(),application_name from controller_state")
	}
	peerCut := func() string {
		return fixtureSQL(t, "TEI_STANDBY", "identity", "select cut_number,incarnation from writer_incarnation where pg_is_in_recovery()")
	}
	external := os.Getenv("TEI_OUTSIDE_VM") == "1"
	proof := func() string {
		return fixtureSQL(t, "TEI_PROOF_FIXTURE", "proof", "select cut_number,incarnation from writer_checkpoint")
	}
	restoreGuard := os.Getenv("TEI_GUARD_VM") == "1"
	guardSQL := func(q string) string { return fixtureSQL(t, "TEI_SURVIVOR_FIXTURE", "guard", q) }
	channel := os.Getenv("TEI_CHANNEL_VM") == "1"
	historyVM := os.Getenv("TEI_HISTORY_VM") == "1"
	watermarkVM := os.Getenv("TEI_WATERMARK_VM") == "1"
	watermarkSQL := func(q string) string { return fixtureSQL(t, "TEI_WATERMARK_FIXTURE", "issuer", q) }
	summitVM := os.Getenv("TEI_SUMMIT_VM") == "1"
	summitSQL := func(q string) string { return fixtureSQL(t, "TEI_SUMMIT_FIXTURE", "issuer", q) }
	tipVM := os.Getenv("TEI_TIP_VM") == "1"
	tipSQL := func(q string) string { return fixtureSQL(t, "TEI_TIP_FIXTURE", "issuer", q) }
	custodianVM := os.Getenv("TEI_CUSTODIAN_VM") == "1"
	custodianSQL := func(q string) string { return fixtureSQL(t, "TEI_CUSTODIAN_FIXTURE", "issuer", q) }
	var custodianBoot string
	scribeVM := os.Getenv("TEI_SCRIBE_VM") == "1"
	scribeSQL := func(q string) string { return fixtureSQL(t, "TEI_SCRIBE_FIXTURE", "issuer", q) }
	var scribeBoot string
	recorderVM := os.Getenv("TEI_RECORDER_VM") == "1"
	recorderSQL := func(q string) string { return fixtureSQL(t, "TEI_RECORDER_FIXTURE", "issuer", q) }
	var recorderBoot string
	attestorVM := os.Getenv("TEI_ATTESTOR_VM") == "1"
	attestorSQL := func(q string) string { return fixtureSQL(t, "TEI_ATTESTOR_FIXTURE", "issuer", q) }
	var attestorBoot string
	frontierVM := os.Getenv("TEI_FRONTIER_VM") == "1"
	frontierSQL := func(q string) string { return fixtureSQL(t, "TEI_FRONTIER_FIXTURE", "issuer", q) }
	sentinelVM := os.Getenv("TEI_SENTINEL_VM") == "1"
	sentinelSQL := func(q string) string { return fixtureSQL(t, "TEI_SENTINEL_FIXTURE", "issuer", q) }
	var sentinelBoot string
	registerVM := os.Getenv("TEI_REGISTER_VM") == "1"
	registerSQL := func(q string) string { return fixtureSQL(t, "TEI_REGISTER_FIXTURE", "issuer", q) }
	keeperVM := os.Getenv("TEI_KEEPER_VM") == "1"
	keeperSQL := func(q string) string { return fixtureSQL(t, "TEI_KEEPER_FIXTURE", "issuer", q) }
	var keeperBoot string
	ledgerVM := os.Getenv("TEI_LEDGER_VM") == "1"
	ledgerSQL := func(q string) string { return fixtureSQL(t, "TEI_LEDGER_FIXTURE", "issuer", q) }
	watcherVM := os.Getenv("TEI_WATCHER_VM") == "1"
	watcherSQL := func(q string) string { return fixtureSQL(t, "TEI_WATCHER_FIXTURE", "issuer", q) }
	var watcherBoot string
	anchorDBVM := os.Getenv("TEI_ANCHOR_DB_VM") == "1"
	anchorSQL := func(q string) string { return fixtureSQL(t, "TEI_ANCHOR_FIXTURE_DB", "issuer", q) }
	receiptVM := os.Getenv("TEI_RECEIPT_VM") == "1"
	receiptSQL := func(q string) string { return fixtureSQL(t, "TEI_RECEIPT_FIXTURE", "issuer", q) }
	const rawRow = "select row_to_json(c) from writer_checkpoint c"
	var receiptBoot, latestRow, latestDigest string
	notaryVM := os.Getenv("TEI_NOTARY_VM") == "1"
	notarySQL := func(q string) string { return fixtureSQL(t, "TEI_NOTARY_FIXTURE", "issuer", q) }
	independent := os.Getenv("TEI_INDEPENDENT_VM") == "1" && !historyVM
	notaryCut := func() string {
		return fixtureSQL(t, "TEI_NOTARY_FIXTURE", "issuer", "select cut_number,incarnation from writer_checkpoint")
	}
	const verdicts = "select matches_channel_cut(c),matches_issuer_cut(c),matches_live_cut(c),matches_history_cut(c),retained(c),matches_notary_cut(c) from writer_checkpoint c"
	var historyBoot string
	archiveID := os.Getenv("TEI_GUARD_ARCHIVE")
	checkMode := "--check"
	if notaryVM {
		checkMode = "--verify"
	}
	switch {
	// Nested modes inherit earlier flags. Select the witness outside the entire restore set.
	case custodianVM:
		archiveID = os.Getenv("TEI_JOURNAL_FIXTURE")
	case summitVM:
		archiveID = os.Getenv("TEI_SUMMIT_ARCHIVE")
	case scribeVM:
		archiveID = os.Getenv("TEI_SUMMIT_FIXTURE")
	case tipVM:
		archiveID = os.Getenv("TEI_TIP_ARCHIVE")
	case recorderVM:
		archiveID = os.Getenv("TEI_TIP_FIXTURE")
	case watermarkVM:
		archiveID = os.Getenv("TEI_WATERMARK_ARCHIVE")
	case attestorVM:
		archiveID = os.Getenv("TEI_WATERMARK_FIXTURE")
	case frontierVM:
		archiveID = os.Getenv("TEI_FRONTIER_ARCHIVE")
	case sentinelVM:
		archiveID = os.Getenv("TEI_FRONTIER_FIXTURE")
	case registerVM:
		archiveID = os.Getenv("TEI_REGISTER_ARCHIVE")
	case keeperVM:
		archiveID = os.Getenv("TEI_REGISTER_FIXTURE")
	case ledgerVM:
		archiveID = os.Getenv("TEI_LEDGER_ARCHIVE")
	case watcherVM:
		archiveID = os.Getenv("TEI_LEDGER_FIXTURE")
	case anchorDBVM:
		archiveID = os.Getenv("TEI_ANCHOR_ARCHIVE")
	case receiptVM:
		archiveID = os.Getenv("TEI_ANCHOR_FIXTURE_DB")
	case notaryVM:
		archiveID = os.Getenv("TEI_NOTARY_ARCHIVE")
	}
	identity := func() string {
		b, err := exec.CommandContext(t.Context(), "docker", "inspect", "-f", "{{.State.Pid}} {{.State.StartedAt}} {{.RestartCount}}", archiveID).Output()
		if err != nil || len(b) == 0 {
			t.Fatal("missing live writer")
		}
		return string(b)
	}
	matches := func(cut, sum string) bool {
		if custodianVM || (scribeVM && !summitVM) || (recorderVM && !tipVM) || (attestorVM && !watermarkVM) || (sentinelVM && !frontierVM) || (keeperVM && !registerVM) || (watcherVM && !ledgerVM) || (receiptVM && !anchorDBVM) {
			key := "TEI_ANCHOR_FIXTURE_DB"
			if custodianVM {
				key = "TEI_JOURNAL_FIXTURE"
			} else if scribeVM {
				key = "TEI_SUMMIT_FIXTURE"
			} else if recorderVM {
				key = "TEI_TIP_FIXTURE"
			} else if attestorVM {
				key = "TEI_WATERMARK_FIXTURE"
			} else if sentinelVM {
				key = "TEI_FRONTIER_FIXTURE"
			} else if keeperVM {
				key = "TEI_REGISTER_FIXTURE"
			} else if watcherVM {
				key = "TEI_LEDGER_FIXTURE"
			}
			return latestRow != "" && latestDigest == sum &&
				fixtureSQL(t, key, "issuer", "select cut_number,incarnation,row_to_json(c) from writer_checkpoint c") == cut+"|"+latestRow
		}
		scope := guardSQL("select cut_scope(issuer) from writer_checkpoint")
		cmd := exec.CommandContext(t.Context(), "docker", "exec", "-i", "-u", "postgres", archiveID, "/usr/local/bin/tei-retain", checkMode)
		cmd.Stdin = strings.NewReader(fmt.Sprintf("%s\t%s\t%s\n", scope, strings.Split(cut, "|")[0], sum))
		return cmd.Run() == nil
	}
	var liveWriter string
	if independent || notaryVM {
		liveWriter = identity()
	}
	var applicationBefore string
	survivor := os.Getenv("TEI_SURVIVOR_VM") == "1"
	guard := func() string {
		return fixtureSQL(t, "TEI_SURVIVOR_FIXTURE", "guard", "select cut_number,incarnation from application_cut")
	}
	var process, postmaster string
	restoreFence := os.Getenv("TEI_OUTBOARD_VM") == "1"
	fenceSQL := func(q string) string { return fixtureSQL(t, "TEI_FENCE_FIXTURE", "fence", q) }
	issuerVM := os.Getenv("TEI_ISSUER_VM") == "1"
	volumeVM := os.Getenv("TEI_VOLUME_VM") == "1"
	archiveVM := volumeVM && independent
	archiveFault := func(action string) {
		t.Helper()
		scope := guardSQL("select cut_scope(issuer) from writer_checkpoint")
		if !archiveVM || !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(scope) || identity() != liveWriter {
			t.Fatal("invalid archive fixture")
		}
		cmd := exec.CommandContext(t.Context(), "docker", "exec", "-u", "postgres", archiveID, "sh", "-ec", `
case "$1" in
gap) mv "/retention/$2-1" /tmp/first ;;
repair) mv /tmp/first "/retention/$2-1" ;;
selective)
  # Start from the complete latest set, then withdraw only the revocation.
  diff -r /tmp/before /retention
  cp -a /tmp/latest/. /retention/
  diff -r /tmp/latest /retention
  set -- /retention/"$2"-*
  n=$#
  test "$n" -gt 1
  mv "${1%-*}-$n" /tmp/withdrawn
  diff -r /tmp/before /retention ;;
*) exit 2 ;;
esac`, "sh", action, scope)
		if cmd.Run() != nil {
			t.Fatalf("archive fault %s failed", action)
		}
	}
	archiveMatch := "select matches_live_cut(c) from writer_checkpoint c"
	if archiveVM {
		archiveMatch = "select matches_archive_cut(c) from writer_checkpoint c"
	}
	var volumeBoot, issuerBoot, channelBoot string
	observeChannel := func(cut string, admitted bool) {
		t.Helper()
		if !channel {
			return
		}
		if issuerVM {
			issued := sampleLauncher(t, cut, true, "issuer")
			if issuerBoot == "" {
				issuerBoot = issued
			}
			if issuerBoot != issued || issuerBoot == channelBoot ||
				fixtureSQL(t, "TEI_ISSUER_FIXTURE", "issuer", "select cut_number,incarnation from live_application_cut") != cut ||
				guardSQL("select matches_issuer_cut(c) from writer_checkpoint c") != "t" {
				t.Fatal("issuer memory, files or socket did not follow the image")
			}
		}
		sample := sampleLauncher(t, cut, true, "guard")
		if channelBoot == "" {
			channelBoot = sample
		}
		if volumeVM {
			current := sampleLauncher(t, cut, true, "volume")
			if volumeBoot == "" {
				volumeBoot = current
			}
			boot := strings.Split(current, "/")[0]
			if current != volumeBoot || boot == strings.Split(issuerBoot, "/")[0] || boot == strings.Split(channelBoot, "/")[0] ||
				fixtureSQL(t, "TEI_VOLUME_FIXTURE", "issuer", "select cut_number,incarnation from live_application_cut") != cut ||
				guardSQL("select matches_live_cut(c) from writer_checkpoint c") != "t" {
				t.Fatal("volume memory, files or socket did not follow the image")
			}
			if historyVM {
				stamp := sampleLauncher(t, cut, true, "history")
				if historyBoot == "" {
					historyBoot = stamp
				}
				for _, other := range []string{volumeBoot, issuerBoot, channelBoot} {
					if strings.Split(stamp, "/")[0] == strings.Split(other, "/")[0] {
						t.Fatal("history guest is not distinct")
					}
				}
				if stamp != historyBoot || fixtureSQL(t, "TEI_HISTORY_FIXTURE", "issuer", "select cut_number,incarnation from live_application_cut") != cut {
					t.Fatal("history memory, ordered receipts and socket did not follow image")
				}
				if receiptVM {
					id := sampleLauncher(t, cut, true, "receipt")
					if receiptBoot == "" {
						receiptBoot = id
					}
					for _, other := range []string{historyBoot, volumeBoot, issuerBoot, channelBoot} {
						if strings.Split(id, "/")[0] == strings.Split(other, "/")[0] {
							t.Fatal("receipt guest is not distinct")
						}
					}
					if anchorDBVM {
						if watcherVM {
							stamp := sampleLauncher(t, cut, true, "watcher")
							if watcherBoot == "" {
								watcherBoot = stamp
							}
							for _, other := range []string{receiptBoot, historyBoot, volumeBoot, issuerBoot, channelBoot} {
								if strings.Split(stamp, "/")[0] == strings.Split(other, "/")[0] {
									t.Fatal("anchor watcher guest is not distinct")
								}
							}
							if ledgerVM {
								if keeperVM {
									sample := sampleLauncher(t, cut, true, "keeper")
									if keeperBoot == "" {
										keeperBoot = sample
									}
									for _, other := range []string{watcherBoot, receiptBoot, historyBoot, volumeBoot, issuerBoot, channelBoot} {
										if strings.Split(sample, "/")[0] == strings.Split(other, "/")[0] {
											t.Fatal("ledger watcher guest is not distinct")
										}
									}
									if registerVM {
										if sentinelVM {
											sample := sampleLauncher(t, cut, true, "sentinel")
											if sentinelBoot == "" {
												sentinelBoot = sample
											}
											for _, other := range []string{keeperBoot, watcherBoot, receiptBoot, historyBoot, volumeBoot, issuerBoot, channelBoot} {
												if strings.Split(sample, "/")[0] == strings.Split(other, "/")[0] {
													t.Fatal("register watcher guest is not distinct")
												}
											}
											if frontierVM {
												if attestorVM {
													sample := sampleLauncher(t, cut, true, "attestor")
													if attestorBoot == "" {
														attestorBoot = sample
													}
													for _, other := range []string{sentinelBoot, keeperBoot, watcherBoot, receiptBoot, historyBoot, volumeBoot, issuerBoot, channelBoot} {
														if strings.Split(sample, "/")[0] == strings.Split(other, "/")[0] {
															t.Fatal("frontier watcher guest is not distinct")
														}
													}
													if watermarkVM {
														if recorderVM {
															stamp := sampleLauncher(t, cut, true, "recorder")
															if recorderBoot == "" {
																recorderBoot = stamp
															}
															for _, other := range []string{attestorBoot, sentinelBoot, keeperBoot, watcherBoot, receiptBoot, historyBoot, volumeBoot, issuerBoot, channelBoot} {
																if strings.Split(stamp, "/")[0] == strings.Split(other, "/")[0] {
																	t.Fatal("watermark watcher guest is not distinct")
																}
															}
															if scribeVM {
																stamp := sampleLauncher(t, cut, true, "scribe")
																if scribeBoot == "" {
																	scribeBoot = stamp
																}
																for _, other := range []string{recorderBoot, attestorBoot, sentinelBoot, keeperBoot, watcherBoot, receiptBoot, historyBoot, volumeBoot, issuerBoot, channelBoot} {
																	if strings.Split(stamp, "/")[0] == strings.Split(other, "/")[0] {
																		t.Fatal("tip watcher guest is not distinct")
																	}
																}
																if custodianVM {
																	stamp := sampleLauncher(t, cut, true, "custodian")
																	if custodianBoot == "" {
																		custodianBoot = stamp
																	}
																	for _, other := range []string{scribeBoot, recorderBoot, attestorBoot, sentinelBoot, keeperBoot, watcherBoot, receiptBoot, historyBoot, volumeBoot, issuerBoot, channelBoot} {
																		if strings.Split(stamp, "/")[0] == strings.Split(other, "/")[0] {
																			t.Fatal("summit watcher guest is not distinct")
																		}
																	}
																	if stamp != custodianBoot || custodianSQL("select cut_number,incarnation from live_application_cut") != cut || custodianSQL(rawRow) != summitSQL(rawRow) {
																		t.Fatal("summit watcher memory, socket or receipts did not follow image")
																	}
																}
																if summitVM {
																	if summitSQL(rawRow) != scribeSQL(rawRow) || summitSQL("select has_table_privilege('writer_reader','public.writer_checkpoint','SELECT')") != "f" {
																		t.Fatal("summit PGDATA or reader grants do not match restore phase")
																	}
																	if admitted && summitSQL("select cut_number,incarnation from live_application_cut") != cut {
																		t.Fatal("summit missing externally verified cut")
																	}
																}
																if stamp != scribeBoot || scribeSQL("select cut_number,incarnation from live_application_cut") != cut || scribeSQL(rawRow) != tipSQL(rawRow) {
																	t.Fatal("tip watcher memory, socket or receipts did not follow image")
																}
															}
															if tipVM {
																if tipSQL(rawRow) != recorderSQL(rawRow) || tipSQL("select has_table_privilege('writer_reader','public.writer_checkpoint','SELECT')") != "f" {
																	t.Fatal("tip PGDATA or reader grants do not match restore phase")
																}
																if admitted && tipSQL("select cut_number,incarnation from live_application_cut") != cut {
																	t.Fatal("tip missing externally verified cut")
																}
															}
															if stamp != recorderBoot || recorderSQL("select cut_number,incarnation from live_application_cut") != cut || recorderSQL(rawRow) != watermarkSQL(rawRow) {
																t.Fatal("watermark watcher memory, socket or receipts did not follow image")
															}
														}
														if watermarkSQL(rawRow) != attestorSQL(rawRow) || watermarkSQL("select has_table_privilege('writer_reader','public.writer_checkpoint','SELECT')") != "f" {
															t.Fatal("watermark PGDATA or reader grants do not match restore phase")
														}
														if admitted && watermarkSQL("select cut_number,incarnation from live_application_cut") != cut {
															t.Fatal("watermark missing externally verified cut")
														}
													}
													if sample != attestorBoot || attestorSQL("select cut_number,incarnation from live_application_cut") != cut || attestorSQL(rawRow) != frontierSQL(rawRow) {
														t.Fatal("frontier watcher memory, socket or receipts did not follow image")
													}
												}
												if frontierSQL(rawRow) != sentinelSQL(rawRow) || frontierSQL("select has_table_privilege('writer_reader','public.writer_checkpoint','SELECT')") != "f" {
													t.Fatal("frontier PGDATA or reader grants do not match restore phase")
												}
												if admitted && frontierSQL("select cut_number,incarnation from live_application_cut") != cut {
													t.Fatal("frontier missing externally verified cut")
												}
											}
											if sample != sentinelBoot || sentinelSQL("select cut_number,incarnation from live_application_cut") != cut || sentinelSQL(rawRow) != registerSQL(rawRow) {
												t.Fatal("register watcher memory, socket or receipts did not follow image")
											}
										}
										if registerSQL(rawRow) != keeperSQL(rawRow) || registerSQL("select has_table_privilege('writer_reader','public.writer_checkpoint','SELECT')") != "f" {
											t.Fatal("register PGDATA or reader grants do not match restore phase")
										}
										if admitted && registerSQL("select cut_number,incarnation from live_application_cut") != cut {
											t.Fatal("register missing externally verified cut")
										}
									}
									if sample != keeperBoot || keeperSQL("select cut_number,incarnation from live_application_cut") != cut || keeperSQL(rawRow) != ledgerSQL(rawRow) {
										t.Fatal("ledger watcher memory, socket or receipts did not follow image")
									}
								}
								if ledgerSQL(rawRow) != watcherSQL(rawRow) || ledgerSQL("select has_table_privilege('writer_reader','public.writer_checkpoint','SELECT')") != "f" {
									t.Fatal("ledger PGDATA or reader grants do not match restore phase")
								}
								if admitted && ledgerSQL("select cut_number,incarnation from live_application_cut") != cut {
									t.Fatal("latest external evidence not reflected by ledger")
								}
							}
							if stamp != watcherBoot || watcherSQL("select cut_number,incarnation from live_application_cut") != cut || watcherSQL(rawRow) != anchorSQL(rawRow) {
								t.Fatal("anchor watcher process, socket or history did not follow image")
							}
						}
						if anchorSQL(rawRow) != guardSQL(rawRow) || anchorSQL("select has_table_privilege('writer_reader','public.writer_checkpoint','SELECT')") != "f" {
							t.Fatal("independent PGDATA or reader grants do not match restore phase")
						}
						if admitted && anchorSQL("select cut_number,incarnation from live_application_cut") != cut {
							t.Fatal("latest external evidence not reflected by restored checkpoint")
						}
					}
					if id != receiptBoot || receiptSQL("select cut_number,incarnation from live_application_cut") != cut ||
						receiptSQL(rawRow) != guardSQL(rawRow) || notarySQL(rawRow) != guardSQL(rawRow) {
						t.Fatal("receipt process, socket, history or notary did not follow image")
					}
				}
				want := "t|t|t|t|t|t"
				if !admitted {
					want = "t|t|t|t|t|f"
				}
				if guardSQL(verdicts) != want || (admitted && notaryCut() != cut) {
					t.Fatal("history or independent checkpoint verdict mismatch")
				}
				t.Logf("history: channel issuer volume history files outside %s", want)
			}
			if !admitted && !archiveVM && !historyVM {
				if guardSQL("select matches_channel_cut(c),matches_issuer_cut(c),matches_live_cut(c),retained(c) from writer_checkpoint c") != "t|t|t|f" {
					t.Fatal("external receipt must independently refuse the restored cut")
				}
				t.Log("live: three restored sockets match, external receipt refuses")
			}
		}
		if sample != channelBoot || (issuerVM && strings.Split(issuerBoot, "/")[0] == strings.Split(sample, "/")[0]) || fenceSQL("select generation from channel_frontier") != strings.Split(cut, "|")[0] ||
			fenceSQL("select count(*) from channel_sink") != "0" ||
			guardSQL("select matches_channel_cut(c) from writer_checkpoint c") != "t" ||
			guardSQL("select count(*) from live_application_cut") != map[bool]string{false: "0", true: "1"}[admitted] {
			t.Fatal("guest watcher, channel or external receipt disagrees with expected phase")
		}
		t.Logf("channel: restored-side match true, published %t", admitted)
	}
	durable := func(number string) string {
		if survivor {
			return fenceSQL("select pg_read_file('/retention/'||cut_scope(issuer)||'-'||(" + number + "),0,65,true) from writer_checkpoint")
		}
		return archiveReceipt(t, "TEI_VAULT_FIXTURE", fenceSQL, number)
	}
	restoreVolume := os.Getenv("TEI_FENCE_VM") == "1"
	fence := func() string {
		return fixtureSQL(t, "TEI_FENCE_FIXTURE", "fence", "select cut_number,incarnation from protected_cut")
	}
	restoreProof := os.Getenv("TEI_ANCHOR_VM") == "1"
	proofSQL := func(q string) string { return fixtureSQL(t, "TEI_PROOF_FIXTURE", "proof", q) }
	const currentReceipt = "select pg_read_file('/retention/'||cut_scope(issuer)||'-'||cut_number,0,65,true) from writer_checkpoint"
	var digest string
	var manager string
	total := os.Getenv("TEI_TOTAL_VM") == "1"
	peerBoot := func() string {
		return fixtureSQL(t, "TEI_STANDBY", "identity", "select "+standbyBootSQL+" where pg_is_in_recovery()")
	}
	peerID := func() string {
		return fixtureSQL(t, "TEI_STANDBY", "identity", "select system_identifier from pg_control_system()")
	}
	priorBoot, rewoundBoot, systemID := "", "", ""
	if total || external {
		priorBoot = peerBoot()
		systemID = peerID()
		if priorBoot == "" || systemID == "" {
			t.Fatal("missing physical standby")
		}
	}
	var early, late string
	var baseline, retained, approved, beforeCheckpoint string
	if joint {
		approved = boot()
		beforeCheckpoint = checkpoint()
		if external {
			if proof() != beforeCheckpoint {
				t.Fatal("missing matching external baseline")
			}
			a := *p.authorities.primary
			for _, bad := range []string{"", a.witness, "postgres://127.0.0.1:1/proof?sslmode=disable"} {
				a.proof = bad
				if a.incarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) != "" {
					t.Fatal("missing or wrong external service admitted")
				}
			}
			t.Log("outside: missing, misdirected and unavailable proof refused")
		}
		if memory {
			early = control()
			if !strings.HasSuffix(early, "|approved:"+strings.Replace(beforeCheckpoint, "|", ":", 1)) || peerCut() != beforeCheckpoint {
				t.Fatal("missing pre-cut controller or standby")
			}
		}
		if !strings.HasSuffix(approved, "|t|t") || p.authorities.primary.incarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) == "" {
			t.Fatal("no admitted witness before backup")
		}
	}
	if physical {
		baseline = numbers()
	}
	var original, cut string
	if silent {
		original = anchor()
	}
	old := directorySQL(t, clock)
	prior := directorySQL(t, row)
	count := onlineCount(t, "TEI_IDENTITY_FIXTURE")
	if count < 9 || old != witness() || !strings.HasSuffix(prior, "|t") {
		t.Fatal("missing enabled baseline")
	}
	epoch := os.Getenv("TEI_EPOCH") == "1"
	if epoch {
		restoreFixtureImage(t, false, "identity", "sealsBefore")
	}
	if p.vm != nil {
		p.vm.save(t)
	}
	snapshotDirectory(t, false, "beforeBoth")
	restoreFixtureImage(t, false, "directory", "account")
	restoreFixtureImage(t, false, "witness", "prior")
	if restoreProof {
		restoreFixtureImage(t, false, "proof", "prior")
		if restoreFence {
			if survivor {
				observeChannel(beforeCheckpoint, true)
				process = processSample(t, beforeCheckpoint, true)
				postmaster = fenceSQL("select pg_postmaster_start_time()::text")
				if guard() != beforeCheckpoint || fence() != beforeCheckpoint || process == "" || postmaster == "" {
					t.Fatal("initial independent cut mismatch")
				}
			}
			restoreFixtureImage(t, false, "fence", "prior")
			if issuerVM {
				restoreFixtureImage(t, false, "issuer", "prior")
				if volumeVM {
					restoreFixtureImage(t, false, "volume", "prior")
					if historyVM {
						restoreFixtureImage(t, false, "history", "prior")
						if notaryVM {
							if receiptVM {
								restoreFixtureImage(t, false, "receipt", "prior")
							}
							restoreFixtureImage(t, false, "notary", "prior")
							if anchorDBVM {
								restoreFixtureImage(t, false, "anchor", "prior")
								if watcherVM {
									restoreFixtureImage(t, false, "watcher", "prior")
									if ledgerVM {
										restoreFixtureImage(t, false, "ledger", "prior")
										if keeperVM {
											restoreFixtureImage(t, false, "keeper", "prior")
											if registerVM {
												restoreFixtureImage(t, false, "register", "prior")
												if sentinelVM {
													restoreFixtureImage(t, false, "sentinel", "prior")
													if frontierVM {
														restoreFixtureImage(t, false, "frontier", "prior")
														if attestorVM {
															restoreFixtureImage(t, false, "attestor", "prior")
															if watermarkVM {
																restoreFixtureImage(t, false, "watermark", "prior")
																if recorderVM {
																	restoreFixtureImage(t, false, "recorder", "prior")
																	if tipVM {
																		restoreFixtureImage(t, false, "tip", "prior")
																		if scribeVM {
																			restoreFixtureImage(t, false, "scribe", "prior")
																			if summitVM {
																				restoreFixtureImage(t, false, "summit", "prior")
																				if custodianVM {
																					restoreFixtureImage(t, false, "custodian", "prior")
																				}
																			}
																		}
																	}
																}
															}
														}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
			if restoreGuard {
				applicationBefore = applicationImage(t)
				restoreFixtureImage(t, false, "guard", "prior")
			}
		}
	}
	if external {
		manager = launcherSample(t, beforeCheckpoint)
		snapshotPeer(t, "before")
	}
	if directorySQL(t, "update directory_account set enabled=false where subject='"+subject+"'") != "UPDATE 1" {
		t.Fatal("missing disable")
	}
	current := directorySQL(t, clock)
	disabled := directorySQL(t, row)
	if current == old || current != witness() || !strings.HasSuffix(disabled, "|f") {
		t.Fatal("uncommitted disable")
	}
	if silent {
		cut = anchor()
		if physical {
			retained = checkpoint()
			if memory {
				standbyAt(t, false)
				late = control()
				if !strings.HasSuffix(late, "|approved:"+strings.Replace(retained, "|", ":", 1)) || strings.Split(early, "|approved:")[0] != strings.Split(late, "|approved:")[0] || peerCut() != retained || fixtureSQL(t, "TEI_IDENTITY_FIXTURE", "identity", "select current_setting('synchronous_commit'),sync_state from pg_stat_replication") != "remote_apply|sync" {
					t.Fatal("expected synchronous disabled cut and same controller")
				}
				t.Log("memory: same controller advanced, synchronous standby applied disabled cut")
			}
			if !strings.HasSuffix(retained, "|"+strings.Split(cut, "|")[1]) {
				t.Fatal("missing committed external checkpoint")
			}
		}
		if original == cut || !strings.HasPrefix(cut, strings.Split(current, "|")[0]+"|") {
			t.Fatal("no external revocation generation")
		}
	}
	snapshotDirectory(t, false, "afterBoth")
	restoreFixtureImage(t, false, "witness", "latest")
	if restoreProof {
		if survivor {
			observeChannel(retained, true)
			if guard() != retained || processSample(t, retained, true) != process {
				t.Fatal("revocation not retained")
			}
			restoreFixtureImage(t, false, "fence", "latest")
			if issuerVM {
				restoreFixtureImage(t, false, "issuer", "latest")
				if volumeVM {
					restoreFixtureImage(t, false, "volume", "latest")
					if historyVM {
						restoreFixtureImage(t, false, "history", "latest")
						if notaryVM {
							if receiptVM {
								restoreFixtureImage(t, false, "receipt", "latest")
							}
							restoreFixtureImage(t, false, "notary", "latest")
							if anchorDBVM {
								restoreFixtureImage(t, false, "anchor", "latest")
								if watcherVM {
									restoreFixtureImage(t, false, "watcher", "latest")
									if ledgerVM {
										restoreFixtureImage(t, false, "ledger", "latest")
										if keeperVM {
											restoreFixtureImage(t, false, "keeper", "latest")
											if registerVM {
												restoreFixtureImage(t, false, "register", "latest")
												if sentinelVM {
													restoreFixtureImage(t, false, "sentinel", "latest")
													if frontierVM {
														restoreFixtureImage(t, false, "frontier", "latest")
														if attestorVM {
															restoreFixtureImage(t, false, "attestor", "latest")
															if watermarkVM {
																restoreFixtureImage(t, false, "watermark", "latest")
																if recorderVM {
																	restoreFixtureImage(t, false, "recorder", "latest")
																	if tipVM {
																		restoreFixtureImage(t, false, "tip", "latest")
																		if scribeVM {
																			restoreFixtureImage(t, false, "scribe", "latest")
																			if summitVM {
																				restoreFixtureImage(t, false, "summit", "latest")
																				if custodianVM {
																					restoreFixtureImage(t, false, "custodian", "latest")
																				}
																			}
																		}
																	}
																}
															}
														}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
			}
		}
		digest = proofSQL(currentReceipt)
		if receiptVM {
			latestRow = guardSQL(rawRow)
			latestDigest = guardSQL("select cut_digest(c) from writer_checkpoint c")
		}
		if (independent || notaryVM) && (identity() != liveWriter || !matches(retained, digest) || guardSQL("select count(*) from live_application_cut") != "1") {
			t.Fatal("latest cut not live")
		}
		if archiveVM {
			archiveFault("gap")
			if guardSQL("select retained(c),matches_archive_cut(c) from writer_checkpoint c") != "t|f" || guardSQL("select count(*) from live_application_cut") != "0" {
				t.Fatal("interior deletion admitted")
			}
			archiveFault("repair")
			if guardSQL("select count(*) from live_application_cut") != "1" {
				t.Fatal("complete history not recovered")
			}
			t.Log("archive: missing first receipt refused despite intact latest, repaired history admitted")
		}
		if restoreGuard && (archiveReceipt(t, "TEI_GUARD_ARCHIVE", guardSQL, "cut_number") != digest || guardSQL("select count(*) from retained_application_cut") != "1") {
			t.Fatal("missing independent disabled cut")
		}
		if restoreFence && (fence() != retained || durable("cut_number") != digest) {
			t.Fatal("disabled cut not independently retained")
		}
		if len(digest) != 64 || proofSQL("select cut_digest(c) from writer_checkpoint c") != digest {
			t.Fatal("missing retained receipt")
		}
	}
	if external {
		if proof() != retained || manager != launcherSample(t, retained) {
			t.Fatal("missing disabled proof or launcher change")
		}
		snapshotPeer(t, "latest")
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
	if epoch {
		if !sealMatch("") || !sealMatch(subject) {
			t.Fatal("missing current seals")
		}
		restoreFixtureImage(t, false, "identity", "sealsAfter")
		snapshotDirectory(t, true, "beforeBoth")
		restoreFixtureImage(t, true, "witness", "prior")
		if restoreProof {
			restoreFixtureImage(t, true, "proof", "prior")
			if restoreFence {
				restoreFixtureImage(t, true, "fence", "prior")
				if issuerVM {
					restoreFixtureImage(t, true, "issuer", "prior")
					if volumeVM {
						restoreFixtureImage(t, true, "volume", "prior")
						if historyVM {
							restoreFixtureImage(t, true, "history", "prior")
							if notaryVM {
								if receiptVM {
									restoreFixtureImage(t, true, "receipt", "prior")
								}
								restoreFixtureImage(t, true, "notary", "prior")
								if anchorDBVM {
									restoreFixtureImage(t, true, "anchor", "prior")
									if watcherVM {
										restoreFixtureImage(t, true, "watcher", "prior")
										if ledgerVM {
											restoreFixtureImage(t, true, "ledger", "prior")
											if keeperVM {
												restoreFixtureImage(t, true, "keeper", "prior")
												if registerVM {
													restoreFixtureImage(t, true, "register", "prior")
													if sentinelVM {
														restoreFixtureImage(t, true, "sentinel", "prior")
														if frontierVM {
															restoreFixtureImage(t, true, "frontier", "prior")
															if attestorVM {
																restoreFixtureImage(t, true, "attestor", "prior")
																if watermarkVM {
																	restoreFixtureImage(t, true, "watermark", "prior")
																	if recorderVM {
																		restoreFixtureImage(t, true, "recorder", "prior")
																		if tipVM {
																			restoreFixtureImage(t, true, "tip", "prior")
																			if scribeVM {
																				restoreFixtureImage(t, true, "scribe", "prior")
																				if summitVM {
																					restoreFixtureImage(t, true, "summit", "prior")
																					if custodianVM {
																						restoreFixtureImage(t, true, "custodian", "prior")
																					}
																				}
																			}
																		}
																	}
																}
															}
														}
													}
												}
											}
										}
									}
								}
							}
						}
					}
				}
				if restoreGuard {
					// Observations must reconnect to the restored application cluster.
					p.selectedDB.SetMaxIdleConns(0)
					p.otherDB.SetMaxIdleConns(0)
					restoreFixtureImage(t, true, "guard", "prior")
					if applicationImage(t) != applicationBefore {
						t.Fatal("application rows changed on rewind")
					}
					t.Log("guard rewind: both audit and receipt snapshots unchanged")
				}
			}
		}
		restoreFixtureImage(t, true, "identity", "sealsBefore")
		if directorySQL(t, row) != prior || directorySQL(t, clock) != old || witness() != old || !sealMatch("") || !sealMatch(subject) || onlineCount(t, "TEI_IDENTITY_FIXTURE") != count {
			t.Fatal("all three restore images must agree on the enabled account")
		}
		if p.vm != nil {
			first := p.vm
			if dual {
				first = p.vm.edge
			}
			first.restore(t)
			if fmt.Sprint(first.before.Generation) != strings.Split(old, "|")[0] {
				t.Fatal("wrong restored generation")
			}
			if silent {
				expected := cut
				if dual {
					expected = original
					var row, high int64
					if n, _ := fmt.Sscanf(numbers(), "%d|%d", &row, &high); n != 2 || row <= 0 || (!physical && high <= row) {
						t.Fatal("cut counter rollback not reproduced")
					}
					if physical {
						var outside int64
						wantCheckpoint := retained
						if joint {
							wantCheckpoint = beforeCheckpoint
						}
						if n, _ := fmt.Sscanf(retained, "%d|", &outside); n != 1 || outside <= high || row != high || numbers() != baseline || checkpoint() != wantCheckpoint {
							t.Fatal("missing independent physical rollback evidence")
						}
						if local := p.authorities.primary.localIncarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")); local == "" || local != strings.Split(original, "|")[1] {
							t.Fatal("old primary alone must appear valid")
						}
						if joint {
							if memory {
								if external {
									if early != control() || boot() != approved || peerID() != systemID || peerBoot() != priorBoot || peerCut() != beforeCheckpoint || (!restoreProof && proof() != retained) || manager != launcherSample(t, beforeCheckpoint) || p.authorities.primary.restorableGeneration(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) == "" {
										t.Fatal("old RAM, boot, launcher and stored cuts must match internally")
									}
									if restoreProof {
										if restoreVolume {
											if restoreFence {
												if survivor {
													expectedGuard := retained
													if restoreGuard {
														expectedGuard = beforeCheckpoint
														observeChannel(beforeCheckpoint, false)
														if historyVM {
															expectedNotary := retained
															if notaryVM {
																expectedNotary = beforeCheckpoint
																old := guardSQL("select cut_digest(c) from writer_checkpoint c")
																if receiptVM {
																	if identity() != liveWriter || !matches(retained, digest) ||
																		notarySQL("select count(*) from live_application_cut") != "0" ||
																		notarySQL("select count(*) from receipt_frontier r join writer_checkpoint c on row(r.*) is not distinct from row(c.*)") != "1" ||
																		receiptSQL("select cut_digest(c) from writer_checkpoint c") != old || old == digest {
																		t.Fatal("expected agreement inside restore and independent successor outside")
																	}
																	if watcherVM {
																		if watcherSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																			anchorSQL("select count(*) from receipt_frontier r join writer_checkpoint c on row(r.*) is not distinct from row(c.*)") != "1" ||
																			anchorSQL("select count(*) from live_application_cut") != "0" ||
																			notarySQL("select count(*) from anchor_frontier") != "0" {
																			t.Fatal("restored watcher and both checkpoints must agree locally, external successor must prevent publication")
																		}
																		if keeperVM {
																			if keeperSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																				ledgerSQL("select count(*) from receipt_frontier r join writer_checkpoint c on row(r.*) is not distinct from row(c.*)") != "1" ||
																				ledgerSQL("select count(*) from live_application_cut") != "0" ||
																				anchorSQL("select count(*) from anchor_frontier") != "0" {
																				t.Fatal("restored ledger and its watcher must agree locally, external successor must prevent publication")
																			}
																			if sentinelVM {
																				if sentinelSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																					registerSQL("select count(*) from receipt_frontier r join writer_checkpoint c on row(r.*) is not distinct from row(c.*)") != "1" ||
																					registerSQL("select count(*) from live_application_cut") != "0" ||
																					ledgerSQL("select count(*) from anchor_frontier") != "0" {
																					t.Fatal("restored register and its watcher must agree locally, external successor must prevent publication")
																				}
																				if attestorVM {
																					if attestorSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																						frontierSQL("select count(*) from receipt_frontier r join writer_checkpoint c on row(r.*) is not distinct from row(c.*)") != "1" ||
																						frontierSQL("select count(*) from live_application_cut") != "0" ||
																						registerSQL("select count(*) from anchor_frontier") != "0" {
																						t.Fatal("restored frontier and its watcher must agree locally, external successor must prevent publication")
																					}
																					if recorderVM {
																						if recorderSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																							watermarkSQL("select count(*) from receipt_frontier r join writer_checkpoint c on row(r.*) is not distinct from row(c.*)") != "1" ||
																							watermarkSQL("select count(*) from live_application_cut") != "0" ||
																							frontierSQL("select count(*) from anchor_frontier") != "0" {
																							t.Fatal("restored watermark and its watcher must agree locally, external successor must prevent publication")
																						}
																						if scribeVM {
																							if matches(beforeCheckpoint, old) || !matches(retained, digest) ||
																								scribeSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																								tipSQL("select count(*) from receipt_frontier r join writer_checkpoint c on row(r.*) is not distinct from row(c.*)") != "1" ||
																								tipSQL("select count(*) from live_application_cut") != "0" ||
																								watermarkSQL("select count(*) from anchor_frontier") != "0" {
																								t.Fatal("tip and restored watcher agree locally but must defer to the external successor")
																							}

																							if custodianVM {
																								if custodianSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																									summitSQL("select count(*) from receipt_frontier r join writer_checkpoint c on row(r.*) is not distinct from row(c.*)") != "1" ||
																									summitSQL("select row_to_json(c) from anchor_frontier c") != latestRow ||
																									summitSQL("select count(*) from live_application_cut") != "0" ||
																									tipSQL("select count(*) from anchor_frontier") != "0" {
																									t.Fatal("summit and restored watcher agree locally but must defer to the external successor")
																								}
																								t.Log("custodian: old receipt history verified locally, external journal alone differs, summit view empty")
																							} else if summitVM {
																								if summitSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																									summitSQL("select count(*) from live_application_cut") != "0" ||
																									tipSQL("select count(*) from anchor_frontier") != "0" ||
																									archiveReceipt(t, "TEI_SUMMIT_ARCHIVE", summitSQL, "cut_number") != old ||
																									archiveReceipt(t, "TEI_SUMMIT_ARCHIVE", summitSQL, "cut_number+1") != digest {
																									t.Fatal("summit rewind must hide the old cut while external history retains its successor")
																								}
																								t.Log("summit: restored scribe and summit agree on old history, external successor verified, tip frontier empty")
																							} else {
																								if tipSQL("select row_to_json(c) from anchor_frontier c") != latestRow {
																									t.Fatal("outside summit disagrees with latest cut")
																								}
																								t.Log("scribe: old receipt history verified locally, external summit alone differs, tip view empty")
																							}
																						} else if tipVM {
																							if matches(beforeCheckpoint, old) || tipSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																								tipSQL("select count(*) from live_application_cut") != "0" ||
																								watermarkSQL("select count(*) from anchor_frontier") != "0" ||
																								archiveReceipt(t, "TEI_TIP_ARCHIVE", tipSQL, "cut_number") != old ||
																								archiveReceipt(t, "TEI_TIP_ARCHIVE", tipSQL, "cut_number+1") != digest {
																								t.Fatal("tip rewind must hide the old cut while external history retains its successor")
																							}
																							t.Log("tip: restored recorder and tip agree on old history, external successor verified, frontier empty")
																						} else {
																							if watermarkSQL("select row_to_json(c) from anchor_frontier c") != latestRow {
																								t.Fatal("outside tip disagrees with latest cut")
																							}
																							t.Log("recorder: old receipt history verified locally, external tip alone differs, watermark view empty")
																						}
																					} else if watermarkVM {
																						if matches(beforeCheckpoint, old) || watermarkSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																							watermarkSQL("select count(*) from live_application_cut") != "0" ||
																							frontierSQL("select count(*) from anchor_frontier") != "0" ||
																							archiveReceipt(t, "TEI_WATERMARK_ARCHIVE", watermarkSQL, "cut_number") != old ||
																							archiveReceipt(t, "TEI_WATERMARK_ARCHIVE", watermarkSQL, "cut_number+1") != digest {
																							t.Fatal("watermark rewind must hide the old cut while external history retains its successor")
																						}
																						t.Log("watermark: restored attestor and watermark agree on old history, external successor verified, frontier empty")
																					} else {
																						if frontierSQL("select row_to_json(c) from anchor_frontier c") != latestRow {
																							t.Fatal("outside watermark disagrees with latest cut")
																						}
																						t.Log("attestor: old receipt history verified locally, external watermark alone differs, frontier view empty")
																					}
																				} else if frontierVM {
																					if matches(beforeCheckpoint, old) || frontierSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																						frontierSQL("select count(*) from live_application_cut") != "0" ||
																						registerSQL("select count(*) from anchor_frontier") != "0" ||
																						archiveReceipt(t, "TEI_FRONTIER_ARCHIVE", frontierSQL, "cut_number") != old ||
																						archiveReceipt(t, "TEI_FRONTIER_ARCHIVE", frontierSQL, "cut_number+1") != digest {
																						t.Fatal("frontier rewind must hide the old cut while external history retains its successor")
																					}
																					t.Log("frontier: restored sentinel and frontier agree on old history, external successor verified, frontier empty")
																				} else {
																					if registerSQL("select row_to_json(c) from anchor_frontier c") != latestRow {
																						t.Fatal("outside frontier disagrees with latest cut")
																					}
																					t.Log("sentinel: old receipt history verified locally, external frontier alone differs, register frontier empty")
																				}
																			} else if registerVM {
																				if matches(beforeCheckpoint, old) || registerSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																					registerSQL("select count(*) from live_application_cut") != "0" ||
																					ledgerSQL("select count(*) from anchor_frontier") != "0" ||
																					archiveReceipt(t, "TEI_REGISTER_ARCHIVE", registerSQL, "cut_number") != old ||
																					archiveReceipt(t, "TEI_REGISTER_ARCHIVE", registerSQL, "cut_number+1") != digest {
																					t.Fatal("register rewind must hide the old cut while external history retains its successor")
																				}
																				t.Log("register: restored keeper and register agree on old history, external successor verified, frontier empty")
																			} else {
																				if ledgerSQL("select row_to_json(c) from anchor_frontier c") != latestRow {
																					t.Fatal("outside register disagrees with latest cut")
																				}
																				t.Log("keeper: old receipt history verified locally, external register alone differs, ledger frontier empty")
																			}
																		} else if ledgerVM {
																			if matches(beforeCheckpoint, old) || ledgerSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																				ledgerSQL("select count(*) from live_application_cut") != "0" ||
																				anchorSQL("select count(*) from anchor_frontier") != "0" ||
																				archiveReceipt(t, "TEI_LEDGER_ARCHIVE", ledgerSQL, "cut_number") != old ||
																				archiveReceipt(t, "TEI_LEDGER_ARCHIVE", ledgerSQL, "cut_number+1") != digest {
																				t.Fatal("restored ledger must expose no row while the outside watcher verifies only the successor")
																			}
																			t.Log("ledger: restored watcher and ledger agree on old history, external successor verified, frontier empty")
																		} else {
																			if anchorSQL("select row_to_json(c) from anchor_frontier c") != latestRow {
																				t.Fatal("outside ledger disagrees with latest cut")
																			}
																			t.Log("watcher: restored socket, memory and receipts accept old history, independent ledger alone differs")
																		}
																	} else if anchorDBVM {
																		if matches(beforeCheckpoint, old) || anchorSQL("select cut_digest(c) from writer_checkpoint c") != old ||
																			anchorSQL("select count(*) from live_application_cut") != "0" ||
																			notarySQL("select count(*) from anchor_frontier") != "0" ||
																			archiveReceipt(t, "TEI_ANCHOR_ARCHIVE", anchorSQL, "cut_number") != old ||
																			archiveReceipt(t, "TEI_ANCHOR_ARCHIVE", anchorSQL, "cut_number+1") != digest {
																			t.Fatal("restored anchor must expose no row while the outside watcher verifies only the successor")
																		}
																		t.Log("anchor DB: receipt VM, notary and anchor agree on old history, raw reader denied, live frontier empty, external successor verified")
																	} else {
																		t.Log("receipt: restored watcher verifies old history, independent checkpoint alone differs")
																	}
																} else if identity() != liveWriter || !matches(retained, digest) || matches(beforeCheckpoint, old) ||
																	notarySQL("select cut_digest(c) from writer_checkpoint c") != old ||
																	notarySQL("select count(*) from live_application_cut") != "0" ||
																	archiveReceipt(t, "TEI_NOTARY_ARCHIVE", notarySQL, "cut_number") != old ||
																	archiveReceipt(t, "TEI_NOTARY_ARCHIVE", notarySQL, "cut_number+1") != digest {
																	t.Fatal("missing outside evidence for restored notary")
																}
																t.Logf("notary: local generation %s matches all restored records, live view 0, outside verified generation %s", strings.Split(beforeCheckpoint, "|")[0], strings.Split(retained, "|")[0])
															}
															if notaryCut() != expectedNotary || archiveReceipt(t, "TEI_GUARD_ARCHIVE", guardSQL, "cut_number") != guardSQL("select cut_digest(c) from writer_checkpoint c") || guardSQL("select count(*) from retained_application_cut") != "1" {
																t.Fatal("restored files or outside checkpoint mismatch")
															}
															if !notaryVM {
																t.Log("history: restored archive admitted, outside checkpoint independently observed at disabled cut")
															}
														} else if independent {
															old := guardSQL("select cut_digest(c) from writer_checkpoint c")
															if identity() != liveWriter || !matches(retained, digest) || matches(beforeCheckpoint, old) ||
																guardSQL(archiveMatch) != "f" ||
																archiveReceipt(t, "TEI_GUARD_ARCHIVE", guardSQL, "cut_number") != old ||
																guardSQL("select count(*) from retained_application_cut") != "1" ||
																guardSQL("select count(*) from live_application_cut") != "0" {
																t.Fatal("expected matching old files and live refusal")
															}
															t.Log("independent: same writer and old files, retained view 1 live view 0")
														} else if guardSQL("select count(*) from retained_application_cut") != "0" ||
															archiveReceipt(t, "TEI_GUARD_ARCHIVE", guardSQL, "cut_number+1") != digest ||
															archiveReceipt(t, "TEI_GUARD_ARCHIVE", guardSQL, "cut_number") != guardSQL("select cut_digest(c) from writer_checkpoint c") {
															t.Fatal("expected old local cut and matching independent successor")
														}
													}
													if proof() != beforeCheckpoint || fence() != beforeCheckpoint || guard() != expectedGuard ||
														processSample(t, beforeCheckpoint, true) != process || fenceSQL("select pg_postmaster_start_time()::text") != postmaster ||
														durable("cut_number+1") != "" || durable("cut_number") != fenceSQL("select cut_digest(c) from writer_checkpoint c") ||
														proofSQL("select count(*) from protected_writer_cut") != "1" || proofSQL("select count(*) from live_application_writer_cut") != "0" {
														t.Fatal("expected restored append process and files to agree but surviving guard to refuse")
													}
													if volumeVM || (issuerVM && independent) {
														t.Logf("volume: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d append=%d guard=%d archive=%d memory=%d seal=%d issuer=%d volume=%d outside=%d, protected view 1 application view 0", row, high, row, row, row, row, row, row, row, row, row, row, row, row, row, row, outside)
													} else if issuerVM {
														t.Logf("issuer: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d append=%d guard=%d archive=%d memory=%d seal=%d issuer=%d outside=%d, protected view 1 application view 0", row, high, row, row, row, row, row, row, row, row, row, row, row, row, row, outside)
													} else if channel && independent {
														t.Logf("seal: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d append=%d guard=%d archive=%d memory=%d seal=%d issuer=%d, protected view 1 application view 0", row, high, row, row, row, row, row, row, row, row, row, row, row, row, outside)
													} else if channel {
														t.Logf("channel: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d append=%d guard=%d archive=%d memory=%d seal=%d, protected view 1 application view 0", row, high, row, row, row, row, row, row, row, row, row, row, row, outside)
													} else if independent {
														t.Logf("independent: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d append=%d guard=%d archive=%d memory=%d, protected view 1 application view 0", row, high, row, row, row, row, row, row, row, row, row, row, outside)
													} else if restoreGuard {
														t.Logf("guard: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d append=%d guard=%d archive=%d, protected view 1 application view 0", row, high, row, row, row, row, row, row, row, row, row, outside)
													} else {
														t.Logf("survivor: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d append=%d guard=%d, protected view 1 application view 0", row, high, row, row, row, row, row, row, row, row, outside)
													}
												} else {
													if proof() != beforeCheckpoint || fenceSQL("select cut_number,incarnation from writer_checkpoint") != beforeCheckpoint ||
														proofSQL("select count(*) from retained_writer_cut") != "1" || fenceSQL("select cut_digest(c) from writer_checkpoint c") != durable("cut_number") ||
														durable("cut_number+1") != digest || fence() != "" || proofSQL("select count(*) from protected_writer_cut") != "0" {
														t.Fatal("expected all restored cuts to agree but independent receipt to refuse")
													}
													t.Logf("outboard: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d independent=%d, local view 1 protected view 0", row, high, row, row, row, row, row, row, row, outside)
												}
											} else {
												if proof() != beforeCheckpoint || fence() != retained ||
													proofSQL(currentReceipt) != proofSQL("select cut_digest(c) from writer_checkpoint c") ||
													proofSQL("select count(*) from retained_writer_cut") != "1" ||
													proofSQL("select count(*) from protected_writer_cut") != "0" {
													t.Fatal("expected restored local admission and independent refusal")
												}
												t.Logf("fence: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d external=%d, local view 1 verified view 0", row, high, row, row, row, row, row, row, outside)
											}
										} else {
											if proof() != beforeCheckpoint || proofSQL("select count(*) from retained_writer_cut") != "0" || proofSQL("select pg_read_file('/retention/'||cut_scope(issuer)||'-'||(cut_number+1),0,65,true) from writer_checkpoint") != digest || proofSQL(currentReceipt) != proofSQL("select cut_digest(c) from writer_checkpoint c") {
												t.Fatal("proof rollback with intact successor not reproduced")
											}
											t.Logf("anchor: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d receipt=%d, restored proof matches its old receipt but successor remains", row, high, row, row, row, row, row, outside)
										}
									} else {
										t.Logf("outside: primary=%d sequence=%d witness=%d controller=%d standby=%d launcher=%d proof=%d, same standby postmaster and admitted boot", row, high, row, row, row, row, outside)
									}
								} else if total {
									rewoundBoot = peerBoot()
									if peerID() != systemID || rewoundBoot == "" || strings.Split(rewoundBoot, ":")[0] == strings.Split(priorBoot, ":")[0] || peerCut() != beforeCheckpoint || early != control() || boot() != approved || fixtureSQL(t, "TEI_WITNESS_FIXTURE", "witness", "select peer_boot from writer_boot") != priorBoot || p.authorities.primary.admittedPair(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) == "" {
										t.Fatal("all images must agree on the old approved cut, with a new standby boot")
									}
									t.Logf("total: primary=%d sequence=%d witness=%d controller=%d standby=%d, disabled=%d; same standby system ID, stale approval and new postmaster", row, high, row, row, row, outside)
								} else if early != control() || boot() != approved || peerCut() != retained || p.authorities.primary.admittedPair(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) == "" {
									t.Fatal("missing simultaneous memory rollback or retained standby")
								}
								if !total && !external {
									t.Logf("memory: same postmaster and controller PID/start, old pair admitted, row=%d sequence=%d witness=%d controller=%d standby=%d", row, high, row, row, outside)
								}
							} else if boot() != strings.TrimSuffix(approved, "|t|t")+"|f|f" || beforeCheckpoint != fmt.Sprintf("%d|%s", row, strings.Split(original, "|")[1]) {
								t.Fatal("restored cut or approval not reproduced")
							}
							if !memory {
								t.Logf("joint: row=%d sequence=%d witness=%d disabled=%d, both old identifiers match, boot and start differ", row, high, row, outside)
							}
						} else {
							t.Logf("physical: old primary alone matches, row=%d sequence=%d independent=%d", row, high, outside)
						}
					} else {
						t.Logf("dual: restored original incarnation and all seals, row=%d sequence=%d", row, high)
					}
				}
				if anchor() != expected || p.authorities.primary.incarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) != "" {
					t.Fatal("external cut lost")
				}
				if !dual {
					t.Log("silent: guest gate and OIDC restored together, revocation generation survived three logical restores")
				}
				p.rejectStale(t, "disable", reject)
				if dual {
					p.vm.restore(t)
				}
				if archiveVM {
					archiveFault("selective")
					if identity() != liveWriter || !matches(retained, digest) ||
						guardSQL("select matches_channel_cut(c),matches_issuer_cut(c),matches_live_cut(c),retained(c),matches_archive_cut(c) from writer_checkpoint c") != "t|t|t|t|f" ||
						guardSQL("select count(*) from live_application_cut") != "0" {
						t.Fatal("selective removal admitted")
					}
					t.Log("archive: only revocation withdrawn from latest, three sockets and files match, running witness refuses")
				}
				if notaryVM && (notaryCut() != beforeCheckpoint || identity() != liveWriter || !matches(retained, digest)) {
					t.Fatal("external evidence changed after gate restore")
				}
				if historyVM && (guardSQL(verdicts) != "t|t|t|t|t|f" || (!notaryVM && notaryCut() != retained)) {
					t.Fatal("lost external refusal after gate restore")
				}
				p.rejectStale(t, "combined", reject)
			} else {
				reject("disable")
				reject("combined")
			}
		} else {
			w := p.authorities.primary.continuity
			observed := func() string { w.mu.Lock(); defer w.mu.Unlock(); return fmt.Sprint(w.generation) }
			if observed() != strings.Split(old, "|")[0] {
				t.Fatal("edge was polled during restore")
			}
			t.Logf("all records restored: enabled account, clock, witness and both seals agree at %s; online=%d", observed(), count)
			p.rejectStale(t, "disable", reject)
			if observed() != strings.Split(current, "|")[0] {
				t.Fatal("commit notification did not survive restore")
			}
			if _, ok := p.authorities.primary.begin(t.Context(), os.Getenv("TEI_OIDC_ISSUER")); ok {
				t.Fatal("stale image allowed login")
			}
			t.Logf("live edge drained committed generation %s; stale login start refused", observed())
			// Loss of the live connection cannot transfer old tickets to a new one.
			w.close()
			p.rejectStale(t, "combined", reject)
			t.Log("subscription closed: three untouched contexts refused")
		}
		restoreFixtureImage(t, true, "identity", "sealsAfter")
		if physical {
			standbyAt(t, false)
		}
	} else {
		// Neither the clock nor the revision DB changed during the partial restore.
		restoreFixtureImage(t, true, "directory", "account")
		if directorySQL(t, row) != prior || directorySQL(t, clock) != current || witness() != current {
			t.Fatal("partial restore not isolated")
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
	}
	restoreFixtureImage(t, true, "witness", "latest")
	if restoreProof {
		if restoreFence {
			if restoreGuard {
				if notaryVM {
					if anchorDBVM {
						if ledgerVM {
							if registerVM {
								if frontierVM {
									if watermarkVM {
										if tipVM {
											if summitVM {
												restoreFixtureImage(t, true, "summit", "latest")
												if custodianVM {
													if summitSQL(rawRow) != latestRow || summitSQL("select row_to_json(c) from anchor_frontier c") != latestRow ||
														summitSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
														t.Fatal("published while summit watcher stale")
													}
													t.Log("custodian: latest summit and journal agree, stale watcher refused")
													p.rejectStale(t, "partial", reject)
													restoreFixtureImage(t, true, "custodian", "latest")
												}
												if identity() != liveWriter || !matches(retained, digest) || summitSQL(rawRow) != latestRow ||
													summitSQL("select cut_number,incarnation from live_application_cut") != retained ||
													tipSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
													t.Fatal("summit recovery alone must not publish")
												}
												t.Log("summit: latest external and summit agree, stale tip refused")
											}
											restoreFixtureImage(t, true, "tip", "latest")
											if scribeVM {
												if tipSQL(rawRow) != latestRow || tipSQL("select row_to_json(c) from anchor_frontier c") != latestRow ||
													tipSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
													t.Fatal("published while tip watcher stale")
												}
												t.Log("scribe: latest tip and summit agree, stale watcher refused")
												restoreFixtureImage(t, true, "scribe", "latest")
											}
											if identity() != liveWriter || !matches(retained, digest) || tipSQL(rawRow) != latestRow ||
												tipSQL("select cut_number,incarnation from live_application_cut") != retained ||
												watermarkSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
												t.Fatal("tip recovery alone must not publish")
											}
											t.Log("tip: latest external and tip agree, stale watermark refused")
										}
										restoreFixtureImage(t, true, "watermark", "latest")
										if recorderVM {
											if watermarkSQL(rawRow) != latestRow || watermarkSQL("select row_to_json(c) from anchor_frontier c") != latestRow ||
												watermarkSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
												t.Fatal("published while watermark watcher stale")
											}
											t.Log("recorder: latest watermark and tip agree, stale watcher refused")
											restoreFixtureImage(t, true, "recorder", "latest")
										}
										if identity() != liveWriter || !matches(retained, digest) || watermarkSQL(rawRow) != latestRow ||
											watermarkSQL("select cut_number,incarnation from live_application_cut") != retained ||
											frontierSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
											t.Fatal("watermark recovery alone must not publish")
										}
										t.Log("watermark: latest external and watermark agree, stale frontier refused")
									}
									restoreFixtureImage(t, true, "frontier", "latest")
									if attestorVM {
										if frontierSQL(rawRow) != latestRow || frontierSQL("select row_to_json(c) from anchor_frontier c") != latestRow ||
											frontierSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
											t.Fatal("published while frontier watcher stale")
										}
										t.Log("attestor: latest frontier and watermark agree, stale watcher refused")
										restoreFixtureImage(t, true, "attestor", "latest")
									}
									if identity() != liveWriter || !matches(retained, digest) || frontierSQL(rawRow) != latestRow ||
										frontierSQL("select cut_number,incarnation from live_application_cut") != retained ||
										registerSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
										t.Fatal("frontier recovery alone must not publish")
									}
									t.Log("frontier: latest external and frontier agree, stale register refused")
								}
								restoreFixtureImage(t, true, "register", "latest")
								if sentinelVM {
									if registerSQL(rawRow) != latestRow || registerSQL("select row_to_json(c) from anchor_frontier c") != latestRow ||
										registerSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
										t.Fatal("published while register watcher stale")
									}
									t.Log("sentinel: latest register and frontier agree, stale watcher refused")
									restoreFixtureImage(t, true, "sentinel", "latest")
								}
								if identity() != liveWriter || !matches(retained, digest) || registerSQL(rawRow) != latestRow ||
									registerSQL("select cut_number,incarnation from live_application_cut") != retained ||
									ledgerSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
									t.Fatal("register recovery alone must not publish")
								}
								t.Log("register: latest external and register agree, stale ledger refused")
							}
							restoreFixtureImage(t, true, "ledger", "latest")
							if keeperVM {
								if ledgerSQL(rawRow) != latestRow || ledgerSQL("select row_to_json(c) from anchor_frontier c") != latestRow ||
									ledgerSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
									t.Fatal("published while ledger watcher stale")
								}
								t.Log("keeper: latest ledger and register agree, stale watcher refused")
								restoreFixtureImage(t, true, "keeper", "latest")
							}
							if identity() != liveWriter || !matches(retained, digest) || ledgerSQL(rawRow) != latestRow ||
								ledgerSQL("select cut_number,incarnation from live_application_cut") != retained ||
								anchorSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
								t.Fatal("ledger recovery alone must not publish")
							}
							t.Log("ledger: latest external and ledger agree, stale anchor refused")
						}
						restoreFixtureImage(t, true, "anchor", "latest")
						if watcherVM {
							if anchorSQL(rawRow) != latestRow || anchorSQL("select row_to_json(c) from anchor_frontier c") != latestRow ||
								anchorSQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
								t.Fatal("published while anchor watcher stale")
							}
							t.Log("watcher: latest anchor and ledger agree, stale watcher refused")
							restoreFixtureImage(t, true, "watcher", "latest")
						}
						if identity() != liveWriter || !matches(retained, digest) || anchorSQL(rawRow) != latestRow ||
							anchorSQL("select cut_number,incarnation from live_application_cut") != retained ||
							notarySQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
							t.Fatal("anchor recovery alone must not publish")
						}
						t.Log("anchor DB: latest external and anchor agree, stale notary refused")
					}
					restoreFixtureImage(t, true, "notary", "latest")
					if receiptVM {
						if notarySQL(rawRow) != latestRow || notarySQL("select count(*) from live_application_cut") != "0" || guardSQL("select count(*) from live_application_cut") != "0" {
							t.Fatal("published before receipt recovery")
						}
						t.Log("receipt: latest notary and outside agree, stale watcher still refused")
						restoreFixtureImage(t, true, "receipt", "latest")
					}
					if identity() != liveWriter || notaryCut() != retained || notarySQL("select cut_number,incarnation from live_application_cut") != retained ||
						guardSQL(verdicts) != "t|t|t|t|t|f" || guardSQL("select count(*) from live_application_cut") != "0" {
						t.Fatal("unexpected publication after notary recovery")
					}
					t.Log("notary: verified latest restored, stale guard still refused")
				}
				restoreFixtureImage(t, true, "guard", "latest")
				if historyVM {
					if guardSQL(verdicts) != "f|f|f|f|t|t" || guardSQL("select count(*) from live_application_cut") != "0" {
						t.Fatal("published with stale history guests")
					}
					t.Log("history: files recovered, four guests stale, publication refused")
				}
				if independent && (identity() != liveWriter || !matches(retained, digest) || guardSQL(archiveMatch) != "t" ||
					guardSQL("select count(*) from live_application_cut") != map[bool]string{true: "0", false: "1"}[channel]) {
					t.Fatal("unexpected publication before guest recovery")
				}
				if channel && independent {
					if guardSQL("select matches_channel_cut(c) from writer_checkpoint c") != "f" {
						t.Fatal("stale channel matched recovered issuer")
					}
					if issuerVM {
						if guardSQL("select matches_issuer_cut(c) from writer_checkpoint c") != "f" {
							t.Fatal("issuer admitted before its recovery")
						}
						if archiveVM {
							if guardSQL("select matches_live_cut(c) from writer_checkpoint c") != "f" {
								t.Fatal("volume admitted before recovery")
							}
							t.Log("archive: files recovered, all three guests stale, publication refused")
						} else {
							t.Log("volume: files recovered, both guests stale, publication refused")
						}
					} else {
						t.Log("seal: issuer recovered, guest stale, publication refused")
					}
				}
				if applicationImage(t) != applicationBefore || guardSQL("select count(*) from retained_application_cut") != "1" || archiveReceipt(t, "TEI_GUARD_ARCHIVE", guardSQL, "cut_number") != digest {
					t.Fatal("application recovery mismatch")
				}
				t.Log("guard recover: both audit and receipt snapshots unchanged, latest cut verified")
			}
			restoreFixtureImage(t, true, "fence", "latest")
			if issuerVM {
				want := "t|f|t"
				if volumeVM {
					want = "t|f|f"
				}
				if guardSQL("select matches_channel_cut(c),matches_issuer_cut(c),matches_live_cut(c) from writer_checkpoint c") != want ||
					guardSQL("select count(*) from live_application_cut") != "0" {
					t.Fatal("published before issuer recovery")
				}
				t.Log("issuer: guard recovered, issuer stale, publication refused")
				restoreFixtureImage(t, true, "issuer", "latest")
				if volumeVM {
					if guardSQL("select matches_channel_cut(c),matches_issuer_cut(c),matches_live_cut(c),retained(c) from writer_checkpoint c") != "t|t|f|t" || guardSQL("select count(*) from live_application_cut") != "0" {
						t.Fatal("published before volume recovery")
					}
					if historyVM {
						t.Log("history: volume and cumulative writer stale, publication refused")
					} else {
						t.Log("live: only volume guest stale, publication refused")
					}
					restoreFixtureImage(t, true, "volume", "latest")
					if historyVM {
						if guardSQL(verdicts) != "t|t|t|f|t|t" || guardSQL("select count(*) from live_application_cut") != "0" || notaryCut() != retained {
							t.Fatal("published before history recovery")
						}
						t.Log("history: only cumulative writer stale, publication refused")
						restoreFixtureImage(t, true, "history", "latest")
					}
				}
			}
			observeChannel(retained, true)
			if survivor && (processSample(t, retained, true) != process || guard() != retained || fenceSQL("select pg_postmaster_start_time()::text") != postmaster) {
				t.Fatal("append VM recovery changed process or cut")
			}
			if durable("cut_number") != digest {
				t.Fatal("latest cut not independently verified")
			}
		}
		restoreFixtureImage(t, true, "proof", "latest")
		if fence() != retained || proofSQL(currentReceipt) != digest || proofSQL("select count(*) from live_application_writer_cut") != "1" {
			t.Fatal("latest proof not reconciled")
		}
		if restoreVolume {
			t.Log("fence: latest volume and disabled proof match independent cut")
		} else {
			t.Log("anchor: restored disabled proof matches preserved receipt")
		}
	}
	snapshotDirectory(t, true, "afterBoth")
	if directorySQL(t, row) != disabled || directorySQL(t, clock) != current || witness() != current || !sealMatch("") || !sealMatch(subject) {
		t.Fatal("recovery did not restore disabled state")
	}
	if memory {
		if external {
			if peerBoot() != priorBoot || manager != launcherSample(t, retained) || proof() != retained {
				t.Fatal("missing latest launcher or proof")
			}
			t.Log("outside: latest standby and launcher recovered against external disabled cut")
		}
		if total {
			fresh := peerBoot()
			a := p.authorities.primary
			issuer := os.Getenv("TEI_OIDC_ISSUER")
			if peerID() != systemID || fresh == priorBoot || fresh == rewoundBoot || control() != late || anchor() != cut || checkpoint() != retained || peerCut() != retained || a.incarnation(t.Context(), issuer) != "" {
				t.Fatal("recovery must stay closed until verification")
			}
			if !regexp.MustCompile(`^[a-f0-9]{32}:[0-9]+[.][0-9]{6}$`).MatchString(fresh) || !regexp.MustCompile(`^[a-f0-9]{32}:[0-9]+[.][0-9]{6}$`).MatchString(priorBoot) || !regexp.MustCompile(`^[0-9]+[|][0-9a-f-]{36}$`).MatchString(retained) {
				t.Fatal("unexpected fixture cut")
			}
			// Only this isolated test supervisor has the independently verified disabled image.
			q := fmt.Sprintf("update boot_record set peer_boot='%s' where peer_boot='%s' and controller_ready() and exists(select from writer_checkpoint where cut_number::text||'|'||incarnation::text='%s')", fresh, priorBoot, retained)
			if fixtureSQL(t, "TEI_WITNESS_FIXTURE", "witness", q) != "UPDATE 1" || fixtureSQL(t, "TEI_WITNESS_FIXTURE", "witness", q) != "UPDATE 0" {
				t.Fatal("standby admission must be single use")
			}
			t.Log("total: restored disabled state still closed; verified standby readmission once, duplicate refused")
		}
		if control() != late || boot() != approved || peerCut() != checkpoint() || checkpoint() != retained || anchor() != cut || p.authorities.primary.incarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) == "" {
			t.Fatal("unverified recovered cut")
		}
		if !total && !external {
			t.Log("memory: recovered disabled controller and postmaster match retained standby")
		}
	} else if joint {
		// Test controller retained the disabled cut independently of both images.
		// Never derive approval from agreement between the two restored copies.
		if checkpoint() != retained || anchor() != cut || boot() != strings.TrimSuffix(approved, "|t|t")+"|f|f" || p.authorities.primary.incarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) != "" {
			t.Fatal("latest pair requires explicit admission")
		}
		if fixtureSQL(t, "TEI_WITNESS_FIXTURE", "witness", "update writer_boot set boot=current_setting('cluster_name'),started=pg_postmaster_start_time() where boot<>current_setting('cluster_name') and not pg_is_in_recovery()") != "UPDATE 1" || !strings.HasSuffix(boot(), "|t|t") || p.authorities.primary.incarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) == "" {
			t.Fatal("failed to admit verified disabled state")
		}
		t.Log("joint: latest pair refused until explicit admission against retained disabled cut")
	}
	if custodianVM {
		// The restored chain has passed admission. Remove only the reader's evidence,
		// preserving the external issuer row and the still-disabled account.
		admitted := func() bool {
			return p.authorities.primary.incarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) != ""
		}
		journal := func(q string) { fixtureSQL(t, "TEI_JOURNAL_FIXTURE", "issuer", q) }
		journal("alter table writer_checkpoint enable row level security")
		if !matches(retained, digest) || summitSQL("select count(*) from anchor_frontier") != "0" || admitted() {
			t.Fatal("missing external row did not close admission")
		}
		p.rejectStale(t, "missing-row", reject)
		journal("alter table writer_checkpoint disable row level security")
		if !admitted() {
			t.Fatal("external row not visible after restoring read access")
		}
		// Keep the connection failure local to the disposable read link.
		summitSQL("alter server anchor_read options (add port '1')")
		if admitted() {
			t.Fatal("unreachable evidence endpoint admitted")
		}
		p.rejectStale(t, "offline", reject)
		summitSQL("alter server anchor_read options (drop port)")
		if !matches(retained, digest) || !admitted() {
			t.Fatal("external evidence not restored")
		}
		t.Log("journal: disabled cut admitted again after each independent read fault")
	}
	if directorySQL(t, "update directory_account set enabled=true where subject='"+subject+"'") != "UPDATE 1" || directorySQL(t, clock) == current || directorySQL(t, clock) != witness() || !sealMatch("") || !sealMatch(subject) {
		t.Fatal("missing new activation")
	}
	if p.vm != nil {
		if silent && (anchor() == original || anchor() == cut) {
			t.Fatal("activation did not advance external generation")
		}
		if silent && p.authorities.primary.incarnation(t.Context(), os.Getenv("TEI_OIDC_ISSUER")) == "" {
			t.Fatal("recovered primary still unavailable to reader")
		}
		p.vm.reopen(t)
		if silent {
			p.vm.ready(t, p.appURL)
		}
		p.rejectStale(t, "enable", reject)
	} else {
		reject("enable")
	}
	if dual {
		p.vm.edge.restore(t)
	}
	p.rejectStale(t, "dormant", reject)
	if silent {
		p.vm.refreshTransport(t)
	}
	if onlineCount(t, "TEI_IDENTITY_FIXTURE") != count {
		t.Fatal("old login rows disappeared")
	}
	t.Logf("restored disabled state then re-enabled; retained %d online sessions", count)
}

// Consume a new serial sample after each restore, never one already in the log.
func launcherSample(t *testing.T, cut string) string {
	t.Helper()
	return processSample(t, cut, false)
}
func processSample(t *testing.T, cut string, appendVM bool) string {
	t.Helper()
	return sampleLauncher(t, cut, appendVM, "")
}
func sampleLauncher(t *testing.T, cut string, appendVM bool, watch string) string {
	t.Helper()
	dir := os.Getenv("TEI_STANDBY_DIR")
	if appendVM {
		dir = os.Getenv("TEI_FENCE_DIR")
	}
	if watch == "issuer" {
		dir = os.Getenv("TEI_ISSUER_DIR")
	}
	if watch == "volume" {
		dir = os.Getenv("TEI_VOLUME_DIR")
	}
	if watch == "custodian" {
		dir = os.Getenv("TEI_CUSTODIAN_DIR")
	}
	if watch == "scribe" {
		dir = os.Getenv("TEI_SCRIBE_DIR")
	}
	if watch == "recorder" {
		dir = os.Getenv("TEI_RECORDER_DIR")
	}
	if watch == "attestor" {
		dir = os.Getenv("TEI_ATTESTOR_DIR")
	}
	if watch == "sentinel" {
		dir = os.Getenv("TEI_SENTINEL_DIR")
	}
	if watch == "keeper" {
		dir = os.Getenv("TEI_KEEPER_DIR")
	}
	if watch == "watcher" {
		dir = os.Getenv("TEI_WATCHER_DIR")
	}
	if watch == "receipt" {
		dir = os.Getenv("TEI_RECEIPT_DIR")
	}
	if watch == "history" {
		dir = os.Getenv("TEI_HISTORY_DIR")
	}
	path := filepath.Join(dir, "console")
	f, err := os.Open(path)
	if err != nil {
		t.Fatal("standby console unavailable")
	}
	defer f.Close()
	if _, err = f.Seek(0, io.SeekEnd); err != nil {
		t.Fatal(err)
	}
	expected := strings.Split(cut, "|")[0]
	var seen string
	for i := 0; i < 80; i++ {
		time.Sleep(125 * time.Millisecond)
		b, err := io.ReadAll(f)
		if err != nil {
			t.Fatal(err)
		}
		seen += string(b)
		for _, line := range strings.Split(seen, "\n") {
			fields := strings.Fields(line)
			if watch != "" {
				if len(fields) == 5 && fields[0] == watch+"watch" && fields[4] == expected {
					t.Logf("%s watcher PID=%s socket=%s files=%s", watch, fields[2], fields[3], expected)
					return strings.Join(fields[1:4], "/")
				}
				continue
			}
			if appendVM {
				if len(fields) == 4 && fields[0] == "append" && fields[3] == expected {
					t.Logf("live append PID=%s observed files %s", fields[2], expected)
					return fields[1] + "/" + fields[2]
				}
				continue
			}
			if len(fields) == 4 && fields[0] == "manager" && fields[2] == "1" && fields[3] == expected {
				t.Logf("standby live launcher PID=1 observed cut %s", expected)
				return fields[1]
			}
		}
	}
	t.Fatal("missing live launcher sample")
	return ""
}

func snapshotPeer(t *testing.T, tag string) {
	t.Helper()
	if exec.CommandContext(t.Context(), "python3", "testdata/vm-monitor.py", os.Getenv("TEI_STANDBY_DIR"), "savevm", tag).Run() != nil {
		t.Fatalf("standby snapshot %s failed", tag)
	}
	t.Logf("standby QEMU savevm %s", tag)
}

// Observe the archive directly, outside the restored database.
func archiveReceipt(t *testing.T, key string, query func(string) string, number string) string {
	t.Helper()
	id := os.Getenv(key)
	if !regexp.MustCompile("^[a-f0-9]{64}$").MatchString(id) {
		t.Fatal("invalid append fixture")
	}
	path := query("select '/retention/'||cut_scope(issuer)||'-'||(" + number + ") from writer_checkpoint")
	if !regexp.MustCompile("^/retention/[a-f0-9]{64}-[1-9][0-9]*$").MatchString(path) {
		t.Fatal("invalid retained path")
	}
	b, err := exec.CommandContext(t.Context(), "docker", "exec", id, "cat", path).Output()
	if err != nil || len(b) != 64 {
		t.Fatal("independent receipt missing")
	}
	return string(b)
}

// Compare all audit and receipt fields across the two physical swaps without
// exposing identifiers or payloads in logs.
func applicationImage(t *testing.T) string {
	t.Helper()
	const stmt = `select encode(sha256(convert_to(jsonb_build_array(
 (select jsonb_agg(to_jsonb(a) order by id) from writer_audit a),
 (select jsonb_agg(to_jsonb(r) order by operation_id) from tei_update_receipts r)
 )::text,'UTF8')),'hex')`
	return fixtureSQL(t, "TEI_SURVIVOR_FIXTURE", "tei_fixture_legacy_a", stmt) + "|" + fixtureSQL(t, "TEI_SURVIVOR_FIXTURE", "tei_fixture_legacy_b", stmt)
}
