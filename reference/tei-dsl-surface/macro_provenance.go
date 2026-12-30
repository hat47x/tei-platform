package dslsurface

import "strings"

// Macro expansion provenance. The evaluator already gives every generated form
// the call site's span, so a diagnostic can point at the invocation a reader
// sees. A reader still needs the other direction: which macro call produced
// which declarations, on which round, and where the invocation is. This
// additive trace answers that without changing the forms or the evaluator.

// ExpandedForm is one top-level declaration a macro call generated.
type ExpandedForm struct {
	File string `json:"file,omitempty"`
	Head string `json:"head"`
	// FirstSymbol is the expanded spelling, before alias or canonical ID resolution.
	FirstSymbol string   `json:"firstSymbol,omitempty"`
	Kind        FormKind `json:"-"`
	Span        Span     `json:"-"`
	Line        int      `json:"line"`
	Col         int      `json:"col"`
}

// MacroExpansion records one macro invocation and the forms it produced in
// that round. Round starts at 0 for the author's direct calls; a macro that a
// template invokes is recorded in a later round with the same inherited call
// span.
type MacroExpansion struct {
	File      string         `json:"file,omitempty"`
	Macro     string         `json:"macro"`
	Round     int            `json:"round"`
	CallSite  Span           `json:"-"`
	Line      int            `json:"line"`
	Col       int            `json:"col"`
	Generated []ExpandedForm `json:"generated"`
}

// ExpandWithProvenance expands macros exactly as expandMacros does and also
// returns the invocation trace. A caller that only needs forms uses
// expandMacros; the review surface uses this so an author can see both the
// original call and the declarations it created.
func ExpandWithProvenance(forms []Form) ([]Form, []MacroExpansion, []Diagnostic) {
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
		return nil, nil, diags
	}
	work := forms
	if !callsMacro(work, defs) {
		return work, nil, nil
	}
	var trace []MacroExpansion
	for round := 0; round < maxMacroRounds; round++ {
		out, expanded, roundDiags := expandOnceWithProvenance(work, defs, round)
		if len(roundDiags) > 0 {
			return nil, trace, roundDiags
		}
		trace = append(trace, expanded...)
		work = out
		if len(work) > maxMacroForms {
			return nil, trace, []Diagnostic{{
				Code:    "E_MACRO_EXPLOSION",
				Message: "macro expansion generated " + itoa(len(work)) + " forms, more than the limit " + itoa(maxMacroForms) + "; a template cannot multiply its calls without bound",
			}}
		}
		if !callsMacro(work, defs) {
			return work, trace, nil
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
	return nil, trace, []Diagnostic{{
		Code:    "E_MACRO_RECURSION",
		Message: "macros still expand after " + itoa(maxMacroRounds) + " rounds: " + strings.Join(names, ", ") + "; a macro template cannot call itself, directly or through another macro",
	}}
}

// expandOnceWithProvenance expands every macro call one step and records the
// generated top-level forms. Macro declarations are dropped from the output.
func expandOnceWithProvenance(forms []Form, defs map[string]macroDef, round int) ([]Form, []MacroExpansion, []Diagnostic) {
	var diags []Diagnostic
	var trace []MacroExpansion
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
		generated := make([]ExpandedForm, 0, len(expanded))
		for _, g := range expanded {
			ghead, _ := g.Head()
			form := ExpandedForm{File: g.File, Head: ghead, Kind: g.Kind, Span: g.Span, Line: g.Line, Col: g.Col}
			if args := g.LineArgs(); len(args) > 0 && args[0].Kind == FormSymbol {
				form.FirstSymbol = args[0].Text
			}
			generated = append(generated, form)
		}
		trace = append(trace, MacroExpansion{
			File:      f.File,
			Macro:     def.name,
			Round:     round,
			CallSite:  f.Span,
			Line:      f.Line,
			Col:       f.Col,
			Generated: generated,
		})
		out = append(out, expanded...)
	}
	if len(diags) > 0 {
		return nil, trace, diags
	}
	return out, trace, nil
}
