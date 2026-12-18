package syntax

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/plugin"
	"tei/internal/standardcomponent"
)

// StandardComponentKey checks the whole declaration, including nested clauses,
// but collects only the identity the loader needs to detect duplicates.
func StandardComponentKey(source string) (string, error) {
	c, err := parseStandardComponent(source, nil)
	if err != nil {
		return "", err
	}
	return "standard-component:" + string(c.ID) + "@" + c.Version, nil
}

// Keep collection on the design side of the parser. The key-only path must
// validate the same tokens without linking the design slices into a runtime.
type componentProjection struct {
	group    func(standardcomponent.ItemGroup)
	context  func(standardcomponent.ContextItem)
	require  func(standardcomponent.ComponentRequirement)
	function func(standardcomponent.Function)
	item     func(standardcomponent.Item)
}

// ParseStandardComponent reads one `component` declaration:
//
//	component tei.std.login v1.0.0 {
//	    plugin tei.auth.standard v1.0.0
//	    kind login
//	    item-group principal {
//	        item principalId type std.identifier multiplicity one required
//	        item displayName type std.text multiplicity optional
//	    }
//	    context application
//	    context database-alias
//	    function auth.login {
//	        intent command
//	        input credential
//	        output session
//	        context application
//	    }
//	}
//
// The declaration is a case- and plugin-neutral contract: it names what the
// component needs and injects, never which column or table fills it.
func ParseStandardComponent(source string) (standardcomponent.Component, error) {
	var items []standardcomponent.Item
	var result standardcomponent.Component
	fields, err := parseStandardComponent(source, &componentProjection{
		item: func(i standardcomponent.Item) { items = append(items, i) },
		group: func(g standardcomponent.ItemGroup) {
			g.Items = items
			items = nil
			result.ItemGroups = append(result.ItemGroups, g)
		},
		context:  func(c standardcomponent.ContextItem) { result.Context = append(result.Context, c) },
		require:  func(r standardcomponent.ComponentRequirement) { result.Requires = append(result.Requires, r) },
		function: func(f standardcomponent.Function) { result.Functions = append(result.Functions, f) },
	})
	fields.ItemGroups, fields.Context, fields.Requires, fields.Functions = result.ItemGroups, result.Context, result.Requires, result.Functions
	return fields, err
}

func parseStandardComponent(source string, collect *componentProjection) (standardcomponent.Component, error) {
	p := NewParser(source)
	out := standardcomponent.Component{}
	if _, err := p.expectText("component"); err != nil {
		return out, err
	}
	idTok, err := p.expect(TokenIdent)
	if err != nil {
		return out, p.errAt(idTok, "component requires an identity")
	}
	id, err := core.ParseCanonicalID(idTok.Text)
	if err != nil {
		return out, p.errAt(idTok, err.Error())
	}
	out.ID = id
	version, err := p.parseDeclaredVersion("component version")
	if err != nil {
		return out, err
	}
	out.Version = version
	if _, err := p.expect(TokenLBrace); err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for {
		t, err := p.peek()
		if err != nil {
			return out, err
		}
		if t.Kind == TokenRBrace {
			_, _ = p.next()
			break
		}
		switch t.Text {
		case "plugin":
			if seen["plugin"] {
				return out, p.errAt(t, "duplicate plugin clause")
			}
			seen["plugin"] = true
			_, _ = p.next()
			pluginTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(pluginTok, "plugin requires an identity")
			}
			pluginID, err := core.ParseCanonicalID(pluginTok.Text)
			if err != nil {
				return out, p.errAt(pluginTok, err.Error())
			}
			out.Plugin = pluginID
			pluginVersion, err := p.parseDeclaredVersion("plugin version")
			if err != nil {
				return out, err
			}
			out.PluginVersion = pluginVersion
		case "kind":
			if seen["kind"] {
				return out, p.errAt(t, "duplicate kind clause")
			}
			seen["kind"] = true
			_, _ = p.next()
			kindTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(kindTok, "kind requires a value")
			}
			out.Kind = kindTok.Text
		case "item-group":
			group, err := p.parseItemGroup(collect)
			if err != nil {
				return out, err
			}
			if collect != nil {
				collect.group(group)
			}
		case "context":
			_, _ = p.next()
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(nameTok, "context requires a name")
			}
			ctx := standardcomponent.ContextItem{Name: nameTok.Text}
			if t, err := p.peek(); err == nil && t.Text == "kind" {
				_, _ = p.next()
				kindTok, err := p.expect(TokenIdent)
				if err != nil {
					return out, p.errAt(kindTok, "context kind requires a value")
				}
				ctx.Kind = kindTok.Text
			}
			if collect != nil {
				collect.context(ctx)
			}
		case "requires":
			_, _ = p.next()
			componentTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(componentTok, "requires requires a component identity")
			}
			component, err := core.ParseCanonicalID(componentTok.Text)
			if err != nil {
				return out, p.errAt(componentTok, err.Error())
			}
			requirement := standardcomponent.ComponentRequirement{Component: component}
			if t, err := p.peek(); err == nil && t.Kind == TokenIdent && strings.HasPrefix(t.Text, "v") {
				version, err := p.parseDeclaredVersion("required component version")
				if err != nil {
					return out, err
				}
				requirement.Version = version
			}
			if t, err := p.peek(); err == nil && t.Text == "optional" {
				_, _ = p.next()
				requirement.Optional = true
			}
			if collect != nil {
				collect.require(requirement)
			}
		case "function":
			_, _ = p.next()
			fn, err := p.parseStandardFunction(collect != nil)
			if err != nil {
				return out, err
			}
			if collect != nil {
				collect.function(fn)
			}
		default:
			return out, p.errAt(t, "expected plugin, kind, requires, item-group, context, function or }")
		}
	}
	if err := p.expectEOF(); err != nil {
		return out, err
	}
	return out, nil
}

func (p *Parser) parseItemGroup(collect *componentProjection) (standardcomponent.ItemGroup, error) {
	out := standardcomponent.ItemGroup{}
	if _, err := p.expectText("item-group"); err != nil {
		return out, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return out, p.errAt(nameTok, "item-group requires a name")
	}
	out.Name = nameTok.Text
	if t, err := p.peek(); err == nil && t.Text == "data" {
		_, _ = p.next()
		dataTok, err := p.expect(TokenIdent)
		if err != nil {
			return out, p.errAt(dataTok, "item-group data requires a semantic Data identity")
		}
		data, err := core.ParseCanonicalID(dataTok.Text)
		if err != nil {
			return out, p.errAt(dataTok, err.Error())
		}
		out.Data = data
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return out, err
	}
	for {
		t, err := p.peek()
		if err != nil {
			return out, err
		}
		if t.Kind == TokenRBrace {
			_, _ = p.next()
			break
		}
		if t.Text != "item" {
			return out, p.errAt(t, "expected item or }")
		}
		item, err := p.parseItem()
		if err != nil {
			return out, err
		}
		if collect != nil {
			collect.item(item)
		}
	}
	return out, nil
}

func (p *Parser) parseItem() (standardcomponent.Item, error) {
	out := standardcomponent.Item{Multiplicity: standardcomponent.MultiplicityOne}
	_, _ = p.next() // item
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return out, p.errAt(nameTok, "item requires a name")
	}
	out.Name = nameTok.Text
	seen := map[string]bool{}
	for {
		t, err := p.peek()
		if err != nil {
			return out, err
		}
		if t.Kind == TokenRBrace || t.Kind == TokenEOF || t.Text == "item" {
			break
		}
		switch t.Text {
		case "type":
			if seen["type"] {
				return out, p.errAt(t, "duplicate type clause")
			}
			seen["type"] = true
			_, _ = p.next()
			typeTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(typeTok, "type requires a semantic type")
			}
			typ, err := core.ParseCanonicalID(typeTok.Text)
			if err != nil {
				return out, p.errAt(typeTok, err.Error())
			}
			out.Type = typ
		case "role":
			if seen["role"] {
				return out, p.errAt(t, "duplicate role clause")
			}
			seen["role"] = true
			_, _ = p.next()
			roleTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(roleTok, "role requires a value")
			}
			out.Role = roleTok.Text
		case "multiplicity":
			if seen["multiplicity"] {
				return out, p.errAt(t, "duplicate multiplicity clause")
			}
			seen["multiplicity"] = true
			_, _ = p.next()
			multTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(multTok, "multiplicity requires one|optional|list")
			}
			out.Multiplicity = standardcomponent.Multiplicity(multTok.Text)
		case "required":
			if seen["presence"] {
				return out, p.errAt(t, "duplicate presence clause")
			}
			seen["presence"] = true
			_, _ = p.next()
			out.Required = true
		case "optional":
			if seen["presence"] {
				return out, p.errAt(t, "duplicate presence clause")
			}
			seen["presence"] = true
			_, _ = p.next()
			out.Required = false
		default:
			return out, p.errAt(t, "expected type, role, multiplicity, required, optional, item or }")
		}
	}
	return out, nil
}

func (p *Parser) parseStandardFunction(collect bool) (standardcomponent.Function, error) {
	out := standardcomponent.Function{}
	idTok, err := p.expect(TokenIdent)
	if err != nil {
		return out, p.errAt(idTok, "function requires an identity")
	}
	id, err := core.ParseCanonicalID(idTok.Text)
	if err != nil {
		return out, p.errAt(idTok, err.Error())
	}
	out.ID = id
	if _, err := p.expect(TokenLBrace); err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for {
		t, err := p.peek()
		if err != nil {
			return out, err
		}
		if t.Kind == TokenRBrace {
			_, _ = p.next()
			break
		}
		switch t.Text {
		case "intent":
			if seen["intent"] {
				return out, p.errAt(t, "duplicate intent clause")
			}
			seen["intent"] = true
			_, _ = p.next()
			intentTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(intentTok, "intent requires a value")
			}
			out.Intent = intentTok.Text
		case "input":
			if seen["input"] {
				return out, p.errAt(t, "duplicate input clause")
			}
			seen["input"] = true
			_, _ = p.next()
			groupTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(groupTok, "input requires an item-group name")
			}
			out.Input = groupTok.Text
		case "output":
			if seen["output"] {
				return out, p.errAt(t, "duplicate output clause")
			}
			seen["output"] = true
			_, _ = p.next()
			groupTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(groupTok, "output requires an item-group name")
			}
			out.Output = groupTok.Text
		case "context":
			_, _ = p.next()
			ctxTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(ctxTok, "context requires a name")
			}
			if collect {
				out.Context = append(out.Context, ctxTok.Text)
			}
		case "capability":
			if seen["capability"] {
				return out, p.errAt(t, "duplicate capability clause")
			}
			seen["capability"] = true
			_, _ = p.next()
			refTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(refTok, "capability requires a semantic capability identity")
			}
			ref, err := core.ParseCanonicalID(refTok.Text)
			if err != nil {
				return out, p.errAt(refTok, err.Error())
			}
			out.Capability = ref
		case "pattern":
			if seen["pattern"] {
				return out, p.errAt(t, "duplicate pattern clause")
			}
			seen["pattern"] = true
			_, _ = p.next()
			refTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(refTok, "pattern requires an Application Pattern identity")
			}
			ref, err := core.ParseCanonicalID(refTok.Text)
			if err != nil {
				return out, p.errAt(refTok, err.Error())
			}
			out.Pattern = ref
		case "validation":
			_, _ = p.next()
			refTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(refTok, "validation requires a semantic validation identity")
			}
			ref, err := core.ParseCanonicalID(refTok.Text)
			if err != nil {
				return out, p.errAt(refTok, err.Error())
			}
			if collect {
				out.Validations = append(out.Validations, ref)
			}
		default:
			return out, p.errAt(t, "expected intent, input, output, context, capability, pattern, validation or }")
		}
	}
	return out, nil
}

// StandardBindingKey observes the same grammar, including the optional version.
func StandardBindingKey(source string) (string, error) {
	b, err := parseStandardBinding(source, nil)
	if err != nil {
		return "", err
	}
	return "standard-binding:" + string(b.Application) + "@" + string(b.Component) + "@" + b.Version, nil
}

type bindingProjection struct {
	item    func(standardcomponent.ItemBinding)
	context func(standardcomponent.ContextBinding)
}

// ParseStandardBinding reads one application binding:
//
//	bind standard-component tei.std.login v1.0.0 {
//	    application case_workbench
//	    item principal.principalId -> auth.principal.principal_id
//	    context database-alias "main"
//	    context clock "clock.utc"
//	}
func ParseStandardBinding(source string) (standardcomponent.Binding, error) {
	var result standardcomponent.Binding
	fields, err := parseStandardBinding(source, &bindingProjection{
		item:    func(i standardcomponent.ItemBinding) { result.Items = append(result.Items, i) },
		context: func(c standardcomponent.ContextBinding) { result.Context = append(result.Context, c) },
	})
	fields.Items, fields.Context = result.Items, result.Context
	return fields, err
}
func parseStandardBinding(source string, collect *bindingProjection) (standardcomponent.Binding, error) {
	p := NewParser(source)
	out := standardcomponent.Binding{}
	if _, err := p.expectText("bind"); err != nil {
		return out, err
	}
	if _, err := p.expectText("standard-component"); err != nil {
		return out, err
	}
	componentTok, err := p.expect(TokenIdent)
	if err != nil {
		return out, p.errAt(componentTok, "bind requires a component identity")
	}
	component, err := core.ParseCanonicalID(componentTok.Text)
	if err != nil {
		return out, p.errAt(componentTok, err.Error())
	}
	out.Component = component
	t, err := p.peek()
	if err != nil {
		return out, err
	}
	// An omitted binding version is resolved only against a single catalogue version.
	if t.Kind != TokenLBrace {
		version, err := p.parseDeclaredVersion("component version")
		if err != nil {
			return out, err
		}
		out.Version = version
	}
	if _, err := p.expect(TokenLBrace); err != nil {
		return out, err
	}
	seen := map[string]bool{}
	for {
		t, err := p.peek()
		if err != nil {
			return out, err
		}
		if t.Kind == TokenRBrace {
			_, _ = p.next()
			break
		}
		switch t.Text {
		case "application":
			if seen["application"] {
				return out, p.errAt(t, "duplicate application clause")
			}
			seen["application"] = true
			_, _ = p.next()
			appTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(appTok, "application requires an identity")
			}
			app, err := core.ParseCanonicalID(appTok.Text)
			if err != nil {
				return out, p.errAt(appTok, err.Error())
			}
			out.Application = app
		case "item":
			_, _ = p.next()
			refTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(refTok, "item requires <group>.<item>")
			}
			group, item, ok := strings.Cut(refTok.Text, ".")
			if !ok || group == "" || item == "" {
				return out, p.errAt(refTok, "item must be <group>.<item>")
			}
			t, err := p.peek()
			if err != nil {
				return out, err
			}
			if t.Text == "of" {
				_, _ = p.next()
				aliasTok, err := p.expect(TokenIdent)
				if err != nil {
					return out, p.errAt(aliasTok, "item of requires <group>.<item> or <component>/<group>.<item>")
				}
				if collect != nil {
					collect.item(standardcomponent.ItemBinding{Group: group, Item: item, Of: aliasTok.Text})
				}
				continue
			}
			if _, err := p.expect(TokenArrow); err != nil {
				return out, err
			}
			attrTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(attrTok, "item requires a semantic attribute or of <alias>")
			}
			attribute, err := core.ParseCanonicalID(attrTok.Text)
			if err != nil {
				return out, p.errAt(attrTok, err.Error())
			}
			if collect != nil {
				collect.item(standardcomponent.ItemBinding{Group: group, Item: item, Attribute: attribute})
			}
		case "context":
			_, _ = p.next()
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(nameTok, "context requires a name")
			}
			valueTok, err := p.expect(TokenString)
			if err != nil {
				return out, p.errAt(valueTok, "context requires a quoted value")
			}
			if collect != nil {
				collect.context(standardcomponent.ContextBinding{Name: nameTok.Text, Value: valueTok.Text})
			}
		default:
			return out, p.errAt(t, "expected application, item, context or }")
		}
	}
	if err := p.expectEOF(); err != nil {
		return out, err
	}
	return out, nil
}

func (p *Parser) parseDeclaredVersion(clause string) (string, error) {
	tok, err := p.expect(TokenIdent)
	if err != nil {
		return "", p.errAt(tok, clause+" requires v<major>.<minor>.<patch>")
	}
	raw := strings.TrimPrefix(tok.Text, "v")
	if raw == tok.Text {
		return "", p.errAt(tok, clause+" must start with v")
	}
	if _, err := plugin.ParseVersion(raw); err != nil {
		return "", p.errAt(tok, fmt.Sprintf("%s: %v", clause, err))
	}
	return raw, nil
}
