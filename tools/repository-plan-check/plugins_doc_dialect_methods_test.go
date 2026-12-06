package plancheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// docs/plugins.md states which methods a database dialect adapter must provide.
// A reader who implements only the ones the document names would not satisfy the
// Dialect interface, and the code would not compile — so the document has to
// name every method, and this test reads the interface to check that it does.
//
// Measured on 2026-12-06: the document named six methods
// (PlaceholderStyle, PhysicalType, Select, Insert, Update, Delete) while the
// interface required thirteen. The seven it omitted (Name, BeginTransaction,
// IsUniqueViolation, IsForeignKeyViolation, IsNullViolation, IsCheckViolation
// and CanStore) are exactly the ones an implementer would be missing.
func TestThePluginDocumentNamesEveryDialectMethod(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "docs", "plugins.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(doc)

	source, err := os.ReadFile(filepath.Join("..", "..", "internal", "database", "sqlgen", "dialect.go"))
	if err != nil {
		t.Fatal(err)
	}

	methods := dialectMethods(string(source))
	if len(methods) == 0 {
		t.Fatal("no Dialect methods were read from dialect.go; the check would be vacuous")
	}
	if len(methods) < 10 {
		t.Fatalf("only %d Dialect methods were read (%v); the parse is stale, so this check proves nothing", len(methods), methods)
	}

	for _, method := range methods {
		if !strings.Contains(text, method) {
			t.Errorf("the plugin document does not name the required dialect method %q, so an implementer following it cannot satisfy Dialect", method)
		}
	}
}

// dialectMethods returns the method names the Dialect interface requires,
// following its two embedded interfaces. It reads the declarations as text
// because the interface is the authority and no generated list exists.
func dialectMethods(source string) []string {
	interfaces := map[string][]string{}
	embeds := map[string][]string{}

	for _, name := range []string{"Dialect", "TypeMapper", "SQLBuilder"} {
		body, ok := interfaceBody(source, name)
		if !ok {
			continue
		}
		for _, line := range strings.Split(body, "\n") {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" || strings.HasPrefix(trimmed, "//") {
				continue
			}
			if open := strings.Index(trimmed, "("); open > 0 {
				interfaces[name] = append(interfaces[name], trimmed[:open])
				continue
			}
			// A bare identifier on its own line is an embedded interface.
			fields := strings.Fields(trimmed)
			if len(fields) == 1 && fields[0] != "" && fields[0][0] >= 'A' && fields[0][0] <= 'Z' {
				embeds[name] = append(embeds[name], fields[0])
			}
		}
	}

	var out []string
	var walk func(string)
	walk = func(name string) {
		out = append(out, interfaces[name]...)
		for _, embedded := range embeds[name] {
			walk(embedded)
		}
	}
	walk("Dialect")
	return out
}

// interfaceBody returns the text between the braces of `type <name> interface {`.
func interfaceBody(source, name string) (string, bool) {
	header := "type " + name + " interface {"
	start := strings.Index(source, header)
	if start < 0 {
		return "", false
	}
	start += len(header)
	depth := 1
	for i := start; i < len(source); i++ {
		switch source[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return source[start:i], true
			}
		}
	}
	return "", false
}
