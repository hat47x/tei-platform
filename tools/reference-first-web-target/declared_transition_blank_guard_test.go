//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

// blankGuardWorkspace is the public guarded composition whose cancel guard asks
// "no payment instruction" through an operator that reads SQL NULL as an empty
// text and is implemented by tei.text.blank. Only the guard rule changes; the
// meaning of the presence operators stays what it was.
func blankGuardWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartGuardedWorkspace(t, true)
	replace := func(path, old, replacement string) {
		t.Helper()
		full := filepath.Join(root, filepath.FromSlash(path))
		raw, err := os.ReadFile(full)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(string(raw), old) != 1 {
			t.Fatalf("%s does not hold %q exactly once", path, old)
		}
		if err := os.WriteFile(full, []byte(strings.Replace(string(raw), old, replacement, 1)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	replace("semantic/sales/order-guard.tei.md",
		"rule sales.order.cancel_without_payment_instruction:\n  sales.order.payment_instruction_no is sales.line_is_absent\n",
		"operator sales.no_instruction:\n  takes value: text absent as empty\n\n"+
			"rule sales.order.cancel_without_payment_instruction:\n  sales.order.payment_instruction_no is sales.no_instruction\n")
	replace("tei.workspace.yaml",
		"  - operator: sales.line_is_absent\n    use: tei.presence.is-absent\n",
		"  - operator: sales.line_is_absent\n    use: tei.presence.is-absent\n"+
			"  - operator: sales.no_instruction\n    use: tei.text.blank\n")
	return root
}

// blankGuardDB prepares the tables with the given column type BEFORE it opens
// the connection the test hands to the Host. A connection that already prepared
// the read would answer its next read with an error after the type change.
func blankGuardDB(t *testing.T, columnType string) *sql.DB {
	t.Helper()
	setup := normalStartDB(t)
	normalStartLineTables(t, setup)
	if _, err := setup.Exec(`alter table public.orders alter column payment_instruction_no type ` + columnType); err != nil {
		t.Fatal(err)
	}
	return normalStartDB(t)
}

// Every expectation below is written from the stored value, not from an earlier
// run: NULL, an empty text and U+0020 only are "no instruction" (applied); any
// other character is an instruction (422, nothing written). A success changes
// the status and the row version only, so the stored spelling of "no
// instruction" is not normalized.
func TestTheNormalHostCancelsWhenTheStoredInstructionIsBlank(t *testing.T) {
	root := blankGuardWorkspace(t)
	for _, columnType := range []string{"varchar", "char(7)"} {
		t.Run(columnType, func(t *testing.T) {
			db := blankGuardDB(t, columnType)
			independent := guardIndependentDB(t)
			fixture := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil)
			chain := startNormalGuardChain(t, fixture, root)
			for _, tc := range []struct {
				name    string
				stored  any
				version string // the caller's version; the stored one is 4
				status  int
				code    string
				clash   string
			}{
				{"NULL", nil, "4", http.StatusOK, "", ""},
				{"empty text", "", "4", http.StatusOK, "", ""},
				{"seven blanks", "       ", "4", http.StatusOK, "", ""},
				{"instruction", "PI-100", "4", http.StatusUnprocessableEntity, "TRANSITION_GUARD_NOT_SATISFIED", ""},
				{"tab", "\t", "4", http.StatusUnprocessableEntity, "TRANSITION_GUARD_NOT_SATISFIED", ""},
				{"full-width space", "\u3000", "4", http.StatusUnprocessableEntity, "TRANSITION_GUARD_NOT_SATISFIED", ""},
				{"leading blank before an instruction", " PI-1", "4", http.StatusUnprocessableEntity, "TRANSITION_GUARD_NOT_SATISFIED", ""},
				{"seven blanks and an old version", "       ", "3", http.StatusConflict, "", webcomposition.ConflictRowVersion},
				{"instruction and an old version", "PI-100", "3", http.StatusConflict, "", webcomposition.ConflictRowVersion},
			} {
				t.Run(tc.name, func(t *testing.T) {
					setGuardOrder(t, db, "approved", tc.stored, 4)
					before := guardRows(t, independent)
					want := guardCopyRows(before)
					code, answer := fixture.send(t, chain.appURL, map[string]any{"order_id": "1001", "expectedVersion": tc.version})
					if code != tc.status || (tc.code != "" && answer.Code != tc.code) || answer.Conflict != tc.clash {
						t.Errorf("status=%d answer=%+v, want %d %s %s; stderr=%s", code, answer, tc.status, tc.code, tc.clash, chain.hostStderr.String())
					}
					if tc.status == http.StatusOK {
						if answer.Status != "applied" {
							t.Errorf("answer=%+v, want applied", answer)
						}
						want["order|1001"]["status"] = "cancelled"
						want["order|1001"]["row_version"] = float64(5)
					}
					if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
						t.Errorf("the database differs from the independent expectation:\n got %v\nwant %v", got, want)
					}
				})
			}
		})
	}
}

// The value the guard read is a condition of the same UPDATE. When another
// connection changes the stored value after the read and keeps the row version,
// the save conflicts, also when both spellings mean "no instruction".
func TestABlankInstructionChangedAfterTheGuardReadConflictsInTheSameUpdate(t *testing.T) {
	root := blankGuardWorkspace(t)
	for _, columnType := range []string{"varchar", "char(7)"} {
		db := blankGuardDB(t, columnType)
		independent := guardIndependentDB(t)
		for _, tc := range []struct {
			name          string
			read, changed any
		}{
			{"blanks to an instruction", "       ", "PI-100"},
			{"empty to an instruction", "", "PI-100"},
			{"NULL to an instruction", nil, "PI-100"},
			{"NULL to blanks", nil, "       "},
			{"blanks to NULL", "       ", nil},
		} {
			t.Run(columnType+"/"+tc.name, func(t *testing.T) {
				setGuardOrder(t, db, "approved", tc.read, 4)
				ran := 0
				raced := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, func() {
					ran++
					if _, err := independent.Exec(`update public.orders set payment_instruction_no=$1 where order_id=1001`, tc.changed); err != nil {
						t.Errorf("change the stored value: %v", err)
					}
				})
				server := httptest.NewServer(raced.wiring.Handler)
				defer server.Close()
				before := guardRows(t, independent)
				code, answer := raced.send(t, server.URL, map[string]any{
					"order_id": "1001", "expectedVersion": "4", "workspaceRevision": raced.revision,
				})
				if ran != 1 {
					t.Fatalf("the change between the read and the save ran %d times, want 1; status=%d answer=%+v", ran, code, answer)
				}
				if code != http.StatusConflict || answer.Conflict != webcomposition.ConflictExpectedState {
					t.Errorf("status=%d answer=%+v, want 409 expected-state", code, answer)
				}
				got := guardRows(t, independent)
				if got["order|1001"]["status"] != "approved" || got["order|1001"]["row_version"] != float64(4) {
					t.Errorf("the conflicting save was written: %v", got["order|1001"])
				}
				delete(got["order|1001"], "payment_instruction_no")
				delete(before["order|1001"], "payment_instruction_no")
				if !reflect.DeepEqual(got, before) {
					t.Errorf("another value changed:\n got %v\nwant %v", got, before)
				}
			})
		}
	}
}

const (
	reapplyOperation = "order_entry.reapply_order_reference"
	reapplyRoute     = "/orders/reapply-reference"
)

// sharedCapabilityWorkspace declares a second transition that uses the SAME
// capability as the approval but its own route, source and fixed target.
func sharedCapabilityWorkspace(t *testing.T) string {
	t.Helper()
	root := normalStartTransitionWorkspace(t)
	content := `pattern order_entry.reapply_order_reference command {
    capability sales.order.approve_reference
    transition sales.order.status from approved -> draft
    interaction {
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
            bind http-api {
                route "/orders/reapply-reference"
                method post
                body json
            }
        }
    }
}
`
	if err := os.WriteFile(filepath.Join(root, "applications", "order-entry", "patterns", "reapply-order-reference.tei"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

// Two operations share one capability. A request to one declared route must run
// that operation, also when the application was generated for it alone.
func TestOperationsSharingOneCapabilityReachTheirOwnDeclaredRoute(t *testing.T) {
	db := normalStartDB(t)
	normalStartLineTables(t, db)
	independent := guardIndependentDB(t)
	root := sharedCapabilityWorkspace(t)
	approve := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil)
	reapply := buildGuardWiring(t, root, reapplyOperation, reapplyOperation, db, nil)
	if approve.update.Route != "/orders/approve-reference" || reapply.update.Route != reapplyRoute {
		t.Fatalf("derived routes: approve=%s reapply=%s", approve.update.Route, reapply.update.Route)
	}
	// One Host serves both operations from one session configuration.
	base, authzPath, sessionKey, issuer := normalStartCommandConfig(t, root)
	raw, err := os.ReadFile(base)
	if err != nil {
		t.Fatal(err)
	}
	var configs []string
	for _, operationID := range []string{normalStartTransitionOperation, reapplyOperation} {
		path := filepath.Join(t.TempDir(), "declared-update.json")
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		rewriteDeclaredOperation(t, path, operationID, operationID)
		appendAuthorizationRule(t, authzPath, operationID)
		configs = append(configs, path)
	}
	approve.sessionKey, approve.csrfIssuer = sessionKey, issuer
	reapply.sessionKey, reapply.csrfIssuer = sessionKey, issuer

	for _, tc := range []struct {
		name       string
		operations []string
	}{
		{"both operations", []string{normalStartTransitionOperation, reapplyOperation}},
		{"both operations, reversed", []string{reapplyOperation, normalStartTransitionOperation}},
		{"the second operation alone", []string{reapplyOperation}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			appURL := startSharedCapabilityChain(t, root, authzPath, configs, tc.operations)
			check := func(sender guardWiringFixture, from string, version, status int, to string) {
				t.Helper()
				setGuardOrder(t, db, from, nil, version)
				want := guardCopyRows(guardRows(t, independent))
				code, answer := sender.send(t, appURL, map[string]any{"order_id": "1001", "expectedVersion": "4"})
				if code != status {
					t.Errorf("%s from %s: status=%d answer=%+v, want %d", sender.update.Operation, from, code, answer, status)
				}
				if status == http.StatusOK {
					want["order|1001"]["status"] = to
					want["order|1001"]["row_version"] = float64(version + 1)
				}
				if got := guardRows(t, independent); !reflect.DeepEqual(got, want) {
					t.Errorf("%s from %s:\n got %v\nwant %v", sender.update.Operation, from, got["order|1001"], want["order|1001"])
				}
			}
			check(reapply, "approved", 4, http.StatusOK, "draft")
			check(reapply, "draft", 4, http.StatusConflict, "")
			if len(tc.operations) == 2 {
				check(approve, "draft", 4, http.StatusOK, "approved")
				check(approve, "approved", 4, http.StatusConflict, "")
			}
		})
	}
}

func startSharedCapabilityChain(t *testing.T, root, authzPath string, configs, operationIDs []string) string {
	t.Helper()
	repo := filepath.Clean(filepath.Join(referenceWorkspacePath(t), "..", ".."))
	bin := t.TempDir()
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	build := func(name, source string) string {
		t.Helper()
		out := filepath.Join(bin, name+suffix)
		command := exec.Command("go", "build", "-o", out, source)
		command.Dir = repo
		if raw, err := command.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", source, err, raw)
		}
		return out
	}
	var stderr bytes.Buffer
	start := func(address, binary string, env []string, args ...string) {
		t.Helper()
		process := exec.Command(binary, args...)
		process.Env = append(os.Environ(), env...)
		process.Stderr = &stderr
		if err := process.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_ = process.Process.Kill()
			_, _ = process.Process.Wait()
		})
		waitHTTPWithStderr(t, "http://"+address+"/healthz", 25*time.Second, &stderr)
	}
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	hostAddress := freeLoopbackAddress(t)
	hostArgs := []string{
		"-workspace", root, "-application", "order_entry",
		"-baseline-id", testBaselineID, "-baseline-revision", testBaselineRevision,
		"-target-revision", testTargetRevision, "-listen", hostAddress,
		"-legacy-users", legacyFixturePath(t, "users.json"),
		"-legacy-authorization", authzPath, "-serve-read-from-db",
	}
	for _, config := range configs {
		hostArgs = append(hostArgs, "-declared-update-config", config)
	}
	start(hostAddress, build("host", "./tools/reference-first-web-target"), []string{"TEI_WEB_READ_PG_DSN=" + dsn}, hostArgs...)

	dest := filepath.Join(bin, "app")
	args := []string{"target", "-workspace", root, "-out", dest, "-module", "example.com/shared-capability-proof",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres"}
	for _, operationID := range operationIDs {
		args = append(args, "-operation", operationID)
	}
	out, err := exec.Command(build("tei", "./cmd/tei"), append(args, "-build", "-no-checkout")...).CombinedOutput()
	if err != nil {
		t.Fatalf("tei target: %v\n%s", err, out)
	}
	var envelope struct {
		OK     bool `json:"ok"`
		Result struct {
			BinaryPath string `json:"binaryPath"`
		} `json:"result"`
	}
	if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK || envelope.Result.BinaryPath == "" {
		t.Fatalf("tei target did not answer an OK envelope: %v\n%s", err, out)
	}
	generated, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(bin, "generated.exe")
	if err := os.WriteFile(app, generated, 0o700); err != nil {
		t.Fatal(err)
	}
	appAddress := freeLoopbackAddress(t)
	start(appAddress, app, []string{"TEI_TARGET_ADDR=" + appAddress, "TEI_TARGET_PG_DSN=" + dsn, "TEI_TARGET_HOST_URL=http://" + hostAddress}, "-serve")
	return "http://" + appAddress
}
