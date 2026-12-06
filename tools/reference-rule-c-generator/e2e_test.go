package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

// TestTheGeneratedCHostBuildsAndRuns takes the generation one step past the
// receipt: it feeds the emitted files to a real C compiler together with a
// host, and runs the host. This is the chain a user of the tool walks: a
// generation input in, a running program out.
//
// The expectations are written here, from the authored example. The host
// computes nothing it is not told to.
//
// The test skips when there is no C compiler, the same way the cemit compiler
// tests do: a machine without one cannot run this chain, and skipping is
// stated rather than passed silently.
func TestTheGeneratedCHostBuildsAndRuns(t *testing.T) {
	if runtime.GOOS == "windows" {
		// The compiler lives inside WSL on this machine; the cemit tests
		// already probe for it. The CLI's own receipt is the part this test
		// adds, and that is covered above without a compiler.
		t.Skip("the end-to-end chain needs a C compiler; the cemit tests cover the WSL probe")
	}
	if _, err := exec.LookPath("gcc"); err != nil {
		if _, err := exec.LookPath("cc"); err != nil {
			t.Skip("the end-to-end chain needs gcc or cc in PATH")
		}
	}
	outDir := t.TempDir()
	receipt, where := receiptFor(t, generatedInput, outDir)
	if receipt.Outcome != "generated" {
		t.Fatalf("receipt = %+v", receipt)
	}
	const host = `#include "sensor_rules.h"
#include <stdio.h>
#include <string.h>

int main(void)
{
    /* The same authored cases the Go and C paths use, as fixed values. */
    struct { const char *text; const char *want; } cases[] = {
        {"2.5", "satisfied"}, {"0.01", "satisfied"}, {"300", "satisfied"},
        {"0", "not-satisfied"}, {"-0", "not-satisfied"}, {"-1", "not-satisfied"},
    };
    for (size_t i = 0; i < sizeof cases / sizeof cases[0]; ++i) {
        tei_decimal value;
        if (tei_decimal_from_text(cases[i].text, strlen(cases[i].text), &value) != TEI_OK) {
            printf("%s=error\n", cases[i].text);
            continue;
        }
        printf("%s=%s\n", cases[i].text,
               sensor_rules_sales_order_line_quantity_positive_decision(value) == TEI_SATISFIED
                   ? "satisfied" : "not-satisfied");
    }
    return 0;
}
`
	hostPath := filepath.Join(where, "host.c")
	if err := os.WriteFile(hostPath, []byte(host), 0o600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("gcc", "-std=c99", "-Wall", "-Wextra", "-Werror",
		"sensor_rules.c", "host.c", "-o", "host")
	build.Dir = where
	if raw, err := build.CombinedOutput(); err != nil {
		t.Fatalf("the generated C did not build: %v\n%s", err, raw)
	}
	runHost := exec.Command(filepath.Join(where, "host"))
	raw, err := runHost.Output()
	if err != nil {
		t.Fatalf("the host did not run: %v", err)
	}
	want := "2.5=satisfied\n0.01=satisfied\n300=satisfied\n0=not-satisfied\n-0=not-satisfied\n-1=not-satisfied\n"
	if string(raw) != want {
		t.Fatalf("the host answered %q, want %q", raw, want)
	}
}
