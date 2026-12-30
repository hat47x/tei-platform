package operations

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/plugin"
)

// PluginPlanSchemaVersion identifies the read-only plan projection. Removing
// install and snapshot fields changes the wire contract; keep this generation
// distinct rather than silently reshaping v0 records.
const PluginPlanSchemaVersion = "tei.plugin-management.plan/v1"

// The closed read-only preview vocabulary. There is deliberately no "apply":
// selection changes are explicit Source edits using the existing Writer paths,
// not a privilege the plan conveys.
const (
	PlanActionDisable     = "disable"
	PlanActionRemove      = "remove"
	PlanActionDeleteData  = "delete-data"
	PlanActionConvertData = "convert-data"
	PlanActionUpdate      = "update"
	PlanActionEnable      = "enable"
)

// PlanActions returns the closed set in report order. `tei commands` advertises
// the same set, so a caller learns it before running anything.
func PlanActions() []string {
	return []string{
		PlanActionDisable, PlanActionRemove, PlanActionDeleteData,
		PlanActionConvertData, PlanActionUpdate, PlanActionEnable,
	}
}

// IsPlanAction reports whether action is one the planner accepts.
func IsPlanAction(action string) bool {
	for _, a := range PlanActions() {
		if a == action {
			return true
		}
	}
	return false
}

// Plan reason codes. They are the management vocabulary (#4376) referenced by
// value, not re-declared as a second table: internal/operations cannot import
// internal/plugin/management because that package transitively imports net,
// which the operation boundary forbids (dependency_test.go). A cmd/tei test
// pins the overlapping codes byte-equal to management so the two vocabularies
// cannot drift. The genuinely new planning codes (contract mismatch, a dependent
// that must be stopped and an irreversible data change) have no resolver
// counterpart and therefore no PLUGIN_RESOLVE_* mapping.
const (
	PlanReasonPluginNotDeclared         = "plugin-not-declared"
	PlanReasonEnvNotSelected            = "env-not-selected"
	PlanReasonVersionUnsupported        = "version-unsupported"
	PlanReasonDependencyCycle           = "dependency-cycle"
	PlanReasonDependencyUnresolved      = "dependency-unresolved"
	PlanReasonContractIncompatible      = "contract-incompatible"
	PlanReasonContractMismatch          = "contract-mismatch"
	PlanReasonLockNotProvided           = "lock-not-provided"
	PlanReasonSourceFingerprintMismatch = "source-fingerprint-mismatch"
	PlanReasonDependentMustBeStopped    = "dependent-must-be-stopped"
	PlanReasonIrreversibleOperation     = "irreversible-operation"
)

// planResolverCodeByReason is the single table mapping a plan reason code to
// the PLUGIN_RESOLVE_* resolver code (one of those in
// internal/plugin/diagnostics.go) it corresponds to. It mirrors the management
// mapping and lives here, once, so the two vocabularies cannot both claim to be
// the reason. A plan reason with no resolver counterpart (a data change, a
// contract mismatch found by comparing a lock to its declaration) maps to the
// empty string and carries no resolver code.
var planResolverCodeByReason = map[string]string{
	PlanReasonVersionUnsupported:   plugin.DiagnosticNoCompatiblePlugin,
	PlanReasonDependencyCycle:      plugin.DiagnosticDependencyCycle,
	PlanReasonDependencyUnresolved: plugin.DiagnosticInvalidRequirement,
	PlanReasonContractIncompatible: plugin.DiagnosticIncompatibleTransitive,
}

// planReason builds one reason, filling the resolver code from the single
// mapping table above so a plan code and its PLUGIN_RESOLVE_* counterpart are
// reported together and never drift apart.
func planReason(code, subject, message string) PlanReason {
	return PlanReason{
		Code:         code,
		ResolverCode: planResolverCodeByReason[code],
		Subject:      subject,
		Message:      message,
	}
}

// PlanReason is one reason a plan carries. The plan code and the resolver code
// ride beside each other; neither is rewritten into the other.
type PlanReason struct {
	Code         string `json:"code"`
	ResolverCode string `json:"resolverCode,omitempty"`
	Subject      string `json:"subject,omitempty"`
	Message      string `json:"message,omitempty"`
}

// PlanConflict is one composition conflict. A duplicate declaration (the same
// plugin id and version declared twice) is a different fact from two providers
// of one contract, and both are named here rather than folded into a refusal.
type PlanConflict struct {
	Kind         string   `json:"kind"`
	Subject      string   `json:"subject"`
	IDs          []string `json:"ids,omitempty"`
	Code         string   `json:"code"`
	ResolverCode string   `json:"resolverCode,omitempty"`
	Message      string   `json:"message,omitempty"`
}

// Conflict kinds.
const (
	ConflictDuplicateDeclaration = "duplicate-declaration"
	ConflictMultipleProviders    = "multiple-providers"
)

// PlanRequested is what the caller selected. The plan never invents a wider
// target than this: the dependents are derived from declarations, not added to
// the request.
type PlanRequested struct {
	Action      string `json:"action"`
	Plugin      string `json:"plugin"`
	Environment string `json:"environment"`
}

// PlanSnapshot is the fact set a read-only preview was made from. A separate
// recheck compares it but never applies the preview (#2550).
type PlanSnapshot struct {
	DeclarationFingerprint string `json:"declarationFingerprint"`
	SourceFingerprint      string `json:"sourceFingerprint,omitempty"`
	// SourceFingerprintProvenance names where SourceFingerprint came from.
	// Without it a recheck cannot rebuild the same fact: the same field carries
	// either the manifest's digest or a supplied Source Index's digest, and a
	// comparison that substitutes the other provenance reports a movement that
	// did not happen.
	SourceFingerprintProvenance string `json:"sourceFingerprintProvenance,omitempty"`
	PluginLockFingerprint       string `json:"pluginLockFingerprint,omitempty"`
	// TargetLockFingerprint is the fingerprint of the lock an update plan was
	// made from. An update is made from two locks, and the recorded diff only
	// describes what those two said: a recheck that does not rebuild the target
	// lock would say the facts still hold for a plan whose diff no longer
	// describes them.
	TargetLockFingerprint string `json:"targetLockFingerprint,omitempty"`
	// Permission is "unknown": a plan reads declarations, not a live grant.
	Permission string `json:"permission"`
}

// The closed set of provenances SourceFingerprint can have. A caller that
// records a fingerprint must record where it came from, and a recheck refuses
// rather than substituting a different source for the same fact.
const (
	// SourceFingerprintProvenanceManifest means the fingerprint is the
	// Workspace manifest's own digest.
	SourceFingerprintProvenanceManifest = "manifest"
	// SourceFingerprintProvenanceSourceIndex means the fingerprint is the digest
	// of a Source Index file the caller supplied.
	SourceFingerprintProvenanceSourceIndex = "source-index"
)

// PlanUpdateDiff is the before/after separation an update plan returns. Each
// field is a separate fact so a caller can tell a contract change from a mere
// version bump.
type PlanUpdateDiff struct {
	Plugin            string `json:"plugin"`
	CurrentVersion    string `json:"currentVersion,omitempty"`
	TargetVersion     string `json:"targetVersion,omitempty"`
	VersionChanged    bool   `json:"versionChanged"`
	ContractChanged   bool   `json:"contractChanged"`
	ProviderChanged   bool   `json:"providerChanged"`
	ArtifactChanged   bool   `json:"artifactChanged"`
	BuildPlanChanged  bool   `json:"buildPlanChanged"`
	DependencyChanged bool   `json:"dependencyChanged"`
}

// Plan is the whole read-only preview. It changes no Source; a person makes
// any selected change by editing the existing environment declaration.
type Plan struct {
	SchemaVersion string `json:"schemaVersion"`
	Action        string `json:"action"`
	Environment   string `json:"environment"`

	Requested PlanRequested `json:"requested"`

	Candidates []string `json:"candidates"`
	Additional []string `json:"additional"`
	Unchanged  []string `json:"unchanged"`
	// OptionalFeaturesGained is what the environment gains when an unselected
	// declared plugin is added to the preview selection. Losing and gaining
	// remain separate fields: a caller must know the direction of each change.
	OptionalFeaturesGained []string       `json:"optionalFeaturesGained"`
	Unresolved             []string       `json:"unresolved"`
	Cycles                 []string       `json:"cycles"`
	Conflicts              []PlanConflict `json:"conflicts"`
	Reasons                []PlanReason   `json:"reasons"`

	ConfirmationRequired bool     `json:"confirmationRequired"`
	RestartRequired      []string `json:"restartRequired"`
	RegenerationRequired []string `json:"regenerationRequired"`

	SourcesPreserved        bool `json:"sourcesPreserved"`
	DataPreserved           bool `json:"dataPreserved"`
	SelectionChanged        bool `json:"selectionChanged"`
	StandardEditorAvailable bool `json:"standardEditorAvailable"`

	Snapshot PlanSnapshot `json:"snapshot"`

	// Diff is present only for an update plan.
	Diff *PlanUpdateDiff `json:"diff,omitempty"`

	Digest          string   `json:"digest"`
	AuthorityLimits []string `json:"authorityLimits"`
	NotModelled     []string `json:"notModelled"`
}

// PluginPlanInput is the read-only observation the plan derives from. It names
// the part of the World the planner reads, so the input is explicit and the
// planner never reaches for the whole IR.
type PluginPlanInput struct {
	Plugins      []plugin.Definition
	Bundles      []plugin.Bundle
	Environments []environment.Environment
	Environment  core.CanonicalID
	Action       string
	Plugin       core.CanonicalID
	// Lock is the current resolved plugin lock, when the caller supplied one.
	Lock *plugin.Lock
	// TargetLock is the target resolved plugin lock; required by update.
	TargetLock *plugin.Lock
	// SourceFingerprint is the Workspace/Source fingerprint the preview was read
	// at, when the caller has one. It rides in the snapshot so recheck can
	// identify when the observed Source later moves.
	SourceFingerprint string
	// SourceFingerprintProvenance names where SourceFingerprint came from
	// (SourceFingerprintProvenanceManifest or
	// SourceFingerprintProvenanceSourceIndex). It rides in the snapshot so the
	// recheck rebuilds the same fact instead of substituting another source.
	SourceFingerprintProvenance string
}

// UnknownEnvironmentError reports an environment id the World does not declare.
type UnknownEnvironmentError struct {
	ID core.CanonicalID
}

func (e *UnknownEnvironmentError) Error() string {
	return fmt.Sprintf("unknown environment %s", e.ID)
}

// InvalidPlanActionError reports an action outside the closed set. It is a typed
// input error so the CLI classifies it as INVALID_ARGUMENT without matching
// message text.
type InvalidPlanActionError struct {
	Action string
}

func (e *InvalidPlanActionError) Error() string {
	return fmt.Sprintf("action %q is not one of %s", e.Action, strings.Join(PlanActions(), ", "))
}

// declaredGraph is the reverse required-dependency view of the declared
// plugins, or of the selected versions once readDependenciesOf narrows it. It is a dependency analysis over declarations, not a resolver: it
// selects no version and builds no runtime set. The resolver is reused
// separately for the active set.
type declaredGraph struct {
	dependents    map[string][]string // required dep -> plugins that require it
	requires      map[string][]plugin.Requirement
	declared      map[string]bool
	duplicates    []string // "id@version" declared more than once
	hasCompatible func(id string, major int) bool
}

func buildGraph(plugins []plugin.Definition) declaredGraph {
	g := declaredGraph{
		dependents:    map[string][]string{},
		requires:      map[string][]plugin.Requirement{},
		declared:      map[string]bool{},
		hasCompatible: func(string, int) bool { return false },
	}
	seen := map[string]int{}
	for _, p := range plugins {
		id := string(p.ID)
		g.declared[id] = true
		seen[id+"@"+p.Version]++
		if _, ok := g.requires[id]; !ok {
			g.requires[id] = append([]plugin.Requirement(nil), p.Requires...)
		}
		for _, req := range p.Requires {
			g.dependents[string(req.Plugin)] = appendUnique(g.dependents[string(req.Plugin)], id)
		}
	}
	var dups []string
	for key, n := range seen {
		if n > 1 {
			dups = append(dups, key)
		}
	}
	sort.Strings(dups)
	g.duplicates = dups
	g.hasCompatible = func(id string, major int) bool {
		for _, p := range plugins {
			if string(p.ID) == id && plugin.CompatibleMajor(p.Version, major) {
				return true
			}
		}
		return false
	}
	return g
}

// readDependenciesOf narrows the graph to the versions this selection resolves
// to: another declared version's requirement is not this environment's. A plugin
// that requires a capability also depends on the plugin providing it, when there
// is exactly one; the resolver adds no other provider when that one is stopped.
func (g *declaredGraph) readDependenciesOf(plugins []plugin.Definition, selection plugin.ResolvedSet) {
	var selected []plugin.Definition
	for _, p := range plugins {
		if slices.Contains(selection.Plugins, plugin.Identity{ID: p.ID, Version: p.Version}) {
			selected = append(selected, p)
		}
	}
	resolved := buildGraph(selected)
	g.dependents, g.requires = resolved.dependents, resolved.requires
	for _, p := range selected {
		for _, need := range p.RequiresCapabilities {
			if provider, ok := selection.Capability(need.Kind, need.ID); ok && !need.Optional && provider.Plugin.ID != p.ID {
				id := string(provider.Plugin.ID)
				g.dependents[id] = appendUnique(g.dependents[id], string(p.ID))
			}
		}
	}
}

func appendUnique(values []string, v string) []string {
	for _, existing := range values {
		if existing == v {
			return values
		}
	}
	return append(values, v)
}

// closure returns the required-dependency closure of seed under reverse edges:
// the seed plus every plugin that (transitively) requires it.
func (g declaredGraph) closure(seed string) map[string]bool {
	out := map[string]bool{seed: true}
	queue := []string{seed}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, dependent := range g.dependents[cur] {
			if !out[dependent] {
				out[dependent] = true
				queue = append(queue, dependent)
			}
		}
	}
	return out
}

// findCycle returns one cycle in the required-dependency graph restricted to
// subset, as "a->b->a". A cycle is a different fact from a missing dependency.
func (g declaredGraph) findCycle(subset map[string]bool) []string {
	const (
		white = 0
		gray  = 1
		black = 2
	)
	state := map[string]int{}
	var stack, cycle []string
	var dfs func(id string) bool
	dfs = func(id string) bool {
		state[id] = gray
		stack = append(stack, id)
		for _, req := range g.requires[id] {
			dep := string(req.Plugin)
			if !subset[dep] {
				continue
			}
			switch state[dep] {
			case white:
				if dfs(dep) {
					return true
				}
			case gray:
				for i, value := range stack {
					if value == dep {
						cycle = append([]string(nil), stack[i:]...)
						cycle = append(cycle, dep)
						return true
					}
				}
			}
		}
		stack = stack[:len(stack)-1]
		state[id] = black
		return false
	}
	ids := make([]string, 0, len(subset))
	for id := range subset {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if state[id] == white && dfs(id) {
			return cycle
		}
	}
	return nil
}

// PluginPlan derives a read-only preview. It never edits a selection, writes a
// lock, starts a plugin or grants permission, and never mutates input: every
// definition is worked on through a deep copy. When the current lock does not fit
// the declarations, the error comes with the snapshot alone.
func PluginPlan(in PluginPlanInput) (Plan, error) {
	if !IsPlanAction(in.Action) {
		return Plan{}, &InvalidPlanActionError{Action: in.Action}
	}
	env, ok := findPlanEnvironment(in.Environments, in.Environment)
	if !ok {
		return Plan{}, &UnknownEnvironmentError{ID: in.Environment}
	}

	// Work on deep copies so normalization inside plugin.DefinitionFingerprint
	// (which sorts capability slices in place) cannot reorder the caller's data.
	plugins := clonePlugins(in.Plugins)

	plan := Plan{
		SchemaVersion:          PluginPlanSchemaVersion,
		Action:                 in.Action,
		Environment:            string(env.ID),
		Requested:              PlanRequested{Action: in.Action, Plugin: string(in.Plugin), Environment: string(env.ID)},
		Candidates:             []string{},
		Additional:             []string{},
		Unchanged:              []string{},
		OptionalFeaturesGained: []string{},
		Unresolved:             []string{},
		Cycles:                 []string{},
		Conflicts:              []PlanConflict{},
		Reasons:                []PlanReason{},
		RestartRequired:        []string{},
		RegenerationRequired:   []string{},
		// disable/remove/update never touch a data byte; delete-data and
		// convert-data do, and are marked below.
		SourcesPreserved:        true,
		DataPreserved:           in.Action != PlanActionDeleteData && in.Action != PlanActionConvertData,
		SelectionChanged:        false,
		StandardEditorAvailable: true,
		AuthorityLimits:         planAuthorityLimits(),
		NotModelled:             planNotModelled(in.Action),
	}
	plan.Snapshot = PlanSnapshot{
		DeclarationFingerprint:      declarationFingerprint(plugins),
		SourceFingerprint:           in.SourceFingerprint,
		SourceFingerprintProvenance: in.SourceFingerprintProvenance,
		Permission:                  "unknown",
	}
	catalog := plugin.Catalog{Plugins: plugins, Bundles: in.Bundles}
	// A stop or a data change is planned on the versions the current lock pins;
	// without a lock, on the versions the declarations select next.
	var lockErr error
	if in.Lock != nil && slices.Contains([]string{PlanActionDisable, PlanActionRemove, PlanActionDeleteData, PlanActionConvertData}, in.Action) {
		var locked []plugin.Definition
		if _, locked, lockErr = plugin.ResolveEnvironmentWithLockedDefinitions(catalog, env, *in.Lock); lockErr == nil {
			catalog.Plugins = locked
		}
	}
	g := buildGraph(plugins)
	active, resolvedSelection, selectionErr := activePluginIDs(catalog, env, plugins)
	// A selection refused only for a capability still says which versions it holds.
	selection, idErr := resolveWithoutCapabilityNeeds(catalog, env)
	if idErr == nil {
		g.readDependenciesOf(plugins, selection)
		active = map[string]bool{}
		for _, identity := range selection.Plugins {
			active[string(identity.ID)] = true
		}
	}
	runtimeKind := runtimeKindByResolvedIdentities(plugins, selection.Plugins)
	if idErr != nil {
		// The literal-row fallback can still yield stop/data candidates, but a
		// failed environment resolution cannot tell us which version is active.
		// Conservatively require a restart for an ID if any declaration could be
		// builtin; a missing restart is less safe than an extra restart request.
		runtimeKind = possibleBuiltinRuntimeByID(plugins)
	}

	// Duplicate declarations are a conflict the resolver also refuses; name it
	// here so the plan distinguishes it from a cycle or a missing dependency.
	for _, dup := range g.duplicates {
		id := dup
		if at := strings.IndexByte(dup, '@'); at >= 0 {
			id = dup[:at]
		}
		plan.Conflicts = append(plan.Conflicts, PlanConflict{
			Kind:         ConflictDuplicateDeclaration,
			Subject:      id,
			IDs:          []string{dup},
			Code:         PlanReasonDependencyUnresolved,
			ResolverCode: plugin.DiagnosticDuplicatePluginVersion,
			Message:      "plugin " + dup + " is declared more than once",
		})
	}
	plan.Conflicts = append(plan.Conflicts, multipleProviderConflicts(catalog, env, plugins)...)

	switch in.Action {
	case PlanActionDisable, PlanActionRemove:
		planStopClosure(&plan, g, active, runtimeKind, in.Plugin)
		if idErr == nil && len(plan.Candidates) > 0 {
			remaining, err := resolveWithoutPlugins(catalog, env, plan.Candidates)
			if err != nil {
				appendResolveFailureReasons(&plan, err, in.Plugin)
				plan.ConfirmationRequired = true
			} else {
				planLeavingDependencies(&plan, plugins, selection, remaining, runtimeKind)
			}
		}
	case PlanActionDeleteData, PlanActionConvertData:
		planDataChange(&plan, g, active, runtimeKind, in.Plugin, in.Action)
	case PlanActionUpdate:
		planUpdate(&plan, g, active, plugins, in)
	case PlanActionEnable:
		planEnable(&plan, active, resolvedSelection, selectionErr, catalog, env, plugins, in.Plugin)
	}

	if in.Lock != nil {
		if fp, err := plugin.EnvironmentLockFingerprint(*in.Lock, env.ID); err == nil {
			plan.Snapshot.PluginLockFingerprint = fp
		}
	}
	if lockErr != nil {
		// A lock that does not fit is an input problem, not a planning outcome.
		return Plan{Snapshot: plan.Snapshot}, lockErr
	}
	// An update is made from two locks. The diff describes what those two said,
	// so the target lock rides in the snapshot the same way the current one
	// does: a recheck that did not rebuild it would vouch for a diff that no
	// longer describes the facts. Other actions do not consume or snapshot a
	// target lock.
	if in.Action == PlanActionUpdate && in.TargetLock != nil {
		if fp, err := plugin.EnvironmentLockFingerprint(*in.TargetLock, env.ID); err == nil {
			plan.Snapshot.TargetLockFingerprint = fp
		}
	}

	finishPlan(&plan)
	return plan, nil
}

// planEnable previews returning an unselected, declared plugin to the
// environment's selection. Already-resolved direct or Bundle selections are
// no-ops before version analysis; otherwise the existing resolver picks within
// one explicit/unique compatible major. This changes no Source.
func planEnable(plan *Plan, active map[string]bool, currentResolution plugin.ResolvedSet, selectionErr error, catalog plugin.Catalog, env environment.Environment, plugins []plugin.Definition, target core.CanonicalID) {
	tid := string(target)
	refuse := func(reason PlanReason) {
		plan.Reasons = append(plan.Reasons, reason)
	}
	var definitions []plugin.Definition
	for _, p := range plugins {
		if p.ID == target {
			definitions = append(definitions, p)
		}
	}
	if len(definitions) == 0 {
		refuse(planReason(PlanReasonPluginNotDeclared, tid, "plugin "+tid+" is not declared"))
		return
	}
	if selectionErr != nil {
		// The resolver refused the current selection (possibly while expanding an
		// unrelated Bundle); the error-path fallback IDs are not a successful
		// resolution and cannot make any enable request an apparent no-op.
		// If only a capability need is unmet, the target may be the provider that
		// meets it, so the selection with the target is still tried below.
		current, err := resolveWithoutCapabilityNeeds(catalog, env)
		if err != nil {
			appendResolveFailureReasons(plan, selectionErr, target)
			return
		}
		currentResolution, active = current, map[string]bool{}
		for _, ident := range current.Plugins {
			active[string(ident.ID)] = true
		}
		if active[tid] {
			appendResolveFailureReasons(plan, selectionErr, target)
			return
		}
	}
	if active[tid] {
		// The resolver has already confirmed a direct row, Bundle expansion or
		// transitive dependency; report no proposed change or version choice.
		plan.Unchanged = append(plan.Unchanged, tid)
		return
	}
	major := 0
	for _, definition := range definitions {
		parsed, err := plugin.ParseVersion(definition.Version)
		if err != nil || parsed[0] < 1 {
			message := fmt.Sprintf("select %s at one valid compatible major; declaration version %q is not supported", tid, definition.Version)
			refuse(planReason(PlanReasonVersionUnsupported, tid, message))
			return
		}
		if major == 0 {
			major = parsed[0]
			continue
		}
		if major != parsed[0] {
			refuse(planReason(PlanReasonVersionUnsupported, tid,
				"select "+tid+" at one explicit compatible major; declarations span multiple majors"))
			return
		}
	}
	// The selection the enable would produce: this environment plus the target
	// at its single declared major. If several versions share that major, the
	// existing resolver's normal highest-compatible-version rule selects them.
	withTarget := env
	withTarget.Plugins = append(append([]environment.ExtensionRequirement(nil), env.Plugins...),
		environment.ExtensionRequirement{ID: target, CompatibleMajor: major})
	resolved, err := catalog.ResolveEnvironmentScoped(withTarget)
	if err != nil {
		appendResolveFailureReasons(plan, err, target)
		return
	}
	var additional []string
	for _, ident := range resolved.Plugins {
		if !active[string(ident.ID)] {
			additional = append(additional, string(ident.ID))
		}
	}
	sort.Strings(additional)
	plan.Candidates = append([]string{tid}, additional...)
	plan.Additional = additional
	plan.Unchanged = unchangedFrom(active, append(additional, tid))
	// The capability set the selection gains, from the same resolution.
	plan.OptionalFeaturesGained = capabilityGained(currentResolution, resolved)
	plan.RestartRequired = builtinCandidates(append(additional, tid), runtimeKindByResolvedIdentities(plugins, resolved.Plugins))
	plan.ConfirmationRequired = true
}

// capabilityGained names the capability keys the new resolution carries that
// the current one does not. Losing and gaining are separate facts in separate
// fields.
func appendResolveFailureReasons(plan *Plan, err error, fallback core.CanonicalID) {
	diagnostics := plugin.ResolveDiagnostics(err)
	for _, diagnostic := range diagnostics {
		code := PlanReasonDependencyUnresolved
		switch diagnostic.Code {
		case plugin.DiagnosticNoCompatiblePlugin, plugin.DiagnosticNoCompatibleBundle:
			code = PlanReasonVersionUnsupported
		case plugin.DiagnosticIncompatibleTransitive:
			code = PlanReasonContractIncompatible
		case plugin.DiagnosticDependencyCycle:
			code = PlanReasonDependencyCycle
		}
		plan.Reasons = append(plan.Reasons,
			planReasonWithResolverCode(code, diagnostic.Code, string(diagnostic.Subject), diagnostic.Message))
	}
	if len(diagnostics) == 0 {
		// This fallback is not a resolver diagnostic. Do not invent a resolver
		// code just because the generic plan reason has a legacy mapping.
		plan.Reasons = append(plan.Reasons,
			planReasonWithResolverCode(PlanReasonDependencyUnresolved, "", string(fallback), err.Error()))
	}
}

func planReasonWithResolverCode(code, resolverCode, subject, message string) PlanReason {
	return PlanReason{
		Code:         code,
		ResolverCode: resolverCode,
		Subject:      subject,
		Message:      message,
	}
}

func capabilityGained(current, resolved plugin.ResolvedSet) []string {
	held := map[string]bool{}
	for _, rc := range current.Capabilities {
		held[capabilityKeyString(rc)] = true
	}
	var out []string
	for _, rc := range resolved.Capabilities {
		key := capabilityKeyString(rc)
		if !held[key] {
			out = append(out, key)
		}
	}
	return sortedUnique(out)
}

func capabilityKeyString(rc plugin.ResolvedCapability) string {
	return string(rc.Capability.Kind) + " " + string(rc.Capability.ID)
}

// planStopClosure computes the candidate set for disable/remove: the target
// plus every plugin that transitively requires it. planLeavingDependencies then
// takes out the dependencies that leave with them.
func planStopClosure(plan *Plan, g declaredGraph, active map[string]bool, runtimeKind map[string]string, target core.CanonicalID) {
	tid := string(target)
	refuse := func(reason PlanReason) {
		plan.Reasons = append(plan.Reasons, reason)
	}
	if !g.declared[tid] {
		refuse(planReason(PlanReasonPluginNotDeclared, tid, "plugin "+tid+" is not declared"))
		return
	}
	if !active[tid] {
		refuse(planReason(PlanReasonEnvNotSelected, tid, "plugin "+tid+" is not active in this environment"))
		return
	}
	closure := g.closure(tid)
	if cycle := g.findCycle(closure); cycle != nil {
		plan.Cycles = []string{strings.Join(cycle, "->")}
		refuse(planReason(PlanReasonDependencyCycle, tid, "dependency cycle: "+strings.Join(cycle, "->")))
		return
	}
	// A missing declaration and a version-incompatible declaration are two
	// different facts from a cycle, and from each other: a version mismatch is
	// a version reason, never an unresolved-declaration or a conflict reason.
	var unresolved []string
	versionIssue := false
	for id := range closure {
		for _, req := range g.requires[id] {
			dep := string(req.Plugin)
			if !g.declared[dep] {
				unresolved = append(unresolved, id+":"+dep)
				continue
			}
			if !g.hasCompatible(dep, req.CompatibleMajor) {
				versionIssue = true
				refuse(planReason(PlanReasonVersionUnsupported, dep, "no "+dep+" compatible with major "+itoa(req.CompatibleMajor)))
			}
		}
	}
	if versionIssue {
		return
	}
	if len(unresolved) > 0 {
		plan.Unresolved = sortedUnique(unresolved)
		refuse(planReason(PlanReasonDependencyUnresolved, tid, "unresolved required dependency"))
		return
	}

	candidates := make([]string, 0, len(closure))
	for id := range closure {
		if active[id] {
			candidates = append(candidates, id)
		}
	}
	sort.Strings(candidates)
	var additional []string
	for _, id := range candidates {
		if id != tid {
			additional = append(additional, id)
			refuse(planReason(PlanReasonDependentMustBeStopped, id, "plugin "+id+" requires "+tid+" and must be stopped with it"))
		}
	}
	plan.Candidates = candidates
	plan.Additional = additional
	plan.Unchanged = unchangedFrom(active, candidates)
	plan.RestartRequired = builtinCandidates(candidates, runtimeKind)
	plan.ConfirmationRequired = len(additional) > 0
}

// planDataChange plans an irreversible data operation. TEI has no plugin-owned
// data domain model yet, so the plan names the action and its irreversibility
// without inventing the bytes it would touch.
func planDataChange(plan *Plan, g declaredGraph, active map[string]bool, runtimeKind map[string]string, target core.CanonicalID, action string) {
	tid := string(target)
	if !g.declared[tid] {
		plan.Reasons = append(plan.Reasons, planReason(PlanReasonPluginNotDeclared, tid, "plugin "+tid+" is not declared"))
		return
	}
	if !active[tid] {
		plan.Reasons = append(plan.Reasons, planReason(PlanReasonEnvNotSelected, tid, "plugin "+tid+" is not active in this environment"))
		return
	}
	plan.Candidates = []string{tid}
	plan.Unchanged = unchangedFrom(active, plan.Candidates)
	plan.RestartRequired = builtinCandidates(plan.Candidates, runtimeKind)
	// A byte change is irreversible and needs its own explicit confirmation.
	plan.ConfirmationRequired = true
	plan.Reasons = append(plan.Reasons, planReason(PlanReasonIrreversibleOperation, tid, action+" changes data bytes and cannot be undone by this plan"))
}

// planUpdate compares the current and target locks for one plugin and separates
// the change kinds. It never claims a hot apply.
func planUpdate(plan *Plan, g declaredGraph, active map[string]bool, plugins []plugin.Definition, in PluginPlanInput) {
	tid := string(in.Plugin)
	if !g.declared[tid] {
		plan.Reasons = append(plan.Reasons, planReason(PlanReasonPluginNotDeclared, tid, "plugin "+tid+" is not declared"))
		return
	}
	if in.Lock == nil {
		plan.Reasons = append(plan.Reasons, planReason(PlanReasonLockNotProvided, tid, "update requires -plugin-lock"))
		return
	}
	if in.TargetLock == nil {
		plan.Reasons = append(plan.Reasons, planReason(PlanReasonLockNotProvided, tid, "update requires -target-lock"))
		return
	}
	cur, curOK := lockedPlugin(*in.Lock, in.Environment, in.Plugin)
	tgt, tgtOK := lockedPlugin(*in.TargetLock, in.Environment, in.Plugin)
	if !curOK {
		plan.Reasons = append(plan.Reasons, planReason(PlanReasonSourceFingerprintMismatch, tid, "current lock does not describe environment "+string(in.Environment)))
		return
	}
	if !tgtOK {
		plan.Reasons = append(plan.Reasons, planReason(PlanReasonSourceFingerprintMismatch, tid, "target lock does not describe environment "+string(in.Environment)))
		return
	}

	diff := PlanUpdateDiff{
		Plugin:         tid,
		CurrentVersion: cur.Version,
		TargetVersion:  tgt.Version,
	}
	diff.VersionChanged = cur.Version != tgt.Version
	diff.ContractChanged = cur.Fingerprint != tgt.Fingerprint
	diff.ArtifactChanged = cur.ArtifactDigest != tgt.ArtifactDigest
	diff.BuildPlanChanged = cur.BuildPlanFingerprint != tgt.BuildPlanFingerprint

	curDef, curDefOK := exactPlugin(plugins, in.Plugin, cur.Version)
	tgtDef, tgtDefOK := exactPlugin(plugins, in.Plugin, tgt.Version)
	if curDefOK && tgtDefOK {
		diff.ProviderChanged = !sameProviders(curDef, tgtDef)
		diff.DependencyChanged = !sameRequires(curDef, tgtDef)
		// A lock whose contract fingerprint no longer matches the declaration
		// it pins is stale: the update cannot be shown as compatible.
		if plugin.DefinitionFingerprint(curDef) != cur.Fingerprint {
			plan.Reasons = append(plan.Reasons, planReason(PlanReasonContractMismatch, tid, "current lock fingerprint diverges from the declared "+tid+"@"+cur.Version))
		}
		if plugin.DefinitionFingerprint(tgtDef) != tgt.Fingerprint {
			plan.Reasons = append(plan.Reasons, planReason(PlanReasonContractMismatch, tid, "target lock fingerprint diverges from the declared "+tid+"@"+tgt.Version))
		}
	}
	plan.Diff = &diff

	changed := diff.VersionChanged || diff.ContractChanged || diff.ProviderChanged ||
		diff.ArtifactChanged || diff.BuildPlanChanged || diff.DependencyChanged
	if changed {
		plan.Candidates = []string{tid}
		// A static Go single binary loads a plugin in-process: a changed plugin
		// is not live until the host restarts. Resolve the target lock's exact
		// version instead of inferring runtime from another catalog version.
		if hasBuiltinRuntimeForVersion(plugins, in.Plugin, tgt.Version) {
			plan.RestartRequired = []string{tid}
		}
		// Regeneration is required only when the build inputs moved.
		if diff.BuildPlanChanged || diff.ArtifactChanged {
			plan.RegenerationRequired = []string{tid}
		}
	}
	plan.Unchanged = unchangedFrom(active, plan.Candidates)
}

// finishPlan sorts every list and computes the digest, so the same input yields
// byte-identical JSON and the record is bound to its own content.
func finishPlan(plan *Plan) {
	plan.Candidates = sortedUnique(plan.Candidates)
	plan.Additional = sortedUnique(plan.Additional)
	plan.Unchanged = sortedUnique(plan.Unchanged)
	plan.OptionalFeaturesGained = sortedUnique(plan.OptionalFeaturesGained)
	plan.Unresolved = sortedUnique(plan.Unresolved)
	plan.Cycles = sortedUnique(plan.Cycles)
	plan.RestartRequired = sortedUnique(plan.RestartRequired)
	plan.RegenerationRequired = sortedUnique(plan.RegenerationRequired)
	plan.AuthorityLimits = sortedUnique(plan.AuthorityLimits)
	plan.NotModelled = sortedUnique(plan.NotModelled)
	sort.Slice(plan.Conflicts, func(i, j int) bool {
		if plan.Conflicts[i].Kind != plan.Conflicts[j].Kind {
			return plan.Conflicts[i].Kind < plan.Conflicts[j].Kind
		}
		return plan.Conflicts[i].Subject < plan.Conflicts[j].Subject
	})
	sort.Slice(plan.Reasons, func(i, j int) bool {
		a, b := plan.Reasons[i], plan.Reasons[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.ResolverCode != b.ResolverCode {
			return a.ResolverCode < b.ResolverCode
		}
		return a.Subject < b.Subject
	})
	plan.SelectionChanged = false
	// A nil list marshals as null, which a reader can mistake for "unknown".
	// Every list a plan carries is present, so normalize nil to empty before
	// the digest is taken.
	plan.Candidates = nonNilStrings(plan.Candidates)
	plan.Additional = nonNilStrings(plan.Additional)
	plan.Unchanged = nonNilStrings(plan.Unchanged)
	plan.OptionalFeaturesGained = nonNilStrings(plan.OptionalFeaturesGained)
	plan.Unresolved = nonNilStrings(plan.Unresolved)
	plan.Cycles = nonNilStrings(plan.Cycles)
	plan.RestartRequired = nonNilStrings(plan.RestartRequired)
	plan.RegenerationRequired = nonNilStrings(plan.RegenerationRequired)
	plan.AuthorityLimits = nonNilStrings(plan.AuthorityLimits)
	plan.NotModelled = nonNilStrings(plan.NotModelled)
	plan.Digest = planDigest(*plan)
}

// planDigest hashes the plan content with the digest field cleared, so a change
// to any candidate changes the plan's content fingerprint.
func planDigest(plan Plan) string {
	plan.Digest = ""
	raw, err := json.Marshal(plan)
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func planAuthorityLimits() []string {
	return []string{
		"plugin-plan is a read-only preview; it writes no Source, setting, lock, data or Artifact",
		"a plan never applies or authorizes a change; a person edits the existing environment.tei Source and uses the existing shared-lock writer",
		"a no-op has no reason: no environment row needs to be added to change the existing Source",
		"a restart is required to load an updated plugin; hot-apply is not claimed",
		"optional dependencies are not modelled; optional feature loss is not captured",
	}
}
func planNotModelled(action string) []string {
	base := []string{"invocation", "effect"}
	if action == PlanActionDeleteData || action == PlanActionConvertData {
		base = append(base, "retained-data")
	}
	return base
}

// activePluginIDs returns the IDs selected by direct Plugin or Bundle rows and
// their declared transitive dependencies. It uses the existing resolution when
// that succeeds, and the literal row graph only as the error-path fallback.
func activePluginIDs(catalog plugin.Catalog, env environment.Environment, plugins []plugin.Definition) (map[string]bool, plugin.ResolvedSet, error) {
	active := map[string]bool{}
	resolved, resolveErr := catalog.ResolveEnvironmentScoped(env)
	if resolveErr == nil {
		for _, ident := range resolved.Plugins {
			active[string(ident.ID)] = true
		}
		return active, resolved, nil
	}
	selected := map[string]bool{}
	for _, req := range env.Plugins {
		selected[string(req.ID)] = true
	}
	for _, b := range env.Bundles {
		for _, bundle := range catalog.Bundles {
			if bundle.ID == b.ID && plugin.CompatibleMajor(bundle.Version, b.CompatibleMajor) {
				for _, p := range bundle.Plugins {
					selected[string(p.Plugin)] = true
				}
			}
		}
	}
	// Pull the transitive requires of the selections so a dependency is not
	// mistaken for an unrelated plugin.
	queue := make([]string, 0, len(selected))
	for id := range selected {
		queue = append(queue, id)
	}
	requires := map[string][]plugin.Requirement{}
	for _, p := range plugins {
		requires[string(p.ID)] = p.Requires
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if active[cur] {
			continue
		}
		active[cur] = true
		for _, req := range requires[cur] {
			if !active[string(req.Plugin)] {
				queue = append(queue, string(req.Plugin))
			}
		}
	}
	return active, plugin.ResolvedSet{}, resolveErr
}

// resolveWithoutCapabilityNeeds resolves the ids the environment selects and
// leaves the capability requirements unchecked, to describe a selection the
// resolver refuses for them.
func resolveWithoutCapabilityNeeds(catalog plugin.Catalog, env environment.Environment) (plugin.ResolvedSet, error) {
	catalog.Plugins = slices.Clone(catalog.Plugins)
	for i := range catalog.Plugins {
		catalog.Plugins[i].RequiresCapabilities = nil
	}
	return catalog.ResolveEnvironment(env)
}

// resolveWithoutPlugins returns what the environment still selects, directly or
// through a Bundle, once the stopped plugins are taken out. Capability needs are
// left unchecked, as in resolveWithoutCapabilityNeeds.
func resolveWithoutPlugins(catalog plugin.Catalog, env environment.Environment, stopped []string) (plugin.ResolvedSet, error) {
	env.Plugins = slices.DeleteFunc(slices.Clone(env.Plugins), func(row environment.ExtensionRequirement) bool {
		return slices.Contains(stopped, string(row.ID))
	})
	catalog.Bundles = slices.Clone(catalog.Bundles)
	for i, bundle := range catalog.Bundles {
		catalog.Bundles[i].Plugins = slices.DeleteFunc(slices.Clone(bundle.Plugins), func(row plugin.Requirement) bool {
			return slices.Contains(stopped, string(row.Plugin))
		})
	}
	return resolveWithoutCapabilityNeeds(catalog, env)
}

// planLeavingDependencies accounts for the dependencies that only the stopped
// plugins brought in. They leave the environment, so they are not unchanged, a
// builtin one needs the restart too, and a remaining plugin that loses its only
// provider of a required capability is named.
func planLeavingDependencies(plan *Plan, plugins []plugin.Definition, selection, remaining plugin.ResolvedSet, runtimeKind map[string]string) {
	stays := map[string]bool{}
	for _, identity := range remaining.Plugins {
		stays[string(identity.ID)] = true
	}
	var unchanged, leaving []string
	for _, id := range plan.Unchanged {
		if stays[id] {
			unchanged = append(unchanged, id)
		} else {
			leaving = append(leaving, id)
		}
	}
	plan.Unchanged = unchanged
	plan.RestartRequired = append(plan.RestartRequired, builtinCandidates(leaving, runtimeKind)...)
	for _, p := range plugins {
		if !slices.Contains(remaining.Plugins, plugin.Identity{ID: p.ID, Version: p.Version}) {
			continue
		}
		for _, need := range p.RequiresCapabilities {
			before := capabilityProviders(selection, need)
			if need.Optional || len(before) == 0 || len(capabilityProviders(remaining, need)) > 0 {
				continue
			}
			plan.Reasons = append(plan.Reasons, planReasonWithResolverCode(PlanReasonDependencyUnresolved, plugin.DiagnosticNoCompatiblePlugin, string(p.ID),
				"plugin "+string(p.ID)+" requires capability "+need.Key()+", and its provider leaves with the stopped plugins: "+strings.Join(before, ", ")))
			plan.ConfirmationRequired = true
		}
	}
}

// capabilityProviders names the plugins of a set that provide one capability.
func capabilityProviders(set plugin.ResolvedSet, need plugin.CapabilityRequirement) []string {
	var ids []string
	for _, rc := range set.Capabilities {
		if rc.Capability.Kind == need.Kind && rc.Capability.ID == need.ID {
			ids = append(ids, string(rc.Plugin.ID))
		}
	}
	return ids
}

// multipleProviderConflicts reports provider overlap in the current selected
// environment. It does not include any prospective enable target.
func multipleProviderConflicts(catalog plugin.Catalog, env environment.Environment, plugins []plugin.Definition) []PlanConflict {
	// The resolver refuses two providers of a required capability, and that
	// overlap is what this reports.
	resolved, err := resolveWithoutCapabilityNeeds(catalog, env)
	if err != nil {
		return nil
	}
	type key struct{ kind, id string }
	providers := map[key][]string{}
	for _, rc := range resolved.Capabilities {
		k := key{string(rc.Capability.Kind), string(rc.Capability.ID)}
		providers[k] = appendUnique(providers[k], string(rc.Plugin.ID))
	}
	var keys []key
	for k := range providers {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].kind != keys[j].kind {
			return keys[i].kind < keys[j].kind
		}
		return keys[i].id < keys[j].id
	})
	var out []PlanConflict
	for _, k := range keys {
		ids := sortedUnique(providers[k])
		if len(ids) > 1 {
			out = append(out, PlanConflict{
				Kind:    ConflictMultipleProviders,
				Subject: k.kind + " " + k.id,
				IDs:     ids,
				Code:    PlanReasonContractIncompatible,
				Message: "capability " + k.kind + " " + k.id + " is provided by more than one plugin",
			})
		}
	}
	return out
}

func lockedPlugin(lock plugin.Lock, envID core.CanonicalID, id core.CanonicalID) (plugin.LockedPlugin, bool) {
	for _, el := range lock.Environments {
		if el.Environment != envID {
			continue
		}
		for _, lp := range el.Plugins {
			if lp.ID == id {
				return lp, true
			}
		}
	}
	return plugin.LockedPlugin{}, false
}

func exactPlugin(plugins []plugin.Definition, id core.CanonicalID, version string) (plugin.Definition, bool) {
	for _, p := range plugins {
		if p.ID == id && p.Version == version {
			return p, true
		}
	}
	return plugin.Definition{}, false
}

func sameProviders(a, b plugin.Definition) bool {
	return capabilityKey(a) == capabilityKey(b)
}

func sameRequires(a, b plugin.Definition) bool {
	ar := requirementKey(a)
	br := requirementKey(b)
	if len(ar) != len(br) {
		return false
	}
	for i := range ar {
		if ar[i] != br[i] {
			return false
		}
	}
	return true
}

func capabilityKey(d plugin.Definition) string {
	var parts []string
	for _, c := range d.Provides {
		parts = append(parts, string(c.Kind)+" "+string(c.ID)+" "+strings.Join(databaseProvidersOf(c), ","))
	}
	sort.Strings(parts)
	return strings.Join(parts, "|")
}

func databaseProvidersOf(c plugin.Capability) []string {
	out := make([]string, 0, len(c.DatabaseProviders))
	for _, p := range c.DatabaseProviders {
		out = append(out, string(p))
	}
	sort.Strings(out)
	return out
}

func requirementKey(d plugin.Definition) []string {
	out := make([]string, 0, len(d.Requires))
	for _, r := range d.Requires {
		out = append(out, string(r.Plugin)+"@"+itoa(r.CompatibleMajor))
	}
	sort.Strings(out)
	return out
}

func builtinCandidates(candidates []string, runtimeKind map[string]string) []string {
	var out []string
	for _, id := range candidates {
		if runtimeKind[id] == string(plugin.RuntimeBuiltin) {
			out = append(out, id)
		}
	}
	return out
}

func runtimeKindByResolvedIdentities(plugins []plugin.Definition, identities []plugin.Identity) map[string]string {
	out := make(map[string]string, len(identities))
	for _, ident := range identities {
		selected, ok := exactPlugin(plugins, ident.ID, ident.Version)
		if !ok {
			continue
		}
		out[string(ident.ID)] = string(selected.Runtime.Kind)
	}
	return out
}

func possibleBuiltinRuntimeByID(plugins []plugin.Definition) map[string]string {
	out := make(map[string]string, len(plugins))
	for _, definition := range plugins {
		id := string(definition.ID)
		if definition.Runtime.Kind == plugin.RuntimeBuiltin {
			// Resolution failed, so the selected version is unknown. If any
			// declaration can run in-process, report the conservative restart need.
			out[id] = string(plugin.RuntimeBuiltin)
			continue
		}
		if _, alreadyBuiltin := out[id]; !alreadyBuiltin {
			out[id] = string(definition.Runtime.Kind)
		}
	}
	return out
}

func hasBuiltinRuntimeForVersion(plugins []plugin.Definition, id core.CanonicalID, version string) bool {
	found, builtin := false, false
	for _, definition := range plugins {
		if definition.ID != id || definition.Version != version {
			continue
		}
		found = true
		if definition.Runtime.Kind == plugin.RuntimeBuiltin {
			builtin = true
		}
	}
	// A malformed duplicate pin may disagree about runtime. Be conservative:
	// if any matching declaration is builtin, request the restart.
	return found && builtin
}

func unchangedFrom(active map[string]bool, candidates []string) []string {
	inCandidates := map[string]bool{}
	for _, id := range candidates {
		inCandidates[id] = true
	}
	var out []string
	for id := range active {
		if !inCandidates[id] {
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out
}

func findPlanEnvironment(envs []environment.Environment, id core.CanonicalID) (environment.Environment, bool) {
	for _, e := range envs {
		if e.ID == id {
			return e, true
		}
	}
	return environment.Environment{}, false
}

func declarationFingerprint(plugins []plugin.Definition) string {
	fps := make([]string, 0, len(plugins))
	for _, p := range plugins {
		fps = append(fps, string(p.ID)+"@"+p.Version+"="+plugin.DefinitionFingerprint(p))
	}
	sort.Strings(fps)
	sum := sha256.Sum256([]byte(strings.Join(fps, "\n")))
	return "sha256:" + hex.EncodeToString(sum[:])
}

// clonePlugins deep-copies the definitions through JSON so the caller's World
// is never reordered by normalization. A marshal failure falls back to a shallow
// copy, which is still safe for the read-only paths that do not fingerprint.
func clonePlugins(src []plugin.Definition) []plugin.Definition {
	if src == nil {
		return nil
	}
	raw, err := json.Marshal(src)
	if err != nil {
		return append([]plugin.Definition(nil), src...)
	}
	var out []plugin.Definition
	if err := json.Unmarshal(raw, &out); err != nil {
		return append([]plugin.Definition(nil), src...)
	}
	return out
}

func sortedUnique(values []string) []string {
	if len(values) == 0 {
		return values
	}
	sorted := append([]string(nil), values...)
	sort.Strings(sorted)
	out := sorted[:0]
	for _, v := range sorted {
		if v == "" {
			continue
		}
		if len(out) == 0 || out[len(out)-1] != v {
			out = append(out, v)
		}
	}
	return out
}

// nonNilStrings returns an empty slice instead of nil, so a list marshals as []
// rather than null and a reader never mistakes "no entries" for "unknown".
func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func itoa(n int) string {
	return fmt.Sprintf("%d", n)
}
