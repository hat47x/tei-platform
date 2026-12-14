package goemit

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/format"
	"go/parser"
	"go/printer"
	"go/token"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"tei/internal/codegen/diag"
	"tei/internal/core"
	"tei/internal/semantic"
	"tei/internal/semantic/numberwithin"
)

// Diagnostic codes. Each one names a reason Emit produced no files.
const (
	CodeInvalidPackageName = "INVALID_PACKAGE_NAME"
	CodeUnsupportedKind    = "UNSUPPORTED_KIND"
	CodeInvalidRuleShape   = "INVALID_RULE_SHAPE"
	CodeUnsupportedType    = "UNSUPPORTED_TYPE"
	CodeNameInvalid        = "NAME_INVALID"
	CodeNameReserved       = "NAME_RESERVED"
	CodeNameCollision      = "NAME_COLLISION"
)

// SeverityError marks a diagnostic that stops emission. Every diagnostic of
// Emit has it.
const SeverityError = diag.SeverityError

// fixers says who removes the cause of each diagnostic:
//
//   - the designer, when the rule itself cannot be generated: its kind, its
//     shape or its Attribute type;
//   - the developer, when the Go names do not work: the package name the
//     caller chose, or a Go name, parameter or file name taken from the
//     Attribute. Today the remedy for a NAME_* code is to rename the
//     Attribute; the code still goes to the developer, because the name is a
//     Go concern and a later hook point may let the developer supply it
//     without changing the design.
var fixers = map[string]string{
	CodeInvalidPackageName: diag.FixerDeveloper,
	CodeUnsupportedKind:    diag.FixerDesigner,
	CodeInvalidRuleShape:   diag.FixerDesigner,
	CodeUnsupportedType:    diag.FixerDesigner,
	CodeNameInvalid:        diag.FixerDeveloper,
	CodeNameReserved:       diag.FixerDeveloper,
	CodeNameCollision:      diag.FixerDeveloper,
}

// Rule is one selected rule and the resolved type of its Attribute.
type Rule struct {
	Validation    semantic.Validation
	AttributeType core.CanonicalID
	// ComparedType is the resolved type of Validation.Compared, for the kinds
	// that name a second Attribute. It is empty when the kind has none.
	ComparedType core.CanonicalID
	// Within supplies the resolved operator and upper-bound type for built-in within.
	Within *WithinBinding
	// AtMost supplies the resolved operator and limit type for built-in at-most.
	AtMost *AtMostBinding
	// AtLeast supplies the resolved operator and floor type for built-in at-least.
	AtLeast *AtLeastBinding
	// NonNegative states that this operator rule's selected implementation is
	// the built-in tei.number.non-negative: the rule accepts zero. The C
	// target lowers it as its own kind; the Go target shares the unary numeric
	// decision and check shape with positive.
	NonNegative bool
	// Presence supplies the resolved operator and built-in presence
	// implementation of an operator rule that reads whether a value exists.
	Presence *PresenceBinding
	// Relation supplies the resolved relation and key Attribute of a
	// relation-unique rule.
	Relation *RelationBinding
	// Overlap supplies the resolved relation, period and grouping of a
	// no-overlap rule.
	Overlap *OverlapBinding
	// RowComparison supplies the resolved columns and policy of a row-scoped
	// every-at-most or every-at-least rule.
	RowComparison *RowComparisonBinding
	// DisplayName is the business name of the rule, when the caller has one.
	// It appears only in doc comments.
	DisplayName string
}

// Input is everything Emit reads.
type Input struct {
	// PackageName is the package clause of every emitted file. "_" is
	// refused because a package of that name cannot be built. "main" is
	// accepted, but Emit writes no main function: the caller supplies it in
	// a file of its own.
	PackageName string
	Rules       []Rule
}

// File is one emitted Go file.
type File struct {
	Path    string
	Content []byte
}

// Trace ties one rule to the Go it produced. It is the machine-readable
// record of the input binding. A positive check receives Attribute as the
// value of Parameter. A within check receives a reader in Parameter and reads
// Attribute and WithinHigh by name. An at-most or at-least check compares
// Attribute with a second typed Attribute in a single function.
type Trace struct {
	Element   core.CanonicalID
	Attribute core.CanonicalID
	File      string
	Decision  string
	Check     string
	Parameter string
	// WithinHigh names the upper-bound Attribute of a generated within rule.
	WithinHigh core.CanonicalID
	// AtMostLimit names the limit Attribute of a generated at-most rule.
	AtMostLimit core.CanonicalID
	// AtLeastFloor names the floor Attribute of a generated at-least rule.
	AtLeastFloor core.CanonicalID
	// RequiredIfTrigger names the Attribute whose presence makes a required-if
	// rule's Attribute required.
	RequiredIfTrigger core.CanonicalID
	// Relation names the relation a relation-unique rule reads; Attribute is
	// its key.
	Relation core.CanonicalID
}

// String renders the trace as one line.
func (t Trace) String() string {
	return fmt.Sprintf("%s -> %s: %s, %s (value of %s)", t.Element, t.File, t.Decision, t.Check, t.Attribute)
}

// Output is the result of Emit. Files and Trace are empty whenever
// Diagnostics is not.
type Output struct {
	Files       []File
	Trace       []Trace
	Diagnostics []diag.Record
}

// File returns the content emitted at path, or nil.
func (o Output) File(path string) []byte {
	for _, file := range o.Files {
		if file.Path == path {
			return file.Content
		}
	}
	return nil
}

// Err joins the diagnostic messages into one error, or returns nil.
func (o Output) Err() error {
	if len(o.Diagnostics) == 0 {
		return nil
	}
	messages := make([]string, len(o.Diagnostics))
	for i, diagnostic := range o.Diagnostics {
		messages[i] = diagnostic.Message
	}
	return errors.New(strings.Join(messages, "; "))
}

// The numeric types a rule may read. The semantic validator accepts exactly
// these for a rule about a number (std.integer, std.decimal, std.money), so a
// generator that refused one of them would be narrower than the meaning it
// lowers. The evaluator carries every number as a rational, so the generated
// decision is the same for all three; what differs is how a value is read,
// which the caller does with the parser for the declared type.
const (
	integerType core.CanonicalID = "std.integer"
	decimalType core.CanonicalID = "std.decimal"
	moneyType   core.CanonicalID = "std.money"
)

// isNumericType reports whether a type is one of the numeric roots.
func isNumericType(id core.CanonicalID) bool {
	switch id {
	case integerType, decimalType, moneyType:
		return true
	}
	return false
}

// maxFileNameBytes is the longest emitted file name Emit accepts. Common file
// systems refuse names over 255 bytes; the margin leaves room for a suffix a
// tool may add, such as an editor's backup or a "_test" variant.
const maxFileNameBytes = 200

//go:embed internal/stdpart/result.go internal/stdpart/decimal.go internal/stdpart/integer.go internal/stdpart/within_read.go internal/stdpart/presence_read.go internal/stdpart/relation_unique_read.go internal/stdpart/relation_date_read.go internal/stdpart/period_read.go internal/stdpart/number_rows_read.go internal/stdpart/text_read.go internal/stdpart/truth_read.go internal/stdpart/any_read.go
var standardParts embed.FS

// Emit produces the Go package for the given rules. The same input gives the
// same bytes, whatever the order of Rules.
func Emit(input Input) Output {
	rules := append([]Rule(nil), input.Rules...)
	sort.SliceStable(rules, func(i, j int) bool {
		a, b := rules[i].Validation, rules[j].Validation
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Attribute < b.Attribute
	})

	var diagnostics []diag.Record
	report := func(code string, element core.CanonicalID, format string, args ...any) {
		diagnostics = append(diagnostics, diag.Record{
			Code: code, Severity: SeverityError, Element: element,
			Message: fmt.Sprintf(format, args...),
			Fixer:   fixers[code],
		})
	}
	switch {
	case !token.IsIdentifier(input.PackageName):
		report(CodeInvalidPackageName, "", "invalid Go package name %q", input.PackageName)
	case input.PackageName == "_":
		report(CodeInvalidPackageName, "", "invalid Go package name %q: a package named _ cannot be built", input.PackageName)
	}

	type named struct {
		rule       Rule
		names      ruleNames
		within     *withinRule
		atMost     *atMostRule
		atLeast    *atLeastRule
		requiredIf *requiredIfRule
		relation   *relationRule
		overlap    *overlapRule
		rowCompare *rowComparisonRule
		presence   *presenceRule
	}
	var accepted []named
	owner := map[string]core.CanonicalID{}
	for _, rule := range rules {
		v := rule.Validation
		var names ruleNames
		var within *withinRule
		var atMost *atMostRule
		var atLeast *atLeastRule
		var requiredIf *requiredIfRule
		var relation *relationRule
		var overlap *overlapRule
		var rowCompare *rowComparisonRule
		var presence *presenceRule
		var ok bool
		switch {
		case v.HasConditionalInput():
			report(CodeUnsupportedKind, v.ID, "semantic validation %s: conditional operator inputs are not supported by Go generation", v.ID)
			continue
		case rule.AtMost != nil && (rule.AtLeast != nil || rule.Within != nil || rule.Presence != nil || rule.NonNegative):
			report(CodeInvalidRuleShape, v.ID, "semantic validation %s: at-most requires an operator rule without other bindings", v.ID)
			continue
		case v.Kind == semantic.ValidationOperator && rule.AtMost != nil:
			resolved, err := resolveAtMostRule(rule)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "%v", err)
				continue
			}
			atMost = &resolved
			names, ok = nameRule(string(v.ID), "", "_at_most.go")
		case rule.AtMost != nil:
			report(CodeInvalidRuleShape, v.ID, "semantic validation %s: an at-most binding requires an operator rule", v.ID)
			continue
		case rule.AtLeast != nil && (rule.Within != nil || rule.Presence != nil || rule.NonNegative):
			report(CodeInvalidRuleShape, v.ID, "semantic validation %s: at-least requires an operator rule without other bindings", v.ID)
			continue
		case v.Kind == semantic.ValidationOperator && rule.AtLeast != nil:
			resolved, err := resolveAtLeastRule(rule)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "%v", err)
				continue
			}
			atLeast = &resolved
			names, ok = nameRule(string(v.ID), "", "_at_least.go")
		case rule.AtLeast != nil:
			report(CodeInvalidRuleShape, v.ID, "semantic validation %s: an at-least binding requires an operator rule", v.ID)
			continue
		case rule.NonNegative && (v.Kind != semantic.ValidationOperator || v.Operator == "" || rule.Within != nil || rule.Presence != nil || len(v.Inputs) != 0 || v.Compared != "" || v.GroupBy != "" || v.IfPresent || v.OpenEnded):
			report(CodeInvalidRuleShape, v.ID, "semantic validation %s: non-negative requires a single-attribute operator rule without other bindings", v.ID)
			continue
		case rule.Within != nil && rule.Presence != nil:
			report(CodeInvalidRuleShape, v.ID, "semantic validation %s: a rule binds either within or presence, not both", v.ID)
			continue
		case rule.RowComparison != nil:
			resolved, err := resolveRowComparisonRule(rule)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "%v", err)
				continue
			}
			rowCompare = &resolved
			names, ok = nameRule(string(v.ID), "", "_row_comparison.go")
		case v.Kind == semantic.ValidationNoOverlap:
			resolved, err := resolveNoOverlapRule(rule)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "%v", err)
				continue
			}
			overlap = &resolved
			names, ok = nameRule(string(v.ID), "", "_no_overlap.go")
		case v.Kind == semantic.ValidationRelationUnique:
			resolved, err := resolveRelationUniqueRule(rule)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "%v", err)
				continue
			}
			relation = &resolved
			names, ok = nameRule(string(v.ID), "", "_relation_unique.go")
		case v.Kind == semantic.ValidationRequiredIf:
			resolved, err := resolveRequiredIfRule(rule)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "%v", err)
				continue
			}
			requiredIf = &resolved
			names, ok = nameRule(string(v.ID), "", "_required_if.go")
		case v.Kind == semantic.ValidationOperator && rule.Presence != nil:
			resolved, err := resolvePresenceRule(rule)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "%v", err)
				continue
			}
			presence = &resolved
			names, ok = nameRule(string(v.ID), "", "_presence.go")
		case rule.Presence != nil:
			report(CodeInvalidRuleShape, v.ID, "semantic validation %s: a presence binding requires an operator rule", v.ID)
			continue
		case v.Kind == semantic.ValidationOperator && rule.Within != nil:
			resolved, err := resolveWithinRule(rule)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "%v", err)
				continue
			}
			within = &resolved
			names, ok = nameRule(string(v.ID), "", "_within.go")
		case rule.Within != nil:
			report(CodeInvalidRuleShape, v.ID, "semantic validation %s: a within binding requires an operator rule", v.ID)
			continue
		case v.Kind != semantic.ValidationPositive && !rule.NonNegative:
			report(CodeUnsupportedKind, v.ID, "semantic validation %s: unsupported generated kind %q", v.ID, v.Kind)
			continue
		case !positiveShapeHolds(v):
			failed, err := positiveShapeFailures(v)
			if err != nil {
				report(CodeInvalidRuleShape, v.ID, "positive validation must have an ID, one Attribute, and no Relation; the shape could not be checked: %v: %+v", err, v)
			} else {
				report(CodeInvalidRuleShape, v.ID, "positive validation must have an ID, one Attribute, and no Relation (fails %s): %+v", strings.Join(failed, ", "), v)
			}
			continue
		case !commentText(string(v.ID)) || !commentText(string(v.Attribute)) || !commentText(rule.DisplayName):
			report(CodeInvalidRuleShape, v.ID, "semantic validation %q: the ID, Attribute or display name holds a line break, another control character or invalid UTF-8, so it cannot be written into a Go comment", v.ID)
			continue
		case !isNumericType(rule.AttributeType):
			report(CodeUnsupportedType, v.ID, "semantic validation %s: unsupported Attribute type %q (requires a resolved numeric type: std.integer, std.decimal or std.money)", v.ID, rule.AttributeType)
			continue
		case rule.NonNegative:
			names, ok = nameRule(string(v.Attribute), "IsNonNegative", "_is_non_negative.go")
		default:
			names, ok = namePositive(string(v.Attribute))
		}
		byReader := within != nil || presence != nil || atMost != nil || atLeast != nil || requiredIf != nil || relation != nil || overlap != nil || rowCompare != nil
		if !ok {
			if byReader {
				report(CodeNameInvalid, v.ID, "semantic validation %s: rule ID does not give a Go name", v.ID)
			} else {
				report(CodeNameInvalid, v.ID, "semantic validation %s: attribute %s does not give a Go name; rename it with ASCII letters and digits that start with a letter", v.ID, v.Attribute)
			}
			continue
		}
		if len(names.File) > maxFileNameBytes {
			if byReader {
				report(CodeNameInvalid, v.ID, "semantic validation %s: the file name %s exceeds %d bytes; shorten the rule ID", v.ID, names.File, maxFileNameBytes)
			} else {
				report(CodeNameInvalid, v.ID, "semantic validation %s: attribute %s gives the file name %s of %d bytes, longer than %d; shorten the attribute name", v.ID, v.Attribute, names.File, len(names.File), maxFileNameBytes)
			}
			continue
		}
		if why := reservedName(names.Parameter); !byReader && why != "" {
			report(CodeNameReserved, v.ID, "semantic validation %s: the parameter name %q from attribute %s is %s; rename the attribute", v.ID, names.Parameter, v.Attribute, why)
			continue
		}
		// Decision and check functions share the package scope, so one
		// rule's decision name ("CheckQuantityIsPositive" from attribute
		// check_quantity) can equal another rule's check name.
		collided := false
		for _, name := range []string{names.Decision, names.Check} {
			if byReader && packageNames[name] {
				report(CodeNameReserved, v.ID, "semantic validation %s: the Go name %s belongs to a standard part", v.ID, name)
				collided = true
				break
			}
			if first, taken := owner[name]; taken {
				report(CodeNameCollision, v.ID, "semantic validations %s and %s both give the Go name %s; rename one of the attributes", first, v.ID, name)
				collided = true
				break
			}
		}
		if collided {
			continue
		}
		owner[names.Decision] = v.ID
		owner[names.Check] = v.ID
		accepted = append(accepted, named{rule: rule, names: names, within: within, atMost: atMost, atLeast: atLeast, requiredIf: requiredIf, relation: relation, overlap: overlap, rowCompare: rowCompare, presence: presence})
	}
	if len(diagnostics) > 0 {
		return Output{Diagnostics: diagnostics}
	}

	var out Output
	var hasWithin, hasPresence, hasPresenceRow, hasTextRow, hasTruthRow, hasAnyRow, hasInteger, hasRelationUnique, hasNoOverlap, hasRowComparison, hasDayRow bool
	for _, item := range accepted {
		v := item.rule.Validation
		var content []byte
		var err error
		trace := Trace{Element: v.ID, Attribute: v.Attribute, File: item.names.File,
			Decision: item.names.Decision, Check: item.names.Check, Parameter: item.names.Parameter}
		if item.within != nil {
			hasWithin = true
			trace.WithinHigh = item.within.high
			trace.Parameter = "read"
			if item.rule.AttributeType == integerType || item.rule.Within.HighAttributeType == integerType {
				hasInteger = true
			}
			content, err = withinFile(input.PackageName, item.rule, item.names, *item.within)
		} else if item.atMost != nil {
			trace.AtMostLimit = item.atMost.limit
			trace.Parameter = "read"
			if item.rule.AttributeType == integerType || item.rule.AtMost.LimitAttributeType == integerType {
				hasInteger = true
			}
			content, err = atMostFile(input.PackageName, item.rule, item.names, *item.atMost)
		} else if item.atLeast != nil {
			trace.AtLeastFloor = item.atLeast.floor
			trace.Parameter = "read"
			if item.rule.AttributeType == integerType || item.rule.AtLeast.FloorAttributeType == integerType {
				hasInteger = true
			}
			content, err = atLeastFile(input.PackageName, item.rule, item.names, *item.atLeast)
		} else if item.requiredIf != nil {
			hasPresence = true
			trace.RequiredIfTrigger = item.requiredIf.trigger
			trace.Parameter = "read"
			content, err = requiredIfFile(input.PackageName, item.rule, item.names, *item.requiredIf)
		} else if item.rowCompare != nil {
			hasRowComparison = true
			if isDayRowKind(item.rowCompare.binding.Kind) {
				hasDayRow = true
			}
			if isPresenceRowKind(item.rowCompare.binding.Kind) {
				hasPresenceRow = true
			}
			if isTextRowKind(item.rowCompare.binding.Kind) {
				hasTextRow = true
			}
			if isTruthRowKind(item.rowCompare.binding.Kind) {
				hasTruthRow = true
			}
			if isAnyRowKind(item.rowCompare.binding.Kind) {
				hasAnyRow = true
			}
			trace.Relation = item.rowCompare.binding.ValueAttribute
			trace.Parameter = "read"
			content, err = rowComparisonFile(input.PackageName, item.rule, item.names, *item.rowCompare)
		} else if item.overlap != nil {
			hasNoOverlap = true
			trace.Relation = item.overlap.binding.Relation
			trace.Parameter = "read"
			content, err = noOverlapFile(input.PackageName, item.rule, item.names, *item.overlap)
		} else if item.relation != nil {
			hasRelationUnique = true
			trace.Relation = item.relation.relation
			trace.Parameter = "read"
			content, err = relationUniqueFile(input.PackageName, item.rule, item.names, *item.relation)
		} else if item.presence != nil {
			hasPresence = true
			trace.Parameter = "read"
			content, err = presenceFile(input.PackageName, item.rule, item.names, *item.presence)
		} else {
			if item.rule.AttributeType == integerType {
				hasInteger = true
			}
			content, err = positiveFile(input.PackageName, item.rule, item.names)
		}
		if err != nil {
			report(CodeInvalidRuleShape, v.ID, "semantic validation %q: the emitted Go does not format: %v", v.ID, err)
			continue
		}
		out.Files = append(out.Files, File{Path: item.names.File, Content: content})
		out.Trace = append(out.Trace, trace)
	}
	parts := []struct{ name, header string }{
		{"result.go", "// Code generated by TEI; DO NOT EDIT."},
		{"decimal.go", "// Code generated by TEI from std.decimal; DO NOT EDIT."},
	}
	if hasInteger {
		// A rule about an integer is read with the integer parser, so the
		// caller that reads a record can refuse a value the type cannot
		// carry instead of rounding it into the rule.
		parts = append(parts, struct{ name, header string }{"integer.go", "// Code generated by TEI from std.integer; DO NOT EDIT."})
	}
	if hasWithin {
		parts = append(parts,
			struct{ name, header string }{"number_within.go", "// Code generated by TEI from the built-in numeric within implementation; DO NOT EDIT."},
			struct{ name, header string }{"within_read.go", "// Code generated by TEI; DO NOT EDIT."},
		)
	}
	if hasPresence || hasPresenceRow {
		// A presence row operator reads the same presence type a one-record
		// presence rule reads; one part carries it either way.
		parts = append(parts, struct{ name, header string }{"presence_read.go", "// Code generated by TEI; DO NOT EDIT."})
	}
	if hasNoOverlap || hasDayRow || hasAnyRow {
		// The no-overlap rules and the day comparisons both read a date as a
		// normalised day. The reading type lives in its own part so a build that
		// carries no periods does not define the period types it never uses.
		parts = append(parts, struct{ name, header string }{"relation_date_read.go", "// Code generated by TEI; DO NOT EDIT."})
	}
	if hasNoOverlap {
		parts = append(parts, struct{ name, header string }{"period_read.go", "// Code generated by TEI; DO NOT EDIT."})
	}
	if hasRowComparison {
		parts = append(parts, struct{ name, header string }{"number_rows_read.go", "// Code generated by TEI; DO NOT EDIT."})
	}
	if hasTextRow {
		parts = append(parts, struct{ name, header string }{"text_read.go", "// Code generated by TEI; DO NOT EDIT."})
	}
	if hasTruthRow {
		parts = append(parts, struct{ name, header string }{"truth_read.go", "// Code generated by TEI; DO NOT EDIT."})
	}
	if hasAnyRow {
		parts = append(parts, struct{ name, header string }{"any_read.go", "// Code generated by TEI; DO NOT EDIT."})
	}
	if hasRelationUnique || hasNoOverlap {
		parts = append(parts, struct{ name, header string }{"relation_unique_read.go", "// Code generated by TEI; DO NOT EDIT."})
	}
	for _, part := range parts {
		content, err := standardPart(part.name, input.PackageName, part.header)
		if err != nil {
			report(CodeInvalidPackageName, "", "standard part %s does not format in package %q: %v", part.name, input.PackageName, err)
			continue
		}
		out.Files = append(out.Files, File{Path: part.name, Content: content})
	}
	if len(diagnostics) > 0 {
		return Output{Diagnostics: diagnostics}
	}
	sort.Slice(out.Files, func(i, j int) bool { return out.Files[i].Path < out.Files[j].Path })
	return out
}

// commentText reports whether text can be written into a "//" comment
// without ending it or breaking the file: valid UTF-8 with no control
// character (CR and LF among them), byte order mark or line separator.
func commentText(text string) bool {
	if !utf8.ValidString(text) {
		return false
	}
	for _, r := range text {
		if unicode.IsControl(r) || r == '\uFEFF' || r == '\u2028' || r == '\u2029' {
			return false
		}
	}
	return true
}

// standardPart copies one file of internal/stdpart into the target package.
// The part is compiled and tested in place, so a missing or unparsable part
// is a defect of goemit itself and panics. Printing and formatting depend on
// the package name and return an error instead.
func standardPart(name, packageName, header string) ([]byte, error) {
	var source []byte
	if name == "number_within.go" {
		source = []byte(numberwithin.GoSource())
	} else {
		var err error
		source, err = standardParts.ReadFile("internal/stdpart/" + name)
		if err != nil {
			panic(fmt.Sprintf("goemit: standard part %s is not embedded: %v", name, err))
		}
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, name, source, parser.ParseComments)
	if err != nil {
		panic(fmt.Sprintf("goemit: standard part %s does not parse: %v", name, err))
	}
	file.Name.Name = packageName
	var body bytes.Buffer
	if err := printer.Fprint(&body, fset, file); err != nil {
		return nil, err
	}
	return withHeader(header, body.Bytes())
}

// withHeader puts the generated-code header above the package clause and
// formats the whole file.
func withHeader(header string, body []byte) ([]byte, error) {
	var b bytes.Buffer
	b.WriteString(header)
	b.WriteString("\n\n")
	b.Write(body)
	return format.Source(b.Bytes())
}
