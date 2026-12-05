package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// A command that is dispatched but absent from the read-only discovery
// catalogue still has to say which flags it reads: naming it in the usage line
// while answering `-h` with "no per-command flag listing is published" leaves
// the caller unable to call it (#6612). sharedFlagNamesForDispatch supplies the
// answer, and this test re-derives it from main.go so the two cannot drift:
//
//   - the shared FlagSet binds each variable to one flag name,
//   - a dispatch case reads the flag variables it dereferences,
//   - the map states exactly those names for every dispatched command.
//
// A command that gains a flag, loses one, or is dispatched for the first time
// therefore fails here instead of leaving a stale answer behind.
func TestSharedFlagNamesFollowTheDispatchTable(t *testing.T) {
	file, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	if err != nil {
		t.Fatalf("parse main.go: %v", err)
	}

	flagNames := map[string]string{}
	cases := map[string][]string{}

	ast.Inspect(file, func(node ast.Node) bool {
		// var := fs.String("name", …) binds a variable to a flag name.
		if assign, ok := node.(*ast.AssignStmt); ok && len(assign.Lhs) == 1 && len(assign.Rhs) == 1 {
			if call, ok := assign.Rhs[0].(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if _, ok := sel.X.(*ast.Ident); ok && strings.HasPrefix(sel.Sel.Name, "String") ||
						ok && (sel.Sel.Name == "Bool" || sel.Sel.Name == "Int" || sel.Sel.Name == "Float64" || sel.Sel.Name == "Duration") {
						if id, ok := assign.Lhs[0].(*ast.Ident); ok && len(call.Args) >= 1 {
							if lit, ok := call.Args[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
								if name, err := strconv.Unquote(lit.Value); err == nil {
									flagNames[id.Name] = name
								}
							}
						}
					}
				}
			}
		}
		// case "command": its body dereferences the flags it reads.
		if clause, ok := node.(*ast.CaseClause); ok && len(clause.List) == 1 {
			if lit, ok := clause.List[0].(*ast.BasicLit); ok && lit.Kind == token.STRING {
				command, err := strconv.Unquote(lit.Value)
				if err != nil {
					return true
				}
				used := map[string]bool{}
				for _, statement := range clause.Body {
					ast.Inspect(statement, func(inner ast.Node) bool {
						// *workspacePath reads the variable bound to -workspace.
						if star, ok := inner.(*ast.StarExpr); ok {
							if id, ok := star.X.(*ast.Ident); ok {
								if name, bound := flagNames[id.Name]; bound {
									used[name] = true
								}
							}
						}
						return true
					})
				}
				names := make([]string, 0, len(used))
				for name := range used {
					names = append(names, name)
				}
				sort.Strings(names)
				cases[command] = names
			}
		}
		return true
	})

	if len(cases) == 0 {
		t.Fatal("no dispatch cases were read from main.go")
	}
	for command, want := range cases {
		got, listed := sharedFlagNamesForDispatch[command]
		if !listed {
			t.Errorf("%s is dispatched but sharedFlagNamesForDispatch has no entry; `tei %s -h` cannot list its flags", command, command)
			continue
		}
		if len(got) != len(want) {
			t.Errorf("%s lists %d flag(s) %v, dispatch reads %d %v", command, len(got), got, len(want), want)
			continue
		}
		for index := range want {
			if got[index] != want[index] {
				t.Errorf("%s flag %d is %q, dispatch reads %q", command, index, got[index], want[index])
			}
		}
	}
	// The map must not name a command the dispatcher does not handle: a stale
	// entry would advertise a command that cannot run.
	dispatchNames := map[string]bool{}
	for command := range cases {
		dispatchNames[command] = true
	}
	for command := range sharedFlagNamesForDispatch {
		if !dispatchNames[command] {
			t.Errorf("sharedFlagNamesForDispatch names %q, which the dispatcher does not handle", command)
		}
	}
	// main.go and the catalogue are files in this package's directory.
	if _, err := os.Stat("main.go"); err != nil {
		t.Fatal(err)
	}
}
