package runtime_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"tei/internal/access"
	"tei/internal/core"
	"tei/internal/permission"
	"tei/internal/plugin"
	pruntime "tei/internal/plugin/runtime"
	"tei/internal/resource"
)

type recordingJournal struct {
	records []access.Record
	err     error
}

func (j *recordingJournal) Append(record access.Record) error {
	if j.err != nil {
		return j.err
	}
	j.records = append(j.records, record)
	return nil
}

func policyProfile() pruntime.SandboxProfile {
	return pruntime.SandboxProfile{DenyNetworkByDefault: true, DenyFilesystemByDefault: true}
}

func TestSandboxRecordsAnAllowedDecision(t *testing.T) {
	journal := &recordingJournal{}
	launcher := pruntime.HostSandboxLauncher{Network: &netEnforcer{}, Filesystem: &fsEnforcer{}, Secrets: &secretInjector{}, Runner: &sandboxRunner{}, Access: journal}
	spec := pruntime.SandboxSpec{
		Command:     pruntime.ProcessCommand{Executable: "worker"},
		Plugin:      plugin.Identity{ID: core.MustCanonicalID("tei.demo"), Version: "1.0.0"},
		Profile:     policyProfile(),
		Permissions: []permission.Spec{{Kind: permission.KindNetwork, Access: permission.AccessConnect, Scope: "db:5432"}},
	}
	if _, err := launcher.Invoke(context.Background(), spec, pruntime.Request{}); err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if len(journal.records) != 1 || !journal.records[0].Allowed {
		t.Fatalf("the allowed decision must be recorded: %+v", journal.records)
	}
	if journal.records[0].Capability != "tei.demo" {
		t.Fatalf("the record must name the capability: %+v", journal.records[0])
	}
}

func TestSandboxRecordsARefusalBeforeRefusing(t *testing.T) {
	journal := &recordingJournal{}
	launcher := pruntime.HostSandboxLauncher{Runner: &sandboxRunner{}, Access: journal}
	spec := pruntime.SandboxSpec{
		Command: pruntime.ProcessCommand{Executable: "worker"},
		Plugin:  plugin.Identity{ID: core.MustCanonicalID("tei.demo"), Version: "1.0.0"},
		Profile: pruntime.SandboxProfile{NetworkAllowlist: []string{"evil:6379"}},
	}
	if _, err := launcher.Invoke(context.Background(), spec, pruntime.Request{}); err == nil {
		t.Fatal("a profile without deny-by-default must be refused")
	}
	if len(journal.records) != 1 || journal.records[0].Allowed || len(journal.records[0].Missing) == 0 {
		t.Fatalf("the refused decision must be recorded with its reasons: %+v", journal.records)
	}
}

func TestSandboxChecksResolvedNetworkBeforeDispatch(t *testing.T) {
	const endpoint = "private.invalid:6543"
	const extra = "other.invalid:6543"
	for _, tc := range []struct {
		name   string
		change func(*pruntime.SandboxSpec, *pruntime.Request)
	}{
		{"declared", nil},
		{"additional destination", func(s *pruntime.SandboxSpec, _ *pruntime.Request) {
			s.Profile.NetworkAllowlist = append(s.Profile.NetworkAllowlist, extra)
		}},
		{"logical name as destination", func(s *pruntime.SandboxSpec, _ *pruntime.Request) { s.Profile.NetworkAllowlist = []string{"orders"} }},
		{"wrong scope", func(s *pruntime.SandboxSpec, _ *pruntime.Request) { s.ResourceLease.Resources[0].Scope = "other" }},
		{"wrong access", func(s *pruntime.SandboxSpec, _ *pruntime.Request) {
			s.ResourceLease.Resources[0].Access = permission.AccessRead
		}},
		{"missing declaration", func(s *pruntime.SandboxSpec, _ *pruntime.Request) { s.Permissions = nil }},
		{"empty endpoint", func(s *pruntime.SandboxSpec, _ *pruntime.Request) {
			s.ResourceLease.Resources[0].NetworkEndpoint = ""
			s.Profile.NetworkAllowlist = []string{""}
		}},
		{"missing request lease", func(_ *pruntime.SandboxSpec, r *pruntime.Request) { r.ResourceLease = nil }},
		{"stale request", func(_ *pruntime.SandboxSpec, r *pruntime.Request) {
			old := *r.ResourceLease
			old.Revision--
			r.ResourceLease = &old
		}},
		{"no lease", func(s *pruntime.SandboxSpec, r *pruntime.Request) { s.ResourceLease = nil; r.ResourceLease = nil }},
		{"default allow", func(s *pruntime.SandboxSpec, _ *pruntime.Request) { s.Profile.DenyNetworkByDefault = false }},
		{"extra secret", func(s *pruntime.SandboxSpec, _ *pruntime.Request) {
			s.Profile.SecretHandles = []string{"vault://example"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			journal, net, fs, runner := &recordingJournal{}, &netEnforcer{}, &fsEnforcer{}, &sandboxRunner{}
			launcher := pruntime.HostSandboxLauncher{Network: net, Filesystem: fs, Runner: runner, Access: journal}
			lease := &resource.Lease{ID: "lease", Revision: 2, Resources: []resource.Resolved{{Kind: permission.KindNetwork, Access: permission.AccessConnect, Scope: "orders", ResourceID: core.MustCanonicalID("orders.db"), NetworkEndpoint: endpoint}}}
			spec := pruntime.SandboxSpec{Command: pruntime.ProcessCommand{Executable: "worker"}, Permissions: []permission.Spec{{Kind: permission.KindNetwork, Access: permission.AccessConnect, Scope: "orders"}}, ResourceLease: lease, Profile: pruntime.SandboxProfileForLease(lease)}
			req := pruntime.Request{ResourceLease: lease, Permissions: spec.Permissions}
			if tc.change != nil {
				tc.change(&spec, &req)
			}
			_, err := launcher.Invoke(context.Background(), spec, req)
			want := tc.change == nil
			if (err == nil) != want || net.called != want || fs.called != want || runner.called != want || len(journal.records) != 1 || journal.records[0].Allowed != want {
				t.Fatalf("unexpected dispatch or decision: %v %+v", err, journal.records)
			}
			if want {
				if !slices.Equal(net.policy.Allowlist, []string{endpoint}) || !net.policy.DenyByDefault {
					t.Fatal("the enforcer must receive the resolved destination")
				}
				return
			}
			reasons := strings.Join(journal.records[0].Missing, " ")
			if reasons == "" || strings.Contains(err.Error()+reasons, ".invalid") {
				t.Fatal("expected a refusal reason without physical destinations")
			}
		})
	}
}
