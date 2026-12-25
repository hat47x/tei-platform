package dslsurface

import (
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
	expanded, _, diags := ExpandWithProvenance(forms)
	return expanded, diags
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
		g.File = site.File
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
