package runtime_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"tei/internal/core"
	"tei/internal/permission"
	pruntime "tei/internal/plugin/runtime"
	"tei/internal/resource"
)

// sandboxCleanupProbe simulates host adapters that either forget to return a
// teardown hook or report a partial failure with a valid rollback callback.
// It does not claim to enforce any operating-system policy.
type sandboxCleanupProbe struct {
	missing string
	fail    string
	applied []string
	cleaned []string
}

func (p *sandboxCleanupProbe) apply(label string) (pruntime.Cleanup, error) {
	p.applied = append(p.applied, label)
	if p.missing == label {
		return nil, nil
	}
	cleanup := func(context.Context) error {
		p.cleaned = append(p.cleaned, label)
		return nil
	}
	if p.fail == label {
		return cleanup, errors.New("partial host adapter failure")
	}
	return cleanup, nil
}

func (p *sandboxCleanupProbe) ApplyNetworkPolicy(context.Context, pruntime.NetworkPolicy) (pruntime.Cleanup, error) {
	return p.apply("network")
}
func (p *sandboxCleanupProbe) ApplyFilesystemPolicy(context.Context, pruntime.FilesystemPolicy) (pruntime.Cleanup, error) {
	return p.apply("filesystem")
}
func (p *sandboxCleanupProbe) InjectSecrets(context.Context, []pruntime.SecretInjection) (pruntime.Cleanup, error) {
	return p.apply("secret")
}

func TestHostSandboxRejectsMissingCleanupAndRollsBackEarlierAdapters(t *testing.T) {
	for _, tc := range []struct {
		name      string
		stage     string
		wantApply []string
		wantClean []string
	}{
		{name: "network", stage: "network", wantApply: []string{"network"}},
		{name: "filesystem", stage: "filesystem", wantApply: []string{"network", "filesystem"}, wantClean: []string{"network"}},
		{name: "secret", stage: "secret", wantApply: []string{"network", "filesystem", "secret"}, wantClean: []string{"filesystem", "network"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &sandboxCleanupProbe{missing: tc.stage}
			runner := &sandboxRunner{}
			host := pruntime.HostSandboxLauncher{
				Network: probe, Filesystem: probe, Secrets: probe, Runner: runner,
			}
			resp, err := host.Invoke(context.Background(), cleanupTestSpec(), pruntime.Request{})
			if err == nil || !strings.Contains(err.Error(), "provided no cleanup") {
				t.Fatalf("missing cleanup accepted: %v", err)
			}
			if strings.Contains(err.Error(), "secret-handle-canary") {
				t.Fatal("secret handle escaped into cleanup error")
			}
			if runner.called || resp.Status != "" {
				t.Fatal("runner was invoked despite missing cleanup")
			}
			if !reflect.DeepEqual(probe.applied, tc.wantApply) {
				t.Fatalf("applied=%v, want %v", probe.applied, tc.wantApply)
			}
			if !reflect.DeepEqual(probe.cleaned, tc.wantClean) {
				t.Fatalf("cleanup=%v, want %v", probe.cleaned, tc.wantClean)
			}
		})
	}
}

func TestHostSandboxCleansPartiallyAppliedAdapterOnError(t *testing.T) {
	for _, tc := range []struct {
		stage     string
		wantApply []string
		wantClean []string
	}{
		{stage: "network", wantApply: []string{"network"}, wantClean: []string{"network"}},
		{stage: "filesystem", wantApply: []string{"network", "filesystem"}, wantClean: []string{"filesystem", "network"}},
		{stage: "secret", wantApply: []string{"network", "filesystem", "secret"}, wantClean: []string{"secret", "filesystem", "network"}},
	} {
		t.Run(tc.stage, func(t *testing.T) {
			probe := &sandboxCleanupProbe{fail: tc.stage}
			runner := &sandboxRunner{}
			host := pruntime.HostSandboxLauncher{
				Network: probe, Filesystem: probe, Secrets: probe, Runner: runner,
			}
			resp, err := host.Invoke(context.Background(), cleanupTestSpec(), pruntime.Request{})
			wantReason := "partial host adapter failure"
			if tc.stage == "network" {
				wantReason = "network policy enforcement failed"
			}
			if err == nil || !strings.Contains(err.Error(), wantReason) {
				t.Fatalf("partial adapter error was dropped: %v", err)
			}
			if strings.Contains(err.Error(), "secret-handle-canary") {
				t.Fatal("secret handle escaped into cleanup error")
			}
			if runner.called || resp.Status != "" {
				t.Fatal("runner was invoked following partial adapter failure")
			}
			if !reflect.DeepEqual(probe.applied, tc.wantApply) {
				t.Fatalf("applied=%v, want %v", probe.applied, tc.wantApply)
			}
			if !reflect.DeepEqual(probe.cleaned, tc.wantClean) {
				t.Fatalf("cleanup=%v, want %v", probe.cleaned, tc.wantClean)
			}
		})
	}
}

func cleanupTestSpec() pruntime.SandboxSpec {
	return pruntime.SandboxSpec{
		Command: pruntime.ProcessCommand{Executable: "worker"},
		Profile: pruntime.SandboxProfile{
			DenyNetworkByDefault:    true,
			DenyFilesystemByDefault: true,
			SecretInjections: []pruntime.SecretInjection{{
				Scope:      "credential",
				ResourceID: core.MustCanonicalID("prod.secret"),
				Handle:     "secret-handle-canary",
				Delivery:   resource.SecretDeliveryEnvironment,
				Target:     "DB_CREDENTIAL",
			}},
		},
		Permissions: []permission.Spec{{Kind: permission.KindSecret, Access: permission.AccessRead, Scope: "credential"}},
	}
}

type networkErrorProbe struct {
	stage   string
	cleaned bool
	ran     bool
}

func (p *networkErrorProbe) ApplyNetworkPolicy(_ context.Context, policy pruntime.NetworkPolicy) (pruntime.Cleanup, error) {
	cleanup := func(context.Context) error {
		p.cleaned = true
		if p.stage == "cleanup" {
			return fmt.Errorf("remove %v", policy.Allowlist)
		}
		return nil
	}
	if p.stage == "enforcement" {
		return cleanup, fmt.Errorf("install %v: %w", policy.Allowlist, context.DeadlineExceeded)
	}
	return cleanup, nil
}
func (*networkErrorProbe) RefreshNetworkPolicy(_ context.Context, old, next pruntime.NetworkPolicy) error {
	return fmt.Errorf("replace %v with %v", old.Allowlist, next.Allowlist)
}
func (p *networkErrorProbe) InvokeSandboxed(ctx context.Context, _ pruntime.ProcessCommand, req pruntime.Request) (pruntime.Response, error) {
	p.ran = true
	if p.stage == "refresh" {
		_, err := req.LeaseController.Refresh(ctx)
		return pruntime.Response{}, err
	}
	return pruntime.Response{}, nil
}

type networkRotation struct{ lease resource.Lease }

func (c networkRotation) Current() resource.Lease                       { return c.lease }
func (c networkRotation) Renew(context.Context) (resource.Lease, error) { return c.lease, nil }
func (c networkRotation) Refresh(context.Context) (resource.Lease, error) {
	next := c.lease
	next.Resources = []resource.Resolved{c.lease.Resources[0]}
	next.Resources[0].NetworkEndpoint = "next.invalid:6543"
	return next, nil
}

func TestHostHidesNetworkAdapterDestinations(t *testing.T) {
	for _, stage := range []string{"enforcement", "refresh", "cleanup"} {
		t.Run(stage, func(t *testing.T) {
			p := &networkErrorProbe{stage: stage}
			host := pruntime.HostSandboxLauncher{Network: p, Filesystem: &fsEnforcer{}, Runner: p}
			lease := resource.Lease{ID: "orders", ExpiresAt: time.Now().Add(time.Hour).UTC().Format(time.RFC3339Nano), Resources: []resource.Resolved{{
				Kind: permission.KindNetwork, Access: permission.AccessConnect, Scope: "orders", ResourceID: core.MustCanonicalID("orders.db"), NetworkEndpoint: "old.invalid:6543",
			}}}
			spec := pruntime.SandboxSpec{Command: pruntime.ProcessCommand{Executable: "worker"}, Profile: pruntime.SandboxProfileForLease(&lease), ResourceLease: &lease, Permissions: []permission.Spec{{Kind: permission.KindNetwork, Access: permission.AccessConnect, Scope: "orders"}}}
			if stage == "refresh" {
				spec.LeaseController = networkRotation{lease}
			}
			_, err := host.Invoke(context.Background(), spec, pruntime.Request{ResourceLease: &lease, Permissions: spec.Permissions, LeaseController: spec.LeaseController})
			if err == nil || !strings.Contains(err.Error(), stage+" failed") || strings.Contains(err.Error(), ".invalid") {
				t.Fatal("expected only a stage-specific network error")
			}
			if !p.cleaned || p.ran != (stage != "enforcement") {
				t.Fatal("unexpected dispatch or cleanup")
			}
			if stage == "enforcement" && !errors.Is(err, context.DeadlineExceeded) {
				t.Fatal("deadline classification lost")
			}
		})
	}
}
