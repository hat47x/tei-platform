package dslsurface

import (
	"strconv"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/sourceindex"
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
	// RoleImplementation is the selection of an implementation for a declared
	// operator. The contract and the implementation are separate declarations;
	// a selection is not an acceptance or an execution grant.
	RoleImplementation = "implementation"
	// RoleExample is the use of one Data by an example table: the rows are
	// records of that Data and the expectations name rules. The rows are data,
	// not a definition.
	RoleExample = "example"
)

// SourceRef locates one declaration in the decoded source.
type SourceRef struct {
	File   string `json:"file,omitempty"`
	Line   int    `json:"line"`
	Col    int    `json:"col"`
	Span   Span   `json:"-"`
	Origin string `json:"-"`
}

// RoleBinding records one declared use of a subject. Keys are the key lines the
// declaration carried, in source order.
type RoleBinding struct {
	Subject string    `json:"subject"`
	Role    string    `json:"role"`
	Keys    []string  `json:"keys"`
	Source  SourceRef `json:"source"`
}

// RuleInput is one typed binding of an operator input: either a reference to
// an attribute (Ref) or a constant read by the surface (Constant). The authored
// text is also kept in semantic.Validation.Inputs so the candidate matches the
// product rule-authoring surface.
type RuleInput struct {
	Name      string
	Ref       string
	Constant  *TypedValue
	AbsentAs  string
	IfPresent bool
}

// RuleDecl is a lowered rule plus the facts the typed evaluator needs. It is a
// projection of the semantic.Validation, not a second rule model.
type RuleDecl struct {
	Rule          semantic.Validation
	Subject       string
	Attribute     string
	OperatorID    string
	RelationID    string
	Target        string
	Compared      string
	IfPresent     bool
	GroupBy       string
	ScopeRelation string
	Inputs        []RuleInput
	Source        SourceRef
}

// Workspace is the lowered form of one source. Namespace is the existing
// semantic candidate type; the rest is surface metadata used by the roles view
// and the typed evaluator.
type Workspace struct {
	Namespace semantic.Namespace
	Aliases   map[string]string
	// AliasOrder is the order the map lines declared their aliases.
	AliasOrder      []string
	Operators       map[string]semantic.Operator
	Implementations map[string]string
	Rules           []RuleDecl
	Roles           []RoleBinding
	Sources         map[string]SourceRef
	Examples        []ExampleTable
	// Forms is the expanded source this Workspace was lowered from. A Shell
	// can append another source and lower again; a Workspace loaded through
	// workspace.Load has no forms and cannot be extended this way.
	Forms []Form
	// AuthoredForms is the source as the author wrote it, before macro
	// expansion. A review surface uses it to show which macro call produced
	// which declaration; Forms alone cannot answer that, because the macro
	// declarations and calls are gone after expansion. Nil means the caller
	// built this Workspace without keeping the authored forms.
	AuthoredForms []Form
	// SourceIndex is the product's canonical Source Index for this Workspace,
	// attached by LoadWorkspace. It is the authority for where a declaration is
	// written: a review surface cites it instead of restating a position. Nil
	// means no index was attached and no citation can be made.
	SourceIndex *sourceindex.Index
	// Root is the Workspace directory this view was loaded from, recorded by
	// LoadWorkspace. It lets a review surface read the artifacts the Source
	// Index cites, whose paths are workspace-relative. Empty means the
	// Workspace was not loaded from a directory.
	Root string
}

// LowerSource reads and lowers one file and stamps its path into the stored
// source references.
func LowerSource(path string, src []byte) (*Workspace, error) {
	forms, err := ReadFile(path, src)
	if err != nil {
		return nil, err
	}
	w, err := Lower(forms)
	if err != nil {
		return nil, err
	}
	for i := range w.Roles {
		if w.Roles[i].Source.File == "" {
			w.Roles[i].Source.File = path
			if w.Roles[i].Role == RoleExample {
				w.Roles[i].Source.Origin = "reader"
			}
		}
	}
	for i := range w.Rules {
		if w.Rules[i].Source.File == "" {
			w.Rules[i].Source.File = path
		}
	}
	for id, ref := range w.Sources {
		if ref.File == "" {
			ref.File = path
			w.Sources[id] = ref
		}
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

// candidateKeyDecl is a candidate-key block before its fields are checked
// against the attributes the Data declares.
type candidateKeyDecl struct {
	id     string
	symbol string
	attrs  []string
	seen   map[string]bool
	form   Form
}

// functionalDependencyDecl is a functional-dependency block before its
// attributes are checked against the Data.
type functionalDependencyDecl struct {
	id           string
	symbol       string
	determinants []string
	dependents   []string
	seenDet      map[string]bool
	seenDep      map[string]bool
	form         Form
}

// declKeyNames lists, for each declaration head, the child heads that are key
// lines. A group written on the same line whose head is one of them is lowered
// as a key line, which is what makes the parenthesised surface legal: the
// parentheses only spell the same carrier that indentation spells.
var declKeyNames = map[string]map[string]bool{
	"data":          {"attribute": true, "relation": true, "description": true, "display": true, "script": true, "candidate-key": true, "functional-dependency": true},
	"relation":      {"key": true, "on-delete": true},
	"operator":      {"takes": true, "refutes-on-some-rows": true, "confirms-on-some-rows": true},
	"rule":          {"attribute": true, "relation": true, "is": true, "input": true, "group-by": true, "per": true},
	"macro":         {"params": true, "template": true},
	"candidate-key": {"field": true},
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
		Aliases:         map[string]string{},
		Operators:       map[string]semantic.Operator{},
		Implementations: map[string]string{},
		Sources:         map[string]SourceRef{},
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
		case "implement":
			d, dg := newDecl(f)
			if dg != nil {
				return nil, &Diagnostics{Items: []Diagnostic{*dg}}
			}
			dg = w.lowerImplementation(d)
			if dg != nil {
				return nil, &Diagnostics{Items: []Diagnostic{*dg}}
			}
		}
	}
	if namespace == "" {
		return nil, &Diagnostics{Items: []Diagnostic{{Code: "E_NAMESPACE", Message: "a source must declare its namespace"}}}
	}
	w.Namespace.ID = core.CanonicalID(namespace)

	// Pass 2a lowers the declarations a rule may refer to: Type, Data (with
	// its Attributes and Relations) and Operator. Rules are lowered after them,
	// because a rule may name an operator or relation declared later in the
	// same source, or in another source read together with it.
	var ruleForms []Form
	for _, f := range expanded {
		head, _ := f.Head()
		switch head {
		case "namespace", "map", "alias", "implement":
			continue
		case "rule":
			ruleForms = append(ruleForms, f)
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

	// Pass 2b lowers every rule in source order, with all declarations above
	// already present.
	for _, f := range ruleForms {
		d, dg := newDecl(f)
		if dg != nil {
			return nil, &Diagnostics{Items: []Diagnostic{*dg}}
		}
		if dgs := w.lowerRule(d, namespace); len(dgs) > 0 {
			diags = append(diags, dgs...)
		}
	}
	if len(diags) > 0 {
		return nil, &Diagnostics{Items: diags}
	}
	// A selection must name an operator declared by the same source. A
	// selection that names nothing would look like an implementation and could
	// never be asked.
	for op := range w.Implementations {
		if _, ok := w.Operators[op]; !ok {
			return nil, &Diagnostics{Items: []Diagnostic{{Code: "E_IMPLEMENT_OPERATOR", Message: "implementation selects operator " + op + ", which this source does not declare"}}}
		}
	}
	w.Forms = expanded
	w.AuthoredForms = forms
	return w, nil
}

func sourceRefForForm(form Form) SourceRef {
	return SourceRef{File: form.File, Line: form.Line, Col: form.Col, Span: form.Span}
}

func (w *Workspace) claim(id, role string, f Form) *Diagnostic {
	if role == "" {
		return nil
	}
	if _, ok := w.Sources[id]; ok {
		d := errAt(f, "E_DUPLICATE_ID", "%s is declared twice; identities are not silently replaced", id)
		return &d
	}
	w.Sources[id] = sourceRefForForm(f)
	return nil
}

func (w *Workspace) addRole(subject, role string, keys []string, f Form) {
	w.Roles = append(w.Roles, RoleBinding{
		Subject: subject,
		Role:    role,
		Keys:    keys,
		Source:  sourceRefForForm(f),
	})
}

func isLocalAlias(name string) bool {
	if name == "" || name[0] < 'a' || name[0] > 'z' {
		return false
	}
	for i := 1; i < len(name); i++ {
		c := name[i]
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' {
			continue
		}
		return false
	}
	return true
}

func (w *Workspace) lowerMapping(d decl) *Diagnostic {
	if len(d.args) < 2 || len(d.args) > 3 {
		dg := errAt(d.form, "E_MAP_SHAPE", "map takes an alias and a canonical id (map <alias> as <canonical>)")
		return &dg
	}
	alias := d.args[0].Text
	if !isLocalAlias(alias) {
		dg := errAt(d.args[0], "E_MAP_ALIAS", "alias %q is not a lowercase local name", alias)
		return &dg
	}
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
	w.AliasOrder = append(w.AliasOrder, alias)
	w.addRole(id, RoleMapping, []string{"alias:" + alias}, d.form)
	return nil
}

func (w *Workspace) lowerImplementation(d decl) *Diagnostic {
	if len(d.args) != 3 {
		dg := errAt(d.form, "E_IMPLEMENT_SHAPE", "implement takes an operator, 'use' and an implementation id (implement <operator> use <implementation>)")
		return &dg
	}
	if d.args[1].Text != "use" && d.args[1].Text != "as" {
		dg := errAt(d.args[1], "E_IMPLEMENT_SHAPE", "implement expects 'use' between the operator and the implementation")
		return &dg
	}
	op, ok := parseCanonical(d.args[0].Text)
	if !ok {
		dg := errAt(d.args[0], "E_IMPLEMENT_SHAPE", "operator %q is not a canonical id", d.args[0].Text)
		return &dg
	}
	impl, ok := parseImplementationName(d.args[2].Text)
	if !ok {
		dg := errAt(d.args[2], "E_IMPLEMENT_SHAPE", "implementation %q is not an implementation name", d.args[2].Text)
		return &dg
	}
	if _, exists := w.Implementations[op]; exists {
		dg := errAt(d.args[0], "E_DUPLICATE_IMPLEMENTATION", "operator %s already selects an implementation", op)
		return &dg
	}
	w.Implementations[op] = impl
	w.addRole(op, RoleImplementation, []string{"use:" + impl}, d.form)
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
	var values []string
	if len(d.args) > 3 {
		if d.args[3].Text != "values" {
			return []Diagnostic{errAt(d.args[3], "E_TYPE_SHAPE", "type takes `values` followed by quoted values or no option")}
		}
		for _, value := range d.args[4:] {
			if value.Kind != FormString {
				return []Diagnostic{errAt(value, "E_TYPE_VALUE", "type values are quoted strings")}
			}
			values = append(values, value.Text)
		}
	}
	if dg := w.claim(id, RoleType, d.form); dg != nil {
		return []Diagnostic{*dg}
	}
	w.Namespace.Types = append(w.Namespace.Types, semantic.Type{
		ID:         core.CanonicalID(id),
		Symbol:     symbol,
		Kind:       semantic.TypeAlias,
		Underlying: core.CanonicalID(under),
		Values:     values,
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
	var candidates []candidateKeyDecl
	var fds []functionalDependencyDecl
	businessIDs := map[string]bool{}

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
		case "script":
			if len(k.values) == 1 {
				data.Script = k.values[0].Text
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
		case "candidate-key":
			cd, dg := newDecl(k.form)
			if dg != nil {
				diags = append(diags, *dg)
				continue
			}
			if len(cd.args) != 1 {
				diags = append(diags, errAt(k.form, "E_CANDIDATE_KEY_SHAPE", "candidate-key takes one symbol"))
				continue
			}
			symbol := cd.args[0].Text
			keyID := id + "." + mustSegmentOr(symbol)
			if full, ok := parseCanonical(symbol); ok && strings.Contains(symbol, ".") {
				keyID = full
			}
			if businessIDs[keyID] {
				diags = append(diags, errAt(k.form, "E_DUPLICATE_ID", "%s is declared twice in %s", keyID, id))
				continue
			}
			businessIDs[keyID] = true
			var attrs []string
			for _, field := range cd.keys {
				if field.name != "field" || len(field.values) != 1 {
					diags = append(diags, errAt(field.form, "E_CANDIDATE_KEY_FIELD", "candidate-key fields are written `field <attribute>`"))
					continue
				}
				attrID := field.values[0].Text
				if full, ok := parseCanonical(attrID); ok && strings.Contains(attrID, ".") {
					attrs = append(attrs, full)
				} else {
					attrs = append(attrs, id+"."+mustSegmentOr(attrID))
				}
			}
			candidates = append(candidates, candidateKeyDecl{id: keyID, symbol: symbol, attrs: attrs, seen: map[string]bool{}, form: k.form})
		case "functional-dependency":
			cd, dg := newDecl(k.form)
			if dg != nil {
				diags = append(diags, *dg)
				continue
			}
			if len(cd.args) != 1 {
				diags = append(diags, errAt(k.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "functional-dependency takes one symbol"))
				continue
			}
			symbol := cd.args[0].Text
			fdID := id + "." + mustSegmentOr(symbol)
			if full, ok := parseCanonical(symbol); ok && strings.Contains(symbol, ".") {
				fdID = full
			}
			if businessIDs[fdID] {
				diags = append(diags, errAt(k.form, "E_DUPLICATE_ID", "%s is declared twice in %s", fdID, id))
				continue
			}
			businessIDs[fdID] = true
			fd := functionalDependencyDecl{id: fdID, symbol: symbol, seenDet: map[string]bool{}, seenDep: map[string]bool{}, form: k.form}
			seenDependent := false
			for _, field := range cd.keys {
				switch field.name {
				case "determinant", "dependent":
					if field.name == "determinant" && seenDependent {
						diags = append(diags, errAt(field.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "determinants must precede dependents"))
						continue
					}
					if field.name == "dependent" {
						seenDependent = true
					}
					if len(field.values) != 1 {
						diags = append(diags, errAt(field.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "%s takes one attribute", field.name))
						continue
					}
					attrID := field.values[0].Text
					if full, ok := parseCanonical(attrID); ok && strings.Contains(attrID, ".") {
						attrID = full
					} else {
						attrID = id + "." + mustSegmentOr(attrID)
					}
					if field.name == "determinant" {
						fd.determinants = append(fd.determinants, attrID)
					} else {
						fd.dependents = append(fd.dependents, attrID)
					}
				default:
					diags = append(diags, errAt(field.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "functional-dependency members are determinant or dependent"))
				}
			}
			fds = append(fds, fd)
		default:
			diags = append(diags, errAt(k.form, "E_UNKNOWN_KEY", "unknown data key %q", k.name))
		}
	}
	for _, c := range candidates {
		if len(c.attrs) == 0 {
			diags = append(diags, errAt(c.form, "E_CANDIDATE_KEY_SHAPE", "candidate-key %s has no field", c.id))
			continue
		}
		for _, attr := range c.attrs {
			if c.seen[attr] {
				diags = append(diags, errAt(c.form, "E_CANDIDATE_KEY_FIELD", "candidate-key %s names %s twice", c.id, attr))
				continue
			}
			c.seen[attr] = true
			found := false
			for _, declared := range data.Attributes {
				if string(declared.ID) == attr {
					found = true
				}
			}
			if !found {
				diags = append(diags, errAt(c.form, "E_CANDIDATE_KEY_FIELD", "candidate-key %s names %s, which %s does not declare", c.id, attr, data.ID))
			}
		}
		if len(diags) > 0 {
			continue
		}
		attrs := make([]core.CanonicalID, 0, len(c.attrs))
		for _, attr := range c.attrs {
			attrs = append(attrs, core.CanonicalID(attr))
		}
		data.CandidateKeys = append(data.CandidateKeys, semantic.CandidateKey{
			ID: core.CanonicalID(c.id), Symbol: c.symbol, Attributes: attrs,
		})
	}
	for _, fd := range fds {
		if len(fd.determinants) == 0 || len(fd.dependents) == 0 {
			diags = append(diags, errAt(fd.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "functional-dependency %s needs determinants and dependents", fd.id))
			continue
		}
		declared := func(attr string) bool {
			for _, candidate := range data.Attributes {
				if string(candidate.ID) == attr {
					return true
				}
			}
			return false
		}
		for _, attr := range fd.determinants {
			if fd.seenDet[attr] {
				diags = append(diags, errAt(fd.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "determinant %s is named twice", attr))
				continue
			}
			fd.seenDet[attr] = true
			if !declared(attr) {
				diags = append(diags, errAt(fd.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "determinant %s is not an attribute of %s", attr, data.ID))
			}
		}
		for _, attr := range fd.dependents {
			if fd.seenDep[attr] {
				diags = append(diags, errAt(fd.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "dependent %s is named twice", attr))
				continue
			}
			fd.seenDep[attr] = true
			if !declared(attr) {
				diags = append(diags, errAt(fd.form, "E_FUNCTIONAL_DEPENDENCY_SHAPE", "dependent %s is not an attribute of %s", attr, data.ID))
			}
		}
		if len(diags) > 0 {
			continue
		}
		det := make([]core.CanonicalID, 0, len(fd.determinants))
		for _, attr := range fd.determinants {
			det = append(det, core.CanonicalID(attr))
		}
		dep := make([]core.CanonicalID, 0, len(fd.dependents))
		for _, attr := range fd.dependents {
			dep = append(dep, core.CanonicalID(attr))
		}
		data.FunctionalDependencies = append(data.FunctionalDependencies, semantic.FunctionalDependency{
			ID: core.CanonicalID(fd.id), Symbol: fd.symbol, Determinants: det, Dependents: dep,
		})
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
	modStart := 2
	if len(d.args) >= 3 && d.args[1].Text == "type" {
		modStart = 3
	}
	var diags []Diagnostic
	for i := modStart; i < len(d.args); i++ {
		switch d.args[i].Text {
		case "type":
			continue
		case "required":
			attr.Required = true
		case "immutable":
			attr.Immutable = true
		case "description", "display", "value":
			if i+1 >= len(d.args) || d.args[i+1].Kind != FormString {
				diags = append(diags, errAt(d.args[i], "E_ATTRIBUTE_MODIFIER", "%s takes a quoted string", d.args[i].Text))
				i++
				continue
			}
			text := d.args[i+1].Text
			switch d.args[i].Text {
			case "description":
				attr.Description = text
			case "display":
				attr.Display = text
			case "value":
				v := text
				attr.Value = &v
			}
			i++
		case "max-length":
			if i+1 >= len(d.args) {
				diags = append(diags, errAt(d.args[i], "E_MAX_LENGTH", "max-length takes a whole number"))
				continue
			}
			n, err := atoiStrict(d.args[i+1].Text)
			if err != nil || n < 1 {
				diags = append(diags, errAt(d.args[i+1], "E_MAX_LENGTH", "max-length must be a positive whole number, not %q", d.args[i+1].Text))
				i++
				continue
			}
			attr.MaxLength = &n
			i++
		case "role":
			if i+1 >= len(d.args) || d.args[i+1].Kind != FormSymbol {
				diags = append(diags, errAt(d.args[i], "E_ATTRIBUTE_MODIFIER", "role takes a name"))
				i++
				continue
			}
			attr.Role = d.args[i+1].Text
			i++
		default:
			diags = append(diags, errAt(d.args[i], "E_ATTRIBUTE_MODIFIER", "unknown attribute option %q", d.args[i].Text))
		}
	}
	if ml, ok := d.key("max-length"); ok && len(ml.values) == 1 {
		n, err := atoiStrict(ml.values[0].Text)
		if err != nil || n < 1 {
			diags = append(diags, errAt(ml.form, "E_MAX_LENGTH", "max-length takes a positive whole number"))
		} else {
			attr.MaxLength = &n
		}
	}
	if len(diags) > 0 {
		return semantic.Attribute{}, diags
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
			src, dg := w.keyEndpoint(k.values[0].Text, dataID, k.values[0])
			if dg != nil {
				diags = append(diags, *dg)
				continue
			}
			dst, dg := w.keyEndpoint(k.values[2].Text, target, k.values[2])
			if dg != nil {
				diags = append(diags, *dg)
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

// keyEndpoint resolves one relation key endpoint. A declared alias or a
// qualified canonical id is taken as written; a bare local symbol names an
// attribute of the Data that owns this end of the key (the source Data for the
// source attribute, the target Data for the target attribute). The product's
// native grammar requires qualified ids, so a local symbol is qualified here
// rather than stored as a single-segment "canonical" id the product would
// reject as an unknown attribute.
func (w *Workspace) keyEndpoint(text string, owner string, f Form) (string, *Diagnostic) {
	if id, ok := w.Aliases[text]; ok {
		return id, nil
	}
	if strings.Contains(text, ".") {
		if id, ok := parseCanonical(text); ok {
			return id, nil
		}
		d := errAt(f, "E_UNMAPPED", "key endpoint %q is not a canonical id", text)
		return "", &d
	}
	return owner + "." + mustSegmentOr(text), nil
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

// lowerOperator reads an operator declaration. Both spellings of the same
// contract are accepted: the structured `takes <name> <type>` form and the
// product rule-authoring form `takes <name>: <type> of each row absent as
// <name>`, plus `refutes on some rows` / `confirms on some rows`.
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
	unnamed := 0
	for _, k := range d.keys {
		switch k.name {
		case "takes":
			input, explicitName, dg := parseTakes(k)
			if dg != nil {
				diags = append(diags, *dg)
				continue
			}
			if !explicitName {
				unnamed++
			}
			op.Inputs = append(op.Inputs, input)
		case "refutes", "confirms":
			flag, dg := parseRowsFlag(k)
			if dg != nil {
				diags = append(diags, *dg)
				continue
			}
			if flag == "refutes" {
				op.RefutesOnSomeRows = true
			} else {
				op.ConfirmsOnSomeRows = true
			}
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
	// An unnamed input answers to the name "value". Two of them could never be
	// assigned, so a multi-input operator must name every input.
	if len(op.Inputs) > 1 && unnamed > 0 {
		return []Diagnostic{errAt(d.form, "E_OPERATOR_SHAPE", "operator %s has %d unnamed input(s); an operator with more than one input must name them all", id, unnamed)}
	}
	seenInput := map[string]bool{}
	for _, in := range op.Inputs {
		if seenInput[in.Name] {
			return []Diagnostic{errAt(d.form, "E_OPERATOR_SHAPE", "operator %s declares input %q twice", id, in.Name)}
		}
		seenInput[in.Name] = true
	}
	op.Input = op.Inputs[0].Type
	op.InputName = op.Inputs[0].Name
	op.AbsentAs = op.Inputs[0].AbsentAs
	if op.RefutesOnSomeRows && op.ConfirmsOnSomeRows {
		return []Diagnostic{errAt(d.form, "E_OPERATOR_SHAPE", "an operator states at most one of refutes on some rows and confirms on some rows")}
	}
	w.Operators[id] = op
	w.Namespace.Operators = append(w.Namespace.Operators, op)
	w.addRole(id, RoleOperator, d.keyNames(), d.form)
	_ = namespace
	return nil
}

// parseTakes reads one takes line. The type word is position one for the
// structured form (`takes value number`) and follows a colon for the product
// form (`takes value: number of each row`); the colon is already a separator,
// so both arrive as the same tokens.
func parseTakes(k keyEntry) (semantic.OperatorInputDeclaration, bool, *Diagnostic) {
	words := k.values
	if len(words) == 0 || words[0].Kind != FormSymbol {
		d := errAt(k.form, "E_TAKES_SHAPE", "takes takes a name and an input kind (takes <name>: <number|date|text|truth|any|presence>)")
		return semantic.OperatorInputDeclaration{}, false, &d
	}
	var name string
	var kindWord string
	var rest []Form
	explicit := false
	if kind, ok := operatorInputKinds[words[0].Text]; ok {
		// Unnamed single-input form: `takes number`.
		name = "value"
		kindWord = string(kind)
		rest = words[1:]
	} else {
		if len(words) < 2 {
			d := errAt(k.form, "E_TAKES_SHAPE", "takes %q has no input kind; write takes <name>: <number|date|text|truth|any|presence>", words[0].Text)
			return semantic.OperatorInputDeclaration{}, false, &d
		}
		name = words[0].Text
		if _, err := core.ParseLocalName(name); err != nil {
			d := errAt(words[0], "E_TAKES_SHAPE", "%q is not a usable input name: %v", name, err)
			return semantic.OperatorInputDeclaration{}, false, &d
		}
		kindWord = words[1].Text
		rest = words[2:]
		explicit = true
	}
	kind, ok := operatorInputKinds[kindWord]
	if !ok {
		d := errAt(k.form, "E_OPERATOR_INPUT_TYPE", "unknown operator input kind %q", kindWord)
		return semantic.OperatorInputDeclaration{}, false, &d
	}
	in := semantic.OperatorInputDeclaration{Name: name, Type: kind}
	for i := 0; i < len(rest); {
		switch rest[i].Text {
		case "of":
			if i+2 >= len(rest) || rest[i+1].Text != "each" || rest[i+2].Text != "row" {
				d := errAt(rest[i], "E_TAKES_MODIFIER", "expected \"of each row\"")
				return semantic.OperatorInputDeclaration{}, false, &d
			}
			in.OfEachRow = true
			if !explicit {
				d := errAt(rest[i], "E_TAKES_SHAPE", "of each row requires a named input; write takes <name>: <type> of each row")
				return semantic.OperatorInputDeclaration{}, false, &d
			}
			i += 3
		case "absent":
			if i+2 >= len(rest) || rest[i+1].Text != "as" {
				d := errAt(rest[i], "E_TAKES_MODIFIER", "expected \"absent as <name>\"")
				return semantic.OperatorInputDeclaration{}, false, &d
			}
			owner, err := core.ParseLocalName(rest[i+2].Text)
			if err != nil {
				d := errAt(rest[i+2], "E_TAKES_MODIFIER", "%q is not a usable absent name: %v", rest[i+2].Text, err)
				return semantic.OperatorInputDeclaration{}, false, &d
			}
			in.AbsentAs = string(owner)
			i += 3
		default:
			d := errAt(rest[i], "E_TAKES_MODIFIER", "unexpected %q after the input type; accepted are \"of each row\" and \"absent as <name>\"", rest[i].Text)
			return semantic.OperatorInputDeclaration{}, false, &d
		}
	}
	return in, explicit, nil
}

func parseRowsFlag(k keyEntry) (string, *Diagnostic) {
	if len(k.values) != 3 || k.values[0].Text != "on" || k.values[1].Text != "some" || k.values[2].Text != "rows" {
		verb := k.name
		d := errAt(k.form, "E_FLAG_SHAPE", "write %s on some rows", verb)
		return "", &d
	}
	return k.name, nil
}

// lowerRule accepts two spellings of the same declaration:
//
//   - the structured form with `attribute` / `relation` / `is` key lines,
//   - the product rule-authoring form, where one line states the predicate
//     after the subject: `<subject> is positive`,
//     `<subject> is unique per <relation>`,
//     `<subject> is <operator> low: 0 high: 100`.
//
// The second form is the surface `syntax.ParseRuleAuthoringFile` already reads,
// so the same source text can be compared between the two readers.
func (w *Workspace) lowerRule(d decl, namespace string) []Diagnostic {
	if len(d.args) != 1 {
		return []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "rule takes exactly one canonical id")}
	}
	id, ok := w.ResolveRef(d.args[0].Text)
	if !ok || !strings.Contains(id, ".") {
		return []Diagnostic{errAt(d.args[0], "E_UNMAPPED", "rule %q must be a canonical id or a declared alias", d.args[0].Text)}
	}

	var (
		val         semantic.Validation
		attr        string
		attrForm    Form
		inputs      []RuleInput
		compared    string
		ifPresent   bool
		diagnostics []Diagnostic
	)
	productStyle := func() bool {
		_, hasAttr := d.key("attribute")
		return !hasAttr
	}()
	scopeRelation, sd := w.ruleScope(&d, productStyle)
	if sd != nil {
		return []Diagnostic{*sd}
	}
	groupBy, gd := w.ruleGroupBy(&d, productStyle)
	if gd != nil {
		return []Diagnostic{*gd}
	}
	if productStyle {
		val, attr, attrForm, inputs, compared, ifPresent, diagnostics = w.lowerProductRule(d, id)
	} else {
		val, attr, attrForm, inputs, compared, ifPresent, diagnostics = w.lowerStructuredRule(d, id, mustKey(d, "attribute"))
	}
	if len(diagnostics) > 0 {
		return diagnostics
	}

	subject, hasSubject := dataPrefix(attr)
	if !hasSubject {
		return []Diagnostic{errAt(attrForm, "E_RULE_SUBJECT", "attribute %s has no data prefix to read rows from", attr)}
	}
	target := subject
	if val.Kind == semantic.ValidationRelationUnique {
		if rel := w.relationByID(string(val.Relation)); rel != nil {
			target = string(rel.Target)
			if !strings.HasPrefix(attr, target+".") {
				return []Diagnostic{errAt(attrForm, "E_RULE_SUBJECT", "attribute %s does not belong to relation %s's target %s", attr, val.Relation, target)}
			}
			subject = target
		} else {
			// The reader does not resolve a relation across sources; a missing
			// declaration is left for the evaluator to refuse rather than
			// silently guessed.
			target = ""
		}
	}
	if scopeRelation != "" {
		if val.Kind == semantic.ValidationRelationUnique && string(val.Relation) != scopeRelation {
			return []Diagnostic{errAt(d.form, "E_RULE_SCOPE", "rule %s states relation %s but reads rows per %s", id, val.Relation, scopeRelation)}
		}
		if rel := w.relationByID(scopeRelation); rel != nil {
			scoped := string(rel.Target)
			if !strings.HasPrefix(attr, scoped+".") {
				return []Diagnostic{errAt(attrForm, "E_RULE_SUBJECT", "attribute %s does not belong to relation %s's target %s", attr, scopeRelation, scoped)}
			}
			target = scoped
			subject = scoped
		} else {
			// A scope the source does not declare is not guessed; the evaluator
			// refuses a scoped rule whose target is unknown.
			target = ""
		}
	}
	if dg := w.claim(id, RoleRule, d.form); dg != nil {
		return []Diagnostic{*dg}
	}
	w.Namespace.Validations = append(w.Namespace.Validations, val)
	w.Rules = append(w.Rules, RuleDecl{
		Rule:          val,
		Subject:       subject,
		Attribute:     attr,
		OperatorID:    string(val.Operator),
		RelationID:    string(val.Relation),
		Target:        target,
		Compared:      compared,
		IfPresent:     ifPresent,
		GroupBy:       groupBy,
		ScopeRelation: scopeRelation,
		Inputs:        inputs,
		Source:        sourceRefForForm(d.form),
	})
	w.addRole(id, RoleRule, d.keyNames(), d.form)
	// The subject data is the same carrier read by a second purpose. The
	// binding records the use; it is not an authorization for that purpose.
	w.addRole(subject, "rule-subject", []string{"by:" + id}, d.form)
	return nil
}

func mustKey(d decl, name string) keyEntry {
	k, _ := d.key(name)
	return k
}

// ruleGroupBy reads the scope the rows are grouped by. Both spellings carry
// the same meaning: the structured `group-by <attribute>` line and the
// product rule-authoring suffix `for each <attribute>`. The suffix is removed
// from the predicate words before the inputs are parsed.
// ruleScope reads the relation the rule reads its rows from. The product
// rule-authoring surface writes it as the suffix `per <relation>`; the
// structured form writes a `per <relation>` line. The suffix is removed from
// the predicate words before the inputs are parsed.
func (w *Workspace) ruleScope(d *decl, productStyle bool) (string, *Diagnostic) {
	if k, ok := d.key("per"); ok {
		if len(k.values) != 1 {
			bad := errAt(k.form, "E_RULE_SCOPE", "per takes exactly one relation")
			return "", &bad
		}
		ref, ok := w.ResolveRef(k.values[0].Text)
		if !ok {
			bad := errAt(k.values[0], "E_UNMAPPED", "scope relation %q is neither a canonical id nor a declared alias", k.values[0].Text)
			return "", &bad
		}
		return ref, nil
	}
	if !productStyle {
		return "", nil
	}
	for idx := range d.keys {
		k := d.keys[idx]
		if len(k.values) < 2 || k.values[0].Text != "is" {
			continue
		}
		for i := len(k.values) - 2; i >= 1; i-- {
			if k.values[i].Text != "per" {
				continue
			}
			// `unique per <relation>` and `not overlapping per <relation>`
			// already name a relation in their predicate; a second `per` there
			// is not the scope suffix.
			prev := k.values[i-1].Text
			if prev == "unique" || prev == "overlapping" || prev == "for" {
				continue
			}
			ref, ok := w.ResolveRef(k.values[i+1].Text)
			if !ok {
				bad := errAt(k.values[i+1], "E_UNMAPPED", "scope relation %q is neither a canonical id nor a declared alias", k.values[i+1].Text)
				return "", &bad
			}
			d.keys[idx].values = k.values[:i]
			return ref, nil
		}
	}
	return "", nil
}

func (w *Workspace) ruleGroupBy(d *decl, productStyle bool) (string, *Diagnostic) {
	if k, ok := d.key("group-by"); ok {
		if len(k.values) != 1 {
			bad := errAt(k.form, "E_RULE_SHAPE", "group-by takes exactly one attribute")
			return "", &bad
		}
		ref, ok := w.ResolveRef(k.values[0].Text)
		if !ok {
			bad := errAt(k.values[0], "E_UNMAPPED", "group-by attribute %q is neither a canonical id nor a declared alias", k.values[0].Text)
			return "", &bad
		}
		if ref == "" {
			bad := errAt(k.form, "E_RULE_SHAPE", "group-by states no attribute")
			return "", &bad
		}
		return ref, nil
	}
	if !productStyle {
		return "", nil
	}
	for idx := range d.keys {
		k := d.keys[idx]
		if len(k.values) < 2 || k.values[0].Text != "is" {
			continue
		}
		for i := 1; i+2 < len(k.values); i++ {
			if k.values[i].Text != "for" || k.values[i+1].Text != "each" {
				continue
			}
			ref, ok := w.ResolveRef(k.values[i+2].Text)
			if !ok {
				bad := errAt(k.values[i+2], "E_UNMAPPED", "for each attribute %q is neither a canonical id nor a declared alias", k.values[i+2].Text)
				return "", &bad
			}
			d.keys[idx].values = k.values[:i]
			return ref, nil
		}
	}
	return "", nil
}

func (w *Workspace) lowerStructuredRule(d decl, id string, attrEntry keyEntry) (semantic.Validation, string, Form, []RuleInput, string, bool, []Diagnostic) {
	if len(attrEntry.values) != 1 {
		return semantic.Validation{}, "", attrEntry.form, nil, "", false, []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "rule %s must state exactly one attribute", id)}
	}
	attrForm := attrEntry.values[0]
	attr, ok := w.ResolveRef(attrEntry.values[0].Text)
	if !ok {
		return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(attrEntry.values[0], "E_UNMAPPED", "attribute %q is neither a canonical id nor a declared alias", attrEntry.values[0].Text)}
	}
	isEntry, hasIs := d.key("is")
	if !hasIs || len(isEntry.values) != 1 || isEntry.values[0].Kind != FormSymbol {
		return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "rule %s must state exactly one 'is <kind|operator>'", id)}
	}
	val := semantic.Validation{ID: core.CanonicalID(id), Symbol: lastSegment(id), Attribute: core.CanonicalID(attr)}
	kind := isEntry.values[0].Text
	var inputs []RuleInput
	var compared string
	var ifPresent bool
	switch kind {
	case "positive":
		val.Kind = semantic.ValidationPositive
	case "relation-unique":
		val.Kind = semantic.ValidationRelationUnique
		relEntry, ok := d.key("relation")
		if !ok || len(relEntry.values) != 1 {
			return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "relation-unique rule %s must state exactly one relation", id)}
		}
		rel, ok := w.ResolveRef(relEntry.values[0].Text)
		if !ok {
			return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(relEntry.values[0], "E_UNMAPPED", "relation %q is neither a canonical id nor a declared alias", relEntry.values[0].Text)}
		}
		val.Relation = core.CanonicalID(rel)
	case "not-after":
		val.Kind = semantic.ValidationNotAfter
		comparedEntry, ok := d.key("compared")
		if !ok || len(comparedEntry.values) != 1 {
			return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(d.form, "E_RULE_SHAPE", "not-after rule %s must state exactly one compared attribute", id)}
		}
		compared, ok = w.ResolveRef(comparedEntry.values[0].Text)
		if !ok {
			return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(comparedEntry.values[0], "E_UNMAPPED", "attribute %q is neither a canonical id nor a declared alias", comparedEntry.values[0].Text)}
		}
		val.Compared = core.CanonicalID(compared)
		if _, ok := d.key("if-present"); ok {
			ifPresent = true
			val.IfPresent = true
		}
	default:
		op, ok := w.ResolveRef(kind)
		if !ok {
			return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(isEntry.values[0], "E_RULE_IS", "rule %s says 'is %s'; expected positive, relation-unique, not-after, or a declared operator", id, kind)}
		}
		operator, ok := w.Operators[op]
		if !ok {
			return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(isEntry.values[0], "E_OPERATOR_UNKNOWN", "rule %s refers to operator %s, which this source does not declare", id, op)}
		}
		val.Kind = semantic.ValidationOperator
		val.Operator = core.CanonicalID(op)
		named := map[string]RuleInput{}
		for _, k := range d.keysNamed("input") {
			if len(k.values) != 2 {
				return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(k.form, "E_RULE_INPUT", "input takes a name and a value")}
			}
			in, dg := bindingFromForm(k.values[0].Text, k.values[1])
			if dg != nil {
				return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{*dg}
			}
			if _, dup := named[in.Name]; dup {
				return semantic.Validation{}, "", attrForm, nil, "", false, []Diagnostic{errAt(k.form, "E_RULE_INPUT", "operator input %q is assigned more than once", in.Name)}
			}
			named[in.Name] = in
		}
		var dgs []Diagnostic
		inputs, val.Inputs, dgs = bindOperatorInputs(operator, attr, named, d.form)
		if len(dgs) > 0 {
			return semantic.Validation{}, "", attrForm, nil, "", false, dgs
		}
	}
	return val, attr, attrForm, inputs, compared, ifPresent, nil
}

// productPredicateKey finds the one block line that states a predicate after
// the subject, as in `sales.order_line.quantity is positive`.
func productPredicateKey(d decl) (keyEntry, *Diagnostic) {
	var found []keyEntry
	for _, k := range d.keys {
		if len(k.values) >= 2 && k.values[0].Text == "is" {
			found = append(found, k)
		}
	}
	if len(found) != 1 {
		bad := errAt(d.form, "E_RULE_SHAPE", "rule must state one predicate line (<subject> is <predicate>) or the structured attribute/is lines")
		return keyEntry{}, &bad
	}
	return found[0], nil
}

func (w *Workspace) lowerProductRule(d decl, id string) (semantic.Validation, string, Form, []RuleInput, string, bool, []Diagnostic) {
	k, dg := productPredicateKey(d)
	if dg != nil {
		return semantic.Validation{}, "", d.form, nil, "", false, []Diagnostic{*dg}
	}
	attr, ok := w.ResolveRef(k.name)
	if !ok {
		return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(k.form, "E_UNMAPPED", "subject %q is neither a canonical id nor a declared alias", k.name)}
	}
	words := k.values[1:] // after "is"
	if len(words) == 0 {
		return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(k.form, "E_RULE_SHAPE", "the predicate after 'is' is missing")}
	}
	val := semantic.Validation{ID: core.CanonicalID(id), Symbol: lastSegment(id), Attribute: core.CanonicalID(attr)}
	var inputs []RuleInput
	var compared string
	var ifPresent bool
	first := words[0]
	switch first.Text {
	case "positive":
		if len(words) != 1 {
			return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(words[1], "E_RULE_SHAPE", "positive takes no further words")}
		}
		val.Kind = semantic.ValidationPositive
	case "unique":
		if len(words) != 3 || words[1].Text != "per" {
			return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(k.form, "E_RULE_SHAPE", "unique is written 'is unique per <relation>'")}
		}
		rel, ok := w.ResolveRef(words[2].Text)
		if !ok {
			return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(words[2], "E_UNMAPPED", "relation %q is neither a canonical id nor a declared alias", words[2].Text)}
		}
		val.Kind = semantic.ValidationRelationUnique
		val.Relation = core.CanonicalID(rel)
	case "not":
		if len(words) < 3 || words[1].Text != "after" {
			return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(words[0], "E_RULE_SHAPE", "the comparison is written 'is not after <attribute> [if present]'")}
		}
		c, ok := w.ResolveRef(words[2].Text)
		if !ok {
			return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(words[2], "E_UNMAPPED", "attribute %q is neither a canonical id nor a declared alias", words[2].Text)}
		}
		compared = c
		val.Kind = semantic.ValidationNotAfter
		val.Compared = core.CanonicalID(c)
		if len(words) == 5 && words[3].Text == "if" && words[4].Text == "present" {
			ifPresent = true
			val.IfPresent = true
		} else if len(words) != 3 {
			return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(words[3], "E_RULE_SHAPE", "after the compared attribute only 'if present' is accepted")}
		}
	default:
		op, ok := w.ResolveRef(first.Text)
		if !ok {
			return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(first, "E_RULE_IS", "rule %s says 'is %s'; expected positive, unique per <relation>, not after <attribute>, or a declared operator", id, first.Text)}
		}
		operator, ok := w.Operators[op]
		if !ok {
			return semantic.Validation{}, "", k.form, nil, "", false, []Diagnostic{errAt(first, "E_OPERATOR_UNKNOWN", "rule %s refers to operator %s, which this source does not declare", id, op)}
		}
		val.Kind = semantic.ValidationOperator
		val.Operator = core.CanonicalID(op)
		named, dgs := parseAssignments(words[1:])
		if len(dgs) > 0 {
			return semantic.Validation{}, "", k.form, nil, "", false, dgs
		}
		inputs, val.Inputs, dgs = bindOperatorInputs(operator, attr, named, d.form)
		if len(dgs) > 0 {
			return semantic.Validation{}, "", k.form, nil, "", false, dgs
		}
	}
	return val, attr, k.form, inputs, compared, ifPresent, nil
}

// parseAssignments reads `low: 0 high: 100 or open if present` pairs. The
// colon is a separator, so a pair arrives as two consecutive tokens.
func parseAssignments(words []Form) (map[string]RuleInput, []Diagnostic) {
	out := map[string]RuleInput{}
	var diags []Diagnostic
	for i := 0; i < len(words); {
		name := words[i].Text
		i++
		if i >= len(words) {
			diags = append(diags, errAt(words[i-1], "E_RULE_INPUT", "input %q has no value", name))
			break
		}
		in, dg := bindingFromForm(name, words[i])
		if dg != nil {
			diags = append(diags, *dg)
			i++
			continue
		}
		i++
		if i+1 < len(words) && words[i].Text == "or" {
			in.AbsentAs = words[i+1].Text
			i += 2
		}
		if i+1 < len(words) && words[i].Text == "if" && words[i+1].Text == "present" {
			in.IfPresent = true
			i += 2
		}
		if _, dup := out[in.Name]; dup {
			diags = append(diags, errAt(words[i-1], "E_RULE_INPUT", "operator input %q is assigned more than once", in.Name))
			continue
		}
		out[in.Name] = in
	}
	return out, diags
}

// bindingFromForm resolves one value to an attribute reference or a constant.
// A bare number, quoted text or truth value is a constant; a symbol must
// resolve as a reference, because guessing that an unresolvable word is a
// constant would silently change the operation.
func bindingFromForm(name string, value Form) (RuleInput, *Diagnostic) {
	switch value.Kind {
	case FormNumber, FormString, FormTruth:
		c := constantFromForm(value)
		return RuleInput{Name: name, Constant: &c}, nil
	case FormSymbol:
		ref, ok := parseCanonical(value.Text)
		if !ok {
			bad := errAt(value, "E_UNMAPPED", "value %q of input %q is neither a canonical ref nor a number, quoted text or true/false", value.Text, name)
			return RuleInput{}, &bad
		}
		return RuleInput{Name: name, Ref: ref}, nil
	default:
		bad := errAt(value, "E_UNMAPPED", "value of input %q must be a reference or a constant", name)
		return RuleInput{}, &bad
	}
}

func constantFromForm(value Form) TypedValue {
	switch value.Kind {
	case FormNumber:
		n, _ := strconv.ParseFloat(value.Text, 64)
		return TypedValue{Kind: ValueNumber, Number: n}
	case FormString:
		return TypedValue{Kind: ValueText, Text: value.Text}
	case FormTruth:
		return TypedValue{Kind: ValueTruth, Truth: value.Text == "true"}
	default:
		return TypedValue{Kind: ValueAbsent}
	}
}

// bindOperatorInputs completes the binding list in the operator's signature
// order. The subject is the first input unless the rule assigned it; every
// other input must be assigned, because an unbound input cannot be read.
func bindOperatorInputs(op semantic.Operator, subjectAttr string, named map[string]RuleInput, source Form) ([]RuleInput, []semantic.ValidationInputAssignment, []Diagnostic) {
	var diags []Diagnostic
	for name := range named {
		found := false
		for _, in := range op.Inputs {
			if in.Name == name {
				found = true
			}
		}
		if !found {
			diags = append(diags, errAt(source, "E_INPUT_UNKNOWN", "operator %s has no input %s", op.ID, name))
		}
	}
	var inputs []RuleInput
	var assignments []semantic.ValidationInputAssignment
	for i, in := range op.Inputs {
		binding, explicit := named[in.Name]
		if !explicit && i == 0 {
			// The subject is the operator's first input. The product loader
			// also omits it from Validation.Inputs because it is not repeated
			// in the rule text; the evaluator still needs it, so it lives in
			// RuleDecl.Inputs.
			binding = RuleInput{Name: in.Name, Ref: subjectAttr}
		}
		if !explicit && i > 0 {
			diags = append(diags, errAt(source, "E_INPUT_UNBOUND", "operator input %s of %s is not bound", in.Name, op.ID))
			continue
		}
		inputs = append(inputs, binding)
		if !explicit {
			continue
		}
		a := semantic.ValidationInputAssignment{Name: in.Name, AbsentAs: binding.AbsentAs, IfPresent: binding.IfPresent}
		if binding.Constant != nil {
			a.Value = authoredValue(*binding.Constant)
		} else {
			a.Value = binding.Ref
		}
		assignments = append(assignments, a)
	}
	if len(diags) > 0 {
		return nil, nil, diags
	}
	return inputs, assignments, nil
}

func authoredValue(v TypedValue) string {
	switch v.Kind {
	case ValueNumber:
		return strconv.FormatFloat(v.Number, 'f', -1, 64)
	case ValueTruth:
		if v.Truth {
			return "true"
		}
		return "false"
	default:
		return v.Text
	}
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
