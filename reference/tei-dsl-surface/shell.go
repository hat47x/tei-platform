package dslsurface

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"tei/internal/semantic"
)

// Shell is a read-only command surface over one lowered Workspace. It accepts
// the same commands whether it is driven by a script file or by a terminal;
// the tests use the script path so the transcript is deterministic.
//
// A line that starts with ':' is a command. Any other non-empty line is refused:
// declarations are loaded from the source file, and the shell cannot silently
// add a second source of meaning at run time.
type Shell struct {
	Workspace *Workspace
	Rows      Rows
	Out       io.Writer
	// Root is the Workspace directory a loaded Workspace was read from. It is
	// what makes `:explain -verify` able to open the artifacts the Source
	// Index cites: the index records workspace-relative paths, and a Shell
	// without a root cannot check a citation against its bytes. Empty means
	// verification is refused rather than guessed from the working directory.
	Root string
	quit bool
}

// ShellExit reports the most severe outcome of a script. 0 is success, 1 a
// rule that does not hold, 2 an undecided answer, 3 a refused command.
type ShellExit int

const (
	ShellOK        ShellExit = 0
	ShellFalse     ShellExit = 1
	ShellUndecided ShellExit = 2
	ShellError     ShellExit = 3
)

// RunScript executes one command per line. Execution stops at the first
// refused command; a false or undecided decision is reported but does not stop
// the script, because a demonstration may compare both answers on purpose.
func (s *Shell) RunScript(text string) (ShellExit, error) {
	if s.Out == nil {
		return ShellError, fmt.Errorf("dsl shell: no output writer")
	}
	exit := ShellOK
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		code, err := s.Execute(line)
		if err != nil {
			return ShellError, err
		}
		if code > exit {
			exit = code
		}
		if code == ShellError {
			return ShellError, nil
		}
		if s.quit {
			break
		}
	}
	return exit, nil
}

// Run reads one command per line until EOF or :quit. A refused command is
// reported as `error: ...` and the session continues, because a person typing
// commands can correct the next line; RunScript keeps its stop-on-refusal
// behaviour for scripts. The session keeps the rows it loaded.
func (s *Shell) Run(in io.Reader) (ShellExit, error) {
	if s.Out == nil {
		return ShellError, fmt.Errorf("dsl shell: no output writer")
	}
	scanner := bufio.NewScanner(in)
	exit := ShellOK
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, ";") {
			continue
		}
		code, err := s.Execute(line)
		if err != nil {
			fmt.Fprintf(s.Out, "error: %v\n", err)
			code = ShellError
		}
		if code > exit {
			exit = code
		}
		if s.quit {
			break
		}
	}
	if err := scanner.Err(); err != nil {
		return ShellError, err
	}
	return exit, nil
}

// Execute runs one shell line and writes its deterministic output.
// shellHelpCommands is the command list :help prints. Keeping it beside the
// dispatcher makes a new command's help a one-line change; TestShellHelpLists
// checks the line against the commands the Shell actually has.
var shellHelpCommands = []string{
	":show rules|roles|operators|implementations|data|types|mappings|namespace|examples",
	":explain [file] [-verify]",
	":why <rule>",
	":check-roles",
	":check-references",
	":check-projectability",
	":check-rows [data]",
	":rows [file]",
	":rows-csv <data> <file> [coverage]",
	":rows-absent <data>",
	":rows-add <file>",
	":load <file>",
	":decide <rule> [rows-file]",
	":decide-many <rule>...",
	":check <examples.md>",
	":check-examples",
	":digest [namespace|roles|examples|rows|all|session]",
	":quit",
}

func shellHelpText() string { return "commands: " + strings.Join(shellHelpCommands, ", ") }

func (s *Shell) Execute(line string) (ShellExit, error) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ShellOK, nil
	}
	if !strings.HasPrefix(fields[0], ":") {
		return ShellError, fmt.Errorf("%s: only :commands are accepted; declarations come from the loaded source", fields[0])
	}
	switch fields[0] {
	case ":help":
		fmt.Fprintln(s.Out, shellHelpText())
		return ShellOK, nil
	case ":quit", ":exit":
		fmt.Fprintln(s.Out, "bye")
		s.quit = true
		return ShellOK, nil
	case ":explain":
		return s.explain(fields)
	case ":rows":
		return s.rows(fields)
	case ":rows-csv":
		return s.rowsCSV(fields)
	case ":rows-add":
		if len(fields) != 2 {
			return ShellError, fmt.Errorf(":rows-add takes one rows file")
		}
		loaded, err := LoadRowsFile(fields[1])
		if err != nil {
			return ShellError, err
		}
		for id := range loaded {
			if _, exists := s.Rows[id]; exists {
				return ShellError, fmt.Errorf("rows for %s are already loaded", id)
			}
		}
		if s.Rows == nil {
			s.Rows = Rows{}
		}
		for id, set := range loaded {
			s.Rows[id] = set
		}
		fmt.Fprintf(s.Out, "added %d row set(s)\n", len(loaded))
		return ShellOK, nil
	case ":rows-absent":
		return s.rowsAbsent(fields)
	case ":load":
		if len(fields) < 2 {
			return ShellError, fmt.Errorf(":load takes one or more source files")
		}
		for _, path := range fields[1:] {
			if code, err := s.load(path); err != nil || code != ShellOK {
				return code, err
			}
		}
		return ShellOK, nil
	case ":show":
		if len(fields) != 2 {
			return ShellError, fmt.Errorf(":show takes one of rules, roles, operators, implementations, data, types, mappings, namespace, examples")
		}
		if fields[1] == "examples" {
			tables, rows, expectations := 0, 0, 0
			for _, table := range s.Workspace.Examples {
				line := fmt.Sprintf("example data=%s rows=%d expectations=%d",
					table.Data, len(table.Rows)+len(table.TypedRows), len(table.Expectations))
				if rules := s.exampleRules(table); len(rules) > 0 {
					line += " rules=" + strings.Join(rules, ",")
				}
				if len(table.TypedRows) > 0 {
					line += fmt.Sprintf(" typed=%d", len(table.TypedRows))
				}
				if table.File != "" {
					line += fmt.Sprintf(" source=%s:%d:%d", table.File, table.Line, table.Col)
				} else {
					line += fmt.Sprintf(" line=%d", table.Line)
				}
				fmt.Fprintln(s.Out, line)
				tables++
				rows += len(table.Rows) + len(table.TypedRows)
				expectations += len(table.Expectations)
			}
			if tables > 0 {
				fmt.Fprintf(s.Out, "example-total tables=%d rows=%d expectations=%d\n", tables, rows, expectations)
			}
			return ShellOK, nil
		}
		return s.show(fields[1])
	case ":decide":
		if len(fields) < 2 || len(fields) > 3 {
			return ShellError, fmt.Errorf(":decide takes a rule id and an optional rows file")
		}
		return s.decide(fields[1], fields)
	case ":decide-many":
		if len(fields) < 2 {
			return ShellError, fmt.Errorf(":decide-many takes one or more rule ids")
		}
		return s.decideMany(fields[1:])
	case ":check-examples":
		if s.Workspace == nil || len(s.Workspace.Examples) == 0 {
			return ShellError, fmt.Errorf("this source carries no example tables")
		}
		checks, mismatches, err := s.Workspace.CheckExamples(s.Workspace.Examples)
		if err != nil {
			var diagnostics *Diagnostics
			if errors.As(err, &diagnostics) {
				s.writeExampleDiagnostics(diagnostics.Items)
				return ShellError, nil
			}
			return ShellError, err
		}
		for _, m := range mismatches {
			fmt.Fprintf(s.Out, "%s mismatch rule=%s row=%d expected=%s got=%s reason=%s\n",
				exampleMismatchSource(m), m.Rule, m.Row, m.Expected, m.Got, m.Reason)
		}
		if len(mismatches) > 0 {
			fmt.Fprintf(s.Out, "mismatch %d of %d checks\n", len(mismatches), checks)
			return ShellFalse, nil
		}
		fmt.Fprintf(s.Out, "ok %d checks\n", checks)
		return ShellOK, nil
	case ":check":
		if len(fields) != 2 {
			return ShellError, fmt.Errorf(":check takes one example Markdown file")
		}
		return s.check(fields[1])
	case ":why":
		if len(fields) != 2 {
			return ShellError, fmt.Errorf(":why takes one rule id")
		}
		return s.why(fields[1])
	case ":check-rows":
		if s.Rows == nil {
			return ShellError, fmt.Errorf("no rows are loaded")
		}
		rows := s.Rows
		label := fmt.Sprintf("sets=%d", len(s.Rows))
		if len(fields) == 2 {
			set, ok := s.Rows[fields[1]]
			if !ok {
				return ShellError, fmt.Errorf("no rows are loaded for %s", fields[1])
			}
			rows = Rows{fields[1]: set}
			label = "data=" + fields[1]
		} else if len(fields) > 2 {
			return ShellError, fmt.Errorf(":check-rows takes at most one data id")
		}
		diags := ValidateRows(s.Workspace, rows)
		if len(diags) > 0 {
			for _, d := range diags {
				fmt.Fprintf(s.Out, "row violation %s: %s\n", d.Code, d.Message)
			}
			return ShellFalse, nil
		}
		fmt.Fprintf(s.Out, "ok rows %s\n", label)
		return ShellOK, nil
	case ":check-references":
		diags := ValidateReferences(s.Workspace)
		if len(diags) > 0 {
			for _, d := range diags {
				fmt.Fprintf(s.Out, "reference violation %s: %s\n", d.Code, d.Message)
			}
			return ShellFalse, nil
		}
		fmt.Fprintf(s.Out, "ok references\n")
		return ShellOK, nil
	case ":check-roles":
		diags := ValidateRoles(s.Workspace)
		if len(diags) > 0 {
			for _, d := range diags {
				fmt.Fprintf(s.Out, "role violation %s: %s\n", d.Code, d.Message)
			}
			fmt.Fprintf(s.Out, "%d role violation(s) of %d binding(s)\n", len(diags), len(s.Workspace.Roles))
			return ShellFalse, nil
		}
		fmt.Fprintf(s.Out, "ok %d role binding(s)\n", len(s.Workspace.Roles))
		return ShellOK, nil
	case ":check-projectability":
		diags := ProjectabilityBoundaries(s.Workspace)
		if len(diags) > 0 {
			for _, d := range diags {
				fmt.Fprintf(s.Out, "product boundary %s: %s\n", d.Code, d.Message)
			}
			return ShellFalse, nil
		}
		fmt.Fprintf(s.Out, "ok projectability\n")
		return ShellOK, nil
	case ":digest":
		target := "namespace"
		if len(fields) == 2 {
			target = fields[1]
		} else if len(fields) > 2 {
			return ShellError, fmt.Errorf(":digest takes at most one target (namespace, roles, examples, all)")
		}
		switch target {
		case "namespace", "roles", "examples", "rows", "all", "session":
		default:
			return ShellError, fmt.Errorf(":digest target must be namespace, roles, examples, rows, all or session, got %q", target)
		}
		digest, err := s.digest(target)
		if err != nil {
			return ShellError, err
		}
		fmt.Fprintf(s.Out, "sha256:%s target=%s\n", digest, target)
		return ShellOK, nil
	default:
		return ShellError, fmt.Errorf("unknown shell command %q", fields[0])
	}
}

// operatorRowsReason states why an operator's rule reads every row: the
// input declaration (of each row) plus the answer it settles on a counterexample
// or witness.
func operatorRowsReason(op semantic.Operator) string {
	each := false
	for _, in := range op.Inputs {
		if in.OfEachRow {
			each = true
			break
		}
	}
	switch {
	case !each:
		return "per-record"
	case op.RefutesOnSomeRows:
		return "refutes-on-some-rows"
	case op.ConfirmsOnSomeRows:
		return "confirms-on-some-rows"
	default:
		return "every-row"
	}
}

func (s *Shell) typeChain(typ semantic.Type) string {
	return s.typeRefChain(string(typ.ID))
}

// typeRefChain follows a type reference through the declared aliases until it
// reaches a type this Workspace does not declare (std.* or an external name).
func (s *Shell) typeRefChain(ref string) string {
	parts := []string{ref}
	seen := map[string]bool{ref: true}
	cur := ref
	for {
		var next string
		for _, declared := range s.Workspace.Namespace.Types {
			if string(declared.ID) == cur {
				next = string(declared.Underlying)
				break
			}
		}
		if next == "" {
			break
		}
		parts = append(parts, next)
		if seen[next] {
			parts = append(parts, "cycle")
			break
		}
		seen[next] = true
		cur = next
	}
	return strings.Join(parts, "->")
}

func (s *Shell) rows(fields []string) (ShellExit, error) {
	switch len(fields) {
	case 1:
		if len(s.Rows) == 0 {
			fmt.Fprintln(s.Out, "no rows")
			return ShellOK, nil
		}
		ids := make([]string, 0, len(s.Rows))
		for id := range s.Rows {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			set := s.Rows[id]
			absent, unread := 0, 0
			for _, row := range set.Rows {
				for _, value := range row {
					switch {
					case value.IsAbsent():
						absent++
					case value.IsUnread():
						unread++
					}
				}
			}
			fmt.Fprintf(s.Out, "rows %s count=%d coverage=%s absent=%d unread=%d form=%s\n", id, len(set.Rows), set.Coverage, absent, unread, set.Form)
		}
		return ShellOK, nil
	case 2:
		loaded, err := LoadRowsFile(fields[1])
		if err != nil {
			return ShellError, err
		}
		s.Rows = loaded
		fmt.Fprintf(s.Out, "loaded %d row set(s)\n", len(loaded))
		return ShellOK, nil
	default:
		return ShellError, fmt.Errorf(":rows takes no argument or one rows file")
	}
}

func (s *Shell) load(path string) (ShellExit, error) {
	if s.Workspace == nil || len(s.Workspace.Forms) == 0 {
		return ShellError, fmt.Errorf("this Workspace has no source forms to extend; :load works on a file-lowered Workspace")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ShellError, err
	}
	var forms []Form
	var tables []ExampleTable
	if strings.HasSuffix(path, ".md") {
		forms, err = ReadMarkdown(string(b))
		if err == nil {
			tables, err = ReadExamplesFile(path, string(b))
		}
	} else {
		forms, err = Read(b)
	}
	if err != nil {
		return ShellError, err
	}
	combined := append(append([]Form{}, s.Workspace.Forms...), forms...)
	next, err := Lower(combined)
	if err != nil {
		return ShellError, err
	}
	// Examples are data, not forms: the new source's tables join the ones
	// already attached, and their roles are projected again.
	all := append(append([]ExampleTable{}, s.Workspace.Examples...), tables...)
	next.AttachExamples(all)
	s.Workspace = next
	fmt.Fprintf(s.Out, "loaded %s; %d data, %d rule(s)\n", path, len(next.Namespace.Data), len(next.Rules))
	return ShellOK, nil
}

// rowsAbsent lists, for one loaded Data, which attributes each row holds no
// value for. The list is input description: it does not decide a rule.
func (s *Shell) rowsAbsent(fields []string) (ShellExit, error) {
	if len(fields) != 2 {
		return ShellError, fmt.Errorf(":rows-absent takes one data id")
	}
	set, ok := s.Rows[fields[1]]
	if !ok {
		return ShellError, fmt.Errorf("no rows are loaded for %s", fields[1])
	}
	for i, row := range set.Rows {
		var absent, unread []string
		for attr, value := range row {
			switch {
			case value.IsAbsent():
				absent = append(absent, attr)
			case value.IsUnread():
				unread = append(unread, attr)
			}
		}
		sort.Strings(absent)
		sort.Strings(unread)
		fmt.Fprintf(s.Out, "row %d absent=%s unread=%s\n", i+1, strings.Join(absent, ","), strings.Join(unread, ","))
	}
	return ShellOK, nil
}

func (s *Shell) rowsCSV(fields []string) (ShellExit, error) {
	if len(fields) != 3 && len(fields) != 4 {
		return ShellError, fmt.Errorf(":rows-csv takes a data id, a CSV file and an optional coverage")
	}
	coverage := ""
	if len(fields) == 4 {
		coverage = fields[3]
	}
	set, err := LoadRowsCSVFile(s.Workspace, fields[1], fields[2], coverage)
	if err != nil {
		return ShellError, err
	}
	if s.Rows == nil {
		s.Rows = Rows{}
	}
	s.Rows[fields[1]] = set
	fmt.Fprintf(s.Out, "rows %s count=%d coverage=%s form=%s\n", fields[1], len(set.Rows), set.Coverage, set.Form)
	return ShellOK, nil
}

func (s *Shell) exampleRules(table ExampleTable) []string {
	var rules []string
	seen := map[string]bool{}
	for _, exp := range table.Expectations {
		if exp.Rule == "" || seen[exp.Rule] {
			continue
		}
		if _, ok := s.Workspace.RuleByID(exp.Rule); !ok {
			continue
		}
		seen[exp.Rule] = true
		rules = append(rules, exp.Rule)
	}
	return rules
}

func (s *Shell) show(what string) (ShellExit, error) {
	switch what {
	case "rules":
		for _, r := range s.Workspace.Rules {
			fmt.Fprintf(s.Out, "rule %s %s subject=%s attribute=%s relation=%s operator=%s compared=%s if-present=%t scope=%s group-by=%s source=%d:%d\n",
				r.Rule.ID, r.Rule.Kind, r.Subject, r.Attribute, r.RelationID, r.OperatorID, r.Compared, r.IfPresent, r.ScopeRelation, r.GroupBy, r.Source.Line, r.Source.Col)
			for _, in := range r.Inputs {
				value := in.Ref
				if in.Constant != nil {
					value = "constant:" + projectValue(in)
				}
				fmt.Fprintf(s.Out, "rule-input %s name=%s value=%s absent-as=%s if-present=%t\n", r.Rule.ID, in.Name, value, in.AbsentAs, in.IfPresent)
			}
		}
		counts := map[string]int{}
		for _, r := range s.Workspace.Rules {
			counts[string(r.Rule.Kind)]++
		}
		names := make([]string, 0, len(counts))
		for name := range counts {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Fprintf(s.Out, "rule-kind %s %d\n", name, counts[name])
		}
		fmt.Fprintf(s.Out, "rule-kind total %d\n", len(s.Workspace.Rules))
		return ShellOK, nil
	case "roles":
		rows := make([]RoleBinding, len(s.Workspace.Roles))
		copy(rows, s.Workspace.Roles)
		sort.SliceStable(rows, func(i, j int) bool {
			if rows[i].Subject != rows[j].Subject {
				return rows[i].Subject < rows[j].Subject
			}
			return rows[i].Role < rows[j].Role
		})
		for _, r := range rows {
			fmt.Fprintf(s.Out, "%s\t%s\t%s\n", r.Subject, r.Role, strings.Join(r.Keys, ","))
		}
		counts := map[string]int{}
		for _, r := range rows {
			counts[r.Role]++
		}
		names := make([]string, 0, len(counts))
		for name := range counts {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			fmt.Fprintf(s.Out, "role-count %s %d\n", name, counts[name])
		}
		fmt.Fprintf(s.Out, "role-count total %d\n", len(rows))
		return ShellOK, nil
	case "operators":
		for _, op := range s.Workspace.Namespace.Operators {
			parts := make([]string, 0, len(op.Inputs))
			for _, in := range op.Inputs {
				part := in.Name + ":" + string(in.Type)
				if in.OfEachRow {
					part += ":of-each-row"
				}
				if in.AbsentAs != "" {
					part += ":absent-as-" + in.AbsentAs
				}
				parts = append(parts, part)
			}
			fmt.Fprintf(s.Out, "operator %s inputs=%s refutes=%t confirms=%t\n",
				op.ID, strings.Join(parts, ","), op.RefutesOnSomeRows, op.ConfirmsOnSomeRows)
			for i, in := range op.Inputs {
				fmt.Fprintf(s.Out, "  input %d name=%s type=%s of-each-row=%t absent-as=%s\n",
					i+1, in.Name, in.Type, in.OfEachRow, in.AbsentAs)
			}
			fmt.Fprintf(s.Out, "  rows-reason %s\n", operatorRowsReason(op))
		}
		return ShellOK, nil
	case "implementations":
		ops := make([]semantic.Operator, len(s.Workspace.Namespace.Operators))
		copy(ops, s.Workspace.Namespace.Operators)
		sort.SliceStable(ops, func(i, j int) bool { return ops[i].ID < ops[j].ID })
		for _, op := range ops {
			if impl, ok := s.Workspace.Implementations[string(op.ID)]; ok {
				fmt.Fprintf(s.Out, "implement %s use %s\n", op.ID, impl)
				continue
			}
			fmt.Fprintf(s.Out, "operator %s unselected\n", op.ID)
		}
		return ShellOK, nil
	case "data":
		for _, data := range s.Workspace.Namespace.Data {
			attrs := make([]string, 0, len(data.Attributes))
			for _, attr := range data.Attributes {
				attrs = append(attrs, string(attr.ID)+":"+string(attr.TypeRef))
			}
			line := fmt.Sprintf("data %s symbol=%s attributes=%s", data.ID, data.Symbol, strings.Join(attrs, ","))
			if data.Description != "" {
				line += " description=" + fmt.Sprintf("%q", data.Description)
			}
			if data.Display != "" {
				line += " display=" + fmt.Sprintf("%q", data.Display)
			}
			if data.Script != "" {
				line += " script=" + fmt.Sprintf("%q", data.Script)
			}
			fmt.Fprintln(s.Out, line)
			for _, attr := range data.Attributes {
				line := fmt.Sprintf("attribute %s type=%s chain=%s", attr.ID, attr.TypeRef, s.typeRefChain(string(attr.TypeRef)))
				if attr.Description != "" {
					line += " description=" + fmt.Sprintf("%q", attr.Description)
				}
				if attr.Display != "" {
					line += " display=" + fmt.Sprintf("%q", attr.Display)
				}
				if attr.Value != nil {
					line += " value=" + fmt.Sprintf("%q", *attr.Value)
				}
				if attr.MaxLength != nil {
					line += fmt.Sprintf(" max-length=%d", *attr.MaxLength)
				}
				if attr.Immutable {
					line += " immutable=true"
				}
				if attr.Role != "" {
					line += " role=" + attr.Role
				}
				fmt.Fprintln(s.Out, line)
			}
			for _, rel := range data.Relations {
				keys := make([]string, 0, len(rel.Keys))
				for _, k := range rel.Keys {
					keys = append(keys, string(k.SourceAttribute)+"->"+string(k.TargetAttribute))
				}
				fmt.Fprintf(s.Out, "relation %s target=%s cardinality=%s keys=%s\n",
					rel.ID, rel.Target, rel.Cardinality, strings.Join(keys, ","))
			}
			for _, key := range data.CandidateKeys {
				attrs := make([]string, 0, len(key.Attributes))
				for _, attr := range key.Attributes {
					attrs = append(attrs, string(attr))
				}
				fmt.Fprintf(s.Out, "key %s attributes=%s\n", key.ID, strings.Join(attrs, ","))
			}
			for _, fd := range data.FunctionalDependencies {
				det := make([]string, 0, len(fd.Determinants))
				for _, attr := range fd.Determinants {
					det = append(det, string(attr))
				}
				dep := make([]string, 0, len(fd.Dependents))
				for _, attr := range fd.Dependents {
					dep = append(dep, string(attr))
				}
				fmt.Fprintf(s.Out, "functional-dependency %s determinants=%s dependents=%s\n",
					fd.ID, strings.Join(det, ","), strings.Join(dep, ","))
			}
		}
		return ShellOK, nil
	case "types":
		for _, typ := range s.Workspace.Namespace.Types {
			line := fmt.Sprintf("type %s symbol=%s kind=%s underlying=%s chain=%s",
				typ.ID, typ.Symbol, typ.Kind, typ.Underlying, s.typeChain(typ))
			if len(typ.Values) > 0 {
				line += " values=" + strings.Join(typ.Values, ",")
			}
			fmt.Fprintln(s.Out, line)
		}
		return ShellOK, nil
	case "mappings":
		aliases := append([]string{}, s.Workspace.AliasOrder...)
		if len(aliases) == 0 {
			// A Workspace built without declaration order (a manually assembled
			// value) still lists its aliases deterministically.
			for alias := range s.Workspace.Aliases {
				aliases = append(aliases, alias)
			}
			sort.Strings(aliases)
		}
		if len(aliases) == 0 {
			fmt.Fprintln(s.Out, "no mappings")
			return ShellOK, nil
		}
		for _, alias := range aliases {
			fmt.Fprintf(s.Out, "alias %s -> %s\n", alias, s.Workspace.Aliases[alias])
		}
		return ShellOK, nil
	case "namespace":
		ns, err := canonicalJSON(s.Workspace.Namespace)
		if err != nil {
			return ShellError, err
		}
		fmt.Fprintln(s.Out, ns)
		return ShellOK, nil
	default:
		return ShellError, fmt.Errorf(":show does not know %q", what)
	}
}

func (s *Shell) decide(ruleID string, fields []string) (ShellExit, error) {
	rows := s.Rows
	if len(fields) == 3 {
		loaded, err := LoadRowsFile(fields[2])
		if err != nil {
			return ShellError, err
		}
		rows = loaded
	}
	d, err := s.Workspace.Decide(ruleID, rows)
	if err != nil {
		return ShellError, err
	}
	b, err := json.Marshal(d)
	if err != nil {
		return ShellError, err
	}
	fmt.Fprintln(s.Out, string(b))
	switch d.State {
	case StateSatisfied:
		return ShellOK, nil
	case StateNotSatisfied:
		return ShellFalse, nil
	default:
		return ShellUndecided, nil
	}
}

// decideMany reports one decision per rule and returns the heaviest exit code,
// so a script stops on refusal, otherwise on undecided, otherwise on
// not-satisfied, and is satisfied only when every rule is.
func (s *Shell) decideMany(ruleIDs []string) (ShellExit, error) {
	worst := ShellOK
	for _, ruleID := range ruleIDs {
		d, err := s.Workspace.Decide(ruleID, s.Rows)
		if err != nil {
			return ShellError, err
		}
		b, err := json.Marshal(d)
		if err != nil {
			return ShellError, err
		}
		fmt.Fprintln(s.Out, string(b))
		var code ShellExit
		switch d.State {
		case StateSatisfied:
			code = ShellOK
		case StateNotSatisfied:
			code = ShellFalse
		default:
			code = ShellUndecided
		}
		if code > worst {
			worst = code
		}
	}
	return worst, nil
}

func exampleMismatchSource(m Mismatch) string {
	if m.File != "" {
		return fmt.Sprintf("%s:%d:%d:", m.File, m.Line, m.Col)
	}
	if m.Line > 0 {
		return fmt.Sprintf("%d:%d:", m.Line, m.Col)
	}
	return "mismatch"
}

func (s *Shell) writeExampleDiagnostics(diags []Diagnostic) {
	for _, d := range diags {
		fmt.Fprintf(s.Out, "%s\n", d.Error())
	}
}

func (s *Shell) check(path string) (ShellExit, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return ShellError, err
	}
	tables, err := ReadExamplesFile(path, string(b))
	if err != nil {
		return ShellError, err
	}
	// An empty set of example tables is not a successful check. The same
	// situation is refused by :check-examples, and answering "ok 0 checks" here
	// would report success for zero verified expectations.
	if len(tables) == 0 {
		return ShellError, fmt.Errorf("this source carries no example tables")
	}
	checks, mismatches, err := s.Workspace.CheckExamples(tables)
	if err != nil {
		var diagnostics *Diagnostics
		if errors.As(err, &diagnostics) {
			s.writeExampleDiagnostics(diagnostics.Items)
			return ShellError, nil
		}
		return ShellError, err
	}
	for _, m := range mismatches {
		fmt.Fprintf(s.Out, "%s mismatch rule=%s row=%d expected=%s got=%s reason=%s\n",
			exampleMismatchSource(m), m.Rule, m.Row, m.Expected, m.Got, m.Reason)
	}
	if len(mismatches) > 0 {
		fmt.Fprintf(s.Out, "mismatch %d of %d checks\n", len(mismatches), checks)
		return ShellFalse, nil
	}
	fmt.Fprintf(s.Out, "ok %d checks\n", checks)
	return ShellOK, nil
}

func (s *Shell) why(ruleID string) (ShellExit, error) {
	rd, ok := s.Workspace.RuleByID(ruleID)
	if !ok {
		return ShellError, fmt.Errorf("no lowered rule %q", ruleID)
	}
	impl := "unselected"
	if selected, exists := s.Workspace.Implementations[rd.OperatorID]; exists && rd.OperatorID != "" {
		impl = selected
	}
	reason := ""
	if rd.OperatorID != "" {
		if op, ok := s.Workspace.Operators[rd.OperatorID]; ok {
			reason = operatorRowsReason(op)
		}
	}
	extra := ""
	if reason != "" {
		extra = " rows-reason=" + reason
	}
	fmt.Fprintf(s.Out, "rule %s kind=%s subject=%s attribute=%s operator=%s implementation=%s relation=%s scope=%s group-by=%s compared=%s if-present=%t%s\n",
		rd.Rule.ID, rd.Rule.Kind, rd.Subject, rd.Attribute, rd.OperatorID, impl, rd.RelationID, rd.ScopeRelation, rd.GroupBy, rd.Compared, rd.IfPresent, extra)
	for _, in := range rd.Inputs {
		value := in.Ref
		if in.Constant != nil {
			value = "constant:" + projectValue(in)
		}
		fmt.Fprintf(s.Out, "binding name=%s value=%s absent-as=%s if-present=%t\n", in.Name, value, in.AbsentAs, in.IfPresent)
	}
	return ShellOK, nil
}

// roleDigestProjection clears provenance from example roles. These roles
// existed before table locations were carried in the Reader view, so none of
// the newly populated file/line/column/span values belong in this digest.
func roleDigestProjection(roles []RoleBinding) []RoleBinding {
	out := append([]RoleBinding(nil), roles...)
	for i := range out {
		if out[i].Role == RoleExample {
			out[i].Source = SourceRef{}
		}
	}
	return out
}

func (s *Shell) digest(target string) (string, error) {
	var v any
	var err error
	switch target {
	case "namespace":
		v = s.Workspace.Namespace
	case "roles":
		v = roleDigestProjection(s.Workspace.Roles)
	case "examples":
		v, err = s.exampleDigestView()
		if err != nil {
			return "", err
		}
	case "rows":
		v = s.Rows
	case "all":
		examples, err := s.exampleDigestView()
		if err != nil {
			return "", err
		}
		v = struct {
			Namespace any `json:"namespace"`
			Roles     any `json:"roles"`
			Examples  any `json:"examples"`
		}{s.Workspace.Namespace, roleDigestProjection(s.Workspace.Roles), examples}
	case "session":
		examples, err := s.exampleDigestView()
		if err != nil {
			return "", err
		}
		v = struct {
			Namespace any `json:"namespace"`
			Roles     any `json:"roles"`
			Examples  any `json:"examples"`
			Rows      any `json:"rows"`
		}{s.Workspace.Namespace, roleDigestProjection(s.Workspace.Roles), examples, s.Rows}
	default:
		return "", fmt.Errorf("unknown digest target %q", target)
	}
	b, err := canonicalJSON(v)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256([]byte(b))
	return hex.EncodeToString(sum[:]), nil
}

// exampleDigestView normalizes file-read cells and product-loader TypedRows to
// the same typed row shape, so the digest answers the example meaning rather
// than which representation happened to load it.
func (s *Shell) exampleDigestView() (any, error) {
	type expectation struct {
		Rule   string `json:"rule"`
		Row    int    `json:"row"`
		Expect string `json:"expect"`
	}
	type table struct {
		Data         string        `json:"data"`
		Rows         []Row         `json:"rows"`
		Expectations []expectation `json:"expectations"`
	}
	out := make([]table, 0, len(s.Workspace.Examples))
	for _, example := range s.Workspace.Examples {
		rows, diags := s.Workspace.exampleRows(example)
		if len(diags) > 0 {
			return nil, &Diagnostics{Items: diags}
		}
		expectations := make([]expectation, 0, len(example.Expectations))
		for _, e := range example.Expectations {
			expectations = append(expectations, expectation{e.Rule, e.Row, e.Expect})
		}
		out = append(out, table{example.Data, rows, expectations})
	}
	return out, nil
}

// CanonicalJSON renders the lowered namespace deterministically. It is the
// projection used by the equivalence tests, so two surfaces that lower to the
// same candidate produce the same bytes.
func (w *Workspace) CanonicalJSON() (string, error) {
	return canonicalJSON(w.Namespace)
}

func canonicalJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// explain renders the comprehension projection. Without a file it explains the
// loaded Workspace: the forms the author wrote, every rule with its subject,
// operator, implementation and scope, the type chains, and the macro calls
// that generated which declarations. With a file it explains that file's
// source instead, which is the review path for a source that was refused: the
// diagnostics appear in the packet with their positions.
func (s *Shell) explain(fields []string) (ShellExit, error) {
	if len(fields) > 3 {
		return ShellError, fmt.Errorf(":explain takes an optional source file and an optional -verify")
	}
	verify := false
	path := ""
	for _, field := range fields[1:] {
		switch {
		case field == "-verify":
			verify = true
		case strings.HasPrefix(field, "-"):
			return ShellError, fmt.Errorf(":explain does not accept %q; it takes a source file and -verify", field)
		case path == "":
			path = field
		default:
			return ShellError, fmt.Errorf(":explain takes only one source file")
		}
	}
	var explanation Explanation
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return ShellError, err
		}
		if strings.HasSuffix(path, ".md") {
			forms, readErr := ReadMarkdown(string(data))
			explanation = ExplainReadResult(forms, readErr)
		} else {
			explanation = ExplainSource(data)
		}
	} else {
		explanation = ExplainWorkspace(s.Workspace)
	}
	fmt.Fprint(s.Out, explanation.Markdown())
	if len(explanation.Diagnostics) > 0 {
		return ShellError, fmt.Errorf("the explained source is refused; the diagnostics are in the packet above")
	}
	if verify {
		findings, err := s.verifyProvenance(explanation)
		if err != nil {
			return ShellError, err
		}
		if len(findings) == 0 {
			fmt.Fprintln(s.Out, "\nProvenance: every citation matches the bytes it cites.")
			return ShellOK, nil
		}
		fmt.Fprintf(s.Out, "\n## Provenance findings\n\n| artifact | subject | code | message |\n| --- | --- | --- | --- |\n")
		for _, finding := range findings {
			fmt.Fprintf(s.Out, "| %s | `%s:%s` | `%s` | %s |\n",
				finding.ArtifactPath, finding.SubjectKind, finding.SubjectID, finding.Code, finding.Message)
		}
		return ShellError, fmt.Errorf("%d citation(s) no longer match the bytes; the packet above is stale", len(findings))
	}
	return ShellOK, nil
}

// verifyProvenance checks the packet's citations against the Workspace's own
// bytes. The reader is rooted at the Workspace directory the index's relative
// paths assume; a Shell with no Root refuses instead of guessing a root from
// the working directory, because a wrong root would report every citation stale
// and send a reviewer to look for an edit that never happened.
func (s *Shell) verifyProvenance(explanation Explanation) ([]ProvenanceFinding, error) {
	if explanation.Citations != "source-index" {
		return nil, fmt.Errorf("-verify needs a packet whose positions come from the Source Index, got %q", explanation.Citations)
	}
	if !explanation.HasIndexedCitations() {
		return nil, fmt.Errorf("-verify: no indexed citations to verify")
	}
	root := s.Root
	if root == "" {
		root = s.Workspace.Root
	}
	if root == "" {
		return nil, fmt.Errorf("-verify needs the Workspace directory the index's relative paths assume; this Shell has none")
	}
	read := func(path string) ([]byte, error) {
		// The index records workspace-relative paths. One that escapes the
		// root is refused rather than read: a citation pointing outside the
		// Workspace is a finding, not a licence to follow it. An absolute path
		// is one of those, including a Windows drive path, and so is a
		// leading "/" that a POSIX reader would accept.
		clean := strings.ReplaceAll(strings.TrimSpace(path), "\\", "/")
		if clean == "" || strings.HasPrefix(clean, "/") || strings.HasPrefix(clean, "../") || clean == ".." || filepath.IsAbs(filepath.FromSlash(clean)) {
			return nil, fmt.Errorf("artifact path %q is not workspace-relative", path)
		}
		return os.ReadFile(filepath.Join(root, filepath.FromSlash(clean)))
	}
	return explanation.VerifyProvenance(read), nil
}
