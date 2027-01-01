package migration

import (
	"errors"
	"strings"
	"testing"
)

func TestPendingRequiresAppliedAncestors(t *testing.T) {
	root := Definition{ID: "root", Database: "sales"}
	left := Definition{ID: "left", Database: "sales", Parents: []string{"root"}}
	right := Definition{ID: "right", Database: "sales", Parents: []string{"root"}}
	child := Definition{ID: "child", Database: "sales", Parents: []string{"left", "right"}}
	applied := func(d Definition) AppliedMigration {
		fp, err := Fingerprint(d)
		if err != nil {
			t.Fatal(err)
		}
		return AppliedMigration{Database: d.Database, ID: d.ID, State: AppliedSucceeded, Checksum: fp}
	}
	for _, tc := range []struct {
		name   string
		change func([]Definition, *HistorySnapshot)
	}{
		{"diamond", nil},
		{"ancestor missing", func(_ []Definition, h *HistorySnapshot) { h.Entries = h.Entries[1:] }},
		{"second parent missing", func(_ []Definition, h *HistorySnapshot) { h.Entries = h.Entries[:2] }},
		{"failed", func(_ []Definition, h *HistorySnapshot) { h.Entries[1].State = AppliedFailed }},
		{"empty checksum", func(_ []Definition, h *HistorySnapshot) { h.Entries[0].Checksum = "" }},
		{"diverged", func(_ []Definition, h *HistorySnapshot) { h.Entries[1].Checksum = "changed" }},
		{"other database", func(ds []Definition, _ *HistorySnapshot) { ds[0].Database = "other" }},
		{"cycle among ancestors", func(ds []Definition, h *HistorySnapshot) {
			ds[0].Parents = []string{"left"}
			h.Entries[0] = applied(ds[0])
		}},
		{"back to target", func(ds []Definition, h *HistorySnapshot) {
			ds[0].Parents = []string{"child"}
			h.Entries[0] = applied(ds[0])
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := []Definition{root, left, right, child}
			h := HistorySnapshot{Database: child.Database, Entries: []AppliedMigration{applied(root), applied(left), applied(right)}}
			if tc.change != nil {
				tc.change(ds, &h)
			}
			err := checkPendingDeclaration(child, ds, h)
			if tc.change == nil && err != nil || tc.change != nil && !errors.Is(err, ErrDeclarationRefused) {
				t.Fatalf("unexpected decision: %v", err)
			}
		})
	}
}

func TestAVersionIsNotAddedToAHistoryTheWorkspaceCannotAccountFor(t *testing.T) {
	first := Definition{ID: "1", Database: "sales"}
	fp, err := Fingerprint(first)
	if err != nil {
		t.Fatal(err)
	}
	ran := AppliedMigration{Database: "sales", ID: "1", State: AppliedSucceeded, Checksum: fp}
	for _, tc := range []struct {
		name    string
		history []AppliedMigration
		names   string
	}{
		{"empty", nil, ""},
		{"matching, with another version pending", []AppliedMigration{ran}, ""},
		{"not declared", []AppliedMigration{ran, {ID: "0", State: AppliedSucceeded, Checksum: "x"}}, "0 (this Workspace does not declare it)"},
		{"declared for another database only", []AppliedMigration{ran, {ID: "9", State: AppliedSucceeded, Checksum: "x"}}, "9 (this Workspace does not declare it)"},
		{"changed after it ran", []AppliedMigration{{ID: "1", State: AppliedSucceeded, Checksum: "x"}}, "1 (its declaration changed after it ran)"},
		{"failed", []AppliedMigration{{ID: "1", State: AppliedFailed, Checksum: fp}}, "1 (it is recorded as failed)"},
		{"no checksum", []AppliedMigration{{ID: "1", State: AppliedSucceeded}}, "1 (it is recorded without a checksum)"},
	} {
		for _, target := range []Definition{{ID: "2", Database: "sales"}, {ID: "2", Database: "sales", BasedOnActualFingerprint: "sha256:0"}} {
			t.Run(tc.name+"/based-on "+target.BasedOnActualFingerprint, func(t *testing.T) {
				declared := []Definition{first, target, {ID: "3", Database: "sales"}, {ID: "9", Database: "other"}}
				err := checkPendingDeclaration(target, declared, HistorySnapshot{Database: "sales", Entries: tc.history})
				if tc.names == "" && err != nil || tc.names != "" && (!errors.Is(err, ErrDeclarationRefused) || !strings.Contains(err.Error(), tc.names)) {
					t.Fatalf("unexpected decision: %v", err)
				}
				// Another Workspace does not help with a record that is itself unusable.
				byRecord := strings.Contains(tc.names, "is recorded")
				if err != nil && (strings.Contains(err.Error(), "Use a Workspace") == byRecord || strings.Contains(err.Error(), "Reconcile the history") != byRecord) {
					t.Fatalf("the advice does not fit the reason: %v", err)
				}
			})
		}
	}
}

func TestAVersionThatStatesNoOrderFollowsTheNames(t *testing.T) {
	declared := []Definition{{ID: "1", Database: "sales"}, {ID: "2", Database: "sales"}, {ID: "3", Database: "sales"}, {ID: "0", Database: "other"}}
	for _, tc := range []struct {
		name    string
		version Definition
		history []AppliedMigration
		names   string
	}{
		{"first", declared[0], nil, ""},
		{"next", declared[1], []AppliedMigration{{ID: "1", State: AppliedSucceeded}}, ""},
		{"earlier not applied", declared[1], nil, "Apply 1 first"},
		{"gap", declared[2], []AppliedMigration{{ID: "1", State: AppliedSucceeded}}, "Apply 2 first"},
		{"earlier left behind", declared[2], []AppliedMigration{{ID: "2", State: AppliedSucceeded}}, "version 1,"},
		{"earlier failed", declared[1], []AppliedMigration{{ID: "1", State: AppliedFailed}}, "version 1,"},
		{"later applied", declared[0], []AppliedMigration{{ID: "2", State: AppliedSucceeded}}, "version 2,"},
		{"later applied and no longer declared", declared[2], []AppliedMigration{{ID: "1", State: AppliedSucceeded}, {ID: "2", State: AppliedSucceeded}, {ID: "4", State: AppliedSucceeded}}, "version 4,"},
		{"names are text", Definition{ID: "9", Database: "sales"}, []AppliedMigration{{ID: "1", State: AppliedSucceeded}, {ID: "2", State: AppliedSucceeded}, {ID: "3", State: AppliedSucceeded}, {ID: "10", State: AppliedSucceeded}}, ""},
		{"parent", Definition{ID: "3", Database: "sales", Parents: []string{"1"}}, nil, ""},
		{"based-on", Definition{ID: "3", Database: "sales", BasedOnActualFingerprint: "sha256:0"}, nil, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := refuseUnstatedOrder(tc.version, declared, HistorySnapshot{Database: "sales", Entries: tc.history})
			if tc.names == "" && err != nil || tc.names != "" && (!errors.Is(err, ErrDeclarationRefused) || !strings.Contains(err.Error(), tc.names)) {
				t.Fatalf("unexpected decision: %v", err)
			}
			for _, other := range declared {
				if err != nil && strings.Contains(err.Error(), "Apply "+other.ID+" first") && refuseUnstatedOrder(other, declared, HistorySnapshot{Database: "sales", Entries: tc.history}) != nil {
					t.Fatalf("the advice names a version that is refused too: %v", err)
				}
			}
		})
	}
}
