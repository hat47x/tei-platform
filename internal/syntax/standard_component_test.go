package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/standardcomponent"
	"tei/internal/syntax"
)

func TestParseStandardComponent(t *testing.T) {
	src := `component tei.std.login v1.0.0 {
    plugin tei.auth.standard v1.0.0
    kind login
    item-group principal {
        item principalId type std.identifier multiplicity one required
        item displayName type std.text multiplicity optional
    }
    item-group credential {
        item principalId type std.identifier required
        item secret type std.text role credential-secret required
    }
    context application
    context database-alias
    function auth.login {
        intent command
        input credential
        output principal
        context application
        context database-alias
    }
}`
	component, err := syntax.NewParser(src).ParseStandardComponent()
	if err != nil {
		t.Fatal(err)
	}
	if component.ID != "tei.std.login" || component.Version != "1.0.0" ||
		component.Plugin != "tei.auth.standard" || component.PluginVersion != "1.0.0" ||
		component.Kind != "login" {
		t.Fatalf("identity=%+v", component)
	}
	if len(component.ItemGroups) != 2 || len(component.Context) != 2 || len(component.Functions) != 1 {
		t.Fatalf("component=%+v", component)
	}
	if component.ItemGroups[0].Items[0].Multiplicity != standardcomponent.MultiplicityOne ||
		!component.ItemGroups[0].Items[0].Required ||
		component.ItemGroups[0].Items[1].Multiplicity != standardcomponent.MultiplicityOptional ||
		component.ItemGroups[0].Items[1].Required {
		t.Fatalf("principal items=%+v", component.ItemGroups[0].Items)
	}
	if component.ItemGroups[1].Items[1].Role != "credential-secret" {
		t.Fatalf("credential role=%+v", component.ItemGroups[1].Items[1])
	}
	fn := component.Functions[0]
	if fn.ID != "auth.login" || fn.Intent != "command" || fn.Input != "credential" || fn.Output != "principal" {
		t.Fatalf("function=%+v", fn)
	}
	if len(fn.Context) != 2 || fn.Context[1] != "database-alias" {
		t.Fatalf("function context=%+v", fn.Context)
	}
}

func TestParseStandardComponentRejectsAMissingVersionPrefix(t *testing.T) {
	if _, err := syntax.NewParser(`component tei.std.login 1.0.0 {
    plugin tei.auth.standard v1.0.0
    kind login
    item-group principal { item principalId type std.identifier }
}`).ParseStandardComponent(); err == nil {
		t.Fatal("a version without v was accepted")
	}
}

func TestParseStandardComponentRejectsAnUnknownClause(t *testing.T) {
	if _, err := syntax.NewParser(`component tei.std.login v1.0.0 {
    plugin tei.auth.standard v1.0.0
    kind login
    item-group principal { item principalId type std.identifier }
    unknown-clause x
}`).ParseStandardComponent(); err == nil {
		t.Fatal("an unknown clause was accepted")
	}
}

func TestParseStandardBinding(t *testing.T) {
	src := `bind standard-component tei.std.login v1.0.0 {
    application case_workbench
    item principal.principalId -> auth.principal.principal_id
    item credential.secret -> auth.credential.secret
    context database-alias "main"
    context clock "clock.utc"
}`
	binding, err := syntax.NewParser(src).ParseStandardBinding()
	if err != nil {
		t.Fatal(err)
	}
	if binding.Application != "case_workbench" || binding.Component != "tei.std.login" || binding.Version != "1.0.0" {
		t.Fatalf("binding=%+v", binding)
	}
	if len(binding.Items) != 2 || binding.Items[0].Group != "principal" || binding.Items[0].Item != "principalId" ||
		binding.Items[0].Attribute != "auth.principal.principal_id" {
		t.Fatalf("items=%+v", binding.Items)
	}
	if len(binding.Context) != 2 || binding.Context[0].Name != "database-alias" || binding.Context[0].Value != "main" {
		t.Fatalf("context=%+v", binding.Context)
	}
}

func TestParseStandardBindingRejectsAnUnquotedContextValue(t *testing.T) {
	if _, err := syntax.NewParser(`bind standard-component tei.std.login v1.0.0 {
    application case_workbench
    item principal.principalId -> auth.principal.principal_id
    context database-alias main
}`).ParseStandardBinding(); err == nil {
		t.Fatal("an unquoted context value was accepted")
	}
}

func TestStandardComponentRejectsRepeatedSingletonClauses(t *testing.T) {
	for _, tc := range []struct {
		name, body, want string
	}{
		{"same plugin", "plugin tei.auth.standard v1.0.0 plugin tei.auth.standard v1.0.0", "plugin"},
		{"different plugin", "plugin tei.auth.standard v1.0.0 plugin tei.other v2.0.0", "plugin"},
		{"kind", "kind login kind job", "kind"},
		{"type", "item-group principal { item id type std.identifier type std.text }", "type"},
		{"role", "item-group principal { item id role key role credential-secret }", "role"},
		{"multiplicity", "item-group principal { item id multiplicity one multiplicity optional }", "multiplicity"},
		{"required repeated", "item-group principal { item id required required }", "presence"},
		{"required then optional", "item-group principal { item id required optional }", "presence"},
		{"optional then required", "item-group principal { item id optional required }", "presence"},
		{"optional repeated", "item-group principal { item id optional optional }", "presence"},
		{"intent", "function auth.login { intent command intent query }", "intent"},
		{"input", "function auth.login { input credential input principal }", "input"},
		{"output", "function auth.login { output principal output session }", "output"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "component tei.std.login v1.0.0 { " + tc.body + " }"
			_, err := syntax.NewParser(src).ParseStandardComponent()
			if err == nil || !strings.Contains(err.Error(), "duplicate "+tc.want+" clause") {
				t.Fatalf("expected duplicate %s clause, got %v", tc.want, err)
			}
		})
	}
}

func TestStandardBindingRejectsRepeatedApplication(t *testing.T) {
	for _, application := range []string{"portal", "back_office"} {
		t.Run(application, func(t *testing.T) {
			src := "bind standard-component tei.std.login v1.0.0 { application portal application " + application + " }"
			_, err := syntax.NewParser(src).ParseStandardBinding()
			if err == nil || !strings.Contains(err.Error(), "duplicate application clause") {
				t.Fatalf("expected duplicate application clause, got %v", err)
			}
		})
	}
}

func TestParseStandardBindingAllowsAnOmittedVersion(t *testing.T) {
	binding, err := syntax.NewParser(`bind standard-component tei.std.login {
    application portal
    item principal.principalId -> auth.principal.principal_id
}`).ParseStandardBinding()
	if err != nil || binding.Version != "" || binding.Application != "portal" || len(binding.Items) != 1 {
		t.Fatalf("unversioned binding = %+v, err=%v", binding, err)
	}
	if _, err := syntax.NewParser(`bind standard-component tei.std.login v1.0 {
    application portal
}`).ParseStandardBinding(); err == nil {
		t.Fatal("a malformed explicit version was accepted")
	}
}
