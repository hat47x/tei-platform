package syntax_test

import (
	"testing"

	"tei/internal/standardcomponent"
	"tei/internal/syntax"
)

func TestParseStandardComponentWithCompositionClauses(t *testing.T) {
	src := `component tei.std.organization v1.0.0 {
    plugin tei.org.standard v1.0.0
    kind organization
    requires tei.std.login v1.0.0
    requires tei.std.job optional
    item-group assignment data org.assignment {
        item personId type auth.subject_ref required
        item roleCode type std.identifier required
        item validTo type std.date optional
    }
    context application kind semantic
    context clock kind time
    function org.assign {
        intent command
        input assignment
        output assignment
        capability org.assignment.register
        pattern case_workbench.assign
        validation org.assignment.valid_from_before_to
    }
}`
	component, err := syntax.ParseStandardComponent(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(component.Requires) != 2 {
		t.Fatalf("requires=%+v", component.Requires)
	}
	if component.Requires[0].Component != "tei.std.login" || component.Requires[0].Version != "1.0.0" ||
		component.Requires[0].Optional {
		t.Fatalf("requires[0]=%+v", component.Requires[0])
	}
	if component.Requires[1].Component != "tei.std.job" || !component.Requires[1].Optional {
		t.Fatalf("requires[1]=%+v", component.Requires[1])
	}
	if component.ItemGroups[0].Data != "org.assignment" {
		t.Fatalf("item-group data=%q", component.ItemGroups[0].Data)
	}
	if component.Context[0].Name != "application" || component.Context[0].Kind != standardcomponent.ContextSemantic {
		t.Fatalf("context[0]=%+v", component.Context[0])
	}
	if component.Context[1].Kind != standardcomponent.ContextTime {
		t.Fatalf("context[1]=%+v", component.Context[1])
	}
	fn := component.Functions[0]
	if fn.Capability != "org.assignment.register" || fn.Pattern != "case_workbench.assign" {
		t.Fatalf("function=%+v", fn)
	}
	if len(fn.Validations) != 1 || fn.Validations[0] != "org.assignment.valid_from_before_to" {
		t.Fatalf("validations=%+v", fn.Validations)
	}
}

func TestParseStandardComponentCarriesAnUnknownContextKindForValidation(t *testing.T) {
	// The parser carries the declared word; standardcomponent.ValidateComponent
	// names an unknown kind. Splitting the two keeps a typo out of the accepted
	// vocabulary without silently dropping the declaration.
	src := `component tei.std.login v1.0.0 {
    plugin tei.auth.standard v1.0.0
    kind login
    context clock kind whenever
    item-group principal {
        item principalId type std.identifier required
    }
}`
	component, err := syntax.ParseStandardComponent(src)
	if err != nil {
		t.Fatal(err)
	}
	if component.Context[0].Kind != "whenever" {
		t.Fatalf("context kind=%q", component.Context[0].Kind)
	}
	if len(standardcomponent.ValidateComponent(component)) == 0 {
		t.Fatal("an unknown context kind was accepted by validation")
	}
}

func TestParseStandardBindingWithAliasOf(t *testing.T) {
	src := `bind standard-component tei.std.organization v1.0.0 {
    application case_workbench
    item person.personId -> org.person.person_id
    item principal.subjectId of tei.std.login/subject.subjectId
    item assignment.personId of person.personId
}`
	binding, err := syntax.ParseStandardBinding(src)
	if err != nil {
		t.Fatal(err)
	}
	if len(binding.Items) != 3 {
		t.Fatalf("items=%+v", binding.Items)
	}
	if binding.Items[0].Attribute != "org.person.person_id" || binding.Items[0].Of != "" {
		t.Fatalf("items[0]=%+v", binding.Items[0])
	}
	if binding.Items[1].Of != "tei.std.login/subject.subjectId" || binding.Items[1].Attribute != "" {
		t.Fatalf("items[1]=%+v", binding.Items[1])
	}
	if binding.Items[2].Of != "person.personId" {
		t.Fatalf("items[2]=%+v", binding.Items[2])
	}
}

func TestParseStandardBindingRejectsBothAttributeAndAlias(t *testing.T) {
	const prefix = "bind standard-component tei.std.login v1.0.0 { application case_workbench item principal.subjectId "
	for _, tc := range []struct {
		name, clause, attribute, alias string
		wantErr                        bool
	}{
		{"attribute only", "-> auth.principal.principal_id", "auth.principal.principal_id", "", false},
		{"alias only", "of principal.principalId", "", "principal.principalId", false},
		{"attribute then alias", "-> auth.principal.principal_id of principal.principalId", "", "", true},
		{"alias then attribute", "of principal.principalId -> auth.principal.principal_id", "", "", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			binding, err := syntax.ParseStandardBinding(prefix + tc.clause + " }")
			if tc.wantErr {
				if err == nil {
					t.Fatal("both -> and of were accepted")
				}
				return
			}
			if err != nil {
				t.Fatalf("valid single binding refused: %v", err)
			}
			if len(binding.Items) != 1 || string(binding.Items[0].Attribute) != tc.attribute || binding.Items[0].Of != tc.alias {
				t.Fatalf("binding items=%+v", binding.Items)
			}
		})
	}
}
