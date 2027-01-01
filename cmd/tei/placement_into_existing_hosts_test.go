package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// A generation can be placed beside an existing Java or .NET application, and
// the application keeps building and behaving as before. The product has no
// Java or .NET Target: what can be placed into such a Host today is the C
// bundle (`-target c -place`), whose `.c`/`.h` members the Host's own build
// ignores until the Host chooses to call them. These tests therefore prove
// additive placement into a Host with a real build, not Java/.NET code
// generation.
//
// The expected behaviour of the Host is written here before either path runs:
// the Java program prints one fixed line and the .NET program prints one fixed
// line. A placement that changed the Host, or that broke its build, would fail
// here.

// compileJavaHost builds the Host's own Java sources and returns the class
// directory together with the path of the java launcher.
func compileJavaHost(t *testing.T, host string) (classes, java string) {
	t.Helper()
	javac, javaPath, ok := findJavacAndJava(t)
	if !ok {
		t.Skip("javac/java is not available: existing-Java-Host placement not run")
	}
	classes = filepath.Join(host, "classes")
	sources, err := filepath.Glob(filepath.Join(host, "src", "legacy", "*.java"))
	if err != nil || len(sources) == 0 {
		t.Fatalf("the Host has no Java sources: %v", err)
	}
	args := append([]string{"-encoding", "UTF-8", "-d", classes}, sources...)
	build := exec.Command(javac, args...)
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the Java Host did not compile: %v\n%s", err, output)
	}
	return classes, javaPath
}

// findJavacAndJava locates a working JDK.
func findJavacAndJava(t *testing.T) (javac, java string, ok bool) {
	t.Helper()
	javac, err := exec.LookPath("javac")
	if err != nil {
		return "", "", false
	}
	java, err = exec.LookPath("java")
	if err != nil {
		java, err = exec.LookPath("java.exe")
		if err != nil {
			return "", "", false
		}
	}
	if out, err := exec.Command(javac, "-version").CombinedOutput(); err != nil {
		t.Logf("javac -version failed (%v): %s", err, strings.TrimSpace(string(out)))
		return "", "", false
	}
	return javac, java, true
}

// runJavaHost runs the Host's own entry point and returns its output.
func runJavaHost(t *testing.T, java, classes string) string {
	t.Helper()
	command := exec.Command(java, "-cp", classes, "legacy.Main")
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("the Java Host did not run: %v\n%s", err, output)
	}
	return string(output)
}

// requireHostFilesEqual compares the Host's own files with the bytes captured
// before the placement.
func requireHostFilesEqual(t *testing.T, host string, before map[string]string) {
	t.Helper()
	for path, want := range before {
		raw, err := os.ReadFile(filepath.Join(host, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("read the Host's %s: %v", path, err)
		}
		if string(raw) != want {
			t.Fatalf("the placement changed the Host's own file %s", path)
		}
	}
}

// hostFiles reads the Host's own files so a step can prove it did not rewrite
// them.
func hostFiles(t *testing.T, host string, paths []string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, path := range paths {
		raw, err := os.ReadFile(filepath.Join(host, filepath.FromSlash(path)))
		if err != nil {
			t.Fatalf("read the Host's %s: %v", path, err)
		}
		out[path] = string(raw)
	}
	return out
}

// placeCGeneration places one C generation into the Host and requires the
// Host-aware placement result.
func placeCGeneration(t *testing.T, workspace, host string) targetEnvelope {
	t.Helper()
	code, envelope := runTarget(t,
		"-workspace", workspace, "-out", host,
		"-target", "c", "-place", "-no-checkout",
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the placement failed: code=%d error=%+v", code, envelope.Error)
	}
	if envelope.Result.Placement == nil || !envelope.Result.Placement.HostAware {
		t.Fatalf("the placement does not report the Host: %+v", envelope.Result.Placement)
	}
	return envelope
}

// compileBundle compiles the placed C bundle with the Host machine's compiler
// when there is one. A machine without a compiler is reported as not compiled;
// it is not reported as a success.
func compileBundle(t *testing.T, host string) {
	t.Helper()
	var command *exec.Cmd
	native := false
	gcc, err := exec.LookPath("gcc")
	switch {
	case err == nil:
		native = true
		command = exec.Command(gcc, "-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror",
			"-pedantic", "-c", "tei_rules.c", "-o", "tei_rules.o")
		command.Dir = host
	case runtime.GOOS == "windows":
		wsl, lookErr := exec.LookPath("wsl.exe")
		if lookErr != nil {
			t.Log("no C compiler is available; the placed bundle was not compiled by this test")
			return
		}
		command = exec.Command(wsl, "--cd", host, "-e", "gcc", "-std=c99", "-ffreestanding",
			"-Wall", "-Wextra", "-Werror", "-pedantic", "-c", "tei_rules.c", "-o", "tei_rules.o")
	default:
		cc, lookErr := exec.LookPath("cc")
		if lookErr != nil {
			t.Log("no C compiler is available; the placed bundle was not compiled by this test")
			return
		}
		native = true
		command = exec.Command(cc, "-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror",
			"-pedantic", "-c", "tei_rules.c", "-o", "tei_rules.o")
		command.Dir = host
	}
	if output, err := command.CombinedOutput(); err != nil {
		// A native compiler that rejects the bundle is a failure of this test.
		// The WSL path on Windows is a convenience: its absence or breakage
		// means "not compiled", never "compiled successfully".
		if !native {
			t.Logf("the Windows WSL C compiler did not compile the bundle, so it was not compiled: %v\n%s", err, output)
			return
		}
		t.Fatalf("the placed C bundle did not compile: %v\n%s", err, output)
	}
}

// TestPlacementIntoAnExistingJavaHostKeepsItsBuild places a C generation beside
// an existing Java application, keeps its build and its behaviour, and places
// the staged change again without touching the application.
func TestPlacementIntoAnExistingJavaHostKeepsItsBuild(t *testing.T) {
	workspace := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspace)
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "the Java Host's readme\n")
	writeHostFile(t, host, "src/legacy/Order.java", `package legacy;

public final class Order {
    public final long quantity;

    public Order(long quantity) {
        this.quantity = quantity;
    }
}
`)
	writeHostFile(t, host, "src/legacy/Main.java", `package legacy;

public final class Main {
    public static void main(String[] args) {
        Order order = new Order(4);
        // The Host's own rule: a positive quantity is accepted.
        System.out.println("java-line " + (order.quantity > 0 ? "accepted" : "refused"));
    }
}
`)
	javaFiles := []string{"src/legacy/Order.java", "src/legacy/Main.java"}
	before := hostFiles(t, host, append(javaFiles, "README.md"))
	classes, java := compileJavaHost(t, host)
	const wantLine = "java-line accepted"
	if output := strings.TrimSpace(runJavaHost(t, java, classes)); output != wantLine {
		t.Fatalf("the Java Host answered %q, want %q", output, wantLine)
	}

	envelope := placeCGeneration(t, workspace, host)
	for _, name := range []string{"tei_rules.c", "tei_rules.h", "codegen-manifest.json", "input-record.json"} {
		if _, err := os.Stat(filepath.Join(host, name)); err != nil {
			t.Fatalf("the placement wrote no %s: %v", name, err)
		}
	}
	members := envelope.Result.Files
	if len(members) == 0 {
		t.Fatal("the placement names no member")
	}
	firstBundle := hostFiles(t, host, []string{"tei_rules.c", "tei_rules.h"})
	compileBundle(t, host)

	// The Host keeps its own sources, its build and its behaviour.
	requireHostFilesEqual(t, host, before)
	classes, java = compileJavaHost(t, host)
	if output := strings.TrimSpace(runJavaHost(t, java, classes)); output != wantLine {
		t.Fatalf("the Java Host answered %q after the placement, want %q", output, wantLine)
	}

	// A staged business change in the Workspace changes the placed bundle
	// while the Host's own files stay as they were.
	validationPath := filepath.Join(workspace, "semantic", "sales", "validation.tei")
	original, err := os.ReadFile(validationPath)
	if err != nil {
		t.Fatal(err)
	}
	added := string(original) + `
validation sales.order_line.unit_price_positive positive {
    attribute sales.order_line.unit_price
}
`
	if err := os.WriteFile(validationPath, []byte(added), 0o644); err != nil {
		t.Fatal(err)
	}
	placeCGeneration(t, workspace, host)
	requireHostFilesEqual(t, host, before)
	classes, java = compileJavaHost(t, host)
	if output := strings.TrimSpace(runJavaHost(t, java, classes)); output != wantLine {
		t.Fatalf("the Java Host answered %q after the staged change, want %q", output, wantLine)
	}
	secondBundle := hostFiles(t, host, []string{"tei_rules.c", "tei_rules.h"})
	if !bytes.Equal([]byte(secondBundle["tei_rules.c"]), []byte(firstBundle["tei_rules.c"])) {
		// The staged Rule is a new check: the bundle is expected to change.
		t.Log("the staged Rule changed the placed C bundle, as expected")
	} else {
		t.Fatal("the staged Rule did not change the placed C bundle")
	}
	compileBundle(t, host)
}

// TestPlacementIntoAnExistingDotnetHostKeepsItsBuild is the .NET counterpart:
// an existing console application keeps its project, its build and its output,
// and the C bundle is placed beside it.
func TestPlacementIntoAnExistingDotnetHostKeepsItsBuild(t *testing.T) {
	dotnet, err := exec.LookPath("dotnet")
	if err != nil {
		t.Skip("dotnet is not available: existing-.NET-Host placement not run")
	}
	workspace := t.TempDir()
	copyTreeForDestination(t, filepath.Join("..", "..", "reference", "workspace"), workspace)
	host := t.TempDir()
	writeHostFile(t, host, "README.md", "the .NET Host's readme\n")
	writeHostFile(t, host, "Host.csproj", `<Project Sdk="Microsoft.NET.Sdk">
  <PropertyGroup>
    <OutputType>Exe</OutputType>
    <TargetFramework>net8.0</TargetFramework>
    <Nullable>disable</Nullable>
    <ImplicitUsings>disable</ImplicitUsings>
  </PropertyGroup>
</Project>
`)
	writeHostFile(t, host, "Program.cs", `internal static class Program
{
    private static void Main()
    {
        // The Host's own rule: a positive quantity is accepted.
        long quantity = 4;
        System.Console.WriteLine("dotnet-line " + (quantity > 0 ? "accepted" : "refused"));
    }
}
`)
	const wantLine = "dotnet-line accepted"
	runDotnet := func(args ...string) string {
		t.Helper()
		command := exec.Command(dotnet, args...)
		command.Dir = host
		output, err := command.CombinedOutput()
		if err != nil {
			t.Fatalf("dotnet %s failed: %v\n%s", strings.Join(args, " "), err, output)
		}
		return string(output)
	}
	runDotnet("build", "-nologo", "-v", "q")
	if output := runDotnet("run", "-nologo", "-v", "q"); !strings.Contains(output, wantLine) {
		t.Fatalf("the .NET Host answered %q, want %q", output, wantLine)
	}
	hostFilesBefore := hostFiles(t, host, []string{"README.md", "Host.csproj", "Program.cs"})

	placeCGeneration(t, workspace, host)
	for _, name := range []string{"tei_rules.c", "tei_rules.h", "codegen-manifest.json"} {
		if _, err := os.Stat(filepath.Join(host, name)); err != nil {
			t.Fatalf("the placement wrote no %s: %v", name, err)
		}
	}
	compileBundle(t, host)

	requireHostFilesEqual(t, host, hostFilesBefore)
	runDotnet("build", "-nologo", "-v", "q")
	if output := runDotnet("run", "-nologo", "-v", "q"); !strings.Contains(output, wantLine) {
		t.Fatalf("the .NET Host answered %q after the placement, want %q", output, wantLine)
	}
}
