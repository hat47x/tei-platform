package plugin

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/permission"
)

// CatalogSearchSchemaVersion identifies the read-only catalog projection
// produced by SearchCatalog.
const CatalogSearchSchemaVersion = "tei.plugin-catalog.search/v0"

// CatalogSearchInput is the question a caller asks about the declared plugins.
// Every field is optional; omitting all of them lists the whole catalog.
//
// The search is deliberately a *declaration* search. It never resolves, never
// picks a provider and never claims a candidate is usable in any environment.
type CatalogSearchInput struct {
	// ID matches a plugin id by exact equality when set.
	ID string `json:"id,omitempty"`
	// Version matches an exact version when set.
	Version string `json:"version,omitempty"`
	// CompatibleMajor matches plugins whose major equals this value.
	CompatibleMajor int `json:"compatibleMajor,omitempty"`
	// CapabilityKind matches plugins that declare at least one capability of
	// this kind.
	CapabilityKind string `json:"capabilityKind,omitempty"`
	// CapabilityID matches plugins that declare at least one capability with
	// this id.
	CapabilityID string `json:"capabilityId,omitempty"`
	// Feature matches plugins that declare this environment feature.
	Feature string `json:"feature,omitempty"`
	// DatabaseProvider matches plugins that declare this database provider.
	DatabaseProvider string `json:"databaseProvider,omitempty"`
	// PermissionKind matches plugins that declare at least one permission of
	// this kind.
	PermissionKind string `json:"permissionKind,omitempty"`
	// Runtime matches an exact runtime kind.
	Runtime string `json:"runtime,omitempty"`
	// RequiresPlugin matches plugins that declare a dependency on this id.
	RequiresPlugin string `json:"requiresPlugin,omitempty"`
	// Text is a case-insensitive substring match over the plugin id and the
	// declared capability ids. It is a convenience for a human reader, not a
	// replacement for the typed selectors above.
	Text string `json:"text,omitempty"`
	// Limit caps the number of returned entries. Zero means no cap.
	Limit int `json:"limit,omitempty"`
}

// CatalogSearchEntry is one declared plugin, projected for a reader who is
// deciding whether to adopt it. It carries the declaration, not a selection.
type CatalogSearchEntry struct {
	ID                        string   `json:"id"`
	Version                   string   `json:"version"`
	Runtime                   string   `json:"runtime"`
	Sandbox                   string   `json:"sandbox,omitempty"`
	ArtifactBound             bool     `json:"artifactBound"`
	Capabilities              []string `json:"capabilities,omitempty"`
	Requires                  []string `json:"requires,omitempty"`
	External                  []string `json:"external,omitempty"`
	Permissions               []string `json:"permissions,omitempty"`
	ProvidesFeatures          []string `json:"providesFeatures,omitempty"`
	ProvidesDatabaseProviders []string `json:"providesDatabaseProviders,omitempty"`
}

// CatalogSearch is the read-only answer. It names what matched and what was
// dropped, so a capped result never reads as the whole catalog.
type CatalogSearch struct {
	SchemaVersion string `json:"schemaVersion"`
	// Query echoes the selectors that were applied, so a reader can tell an
	// empty result from a query they did not mean to send.
	Query CatalogSearchInput `json:"query"`
	// Matches is the returned page, in id then version order.
	Matches []CatalogSearchEntry `json:"matches"`
	// TotalMatched counts every declared plugin that matched before Limit was
	// applied.
	TotalMatched int `json:"totalMatched"`
	// Omitted counts the matches this page does not include.
	Omitted int `json:"omitted"`
	// CatalogSize is the number of plugins the catalog declares, so a caller can
	// tell a narrow catalog from a narrow query.
	CatalogSize int `json:"catalogSize"`
	// NotEstablished is the fixed ceiling of this projection.
	NotEstablished []string `json:"notEstablished"`
}

// catalogSearchNotEstablished is reported with every result.
var catalogSearchNotEstablished = []string{
	"environment-selection",
	"dependency-resolution",
	"provider-binding-coverage",
	"build-execution",
	"publication-or-origin",
	"publisher-signature",
	"contract-conformance",
	"consumer-adoption",
	"runtime-authority",
	"install-or-enable",
}

// SearchCatalog filters the declared catalog for a reader who is choosing what
// to adopt. It answers "which declared plugins declare this", not "which plugin
// this environment will use": selection still belongs to the resolver. An
// unknown kind is an input error, not a successful search with no matches.
func SearchCatalog(catalog Catalog, in CatalogSearchInput) (CatalogSearch, error) {
	if in.CapabilityKind != "" {
		if err := validateDiscoveryCapabilityKind(CapabilityKind(in.CapabilityKind)); err != nil {
			return CatalogSearch{}, err
		}
	}
	if kind := RuntimeKind(in.Runtime); kind != "" && !kind.Valid() {
		return CatalogSearch{}, unknownDiscoveryKind("runtime", kind, RuntimeKinds)
	}
	if kind := permission.Kind(in.PermissionKind); kind != "" {
		kinds := permission.Kinds()
		if !slices.Contains(kinds, kind) {
			return CatalogSearch{}, unknownDiscoveryKind("permission kind", kind, kinds)
		}
	}
	out := CatalogSearch{
		SchemaVersion:  CatalogSearchSchemaVersion,
		Query:          in,
		Matches:        []CatalogSearchEntry{},
		CatalogSize:    len(catalog.Plugins),
		NotEstablished: append([]string(nil), catalogSearchNotEstablished...),
	}
	var matched []CatalogSearchEntry
	for _, definition := range catalog.Plugins {
		if !catalogEntryMatches(definition, in) {
			continue
		}
		matched = append(matched, projectCatalogEntry(definition))
	}
	// A nil slice marshals to `null`, which a caller reading `matches[]` cannot
	// tell apart from a missing field. An empty result must be an empty array.
	if matched == nil {
		matched = []CatalogSearchEntry{}
	}
	sort.SliceStable(matched, func(i, j int) bool {
		if matched[i].ID != matched[j].ID {
			return matched[i].ID < matched[j].ID
		}
		return CompareVersion(matched[i].Version, matched[j].Version) > 0
	})
	out.TotalMatched = len(matched)
	if in.Limit > 0 && len(matched) > in.Limit {
		out.Matches = matched[:in.Limit]
		out.Omitted = len(matched) - in.Limit
		return out, nil
	}
	out.Matches = matched
	return out, nil
}

func catalogEntryMatches(d Definition, in CatalogSearchInput) bool {
	if in.ID != "" && string(d.ID) != in.ID {
		return false
	}
	if in.Version != "" && d.Version != in.Version {
		return false
	}
	if in.CompatibleMajor != 0 && !CompatibleMajor(d.Version, in.CompatibleMajor) {
		return false
	}
	if in.Runtime != "" && string(d.Runtime.Kind) != in.Runtime {
		return false
	}
	if in.CapabilityKind != "" || in.CapabilityID != "" {
		found := false
		for _, c := range d.Provides {
			if in.CapabilityKind != "" && string(c.Kind) != in.CapabilityKind {
				continue
			}
			if in.CapabilityID != "" && string(c.ID) != in.CapabilityID {
				continue
			}
			found = true
			break
		}
		if !found {
			return false
		}
	}
	if in.Feature != "" {
		found := false
		for _, c := range d.Provides {
			for _, f := range c.Features {
				if string(f) == in.Feature {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			return false
		}
	}
	if in.DatabaseProvider != "" {
		found := false
		for _, c := range d.Provides {
			for _, p := range c.DatabaseProviders {
				if string(p) == in.DatabaseProvider {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			return false
		}
	}
	if in.PermissionKind != "" {
		found := false
		for _, c := range d.Provides {
			for _, p := range c.Permissions {
				if string(p.Kind) == in.PermissionKind {
					found = true
					break
				}
			}
			if found {
				break
			}
		}
		if !found {
			return false
		}
	}
	if in.RequiresPlugin != "" {
		found := false
		for _, r := range d.Requires {
			if string(r.Plugin) == in.RequiresPlugin {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	if in.Text != "" {
		needle := strings.ToLower(in.Text)
		if !strings.Contains(strings.ToLower(string(d.ID)), needle) {
			found := false
			for _, c := range d.Provides {
				if strings.Contains(strings.ToLower(string(c.ID)), needle) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
	}
	return true
}

// projectCatalogEntry flattens one definition into the search projection. Every
// list is sorted so the same catalog yields byte-identical JSON.
func projectCatalogEntry(d Definition) CatalogSearchEntry {
	entry := CatalogSearchEntry{
		ID:            string(d.ID),
		Version:       d.Version,
		Runtime:       string(d.Runtime.Kind),
		Sandbox:       string(d.Runtime.Sandbox),
		ArtifactBound: d.Artifact.Digest != "",
	}
	capabilitySet := map[string]bool{}
	permissionSet := map[string]bool{}
	featureSet := map[string]bool{}
	providerSet := map[string]bool{}
	for _, c := range d.Provides {
		capabilitySet[capabilityKey(c)] = true
		for _, p := range c.Permissions {
			permissionSet[p.Key()] = true
		}
		for _, f := range c.Features {
			featureSet[string(f)] = true
		}
		for _, p := range c.DatabaseProviders {
			providerSet[string(p)] = true
		}
	}
	entry.Capabilities = sortedKeys(capabilitySet)
	entry.Permissions = sortedKeys(permissionSet)
	entry.ProvidesFeatures = sortedKeys(featureSet)
	entry.ProvidesDatabaseProviders = sortedKeys(providerSet)
	requiresSet := map[string]bool{}
	for _, r := range d.Requires {
		requiresSet[fmt.Sprintf("%s^%d", r.Plugin, r.CompatibleMajor)] = true
	}
	entry.Requires = sortedKeys(requiresSet)
	externalSet := map[string]bool{}
	for _, e := range d.External {
		externalSet[fmt.Sprintf("%s/%s/%s", e.Scope, e.Kind, e.Name)] = true
	}
	entry.External = sortedKeys(externalSet)
	return entry
}

func sortedKeys(set map[string]bool) []string {
	if len(set) == 0 {
		return nil
	}
	out := make([]string, 0, len(set))
	for key := range set {
		out = append(out, key)
	}
	sort.Strings(out)
	return out
}

var _ = core.CanonicalID("")
