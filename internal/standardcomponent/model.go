// Package standardcomponent is the read-only semantic binding between a
// plugin-provided standard business component and one application's own
// semantic model.
//
// A standard component describes what a plugin needs and produces in business
// terms: item groups (項目群), a Context it needs at injection time, and the
// standard functions it injects. An application binding says which semantic
// attributes of that application fill each item and where the Context values
// come from. Resolve() joins the two declarations and returns a report.
//
// This package does not select or load a plugin, invoke a capability, accept a
// semantic meaning, or grant execution authority. Resolution is a design-time
// reading: it can say that a declaration names a bound item, never that the
// binding is implemented or permitted at runtime.
package standardcomponent

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/plugin"
)

// SchemaVersion identifies the shape of Report. It is a reading schema, not a
// accepted Semantic Set revision.
const SchemaVersion = "tei.standard-components/v0"

// Multiplicity says how many values one bound item may hold. It deliberately
// stays smaller than a general type system: a binding needs to know whether an
// item is one value, one optional value, or a collection.
type Multiplicity string

const (
	MultiplicityOne      Multiplicity = "one"
	MultiplicityOptional Multiplicity = "optional"
	MultiplicityList     Multiplicity = "list"
)

// Multiplicities lists every accepted multiplicity in declaration order.
var Multiplicities = []Multiplicity{MultiplicityOne, MultiplicityOptional, MultiplicityList}

func (m Multiplicity) Valid() bool {
	for _, known := range Multiplicities {
		if m == known {
			return true
		}
	}
	return false
}

// KnownKinds names the standard business components this version reads. A
// component may declare another kind: an unknown kind is reported as
// unknownKind rather than rejected, because plugins are where new standard
// business parts are supposed to be introduced.
var KnownKinds = []string{"login", "organization", "workflow", "job", "attachment", "search", "notification", "report"}

func knownKind(kind string) bool {
	for _, known := range KnownKinds {
		if kind == known {
			return true
		}
	}
	return false
}

// Item is one field a standard component needs or produces. Type and Role are
// optional: naming only a type accepts any attribute of that exact semantic
// type; naming a role accepts the role as the compatibility statement.
type Item struct {
	Name         string           `json:"name"`
	Type         core.CanonicalID `json:"type,omitempty"`
	Role         string           `json:"role,omitempty"`
	Multiplicity Multiplicity     `json:"multiplicity"`
	Required     bool             `json:"required,omitempty"`
}

// ItemGroup is a named group of items. Groups are how a component keeps its
// items meaningful together: a login group, a assignment group, a payload group.
// Data optionally names the semantic Data the group describes; when set, every
// bound item must be an attribute of that Data. Binding to another Data needs a
// Relation or a Mapping, not a name match.
type ItemGroup struct {
	Name    string           `json:"name"`
	Purpose string           `json:"purpose,omitempty"`
	Data    core.CanonicalID `json:"data,omitempty"`
	Items   []Item           `json:"items"`
}

// ContextItem is one value a standard component requires at injection time. The
// component names the value; the application binding says where it comes from.
// Kind names the class of context the value belongs to; empty means static.
type ContextItem struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Kind        string `json:"kind,omitempty"`
}

// Context kinds. They classify what a context value locates, so a consumer can
// tell a request scope from a selection or a time. They do not add a second
// computation of the value.
const (
	ContextStatic      = "static"
	ContextSemantic    = "semantic"
	ContextRequest     = "request"
	ContextSelection   = "selection"
	ContextOperation   = "operation"
	ContextTime        = "time"
	ContextRange       = "range"
	ContextGranularity = "granularity"
)

// ContextKinds lists every accepted context kind in declaration order.
var ContextKinds = []string{
	ContextStatic, ContextSemantic, ContextRequest, ContextSelection,
	ContextOperation, ContextTime, ContextRange, ContextGranularity,
}

func (c ContextItem) EffectiveKind() string {
	if c.Kind == "" {
		return ContextStatic
	}
	return c.Kind
}

// Function is a standard function the component injects once its item groups
// and Context are bound. Input and Output name item groups, not attributes.
// Capability and Pattern name existing semantic/application declarations this
// function composes with; Validation names existing semantic validations whose
// attributes must appear in the bound input or output groups. None of them is
// executed or accepted here.
type Function struct {
	ID          core.CanonicalID   `json:"id"`
	Intent      string             `json:"intent"`
	Input       string             `json:"input,omitempty"`
	Output      string             `json:"output,omitempty"`
	Context     []string           `json:"context,omitempty"`
	Capability  core.CanonicalID   `json:"capability,omitempty"`
	Pattern     core.CanonicalID   `json:"pattern,omitempty"`
	Validations []core.CanonicalID `json:"validations,omitempty"`
}

// ComponentRequirement names another standard component this component relies
// on. The required binding must exist for the same Application before the
// dependent component can be resolved; Optional makes the absence visible but
// not unresolved.
type ComponentRequirement struct {
	Component core.CanonicalID `json:"component"`
	Version   string           `json:"version,omitempty"`
	Optional  bool             `json:"optional,omitempty"`
}

// Component is a plugin-provided standard business part. Plugin and
// PluginVersion identify the implementation the declaration belongs to; they
// do not assert that the plugin is selected, installed, or permitted.
type Component struct {
	ID            core.CanonicalID       `json:"id"`
	Version       string                 `json:"version"`
	Plugin        core.CanonicalID       `json:"plugin"`
	PluginVersion string                 `json:"pluginVersion"`
	Kind          string                 `json:"kind"`
	Requires      []ComponentRequirement `json:"requires,omitempty"`
	ItemGroups    []ItemGroup            `json:"itemGroups"`
	Context       []ContextItem          `json:"context,omitempty"`
	Functions     []Function             `json:"functions"`
}

// ItemBinding maps one component item to one semantic attribute of the
// application, or aliases it to another bound item. Exactly one of Attribute
// and Of is set. Of is "<group>.<item>" within this component, or
// "<component>/<group>.<item>" across a required component. An alias uses the
// same value; it does not copy the attribute into another Data.
type ItemBinding struct {
	Group     string           `json:"group"`
	Item      string           `json:"item"`
	Attribute core.CanonicalID `json:"attribute,omitempty"`
	Of        string           `json:"of,omitempty"`
}

// ContextBinding gives one Context value. Value is opaque to this package: it
// may be an authored literal, a resource reference, or an external provider
// handle. The package only checks that the application declared the alias it
// names and that an unbound value is not reported as a value.
type ContextBinding struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Binding is one application's declaration that binds one component version.
type Binding struct {
	Application core.CanonicalID `json:"application"`
	Component   core.CanonicalID `json:"component"`
	Version     string           `json:"version"`
	Items       []ItemBinding    `json:"items"`
	Context     []ContextBinding `json:"context,omitempty"`
}

// Report is the whole read-only result of Resolve.
type Report struct {
	SchemaVersion    string               `json:"schemaVersion"`
	Effect           string               `json:"effect"`
	WorldFingerprint string               `json:"worldFingerprint,omitempty"`
	Applications     []ApplicationBinding `json:"applications"`
	Diagnostics      []Diagnostic         `json:"diagnostics"`
	AuthorityLimits  []string             `json:"authorityLimits"`
}

// PluginAssociation is a read-only reading of the component's plugin identity
// against the World. It never selects, installs, enables or invokes the plugin.
type PluginAssociation struct {
	Plugin               core.CanonicalID   `json:"plugin"`
	ExpectedVersion      string             `json:"expectedVersion"`
	DeclaredVersion      string             `json:"declaredVersion,omitempty"`
	DeclaredVersions     []string           `json:"declaredVersions,omitempty"`
	State                string             `json:"state"`
	Selected             bool               `json:"selected"`
	SelectedEnvironments []core.CanonicalID `json:"selectedEnvironments,omitempty"`
}

// ApplicationBinding is the resolved view of one Binding.
type ApplicationBinding struct {
	Application       core.CanonicalID             `json:"application"`
	Component         core.CanonicalID             `json:"component"`
	ComponentVersion  string                       `json:"componentVersion"`
	Plugin            core.CanonicalID             `json:"plugin"`
	PluginVersion     string                       `json:"pluginVersion"`
	PluginAssociation *PluginAssociation           `json:"pluginAssociation,omitempty"`
	Kind              string                       `json:"kind"`
	UnknownKind       bool                         `json:"unknownKind,omitempty"`
	Status            string                       `json:"status"`
	Requires          []ComponentRequirementReport `json:"requires"`
	ItemGroups        []GroupReport                `json:"itemGroups"`
	Context           []ContextReport              `json:"context"`
	Functions         []FunctionReport             `json:"functions"`
}

// ComponentRequirementReport is one required component read beside the
// bindings of the same Application.
type ComponentRequirementReport struct {
	Component core.CanonicalID `json:"component"`
	Version   string           `json:"version,omitempty"`
	Optional  bool             `json:"optional,omitempty"`
	Status    string           `json:"status"`
	Binding   string           `json:"binding,omitempty"`
	Detail    string           `json:"detail,omitempty"`
}

// GroupReport is the resolved view of one ItemGroup.
type GroupReport struct {
	Name   string           `json:"name"`
	Data   core.CanonicalID `json:"data,omitempty"`
	Status string           `json:"status"`
	Items  []ItemReport     `json:"items"`
}

// ItemReport is the resolved view of one Item.
type ItemReport struct {
	Name           string           `json:"name"`
	Required       bool             `json:"required"`
	Multiplicity   Multiplicity     `json:"multiplicity"`
	Bound          bool             `json:"bound"`
	Attribute      core.CanonicalID `json:"attribute,omitempty"`
	Type           core.CanonicalID `json:"type,omitempty"`
	DeclaredType   core.CanonicalID `json:"declaredType,omitempty"`
	TypeUnderlying core.CanonicalID `json:"typeUnderlying,omitempty"`
	Role           string           `json:"role,omitempty"`
	AliasOf        string           `json:"aliasOf,omitempty"`
	Status         string           `json:"status"`
	Reason         string           `json:"reason,omitempty"`
	// Proposals are completion candidates from the same World. They are not
	// bound and do not change the status; a reader must choose one explicitly.
	Proposals []ItemProposal `json:"proposals,omitempty"`
}

// ItemProposal is one unbound attribute that could fill an item. It is a
// reading of the World's existing attributes, not an accepted binding.
type ItemProposal struct {
	Attribute core.CanonicalID `json:"attribute"`
	Data      core.CanonicalID `json:"data"`
	Type      core.CanonicalID `json:"type,omitempty"`
	Role      string           `json:"role,omitempty"`
	Reason    string           `json:"reason"`
}

// ContextReport is the resolved view of one ContextItem.
type ContextReport struct {
	Name     string `json:"name"`
	Kind     string `json:"kind"`
	Required bool   `json:"required"`
	Bound    bool   `json:"bound"`
	Value    string `json:"value,omitempty"`
	Source   string `json:"source,omitempty"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

// CompositionReport is one existing declaration a standard function names.
// Kind is capability, pattern or validation. Status says whether the
// declaration exists and whether this function's bound items satisfy its
// attribute references; it is not a call or an acceptance.
type CompositionReport struct {
	Kind   string           `json:"kind"`
	ID     core.CanonicalID `json:"id"`
	Status string           `json:"status"`
	Detail string           `json:"detail,omitempty"`
}

// FunctionReport is one standard function after item and Context binding.
// Injection is "injected" only when every required input/output item is bound
// and every required Context value is resolved. Injection is still not a
// runtime grant or an Effect.
type FunctionReport struct {
	ID          core.CanonicalID    `json:"id"`
	Intent      string              `json:"intent"`
	Injection   string              `json:"injection"`
	Inputs      []BoundItem         `json:"inputs"`
	Outputs     []BoundItem         `json:"outputs"`
	Context     []BoundContext      `json:"context"`
	Composition []CompositionReport `json:"composition"`
	Status      string              `json:"status"`
	Reason      string              `json:"reason,omitempty"`
}

// BoundItem is one item of an injected function together with the semantic
// attribute that fills it.
type BoundItem struct {
	Item      string           `json:"item"`
	Attribute core.CanonicalID `json:"attribute"`
	Type      core.CanonicalID `json:"type"`
	Role      string           `json:"role,omitempty"`
}

// BoundContext is one Context value of an injected function.
type BoundContext struct {
	Name   string `json:"name"`
	Value  string `json:"value,omitempty"`
	Source string `json:"source"`
}

// Diagnostic is one declaration-level finding. Code is stable; Message is for
// a human and is never parsed by a consumer.
type Diagnostic struct {
	Code    string `json:"code"`
	Subject string `json:"subject"`
	Message string `json:"message"`
}

// Plugin association states. They read declarations; none of them grants a
// runtime capability.
const (
	PluginDeclared        = "declared"
	PluginAbsent          = "absent"
	PluginVersionMismatch = "version-mismatch"
)

// Binding status values.
const (
	StatusResolved   = "resolved"
	StatusPartial    = "partial"
	StatusUnresolved = "unresolved"
)

// Diagnostic codes. They name declaration states, not runtime failures.
const (
	DiagComponentInvalid           = "STANDARD_COMPONENT_INVALID"
	DiagComponentDuplicate         = "STANDARD_COMPONENT_DUPLICATE"
	DiagUnknownApplication         = "STANDARD_BINDING_APPLICATION_UNKNOWN"
	DiagUnknownComponent           = "STANDARD_BINDING_COMPONENT_UNKNOWN"
	DiagComponentVersionMismatch   = "STANDARD_BINDING_VERSION_MISMATCH"
	DiagBindingDuplicate           = "STANDARD_BINDING_DUPLICATE"
	DiagUnknownGroup               = "STANDARD_BINDING_GROUP_UNKNOWN"
	DiagUnknownItem                = "STANDARD_BINDING_ITEM_UNKNOWN"
	DiagUnknownAttribute           = "STANDARD_BINDING_ATTRIBUTE_UNKNOWN"
	DiagAttributeOutsideScope      = "STANDARD_BINDING_ATTRIBUTE_OUTSIDE_APPLICATION_SCOPE"
	DiagItemTypeMismatch           = "STANDARD_BINDING_ITEM_TYPE_MISMATCH"
	DiagItemRoleMismatch           = "STANDARD_BINDING_ITEM_ROLE_MISMATCH"
	DiagRequiredItemUnbound        = "STANDARD_BINDING_REQUIRED_ITEM_UNBOUND"
	DiagContextUnknown             = "STANDARD_BINDING_CONTEXT_UNKNOWN"
	DiagContextRequiredUnbound     = "STANDARD_BINDING_CONTEXT_REQUIRED_UNBOUND"
	DiagContextAliasUnknown        = "STANDARD_BINDING_CONTEXT_DATABASE_ALIAS_UNKNOWN"
	DiagContextApplicationMismatch = "STANDARD_BINDING_CONTEXT_APPLICATION_MISMATCH"
	DiagContextScopeMismatch       = "STANDARD_BINDING_CONTEXT_SEMANTIC_SCOPE_MISMATCH"
	DiagFunctionGroupUnresolved    = "STANDARD_BINDING_FUNCTION_GROUP_UNRESOLVED"
	DiagFunctionContextUnresolved  = "STANDARD_BINDING_FUNCTION_CONTEXT_UNRESOLVED"
	DiagBindingItemsUnspecified    = "STANDARD_BINDING_ITEMS_UNSPECIFIED"
	// Alias and composition diagnostics. They name declaration states; none
	// of them executes the named capability, pattern or validation.
	DiagBindingAliasUnknown       = "STANDARD_BINDING_ALIAS_UNKNOWN"
	DiagBindingAliasCycle         = "STANDARD_BINDING_ALIAS_CYCLE"
	DiagBindingAliasUnresolved    = "STANDARD_BINDING_ALIAS_TARGET_UNRESOLVED"
	DiagBindingAliasAndAttribute  = "STANDARD_BINDING_ALIAS_AND_ATTRIBUTE"
	DiagBindingGroupDataMismatch  = "STANDARD_BINDING_GROUP_DATA_MISMATCH"
	DiagComponentRequiredUnbound  = "STANDARD_BINDING_REQUIRED_COMPONENT_UNBOUND"
	DiagComponentRequiredVersion  = "STANDARD_BINDING_REQUIRED_COMPONENT_VERSION_MISMATCH"
	DiagFunctionCapabilityUnknown = "STANDARD_BINDING_CAPABILITY_UNKNOWN"
	DiagFunctionPatternUnknown    = "STANDARD_BINDING_PATTERN_UNKNOWN"
	DiagFunctionPatternMismatch   = "STANDARD_BINDING_PATTERN_INTENT_MISMATCH"
	DiagFunctionValidationUnknown = "STANDARD_BINDING_VALIDATION_UNKNOWN"
	DiagFunctionValidationUnbound = "STANDARD_BINDING_VALIDATION_ATTRIBUTE_UNBOUND"
	DiagItemTypeAliasMismatch     = "STANDARD_BINDING_ITEM_TYPE_ALIAS_MISMATCH"
)

// ValidationError is one problem in a Component or Binding declaration. The
// resolver turns it into a Diagnostic.
type ValidationError struct {
	Code    string
	Subject string
	Message string
}

func invalid(code, subject, format string, args ...any) ValidationError {
	return ValidationError{Code: code, Subject: subject, Message: fmt.Sprintf(format, args...)}
}

func canonical(value string) (core.CanonicalID, bool) {
	id, err := core.ParseCanonicalID(value)
	return id, err == nil && string(id) == value
}

func validateToken(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' || r == '_' {
			continue
		}
		return fmt.Errorf("%s %q must be lower-case letters, digits, hyphen, dot or underscore", field, value)
	}
	return nil
}

// validateName accepts the local names a component uses inside its own
// declaration: group, item and context names. They are not canonical IDs, so
// camelCase is allowed; a slash is the binding separator and is refused.
func validateName(field, value string) error {
	if value == "" {
		return fmt.Errorf("%s must not be empty", field)
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '.' || r == '_' {
			continue
		}
		return fmt.Errorf("%s %q must be letters, digits, hyphen, dot or underscore", field, value)
	}
	return nil
}

// parseAliasRef reads "<group>.<item>" or "<component>/<group>.<item>". A
// cross-component alias names the other component by canonical ID; the target
// component must be declared in Requires at resolve time.
func parseAliasRef(ref string) (component core.CanonicalID, group, item string, cross bool, err error) {
	rest := ref
	if slash := strings.IndexByte(ref, '/'); slash >= 0 {
		if strings.IndexByte(ref[slash+1:], '/') >= 0 {
			return "", "", "", false, fmt.Errorf("alias names more than one component separator")
		}
		id, ok := canonical(ref[:slash])
		if !ok {
			return "", "", "", false, fmt.Errorf("alias component %q is not a canonical ID", ref[:slash])
		}
		component, rest, cross = id, ref[slash+1:], true
	}
	dot := strings.IndexByte(rest, '.')
	if dot <= 0 || dot == len(rest)-1 {
		return "", "", "", false, fmt.Errorf("alias must be <group>.<item> or <component>/<group>.<item>")
	}
	group, item = rest[:dot], rest[dot+1:]
	if err := validateName("alias group", group); err != nil {
		return "", "", "", false, err
	}
	if err := validateName("alias item", item); err != nil {
		return "", "", "", false, err
	}
	return component, group, item, cross, nil
}

// ValidateComponent checks a component on its own, independently of a World.
// It never checks whether the plugin identity exists or is selected.
func ValidateComponent(c Component) []ValidationError {
	var out []ValidationError
	add := func(err ValidationError) { out = append(out, err) }
	id, ok := canonical(string(c.ID))
	if !ok {
		add(invalid(DiagComponentInvalid, string(c.ID), "component ID %q is not a canonical ID", c.ID))
	}
	if _, err := plugin.ParseVersion(c.Version); err != nil {
		add(invalid(DiagComponentInvalid, string(id), "component version %q must be major.minor.patch", c.Version))
	}
	if _, ok := canonical(string(c.Plugin)); !ok {
		add(invalid(DiagComponentInvalid, string(id), "plugin ID %q is not a canonical ID", c.Plugin))
	}
	if _, err := plugin.ParseVersion(c.PluginVersion); err != nil {
		add(invalid(DiagComponentInvalid, string(id), "plugin version %q must be major.minor.patch", c.PluginVersion))
	}
	if err := validateToken("component kind", c.Kind); err != nil {
		add(invalid(DiagComponentInvalid, string(id), "%v", err))
	}
	if len(c.ItemGroups) == 0 {
		add(invalid(DiagComponentInvalid, string(id), "component declares no item group"))
	}
	for i, requirement := range c.Requires {
		subject := fmt.Sprintf("%s/requires[%d]", id, i)
		if _, ok := canonical(string(requirement.Component)); !ok {
			add(invalid(DiagComponentInvalid, subject, "required component %q is not a canonical ID", requirement.Component))
		}
		if requirement.Version != "" {
			if _, err := plugin.ParseVersion(requirement.Version); err != nil {
				add(invalid(DiagComponentInvalid, subject, "required component version %q must be major.minor.patch", requirement.Version))
			}
		}
	}
	seenRequires := map[core.CanonicalID]bool{}
	for _, requirement := range c.Requires {
		if seenRequires[requirement.Component] {
			add(invalid(DiagComponentInvalid, string(id), "required component %q appears more than once", requirement.Component))
		}
		seenRequires[requirement.Component] = true
	}
	groups := map[string]ItemGroup{}
	itemNames := map[string]map[string]bool{}
	for i, g := range c.ItemGroups {
		subject := fmt.Sprintf("%s/itemGroups[%d]", id, i)
		if err := validateName("item group name", g.Name); err != nil {
			add(invalid(DiagComponentInvalid, subject, "%v", err))
			continue
		}
		if _, exists := groups[g.Name]; exists {
			add(invalid(DiagComponentInvalid, subject, "item group %q appears more than once", g.Name))
			continue
		}
		if g.Data != "" {
			if _, ok := canonical(string(g.Data)); !ok {
				add(invalid(DiagComponentInvalid, subject, "item group %q data %q is not a canonical ID", g.Name, g.Data))
			}
		}
		if len(g.Items) == 0 {
			add(invalid(DiagComponentInvalid, subject, "item group %q declares no item", g.Name))
		}
		names := map[string]bool{}
		for j, item := range g.Items {
			isub := fmt.Sprintf("%s/items[%d]", subject, j)
			if err := validateName("item name", item.Name); err != nil {
				add(invalid(DiagComponentInvalid, isub, "%v", err))
				continue
			}
			if names[item.Name] {
				add(invalid(DiagComponentInvalid, isub, "item %q appears more than once in group %q", item.Name, g.Name))
			}
			names[item.Name] = true
			if item.Type != "" {
				if _, ok := canonical(string(item.Type)); !ok {
					add(invalid(DiagComponentInvalid, isub, "item %s type %q is not a canonical ID", item.Name, item.Type))
				}
			}
			if item.Type == "" && item.Role == "" {
				add(invalid(DiagComponentInvalid, isub, "item %s names neither a semantic type nor a role", item.Name))
			}
			if item.Multiplicity != "" && !item.Multiplicity.Valid() {
				add(invalid(DiagComponentInvalid, isub, "item %s multiplicity %q is not one of one|optional|list", item.Name, item.Multiplicity))
			}
		}
		groups[g.Name] = g
		itemNames[g.Name] = names
	}
	contextNames := map[string]bool{}
	for i, ctx := range c.Context {
		subject := fmt.Sprintf("%s/context[%d]", id, i)
		if err := validateName("context name", ctx.Name); err != nil {
			add(invalid(DiagComponentInvalid, subject, "%v", err))
			continue
		}
		if contextNames[ctx.Name] {
			add(invalid(DiagComponentInvalid, subject, "context %q appears more than once", ctx.Name))
		}
		contextNames[ctx.Name] = true
		if ctx.Kind != "" {
			known := false
			for _, kind := range ContextKinds {
				if ctx.Kind == kind {
					known = true
					break
				}
			}
			if !known {
				add(invalid(DiagComponentInvalid, subject, "context %q kind %q is not one of %s", ctx.Name, ctx.Kind, strings.Join(ContextKinds, "|")))
			}
		}
	}
	functions := map[string]bool{}
	for i, f := range c.Functions {
		subject := fmt.Sprintf("%s/functions[%d]", id, i)
		fid, ok := canonical(string(f.ID))
		if !ok {
			add(invalid(DiagComponentInvalid, subject, "function ID %q is not a canonical ID", f.ID))
			continue
		}
		if functions[string(fid)] {
			add(invalid(DiagComponentInvalid, subject, "function %q appears more than once", f.ID))
		}
		functions[string(fid)] = true
		if f.Intent == "" {
			add(invalid(DiagComponentInvalid, subject, "function %s declares no intent", f.ID))
		}
		if f.Input != "" {
			if _, ok := itemNames[f.Input]; !ok {
				add(invalid(DiagComponentInvalid, subject, "function %s input group %q is not declared", f.ID, f.Input))
			}
		}
		if f.Output != "" {
			if _, ok := itemNames[f.Output]; !ok {
				add(invalid(DiagComponentInvalid, subject, "function %s output group %q is not declared", f.ID, f.Output))
			}
		}
		for _, name := range f.Context {
			if !contextNames[name] {
				add(invalid(DiagComponentInvalid, subject, "function %s names context %q which the component does not declare", f.ID, name))
			}
		}
		if f.Capability != "" {
			if _, ok := canonical(string(f.Capability)); !ok {
				add(invalid(DiagComponentInvalid, subject, "function %s capability %q is not a canonical ID", f.ID, f.Capability))
			}
		}
		if f.Pattern != "" {
			if _, ok := canonical(string(f.Pattern)); !ok {
				add(invalid(DiagComponentInvalid, subject, "function %s pattern %q is not a canonical ID", f.ID, f.Pattern))
			}
		}
		seenValidation := map[core.CanonicalID]bool{}
		for _, validation := range f.Validations {
			if _, ok := canonical(string(validation)); !ok {
				add(invalid(DiagComponentInvalid, subject, "function %s validation %q is not a canonical ID", f.ID, validation))
			}
			if seenValidation[validation] {
				add(invalid(DiagComponentInvalid, subject, "function %s validation %q appears more than once", f.ID, validation))
			}
			seenValidation[validation] = true
		}
	}
	return out
}

// ValidateBinding checks a binding on its own, independently of a World.
func ValidateBinding(b Binding) []ValidationError {
	var out []ValidationError
	add := func(err ValidationError) { out = append(out, err) }
	if _, ok := canonical(string(b.Application)); !ok {
		add(invalid(DiagBindingDuplicate, string(b.Component), "binding application %q is not a canonical ID", b.Application))
	}
	if _, ok := canonical(string(b.Component)); !ok {
		add(invalid(DiagBindingDuplicate, string(b.Application), "binding component %q is not a canonical ID", b.Component))
	}
	// Resolve permits an omitted version only for an unambiguous catalogue.
	if b.Version != "" {
		if _, err := plugin.ParseVersion(b.Version); err != nil {
			add(invalid(DiagComponentVersionMismatch, string(b.Component), "bound component version %q must be major.minor.patch", b.Version))
		}
	}
	if len(b.Items) == 0 {
		add(invalid(DiagBindingItemsUnspecified, string(b.Application), "binding declares no item"))
	}
	seenItems := map[string]bool{}
	for i, item := range b.Items {
		subject := fmt.Sprintf("%s/items[%d]", b.Application, i)
		if item.Group == "" || item.Item == "" {
			add(invalid(DiagBindingDuplicate, subject, "item binding names an empty group or item"))
			continue
		}
		key := item.Group + "/" + item.Item
		if seenItems[key] {
			add(invalid(DiagBindingDuplicate, subject, "item %s is bound more than once", key))
		}
		seenItems[key] = true
		if item.Attribute != "" && item.Of != "" {
			add(invalid(DiagBindingAliasAndAttribute, subject, "item %s names both attribute and of", key))
			continue
		}
		if item.Attribute != "" {
			if _, ok := canonical(string(item.Attribute)); !ok {
				add(invalid(DiagUnknownAttribute, subject, "attribute %q is not a canonical ID", item.Attribute))
			}
			continue
		}
		if item.Of != "" {
			if _, _, _, _, err := parseAliasRef(item.Of); err != nil {
				add(invalid(DiagBindingAliasUnknown, subject, "item %s alias %q: %v", key, item.Of, err))
			}
			continue
		}
		add(invalid(DiagUnknownAttribute, subject, "item %s names neither attribute nor of", key))
	}
	seenContext := map[string]bool{}
	for i, ctx := range b.Context {
		subject := fmt.Sprintf("%s/context[%d]", b.Application, i)
		if ctx.Name == "" {
			add(invalid(DiagContextUnknown, subject, "context binding names an empty context"))
			continue
		}
		if seenContext[ctx.Name] {
			add(invalid(DiagContextUnknown, subject, "context %q is bound more than once", ctx.Name))
		}
		seenContext[ctx.Name] = true
		if ctx.Value == "" {
			add(invalid(DiagContextRequiredUnbound, subject, "context %q has no value", ctx.Name))
		}
	}
	return out
}

// kindIsKnown is exported through UnknownKind in the report; this helper keeps
// the lookup in one place.
func kindIsKnown(kind string) bool { return knownKind(strings.ToLower(kind)) }
