package syntax

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/plugin"
	"tei/internal/standardcomponent"
)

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
			group, err := p.parseItemGroup()
			if err != nil {
				return out, err
			}
			out.ItemGroups = append(out.ItemGroups, group)
		case "context":
			_, _ = p.next()
			nameTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(nameTok, "context requires a name")
			}
			out.Context = append(out.Context, standardcomponent.ContextItem{Name: nameTok.Text})
		case "function":
			_, _ = p.next()
			fn, err := p.parseStandardFunction()
			if err != nil {
				return out, err
			}
			out.Functions = append(out.Functions, fn)
		default:
			return out, p.errAt(t, "expected plugin, kind, item-group, context, function or }")
		}
	}
	if err := p.expectEOF(); err != nil {
		return out, err
	}
	return out, nil
}

func (p *Parser) parseItemGroup() (standardcomponent.ItemGroup, error) {
	out := standardcomponent.ItemGroup{}
	if _, err := p.expectText("item-group"); err != nil {
		return out, err
	}
	nameTok, err := p.expect(TokenIdent)
	if err != nil {
		return out, p.errAt(nameTok, "item-group requires a name")
	}
	out.Name = nameTok.Text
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
		out.Items = append(out.Items, item)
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

func (p *Parser) parseStandardFunction() (standardcomponent.Function, error) {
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
			out.Context = append(out.Context, ctxTok.Text)
		default:
			return out, p.errAt(t, "expected intent, input, output, context or }")
		}
	}
	return out, nil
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
			if _, err := p.expect(TokenArrow); err != nil {
				return out, err
			}
			attrTok, err := p.expect(TokenIdent)
			if err != nil {
				return out, p.errAt(attrTok, "item requires a semantic attribute")
			}
			attribute, err := core.ParseCanonicalID(attrTok.Text)
			if err != nil {
				return out, p.errAt(attrTok, err.Error())
			}
			out.Items = append(out.Items, standardcomponent.ItemBinding{Group: group, Item: item, Attribute: attribute})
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
			out.Context = append(out.Context, standardcomponent.ContextBinding{Name: nameTok.Text, Value: valueTok.Text})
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
