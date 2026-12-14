package runtime

import (
	"reflect"
	"sort"
	"strings"

	"tei/internal/permission"
)

// ProfileFromPermissions derives the sandbox profile from the declared
// permissions. The derivation covers what a declaration can express: network
// destinations and secret handles. It does not invent mounts or secret
// injections, which a declaration does not describe; those are reported as
// underived so a caller can supply them explicitly instead of assuming.
func ProfileFromPermissions(perms []permission.Spec) (SandboxProfile, []string) {
	profile := SandboxProfile{
		DenyNetworkByDefault:    true,
		DenyFilesystemByDefault: true,
	}
	notes := make([]string, 0, 2)
	for _, perm := range perms {
		switch perm.Kind {
		case permission.KindNetwork:
			if perm.Access == permission.AccessConnect {
				profile.NetworkAllowlist = append(profile.NetworkAllowlist, perm.Scope)
			}
		case permission.KindSecret:
			if perm.Access == permission.AccessRead {
				profile.SecretHandles = append(profile.SecretHandles, perm.Scope)
			}
		case permission.KindFilesystem:
			// A permission names a scope, not a host path and access mode, so the
			// mount cannot be derived from it.
			notes = append(notes, "filesystem: "+perm.Scope+" is declared, but mounts are not derived from a permission")
		}
	}
	sort.Strings(profile.NetworkAllowlist)
	sort.Strings(profile.SecretHandles)
	if len(profile.SecretHandles) > 0 {
		notes = append(notes, "secret injections are not derived from a permission; supply them explicitly")
	}
	return profile, notes
}

// hostProfileViolations checks the registry's validated lease against the
// declarations, then checks the physical policy against those bindings.
// Never include a resolved destination in a refusal or an access record.
func hostProfileViolations(spec SandboxSpec, req Request) []string {
	profile := spec.Profile
	if spec.ResourceLease == nil && req.ResourceLease == nil {
		if len(spec.Permissions) == 0 {
			return ProfilePolicyViolations(profile)
		}
		return profileExceedsDeclarations(profile, spec.Permissions, false)
	}
	const mismatch = "the network policy does not match the declared resource lease"
	lease := spec.ResourceLease
	if !reflect.DeepEqual(lease, req.ResourceLease) {
		return []string{"the request and sandbox resource leases differ"}
	}
	allowed := make(map[string]bool)
	for _, r := range lease.Resources {
		if r.Kind != permission.KindNetwork {
			continue
		}
		if r.Access != permission.AccessConnect || strings.TrimSpace(r.Scope) == "" || strings.TrimSpace(r.NetworkEndpoint) == "" || !declaresConnect(spec.Permissions, r.Scope) {
			return []string{mismatch}
		}
		allowed[r.NetworkEndpoint] = true
	}
	for _, endpoint := range profile.NetworkAllowlist {
		if !allowed[endpoint] {
			return []string{mismatch}
		}
	}
	// Only the local copy changes. The enforcer receives the physical allowlist.
	profile.NetworkAllowlist = nil
	return ProfileExceedsDeclarations(profile, spec.Permissions)
}

func declaresConnect(perms []permission.Spec, scope string) bool {
	for _, p := range perms {
		if p.Kind == permission.KindNetwork && p.Access == permission.AccessConnect && p.Scope == scope {
			return true
		}
	}
	return false
}

// ProfileExceedsDeclarations compares a logical profile with its declarations.
// Host launchers must check resolved destinations through the resource lease.
func ProfileExceedsDeclarations(profile SandboxProfile, perms []permission.Spec) []string {
	return profileExceedsDeclarations(profile, perms, true)
}

func profileExceedsDeclarations(profile SandboxProfile, perms []permission.Spec, nameScopes bool) []string {
	violations := ProfilePolicyViolations(profile)
	for _, scope := range profile.NetworkAllowlist {
		if !declaresConnect(perms, scope) {
			reason := "the network allowlist includes an undeclared destination"
			if nameScopes {
				reason = "the network allowlist names " + scope + ", which no declaration permits"
			}
			violations = append(violations, reason)
		}
	}
	// A handle or mount cannot be compared by name with a declared scope, but its
	// presence must be covered by a declaration of the same kind. An injected
	// secret with no declared secret permission is access nobody accepted.
	var secrets, files bool
	for _, perm := range perms {
		switch perm.Kind {
		case permission.KindSecret:
			if perm.Access == permission.AccessRead {
				secrets = true
			}
		case permission.KindFilesystem:
			files = true
		}
	}
	if (len(profile.SecretHandles) > 0 || len(profile.SecretInjections) > 0) && !secrets {
		violations = append(violations, "secrets are injected, but no secret permission is declared")
	}
	if len(profile.Mounts) > 0 && !files {
		violations = append(violations, "a mount is requested, but no filesystem permission is declared")
	}
	return violations
}

// ProfilePolicyViolations reports the policy itself: both defaults must deny.
// It is used when nothing is declared, so there is no allowlist to compare.
func ProfilePolicyViolations(profile SandboxProfile) []string {
	var violations []string
	if !profile.DenyNetworkByDefault {
		violations = append(violations, "the network policy does not deny by default")
	}
	if !profile.DenyFilesystemByDefault {
		violations = append(violations, "the filesystem policy does not deny by default")
	}
	return violations
}
