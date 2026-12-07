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
//	go run ./internal/codegen/goemit/internal/ruleshapegen -workspace DIR -out DIR [-manifest FILE]
//
// With -manifest it also writes one JSON file naming every generated file and
// the SHA-256 of its bytes, so a driver such as `tei self-build` has a single
// artifact to cross-check.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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
	manifest := flag.String("manifest", "", "optional JSON file listing the generated files and their digests")
	flag.Parse()
	if err := run(*root, *out, *pkg, *manifest); err != nil {
		fmt.Fprintln(os.Stderr, "ruleshapegen:", err)
		os.Exit(1)
	}
}

// ManifestSchema names the file -manifest writes.
const ManifestSchema = "tei.reference.rule-shape-generation/v0"

func run(root, out, pkg, manifest string) error {
	if root == "" || out == "" {
		return fmt.Errorf("-workspace and -out are required")
	}
	files, err := workspaceinput.GenerateCompletePresencePackage(root, pkg)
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
		// Hand-written tests live beside the generated code. The generator only
		// owns the files it writes, so a `_test.go` is never stale output: it is
		// the evidence that the generated code judges the rule (#4032's
		// "every code is mentioned by a test"). Removing it would make the next
		// `go generate` delete someone's test.
		if strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		if _, kept := files[entry.Name()]; !kept {
			if err := os.Remove(filepath.Join(out, entry.Name())); err != nil {
				return err
			}
		}
	}
	digests := map[string]string{}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(out, name), content, 0o644); err != nil {
			return err
		}
		sum := sha256.Sum256(content)
		digests[name] = "sha256:" + hex.EncodeToString(sum[:])
	}
	if manifest == "" {
		return nil
	}
	body, err := json.MarshalIndent(struct {
		Schema  string            `json:"schema"`
		Package string            `json:"package"`
		Files   map[string]string `json:"files"`
	}{ManifestSchema, pkg, digests}, "", "  ")
	if err != nil {
		return err
	}
	body = append(body, '\n')
	if err := os.WriteFile(manifest, body, 0o644); err != nil {
		return err
	}
	// The report `tei self-build` reads and cross-checks against the disk.
	sum := sha256.Sum256(body)
	report, err := json.Marshal(struct {
		SchemaVersion  string `json:"schemaVersion"`
		ArtifactDigest string `json:"artifactDigest"`
	}{ManifestSchema, "sha256:" + hex.EncodeToString(sum[:])})
	if err != nil {
		return err
	}
	fmt.Println(string(report))
	return nil
}
