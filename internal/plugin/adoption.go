package plugin

import (
	"fmt"
	"sort"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/permission"
)

// PackageAdoptionSchemaVersion identifies the read-only adoption projection
// produced by CheckPackageAdoption.
const PackageAdoptionSchemaVersion = "tei.plugin-package.adoption/v0"

// Adoption blockers. They answer "what stops this package from being adopted in
// this environment", one fact per code. None of them is an installation, an
// enablement or an execution grant.
const (
	AdoptionPackageRefused          = "ADOPTION_PACKAGE_REFUSED"
	AdoptionPackageAlreadyDeclared  = "ADOPTION_PACKAGE_ALREADY_DECLARED"
	AdoptionEnvironmentNotSelecting = "ADOPTION_ENVIRONMENT_DOES_NOT_SELECT"
	AdoptionMajorIncompatible       = "ADOPTION_MAJOR_INCOMPATIBLE"
	AdoptionDependencyUnresolved    = "ADOPTION_DEPENDENCY_UNRESOLVED"
	AdoptionDependencyCycle         = "ADOPTION_DEPENDENCY_CYCLE"
	AdoptionTransitiveIncompatible  = "ADOPTION_TRANSITIVE_INCOMPATIBLE"
	AdoptionRequirementInvalid      = "ADOPTION_REQUIREMENT_INVALID"
	AdoptionPermissionMissing       = "ADOPTION_PERMISSION_NOT_GRANTED"
	AdoptionRuntimeUnsupported      = "ADOPTION_RUNTIME_UNSUPPORTED"
)

// AdoptionBlockers lists every blocker code in report order. `tei commands`
// advertises the same set, so a caller learns the vocabulary before reading a
// report.
var AdoptionBlockers = []string{
	AdoptionPackageRefused,
	AdoptionPackageAlreadyDeclared,
	AdoptionEnvironmentNotSelecting,
	AdoptionMajorIncompatible,
	AdoptionDependencyUnresolved,
	AdoptionDependencyCycle,
	AdoptionTransitiveIncompatible,
	AdoptionRequirementInvalid,
	AdoptionPermissionMissing,
	AdoptionRuntimeUnsupported,
}

// AdoptionBlocker is one reason the package cannot be adopted as declared. It
// carries the resolver's own code beside the adoption code where one exists, so
// the two vocabularies are never collapsed into one.
type AdoptionBlocker struct {
	Code         string `json:"code"`
	ResolverCode string `json:"resolverCode,omitempty"`
	Subject      string `json:"subject,omitempty"`
	Message      string `json:"message"`
}

// AdoptionPermission is one permission the package requires and whether this
// environment already grants it. A missing grant is reported, not assumed.
type AdoptionPermission struct {
	CapabilityKind string `json:"capabilityKind"`
	CapabilityID   string `json:"capabilityId"`
	Permission     string `json:"permission"`
	Granted        bool   `json:"granted"`
}

// AdoptionSelection is how this environment names the package, if at all.
type AdoptionSelection struct {
	// Selected reports whether the environment selects this plugin id at all.
	Selected bool `json:"selected"`
	// RequiredMajor is the major the environment demands when it selects the id.
	RequiredMajor int `json:"requiredMajor,omitempty"`
	// PackageMajor is the major the package declares.
	PackageMajor int `json:"packageMajor,omitempty"`
	// MajorCompatible reports whether the package major satisfies the selection.
	MajorCompatible bool `json:"majorCompatible"`
}

// PackageAdoption is the read-only answer to "would this exact package be
// usable in this environment", derived from the existing resolver and the
// environment's own permission grants.
type PackageAdoption struct {
	SchemaVersion string `json:"schemaVersion"`
	Environment   string `json:"environment"`
	// Plugin and Version are the package identity, repeated here so a caller
	// reading a batch of reports does not have to join them.
	Plugin  string `json:"plugin,omitempty"`
	Version string `json:"version,omitempty"`
	// Adoptable reports that every attempted check passed. It is a statement
	// about declaration and resolution only.
	Adoptable bool              `json:"adoptable"`
	Selection AdoptionSelection `json:"selection"`
	// ResolvedPlugins and ResolvedCapabilities are what the resolver returns for
	// this environment once the package is added to its catalog. They are the
	// resolver's answer, not a second selection.
	ResolvedPlugins      []Identity `json:"resolvedPlugins,omitempty"`
	ResolvedCapabilities int        `json:"resolvedCapabilities"`
	// Permissions lists every permission the package's capabilities require.
	Permissions []AdoptionPermission `json:"permissions"`
	// Blockers is the ordered list of refusals; empty means every attempted
	// check passed.
	Blockers []AdoptionBlocker `json:"blockers"`
	// Checked and NotChecked name the checks that were and were not attempted,
	// so a clean report cannot be read as covering the unchecked ones.
	Checked    []string `json:"checked"`
	NotChecked []string `json:"notChecked"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// adoptionNotEstablished is reported with every result, including a clean one.
var adoptionNotEstablished = []string{
	"provider-binding-coverage",
	"workspace-declaration",
	"build-execution",
	"publication-or-origin",
	"publisher-signature",
	"contract-conformance",
	"consumer-adoption",
	"runtime-authority",
	"install-or-enable",
}

// CheckPackageAdoption reports whether the package could be adopted into env
// as declared.
//
// The question is deliberately narrow. It takes the package's own definition,
// adds it to the caller's catalog, and asks the existing resolver whether the
// environment still resolves. It then compares the package's required
// permissions against the environment's grants. It reads no file, writes no
// file, starts no plugin and installs nothing.
//
// Provider bindings (database instances, features, deployment executors,
// observation and evidence providers) are NOT evaluated here: those are the
// Workspace validator's rules, and re-deriving them would create a second rule
// engine. They are named in NotChecked so a caller knows to declare the plugin
// in a Workspace and run `tei validate`.
func CheckPackageAdoption(verification PackageVerification, catalog Catalog, env environment.Environment) PackageAdoption {
	out := PackageAdoption{
		SchemaVersion:  PackageAdoptionSchemaVersion,
		Environment:    string(env.ID),
		Permissions:    []AdoptionPermission{},
		Blockers:       []AdoptionBlocker{},
		Checked:        []string{},
		NotChecked:     []string{"provider-binding-coverage", "workspace-declaration"},
		NotEstablished: append([]string(nil), adoptionNotEstablished...),
	}
	if verification.Plugin != nil {
		out.Plugin = string(verification.Plugin.ID)
		out.Version = verification.Plugin.Version
	}

	// A package that failed its own byte-level verification is not adopted on
	// the strength of its decoded definition.
	if !verification.Verified || verification.Plugin == nil {
		out.Blockers = append(out.Blockers, AdoptionBlocker{
			Code:    AdoptionPackageRefused,
			Message: "the package bytes did not pass verification, so nothing is derived from them",
		})
		return out
	}

	definition := definitionFromVerification(verification)
	out.Checked = append(out.Checked, "environment-selection", "dependency-resolution", "permission-grants", "runtime-kind")

	// 0. The catalog may already carry this exact identity. Adding the package
	// again would make resolution ambiguous rather than adopt the new bytes, so
	// the caller must decide which one wins; this check never picks.
	for _, existing := range catalog.Plugins {
		if existing.ID != definition.ID || existing.Version != definition.Version {
			continue
		}
		if DefinitionFingerprint(existing) == DefinitionFingerprint(definition) {
			out.Blockers = append(out.Blockers, AdoptionBlocker{
				Code:    AdoptionPackageAlreadyDeclared,
				Subject: string(definition.ID),
				Message: fmt.Sprintf(
					"%s@%s is already declared with the same definition, so this package adds nothing",
					definition.ID, definition.Version),
			})
			sort.SliceStable(out.Blockers, func(i, j int) bool {
				return out.Blockers[i].Code < out.Blockers[j].Code
			})
			return out
		}
		out.Blockers = append(out.Blockers, AdoptionBlocker{
			Code:    AdoptionPackageAlreadyDeclared,
			Subject: string(definition.ID),
			Message: fmt.Sprintf(
				"%s@%s is already declared with a different definition; choosing between them is not this check's decision",
				definition.ID, definition.Version),
		})
		sort.SliceStable(out.Blockers, func(i, j int) bool {
			return out.Blockers[i].Code < out.Blockers[j].Code
		})
		return out
	}

	// 1. How the environment names this package.
	selection := environmentSelection(catalog, env, definition.ID, definition.Version)
	out.Selection = selection
	if !selection.Selected {
		out.Blockers = append(out.Blockers, AdoptionBlocker{
			Code:    AdoptionEnvironmentNotSelecting,
			Subject: string(definition.ID),
			Message: fmt.Sprintf("environment %s does not select plugin %s, so adding the package alone changes nothing", env.ID, definition.ID),
		})
	} else if !selection.MajorCompatible {
		out.Blockers = append(out.Blockers, AdoptionBlocker{
			Code:    AdoptionMajorIncompatible,
			Subject: string(definition.ID),
			Message: fmt.Sprintf(
				"environment %s requires major %d of %s but the package declares %s",
				env.ID, selection.RequiredMajor, definition.ID, definition.Version),
		})
	}

	// 2. Resolution with the package added to the catalog. The resolver is used
	// once, on the augmented catalog; its own codes are reported beside the
	// adoption codes. The scoped path honors the capability requirements the
	// plugins THIS environment selects declare, so a package that asks for a
	// capability is judged on the same rule the resolver and the lock use.
	augmented := Catalog{
		Plugins: append(append([]Definition(nil), catalog.Plugins...), definition),
		Bundles: append([]Bundle(nil), catalog.Bundles...),
	}
	resolved, resolveErr := augmented.ResolveEnvironmentWithCapabilities(env, augmented.DefinitionsSelectedBy(env))
	if resolveErr != nil {
		for _, diagnostic := range ResolveDiagnostics(resolveErr) {
			out.Blockers = append(out.Blockers, AdoptionBlocker{
				Code:         adoptionBlockerFor(diagnostic.Code),
				ResolverCode: diagnostic.Code,
				Subject:      string(diagnostic.Subject),
				Message:      diagnostic.Message,
			})
		}
		if len(out.Blockers) == 0 {
			out.Blockers = append(out.Blockers, AdoptionBlocker{
				Code:    AdoptionDependencyUnresolved,
				Message: resolveErr.Error(),
			})
		}
	} else {
		out.ResolvedPlugins = resolved.Plugins
		out.ResolvedCapabilities = len(resolved.Capabilities)
	}

	// 3. Runtime kind. The package must name a runtime the host model accepts;
	// this is a declaration check, not a process launch.
	if !definition.Runtime.Kind.Valid() {
		out.Blockers = append(out.Blockers, AdoptionBlocker{
			Code:    AdoptionRuntimeUnsupported,
			Subject: string(definition.ID),
			Message: fmt.Sprintf("package declares runtime %q, which this host does not model", definition.Runtime.Kind),
		})
	}

	// 4. Permission grants. Every permission the package declares must already be
	// granted to that capability in this environment.
	out.Permissions = adoptionPermissions(definition, env)
	for _, p := range out.Permissions {
		if p.Granted {
			continue
		}
		out.Blockers = append(out.Blockers, AdoptionBlocker{
			Code:    AdoptionPermissionMissing,
			Subject: p.CapabilityID,
			Message: fmt.Sprintf(
				"capability %s %s requires permission %s but environment %s does not grant it",
				p.CapabilityKind, p.CapabilityID, p.Permission, env.ID),
		})
	}

	sort.SliceStable(out.Blockers, func(i, j int) bool {
		if out.Blockers[i].Code != out.Blockers[j].Code {
			return out.Blockers[i].Code < out.Blockers[j].Code
		}
		return out.Blockers[i].Subject < out.Blockers[j].Subject
	})
	out.Adoptable = len(out.Blockers) == 0
	return out
}

// adoptionBlockerFor maps a resolver code to an adoption code. A resolver code
// with no specific adoption meaning keeps the generic unresolved code, so a new
// resolver code never silently becomes a specific adoption claim.
func adoptionBlockerFor(resolverCode string) string {
	switch resolverCode {
	case DiagnosticNoCompatiblePlugin, DiagnosticNoCompatibleBundle:
		return AdoptionDependencyUnresolved
	case DiagnosticDependencyCycle:
		return AdoptionDependencyCycle
	case DiagnosticIncompatibleTransitive:
		return AdoptionTransitiveIncompatible
	case DiagnosticDuplicateRequirement, DiagnosticInvalidRequirement,
		DiagnosticDuplicatePluginVersion, DiagnosticDuplicateBundleVersion,
		DiagnosticEnvironmentSelection:
		return AdoptionRequirementInvalid
	default:
		return AdoptionDependencyUnresolved
	}
}

// definitionFromVerification returns the definition the verifier accepted. The
// verifier proved the manifest's fingerprint matches this definition, so the
// value is the package's own, not a caller assertion. It is empty when the
// package did not verify; callers check Verified before relying on it.
func definitionFromVerification(v PackageVerification) Definition {
	if v.Definition == nil {
		return Definition{}
	}
	d := *v.Definition
	d.Requires = append([]Requirement(nil), v.Definition.Requires...)
	d.Provides = append([]Capability(nil), v.Definition.Provides...)
	d.External = append([]ExternalRequirement(nil), v.Definition.External...)
	d.Runtime.Args = append([]string(nil), v.Definition.Runtime.Args...)
	return d
}

func environmentSelection(catalog Catalog, env environment.Environment, id core.CanonicalID, packageVersion string) AdoptionSelection {
	out := AdoptionSelection{PackageMajor: majorOf(packageVersion)}
	// Selection is read from the catalog's own expansion so a bundle-named plugin
	// counts as selected. Reading environment.Plugins here alone reported selected
	// false for a plugin the environment does select, and the adoption decision
	// then blocked with ADOPTION_ENVIRONMENT_DOES_NOT_SELECT. That is the same
	// bundle-blind predicate removed from the semantic-binding foundation and from
	// the lock path; the one expansion rule is Catalog.SelectedRequirements.
	for _, req := range catalog.SelectedRequirements(env) {
		if req.Plugin != id {
			continue
		}
		out.Selected = true
		out.RequiredMajor = req.CompatibleMajor
		out.MajorCompatible = CompatibleMajor(packageVersion, req.CompatibleMajor)
		break
	}
	return out
}

// majorOf returns the major component of a numeric version, or 0 when the
// version is not major.minor.patch. Reporting 0 keeps the field a value rather
// than a guess.
func majorOf(version string) int {
	parsed, err := ParseVersion(version)
	if err != nil {
		return 0
	}
	return parsed[0]
}

// adoptionPermissions pairs each declared permission with whether the
// environment grants it to that capability.
func adoptionPermissions(d Definition, env environment.Environment) []AdoptionPermission {
	var out []AdoptionPermission
	for _, capability := range d.Provides {
		granted := permission.Normalize(nil)
		for _, g := range env.PermissionGrants {
			if g.CapabilityKind == string(capability.Kind) && g.CapabilityID == capability.ID {
				granted = append(granted, g.Permission)
			}
		}
		normalized := permission.Normalize(granted)
		for _, required := range permission.Normalize(capability.Permissions) {
			out = append(out, AdoptionPermission{
				CapabilityKind: string(capability.Kind),
				CapabilityID:   string(capability.ID),
				Permission:     required.Key(),
				Granted:        len(permission.Missing(normalized, []permission.Spec{required})) == 0,
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].CapabilityKind != out[j].CapabilityKind {
			return out[i].CapabilityKind < out[j].CapabilityKind
		}
		if out[i].CapabilityID != out[j].CapabilityID {
			return out[i].CapabilityID < out[j].CapabilityID
		}
		return out[i].Permission < out[j].Permission
	})
	return out
}
