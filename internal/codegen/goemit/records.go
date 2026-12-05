package goemit

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"

	"tei/internal/codegen/record"
)

// Writer is the name goemit gives itself in a Manifest.
const Writer = "goemit"

// TraceLines gives one record.TraceLine for each decision and check function
// in o.Trace, in the order of o.Trace, decision first. The line range is read
// from the emitted file itself: it runs from the first line of the function's
// doc comment, or of the function when it has none, to the line of its
// closing brace. provider names the generator in each line and may be empty.
//
// The files are parsed rather than the lines being remembered by Emit, so the
// ranges stay true for an Output a caller has changed, for example by
// rewriting its comments. A Trace whose file is missing, does not parse or
// does not declare the named function gives an error.
func (o Output) TraceLines(provider string) ([]record.TraceLine, error) {
	var lines []record.TraceLine
	for _, trace := range o.Trace {
		content := o.File(trace.File)
		if content == nil {
			return nil, fmt.Errorf("trace of %s names file %s, which was not emitted", trace.Element, trace.File)
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, trace.File, content, parser.ParseComments)
		if err != nil {
			return nil, fmt.Errorf("trace of %s: %w", trace.Element, err)
		}
		for _, symbol := range []struct{ name, role string }{
			{trace.Decision, "decision"},
			{trace.Check, "check"},
		} {
			fn := findFunc(file, symbol.name)
			if fn == nil {
				return nil, fmt.Errorf("trace of %s: %s does not declare function %s", trace.Element, trace.File, symbol.name)
			}
			start := fn.Pos()
			if fn.Doc != nil {
				start = fn.Doc.Pos()
			}
			lines = append(lines, record.TraceLine{
				Schema:   record.TraceSchema,
				File:     trace.File,
				Lines:    [2]int{fset.Position(start).Line, fset.Position(fn.End()).Line},
				Symbol:   symbol.name,
				Element:  trace.Element,
				Role:     symbol.role,
				Provider: provider,
			})
		}
	}
	return lines, nil
}

func findFunc(file *ast.File, name string) *ast.FuncDecl {
	for _, decl := range file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok && fn.Recv == nil && fn.Name.Name == name {
			return fn
		}
	}
	return nil
}

// Manifest lists the emitted files with the digest of each, written by
// writer. Input is left empty until the input record exists (#5773).
func (o Output) Manifest(writer string) record.Manifest {
	files := make([]record.FileContent, len(o.Files))
	for i, file := range o.Files {
		files[i] = record.FileContent{Path: file.Path, Content: file.Content}
	}
	return record.NewManifest("", files, writer, "")
}

// ManifestFor returns the Manifest of the emitted files with Input set to the
// digest of r, after checking that r describes this output (#5774). That
// check is what keeps the record and the files it names in step:
//
//   - r must validate, and it must name one design element as its rule;
//   - the output must trace at least one rule, and every traced element must
//     be that rule, so a record cannot be attached to a generation that wrote
//     files for a different design;
//   - the emitted files must declare the functions named by the trace;
//   - every emitted Go file must declare package r.Target.Package, so a
//     record cannot name a target the output was not written for.
//
// The manifest's Input is the bare lower-case hex digest of r's JSON bytes, so
// a reader that holds r can recompute it, and a reader that holds only the
// manifest can tell which record the files came from. ManifestFor does not
// check the generator pin: the generator's own Source bytes are not something
// an Output can observe.
func (o Output) ManifestFor(r record.InputRecord, writer string) (record.Manifest, error) {
	input, err := r.ManifestInput()
	if err != nil {
		return record.Manifest{}, err
	}
	if r.Rule.Subject.Kind == "" || r.Rule.Subject.ID == "" {
		return record.Manifest{}, fmt.Errorf("input record names no rule; a generation manifest must say which design element it wrote")
	}
	if len(o.Trace) == 0 {
		return record.Manifest{}, fmt.Errorf("output traces no rule; a manifest naming input %s would claim a generation that wrote nothing", input)
	}
	for _, trace := range o.Trace {
		if string(trace.Element) != r.Rule.Subject.ID {
			return record.Manifest{}, fmt.Errorf("output traces %s, but the input record names %s", trace.Element, r.Rule.Subject.ID)
		}
	}
	if _, err := o.TraceLines(writer); err != nil {
		return record.Manifest{}, err
	}
	for _, file := range o.Files {
		if !strings.HasSuffix(file.Path, ".go") {
			continue
		}
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, file.Path, file.Content, parser.PackageClauseOnly)
		if err != nil {
			return record.Manifest{}, fmt.Errorf("emitted file %s does not parse: %w", file.Path, err)
		}
		if parsed.Name.Name != r.Target.Package {
			return record.Manifest{}, fmt.Errorf("emitted file %s declares package %s, but the input record names %s", file.Path, parsed.Name.Name, r.Target.Package)
		}
	}
	return record.NewManifest(input, o.files(), writer, ""), nil
}

// files lists the emitted files as Manifest members.
func (o Output) files() []record.FileContent {
	files := make([]record.FileContent, len(o.Files))
	for i, file := range o.Files {
		files[i] = record.FileContent{Path: file.Path, Content: file.Content}
	}
	return files
}
