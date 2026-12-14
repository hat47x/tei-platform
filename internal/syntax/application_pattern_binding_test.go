package syntax_test

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/syntax"
)

// The http-api transport binding an interaction command declares (U13 candidate
// A). The route is a quoted string so `{order_id}` braces are not read as blocks.

func parseCommandPatternWithBinding(bind string) (application.Pattern, error) {
	src := `pattern order_entry.accept_order command {
    capability sales.accept_order
    interaction {
        command sales.accept_order {
            input order_id sales.order.order_id
` + bind + `
        }
    }
}`
	return syntax.NewParser(src).ParseApplicationPattern()
}

func TestParseCommandBindingReadsTheTransport(t *testing.T) {
	got, err := parseCommandPatternWithBinding(`            bind http-api {
                route "/orders/{order_id}/accept"
                method post
                body json
                secret database-credential
            }`)
	if err != nil {
		t.Fatalf("parse pattern: %v", err)
	}
	if got.Interaction == nil {
		t.Fatal("interactionが読み取られていません")
	}
	bindings := got.Interaction.Commands[0].Bindings
	if len(bindings) != 1 {
		t.Fatalf("bindings=%#v", bindings)
	}
	binding := bindings[0]
	if binding.Entry != "http-api" {
		t.Fatalf("entry=%q", binding.Entry)
	}
	if binding.Route != "/orders/{order_id}/accept" {
		t.Fatalf("route=%q", binding.Route)
	}
	if binding.Method != "post" {
		t.Fatalf("method=%q", binding.Method)
	}
	if binding.BodyFormat != "json" {
		t.Fatalf("bodyFormat=%q", binding.BodyFormat)
	}
	if binding.SecretRef != "database-credential" {
		t.Fatalf("secretRef=%q", binding.SecretRef)
	}
}

func TestParseCommandBindingRejectsAnUnknownEntry(t *testing.T) {
	_, err := parseCommandPatternWithBinding(`            bind smtp-bridge {
                route "/orders"
                method post
            }`)
	if err == nil {
		t.Fatal("an entry outside the vocabulary was accepted")
	}
	if !strings.Contains(err.Error(), "smtp-bridge") {
		t.Fatalf("error does not name the entry: %v", err)
	}
}

func TestParseCommandBindingRejectsAnEntryWithoutATransport(t *testing.T) {
	// gui-form is in the closed vocabulary but has no transport to declare: a
	// screen is driven from a browser, not by a route.
	_, err := parseCommandPatternWithBinding(`            bind gui-form {
                route "/orders"
                method post
            }`)
	if err == nil {
		t.Fatal("an entry without a transport was accepted")
	}
	if !strings.Contains(err.Error(), "gui-form") {
		t.Fatalf("error does not name the entry: %v", err)
	}
}

func TestParseCommandBindingRejectsDuplicateEntries(t *testing.T) {
	_, err := parseCommandPatternWithBinding(`            bind http-api {
                route "/orders/a"
                method post
            }
            bind http-api {
                route "/orders/b"
                method post
            }`)
	if err == nil {
		t.Fatal("binding the same entry twice was accepted")
	}
	// The parse convention is that an error aborts the document, so nothing is
	// kept. The error names the entry and its position (line 10, the second bind).
	if !strings.Contains(err.Error(), "http-api") {
		t.Fatalf("error does not name the entry: %v", err)
	}
	if !strings.Contains(err.Error(), "bound more than once") {
		t.Fatalf("error does not say the entry was bound twice: %v", err)
	}
}

func TestParseCommandBindingRejectsAnUnknownMethod(t *testing.T) {
	_, err := parseCommandPatternWithBinding(`            bind http-api {
                route "/orders"
                method fetch
            }`)
	if err == nil {
		t.Fatal("a method outside the closed verb set was accepted")
	}
	if !strings.Contains(err.Error(), "fetch") {
		t.Fatalf("error does not name the method: %v", err)
	}
}

func TestParseCommandBindingRejectsAnUnknownBodyFormat(t *testing.T) {
	_, err := parseCommandPatternWithBinding(`            bind http-api {
                route "/orders"
                method post
                body protobuf
            }`)
	if err == nil {
		t.Fatal("a body format outside the closed set was accepted")
	}
	if !strings.Contains(err.Error(), "protobuf") {
		t.Fatalf("error does not name the format: %v", err)
	}
}

func TestParseCommandBindingRequiresARouteAndAMethod(t *testing.T) {
	_, err := parseCommandPatternWithBinding(`            bind http-api {
                body json
            }`)
	if err == nil {
		t.Fatal("a binding without a route and a method was accepted")
	}
	if !strings.Contains(err.Error(), "route") {
		t.Fatalf("error does not name the missing parts: %v", err)
	}
}
