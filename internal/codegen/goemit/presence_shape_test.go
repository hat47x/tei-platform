package goemit_test

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"tei/internal/codegen/goemit"
	"tei/internal/codegen/goemit/internal/ruleshape"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/core"
	"tei/internal/semantic"
)

// The positive-rule shape goemit enforces is the TEI definition in
// reference/tei-rule-shape/definition, lowered by goemit into
// internal/ruleshape (#2831 M2). These tests hold the three links of that
// chain: the committed package is exactly what the definition generates; a
// change to the definition changes the generated check; and Emit refuses
// exactly the Validations the generated rules refuse. Expected answers are
// written here by hand, not read from the generated code.

const shapeDefinition = "../../../reference/tei-rule-shape/definition"

func lf(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

func TestRuleShapePackageIsGeneratedFromTheDefinition(t *testing.T) {
	want, err := workspaceinput.GeneratePresencePackage(shapeDefinition, "ruleshape")
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join("internal", "ruleshape"))
	if err != nil {
		t.Fatal(err)
	}
	var committed []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		// The generator emits source files, not tests. A hand-written test in
		// this package tests the generated code and is not generated, so
		// demanding it be in the generated set would forbid testing the package
		// at all. It is still compiled and run by the package, so it is not
		// exempt from anything that matters — only from being compared to
		// output the generator never produced.
		if strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		committed = append(committed, entry.Name())
		got, err := os.ReadFile(filepath.Join("internal", "ruleshape", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		generated, ok := want[entry.Name()]
		if !ok {
			t.Errorf("internal/ruleshape/%s is not generated from the definition; run go generate in internal/codegen/goemit", entry.Name())
			continue
		}
		if !bytes.Equal(lf(got), lf(generated)) {
			t.Errorf("internal/ruleshape/%s differs from what the definition generates; run go generate in internal/codegen/goemit", entry.Name())
		}
	}
	for name := range want {
		if !containsString(committed, name) {
			t.Errorf("the definition generates %s, which internal/ruleshape does not hold; run go generate in internal/codegen/goemit", name)
		}
	}
	// The definition states three rules; a generation that lost one would
	// still be self-consistent, so the count is pinned from the definition.
	var ids []string
	for _, rule := range ruleshape.PresenceRules {
		ids = append(ids, rule.ID)
	}
	wantIDs := []string{
		"tei.positive_validation.attribute_id_is_stated",
		"tei.positive_validation.relation_id_is_not_stated",
		"tei.positive_validation.rule_id_is_stated",
	}
	if strings.Join(ids, ",") != strings.Join(wantIDs, ",") {
		t.Fatalf("generated rules = %v, want %v", ids, wantIDs)
	}
}

func containsString(list []string, want string) bool {
	for _, item := range list {
		if item == want {
			return true
		}
	}
	return false
}

func TestEmitRefusesExactlyTheShapesTheTEIRulesRefuse(t *testing.T) {
	valid := semantic.Validation{ID: "sales.order_line.quantity_positive", Kind: semantic.ValidationPositive,
		Attribute: "sales.order_line.quantity"}
	cases := []struct {
		name   string
		edit   func(*semantic.Validation)
		failed []string // the rule IDs the refusal names; nil when accepted
	}{
		{"valid", func(*semantic.Validation) {}, nil},
		{"no ID", func(v *semantic.Validation) { v.ID = "" },
			[]string{"tei.positive_validation.rule_id_is_stated"}},
		{"no Attribute", func(v *semantic.Validation) { v.Attribute = "" },
			[]string{"tei.positive_validation.attribute_id_is_stated"}},
		{"Relation stated", func(v *semantic.Validation) { v.Relation = "sales.order_lines" },
			[]string{"tei.positive_validation.relation_id_is_not_stated"}},
		// Whitespace is a value: only an empty field is "not stated".
		{"Relation is a space", func(v *semantic.Validation) { v.Relation = " " },
			[]string{"tei.positive_validation.relation_id_is_not_stated"}},
		{"nothing but a Relation", func(v *semantic.Validation) { v.ID, v.Attribute, v.Relation = "", "", "sales.order_lines" },
			[]string{"tei.positive_validation.attribute_id_is_stated", "tei.positive_validation.relation_id_is_not_stated", "tei.positive_validation.rule_id_is_stated"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			v := valid
			tc.edit(&v)
			out := goemit.Emit(goemit.Input{PackageName: "rules", Rules: []goemit.Rule{{Validation: v, AttributeType: "std.decimal"}}})
			var shape []string
			for _, d := range out.Diagnostics {
				if d.Code == goemit.CodeInvalidRuleShape {
					shape = append(shape, d.Message)
				}
			}
			if tc.failed == nil {
				if len(out.Diagnostics) != 0 {
					t.Fatalf("valid rule refused: %v", out.Err())
				}
				return
			}
			if len(shape) != 1 {
				t.Fatalf("want one INVALID_RULE_SHAPE, got %v", out.Diagnostics)
			}
			if !strings.Contains(shape[0], "fails "+strings.Join(tc.failed, ", ")+")") {
				t.Fatalf("refusal %q does not name exactly %v", shape[0], tc.failed)
			}
			if len(out.Files) != 0 {
				t.Fatalf("a refused rule produced files")
			}
		})
	}
}

func TestGeneratedShapeChecksReadThreeStates(t *testing.T) {
	reader := func(state string, err error) func(string) (ruleshape.PresenceReading, error) {
		return func(string) (ruleshape.PresenceReading, error) { return ruleshape.PresenceReading{State: state}, err }
	}
	cases := []struct {
		state   string
		stated  ruleshape.Result
		absent  ruleshape.Result
		failure bool
	}{
		{"present", ruleshape.Satisfied, ruleshape.NotSatisfied, false},
		{"null", ruleshape.NotSatisfied, ruleshape.Satisfied, false},
		// A value that was not read is never "not stated".
		{"not-fetched", ruleshape.Undecided, ruleshape.Undecided, false},
		{"maybe", "", "", true},
	}
	for _, tc := range cases {
		gotStated, _, errStated := ruleshape.CheckRuleIDIsStated(reader(tc.state, nil))
		gotAbsent, _, errAbsent := ruleshape.CheckRelationIDIsNotStated(reader(tc.state, nil))
		if tc.failure {
			if errStated == nil || errAbsent == nil {
				t.Fatalf("state %q was accepted", tc.state)
			}
			continue
		}
		if errStated != nil || errAbsent != nil || gotStated != tc.stated || gotAbsent != tc.absent {
			t.Fatalf("state %q: stated=%s,%v not_stated=%s,%v; want %s and %s", tc.state, gotStated, errStated, gotAbsent, errAbsent, tc.stated, tc.absent)
		}
	}
	if _, _, err := ruleshape.CheckAttributeIDIsStated(reader("", errors.New("no reader"))); err == nil {
		t.Fatal("a read error was swallowed")
	}
	if _, _, err := ruleshape.CheckAttributeIDIsStated(nil); err == nil {
		t.Fatal("a nil reader was accepted")
	}
	// Each check reads its own attribute.
	for _, tc := range []struct {
		check func(func(string) (ruleshape.PresenceReading, error)) (ruleshape.Result, string, error)
		want  string
	}{
		{ruleshape.CheckRuleIDIsStated, "tei.positive_validation.rule_id"},
		{ruleshape.CheckAttributeIDIsStated, "tei.positive_validation.attribute_id"},
		{ruleshape.CheckRelationIDIsNotStated, "tei.positive_validation.relation_id"},
	} {
		var read []string
		tc.check(func(attribute string) (ruleshape.PresenceReading, error) {
			read = append(read, attribute)
			return ruleshape.PresenceReading{State: "present"}, nil
		})
		if strings.Join(read, ",") != tc.want {
			t.Fatalf("check read %v, want %s", read, tc.want)
		}
	}
}

// copyDefinition copies the shape definition so a test can change it.
func copyDefinition(t *testing.T) string {
	t.Helper()
	dst := t.TempDir()
	err := filepath.WalkDir(shapeDefinition, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(shapeDefinition, path)
		if err != nil {
			return err
		}
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), body, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func replaceOnce(t *testing.T, path, old, new string) {
	t.Helper()
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(body, []byte(old)) != 1 {
		t.Fatalf("%s does not hold %q exactly once", path, old)
	}
	if err := os.WriteFile(path, bytes.Replace(body, []byte(old), []byte(new), 1), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestChangingTheDefinitionChangesTheGeneratedShape(t *testing.T) {
	source := filepath.Join("semantic", "tei", "positive-rule-shape.tei.md")

	t.Run("a rule changed in TEI changes the generated decision", func(t *testing.T) {
		root := copyDefinition(t)
		replaceOnce(t, filepath.Join(root, source),
			"tei.positive_validation.relation_id is tei.rule_shape.not_stated",
			"tei.positive_validation.relation_id is tei.rule_shape.stated")
		files, err := workspaceinput.GeneratePresencePackage(root, "ruleshape")
		if err != nil {
			t.Fatal(err)
		}
		body := string(files["relation_id_is_not_stated_presence.go"])
		if !strings.Contains(body, "tei.presence.is-present") || !strings.Contains(body, "return present\n") {
			t.Fatalf("the changed rule did not change the generated decision:\n%s", body)
		}
	})

	t.Run("a rule added in TEI is listed for Emit to run", func(t *testing.T) {
		root := copyDefinition(t)
		replaceOnce(t, filepath.Join(root, source), "rule tei.positive_validation.relation_id_is_not_stated:",
			"rule tei.positive_validation.relation_id_is_stated_too:\n  tei.positive_validation.relation_id is tei.rule_shape.stated\n\nrule tei.positive_validation.relation_id_is_not_stated:")
		files, err := workspaceinput.GeneratePresencePackage(root, "ruleshape")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(files[workspaceinput.PresenceRulesFile]), `"tei.positive_validation.relation_id_is_stated_too", CheckRelationIDIsStatedToo`) {
			t.Fatalf("the added rule is not listed:\n%s", files[workspaceinput.PresenceRulesFile])
		}
	})

	t.Run("an implementation that contradicts the examples generates nothing", func(t *testing.T) {
		root := copyDefinition(t)
		replaceOnce(t, filepath.Join(root, "tei.workspace.yaml"),
			"operator: tei.rule_shape.not_stated\n    use: tei.presence.is-absent",
			"operator: tei.rule_shape.not_stated\n    use: tei.presence.is-present")
		_, err := workspaceinput.GeneratePresencePackage(root, "ruleshape")
		if err == nil || !strings.Contains(err.Error(), "TEI_OPERATOR_IMPLEMENTATION_MISMATCH") {
			t.Fatalf("err = %v, want TEI_OPERATOR_IMPLEMENTATION_MISMATCH", err)
		}
	})
}

func TestPresenceLoweringRefusesWhatItCannotGenerate(t *testing.T) {
	operator := semantic.Operator{ID: "tei.rule_shape.stated", Input: semantic.OperatorInputPresence}
	base := goemit.Rule{
		Validation: semantic.Validation{ID: "tei.positive_validation.rule_id_is_stated", Kind: semantic.ValidationOperator,
			Attribute: "tei.positive_validation.rule_id", Operator: operator.ID},
		AttributeType: "std.identifier",
		Presence:      &goemit.PresenceBinding{Operator: operator, Implementation: goemit.PresenceIsPresent},
	}
	if out := goemit.Emit(goemit.Input{PackageName: "rules", Rules: []goemit.Rule{base}}); out.Err() != nil {
		t.Fatalf("the valid presence rule was refused: %v", out.Err())
	}
	clone := func(edit func(*goemit.Rule)) goemit.Rule {
		r := base
		binding := *base.Presence
		r.Presence = &binding
		edit(&r)
		return r
	}
	cases := map[string]goemit.Rule{
		"other implementation": clone(func(r *goemit.Rule) { r.Presence.Implementation = "tei.number.within" }),
		"another operator":     clone(func(r *goemit.Rule) { r.Presence.Operator.ID = "tei.rule_shape.not_stated" }),
		"a Relation":           clone(func(r *goemit.Rule) { r.Validation.Relation = "tei.rules" }),
		"an input": clone(func(r *goemit.Rule) {
			r.Validation.Inputs = []semantic.ValidationInputAssignment{{Name: "x", Value: "1"}}
		}),
		"a number operator":    clone(func(r *goemit.Rule) { r.Presence.Operator.Input = semantic.OperatorInputNumber }),
		"an untyped attribute": clone(func(r *goemit.Rule) { r.AttributeType = "" }),
		"a positive rule":      clone(func(r *goemit.Rule) { r.Validation.Kind = semantic.ValidationPositive }),
		"both bindings": clone(func(r *goemit.Rule) {
			r.Within = &goemit.WithinBinding{Operator: operator, Implementation: "tei.number.within"}
		}),
		"a rule-wide operator": clone(func(r *goemit.Rule) {
			r.Presence.Operator.Inputs = []semantic.OperatorInputDeclaration{{Name: "value", Type: semantic.OperatorInputPresence, OfEachRow: true}}
		}),
		"a non-canonical attribute": clone(func(r *goemit.Rule) { r.Validation.Attribute = core.CanonicalID("rule id") }),
	}
	names := make([]string, 0, len(cases))
	for name := range cases {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		out := goemit.Emit(goemit.Input{PackageName: "rules", Rules: []goemit.Rule{cases[name]}})
		if len(out.Diagnostics) != 1 || out.Diagnostics[0].Code != goemit.CodeInvalidRuleShape || len(out.Files) != 0 {
			t.Errorf("%s: got %v, want one INVALID_RULE_SHAPE and no files", name, out.Diagnostics)
		}
	}
}
