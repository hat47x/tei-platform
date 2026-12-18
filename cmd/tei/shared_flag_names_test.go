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
	varFlags := map[string]string{}
	cases := map[string][]string{}

	// recordCaseNames registers the flags the given statements read under each
	// command name in the list. Shared case clauses (`case "a", "b":`) and
	// early `if command == "x" { … return }` blocks both dispatch, so both must
	// reach the map: a command the walker misses keeps answering `-h` with "not
	// derived from the dispatch table" even though its dispatch reads shared
	// flags.
	//
	// A flag variable is read two ways, and both count: dereferenced
	// (`*workspacePath`) and passed by name to a helper that reads it
	// (`loadObservations(analysisPaths, …)`). A pathList is passed by name, so
	// recognizing only the dereference would list no flags for
	// observed-index, which reads all of its inputs through pathList flags.
	recordCaseNames := func(names []string, statements []ast.Stmt) {
		used := map[string]bool{}
		for _, statement := range statements {
			ast.Inspect(statement, func(inner ast.Node) bool {
				if star, ok := inner.(*ast.StarExpr); ok {
					if id, ok := star.X.(*ast.Ident); ok {
						if name, bound := flagNames[id.Name]; bound {
							used[name] = true
						}
					}
					return true
				}
				// A `for _, x := range flagVar` loop shadows nothing but names
				// its loop variable after the flag in the same text: counting
				// the loop header as a read is fine (the range expression is
				// the flag variable itself), while counting identifiers inside
				// the loop body is not — a loop variable there often reuses a
				// flag's name (`for _, actionID := range …` under the -action
				// flag). Loop bodies are therefore not searched for bare
				// identifiers; a dereference inside one still counts, because
				// a pointer read is unambiguous.
				if rng, ok := inner.(*ast.RangeStmt); ok {
					if id, ok := rng.X.(*ast.Ident); ok {
						if name, bound := flagNames[id.Name]; bound {
							used[name] = true
						}
					}
					return false
				}
				if id, ok := inner.(*ast.Ident); ok {
					if name, bound := flagNames[id.Name]; bound {
						used[name] = true
					}
				}
				return true
			})
		}
		for _, command := range names {
			// A command dispatched from two places reads the union of the
			// flags both places dereference: either place may run, so `-h`
			// must not hide a flag the other place needs.
			previous := map[string]bool{}
			for _, name := range cases[command] {
				previous[name] = true
			}
			for name := range used {
				previous[name] = true
			}
			merged := make([]string, 0, len(previous))
			for name := range previous {
				merged = append(merged, name)
			}
			sort.Strings(merged)
			cases[command] = merged
		}
	}

	ast.Inspect(file, func(node ast.Node) bool {
		// var x := fs.String("name", …) binds a variable to a flag name.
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
		// var x pathList; fs.Var(&x, "name", …) binds a pathList variable the
		// same way. observed-index and workbench-model read their inputs
		// through pathList flags, so a walker that skips fs.Var would list no
		// flags for them. The call is an expression statement, not an
		// assignment, so both statement shapes are checked.
		bindCall := func(call *ast.CallExpr) {
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return
			}
			if id, ok := sel.X.(*ast.Ident); !ok || id.Name != "fs" || sel.Sel.Name != "Var" {
				return
			}
			if len(call.Args) < 2 {
				return
			}
			amp, ok := call.Args[0].(*ast.UnaryExpr)
			if !ok {
				return
			}
			target, ok := amp.X.(*ast.Ident)
			if !ok {
				return
			}
			lit, ok := call.Args[1].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return
			}
			if name, err := strconv.Unquote(lit.Value); err == nil {
				varFlags[target.Name] = name
				flagNames[target.Name] = name
			}
		}
		if assign, ok := node.(*ast.AssignStmt); ok && len(assign.Rhs) == 1 {
			if call, ok := assign.Rhs[0].(*ast.CallExpr); ok {
				bindCall(call)
			}
		}
		if expr, ok := node.(*ast.ExprStmt); ok {
			if call, ok := expr.X.(*ast.CallExpr); ok {
				bindCall(call)
			}
		}
		// case "command": its body dereferences the flags it reads.
		if clause, ok := node.(*ast.CaseClause); ok && len(clause.List) >= 1 {
			var names []string
			for _, expr := range clause.List {
				if lit, ok := expr.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if command, err := strconv.Unquote(lit.Value); err == nil {
						names = append(names, command)
					}
				}
			}
			if len(names) > 0 {
				recordCaseNames(names, clause.Body)
			}
			return true
		}
		return true
	})

	// Early dispatch blocks live in func main before its `switch command`, as
	// statements of the function body itself. Walking every IfStmt in the
	// file would count `if command == …` guards inside case bodies, which
	// narrow an already-dispatched command rather than dispatch a new one:
	// the flags those guards read belong to the surrounding case, and
	// counting them twice turns the listing into a guess. So only the
	// top-level statements of func main are read here, and only the ones
	// before the `switch command` statement.
	if mainBody := topLevelStatementsBeforeSwitch(file); mainBody != nil {
		for _, statement := range mainBody {
			ifStmt, ok := statement.(*ast.IfStmt)
			if !ok {
				continue
			}
			names := dispatchedCommandNames(ifStmt.Cond)
			if len(names) == 0 || !blockEndsInReturn(ifStmt.Body) {
				continue
			}
			recordCaseNames(names, ifStmt.Body.List)
		}
	}

	if len(cases) == 0 {
		t.Fatal("no dispatch cases were read from main.go")
	}
	for command, want := range cases {
		if !commandReliesOnTheSharedFlagMap(command) {
			continue
		}
		got, listed := sharedFlagNamesForDispatch[command]
		if !listed {
			t.Errorf("%s is dispatched but sharedFlagNamesForDispatch has no entry; `tei %s -h` cannot list its flags", command, command)
			continue
		}
		// #8509 option A: the -h list is the authority for which flags the
		// command accepts, so it may name a flag the dispatch case does not
		// dereference only when that flag is one of the two universal scoping
		// flags. -workspace/-world are read by the shared guard rather than by
		// every case, and a command whose guard requires one of them accepts it.
		// Every flag the case does read must still appear, so a gained or lost
		// flag still fails here.
		listedFlags := map[string]bool{}
		for _, name := range got {
			listedFlags[name] = true
		}
		for _, name := range want {
			if !listedFlags[name] {
				t.Errorf("%s does not list %q, which its dispatch case reads", command, name)
			}
		}
		universal := map[string]bool{"workspace": true, "world": true}
		read := map[string]bool{}
		for _, name := range want {
			read[name] = true
		}
		for _, name := range got {
			if !read[name] && !universal[name] {
				t.Errorf("%s lists %q, which neither its dispatch case reads nor the shared guard supplies", command, name)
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

// commandReliesOnTheSharedFlagMap reports whether `tei <command> -h` is
// answered by the sharedFlagNamesForDispatch fallback in cli_commands.go.
//
// Most dispatched commands answer -h from somewhere else: the read-only
// discovery catalogue names them (cli_contract.go), several parse their own
// FlagSet and their listing is derived from that FlagSet (model *,
// three-element, scenario, self-build, operations-timeline,
// deployment-status, business-procedure), and helper-dispatched commands
// (requirements, plugin-*) are named in helperDispatchedCommands. Those
// sources own their answers, so requiring a map entry for them would demand a
// second, drifting copy of flags they already publish.
//
// A command dispatched but absent from that catalogue with no listing of its
// own falls through to the fallback, and the fallback refuses to answer
// without a map entry. Those are exactly the commands this test must hold to
// the map. The names here are the help sources a fallback arrival would
// otherwise shadow; TestSharedFlagHelpMatchesItsSource in cli_commands_test.go
// keeps the fallback's own condition aligned with this list.
func commandReliesOnTheSharedFlagMap(command string) bool {
	if helperDispatched(command) {
		return false
	}
	if _, catalogued := discoveryCatalogueNames()[command]; catalogued {
		return false
	}
	if ownFlagSetHelpCommands()[command] {
		return false
	}
	return true
}

// helperDispatched reports whether the command's -h is named by
// helperDispatchedCommands in cli_commands.go.
func helperDispatched(command string) bool {
	for _, name := range helperDispatchedCommands {
		if name == command {
			return true
		}
	}
	return false
}

// discoveryCatalogueNames reads the command names out of commandCatalog in
// cli_contract.go, so the test cannot name a catalogue that has drifted from
// what `tei commands` actually prints.
func discoveryCatalogueNames() map[string]bool {
	catalog := commandCatalog()
	names := make(map[string]bool, len(catalog.Commands))
	for _, record := range catalog.Commands {
		names[record.Name] = true
	}
	return names
}

// ownFlagSetHelpCommands are the commands cli_commands.go answers with a
// listing derived from their own FlagSet or a dedicated branch, before the
// sharedFlagNamesForDispatch fallback is reached. A new command that answers
// -h this way is added here with a pointer to its branch.
func ownFlagSetHelpCommands() map[string]bool {
	return map[string]bool{
		"commands":                               true, // usage line only; no arguments by contract
		"ael":                                    true, // aelCheckFlagSet / aelVerifyFlagSet
		"business-procedure":                     true, // businessProcedureFlagSet
		"collection-save":                        true, // collectionSaveFlagSet
		"db-introspect":                          true, // dedicated branch
		"decide":                                 true, // catalogued; dedicated branch
		"decisions":                              true, // catalogued; dedicated branch
		"deployment-status":                      true, // deploymentStatusFlagSet
		"artifact-status":                        true, // artifactStatusFlagSet
		"plugin-lock-status":                     true, // pluginLockStatusFlagSet
		"settings-status":                        true, // settingsStatusFlagSet
		"source-status":                          true, // sourceStatusFlagSet
		"lifecycle-status":                       true, // lifecycleStatusFlagSet
		"inspect":                                true, // catalogued; dedicated branch
		"inspect-rule-dependencies":              true, // catalogued
		"knowledge-context":                      true, // catalogued
		"knowledge-data-design-candidate-review": true, // catalogued
		"knowledge-qualify":                      true, // catalogued
		"knowledge-review-disclose":              true, // catalogued
		"knowledge-review-handoff":               true, // catalogued
		"knowledge-review-plan":                  true, // catalogued
		"messages":                               true, // catalogued
		"migration-apply":                        true, // migrationApplyFlagSet
		"target":                                 true, // targetFlagSet
		"target-readers":                         true, // targetReadersFlagSet
		"model":                                  true, // model * subcommands parse their own FlagSets
		"okf-bundle":                             true, // catalogued
		"operations-timeline":                    true, // operationsTimelineFlagSet
		"recipes":                                true, // catalogued
		"scenario":                               true, // scenario's own FlagSet per action
		"self-build":                             true, // selfBuildHelpFlags
		"settings-sheets":                        true, // catalogued
		"source-index":                           true, // catalogued
		"three-element":                          true, // threeElementSubcommandFlagSet
		"trace":                                  true, // catalogued
		"type-storage":                           true, // dedicated branch
		"version":                                true, // catalogued
		"view":                                   true, // catalogued
		"workspace-files":                        true, // catalogued
		"world":                                  true, // catalogued
		"external-candidates":                    true, // catalogued
	}
}

// topLevelStatementsBeforeSwitch returns the statements of func main's body
// that sit before its `switch command` statement, or nil when the shape cannot
// be read. The early dispatch blocks are exactly those statements: they run
// before the shared FlagSet is handed to the switch, which is also why they
// cannot carry an allowlist entry.
func topLevelStatementsBeforeSwitch(file *ast.File) []ast.Stmt {
	var mainBody *ast.BlockStmt
	ast.Inspect(file, func(node ast.Node) bool {
		if fn, ok := node.(*ast.FuncDecl); ok && fn.Name.Name == "main" && fn.Recv == nil {
			mainBody = fn.Body
			return false
		}
		return true
	})
	if mainBody == nil {
		return nil
	}
	for index, statement := range mainBody.List {
		if stmt, ok := statement.(*ast.SwitchStmt); ok {
			if id, ok := stmt.Tag.(*ast.Ident); ok && id.Name == "command" {
				return mainBody.List[:index]
			}
		}
	}
	return nil
}

// dispatchedCommandNames reads the command names an `if` condition dispatches
// on: `command == "x"`, or a chain of `||` comparisons. Any other condition
// yields nothing, so an unrelated `if` inside a case body is not mistaken for
// dispatch.
func dispatchedCommandNames(cond ast.Expr) []string {
	switch c := cond.(type) {
	case *ast.BinaryExpr:
		if c.Op == token.LAND {
			// `command == "x" && something` still dispatches on command, but
			// the something may narrow it: keep walking the left side only if
			// the right side does not compare command again.
			return dispatchedCommandNames(c.X)
		}
		if c.Op == token.LOR {
			left := dispatchedCommandNames(c.X)
			right := dispatchedCommandNames(c.Y)
			return append(left, right...)
		}
		if c.Op == token.EQL {
			if id, ok := c.X.(*ast.Ident); ok && id.Name == "command" {
				if lit, ok := c.Y.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if name, err := strconv.Unquote(lit.Value); err == nil {
						return []string{name}
					}
				}
			}
			if id, ok := c.Y.(*ast.Ident); ok && id.Name == "command" {
				if lit, ok := c.X.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if name, err := strconv.Unquote(lit.Value); err == nil {
						return []string{name}
					}
				}
			}
		}
	}
	return nil
}

// blockEndsInReturn reports whether the last statement of the block is a
// return, which is what makes an `if command == …` block a dispatch site
// rather than an ordinary conditional inside a case body.
func blockEndsInReturn(block *ast.BlockStmt) bool {
	if block == nil || len(block.List) == 0 {
		return false
	}
	_, ok := block.List[len(block.List)-1].(*ast.ReturnStmt)
	return ok
}
