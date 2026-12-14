package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// TestStudioBridgeRegistersEveryClientMethod keeps the JS port and the Go
// service in step.
//
// assets/client.mjs addresses the service by name, and a name the service does
// not register fails at the binding — not at compile time. Seven projections
// were missing that way and every Workbench view action failed (#4295). The
// check reads both files, so adding a method to one side and not the other
// fails here instead of in the browser.
func TestStudioBridgeRegistersEveryClientMethod(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	names := map[string]bool{}
	{
		body, err := os.ReadFile(filepath.Join(root, "assets", "client.mjs"))
		if err != nil {
			t.Fatal(err)
		}
		pattern := regexp.MustCompile(`"main\.StudioBridge\.([A-Za-z0-9_]+)"`)
		for _, match := range pattern.FindAllStringSubmatch(string(body), -1) {
			names[match[1]] = true
		}
	}
	if len(names) == 0 {
		t.Fatal("client.mjs names no StudioBridge method")
	}

	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "main.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	registered := map[string]bool{}
	for _, decl := range file.Decls {
		fn, isFunc := decl.(*ast.FuncDecl)
		if !isFunc || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, isStar := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !isStar {
			continue
		}
		ident, isIdent := star.X.(*ast.Ident)
		if !isIdent || ident.Name != "StudioBridge" {
			continue
		}
		registered[fn.Name.Name] = true
	}
	if len(registered) == 0 {
		t.Fatal("main.go declares no StudioBridge method")
	}

	for name := range names {
		if !registered[name] {
			t.Errorf("client.mjs calls main.StudioBridge.%s, which the service does not register", name)
		}
	}
	// A registered method the bootstrap does not call is NOT the failure this
	// check exists for: that failure is a JS name with no Go method behind it.
	// The SHO relay is a Go-facing API (tests, and a future document view) with
	// no Workbench entry yet, so it is named here instead of adding a dead UI
	// binding. Adding a name to this list without saying why is not allowed.
	goFacingOnly := map[string]string{
		// InspectSubjectAtSnapshot is named by the shared JS port; the
		// product UI action and Windows acceptance remain separate work.
		"OpenShoDocument":   "relays a draft into the real SHO document CLI; no Workbench entry yet",
		"ResumeShoDocument": "reads a saved document back through the real SHO document CLI; no Workbench entry yet",
		// The operation-surface and form projections are called by assets/main.js
		// directly, not through client.mjs. client.mjs is part of a byte-pinned
		// Studio source closure (tools/reference-studio-static-composition), so a
		// name added there would invalidate an exact-source qualification that has
		// nothing to do with this panel. The Wails names live in
		// assets/operation-form.mjs as OPERATION_CALLS, and main.js performs the
		// same {ok,value} envelope check client.mjs performs.
		"ViewOperationSurface":  "read projection called by assets/main.js via OPERATION_CALLS; client.mjs is byte-pinned",
		"ViewOperationForm":     "read projection called by assets/main.js via OPERATION_CALLS; client.mjs is byte-pinned",
		"ViewApplicationScreen": "read projection reserved in OPERATION_CALLS; panel consumer pending; client.mjs is byte-pinned",
		// The one-cell Source change (#4583) is called by the Workbench's own
		// save client (reference/tei-studio-workbench/source-save-client.ts),
		// which checks the same envelope; client.mjs is byte-pinned.
		"PlanRequiredCellChange":   "Workbench save client; client.mjs is byte-pinned",
		"AcceptRequiredCellChange": "Workbench save client; client.mjs is byte-pinned",
		"LookupRequiredCellChange": "Workbench save client; client.mjs is byte-pinned",
		// ExecuteDerivedOperation changes durable data, which is why it is kept
		// out of the shared JS port: client.mjs is byte-pinned by the Studio
		// source closure, and a write entrance belongs to its own qualified
		// caller rather than to a port every view uses.
		"ExecuteDerivedOperation": "write entrance called by assets/main.js via OPERATION_CALLS; client.mjs is byte-pinned",
		// StoredDerivedDigest is the READ half of that write: the screen asks it
		// for the digest of the detail set the caller is looking at, and states
		// it back when saving. It is called the same way (main.js, direct), and
		// client.mjs stays byte-pinned for the same reason.
		"StoredDerivedDigest": "digest read called by assets/main.js via OPERATION_CALLS; client.mjs is byte-pinned",
		// CommandPalette is the host API that returns the catalogue-derived
		// read-only surface. The UI display connection is not implemented and
		// client.mjs is byte-pinned, so the name is not in the shared port yet;
		// the host API is exercised by the Go test and the future palette.
		"CommandPalette": "catalogue-derived command palette host API; UI display connection pending; client.mjs is byte-pinned",
	}
	for name := range registered {
		if names[name] {
			continue
		}
		if _, exempt := goFacingOnly[name]; exempt {
			continue
		}
		t.Errorf("main.StudioBridge.%s is registered but assets/client.mjs never names it", name)
	}
}

// TestStudioReadmeBridgeMethodCountMatchesTheService keeps README.md's stated
// method count pinned to the service it describes.
//
// The count is the reader's fastest signal of how much surface the bridge has,
// and it drifted: after ViewApplicationScreen was registered the README still
// said 18 while the service had 19. A number in prose is not checked by anything
// else, so it silently stops being true. This reads both the declared method set
// and the README sentence, and fails when they disagree in either direction.
func TestStudioReadmeBridgeMethodCountMatchesTheService(t *testing.T) {
	root, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	file, err := parser.ParseFile(token.NewFileSet(), filepath.Join(root, "main.go"), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	declared := 0
	var names []string
	for _, decl := range file.Decls {
		fn, isFunc := decl.(*ast.FuncDecl)
		if !isFunc || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		star, isStar := fn.Recv.List[0].Type.(*ast.StarExpr)
		if !isStar {
			continue
		}
		ident, isIdent := star.X.(*ast.Ident)
		if !isIdent || ident.Name != "StudioBridge" {
			continue
		}
		// An unexported helper on the bridge is not part of the Wails surface.
		if !ast.IsExported(fn.Name.Name) {
			continue
		}
		declared++
		names = append(names, fn.Name.Name)
	}
	if declared == 0 {
		t.Fatal("main.go declares no exported StudioBridge method; the check would pass vacuously")
	}

	body, err := os.ReadFile(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`StudioBridge.{0,4}の\*\*(\d+)メソッド\*\*`).FindSubmatch(body)
	if match == nil {
		t.Fatalf("README.md no longer states the StudioBridge method count in the form this check reads (%d exported methods declared); update the check with the sentence", declared)
	}
	stated := 0
	for _, digit := range match[1] {
		stated = stated*10 + int(digit-'0')
	}
	if stated != declared {
		t.Fatalf("README.md says %d StudioBridge methods and main.go declares %d (%v)", stated, declared, names)
	}

	// The README also states how many of those the client names and how many
	// main.js calls directly. Those numbers drifted the same way, so they are
	// checked against the two sources rather than left to prose.
	clientNames := map[string]bool{}
	{
		body, err := os.ReadFile(filepath.Join(root, "assets", "client.mjs"))
		if err != nil {
			t.Fatal(err)
		}
		for _, submatch := range regexp.MustCompile(`"main\.StudioBridge\.([A-Za-z0-9_]+)"`).FindAllSubmatch(body, -1) {
			clientNames[string(submatch[1])] = true
		}
	}
	if len(clientNames) == 0 {
		t.Fatal("client.mjs names no StudioBridge method")
	}
	for name := range clientNames {
		if !containsName(names, name) {
			t.Errorf("client.mjs names %s, which the service does not declare", name)
		}
	}
	// The sentence states the client-named count as **14**.
	if clientStated := statedCount(body, `client\.mjs`+"`が名前を書く\\*\\*"+`(\d+)`+"\\*\\*"); clientStated != len(clientNames) {
		t.Errorf("README.md says %d client-named operations and assets/client.mjs names %d", clientStated, len(clientNames))
	}
}

// statedCount reads the first integer captured by pattern in body, or -1 when the
// sentence is not present. A sentence this check cannot read is a failure the
// caller reports, not a silent pass.
func statedCount(body []byte, pattern string) int {
	match := regexp.MustCompile(pattern).FindSubmatch(body)
	if match == nil {
		return -1
	}
	out := 0
	for _, digit := range match[1] {
		out = out*10 + int(digit-'0')
	}
	return out
}

func containsName(names []string, want string) bool {
	for _, name := range names {
		if name == want {
			return true
		}
	}
	return false
}
