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
	"sort"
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
type ItemGroup struct {
	Name    string `json:"name"`
	Purpose string `json:"purpose,omitempty"`
	Items   []Item `json:"items"`
}

// ContextItem is one value a standard component requires at injection time. The
// component names the value; the application binding says where it comes from.
type ContextItem struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// Function is a standard function the component injects once its item groups
// and Context are bound. Input and Output name item groups, not attributes.
type Function struct {
	ID      core.CanonicalID `json:"id"`
	Intent  string           `json:"intent"`
	Input   string           `json:"input,omitempty"`
	Output  string           `json:"output,omitempty"`
	Context []string         `json:"context,omitempty"`
}

// Component is a plugin-provided standard business part. Plugin and
// PluginVersion identify the implementation the declaration belongs to; they
// do not assert that the plugin is selected, installed, or permitted.
type Component struct {
	ID            core.CanonicalID `json:"id"`
	Version       string           `json:"version"`
	Plugin        core.CanonicalID `json:"plugin"`
	PluginVersion string           `json:"pluginVersion"`
	Kind          string           `json:"kind"`
	ItemGroups    []ItemGroup      `json:"itemGroups"`
	Context       []ContextItem    `json:"context,omitempty"`
	Functions     []Function       `json:"functions"`
}

// ItemBinding maps one component item to one semantic attribute of the
// application. The attribute is named by canonical identity, never by a local
// column name.
type ItemBinding struct {
	Group     string           `json:"group"`
	Item      string           `json:"item"`
	Attribute core.CanonicalID `json:"attribute"`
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
	Application       core.CanonicalID   `json:"application"`
	Component         core.CanonicalID   `json:"component"`
	ComponentVersion  string             `json:"componentVersion"`
	Plugin            core.CanonicalID   `json:"plugin"`
	PluginVersion     string             `json:"pluginVersion"`
	PluginAssociation *PluginAssociation `json:"pluginAssociation,omitempty"`
	Kind              string             `json:"kind"`
	UnknownKind       bool               `json:"unknownKind,omitempty"`
	Status            string             `json:"status"`
	ItemGroups        []GroupReport      `json:"itemGroups"`
	Context           []ContextReport    `json:"context"`
	Functions         []FunctionReport   `json:"functions"`
}

// GroupReport is the resolved view of one ItemGroup.
type GroupReport struct {
	Name   string       `json:"name"`
	Status string       `json:"status"`
	Items  []ItemReport `json:"items"`
}

// ItemReport is the resolved view of one Item.
type ItemReport struct {
	Name         string           `json:"name"`
	Required     bool             `json:"required"`
	Multiplicity Multiplicity     `json:"multiplicity"`
	Bound        bool             `json:"bound"`
	Attribute    core.CanonicalID `json:"attribute,omitempty"`
	Type         core.CanonicalID `json:"type,omitempty"`
	DeclaredType core.CanonicalID `json:"declaredType,omitempty"`
	Role         string           `json:"role,omitempty"`
	Status       string           `json:"status"`
	Reason       string           `json:"reason,omitempty"`
}

// ContextReport is the resolved view of one ContextItem.
type ContextReport struct {
	Name     string `json:"name"`
	Required bool   `json:"required"`
	Bound    bool   `json:"bound"`
	Value    string `json:"value,omitempty"`
	Source   string `json:"source,omitempty"`
	Status   string `json:"status"`
	Reason   string `json:"reason,omitempty"`
}

// FunctionReport is one standard function after item and Context binding.
// Injection is "injected" only when every required input/output item is bound
// and every required Context value is resolved. Injection is still not a
// runtime grant or an Effect.
type FunctionReport struct {
	ID        core.CanonicalID `json:"id"`
	Intent    string           `json:"intent"`
	Injection string           `json:"injection"`
	Inputs    []BoundItem      `json:"inputs"`
	Outputs   []BoundItem      `json:"outputs"`
	Context   []BoundContext   `json:"context"`
	Status    string           `json:"status"`
	Reason    string           `json:"reason,omitempty"`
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
)

// ValidationError is one problem in a Component or Binding declaration. The
// resolver turns it into a Diagnostic.
type ValidationError struct {
	Code    string
	Subject string
	Message string
}

func (e ValidationError) Error() string { return e.Message }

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
		if _, ok := canonical(string(item.Attribute)); !ok {
			add(invalid(DiagUnknownAttribute, subject, "attribute %q is not a canonical ID", item.Attribute))
		}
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

// KnownKindsReport returns the closed list of kind names this version reads.
// Unknown kinds stay permitted; a caller should show them as unknown, not
// silently treat them as one of these.
func KnownKindsReport() []string {
	out := append([]string(nil), KnownKinds...)
	sort.Strings(out)
	return out
}

// kindIsKnown is exported through UnknownKind in the report; this helper keeps
// the lookup in one place.
func kindIsKnown(kind string) bool { return knownKind(strings.ToLower(kind)) }
