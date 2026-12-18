package dslsurface

// Explanation is the comprehension projection of one lowered source: what the
// reader saw, what the declarations mean, where each one came from, which
// macro calls generated which declarations, and which checks failed. It adds
// no new grammar and no second meaning: every field is read from the existing
// reader forms, lowered Workspace, role bindings and diagnostics.
//
// The projection exists for the reader who did not write the source. A
// generated DSL can be lowered correctly and still be hard to review. The
// explanation keeps the three facts that review needs together: the authored
// position, the canonical meaning identifier, and the expansion that produced
// it.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"tei/internal/semantic"
	"tei/internal/sourceindex"
)

// ExplainedForm is one top-level reader form before lowering.
type ExplainedForm struct {
	File     string `json:"file,omitempty"`
	Head     string `json:"head,omitempty"`
	Kind     string `json:"kind"`
	Line     int    `json:"line"`
	Col      int    `json:"col"`
	Children int    `json:"children"`
}

// ExplainedDeclaration is one role binding: a subject and the role the source
// declared it with, plus the position this view can navigate to. PositionSource
// distinguishes Reader positions, Product Loader example locators, and the
// canonical Source Index citation when those origins differ.
type ExplainedDeclaration struct {
	File           string   `json:"file,omitempty"`
	Subject        string   `json:"subject"`
	Role           string   `json:"role"`
	Line           int      `json:"line"`
	Col            int      `json:"col"`
	PositionSource string   `json:"positionSource,omitempty"`
	Keys           []string `json:"keys,omitempty"`
	// Implementation is the implementation selected for this operator, when
	// the Workspace declares one. It is carried on every row and set only for
	// an operator, because a selection is the contract and the implementation
	// read together: a reviewer who sees only the contract cannot tell what
	// would run. An empty value means nothing is selected.
	Implementation string         `json:"implementation,omitempty"`
	Citation       SourceCitation `json:"citation"`
}

// ExplainedOperatorInput places the declared signature beside the assignment
// this rule made. Type and OfEachRow describe the contract; Binding,
// BindingAbsentAs, and IfPresent describe the rule. None infer a runtime value.
type ExplainedOperatorInput struct {
	Name             string                 `json:"name"`
	Type             semantic.OperatorInput `json:"type"`
	OfEachRow        bool                   `json:"ofEachRow,omitempty"`
	DeclaredAbsentAs string                 `json:"declaredAbsentAs,omitempty"`
	Bound            bool                   `json:"bound"`
	Binding          string                 `json:"binding,omitempty"`
	BindingAbsentAs  string                 `json:"bindingAbsentAs,omitempty"`
	IfPresent        bool                   `json:"ifPresent,omitempty"`
}

// ExplainedRule is the reviewable form of one rule: subject, operator,
// selected implementation, scope and input bindings, with the source position.
//
// Line and Col are the position this surface read the rule at. When the packet
// was produced from a product Workspace, Citation carries the canonical Source
// Index record instead and Line/Col stay zero: a reader must not take a
// position from a surface that does not own one.
type ExplainedRule struct {
	File           string `json:"file,omitempty"`
	ID             string `json:"id"`
	Subject        string `json:"subject"`
	Attribute      string `json:"attribute"`
	Kind           string `json:"kind"`
	Operator       string `json:"operator"`
	Implementation string `json:"implementation,omitempty"`
	// Relation is named by the canonical validation, independently of a surface `per` clause.
	Relation      string   `json:"relation,omitempty"`
	ScopeRelation string   `json:"scopeRelation,omitempty"`
	GroupBy       string   `json:"groupBy,omitempty"`
	Inputs        []string `json:"inputs,omitempty"`
	// OperatorInputs keeps the declared signature distinct from this rule's assignment.
	OperatorInputs []ExplainedOperatorInput `json:"operatorInputs,omitempty"`
	// Comparison is a read-only hint about present scalar operands, not a decision.
	Comparison string         `json:"comparison,omitempty"`
	Line       int            `json:"line"`
	Col        int            `json:"col"`
	Citation   SourceCitation `json:"citation"`
}

// ExplainedType is one type declaration and its underlying chain.
type ExplainedType struct {
	ID     string   `json:"id"`
	Kind   string   `json:"kind"`
	Chain  []string `json:"chain,omitempty"`
	Values []string `json:"values,omitempty"`
	Cycle  bool     `json:"cycle,omitempty"`
}

// Explanation is the whole comprehension projection.
type Explanation struct {
	Namespace    string                 `json:"namespace,omitempty"`
	Digest       string                 `json:"digest,omitempty"`
	Forms        []ExplainedForm        `json:"forms,omitempty"`
	Declarations []ExplainedDeclaration `json:"declarations,omitempty"`
	Rules        []ExplainedRule        `json:"rules,omitempty"`
	Types        []ExplainedType        `json:"types,omitempty"`
	Expansions   []MacroExpansion       `json:"expansions,omitempty"`
	Diagnostics  []Diagnostic           `json:"diagnostics,omitempty"`
	// Citations states the origin of canonical citations. Authored navigation
	// positions carry PositionSource on declarations when their origin differs
	// from this canonical citation source.
	Citations string `json:"citations,omitempty"`
}

// ExplainSource explains one source. Reader or lowering diagnostics are part
// of the explanation: a review of a refused source must still show where the
// refusal is and what the reader had understood before it.
func ExplainSource(source []byte) Explanation {
	forms, readErr := Read(source)
	return ExplainReadResult(forms, readErr)
}

// ExplainReadResult retains reader diagnostics without lowering partial forms.
func ExplainReadResult(forms []Form, readErr error) Explanation {
	if readErr != nil {
		explanation := Explanation{Forms: explainForms(forms), Citations: "reader"}
		var diagnostics *Diagnostics
		if errors.As(readErr, &diagnostics) {
			explanation.Diagnostics = append(explanation.Diagnostics, diagnostics.Sorted()...)
		} else {
			explanation.Diagnostics = append(explanation.Diagnostics, Diagnostic{Code: "E_READ", Message: readErr.Error()})
		}
		return explanation
	}
	return ExplainForms(forms)
}

// ExplainForms explains already-read forms. A caller that read several files
// (or a Markdown region) passes the combined forms, so a refused multi-file
// source is explained the same way a single-file source is.
func ExplainForms(forms []Form) Explanation {
	// Citations is set on every return path: a refused source must also say
	// where its positions come from, or a reader cannot tell whether to open a
	// file or trust the packet.
	explanation := Explanation{Forms: explainForms(forms), Citations: "reader"}
	expanded, expansions, expansionDiags := ExpandWithProvenance(forms)
	explanation.Expansions = expansions
	if len(expansionDiags) > 0 {
		explanation.Diagnostics = append(explanation.Diagnostics, expansionDiags...)
		return explanation
	}
	workspace, err := Lower(expanded)
	if err != nil {
		if diagnostics, ok := err.(*Diagnostics); ok {
			explanation.Diagnostics = append(explanation.Diagnostics, diagnostics.Sorted()...)
		} else {
			explanation.Diagnostics = append(explanation.Diagnostics, Diagnostic{Code: "E_LOWER", Message: err.Error()})
		}
		return explanation
	}
	return explainWorkspace(workspace, explanation.Forms, expansions, "reader")
}

// ExplainWorkspace explains an already lowered Workspace. The Shell uses this
// path because it keeps the Workspace, not the source bytes.
//
// When the Workspace carries a Source Index (LoadWorkspace attaches one), the
// packet cites that index for canonical subjects and says citations=source-index.
// Product example-role positions remain separately identified as Loader locators.
// Without an index, authored file positions come from the surface reader.
func ExplainWorkspace(workspace *Workspace) Explanation {
	// The authored forms are what the author wrote; the expanded Forms carry
	// the call site span but not the macro declarations. A Workspace lowered
	// from a source keeps both, so the packet shows the authored view and the
	// expansion trace together. A Workspace loaded by the product loader keeps
	// neither and explains its lowered view only.
	forms := workspace.Forms
	var trace []MacroExpansion
	if len(workspace.AuthoredForms) > 0 {
		forms = workspace.AuthoredForms
		_, trace, _ = ExpandWithProvenance(workspace.AuthoredForms)
	}
	citations := "reader"
	if workspace.SourceIndex != nil {
		citations = "source-index"
	}
	return explainWorkspace(workspace, explainForms(forms), trace, citations)
}

func explainWorkspace(workspace *Workspace, forms []ExplainedForm, expansions []MacroExpansion, citations string) Explanation {
	explanation := Explanation{Forms: forms, Citations: citations}
	if workspace == nil {
		explanation.Diagnostics = []Diagnostic{{Code: "E_LOWER", Message: "no lowered workspace"}}
		return explanation
	}
	explanation.Namespace = string(workspace.Namespace.ID)
	if canonical, err := workspace.CanonicalJSON(); err == nil {
		sum := sha256.Sum256([]byte(canonical))
		explanation.Digest = "sha256:" + hex.EncodeToString(sum[:])
	}
	explanation.Declarations = explainDeclarations(workspace.Roles, workspace.SourceIndex)
	// A loaded Workspace keeps its role list minimal by design: the rules and
	// their subjects. The namespaces's other declarations are still what a
	// reviewer must see, and the product's Source Index carries them. They are
	// added here, in the explanation, rather than in Workspace.Roles: the
	// explanation is a view, and the role model stays the surface's own.
	explanation.Declarations = append(explanation.Declarations,
		indexDefinitionDeclarations(workspace, explanation.Declarations)...)
	for _, rule := range workspace.Rules {
		inputs := make([]string, 0, len(rule.Inputs))
		for _, input := range rule.Inputs {
			text := input.Name + "="
			if input.Ref != "" {
				text += input.Ref
			} else if input.Constant != nil {
				text += constantText(*input.Constant)
			}
			if input.AbsentAs != "" {
				text += " absent as " + input.AbsentAs
			}
			if input.IfPresent {
				text += " if-present"
			}
			inputs = append(inputs, text)
		}
		op := workspace.Operators[rule.OperatorID]
		operatorInputs := explainOperatorInputs(workspace.Operators[rule.OperatorID], rule.Inputs)
		implementation := workspace.Implementations[rule.OperatorID]
		explanation.Rules = append(explanation.Rules, ExplainedRule{
			File:           rule.Source.File,
			ID:             string(rule.Rule.ID),
			Subject:        rule.Subject,
			Attribute:      rule.Attribute,
			Kind:           string(rule.Rule.Kind),
			Operator:       rule.OperatorID,
			Implementation: implementation,
			Comparison:     scalarComparison(rule, op, implementation),
			OperatorInputs: operatorInputs,
			Relation:       string(rule.Rule.Relation),
			ScopeRelation:  rule.ScopeRelation,
			GroupBy:        rule.GroupBy,
			Inputs:         inputs,
			Line:           rule.Source.Line,
			Col:            rule.Source.Col,
			Citation:       SourceIndexCite(workspace.SourceIndex, "semantic-validation", string(rule.Rule.ID)),
		})
	}
	explanation.Types = explainTypes(workspace.Namespace.Types)
	explanation.Expansions = expansions
	sort.SliceStable(explanation.Rules, func(i, j int) bool {
		if explanation.Rules[i].Line != explanation.Rules[j].Line {
			return explanation.Rules[i].Line < explanation.Rules[j].Line
		}
		return explanation.Rules[i].Col < explanation.Rules[j].Col
	})
	return explanation
}

func explainForms(forms []Form) []ExplainedForm {
	out := make([]ExplainedForm, 0, len(forms))
	for _, form := range forms {
		head, _ := form.Head()
		out = append(out, ExplainedForm{
			File:     form.File,
			Head:     head,
			Kind:     form.Kind.String(),
			Line:     form.Line,
			Col:      form.Col,
			Children: len(form.Children),
		})
	}
	return out
}

func explainOperatorInputs(operator semantic.Operator, assignments []RuleInput) []ExplainedOperatorInput {
	if len(operator.Inputs) == 0 {
		return nil
	}
	byName := make(map[string]RuleInput, len(assignments))
	for _, assignment := range assignments {
		if _, exists := byName[assignment.Name]; !exists {
			byName[assignment.Name] = assignment
		}
	}
	out := make([]ExplainedOperatorInput, 0, len(operator.Inputs))
	for _, declared := range operator.Inputs {
		input := ExplainedOperatorInput{Name: declared.Name, Type: declared.Type, OfEachRow: declared.OfEachRow, DeclaredAbsentAs: declared.AbsentAs}
		if assignment, ok := byName[declared.Name]; ok {
			input.Bound = true
			input.Binding = assignment.Ref
			if assignment.Constant != nil {
				input.Binding = constantText(*assignment.Constant)
			}
			input.BindingAbsentAs = assignment.AbsentAs
			input.IfPresent = assignment.IfPresent
		}
		out = append(out, input)
	}
	return out
}

func explainDeclarations(roles []RoleBinding, index *sourceindex.Index) []ExplainedDeclaration {
	out := make([]ExplainedDeclaration, 0, len(roles))
	for _, role := range roles {
		// A role binding's subject is a canonical identity this surface
		// recorded. The index's kinds for the same identity are the ones the
		// product parser anchors, so a data subject is cited as
		// semantic-data and a rule subject as semantic-validation. A subject
		// the index does not carry is cited absent, never approximated.
		kind := roleSubjectKind(role)
		citation := SourceIndexCite(index, kind, role.Subject)
		positionSource := role.Source.Origin
		if positionSource == "" && index != nil {
			positionSource = "source-index"
		}
		out = append(out, ExplainedDeclaration{
			File:           role.Source.File,
			Subject:        role.Subject,
			Role:           role.Role,
			Line:           role.Source.Line,
			Col:            role.Source.Col,
			PositionSource: positionSource,
			Keys:           append([]string(nil), role.Keys...),
			Citation:       citation,
		})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Line != out[j].Line {
			return out[i].Line < out[j].Line
		}
		if out[i].Col != out[j].Col {
			return out[i].Col < out[j].Col
		}
		return out[i].Subject < out[j].Subject
	})
	return out
}

// indexDefinitionDeclarations lists the workspace's declared data, types and
// operators with their canonical citation, for the subjects no role binding
// already covers. The role model stays minimal by design (TestLoadWorkspace
// RolesAreMinimalByDesign pins that), while the packet still answers "what does
// this Workspace declare", which is the first question a reviewer asks.
//
// Every row is cited from the index; a subject the index does not carry is
// omitted rather than listed with an invented position.
func indexDefinitionDeclarations(workspace *Workspace, existing []ExplainedDeclaration) []ExplainedDeclaration {
	if workspace.SourceIndex == nil {
		return nil
	}
	// Coverage is counted by declaration kind, not by subject: a subject that
	// only appears as a rule-subject use has no declaration row yet, and the
	// one this function adds is what makes it visible. A subject that already
	// has a rule or example row is left alone: this function adds no second row
	// for a subject the reader can already see declared.
	covered := map[string]bool{}
	for _, declaration := range existing {
		switch declaration.Role {
		case RoleData, RoleType, RoleOperator, RoleRule, RoleExample:
			covered[declaration.Subject] = true
		}
	}
	var out []ExplainedDeclaration
	add := func(kind, id, role string) {
		if covered[id] {
			return
		}
		citation := SourceIndexCite(workspace.SourceIndex, kind, id)
		if !citation.Found {
			return
		}
		covered[id] = true
		row := ExplainedDeclaration{
			Subject: id, Role: role, PositionSource: "source-index",
			Citation: citation,
		}
		// An operator's selected implementation travels with it: a contract
		// without the implementation is half of what a reviewer needs to judge
		// whether the operator says what the business means.
		if role == RoleOperator {
			row.Implementation = workspace.Implementations[id]
		}
		out = append(out, row)
	}
	for _, element := range workspace.Namespace.Data {
		add("semantic-data", string(element.ID), RoleData)
	}
	for _, declared := range workspace.Namespace.Types {
		add("semantic-type", string(declared.ID), RoleType)
	}
	for id := range workspace.Operators {
		add("semantic-operator", id, RoleOperator)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Subject < out[j].Subject })
	return out
}

// roleSubjectKind names the index kind a role binding's subject is cited
// under. The surface's roles are its own vocabulary; the index's kinds are the
// product parser's. The mapping is written out so a reader can see which
// surface role cites which index kind, and a subject with no index kind is
// cited absent rather than forced into one.
func roleSubjectKind(role RoleBinding) string {
	switch role.Role {
	case RoleData, RoleExample:
		return "semantic-data"
	case RoleRule:
		return "semantic-validation"
	case "rule-subject":
		return "semantic-data"
	case RoleOperator, RoleImplementation, RoleMapping:
		return "semantic-operator"
	case RoleRelation:
		return "semantic-relation"
	case RoleType:
		return "semantic-type"
	}
	return "semantic"
}

func explainTypes(types []semantic.Type) []ExplainedType {
	byID := map[string]semantic.Type{}
	for _, t := range types {
		byID[string(t.ID)] = t
	}
	out := make([]ExplainedType, 0, len(types))
	for _, t := range types {
		entry := ExplainedType{ID: string(t.ID), Kind: string(t.Kind), Values: append([]string(nil), t.Values...)}
		current := t
		seen := map[string]bool{}
		for current.Underlying != "" {
			if seen[string(current.ID)] {
				entry.Cycle = true
				break
			}
			seen[string(current.ID)] = true
			entry.Chain = append(entry.Chain, string(current.Underlying))
			next, ok := byID[string(current.Underlying)]
			if !ok {
				break
			}
			current = next
		}
		out = append(out, entry)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Markdown renders the explanation as a review packet. It is deliberately
// plain: a first-time reader can follow the source position, the canonical
// meaning, and the macro expansion without reading the implementation.
// markdownCodeSpan renders inline code with a delimiter longer than any run of
// backticks in the value. This keeps untrusted Source from ending the code span.
func markdownCodeSpan(value string) string {
	content := strings.NewReplacer("\r", " ", "\n", " ", "|", `\|`).Replace(value)
	maxTicks := 0
	for run := 1; strings.Contains(content, strings.Repeat("`", run)); run++ {
		maxTicks = run
	}
	delimiter := strings.Repeat("`", maxTicks+1)
	if strings.HasPrefix(content, "`") || strings.HasSuffix(content, "`") || strings.HasPrefix(content, " ") || strings.HasSuffix(content, " ") {
		content = " " + content + " "
	}
	return delimiter + content + delimiter
}

// markdownTableCell keeps a source-derived value inside one table cell. A
// multiline string is rendered in Markdown source, not HTML: escape HTML
// metacharacters before adding the limited inline-code markers used below.
func markdownTableCell(value string) string {
	value = strings.NewReplacer("\\", "\\\\", "\r", " ", "\n", " ", "|", `\|`, "&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(value)
	return value
}

func (e Explanation) hasReaderFile() bool {
	if e.Citations == "source-index" {
		for _, declaration := range e.Declarations {
			if declaration.PositionSource == "product-loader" {
				return true
			}
		}
		return false
	}
	for _, form := range e.Forms {
		if form.File != "" {
			return true
		}
	}
	for _, declaration := range e.Declarations {
		if declaration.File != "" && (declaration.PositionSource == "" || declaration.PositionSource == "reader") {
			return true
		}
	}
	for _, rule := range e.Rules {
		if rule.File != "" {
			return true
		}
	}
	return false
}

func (e Explanation) Markdown() string {
	var out strings.Builder
	out.WriteString("# DSL explanation\n\n")
	if e.Namespace == "" {
		out.WriteString("- namespace: (not lowered)\n")
	} else {
		out.WriteString("- namespace: `" + e.Namespace + "`\n")
	}
	if e.Digest != "" {
		out.WriteString("- meaning digest: `" + e.Digest + "`\n")
	}
	if e.Citations != "" {
		out.WriteString("- canonical citations come from: " + e.Citations + "\n")
	}
	hasReaderFile := e.hasReaderFile()
	if hasReaderFile {
		out.WriteString("\n## Reader forms\n\n| file | line | col | head | kind | children |\n| --- | --- | --- | --- | --- | --- |\n")
		for _, form := range e.Forms {
			fmt.Fprintf(&out, "| %s | %d | %d | %s | %s | %d |\n", markdownTableCell(form.File), form.Line, form.Col, markdownCodeSpan(form.Head), markdownTableCell(form.Kind), form.Children)
		}
	} else {
		out.WriteString("\n## Reader forms\n\n| line | col | head | kind | children |\n| --- | --- | --- | --- | --- |\n")
		for _, form := range e.Forms {
			fmt.Fprintf(&out, "| %d | %d | %s | %s | %d |\n", form.Line, form.Col, markdownCodeSpan(form.Head), markdownTableCell(form.Kind), form.Children)
		}
	}
	if len(e.Diagnostics) > 0 {
		if hasReaderFile {
			out.WriteString("\n## Diagnostics\n\n| file | line | col | code | message |\n| --- | --- | --- | --- | --- |\n")
		} else {
			out.WriteString("\n## Diagnostics\n\n| line | col | code | message |\n| --- | --- | --- | --- |\n")
		}
		for _, diagnostic := range e.Diagnostics {
			message := markdownTableCell(diagnostic.Message)
			code := diagnostic.Code
			if diagnostic.PositionSource != "" {
				code += " (" + diagnostic.PositionSource + " position)"
			}
			if hasReaderFile {
				fmt.Fprintf(&out, "| %s | %d | %d | %s | %s |\n", markdownTableCell(diagnostic.File), diagnostic.Line, diagnostic.Col, markdownCodeSpan(code), message)
			} else {
				if diagnostic.File != "" {
					message = markdownTableCell(strconv.Quote(diagnostic.File) + ": " + diagnostic.Message)
				}
				fmt.Fprintf(&out, "| %d | %d | %s | %s |\n", diagnostic.Line, diagnostic.Col, markdownCodeSpan(code), message)
			}
		}
	}
	if len(e.Expansions) > 0 {
		hasExpansionFile := false
		for _, expansion := range e.Expansions {
			hasExpansionFile = hasExpansionFile || expansion.File != ""
		}
		if hasExpansionFile {
			out.WriteString("\n## Macro expansions\n\n| call file | call line | call col | macro | round | generated |\n| --- | --- | --- | --- | --- | --- |\n")
		} else {
			out.WriteString("\n## Macro expansions\n\n| call line | call col | macro | round | generated |\n| --- | --- | --- | --- | --- |\n")
		}
		for _, expansion := range e.Expansions {
			heads := make([]string, 0, len(expansion.Generated))
			for _, generated := range expansion.Generated {
				label := generated.Head
				if generated.FirstSymbol != "" {
					label += " " + generated.FirstSymbol
				}
				if generated.File != "" {
					label = generated.File + ": " + label
				}
				heads = append(heads, markdownTableCell(label))
			}
			if hasExpansionFile {
				fmt.Fprintf(&out, "| %s | %d | %d | %s | %d | %s |\n", markdownTableCell(expansion.File), expansion.Line, expansion.Col, markdownCodeSpan(expansion.Macro), expansion.Round, strings.Join(heads, ", "))
			} else {
				fmt.Fprintf(&out, "| %d | %d | %s | %d | %s |\n", expansion.Line, expansion.Col, markdownCodeSpan(expansion.Macro), expansion.Round, strings.Join(heads, ", "))
			}
		}
	}
	if len(e.Rules) > 0 {
		out.WriteString("\n## Rules\n\n")
		out.WriteString("Read the first table left to right: the rule evaluates its subject and kind through the named operator and selected implementation. `scope` limits the relation read; `group by` partitions that read before evaluation; `(not grouped)` means one relation group, not one database row. `inputs` are the authored bindings; the next table separates them from the operator contract. A displayed scalar comparison is a bounded reading of the selected implementation, not a decision.\n\n")
		if hasReaderFile {
			out.WriteString("| file | line | rule | subject | kind | operator | implementation | scope | group by | inputs | source |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
		} else {
			out.WriteString("| line | rule | subject | kind | operator | implementation | scope | group by | inputs | source |\n| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |\n")
		}
		for _, rule := range e.Rules {
			implementation := rule.Implementation
			if implementation == "" {
				if rule.Operator == "" && rule.Kind != "" && rule.Kind != string(semantic.ValidationOperator) {
					implementation = "(not applicable)"
				} else {
					implementation = "(not selected)"
				}
			}
			scope := rule.ScopeRelation
			if scope == "" {
				scope = rule.Relation
			}
			if scope == "" {
				scope = "(not scoped)"
			}
			groupBy := "(not grouped)"
			if rule.GroupBy != "" {
				groupBy = markdownCodeSpan(rule.GroupBy)
			}
			if hasReaderFile {
				fmt.Fprintf(&out, "| %s | %d | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
					markdownTableCell(rule.File), rule.Line, markdownCodeSpan(rule.ID), markdownCodeSpan(ruleAttributeText(rule)), markdownTableCell(rule.Kind), markdownCodeSpan(rule.Operator), markdownCodeSpan(implementation), markdownTableCell(scope), groupBy, markdownTableCell(strings.Join(rule.Inputs, "; ")), markdownTableCell(citationSummary(rule.Citation)))
			} else {
				fmt.Fprintf(&out, "| %d | %s | %s | %s | %s | %s | %s | %s | %s | %s |\n",
					rule.Line, markdownCodeSpan(rule.ID), markdownCodeSpan(ruleAttributeText(rule)), markdownTableCell(rule.Kind), markdownCodeSpan(rule.Operator), markdownCodeSpan(implementation), markdownTableCell(scope), groupBy, markdownTableCell(strings.Join(rule.Inputs, "; ")), markdownTableCell(citationSummary(rule.Citation)))
			}
		}
	}
	for _, rule := range e.Rules {
		if len(rule.OperatorInputs) > 0 {
			out.WriteString("\n### Declared operator inputs\n\n")
			out.WriteString("Each row names one input from the selected operator's declaration. `contract type`, `row scope`, and `declared absence` belong to that declaration. `rule assignment`, `assignment absence`, and `if-present` belong to this rule. `(unbound)` means the rule did not assign that declared input; `not stated` means that absence has no declared remapping. A rule assignment shows an attribute reference or a constant; it does not show a runtime value read.\n\n")
			out.WriteString("| rule | input | contract type | row scope | declared absence | rule assignment | assignment absence | if-present |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
			for _, input := range rule.OperatorInputs {
				rowScope := "once"
				if input.OfEachRow {
					rowScope = "each relation row"
				}
				absence := "not stated"
				if input.DeclaredAbsentAs != "" {
					absence = input.DeclaredAbsentAs
				}
				absence = markdownTableCell(absence)
				assignment := "(unbound)"
				if input.Bound {
					assignment = markdownCodeSpan(input.Binding)
				}
				assignmentAbsence := "not stated"
				if input.BindingAbsentAs != "" {
					assignmentAbsence = input.BindingAbsentAs
				}
				ifPresent := "no"
				if input.IfPresent {
					ifPresent = "yes"
				}
				assignmentAbsence = markdownTableCell(assignmentAbsence)
				ifPresent = markdownTableCell(ifPresent)
				rowScope = markdownTableCell(rowScope)
				fmt.Fprintf(&out, "| %s | %s | %s | %s | %s | %s | %s | %s |\n",
					markdownCodeSpan(rule.ID), markdownCodeSpan(input.Name), markdownTableCell(string(input.Type)), rowScope, absence, assignment, assignmentAbsence, ifPresent)
			}
		}
		if rule.Comparison != "" {
			out.WriteString("\nA comparison hint is only about two present attribute references; it does not decide missing, unread, or partial input.\n")
			fmt.Fprintf(&out, "\n- %s: `%s` (comparison of present values only)\n", markdownCodeSpan(rule.ID), rule.Comparison)
		}
	}
	if len(e.Declarations) > 0 {
		hasDeclarationFile := false
		for _, declaration := range e.Declarations {
			hasDeclarationFile = hasDeclarationFile || declaration.File != ""
		}
		if hasDeclarationFile {
			out.WriteString("\n## Declarations and source positions\n\n| file | line | col | subject | role | implementation | keys | position origin / citation |\n| --- | --- | --- | --- | --- | --- | --- | --- |\n")
		} else {
			out.WriteString("\n## Declarations and source positions\n\n| line | col | subject | role | implementation | keys | source |\n| --- | --- | --- | --- | --- | --- | --- |\n")
		}
		for _, declaration := range e.Declarations {
			citation := citationSummary(declaration.Citation)
			if declaration.PositionSource != "" {
				citation = "position=" + declaration.PositionSource + "; " + citation
			}
			if hasDeclarationFile {
				fmt.Fprintf(&out, "| %s | %d | %d | %s | %s | %s | %s | %s |\n", markdownTableCell(declaration.File), declaration.Line, declaration.Col, markdownCodeSpan(declaration.Subject), markdownTableCell(declaration.Role), markdownTableCell(declarationImplementationText(declaration)), markdownTableCell(strings.Join(declaration.Keys, ", ")), markdownTableCell(citation))
			} else {
				fmt.Fprintf(&out, "| %d | %d | %s | %s | %s | %s | %s |\n", declaration.Line, declaration.Col, markdownCodeSpan(declaration.Subject), markdownTableCell(declaration.Role), markdownTableCell(declarationImplementationText(declaration)), markdownTableCell(strings.Join(declaration.Keys, ", ")), markdownTableCell(citation))
			}
		}
	}
	if len(e.Types) > 0 {
		out.WriteString("\n## Types\n\n| type | kind | chain | values | cycle |\n| --- | --- | --- | --- | --- |\n")
		for _, t := range e.Types {
			cycle := ""
			if t.Cycle {
				cycle = "cycle"
			}
			fmt.Fprintf(&out, "| %s | %s | %s | %s | %s |\n", markdownCodeSpan(t.ID), markdownTableCell(t.Kind), markdownTableCell(strings.Join(t.Chain, " -> ")), markdownTableCell(strings.Join(t.Values, ", ")), markdownTableCell(cycle))
		}
	}
	out.WriteString("\n## What to check before accepting\n\n")
	if len(e.Diagnostics) > 0 {
		out.WriteString("- Fix the diagnostics first. A refused source has no accepted meaning.\n")
	}
	out.WriteString("- For every rule: does the subject attribute, operator and selected implementation express the intended business statement?\n")
	if len(e.Expansions) > 0 {
		out.WriteString("- For every macro call: do the generated declarations match the declarations you meant, and is the call site the one you would edit?\n")
	}
	out.WriteString("- For every generated declaration: is the canonical meaning ID the subject you intended, not merely a similar symbol?\n")
	return out.String()
}

// constantText renders one typed constant for the rule input list. The kinds
// are the reader's closed vocabulary, so the rendering is exhaustive.
func constantText(v TypedValue) string {
	switch v.Kind {
	case ValueNumber:
		return FormatTypedNumber(v.Number)
	case ValueText:
		return strconv.Quote(v.Text)
	case ValueTruth:
		if v.Truth {
			return "true"
		}
		return "false"
	case ValueDate:
		return v.Text
	}
	return string(v.Kind)
}

// FormatTypedNumber renders a number without losing precision.
func FormatTypedNumber(f float64) string {
	return strconv.FormatFloat(f, 'g', -1, 64)
}

// ruleAttributeText renders the subject attribute of a rule. The attribute
// carries the full canonical path (`demo.ticket.qty`), so prefixing it with the
// subject again would print `demo.ticket.demo.ticket.qty` and make a reader
// count a data path that does not exist. An empty attribute falls back to the
// subject so a rule that names none still says what it is about.
func ruleAttributeText(rule ExplainedRule) string {
	if strings.TrimSpace(rule.Attribute) != "" {
		return rule.Attribute
	}
	return rule.Subject
}

// declarationImplementationText renders an operator row's selected
// implementation. Only an operator row carries one; every other row is blank so
// the column says nothing about a subject that has no implementation to name.
func declarationImplementationText(declaration ExplainedDeclaration) string {
	if declaration.Implementation == "" {
		if declaration.Role == RoleOperator {
			return "(not selected)"
		}
		return ""
	}
	return "`" + declaration.Implementation + "`"
}
