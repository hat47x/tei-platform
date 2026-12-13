package dslsurface

import (
	"strconv"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
)

// Role names the purpose a declaration gives to one data structure. Roles are
// a projection of the surface: every declaration is the same carrier (a head
// plus key/value lines), and the role records which use was written. A role
// is never an authorization, an acceptance, or an execution permission.
const (
	RoleData     = "data"
	RoleRelation = "relation"
	RoleType     = "type"
	RoleOperator = "operator"
	RoleRule     = "rule"
	RoleMapping  = "mapping"
)

// SourceRef locates one declaration in the decoded source.
type SourceRef struct {
	File string `json:"file,omitempty"`
	Line int    `json:"line"`
	Col  int    `json:"col"`
	Span Span   `json:"-"`
}

// RoleBinding records one declared use of a subject. Keys are the key lines the
// declaration carried, in source order.
type RoleBinding struct {
	Subject string    `json:"subject"`
	Role    string    `json:"role"`
	Keys    []string  `json:"keys"`
	Source  SourceRef `json:"source"`
}

// RuleDecl is a lowered rule plus the facts the typed evaluator needs. It is a
// projection of the semantic.Validation, not a second rule model.
type RuleDecl struct {
	Rule       semantic.Validation
	Subject    string
	Attribute  string
	OperatorID string
	RelationID string
	Target     string
	Source     SourceRef
}

// Workspace is the lowered form of one source. Namespace is the existing
// semantic candidate type; the rest is surface metadata used by the roles view
// and the typed evaluator.
type Workspace struct {
	Namespace semantic.Namespace
	Aliases   map[string]string
	Operators map[string]semantic.Operator
	Rules     []RuleDecl
	Roles     []RoleBinding
	Sources   map[string]SourceRef
}

// LowerSource reads and lowers one file and stamps its path into the stored
// source references.
func LowerSource(path string, src []byte) (*Workspace, error) {
	forms, err := Read(src)
	if err != nil {
		return nil, err
	}
	w, err := Lower(forms)
	if err != nil {
		return nil, err
	}
	for i := range w.Roles {
		w.Roles[i].Source.File = path
	}
	for i := range w.Rules {
		w.Rules[i].Source.File = path
	}
	for id, ref := range w.Sources {
		ref.File = path
		w.Sources[id] = ref
	}
	return w, nil
}

type keyEntry struct {
	name   string
	values []Form
	form   Form
}

type decl struct {
	form Form
	head string
	args []Form
	keys []keyEntry
}

// declKeyNames lists, for each declaration head, the child heads that are key
// lines. A group written on the same line whose head is one of them is lowered
// as a key line, which is what makes the parenthesised surface legal: the
// parentheses only spell the same carrier that indentation spells.
var declKeyNames = map[string]map[string]bool{
	"data":     {"attribute": true, "relation": true, "description": true, "display": true},
	"relation": {"key": true, "on-delete": true},
	"operator": {"takes": true, "refutes-on-some-rows": true, "confirms-on-some-rows": true},
	"rule":     {"attribute": true, "relation": true, "is": true, "input": true},
	"macro":    {"params": true, "template": true},
}

func newDecl(f Form) (decl, *Diagnostic) {
	head, ok := f.Head()
	if !ok {
		d := errAt(f, "E_DECLARATION", "expected a declaration with a leading symbol, got %s", f.String())
		return decl{}, &d
	}
	d := decl{form: f, head: head}
	for _, a := range f.LineArgs() {
		if len(a.Children) > 0 {
			if h, ok := a.Head(); ok && declKeyNames[head][h] {
				d.keys = append(d.keys, keyEntry{name: h, values: a.LineArgs(), form: a})
				continue
			}
		}
		d.args = append(d.args, a)
	}
	for _, line := range f.BlockLines() {
		h, ok := line.Head()
		if !ok {
			diag := errAt(line, "E_KEY_LINE", "expected a key line with a leading symbol, got %s", line.String())
			return decl{}, &diag
		}
		d.keys = append(d.keys, keyEntry{name: h, values: line.LineArgs(), form: line})
	}
	return d, nil
}

func (d decl) key(name string) (keyEntry, bool) {
	for _, k := range d.keys {
		if k.name == name {
			return k, true
		}
	}
	return keyEntry{}, false
}

func (d decl) keysNamed(name string) []keyEntry {
	var out []keyEntry
	for _, k := range d.keys {
		if k.name == name {
			out = append(out, k)
		}
	}
	return out
}

func (d decl) keyNames() []string {
	out := make([]string, 0, len(d.keys))
	for _, k := range d.keys {
		out = append(out, k.name)
	}
	return out
}

// Lower lowers top-level forms onto the existing semantic candidate types.
// Structural macros are expanded first, so a macro call and its expansion
// produce the same declarations at the same call-site span.
func Lower(forms []Form) (*Workspace, error) {
	expanded, diags := expandMacros(forms)
	if len(diags) > 0 {
		return nil, &Diagnostics{Items: diags}
	}

	w := &Workspace{
		Aliases:   map[string]string{},
		Operators: map[string]semantic.Operator{},
		Sources:   map[string]SourceRef{},
	}

	// Pass 1: the namespace and alias declarations. Aliases may be declared
	// after their first use; a forward type or data reference is refused, so
	// ordering stays explicit everywhere a canonical identity is claimed.
	var namespace string
	for _, f := range expanded {
		head, ok := f.Head()
		if !ok {
			return nil, &Diagnostics{Items: []Diagnostic{errAt(f, "E_DECLARATION", "expected a declaration with a leading symbol, got %s", f.String())}}
		}
		switch head {
		case "namespace":
			d, dg := newDecl(f)
			if dg != nil {
				return nil, &Diagnostics{Items: []Diagnostic{*dg}}
			}
			if len(d.args) != 1 || d.args[0].Kind != FormSymbol {
				return nil, &Diagnostics{Items: []Diagnostic{errAt(f, "E_NAMESPACE", "namespace takes exactly one canonical id")}}
			}
			id := d.args[0].Text
			if _, ok := parseCanonical(id); !ok {
				return nil, &Diagnostics{Items: []Diagnostic{errAt(d.args[0], "E_NAMESPACE", "namespace %q is not a canonical id", id)}}
			}
			if namespace != "" && namespace != id {
				return nil, &Diagnostics{Items: []Diagnostic{errAt(d.args[0], "E_NAMESPACE", "namespace %q contradicts the already declared %q", id, namespace)}}
			}
			namespace = id
		case "map", "alias":
			d, dg := newDecl(f)
			if dg != nil {
				return nil, &Diagnostics{Items: []Diagnostic{*dg}}
			}
			dg = w.lowerMapping(d)
			if dg != nil {
				return nil, &Diagnostics{Items: []Diagnostic{*dg}}
			}
		}
	}
	if namespace == "" {
		return nil, &Diagnostics{Items: []Diagnostic{{Code: "E_NAMESPACE", Message: "a source must declare its namespace"}}}
	}
	w.Namespace.ID = core.CanonicalID(namespace)

	// Pass 2: all remaining declarations, in source order.
	for _, f := range expanded {
		head, _ := f.Head()
		switch head {
		case "namespace", "map", "alias":
			continue
		}
		d, dg := newDecl(f)
		if dg != nil {
			return nil, &Diagnostics{Items: []Diagnostic{*dg}}
		}
		var dgs []Diagnostic
		switch head {
		case "type":
			dgs = w.lowerType(d)
		case "data":
			dgs = w.lowerData(d, namespace)
		case "operator":
			dgs = w.lowerOperator(d, namespace)
		case "rule":
			dgs = w.lowerRule(d, namespace)
		default:
			dgs = []Diagnostic{errAt(f, "E_UNKNOWN_HEAD", "unknown declaration %q; the surface refuses what it does not lower", head)}
		}
		if len(dgs) > 0 {
			diags = append(diags, dgs...)
		}
	}
	if len(diags) > 0 {
		return nil, &Diagnostics{Items: diags}
	}
	return w, nil
}

func (w *Workspace) claim(id, role string, f Form) *Diagnostic {
	if role == "" {
		return nil
	}
	if _, ok := w.Sources[id]; ok {
		d := errAt(f, "E_DUPLICATE_ID", "%s is declared twice; identities are not silently replaced", id)
		return &d
	}
	w.Sources[id] = SourceRef{Line: f.Line, Col: f.Col, Span: f.Span}
	return nil
}

func (w *Workspace) addRole(subject, role string, keys []string, f Form) {
	w.Roles = append(w.Roles, RoleBinding{
		Subject: subject,
		Role:    role,
		Keys:    keys,
		Source:  SourceRef{Line: f.Line, Col: f.Col, Span: f.Span},
	})
}

func (w *Workspace) lowerMapping(d decl) *Diagnostic {
	if len(d.args) < 2 || len(d.args) > 3 {
		dg := errAt(d.form, "E_MAP_SHAPE", "map takes an alias and a canonical id (map <alias> as <canonical>)")
		return &dg
	}
	alias := d.args[0].Text
	var target Form
	if len(d.args) == 3 {
		if d.args[1].Text != "as" || (d.args[1].Kind != FormSymbol && d.args[1].Kind != FormNil) {
			dg := errAt(d.args[1], "E_MAP_SHAPE", "map expects the word 'as' between the alias and the canonical id")
			return &dg
		}
		target = d.args[2]
	} else {
		target = d.args[1]
	}
	id, ok := parseCanonical(target.Text)
	if !ok {
		dg := errAt(target, "E_MAP_TARGET", "mapping target %q is not a canonical id", target.Text)
		return &dg
	}
	if _, exists := w.Aliases[alias]; exists {
		dg := errAt(d.args[0], "E_DUPLICATE_ALIAS", "alias %q is mapped twice", alias)
		return &dg
	}
	w.Aliases[alias] = id
	w.addRole(id, RoleMapping, []string{"alias:" + alias}, d.form)
	return nil
}

func (w *Workspace) lowerType(d decl) []Diagnostic {
	if len(d.args) < 3 || d.args[1].Text != "from" {
		return []Diagnostic{errAt(d.form, "E_TYPE_SHAPE", "type takes a symbol and an underlying id (type <Symbol> from <canonical>)")}
	}
	symbol := d.args[0].Text
	under, ok := w.ResolveRef(d.args[2].Text)
	if !ok {
		return []Diagnostic{errAt(d.args[2], "E_UNMAPPED", "underlying type %q is neither a canonical id nor a declared alias", d.args[2].Text)}
	}
	id, dg := w.typeID(symbol, d.form)
	if dg != nil {
		return []Diagnostic{*dg}
	}
	if dg := w.claim(id, RoleType, d.form); dg != nil {
		return []Diagnostic{*dg}
	}
	w.Namespace.Types = append(w.Namespace.Types, semantic.Type{
		ID:         core.CanonicalID(id),
		Symbol:     symbol,
		Kind:       semantic.TypeAlias,
		Underlying: core.CanonicalID(under),
	})
	w.addRole(id, RoleType, d.keyNames(), d.form)
	return nil
}

func (w *Workspace) typeID(symbol string, f Form) (string, *Diagnostic) {
	if id, ok := parseCanonical(symbol); ok && strings.Contains(symbol, ".") {
		return id, nil
	}
	seg, err := core.SymbolToSegment(symbol)
	if err != nil {
		d := errAt(f, "E_SYMBOL", "%s", err.Error())
		return "", &d
	}
	return string(w.Namespace.ID) + "." + seg, nil
}

func (w *Workspace) lowerData(d decl, namespace string) []Diagnostic {
	if len(d.args) != 1 || d.args[0].Kind != FormSymbol {
		return []Diagnostic{errAt(d.form, "E_DATA_SHAPE", "data takes exactly one symbol")}
	}
	sym := d.args[0].Text
	id, dg := w.dataID(sym, namespace, d.form)
	if dg != nil {
		return []Diagnostic{*dg}
	}
	if dg := w.claim(id, RoleData, d.form); dg != nil {
		return []Diagnostic{*dg}
	}
	data := semantic.Data{ID: core.CanonicalID(id), Symbol: sym}
	var diags []Diagnostic

	for _, k := range d.keys {
		switch k.name {
		case "description":
			if len(k.values) == 1 {
				data.Description = k.values[0].Text
			}
		case "display":
			if len(k.values) == 1 {
				data.Display = k.values[0].Text
			}
		case "attribute":
			attr, dgs := w.lowerAttribute(k.form, id)
			if len(dgs) > 0 {
				diags = append(diags, dgs...)
				continue
			}
			for _, existing := range data.Attributes {
				if existing.ID == attr.ID {
					diags = append(diags, errAt(k.form, "E_DUPLICATE_ID", "%s is declared twice in %s", attr.ID, id))
				}
			}
			data.Attributes = append(data.Attributes, attr)
		case "relation":
			rel, dgs := w.lowerRelation(k.form, id, namespace)
			if len(dgs) > 0 {
				diags = append(diags, dgs...)
				continue
			}
			data.Relations = append(data.Relations, rel)
			w.addRole(string(rel.ID), RoleRelation, relationShape(k.form), k.form)
		default:
			diags = append(diags, errAt(k.form, "E_UNKNOWN_KEY", "unknown data key %q", k.name))
		}
	}
	if len(diags) > 0 {
		return diags
	}
	if len(data.Attributes) == 0 {
		return []Diagnostic{errAt(d.form, "E_DATA_SHAPE", "data %s declares no attribute; a shape without attributes cannot carry typed operations", id)}
	}
	w.Namespace.Data = append(w.Namespace.Data, data)
	w.addRole(id, RoleData, d.keyNames(), d.form)
	return nil
}

func (w *Workspace) dataID(sym, namespace string, f Form) (string, *Diagnostic) {
	if id, ok := parseCanonical(sym); ok && strings.Contains(sym, ".") {
		if i := strings.LastIndex(id, "."); i > 0 {
			// A fully qualified data reference keeps its namespace prefix, but a
			// declaration in this source must belong to the declared namespace.
			prefix := id[:i]
			if prefix != namespace {
				d := errAt(f, "E_DATA_NAMESPACE", "data %s is declared in namespace %q, not %q", id, prefix, namespace)
				return "", &d
			}
		}
		return id, nil
	}
	seg, err := core.SymbolToSegment(sym)
	if err != nil {
		d := errAt(f, "E_SYMBOL", "%s", err.Error())
		return "", &d
	}
	return namespace + "." + seg, nil
}

func (w *Workspace) lowerAttribute(f Form, dataID string) (semantic.Attribute, []Diagnostic) {
	d, dg := newDecl(f)
	if dg != nil {
		return semantic.Attribute{}, []Diagnostic{*dg}
	}
	if len(d.args) < 2 || d.args[0].Kind != FormSymbol {
		return semantic.Attribute{}, []Diagnostic{errAt(f, "E_ATTRIBUTE_SHAPE", "attribute takes a symbol and a type")}
	}
	sym := d.args[0].Text
	var typeForm Form
	if len(d.args) >= 3 && d.args[1].Text == "type" {
		typeForm = d.args[2]
	} else {
		typeForm = d.args[1]
	}
	typeRef, ok := w.ResolveRef(typeForm.Text)
	if !ok {
		return semantic.Attribute{}, []Diagnostic{errAt(typeForm, "E_UNMAPPED", "type %q is neither a canonical id nor a declared alias", typeForm.Text)}
	}
	id := dataID + "." + mustSegmentOr(sym)
	if full, ok := parseCanonical(sym); ok && strings.Contains(sym, ".") {
		id = full
	}
	attr := semantic.Attribute{ID: core.CanonicalID(id), Symbol: sym, TypeRef: core.CanonicalID(typeRef)}
	for _, a := range d.args[2:] {
		switch a.Text {
		case "type":
			continue
		case "required":
			attr.Required = true
		}
	}
	if len(d.args) >= 3 && d.args[1].Text != "type" {
		for _, a := range d.args[2:] {
			if a.Text == "required" {
				attr.Required = true
			}
		}
	}
	if ml, ok := d.key("max-length"); ok && len(ml.values) == 1 {
		n, err := atoiStrict(ml.values[0].Text)
		if err != nil {
			return semantic.Attribute{}, []Diagnostic{errAt(ml.form, "E_MAX_LENGTH", "max-length takes a whole number")}
		}
		attr.MaxLength = &n
	}
	return attr, nil
}

func (w *Workspace) lowerRelation(f Form, dataID, namespace string) (semantic.Relation, []Diagnostic) {
	d, dg := newDecl(f)
	if dg != nil {
		return semantic.Relation{}, []Diagnostic{*dg}
	}
	if len(d.args) < 4 || d.args[0].Kind != FormSymbol || d.args[1].Text != "to" {
		return semantic.Relation{}, []Diagnostic{errAt(f, "E_RELATION_SHAPE", "relation takes a symbol, 'to', a target and a cardinality")}
	}
	sym := d.args[0].Text
	target, ok := w.ResolveRef(d.args[2].Text)
	if !ok {
		return semantic.Relation{}, []Diagnostic{errAt(d.args[2], "E_UNMAPPED", "relation target %q is neither a canonical id nor a declared alias", d.args[2].Text)}
	}
	card := semantic.Cardinality(d.args[3].Text)
	if card != semantic.CardinalityOne && card != semantic.CardinalityMany {
		return semantic.Relation{}, []Diagnostic{errAt(d.args[3], "E_CARDINALITY", "cardinality must be one or many, got %q", d.args[3].Text)}
	}
	id := dataID + "." + mustSegmentOr(sym)
	if full, ok := parseCanonical(sym); ok && strings.Contains(sym, ".") {
		id = full
	}
	rel := semantic.Relation{ID: core.CanonicalID(id), Symbol: sym, Target: core.CanonicalID(target), Cardinality: card}
	var diags []Diagnostic
	for _, k := range d.keys {
		switch k.name {
		case "key":
			if len(k.values) != 3 || k.values[1].Text != "->" {
				diags = append(diags, errAt(k.form, "E_RELATION_KEY", "key takes <source attribute> -> <target attribute>"))
				continue
			}
			src, ok := w.ResolveRef(k.values[0].Text)
			if !ok {
				diags = append(diags, errAt(k.values[0], "E_UNMAPPED", "key source %q is neither a canonical id nor a declared alias", k.values[0].Text))
				continue
			}
			dst, ok := w.ResolveRef(k.values[2].Text)
			if !ok {
				diags = append(diags, errAt(k.values[2], "E_UNMAPPED", "key target %q is neither a canonical id nor a declared alias", k.values[2].Text))
				continue
			}
			rel.Keys = append(rel.Keys, semantic.RelationKey{SourceAttribute: core.CanonicalID(src), TargetAttribute: core.CanonicalID(dst)})
		case "on-delete":
			if len(k.values) == 1 {
				rel.OnDelete = k.values[0].Text
			}
		default:
			diags = append(diags, errAt(k.form, "E_UNKNOWN_KEY", "unknown relation key %q", k.name))
		}
	}
	_ = namespace
	if len(diags) > 0 {
		return semantic.Relation{}, diags
	}
	return rel, nil
}

func relationShape(f Form) []string {
	d, dg := newDecl(f)
	if dg != nil {
		return nil
	}
	return d.keyNames()
}

var operatorInputKinds = map[string]semantic.OperatorInput{
	"number":   semantic.OperatorInputNumber,
	"date":     semantic.OperatorInputDate,
	"text":     semantic.OperatorInputText,
	"truth":    semantic.OperatorInputTruth,
	"any":      semantic.OperatorInputAny,
	"presence": semantic.OperatorInputPresence,
}

func (w *Workspace) lowerOperator(d decl, namespace string) []Diagnostic {
	if len(d.args) != 1 {
		return []Diagnostic{errAt(d.form, "E_OPERATOR_SHAPE", "operator takes exactly one canonical id")}
	}
	id, ok := w.ResolveRef(d.args[0].Text)
	if !ok || !strings.Contains(id, ".") {
		return []Diagnostic{errAt(d.args[0], "E_UNMAPPED", "operator %q must be a canonical id or a declared alias", d.args[0].Text)}
	}
	if dg := w.claim(id, RoleOperator, d.form); dg != nil {
		return []Diagnostic{*dg}
	}
	op := semantic.Operator{ID: core.CanonicalID(id), Symbol: lastSegment(id)}
	var diags []Diagnostic
	for _, k := range d.keys {
		switch k.name {
		case "takes":
			if len(k.values) != 2 || k.values[0].Kind != FormSymbol {
				diags = append(diags, errAt(k.form, "E_TAKES_SHAPE", "takes takes a name and an input kind (takes <name> <number|date|text|truth|any|presence>)"))
				continue
			}
			name := k.values[0].Text
			kind, ok := operatorInputKinds[k.values[1].Text]
			if !ok {
				diags = append(diags, errAt(k.values[1], "E_OPERATOR_INPUT_TYPE", "unknown operator input kind %q", k.values[1].Text))
				continue
			}
			op.Inputs = append(op.Inputs, semantic.OperatorInputDeclaration{Name: name, Type: kind})
		case "refutes-on-some-rows":
			if len(k.values) != 0 {
				diags = append(diags, errAt(k.form, "E_FLAG_SHAPE", "refutes-on-some-rows takes no value"))
			}
			op.RefutesOnSomeRows = true
		case "confirms-on-some-rows":
			if len(k.values) != 0 {
				diags = append(diags, errAt(k.form, "E_FLAG_SHAPE", "confirms-on-some-rows takes no value"))
			}
			op.ConfirmsOnSomeRows = true
		default:
			diags = append(diags, errAt(k.form, "E_UNKNOWN_KEY", "unknown operator key %q", k.name))
		}
	}
	if len(diags) > 0 {
		return diags
	}
	if len(op.Inputs) == 0 {
		return []Diagnostic{errAt(d.form, "E_OPERATOR_SHAPE", "operator %s declares no input; a rule could not bind one", id)}
	}
	op.Input = op.Inputs[0].Type
	op.InputName = op.Inputs[0].Name
	if op.RefutesOnSomeRows && op.ConfirmsOnSomeRows {
		return []Diagnostic{errAt(d.form, "E_OPERATOR_SHAPE", "an operator states at most one of refutes-on-some-rows and confirms-on-some-rows")}
	}
	w.Operators[id] = op
	w.Namespace.Operators = append(w.Namespace.Operators, op)
	w.addRole(id, RoleOperator, d.keyNames(), d.form)
	_ = namespace
	return nil
}

func (w *Workspace) lowerRule(d decl, namespace string) []Diagnostic {
	if len(d.args) != 1 {
		return []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "rule takes exactly one canonical id")}
	}
	id, ok := w.ResolveRef(d.args[0].Text)
	if !ok || !strings.Contains(id, ".") {
		return []Diagnostic{errAt(d.args[0], "E_UNMAPPED", "rule %q must be a canonical id or a declared alias", d.args[0].Text)}
	}
	attrEntry, hasAttr := d.key("attribute")
	isEntry, hasIs := d.key("is")
	if !hasAttr || len(attrEntry.values) != 1 {
		return []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "rule %s must state exactly one attribute", id)}
	}
	if !hasIs || len(isEntry.values) != 1 || isEntry.values[0].Kind != FormSymbol {
		return []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "rule %s must state exactly one 'is <kind|operator>'", id)}
	}
	attr, ok := w.ResolveRef(attrEntry.values[0].Text)
	if !ok {
		return []Diagnostic{errAt(attrEntry.values[0], "E_UNMAPPED", "attribute %q is neither a canonical id nor a declared alias", attrEntry.values[0].Text)}
	}
	val := semantic.Validation{ID: core.CanonicalID(id), Symbol: lastSegment(id), Attribute: core.CanonicalID(attr)}
	kind := isEntry.values[0].Text
	switch kind {
	case "positive":
		val.Kind = semantic.ValidationPositive
	case "relation-unique":
		val.Kind = semantic.ValidationRelationUnique
		relEntry, ok := d.key("relation")
		if !ok || len(relEntry.values) != 1 {
			return []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "relation-unique rule %s must state exactly one relation", id)}
		}
		rel, ok := w.ResolveRef(relEntry.values[0].Text)
		if !ok {
			return []Diagnostic{errAt(relEntry.values[0], "E_UNMAPPED", "relation %q is neither a canonical id nor a declared alias", relEntry.values[0].Text)}
		}
		val.Relation = core.CanonicalID(rel)
	default:
		op, ok := w.ResolveRef(kind)
		if !ok {
			return []Diagnostic{errAt(isEntry.values[0], "E_RULE_IS", "rule %s says 'is %s'; expected positive, relation-unique, or a declared operator", id, kind)}
		}
		operator, ok := w.Operators[op]
		if !ok {
			return []Diagnostic{errAt(isEntry.values[0], "E_OPERATOR_UNKNOWN", "rule %s refers to operator %s, which this source does not declare", id, op)}
		}
		val.Kind = semantic.ValidationOperator
		val.Operator = core.CanonicalID(op)
		assignments := w.ruleInputs(d, operator, attr)
		if len(assignments) == 0 {
			return []Diagnostic{errAt(d.form, "E_INPUT_UNBOUND", "rule %s binds none of operator %s's inputs", id, op)}
		}
		val.Inputs = assignments
	}
	if dg := w.claim(id, RoleRule, d.form); dg != nil {
		return []Diagnostic{*dg}
	}
	subject, ok := dataPrefix(attr)
	if !ok {
		return []Diagnostic{errAt(attrEntry.values[0], "E_RULE_SUBJECT", "attribute %s has no data prefix to read rows from", attr)}
	}
	// A named relation must read rows of the same data the attribute belongs
	// to. Guessing a join or a second subject would silently change the rule.
	target := subject
	if val.Kind == semantic.ValidationRelationUnique {
		rel := w.relationByID(string(val.Relation))
		if rel == nil {
			return []Diagnostic{errAt(d.form, "E_RULE_RELATION", "relation %s is not declared by any data in this source", val.Relation)}
		}
		target = string(rel.Target)
		if !strings.HasPrefix(attr, target+".") {
			return []Diagnostic{errAt(attrEntry.values[0], "E_RULE_SUBJECT", "attribute %s does not belong to relation %s's target %s", attr, val.Relation, target)}
		}
		subject = target
	}
	w.Namespace.Validations = append(w.Namespace.Validations, val)
	w.Rules = append(w.Rules, RuleDecl{
		Rule:       val,
		Subject:    subject,
		Attribute:  attr,
		OperatorID: string(val.Operator),
		RelationID: string(val.Relation),
		Target:     target,
		Source:     SourceRef{Line: d.form.Line, Col: d.form.Col, Span: d.form.Span},
	})
	w.addRole(id, RoleRule, d.keyNames(), d.form)
	// The subject data is the same carrier read by a second purpose. The
	// binding records the use; it is not an authorization for that purpose.
	w.addRole(subject, "rule-subject", []string{"by:" + id}, d.form)
	return nil
}

func (w *Workspace) relationByID(id string) *semantic.Relation {
	for i := range w.Namespace.Data {
		for j := range w.Namespace.Data[i].Relations {
			if string(w.Namespace.Data[i].Relations[j].ID) == id {
				return &w.Namespace.Data[i].Relations[j]
			}
		}
	}
	return nil
}

func (w *Workspace) ruleInputs(d decl, op semantic.Operator, attr string) []semantic.ValidationInputAssignment {
	var out []semantic.ValidationInputAssignment
	named := map[string]semantic.ValidationInputAssignment{}
	for _, k := range d.keysNamed("input") {
		if len(k.values) != 2 {
			continue
		}
		name := k.values[0].Text
		value, ok := w.ResolveRef(k.values[1].Text)
		if !ok {
			value = k.values[1].Text
		}
		named[name] = semantic.ValidationInputAssignment{Name: name, Value: value}
	}
	for i, in := range op.Inputs {
		if a, ok := named[in.Name]; ok {
			out = append(out, a)
			continue
		}
		if i == 0 {
			out = append(out, semantic.ValidationInputAssignment{Name: in.Name, Value: attr})
		}
	}
	return out
}

func dataPrefix(id string) (string, bool) {
	i := strings.LastIndex(id, ".")
	if i <= 0 {
		return "", false
	}
	return id[:i], true
}

func lastSegment(id string) string {
	i := strings.LastIndex(id, ".")
	if i < 0 {
		return id
	}
	return id[i+1:]
}

func mustSegmentOr(sym string) string {
	if seg, err := core.SymbolToSegment(sym); err == nil {
		return seg
	}
	return sym
}

func atoiStrict(s string) (int, error) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, err
	}
	return n, nil
}
