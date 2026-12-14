// Package cemit emits freestanding C99 for selected decimal rules, for targets
// that cannot run a Go binary: a microcontroller, an RTOS task, or a gateway
// process next to the sensors.
//
// It is a second projection of the same resolved semantic.Validation that
// goemit lowers to Go. The rule, its Attribute, the within operator and its
// resolved high Attribute are read from the same Workspace and reach this
// package in the same goemit.Rule value, so no second semantic model exists.
// What changes is only the realization: C99 with no heap, no stdio and no
// floating point in the decision path, a fixed-size representation of
// std.decimal, and a callback for reading an Attribute.
//
// The three-valued answer is kept, with its reasons: satisfied, not-satisfied,
// and undecided because the value was null, was not fetched, or the read
// attempt is unknown. The two errors the Go check raises keep their identity
// as status codes: a reversed range and a read that mixed attempts. A reader
// failure and an invalid reading are separate statuses, so a host can tell
// "the rule said no" from "the rule could not be evaluated".
//
// The decimal representation is a 96-bit unsigned coefficient with a separate
// sign, scaled by a generation-time constant (Input.Scale). Conversion from
// text is exact: a value that needs more fraction digits than the scale allows
// is refused with TEI_DECIMAL_INEXACT and a value too large is refused with
// TEI_DECIMAL_OVERFLOW, never rounded or saturated. This bounds the generated
// code's memory and its comparison work, at the cost of a declared range.
//
// Emit also returns the records that tie each C symbol to the rule it came
// from (record.TraceLine), a Manifest of the written files, and the Attribute
// numbering the reader callback receives. ReadAttributes re-derives, from the
// emitted text, which Attribute macros a rule's check function reads, so a
// test can hold the binding without trusting a comment.
package cemit

import (
	_ "embed"
	"encoding/binary"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"

	"tei/internal/codegen/diag"
	"tei/internal/codegen/goemit"
	"tei/internal/codegen/record"
	"tei/internal/core"
	"tei/internal/semantic"
)

type Rule = goemit.Rule
type WithinBinding = goemit.WithinBinding

const Writer = "cemit"
const DefaultScale uint8 = 19

// Input selects the rules and their shared fixed-point representation.
type Input struct {
	Prefix string // Defaults to "tei".
	Scale  uint8  // Zero selects DefaultScale.
	Rules  []Rule
	// MaxKeys and MaxRows are the generation-time memory limits of the
	// relation rules. Zero selects the default the standard part declares;
	// a value set here is written into the bundle, so the limit a caller
	// sized for is the limit the bundle holds.
	MaxKeys int // relation-unique: the most keys one evaluation remembers
	MaxRows int // no-overlap: the most rows one evaluation remembers
}

// Output holds the generated files and the records of their bindings.
type Output struct {
	Files       []goemit.File
	Bindings    []Binding
	Trace       []record.TraceLine
	Attributes  []Attribute
	Diagnostics []diag.Record
}

type Attribute struct {
	ID     core.CanonicalID
	CName  string
	Number uint32
}

type Binding struct {
	Element     core.CanonicalID
	Kind        string
	Decision    string
	Check       string
	File        string
	ValueAttr   core.CanonicalID
	ValueNumber uint32
	HighAttr    core.CanonicalID
	HighNumber  uint32
	HighAsZero  bool
	LowText     string
	// ComparedAttr and ComparedNumber name the second date of a not-after
	// rule, which has no low constant and no absent-as-zero mapping.
	ComparedAttr   core.CanonicalID
	ComparedNumber uint32
	IfPresent      bool
}

// Err joins the diagnostics into one error, or returns nil.
func (o Output) Err() error { return (goemit.Output{Diagnostics: o.Diagnostics}).Err() }

// File returns the generated content at path, or nil.
func (o Output) File(path string) []byte { return (goemit.Output{Files: o.Files}).File(path) }

// Manifest records the content digests of the generated files.
func (o Output) Manifest() record.Manifest {
	files := make([]record.FileContent, len(o.Files))
	for i, file := range o.Files {
		files[i] = record.FileContent{Path: file.Path, Content: file.Content}
	}
	return record.NewManifest("", files, Writer, "")
}

//go:embed internal/stdpart/api.h
var standardAPI string

//go:embed internal/stdpart/decimal.c
var standardDecimal string

//go:embed internal/stdpart/reading.c
var standardReading string

//go:embed internal/stdpart/within.c
var standardWithin string

//go:embed internal/stdpart/date.h
var standardDateHeader string

//go:embed internal/stdpart/date.c
var standardDate string

//go:embed internal/stdpart/date_reading.c
var standardDateReading string

//go:embed internal/stdpart/presence.c
var standardPresence string

//go:embed internal/stdpart/unique.h
var standardUniqueHeader string

//go:embed internal/stdpart/unique.c
var standardUnique string

//go:embed internal/stdpart/overlap.h
var standardOverlapHeader string

//go:embed internal/stdpart/overlap.c
var standardOverlap string

var (
	prefixPattern  = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)
	decimalPattern = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?$`)
	cTokens        = regexp.MustCompile(`(?s)/\*.*?\*/|//[^\n]*|"(?:\\.|[^"\\])*"|'(?:\\.|[^'\\])*'|[a-zA-Z_][a-zA-Z_0-9]*|[{}();]`)
)

type compiledRule struct {
	Binding
	lowLiteral string
	// SubjectAttr and ComparedAttr are the two attributes a date or presence
	// rule reads, in the order the evaluator reads them.
	SubjectAttr  core.CanonicalID
	ComparedAttr core.CanonicalID
	IfPresent    bool
	// RelationAttr is the relation a relation-unique or no-overlap rule
	// reads, and GroupByAttr the attribute whose value groups the rows.
	RelationAttr core.CanonicalID
	GroupByAttr  core.CanonicalID
}

func canonical(id core.CanonicalID) bool {
	normalized, err := core.ParseCanonicalID(string(id))
	return err == nil && normalized == id
}

// isNumericCType reports whether a declared attribute type is one of the
// numeric roots the C bundle represents. The evaluator carries every number
// as a rational, and the C decimal is a fixed-point 96-bit at the generation's
// scale, so std.integer and std.money lower to the same representation as
// std.decimal: what differs is how a host reads the value, which the caller
// does with the parser for the declared type.
func isNumericCType(id core.CanonicalID) bool {
	switch id {
	case "std.integer", "std.decimal", "std.money":
		return true
	}
	return false
}

func snake(id core.CanonicalID) string {
	// Both '.' and '_' are already the only non-alphanumeric canonical bytes.
	return strings.ReplaceAll(string(id), ".", "_")
}

func lowLiteral(text string, scale uint8) (literal, refusal string) {
	if !decimalPattern.MatchString(text) {
		return "", "TEI_DECIMAL_INVALID"
	}
	negative := text[0] == '-'
	integer, fraction, _ := strings.Cut(strings.TrimPrefix(text, "-"), ".")
	digits := int(scale)
	if len(fraction) > digits {
		if strings.Trim(fraction[digits:], "0") != "" {
			return "", "TEI_DECIMAL_INEXACT"
		}
		fraction = fraction[:digits]
	}
	coefficient := strings.TrimLeft(integer+fraction+strings.Repeat("0", digits-len(fraction)), "0")
	if len(coefficient) > 29 {
		return "", "TEI_DECIMAL_OVERFLOW"
	}
	var magnitude big.Int
	if coefficient != "" {
		magnitude.SetString(coefficient, 10)
	}
	if magnitude.BitLen() > 96 {
		return "", "TEI_DECIMAL_OVERFLOW"
	}
	var bytes [12]byte
	magnitude.FillBytes(bytes[:])
	return fmt.Sprintf("{UINT32_C(%d), UINT32_C(%d), UINT32_C(%d), %t}",
		binary.BigEndian.Uint32(bytes[:4]), binary.BigEndian.Uint32(bytes[4:8]),
		binary.BigEndian.Uint32(bytes[8:]), negative && magnitude.Sign() != 0), ""
}

// Emit writes the C rules and their records in canonical rule and attribute order.
func Emit(input Input) Output {
	prefix, scale := input.Prefix, input.Scale
	if prefix == "" {
		prefix = "tei"
	}
	if scale == 0 {
		scale = DefaultScale
	}
	var out Output
	report := func(code, fixer string, id core.CanonicalID, format string, args ...any) {
		out.Diagnostics = append(out.Diagnostics, diag.Record{
			Code: Writer + "/" + code, Severity: diag.SeverityError, Provider: Writer,
			Element: id, Fixer: fixer, Message: fmt.Sprintf(format, args...),
		})
	}
	if !prefixPattern.MatchString(prefix) {
		report("PREFIX_INVALID", diag.FixerDeveloper, "", "invalid C prefix %q; use [a-z][a-z0-9_]*", prefix)
	}
	if scale > 30 {
		report("SCALE_INVALID", diag.FixerDeveloper, "", "decimal scale %d exceeds 30", scale)
	}
	if out.Err() != nil {
		return out
	}

	rules := slices.Clone(input.Rules)
	slices.SortStableFunc(rules, func(a, b Rule) int {
		return strings.Compare(string(a.Validation.ID), string(b.Validation.ID))
	})
	reserved := make(map[string]bool)
	for _, part := range []string{standardAPI, standardDecimal, standardReading, standardWithin} {
		for _, token := range cTokens.FindAllString(part, -1) {
			reserved[token] = true
		}
	}
	names := make(map[string]core.CanonicalID)
	attrNames := make(map[string]core.CanonicalID)
	attrIDs := make(map[core.CanonicalID]bool)
	var accepted []compiledRule
	basename := prefix + "_rules"
	for _, rule := range rules {
		v := rule.Validation
		if !canonical(v.ID) {
			report("RULE_ID_INVALID", diag.FixerDesigner, v.ID, "invalid canonical rule ID %q", v.ID)
			continue
		}
		stem := basename + "_" + snake(v.ID)
		if previous, exists := names[stem]; exists {
			report("RULE_ID_COLLISION", diag.FixerDeveloper, v.ID, "rules %s and %s both map to %s", previous, v.ID, stem)
			continue
		}
		names[stem] = v.ID
		b := compiledRule{Binding: Binding{Element: v.ID, Check: stem + "_check", File: basename + ".c", ValueAttr: v.Attribute}}
		switch {
		case v.HasConditionalInput():
			report("UNSUPPORTED_KIND", diag.FixerDesigner, v.ID, "rule %s uses conditional operator inputs, which C generation does not support", v.ID)
			continue
		case v.Kind == semantic.ValidationPositive:
			b.Kind, b.Decision = "positive", stem+"_decision"
			if !canonical(v.Attribute) || v.Relation != "" || rule.Within != nil {
				report("INVALID_RULE_SHAPE", diag.FixerDesigner, v.ID, "positive rule %s requires one canonical attribute and no relation or within binding", v.ID)
				continue
			}
		case v.Kind == semantic.ValidationOperator && rule.Within != nil:
			b.Kind = "within"
		case v.Kind == semantic.ValidationOperator && rule.NonNegative:
			// A non-negative rule is an operator rule whose selected
			// implementation is the built-in tei.number.non-negative. It
			// accepts zero, which the positive kind does not; the decision
			// is one comparison against the value's sign bit.
			b.Kind, b.Decision = "non-negative", stem+"_decision"
			if !canonical(v.Attribute) || v.Relation != "" || rule.Within != nil {
				report("INVALID_RULE_SHAPE", diag.FixerDesigner, v.ID, "non-negative rule %s requires one canonical attribute and no relation or within binding", v.ID)
				continue
			}
		case v.Kind == semantic.ValidationNotAfter:
			// A not-after rule compares two dates of one record. The
			// evaluator decides it from the two date readings and their
			// states; the C below follows the same order of checks.
			b.Kind = "not-after"
			if !canonical(v.Attribute) || !canonical(v.Compared) || v.Relation != "" {
				report("INVALID_RULE_SHAPE", diag.FixerDesigner, v.ID,
					"not-after rule %s requires one canonical attribute to compare with and no relation", v.ID)
				continue
			}
			b.SubjectAttr, b.ComparedAttr, b.IfPresent = v.Attribute, v.Compared, v.IfPresent
			b.ComparedAttr, b.IfPresent = v.Compared, v.IfPresent
		case v.Kind == semantic.ValidationRequiredIf:
			// A required-if rule constrains presence, not a value. It has
			// its own reader, so no type has to be resolved: any value of
			// the required attribute satisfies it.
			b.Kind = "required-if"
			if !canonical(v.Attribute) || !canonical(v.Compared) || v.Relation != "" {
				report("INVALID_RULE_SHAPE", diag.FixerDesigner, v.ID,
					"required-if rule %s requires one canonical attribute and the attribute that makes it required", v.ID)
				continue
			}
			b.SubjectAttr, b.ComparedAttr = v.Attribute, v.Compared
			b.ComparedAttr = v.Compared
		case v.Kind == semantic.ValidationRelationUnique:
			// A relation-unique rule reads the keys of a relation, one row at
			// a time. It resolves no value type: the keys are compared by
			// content. The relation must be canonical, and the rule reads no
			// second attribute.
			b.Kind = "relation-unique"
			if !canonical(v.Attribute) || !canonical(v.Relation) || v.Compared != "" {
				report("INVALID_RULE_SHAPE", diag.FixerDesigner, v.ID,
					"relation-unique rule %s requires one canonical relation and its key attribute", v.ID)
				continue
			}
			b.RelationAttr = v.Relation
			b.ValueAttr = v.Attribute
		case v.Kind == semantic.ValidationNoOverlap:
			// A no-overlap rule reads the periods of the rows of a relation.
			// Both dates must be resolved std.date. The rule may group rows
			// by an attribute, and may call a period without a last day open.
			b.Kind = "no-overlap"
			if !canonical(v.Attribute) || !canonical(v.Compared) || !canonical(v.Relation) {
				report("INVALID_RULE_SHAPE", diag.FixerDesigner, v.ID,
					"no-overlap rule %s requires a canonical relation and the two dates of the period", v.ID)
				continue
			}
			b.RelationAttr = v.Relation
			b.SubjectAttr, b.ComparedAttr = v.Attribute, v.Compared
			b.IfPresent = v.OpenEnded
			b.GroupByAttr = v.GroupBy
		default:
			report("UNSUPPORTED_KIND", diag.FixerDesigner, v.ID, "rule %s uses unsupported kind or operator %q", v.ID, v.Kind)
			continue
		}
		if b.Kind == "not-after" {
			if rule.AttributeType != "std.date" || rule.ComparedType != "std.date" {
				report("UNSUPPORTED_TYPE", diag.FixerDesigner, v.ID,
					"not-after rule %s requires resolved std.date attributes on both sides", v.ID)
				continue
			}
		} else if b.Kind == "required-if" {
			// A presence rule resolves no type: it asks whether a value is
			// there, and any value answers that.
		} else if b.Kind == "relation-unique" {
			// A relation rule resolves no type either: its keys are compared
			// by content, whatever type the key attribute is declared with.
		} else if b.Kind == "no-overlap" {
			if rule.AttributeType != "std.date" || rule.ComparedType != "std.date" {
				report("UNSUPPORTED_TYPE", diag.FixerDesigner, v.ID,
					"no-overlap rule %s requires resolved std.date attributes on both sides", v.ID)
				continue
			}
		} else if !isNumericCType(rule.AttributeType) ||
			(b.Kind == "within" && !isNumericCType(rule.Within.HighAttributeType)) {
			report("UNSUPPORTED_TYPE", diag.FixerDesigner, v.ID,
				"rule %s requires a resolved numeric attribute (std.integer, std.decimal or std.money)", v.ID)
			continue
		}
		if b.Kind == "within" {
			low, high, highAsZero, err := rule.ResolveWithin()
			if err != nil {
				report("INVALID_RULE_SHAPE", diag.FixerDesigner, v.ID, "%v", err)
				if strings.HasSuffix(err.Error(), ": low must be a plain decimal constant") {
					report("LOW_NOT_DECIMAL", diag.FixerDesigner, v.ID, "rule %s low constant: TEI_DECIMAL_INVALID", v.ID)
				}
				continue
			}
			if !canonical(v.Attribute) || !canonical(high) {
				report("INVALID_RULE_SHAPE", diag.FixerDesigner, v.ID, "rule %s requires canonical value and high attribute IDs", v.ID)
				continue
			}
			b.LowText, b.HighAttr, b.HighAsZero = low, high, highAsZero
			literal, refusal := lowLiteral(low, scale)
			if refusal != "" {
				report("LOW_NOT_DECIMAL", diag.FixerDesigner, v.ID, "rule %s low constant %q at scale %d: %s", v.ID, low, scale, refusal)
				if input.Scale != 0 {
					report("SCALE_INVALID", diag.FixerDeveloper, v.ID, "decimal scale %d cannot represent rule %s low constant %q: %s", scale, v.ID, low, refusal)
				}
				continue
			}
			b.lowLiteral = literal
		}
		if reserved[b.Check] || (b.Decision != "" && reserved[b.Decision]) {
			report("NAME_RESERVED", diag.FixerDeveloper, v.ID, "rule %s uses a C name reserved by a standard part", v.ID)
			continue
		}
		// Every attribute the rule reads gets a number, including the second
		// date of a not-after rule. A date rule reads two attributes, and a
		// number missing from the header would make the reader receive zero.
		for _, id := range []core.CanonicalID{b.ValueAttr, b.HighAttr, b.ComparedAttr, b.RelationAttr, b.GroupByAttr} {
			if id == "" {
				continue
			}
			name := attributeName(id)
			if previous, exists := attrNames[name]; exists && previous != id {
				report("ATTRIBUTE_NAME_COLLISION", diag.FixerDeveloper, v.ID, "attributes %s and %s both map to %s", previous, id, name)
			}
			attrNames[name], attrIDs[id] = id, true
		}
		accepted = append(accepted, b)
	}
	if len(out.Diagnostics) != 0 {
		return out
	}

	ids := make([]core.CanonicalID, 0, len(attrIDs))
	for id := range attrIDs {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	numbers := make(map[core.CanonicalID]uint32, len(ids))
	for i, id := range ids {
		number := uint32(i + 1)
		numbers[id] = number
		out.Attributes = append(out.Attributes, Attribute{ID: id, CName: attributeName(id), Number: number})
	}
	for i := range accepted {
		b := &accepted[i]
		b.ValueNumber, b.HighNumber = numbers[b.ValueAttr], numbers[b.HighAttr]
		// A not-after rule's binding records the compared date as well; for a
		// decimal rule the field stays empty and nothing changes.
		b.ComparedNumber = numbers[b.ComparedAttr]
		out.Bindings = append(out.Bindings, b.Binding)
	}
	out.writeFiles(basename, scale, input.MaxKeys, input.MaxRows, accepted)
	return out
}

func attributeName(id core.CanonicalID) string { return "TEI_ATTR_" + strings.ToUpper(snake(id)) }
