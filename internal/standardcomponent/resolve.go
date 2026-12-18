package standardcomponent

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/plugin"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// AuthorityLimits states what a resolved report does not claim. It is part of
// the report so a consumer cannot read injection as a runtime grant.
var AuthorityLimits = []string{
	"the report reads declarations; it does not select, install, enable or load a plugin",
	"an injected function is a design-time name and item mapping, not a runtime capability or Effect",
	"binding a plugin's standard component does not accept the semantic meaning of either side",
	"Context values are shown as declared references; this package does not resolve, verify or keep them secret",
	"resolved means every required item is bound and every required Context value is declared, and nothing more",
	"composition links name existing Capabilities, Patterns and Validations; they are not called, accepted or granted",
	"item proposals are unbound candidates from the same World; choosing one is the caller's explicit edit",
}

type attrInfo struct {
	attribute semantic.Attribute
	data      semantic.Data
	namespace core.CanonicalID
}

type worldIndex struct {
	applications map[core.CanonicalID]appInfo
	attributes   map[core.CanonicalID]attrInfo
	types        map[core.CanonicalID]semantic.Type
	capabilities map[core.CanonicalID]semantic.Capability
	validations  map[core.CanonicalID]semantic.Validation
	operators    []semantic.Operator
}

type appInfo struct {
	application appView
	databases   map[core.LocalName]bool
	namespaces  map[core.CanonicalID]bool
	patterns    map[core.CanonicalID]application.Pattern
}

type appView struct {
	ID           core.CanonicalID
	SemanticUses []core.CanonicalID
	Databases    []databaseAlias
}

type databaseAlias struct {
	Alias core.LocalName
}

func indexWorld(world ir.World) worldIndex {
	out := worldIndex{
		applications: map[core.CanonicalID]appInfo{},
		attributes:   map[core.CanonicalID]attrInfo{},
		types:        map[core.CanonicalID]semantic.Type{},
		capabilities: map[core.CanonicalID]semantic.Capability{},
		validations:  map[core.CanonicalID]semantic.Validation{},
	}
	for _, app := range world.Applications {
		info := appInfo{
			application: appView{ID: app.ID},
			databases:   map[core.LocalName]bool{},
			namespaces:  map[core.CanonicalID]bool{},
			patterns:    map[core.CanonicalID]application.Pattern{},
		}
		for _, ns := range app.SemanticUses {
			info.application.SemanticUses = append(info.application.SemanticUses, ns)
			info.namespaces[ns] = true
		}
		for _, db := range app.Databases {
			info.application.Databases = append(info.application.Databases, databaseAlias{Alias: db.Alias})
			info.databases[db.Alias] = true
		}
		for _, pattern := range app.Patterns {
			info.patterns[pattern.ID] = pattern
		}
		out.applications[app.ID] = info
	}
	for _, ns := range world.Semantics {
		for _, typ := range ns.Types {
			out.types[typ.ID] = typ
		}
		for _, capability := range ns.Capabilities {
			out.capabilities[capability.ID] = capability
		}
		out.operators = append(out.operators, ns.Operators...)
		for _, validation := range ns.Validations {
			out.validations[validation.ID] = validation
		}
		for _, data := range ns.Data {
			for _, attr := range data.Attributes {
				out.attributes[attr.ID] = attrInfo{attribute: attr, data: data, namespace: ns.ID}
			}
		}
	}
	return out
}

func (idx worldIndex) attributeUsableBy(app appInfo, id core.CanonicalID) (attrInfo, bool, string) {
	info, ok := idx.attributes[id]
	if !ok {
		return attrInfo{}, false, "the attribute is not declared in any semantic namespace"
	}
	if len(app.namespaces) == 0 {
		return attrInfo{}, false, fmt.Sprintf("application %s declares no semantic scope", app.application.ID)
	}
	if !app.namespaces[info.namespace] {
		return attrInfo{}, false, fmt.Sprintf("attribute %s belongs to semantic namespace %s which application %s does not use", id, info.namespace, app.application.ID)
	}
	return info, true, ""
}

// underlyingType follows a declared type's Underlying chain. It never treats
// two aliases of the same primitive as the same nominal type; it only reports
// why an exact match failed.
func (idx worldIndex) underlyingType(id core.CanonicalID) core.CanonicalID {
	seen := map[core.CanonicalID]bool{}
	current := id
	for current != "" && !seen[current] {
		seen[current] = true
		typ, ok := idx.types[current]
		if !ok || typ.Underlying == "" {
			return current
		}
		current = typ.Underlying
	}
	return current
}

type bindingPlan struct {
	binding        Binding
	component      Component
	componentFound bool
	componentValid bool
	bindingValid   bool
}

func componentVersionKey(id core.CanonicalID, version string) string {
	return string(id) + "@" + version
}

// Resolve joins the component declarations and the application bindings
// against one World. It never mutates the World and never calls a plugin.
func Resolve(world ir.World, components []Component, bindings []Binding) (Report, error) {
	report := Report{
		SchemaVersion:   SchemaVersion,
		Effect:          "read-only",
		AuthorityLimits: append([]string(nil), AuthorityLimits...),
		Applications:    []ApplicationBinding{},
		Diagnostics:     []Diagnostic{},
	}
	bytes, err := json.Marshal(world)
	if err != nil {
		return Report{}, fmt.Errorf("serialize the World: %w", err)
	}
	report.WorldFingerprint = sourceindex.Fingerprint(bytes)

	idx := indexWorld(world)
	byVersion := map[string]Component{}
	diagnosticsByVersion := map[string][]Diagnostic{}
	versionsByID := map[core.CanonicalID][]string{}
	for _, component := range components {
		key := componentVersionKey(component.ID, component.Version)
		subject := key
		if _, duplicate := byVersion[key]; duplicate {
			report.Diagnostics = append(report.Diagnostics, Diagnostic{
				Code: DiagComponentDuplicate, Subject: subject,
				Message: fmt.Sprintf("standard component %s is declared more than once at the same version; neither declaration is used", key),
			})
			diagnosticsByVersion[key] = append(diagnosticsByVersion[key], Diagnostic{Code: DiagComponentDuplicate, Subject: subject})
			continue
		}
		byVersion[key] = component
		versionsByID[component.ID] = append(versionsByID[component.ID], component.Version)
		for _, err := range ValidateComponent(component) {
			report.Diagnostics = append(report.Diagnostics, Diagnostic{Code: err.Code, Subject: err.Subject, Message: err.Message})
			diagnosticsByVersion[key] = append(diagnosticsByVersion[key], Diagnostic{Code: err.Code, Subject: err.Subject, Message: err.Message})
		}
	}
	for id := range versionsByID {
		sort.Strings(versionsByID[id])
	}

	bindingOrder := append([]Binding(nil), bindings...)
	sort.SliceStable(bindingOrder, func(i, j int) bool {
		if bindingOrder[i].Application != bindingOrder[j].Application {
			return bindingOrder[i].Application < bindingOrder[j].Application
		}
		return bindingOrder[i].Component < bindingOrder[j].Component
	})

	// Count the pairs before resolving any declaration. A repeated pair must
	// not select a component or inject functions according to input order.
	pairCounts := map[[2]core.CanonicalID]int{}
	for _, binding := range bindingOrder {
		pairCounts[[2]core.CanonicalID{binding.Application, binding.Component}]++
	}
	var plans []bindingPlan
	seenPairs := map[[2]core.CanonicalID]bool{}
	for _, binding := range bindingOrder {
		subject := fmt.Sprintf("%s->%s", binding.Application, binding.Component)
		errors := ValidateBinding(binding)
		for _, err := range errors {
			report.Diagnostics = append(report.Diagnostics, Diagnostic{Code: err.Code, Subject: err.Subject, Message: err.Message})
		}
		key := [2]core.CanonicalID{binding.Application, binding.Component}
		if seenPairs[key] {
			continue
		}
		seenPairs[key] = true
		plan := bindingPlan{binding: binding, bindingValid: len(errors) == 0}
		if pairCounts[key] > 1 {
			report.Diagnostics = append(report.Diagnostics, Diagnostic{
				Code: DiagBindingDuplicate, Subject: subject,
				Message: fmt.Sprintf("application %s binds standard component %s more than once; none of these bindings is used", binding.Application, binding.Component),
			})
			plans = append(plans, bindingPlan{binding: Binding{Application: binding.Application, Component: binding.Component}})
			continue
		}
		versions := versionsByID[binding.Component]
		switch {
		case len(versions) == 0:
			report.Diagnostics = append(report.Diagnostics, Diagnostic{
				Code: DiagUnknownComponent, Subject: subject,
				Message: fmt.Sprintf("application %s binds standard component %s which no component declares", binding.Application, binding.Component),
			})
		case binding.Version == "" && len(versions) > 1:
			report.Diagnostics = append(report.Diagnostics, Diagnostic{
				Code: DiagComponentVersionMismatch, Subject: subject,
				Message: fmt.Sprintf("application %s binds %s without a version but the catalogue declares versions %s; name one", binding.Application, binding.Component, strings.Join(versions, ", ")),
			})
		default:
			version := binding.Version
			if version == "" {
				version = versions[0]
			}
			key := componentVersionKey(binding.Component, version)
			component, found := byVersion[key]
			if !found {
				report.Diagnostics = append(report.Diagnostics, Diagnostic{
					Code: DiagComponentVersionMismatch, Subject: subject,
					Message: fmt.Sprintf("application %s binds %s at version %s but the catalogue declares versions %s", binding.Application, binding.Component, version, strings.Join(versions, ", ")),
				})
			} else {
				plan.component = component
				plan.componentFound = true
				plan.componentValid = len(diagnosticsByVersion[key]) == 0
			}
		}
		plans = append(plans, plan)
	}

	plansByPair := map[[2]core.CanonicalID]bindingPlan{}
	for _, plan := range plans {
		plansByPair[[2]core.CanonicalID{plan.binding.Application, plan.binding.Component}] = plan
	}
	for _, plan := range plans {
		report.Applications = append(report.Applications, resolveOne(world, idx, plan, plansByPair, &report.Diagnostics))
	}

	sort.Slice(report.Diagnostics, func(i, j int) bool {
		if report.Diagnostics[i].Code != report.Diagnostics[j].Code {
			return report.Diagnostics[i].Code < report.Diagnostics[j].Code
		}
		if report.Diagnostics[i].Subject != report.Diagnostics[j].Subject {
			return report.Diagnostics[i].Subject < report.Diagnostics[j].Subject
		}
		return report.Diagnostics[i].Message < report.Diagnostics[j].Message
	})
	return report, nil
}

func resolveOne(world ir.World, idx worldIndex, plan bindingPlan, plansByPair map[[2]core.CanonicalID]bindingPlan, diagnostics *[]Diagnostic) ApplicationBinding {
	b := plan.binding
	out := ApplicationBinding{
		Application: b.Application, Component: b.Component,
		ComponentVersion: plan.component.Version, Plugin: plan.component.Plugin,
		PluginVersion: plan.component.PluginVersion, Kind: plan.component.Kind,
		UnknownKind: !kindIsKnown(plan.component.Kind),
		Status:      StatusResolved,
		Requires:    []ComponentRequirementReport{},
		ItemGroups:  []GroupReport{},
		Context:     []ContextReport{},
		Functions:   []FunctionReport{},
	}
	if plan.componentFound {
		association := associatePlugin(world, plan.component)
		out.PluginAssociation = &association
		out.ComponentVersion = plan.component.Version
	}
	addDiag := func(code, subject, format string, args ...any) {
		*diagnostics = append(*diagnostics, Diagnostic{Code: code, Subject: subject, Message: fmt.Sprintf(format, args...)})
	}

	app, appFound := idx.applications[b.Application]
	if !appFound {
		addDiag(DiagUnknownApplication, string(b.Application), "application %s is not declared in this World", b.Application)
		out.Status = StatusUnresolved
		return out
	}
	if !plan.componentFound {
		out.Status = StatusUnresolved
		return out
	}
	if !plan.componentValid || !plan.bindingValid {
		out.Status = StatusUnresolved
		return out
	}

	// Required components are read from the bindings of the same Application.
	// Absence is visible; an optional requirement is not made a silent success.
	for _, requirement := range plan.component.Requires {
		entry := ComponentRequirementReport{
			Component: requirement.Component, Version: requirement.Version, Optional: requirement.Optional,
		}
		target, ok := plansByPair[[2]core.CanonicalID{b.Application, requirement.Component}]
		switch {
		case !ok:
			if requirement.Optional {
				entry.Status = "optional-absent"
				entry.Detail = "no binding for this application"
			} else {
				entry.Status = StatusUnresolved
				entry.Detail = "required component has no binding for this application"
				out.Status = StatusUnresolved
				addDiag(DiagComponentRequiredUnbound, fmt.Sprintf("%s/%s", b.Application, requirement.Component),
					"component %s requires %s but the application has no binding for it", b.Component, requirement.Component)
			}
		case !target.componentFound || !target.componentValid || !target.bindingValid:
			entry.Status = StatusUnresolved
			entry.Detail = "the binding for this component is unresolved"
			out.Status = StatusUnresolved
			addDiag(DiagComponentRequiredUnbound, fmt.Sprintf("%s/%s", b.Application, requirement.Component),
				"component %s requires %s but its binding is unresolved", b.Component, requirement.Component)
		default:
			entry.Status = StatusResolved
			entry.Binding = fmt.Sprintf("%s->%s@%s", b.Application, requirement.Component, target.component.Version)
			if requirement.Version != "" && requirement.Version != target.component.Version {
				entry.Status = StatusUnresolved
				entry.Detail = fmt.Sprintf("binding resolves version %s, requirement names %s", target.component.Version, requirement.Version)
				out.Status = StatusUnresolved
				addDiag(DiagComponentRequiredVersion, fmt.Sprintf("%s/%s", b.Application, requirement.Component),
					"component %s requires %s at version %s but the binding resolves %s", b.Component, requirement.Component, requirement.Version, target.component.Version)
			}
		}
		out.Requires = append(out.Requires, entry)
	}

	bound := map[string]map[string]ItemBinding{}
	for _, item := range b.Items {
		if bound[item.Group] == nil {
			bound[item.Group] = map[string]ItemBinding{}
		}
		bound[item.Group][item.Item] = item
	}

	declaredGroups := map[string]ItemGroup{}
	for _, group := range plan.component.ItemGroups {
		declaredGroups[group.Name] = group
	}
	for _, itemBinding := range b.Items {
		group, declared := declaredGroups[itemBinding.Group]
		if !declared {
			continue // the unknown group itself is reported below
		}
		if !groupHasItem(group, itemBinding.Item) {
			addDiag(DiagUnknownItem, fmt.Sprintf("%s/%s/%s", b.Application, itemBinding.Group, itemBinding.Item),
				"binding %s names item %s/%s which the component does not declare", b.Application, itemBinding.Group, itemBinding.Item)
			out.Status = StatusUnresolved
		}
	}

	groupReports := map[string]GroupReport{}
	resolver := aliasResolver{idx: idx, app: app, plans: plansByPair, application: b.Application}
	for _, group := range plan.component.ItemGroups {
		groupReport := GroupReport{Name: group.Name, Data: group.Data, Status: StatusResolved, Items: []ItemReport{}}
		groupItems := bound[group.Name]
		for _, item := range group.Items {
			itemReport := ItemReport{
				Name: item.Name, Required: item.Required, Multiplicity: item.Multiplicity,
				Type: item.Type, Role: item.Role, Status: StatusResolved,
			}
			if item.Multiplicity == "" {
				itemReport.Multiplicity = MultiplicityOne
			}
			_, isBound := groupItems[item.Name]
			if !isBound {
				if item.Required {
					itemReport.Status = StatusUnresolved
					itemReport.Reason = "required-item-unbound"
					groupReport.Status = StatusUnresolved
					addDiag(DiagRequiredItemUnbound, fmt.Sprintf("%s/%s/%s", b.Application, group.Name, item.Name),
						"required item %s/%s is not bound for application %s", group.Name, item.Name, b.Application)
				} else {
					itemReport.Status = StatusPartial
					itemReport.Reason = "optional-item-unbound"
					if groupReport.Status == StatusResolved {
						groupReport.Status = StatusPartial
					}
				}
				groupReport.Items = append(groupReport.Items, itemReport)
				continue
			}
			resolved := resolver.resolve(plan.component, b, group.Name, item.Name, map[string]bool{})
			if resolved.errCode != "" {
				itemReport.Status = StatusUnresolved
				itemReport.Reason = resolved.errReason
				groupReport.Status = StatusUnresolved
				addDiag(resolved.errCode, fmt.Sprintf("%s/%s/%s", b.Application, group.Name, item.Name), "%s", resolved.errMessage)
				groupReport.Items = append(groupReport.Items, itemReport)
				continue
			}
			if resolved.aliasOf != "" {
				itemReport.AliasOf = resolved.aliasOf
			}
			itemReport.Bound = true
			itemReport.Attribute = resolved.attribute
			itemReport.DeclaredType = resolved.attr.attribute.TypeRef
			itemReport.TypeUnderlying = idx.underlyingType(resolved.attr.attribute.TypeRef)
			if group.Data != "" && resolved.attr.data.ID != group.Data {
				itemReport.Status = StatusUnresolved
				itemReport.Reason = "group-data-mismatch"
				groupReport.Status = StatusUnresolved
				addDiag(DiagBindingGroupDataMismatch, fmt.Sprintf("%s/%s/%s", b.Application, group.Name, item.Name),
					"item %s/%s belongs to group data %s but attribute %s belongs to %s", group.Name, item.Name, group.Data, resolved.attr.attribute.ID, resolved.attr.data.ID)
			}
			if item.Type != "" && resolved.attr.attribute.TypeRef != item.Type {
				itemReport.Status = StatusUnresolved
				itemReport.Reason = "type-mismatch"
				groupReport.Status = StatusUnresolved
				code := DiagItemTypeMismatch
				if idx.underlyingType(item.Type) == idx.underlyingType(resolved.attr.attribute.TypeRef) {
					code = DiagItemTypeAliasMismatch
					itemReport.Reason = "type-alias-mismatch"
				}
				addDiag(code, fmt.Sprintf("%s/%s/%s", b.Application, group.Name, item.Name),
					"item %s/%s declares type %s but attribute %s is type %s (underlying %s vs %s)", group.Name, item.Name, item.Type, resolved.attr.attribute.ID, resolved.attr.attribute.TypeRef, idx.underlyingType(item.Type), idx.underlyingType(resolved.attr.attribute.TypeRef))
			}
			if item.Role != "" && item.Role != resolved.attr.attribute.Role {
				itemReport.Status = StatusUnresolved
				itemReport.Reason = "role-mismatch"
				groupReport.Status = StatusUnresolved
				addDiag(DiagItemRoleMismatch, fmt.Sprintf("%s/%s/%s", b.Application, group.Name, item.Name),
					"item %s/%s requires role %q but attribute %s declares role %q", group.Name, item.Name, item.Role, resolved.attr.attribute.ID, resolved.attr.attribute.Role)
			}
			if item.Role != "" {
				itemReport.Role = item.Role
			}
			groupReport.Items = append(groupReport.Items, itemReport)
		}
		groupReports[group.Name] = groupReport
	}

	for name := range bound {
		if _, declared := groupReports[name]; !declared {
			addDiag(DiagUnknownGroup, fmt.Sprintf("%s/%s", b.Application, name),
				"binding %s names item group %q which the component does not declare", b.Application, name)
			out.Status = StatusUnresolved
		}
	}

	// For every item without a binding, offer existing attributes that match
	// the declared type/role and group Data. These are readings, not bindings;
	// choosing one still requires an explicit edit to the Source.
	used := map[core.CanonicalID]bool{}
	for _, group := range groupReports {
		for _, item := range group.Items {
			if item.Bound && item.Attribute != "" {
				used[item.Attribute] = true
			}
		}
	}
	for _, group := range plan.component.ItemGroups {
		report := groupReports[group.Name]
		for i := range report.Items {
			if report.Items[i].Bound {
				continue
			}
			report.Items[i].Proposals = proposeCandidates(idx, app, group, group.Items[i], used, 5)
		}
		groupReports[group.Name] = report
	}

	contextBindings := map[string]ContextBinding{}
	for _, ctx := range b.Context {
		contextBindings[ctx.Name] = ctx
	}
	for _, name := range sortedKeys(contextBindings) {
		if !declaredContext(plan.component, name) {
			addDiag(DiagContextUnknown, fmt.Sprintf("%s/%s", b.Application, name),
				"binding %s declares context %q which the component does not declare", b.Application, name)
			out.Status = StatusUnresolved
		}
	}
	for _, ctx := range plan.component.Context {
		report := ContextReport{Name: ctx.Name, Kind: ctx.EffectiveKind(), Required: true, Status: StatusResolved}
		if binding, ok := contextBindings[ctx.Name]; ok {
			report.Bound = true
			report.Value = binding.Value
			report.Source = "binding"
			if binding.Value == "" {
				report.Status = StatusUnresolved
				report.Reason = "empty-value"
				report.Bound = false
			}
		}
		switch ctx.Name {
		case "application":
			if report.Bound && report.Value != "" && report.Value != string(b.Application) {
				report.Status = StatusUnresolved
				report.Reason = "application-mismatch"
				addDiag(DiagContextApplicationMismatch, fmt.Sprintf("%s/%s", b.Application, ctx.Name),
					"context application is %q but the binding is for application %s", report.Value, b.Application)
			}
			report.Bound = true
			report.Value = string(b.Application)
			report.Source = "application"
		case "semantic-scope":
			if len(app.application.SemanticUses) == 0 {
				report.Status = StatusUnresolved
				report.Reason = "application-declares-no-semantic-scope"
			} else if report.Bound && !semanticScopeMatches(report.Value, app.application.SemanticUses) {
				report.Status = StatusUnresolved
				report.Reason = "semantic-scope-mismatch"
				addDiag(DiagContextScopeMismatch, fmt.Sprintf("%s/%s", b.Application, ctx.Name),
					"context semantic-scope %q differs from application %s scope %q", report.Value, b.Application, joinCanonical(app.application.SemanticUses))
			} else {
				report.Bound = true
				report.Value = joinCanonical(app.application.SemanticUses)
				report.Source = "application"
			}
		case "database-alias":
			if !report.Bound {
				report.Status = StatusUnresolved
				report.Reason = "database-alias-not-declared"
			} else if !app.databases[core.LocalName(report.Value)] {
				report.Status = StatusUnresolved
				report.Reason = "database-alias-unknown"
				addDiag(DiagContextAliasUnknown, fmt.Sprintf("%s/%s", b.Application, ctx.Name),
					"context database-alias %q is not declared by application %s", report.Value, b.Application)
			}
		}
		if !report.Bound && ctx.Name != "application" && ctx.Name != "semantic-scope" {
			if report.Status == StatusResolved {
				report.Status = StatusUnresolved
				report.Reason = "context-not-bound"
			}
		}
		if report.Status == StatusUnresolved && report.Reason == "" {
			report.Reason = "context-not-bound"
		}
		if report.Status == StatusUnresolved {
			out.Status = StatusUnresolved
			if report.Reason == "context-not-bound" || report.Reason == "empty-value" || report.Reason == "database-alias-not-declared" {
				addDiag(DiagContextRequiredUnbound, fmt.Sprintf("%s/%s", b.Application, ctx.Name),
					"required context %s is not resolved for application %s", ctx.Name, b.Application)
			}
		}
		out.Context = append(out.Context, report)
	}
	// A binding context not named by the component was reported above; do not
	// invent a Context row for it.

	for _, group := range plan.component.ItemGroups {
		report := groupReports[group.Name]
		if report.Status == StatusUnresolved {
			out.Status = StatusUnresolved
		} else if report.Status == StatusPartial && out.Status == StatusResolved {
			out.Status = StatusPartial
		}
		out.ItemGroups = append(out.ItemGroups, report)
	}

	for _, fn := range plan.component.Functions {
		fnReport := FunctionReport{
			ID: fn.ID, Intent: fn.Intent, Injection: "injected",
			Inputs: []BoundItem{}, Outputs: []BoundItem{}, Context: []BoundContext{},
			Composition: []CompositionReport{},
			Status:      StatusResolved,
		}
		usable := true
		if fn.Input != "" {
			group, ok := groupReports[fn.Input]
			if !ok || group.Status == StatusUnresolved {
				usable = false
				fnReport.Reason = "input-group-unresolved"
				addDiag(DiagFunctionGroupUnresolved, fmt.Sprintf("%s/%s", b.Application, fn.ID),
					"function %s input group %q is not resolved", fn.ID, fn.Input)
			} else {
				fnReport.Inputs = boundItems(group.Items)
			}
		}
		if fn.Output != "" {
			group, ok := groupReports[fn.Output]
			if !ok || group.Status == StatusUnresolved {
				usable = false
				if fnReport.Reason == "" {
					fnReport.Reason = "output-group-unresolved"
				}
				addDiag(DiagFunctionGroupUnresolved, fmt.Sprintf("%s/%s", b.Application, fn.ID),
					"function %s output group %q is not resolved", fn.ID, fn.Output)
			} else {
				fnReport.Outputs = boundItems(group.Items)
			}
		}

		if fn.Capability != "" {
			composition := CompositionReport{Kind: "capability", ID: fn.Capability, Status: "declared"}
			capability, found := idx.capabilities[fn.Capability]
			if !found {
				composition.Status = "unknown"
				composition.Detail = "no semantic capability with this ID"
				usable = false
				addDiag(DiagFunctionCapabilityUnknown, fmt.Sprintf("%s/%s", b.Application, fn.ID),
					"function %s names capability %s which the World does not declare", fn.ID, fn.Capability)
			} else if capability.Effect != nil {
				composition.Detail = "effect " + string(capability.Effect.Kind)
			} else {
				composition.Detail = "no effect"
			}
			fnReport.Composition = append(fnReport.Composition, composition)
		}
		if fn.Pattern != "" {
			composition := CompositionReport{Kind: "pattern", ID: fn.Pattern, Status: "declared"}
			pattern, found := app.patterns[fn.Pattern]
			if !found {
				composition.Status = "unknown"
				composition.Detail = "no Application Pattern with this ID"
				usable = false
				addDiag(DiagFunctionPatternUnknown, fmt.Sprintf("%s/%s", b.Application, fn.ID),
					"function %s names Pattern %s which application %s does not declare", fn.ID, fn.Pattern, b.Application)
			} else {
				composition.Detail = "kind " + string(pattern.Kind)
				if !patternSupportsIntent(pattern.Kind, fn.Intent) {
					composition.Status = "intent-mismatch"
					usable = false
					addDiag(DiagFunctionPatternMismatch, fmt.Sprintf("%s/%s", b.Application, fn.ID),
						"function %s intent %s does not match Pattern %s kind %s", fn.ID, fn.Intent, fn.Pattern, pattern.Kind)
				}
			}
			fnReport.Composition = append(fnReport.Composition, composition)
		}
		boundAttributes := map[core.CanonicalID]bool{}
		for _, input := range fnReport.Inputs {
			boundAttributes[input.Attribute] = true
		}
		for _, output := range fnReport.Outputs {
			boundAttributes[output.Attribute] = true
		}
		for _, validationID := range fn.Validations {
			composition := CompositionReport{Kind: "validation", ID: validationID, Status: "declared"}
			validation, found := idx.validations[validationID]
			if !found {
				composition.Status = "unknown"
				composition.Detail = "no semantic validation with this ID"
				usable = false
				addDiag(DiagFunctionValidationUnknown, fmt.Sprintf("%s/%s", b.Application, fn.ID),
					"function %s names validation %s which the World does not declare", fn.ID, validationID)
			} else {
				reads, err := semantic.ProjectRuleDirectReads(validation, idx.operators)
				if err != nil {
					composition.Status = "dependency-unresolved"
					composition.Detail = "the validation's direct reads cannot be resolved"
					usable = false
					addDiag(DiagFunctionValidationUnbound, fmt.Sprintf("%s/%s/%s", b.Application, fn.ID, validationID),
						"function %s names validation %s whose direct reads cannot be resolved", fn.ID, validationID)
				} else {
					// Reuse the semantic read projection: literal inputs do not
					// name attributes. A declaration match does not qualify a
					// relation's actual reads or coverage.
					attributes := []core.CanonicalID{reads.Attribute, reads.Compared, reads.GroupBy}
					for _, input := range reads.Inputs {
						if !input.IsLiteral {
							attributes = append(attributes, input.Attribute)
						}
					}
					var missing []string
					seen := map[core.CanonicalID]bool{}
					for _, attribute := range attributes {
						if attribute != "" && !seen[attribute] && !boundAttributes[attribute] {
							missing = append(missing, string(attribute))
						}
						seen[attribute] = true
					}
					if len(missing) != 0 {
						composition.Status = "attribute-unbound"
						composition.Detail = "unbound direct attributes: " + strings.Join(missing, ", ")
						usable = false
						addDiag(DiagFunctionValidationUnbound, fmt.Sprintf("%s/%s/%s", b.Application, fn.ID, validationID),
							"function %s names validation %s but its direct attributes %s are not bound by the input/output groups", fn.ID, validationID, strings.Join(missing, ", "))
					} else {
						composition.Detail = "direct attributes bound"
						if reads.Relation != "" {
							composition.Detail += "; relation " + string(reads.Relation) + " read not qualified"
						}
					}
				}
			}
			fnReport.Composition = append(fnReport.Composition, composition)
		}

		for _, name := range fn.Context {
			ctxReport, ok := contextByName(out.Context, name)
			if !ok || ctxReport.Status != StatusResolved {
				usable = false
				if fnReport.Reason == "" {
					fnReport.Reason = "context-unresolved"
				}
				addDiag(DiagFunctionContextUnresolved, fmt.Sprintf("%s/%s/%s", b.Application, fn.ID, name),
					"function %s requires context %s which is not resolved", fn.ID, name)
				continue
			}
			fnReport.Context = append(fnReport.Context, BoundContext{Name: name, Value: ctxReport.Value, Source: ctxReport.Source})
		}
		if !usable {
			fnReport.Injection = "not-injected"
			fnReport.Status = StatusUnresolved
			out.Status = StatusUnresolved
		}
		out.Functions = append(out.Functions, fnReport)
	}
	return out
}

type aliasResolver struct {
	idx         worldIndex
	app         appInfo
	plans       map[[2]core.CanonicalID]bindingPlan
	application core.CanonicalID
}

type itemResolution struct {
	attr       attrInfo
	attribute  core.CanonicalID
	aliasOf    string
	aliasChain []string
	errCode    string
	errReason  string
	errMessage string
}

func (r aliasResolver) resolve(component Component, binding Binding, group, item string, seen map[string]bool) itemResolution {
	key := string(component.ID) + "/" + group + "." + item
	if seen[key] {
		return itemResolution{errCode: DiagBindingAliasCycle, errReason: "alias-cycle", errMessage: fmt.Sprintf("alias cycle at %s", key)}
	}
	seen[key] = true

	// A binding row cannot establish a new component item. In particular,
	// an alias must not resolve through an undeclared group or item even
	// when a stray binding gives that name a usable attribute.
	declared := false
	for _, candidate := range component.ItemGroups {
		if candidate.Name == group && groupHasItem(candidate, item) {
			declared = true
			break
		}
	}
	if !declared {
		return itemResolution{errCode: DiagBindingAliasUnknown, errReason: "alias-target-undeclared", errMessage: fmt.Sprintf("component %s does not declare item %s/%s", component.ID, group, item)}
	}

	var itemBinding ItemBinding
	found := false
	for _, candidate := range binding.Items {
		if candidate.Group == group && candidate.Item == item {
			itemBinding = candidate
			found = true
			break
		}
	}
	if !found {
		return itemResolution{errReason: "unbound"}
	}
	if itemBinding.Attribute != "" && itemBinding.Of != "" {
		return itemResolution{errCode: DiagBindingAliasAndAttribute, errReason: "alias-and-attribute", errMessage: fmt.Sprintf("item %s/%s names both attribute and of", group, item)}
	}
	if itemBinding.Attribute != "" {
		attr, usable, reason := r.idx.attributeUsableBy(r.app, itemBinding.Attribute)
		if !usable {
			code := DiagUnknownAttribute
			if _, exists := r.idx.attributes[itemBinding.Attribute]; exists {
				code = DiagAttributeOutsideScope
			}
			return itemResolution{errCode: code, errReason: "attribute-not-usable", errMessage: fmt.Sprintf("item %s/%s binds attribute %s: %s", group, item, itemBinding.Attribute, reason)}
		}
		return itemResolution{attr: attr, attribute: itemBinding.Attribute}
	}
	if itemBinding.Of == "" {
		return itemResolution{errCode: DiagUnknownAttribute, errReason: "no-target", errMessage: fmt.Sprintf("item %s/%s names neither attribute nor of", group, item)}
	}

	targetComponentID, targetGroup, targetItem, cross, err := parseAliasRef(itemBinding.Of)
	if err != nil {
		return itemResolution{errCode: DiagBindingAliasUnknown, errReason: "alias-invalid", errMessage: fmt.Sprintf("item %s/%s alias %q: %v", group, item, itemBinding.Of, err)}
	}
	targetComponent := component
	targetBinding := binding
	if cross {
		if targetComponentID == component.ID {
			return itemResolution{errCode: DiagBindingAliasUnknown, errReason: "alias-self-component", errMessage: fmt.Sprintf("item %s/%s aliases component %s through its component form; use <group>.<item>", group, item, targetComponentID)}
		}
		if !componentRequires(component, targetComponentID) {
			return itemResolution{errCode: DiagBindingAliasUnresolved, errReason: "alias-component-not-required", errMessage: fmt.Sprintf("item %s/%s aliases %s but component %s does not declare it in requires", group, item, itemBinding.Of, component.ID)}
		}
		plan, ok := r.plans[[2]core.CanonicalID{r.application, targetComponentID}]
		if !ok {
			return itemResolution{errCode: DiagBindingAliasUnresolved, errReason: "alias-binding-absent", errMessage: fmt.Sprintf("item %s/%s aliases component %s but the application has no binding for it", group, item, targetComponentID)}
		}
		if !plan.componentFound || !plan.componentValid || !plan.bindingValid {
			return itemResolution{errCode: DiagBindingAliasUnresolved, errReason: "alias-binding-unresolved", errMessage: fmt.Sprintf("item %s/%s aliases component %s whose binding is unresolved", group, item, targetComponentID)}
		}
		targetComponent = plan.component
		targetBinding = plan.binding
	}
	resolved := r.resolve(targetComponent, targetBinding, targetGroup, targetItem, seen)
	if resolved.errCode != "" || resolved.errReason != "" {
		if resolved.errCode == "" {
			resolved.errCode = DiagBindingAliasUnresolved
		}
		if resolved.errReason == "unbound" {
			resolved.errReason = "alias-target-unbound"
			resolved.errMessage = fmt.Sprintf("item %s/%s aliases %s which is not bound", group, item, itemBinding.Of)
		}
		return resolved
	}
	resolved.aliasOf = itemBinding.Of
	resolved.aliasChain = append([]string{itemBinding.Of}, resolved.aliasChain...)
	return resolved
}

func componentRequires(component Component, id core.CanonicalID) bool {
	for _, requirement := range component.Requires {
		if requirement.Component == id {
			return true
		}
	}
	return false
}

// patternSupportsIntent is a conservative composition check. A function names
// an existing Pattern; a query may be a browse/record/reference/header-detail,
// a command must be a command. Other intents have no established Pattern kind
// here, so naming a Pattern with them is reported rather than guessed.
func patternSupportsIntent(kind application.PatternKind, intent string) bool {
	switch intent {
	case "query":
		switch kind {
		case application.PatternBrowse, application.PatternRecord, application.PatternReference, application.PatternHeaderDetail:
			return true
		}
		return false
	case "command":
		return kind == application.PatternCommand
	default:
		return false
	}
}

// proposeCandidates reads existing attributes that could fill an unbound item.
// It never selects one and never changes a status. An attribute already bound
// elsewhere is still proposed with an alias reason, so a reader can choose
// "same reference" instead of a duplicate physical attribute.
func proposeCandidates(idx worldIndex, app appInfo, group ItemGroup, item Item, used map[core.CanonicalID]bool, limit int) []ItemProposal {
	if limit <= 0 {
		return nil
	}
	var candidates []ItemProposal
	for id, info := range idx.attributes {
		if _, usable, _ := idx.attributeUsableBy(app, id); !usable {
			continue
		}
		if group.Data != "" && info.data.ID != group.Data {
			continue
		}
		if item.Type != "" && info.attribute.TypeRef != item.Type {
			continue
		}
		if item.Role != "" && info.attribute.Role != item.Role {
			continue
		}
		reason := "same type"
		if item.Type == "" {
			reason = "same role"
		}
		if used[id] {
			reason += "; already bound elsewhere (alias candidate)"
		}
		candidates = append(candidates, ItemProposal{
			Attribute: id, Data: info.data.ID, Type: info.attribute.TypeRef,
			Role: info.attribute.Role, Reason: reason,
		})
	}
	sort.Slice(candidates, func(i, j int) bool { return candidates[i].Attribute < candidates[j].Attribute })
	if len(candidates) > limit {
		candidates = candidates[:limit]
	}
	return candidates
}

func boundItems(items []ItemReport) []BoundItem {
	out := []BoundItem{}
	for _, item := range items {
		if !item.Bound {
			continue
		}
		out = append(out, BoundItem{Item: item.Name, Attribute: item.Attribute, Type: item.DeclaredType, Role: item.Role})
	}
	return out
}

func contextByName(context []ContextReport, name string) (ContextReport, bool) {
	for _, report := range context {
		if report.Name == name {
			return report, true
		}
	}
	return ContextReport{}, false
}

func declaredContext(component Component, name string) bool {
	for _, ctx := range component.Context {
		if ctx.Name == name {
			return true
		}
	}
	return false
}

// associatePlugin reads the component's plugin identity beside the World's
// plugin definitions and environment selections. No plugin is selected,
// installed or invoked here; the report only says what the declarations say.
func associatePlugin(world ir.World, component Component) PluginAssociation {
	out := PluginAssociation{
		Plugin:          component.Plugin,
		ExpectedVersion: component.PluginVersion,
		State:           PluginAbsent,
	}
	versions := map[string]bool{}
	for _, declared := range world.Plugins {
		if declared.ID == component.Plugin {
			versions[declared.Version] = true
		}
	}
	if len(versions) == 0 {
		return out
	}
	out.DeclaredVersions = sortedKeys(versions)
	out.State = PluginVersionMismatch
	if versions[component.PluginVersion] {
		out.State = PluginDeclared
		out.DeclaredVersion = component.PluginVersion
	} else if len(out.DeclaredVersions) == 1 {
		out.DeclaredVersion = out.DeclaredVersions[0]
	}
	// Whether an environment selects this plugin is decided by the plugin
	// contract itself, not by a predicate re-derived here. This originally scanned
	// environment.Plugins for a matching id + CompatibleMajor, which is blind to
	// bundles: the plugin contract expands bundles and so reported a
	// bundle-selected plugin as selected while this report said it was not. Two
	// answers to one question is the divergence the "no second resolver" rule
	// forbids, so the expansion comes from SelectedRequirements and the major is
	// checked on the DECLARED requirement, never on the loaded definition: a
	// component pinned to a major the environment never asked for is not the
	// version it would get.
	wantMajor := 0
	if v, err := plugin.ParseVersion(component.PluginVersion); err == nil {
		wantMajor = v[0]
	}
	selected := map[core.CanonicalID]bool{}
	catalog := plugin.Catalog{Plugins: world.Plugins, Bundles: world.Bundles}
	for _, env := range world.Environments {
		if !environmentDeclaresPlugin(catalog, env, component.Plugin, wantMajor) {
			continue
		}
		if !selected[env.ID] {
			selected[env.ID] = true
			out.Selected = true
			out.SelectedEnvironments = append(out.SelectedEnvironments, env.ID)
		}
	}
	sort.Slice(out.SelectedEnvironments, func(i, j int) bool {
		return out.SelectedEnvironments[i] < out.SelectedEnvironments[j]
	})
	return out
}

// environmentDeclaresPlugin reports whether the plugin contract's own selection
// rule puts pluginID inside this environment's selected set, at the major the
// component declares. The major is read from the environment's DECLARED
// requirement, which is what "the environment asked for" means; the version the
// catalog happens to carry is a different fact and must not decide this.
func environmentDeclaresPlugin(catalog plugin.Catalog, env environment.Environment, pluginID core.CanonicalID, wantMajor int) bool {
	for _, requirement := range catalog.SelectedRequirements(env) {
		if requirement.Plugin != pluginID {
			continue
		}
		if wantMajor == 0 || requirement.CompatibleMajor == wantMajor {
			return true
		}
	}
	return false
}

func groupHasItem(group ItemGroup, name string) bool {
	for _, item := range group.Items {
		if item.Name == name {
			return true
		}
	}
	return false
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// semanticScopeMatches compares the declared namespace set, not its order.
func semanticScopeMatches(value string, ids []core.CanonicalID) bool {
	want := make(map[string]bool, len(ids))
	for _, id := range ids {
		want[string(id)] = true
	}
	seen := make(map[string]bool, len(want))
	for _, raw := range strings.Split(value, ",") {
		id := strings.TrimSpace(raw)
		if !want[id] {
			return false
		}
		seen[id] = true
	}
	return len(seen) == len(want)
}

func joinCanonical(ids []core.CanonicalID) string {
	parts := make([]string, 0, len(ids))
	for _, id := range ids {
		parts = append(parts, string(id))
	}
	return strings.Join(parts, ",")
}
