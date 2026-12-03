// Command ruleshapegen regenerates internal/ruleshape, the package goemit asks
// whether a positive Validation has the shape it can generate (#2831).
//
// The shape is not written in Go. It is the TEI definition in
// reference/tei-rule-shape/definition: three rules over the built-in presence
// operators. This command loads that Workspace with the real Loader, checks the
// selected implementations against the operators' examples, lowers the rules
// through goemit and writes the result. It is run by go generate in goemit;
// TestRuleShapePackageIsGeneratedFromTheDefinition fails when the committed
// files differ from what it writes.
//
//	go run ./internal/codegen/goemit/internal/ruleshapegen -workspace DIR -out DIR
package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/codegen/workspaceinput"
)

func main() {
	root := flag.String("workspace", "", "the TEI Workspace that defines the rule shape")
	out := flag.String("out", "", "the directory of the generated package")
	pkg := flag.String("package", "ruleshape", "the package clause of the generated files")
	flag.Parse()
	if err := run(*root, *out, *pkg); err != nil {
		fmt.Fprintln(os.Stderr, "ruleshapegen:", err)
		os.Exit(1)
	}
}

func run(root, out, pkg string) error {
	if root == "" || out == "" {
		return fmt.Errorf("-workspace and -out are required")
	}
	files, err := workspaceinput.GeneratePresencePackage(root, pkg)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		return err
	}
	// A rule removed from the definition must not leave its file behind.
	entries, err := os.ReadDir(out)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		if _, kept := files[entry.Name()]; !kept {
			if err := os.Remove(filepath.Join(out, entry.Name())); err != nil {
				return err
			}
		}
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(out, name), content, 0o644); err != nil {
			return err
		}
	}
	return nil
}
