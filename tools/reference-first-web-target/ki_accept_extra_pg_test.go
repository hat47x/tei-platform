package main

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tei/internal/workspace"
)

// A2b: another application declares the same capability, source and target.
func kiSameTransitionElsewhere(t *testing.T) string {
	t.Helper()
	root := normalStartTransitionWorkspace(t)
	app, err := os.ReadFile(filepath.Join(root, "applications", "order-entry", "application.tei"))
	if err != nil {
		t.Fatal(err)
	}
	for path, content := range map[string]string{
		"application.tei": strings.Replace(string(app), "application order_entry", "application order_other", 1),
		"patterns/approve-record.tei": `pattern order_other.approve_record record {
    data sales.order
    interaction {
        item sales.order.order_id
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`,
		"patterns/approve.tei": `pattern order_other.approve command {
    capability sales.order.approve_reference
    transition sales.order.status from draft -> approved
    interaction {
        command sales.order.approve_reference {
            input order_id sales.order.order_id
            input status sales.order.status
        }
    }
}
`,
		"realizations/approve.tei": "realize sales.order.approve_reference with custom go\n",
	} {
		full := filepath.Join(root, "applications", "order-other", filepath.FromSlash(path))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, a := range loaded.World.Applications {
		for _, p := range a.Patterns {
			found = found || (string(a.ID) == "order_other" && p.Transition != nil && p.Transition.From == "draft" && p.Transition.To == "approved")
		}
	}
	if !found {
		t.Fatal("fixture: the second application declares no transition")
	}
	return root
}

func TestKiA2bSameTransitionInAnotherApplicationDoesNotBlockTheHost(t *testing.T) {
	db, independent := kiDB(t)
	root := kiSameTransitionElsewhere(t)
	update := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil).update
	config, authz, key, csrf := normalStartCommandConfig(t, root)
	rewriteDeclaredOperation(t, config, normalStartTransitionOperation, normalStartTransitionOperation)
	appendAuthorizationRule(t, authz, normalStartTransitionOperation)
	chain := kiStart(t, root, authz, []string{normalStartTransitionOperation}, []string{config})
	sender := guardWiringFixture{update: update, sessionKey: key, csrfIssuer: csrf}
	body := map[string]any{"order_id": "1001", "expectedVersion": "1"}
	for _, tc := range []struct {
		stored string
		ok     bool
	}{{"draft", true}, {"cancelled", false}} {
		t.Run(tc.stored, func(t *testing.T) {
			setGuardOrder(t, db, tc.stored, nil, 1)
			before := guardRows(t, independent)
			code, answer := sender.send(t, chain.app, body)
			t.Logf("OBSERVED status=%d answer=%+v", code, answer)
			if tc.ok {
				if code != http.StatusOK || answer.Status != "applied" {
					t.Errorf("want 200 applied; stderr=%s", chain.stderr.String())
				}
				kiSame(t, independent, "A2b", kiApplied(before, "approved"))
				return
			}
			if code != http.StatusConflict {
				t.Errorf("want 409")
			}
			kiSame(t, independent, "A2b", before)
		})
	}
}

// The kind of conflict names what differs, whatever the spelling of the version.
func TestKiConflictKindFollowsTheIntegerVersion(t *testing.T) {
	db, independent := kiDB(t)
	root := normalStartGuardedWorkspace(t, true)
	approve := buildGuardWiring(t, root, normalStartTransitionOperation, normalStartTransitionAction, db, nil).update
	cancel := buildGuardWiring(t, root, guardCancelOperation, guardCancelAction, db, nil).update
	a, c, authz, key, csrf := multiOperationConfigs(t, root)
	chain := kiStart(t, root, authz, []string{normalStartTransitionOperation, guardCancelOperation}, []string{a, c})
	for _, op := range []struct {
		name, right, wrong string
		sender             guardWiringFixture
	}{
		{"guarded", "approved", "draft", guardWiringFixture{update: cancel, sessionKey: key, csrfIssuer: csrf}},
		{"plain", "draft", "cancelled", guardWiringFixture{update: approve, sessionKey: key, csrfIssuer: csrf}},
	} {
		for _, tc := range []struct {
			name, state, version string
			stored               int
			want                 string
		}{
			{"wrong state 1", op.wrong, "1", 1, "expected-state"},
			{"wrong state 01", op.wrong, "01", 1, "expected-state"},
			{"wrong state +1", op.wrong, "+1", 1, "expected-state"},
			{"old version 1", op.right, "1", 2, "row-version"},
			{"old version 01", op.right, "01", 2, "row-version"},
		} {
			t.Run(op.name+"/"+tc.name, func(t *testing.T) {
				setGuardOrder(t, db, tc.state, nil, tc.stored)
				before := guardRows(t, independent)
				code, answer := op.sender.send(t, chain.app, map[string]any{"order_id": "1001", "expectedVersion": tc.version})
				t.Logf("OBSERVED status=%d answer=%+v", code, answer)
				if code != http.StatusConflict || string(answer.Conflict) != tc.want {
					t.Errorf("got %d %q, want 409 %q", code, answer.Conflict, tc.want)
				}
				kiSame(t, independent, "conflict kind", before)
			})
		}
	}
}
