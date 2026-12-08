package cemit_test

import (
	"crypto/sha256"
	_ "embed"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/withinexpectations"
)

//go:embed testdata/harness.c
var harness []byte

func cCompiler(t *testing.T) func(string, ...string) *exec.Cmd {
	t.Helper()
	if runtime.GOOS == "windows" {
		wsl, err := exec.LookPath("wsl.exe")
		if err != nil {
			t.Skip("C99 execution requires wsl.exe and gcc inside WSL")
		}
		probe := exec.CommandContext(t.Context(), wsl, "-e", "bash", "-lc", "command -v gcc")
		if err := probe.Run(); err != nil {
			t.Skipf("C99 execution requires accessible WSL with gcc (probe: %v)", err)
		}
		return func(dir string, args ...string) *exec.Cmd {
			// All shell arguments here are fixed flags and fixture basenames.
			return exec.CommandContext(t.Context(), wsl, "--cd", dir, "-e", "bash", "-lc", "gcc "+strings.Join(args, " "))
		}
	}
	for _, name := range []string{"gcc", "cc"} {
		if path, err := exec.LookPath(name); err == nil {
			return func(dir string, args ...string) *exec.Cmd {
				cmd := exec.CommandContext(t.Context(), path, args...)
				cmd.Dir = dir
				return cmd
			}
		}
	}
	t.Skip("C99 execution requires gcc or cc in PATH")
	return nil
}

func TestCemitCompiledAcceptance(t *testing.T) {
	compiler := cCompiler(t)
	const scale = cemit.DefaultScale
	out := cemit.Emit(cemit.Input{Scale: scale, Rules: fixture(t)})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range out.Files {
		write(file.Path, file.Content)
	}
	write("harness.c", harness)

	version, err := compiler(dir, "--version").CombinedOutput()
	if err != nil {
		t.Fatalf("compiler version failed: %v\n%s", err, version)
	}
	flags := []string{"-std=c99", "-ffreestanding", "-Wall", "-Wextra", "-Werror", "-pedantic"}
	buildArgs := append(append([]string(nil), flags...), "tei_rules.c", "harness.c", "-o", "harness")
	build := compiler(dir, buildArgs...)
	t.Logf("compiler command %q\nversion:\n%sflags %q\nscale %d", build.Args, version, flags, scale)
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("C99 build failed: %v\n%s", err, raw)
	}
	manifest := out.Manifest()
	for _, file := range manifest.Files {
		data, err := os.ReadFile(filepath.Join(dir, file.Path))
		if err != nil {
			t.Fatal(err)
		}
		digest := fmt.Sprintf("%x", sha256.Sum256(data))
		if digest != file.SHA256 || digest != fmt.Sprintf("%x", sha256.Sum256(out.File(file.Path))) {
			t.Fatalf("%s receipt digest %s differs from emitted content or manifest", file.Path, digest)
		}
		t.Logf("sha256 %s %s", file.Path, digest)
	}

	type testCase struct {
		fields [7]string
		want   string
	}
	var cases []testCase
	add := func(fields [7]string, result, reason, status, reads string) {
		cases = append(cases, testCase{fields, strings.Join([]string{result, reason, status, reads}, "|")})
	}
	for _, tc := range withinexpectations.Cases() {
		if tc.ValueAttempt != "a" {
			t.Fatalf("harness protocol expects value attempt a, got %q", tc.ValueAttempt)
		}
		result, status := tc.WantResult, "TEI_OK"
		if tc.WantUndecided != "" {
			result = "undecided"
		}
		switch tc.WantError {
		case "":
		case "the range specification is wrong":
			status = "TEI_REVERSED_BOUNDS"
		case "cannot mix read attempts":
			status = "TEI_MIXED_READ_ATTEMPTS"
		default:
			t.Fatalf("no C status mapped for expected error %q", tc.WantError)
		}
		add([7]string{tc.Name, tc.Rule, tc.Value, tc.HighState, tc.HighText, strconv.FormatBool(tc.HighAttempt != ""), tc.HighAttempt},
			result, tc.WantUndecided, status, "2,1")
	}
	for _, tc := range []struct{ name, text, result string }{
		{"two-and-a-half", "2.5", "satisfied"},
		{"one-hundredth", "0.01", "satisfied"},
		{"three-hundred", "300", "satisfied"},
		{"zero", "0", "not-satisfied"},
		{"zero-point-zero", "0.0", "not-satisfied"},
		{"negative-zero", "-0", "not-satisfied"},
		{"minus-one-hundredth", "-0.01", "not-satisfied"},
		{"minus-one", "-1", "not-satisfied"},
		{"null", "null", "undecided"},
		{"not-fetched", "not-fetched", "undecided"},
	} {
		add([7]string{tc.name, positive, tc.text}, tc.result, "", "TEI_OK", "2")
	}
	for _, absent := range []string{"null", "not-fetched"} {
		add([7]string{"absent within value " + absent, mapped, absent, "present", "2", "true", "a"},
			"undecided", "value-"+absent, "TEI_OK", "2")
	}
	for _, tc := range []struct{ text, status string }{
		{"invalid-state", "TEI_INVALID_READING"}, {"missing-payload", "TEI_INVALID_READING"}, {"reader-error", "TEI_READER_ERROR"},
	} {
		add([7]string{tc.text, mapped, tc.text, "present", "2", "true", "a"}, "", "", tc.status, "2")
	}
	add([7]string{"mapped null retains attempt", mapped, "0", "null", "", "true", "b"},
		"", "", "TEI_MIXED_READ_ATTEMPTS", "2,1")
	add([7]string{"above high across the 32-bit limb", mapped, "0.0000000004294967296", "present", "0.0000000004294967295", "true", "a"},
		"not-satisfied", "", "TEI_OK", "2,1")
	add([7]string{"below high across the 64-bit limb", mapped, "1.8446744073709551615", "present", "1.8446744073709551616", "true", "a"},
		"satisfied", "", "TEI_OK", "2,1")
	for i, tc := range decimalRefusals {
		add([7]string{fmt.Sprintf("decimal refusal %d (%q)", i, tc.text), "decimal", tc.text}, "", "", tc.status, "")
	}
	for _, tc := range []struct{ text, sign string }{
		{"7922816251.4264337593543950335", "positive"},
		{"-7922816251.4264337593543950335", "negative"},
		{"0.0000000000000000001000", "positive"},
		{"-0.000000000000000000000", "zero"},
	} {
		add([7]string{"exact decimal " + tc.text, "decimal", tc.text}, tc.sign, "", "TEI_OK", "")
	}

	var stdin strings.Builder
	for _, tc := range cases {
		fmt.Fprintln(&stdin, strings.Join(tc.fields[:], "|"))
	}
	run := exec.CommandContext(t.Context(), filepath.Join(dir, "harness"))
	if runtime.GOOS == "windows" {
		run = exec.CommandContext(t.Context(), build.Args[0], "--cd", dir, "-e", "bash", "-lc", "./harness")
	}
	run.Stdin = strings.NewReader(stdin.String())
	raw, err := run.Output()
	if err != nil {
		t.Fatalf("execute C harness: %v\n%s", err, runStderr(err))
	}
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != len(cases) {
		t.Fatalf("harness returned %d lines for %d cases:\n%s", len(lines), len(cases), raw)
	}
	for i, tc := range cases {
		t.Logf("%s => %s", tc.fields[0], lines[i])
		if lines[i] != tc.want {
			t.Errorf("%s: got %q, want %q", tc.fields[0], lines[i], tc.want)
		}
	}
}

func runStderr(err error) []byte {
	if exit, ok := err.(*exec.ExitError); ok {
		return exit.Stderr
	}
	return nil
}
