package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"tei/internal/codegen/goemit/goemittest"
	"tei/internal/codegen/workspaceinput"
	"tei/internal/plugin"
	"tei/internal/workspace"
)

func TestSelectedWithinGoThroughRealCLISelfBuild(t *testing.T) {
	if testing.Short() || runtime.GOOS != "linux" || runtime.GOARCH != "amd64" {
		t.Skip("real isolated CLI build with the linux/amd64 test catalog")
	}
	goExe, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("Go toolchain unavailable: %v", err)
	}
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	fixture := filepath.Join(repoRoot, "internal", "semantic", "validationgen", "testdata", "within")
	loaded, err := workspace.Load(fixture)
	if err != nil {
		t.Fatal(err)
	}
	const ruleID, highID = "sales.order_line.quantity_within_limit", "sales.order_line.max_quantity"
	input, err := workspaceinput.PrepareWithin(fixture, loaded, ruleID, "main")
	if err != nil {
		t.Fatal(err)
	}
	ref, original := input.Source()
	if ref.ArtifactPath != "semantic/range.tei.md" {
		t.Fatalf("need the authored range rule source: %+v", ref)
	}
	emitted, manifest, err := input.Generate()
	if err != nil {
		t.Fatal(err)
	}
	if err := input.MatchManifestInput(manifest); err != nil {
		t.Fatal(err)
	}
	if len(emitted.Trace) != 1 || emitted.Trace[0].Element != ruleID ||
		emitted.Trace[0].Attribute != "sales.order_line.quantity" || emitted.Trace[0].WithinHigh != highID {
		t.Fatalf("wrong selected Rule or attribute binding: %+v", emitted.Trace)
	}
	trace := emitted.Trace[0]
	program := goemittest.Files(emitted)
	program[workspaceinput.WithinInputMember] = input.Record()
	manifestBytes, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	program[workspaceinput.WithinManifestMember] = manifestBytes
	program["main.go"] = []byte(fmt.Sprintf(withinCLIProgram, trace.Check))
	if imports, err := goemittest.TEIImports(program); err != nil || len(imports) != 0 {
		t.Fatalf("generated command must use only the standard library: %v, %v", imports, err)
	}
	const reads = "sales.order_line.quantity,sales.order_line.max_quantity"
	want := fmt.Sprintf("source-sha256:%x\ninput-sha256:%s\nmanifest-sha256:%x\n",
		sha256.Sum256(original), manifest.Input, sha256.Sum256(manifestBytes)) +
		"boundary:satisfied::" + reads + "\n" +
		"exact:not-satisfied::" + reads + "\n" +
		"null:satisfied::" + reads + "\n" +
		"missing:undecided:value-not-fetched:" + reads + "\n" +
		"mixed:error:within cannot mix read attempts for sales.order_line.quantity and sales.order_line.max_quantity:" + reads + "\n" +
		"reversed:error:within: low (0) is greater than high (-1); the range specification is wrong:" + reads + "\n"
	verify := func(plan plugin.BuildPlan, locked plugin.LockedBuild, artifact string, actual []byte) {
		if err := input.VerifyBuiltArtifact(repoRoot, plan, locked, actual); err != nil {
			t.Fatalf("verify the CLI-built within artifact: %v", err)
		}
		// The Linux ELF loader ignores trailing bytes. Independently show
		// that the altered image gives the same decisions, then reject its
		// digest before a caller could select it using the original lock.
		changed := append(bytes.Clone(actual), []byte("different image")...)
		path := filepath.Join(filepath.Dir(artifact), "same-answers-different-image")
		if err := os.WriteFile(path, changed, 0700); err != nil {
			t.Fatal(err)
		}
		if result, err := exec.CommandContext(t.Context(), path).CombinedOutput(); err != nil || string(result) != want {
			t.Fatalf("replacement artifact must give the same test answers: %v, %q", err, result)
		}
		if err := input.VerifyBuiltArtifact(repoRoot, plan, locked, changed); err == nil || !strings.Contains(err.Error(), "executable digest differs") {
			t.Fatalf("different image was not refused by digest: %v", err)
		}
		changedLock := locked
		changedLock.Target = "host/linux/arm64"
		if err := input.VerifyBuiltArtifact(repoRoot, plan, changedLock, actual); err == nil || !strings.Contains(err.Error(), "does not match the selected plan") {
			t.Fatalf("wrong target was not refused: %v", err)
		}
		recordPath := filepath.Join(repoRoot, filepath.FromSlash(plan.Recipe.Entrypoint), workspaceinput.WithinInputMember)
		originalRecord := input.Record()
		if err := os.WriteFile(recordPath, append(bytes.Clone(originalRecord), '\n'), 0600); err != nil {
			t.Fatal(err)
		}
		verifyErr := input.VerifyBuiltArtifact(repoRoot, plan, locked, actual)
		if err := os.WriteFile(recordPath, originalRecord, 0600); err != nil {
			t.Fatal(err)
		}
		if verifyErr == nil || !strings.Contains(verifyErr.Error(), "entry package bytes differ") {
			t.Fatalf("changed package with an unchanged executable was not refused: %v", verifyErr)
		}
	}
	got := buildSelectedRuleThroughCLI(t, repoRoot, goExe, emitted, trace.File, program, original, verify)
	if string(got) != want {
		t.Fatalf("CLI-built program:\n%s\nwant:\n%s", got, want)
	}
}

const withinCLIProgram = `package main

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"strings"
)

//go:embed within-input.json
var inputRecord []byte

//go:embed codegen-manifest.json
var generationManifest []byte

func main() {
	fmt.Printf("input-sha256:%%x\n", sha256.Sum256(inputRecord))
	fmt.Printf("manifest-sha256:%%x\n", sha256.Sum256(generationManifest))
	for _, input := range []struct { name, quantity, upper, state, attempt string }{
		{"boundary", "2.5", "2.5", "present", "first"},
		{"exact", "2.5000000000000000001", "2.5", "present", "first"},
		{"null", "0", "", "null", "first"},
		{"missing", "0", "", "not-fetched", "first"},
		{"mixed", "0", "2.5", "present", "second"},
		{"reversed", "0", "-1", "present", "first"},
	} {
		var reads []string
		result, reason, err := %s(func(attribute string) (WithinReading, error) {
			reads = append(reads, attribute)
			state, value, attempt := "present", input.quantity, "first"
			switch attribute {
			case "sales.order_line.quantity":
			case "sales.order_line.max_quantity":
				state, value, attempt = input.state, input.upper, input.attempt
			default:
				return WithinReading{}, fmt.Errorf("unexpected attribute %%s", attribute)
			}
			r := WithinReading{State: state, Attempt: attempt, AttemptKnown: true}
			if state == "present" {
				number, err := ParseDecimal(value)
				if err != nil {
					return WithinReading{}, err
				}
				r.Value = number
			}
			return r, nil
		})
		if err != nil {
			result, reason = "error", err.Error()
		}
		fmt.Printf("%%s:%%s:%%s:%%s\n", input.name, result, reason, strings.Join(reads, ","))
	}
}
`
