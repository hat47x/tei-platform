package dslsurface

import (
	"strconv"
	"strings"
)

// A structural macro is the same carrier as a declaration: a head, a params
// line and a template block. Expansion substitutes the $-named parameters and
// gives every generated form the call site's span, so a diagnostic about an
// expanded declaration points at the macro invocation the author can see.
//
// Expansion is one pass. A template that invokes another macro is refused as
// an unknown declaration rather than expanded recursively; a finite surface is
// easier to explain than an evaluator-shaped macro system.
type macroDef struct {
	name     string
	params   []string
	template []Form
	form     Form
}

// expandMacros expands structural macros until no macro call remains. A
// template may invoke another macro; expansion continues like a rewrite system,
// with every generated node keeping the first call site's span. A cycle does
// not expand forever: after maxMacroRounds the remaining calls are refused.
const maxMacroRounds = 32

// maxMacroForms bounds the forms a macro expansion may generate. A chain of
// macros that each expand to several calls grows exponentially without a
// cycle; the round bound alone would reach it only after the expansion has
// already consumed the memory.
const maxMacroForms = 4096

func expandMacros(forms []Form) ([]Form, []Diagnostic) {
	defs := map[string]macroDef{}
	var diags []Diagnostic
	for _, f := range forms {
		head, ok := f.Head()
		if !ok || head != "macro" {
			continue
		}
		def, dg := parseMacro(f)
		if dg != nil {
			diags = append(diags, *dg)
			continue
		}
		if _, exists := defs[def.name]; exists {
			diags = append(diags, errAt(f, "E_DUPLICATE_MACRO", "macro %q is declared twice", def.name))
			continue
		}
		defs[def.name] = def
	}
	if len(diags) > 0 {
		return nil, diags
	}

	work := forms
	if !callsMacro(work, defs) {
		return work, nil
	}
	for round := 0; round < maxMacroRounds; round++ {
		out, roundDiags := expandOnce(work, defs)
		if len(roundDiags) > 0 {
			return nil, roundDiags
		}
		work = out
		if len(work) > maxMacroForms {
			return nil, []Diagnostic{{Code: "E_MACRO_EXPLOSION", Message: "macro expansion generated " + strconv.Itoa(len(work)) + " forms, more than the limit " + strconv.Itoa(maxMacroForms) + "; a template cannot multiply its calls without bound"}}
		}
		if !callsMacro(work, defs) {
			return work, nil
		}
	}
	var names []string
	seen := map[string]bool{}
	for _, f := range work {
		head, _ := f.Head()
		if _, isMacro := defs[head]; isMacro && !seen[head] {
			seen[head] = true
			names = append(names, head)
		}
	}
	return nil, []Diagnostic{{Code: "E_MACRO_RECURSION", Message: "macros still expand after " + strconv.Itoa(maxMacroRounds) + " rounds: " + strings.Join(names, ", ") + "; a macro template cannot call itself, directly or through another macro"}}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

func callsMacro(forms []Form, defs map[string]macroDef) bool {
	for _, f := range forms {
		head, _ := f.Head()
		if _, ok := defs[head]; ok {
			return true
		}
	}
	return false
}

// expandOnce expands every macro call one step. Macro declarations are dropped;
// a call to a macro defined by another source expands the same way.
func expandOnce(forms []Form, defs map[string]macroDef) ([]Form, []Diagnostic) {
	var diags []Diagnostic
	var out []Form
	for _, f := range forms {
		head, ok := f.Head()
		if !ok {
			out = append(out, f)
			continue
		}
		if head == "macro" {
			continue
		}
		def, isMacro := defs[head]
		if !isMacro {
			out = append(out, f)
			continue
		}
		expanded, dg := expandCall(def, f)
		if dg != nil {
			diags = append(diags, *dg)
			continue
		}
		out = append(out, expanded...)
	}
	if len(diags) > 0 {
		return nil, diags
	}
	return out, nil
}

func parseMacro(f Form) (macroDef, *Diagnostic) {
	d, dg := newDecl(f)
	if dg != nil {
		return macroDef{}, dg
	}
	if len(d.args) != 1 || d.args[0].Kind != FormSymbol {
		bad := errAt(f, "E_MACRO_SHAPE", "macro takes exactly one name")
		return macroDef{}, &bad
	}
	def := macroDef{name: d.args[0].Text, form: f}
	paramsLine, ok := d.key("params")
	if !ok {
		bad := errAt(f, "E_MACRO_SHAPE", "macro %s declares no params line", def.name)
		return macroDef{}, &bad
	}
	for _, p := range paramsLine.values {
		if p.Kind != FormSymbol {
			bad := errAt(p, "E_MACRO_SHAPE", "macro parameter must be a symbol")
			return macroDef{}, &bad
		}
		def.params = append(def.params, p.Text)
	}
	templateLine, ok := d.key("template")
	if !ok || len(templateLine.form.BlockLines()) == 0 {
		bad := errAt(f, "E_MACRO_SHAPE", "macro %s declares no template block", def.name)
		return macroDef{}, &bad
	}
	def.template = templateLine.form.BlockLines()
	for _, k := range d.keys {
		if k.name != "params" && k.name != "template" {
			bad := errAt(k.form, "E_UNKNOWN_KEY", "unknown macro key %q", k.name)
			return macroDef{}, &bad
		}
	}
	return def, nil
}

func expandCall(def macroDef, call Form) ([]Form, *Diagnostic) {
	args := call.LineArgs()
	if len(args) != len(def.params) {
		bad := errAt(call, "E_MACRO_ARGS", "macro %s takes %d argument(s), got %d", def.name, len(def.params), len(args))
		return nil, &bad
	}
	bindings := map[string]Form{}
	for i, name := range def.params {
		bindings[name] = args[i]
	}
	var out []Form
	for _, t := range def.template {
		out = append(out, substitute(t, bindings, call))
	}
	return out, nil
}

// substitute copies the template form with $-parameters replaced. Every
// generated node inherits the call site's line, column and span.
func substitute(f Form, bindings map[string]Form, site Form) Form {
	position := func(g Form) Form {
		g.Line = site.Line
		g.Col = site.Col
		g.Indent = site.Indent
		g.Span = site.Span
		return g
	}
	if f.Kind == FormSymbol && strings.HasPrefix(f.Text, "$") {
		name := strings.TrimPrefix(f.Text, "$")
		if v, ok := bindings[name]; ok {
			g := v
			return position(g)
		}
	}
	g := f
	if len(f.Children) > 0 {
		g.Children = make([]Form, 0, len(f.Children))
		for _, c := range f.Children {
			g.Children = append(g.Children, substitute(c, bindings, site))
		}
	}
	return position(g)
}
