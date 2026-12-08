package constrainedadapter_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"tei/internal/codegen/cemit"
	"tei/internal/codegen/constrainedadapter"
	"tei/internal/codegen/withinexpectations"
)

// The emulated run closes the gap between the two checks that already exist.
// A host build runs the generated C against the authored cases, and a Cortex-M
// object is inspected statically; neither executes the target instruction
// stream. Here the cross-compiled object is linked with a driver and run on an
// emulated Cortex-M0+, and the answers are compared with expectations written
// in this file.
//
// The expectations below are written by hand, from the authored example and
// from the representation's limits. The driver holds only inputs, so it cannot
// agree with itself by computing what it should answer.

// emulatorStatus is one generated answer as the driver records it. The numbers
// are the enum values of the emitted header, in its declaration order.
type emulatorStatus struct {
	Result    uint32   `json:"result"` // satisfied, not-satisfied, undecided
	Reason    uint32   `json:"reason"` // none, value-null, value-not-fetched, attempt-unknown
	Status    uint32   `json:"status"` // TEI_OK first, then the error codes
	ReadCount uint32   `json:"readCount"`
	Reads     []uint32 `json:"reads"`
}

const (
	resultSatisfied    = 0
	resultNotSatisfied = 1
	resultUndecided    = 2

	reasonNone           = 0
	reasonValueNull      = 1
	reasonNotFetched     = 2
	reasonAttemptUnknown = 3

	statusOK              = 0
	statusReversedBounds  = 1
	statusMixedAttempts   = 2
	statusReaderError     = 3
	statusInvalidReading  = 4
	statusDecimalInvalid  = 5
	statusDecimalInexact  = 6
	statusDecimalOverflow = 7
	statusRangeInvalid    = 8
)

// wantCase is one slot of the driver, with the answer this test expects.
type wantCase struct {
	name   string
	result uint32
	reason uint32
	status uint32
	reads  []uint32 // attribute numbers, filled in after the header is emitted
}

func TestCortexMEmulatedRunAgrees(t *testing.T) {
	armBin, ok := armToolchain(t)
	if !ok {
		return
	}
	python, err := exec.LookPath("python")
	if err != nil {
		if python, err = exec.LookPath("python3"); err != nil {
			t.Skip("no python interpreter for the emulated run")
		}
	}

	out := cemit.Emit(cemit.Input{Scale: cemit.DefaultScale, Rules: fixtureRules(t)})
	if err := out.Err(); err != nil {
		t.Fatal(err)
	}
	numbers := attributeNumbers(t, out)

	// The expectations, in the driver's slot order. Slots 0-10 are the authored
	// within cases; 11-17 the positive ones; 18-23 the representation limits.
	authored := withinexpectations.Cases()
	if len(authored) != 11 {
		t.Fatalf("the shared table has %d cases; the driver's first eleven slots are written for it", len(authored))
	}
	var wants []wantCase
	for _, tc := range authored {
		want := wantCase{name: tc.Name, reads: []uint32{numbers[valueID], numbers[highID]}}
		switch {
		case tc.WantUndecided != "":
			want.result, want.status = resultUndecided, statusOK
			switch tc.WantUndecided {
			case "value-null":
				want.reason = reasonValueNull
			case "value-not-fetched":
				want.reason = reasonNotFetched
			case "read-attempt-unknown":
				want.reason = reasonAttemptUnknown
			default:
				t.Fatalf("unknown undecided reason %q", tc.WantUndecided)
			}
		case tc.WantError != "":
			want.status = statusOK
			switch tc.WantError {
			case "the range specification is wrong":
				want.status = statusReversedBounds
			case "cannot mix read attempts":
				want.status = statusMixedAttempts
			default:
				t.Fatalf("no emulator status for expected error %q", tc.WantError)
			}
		default:
			want.result, want.status = resultSatisfied, statusOK
			if tc.WantResult == "not-satisfied" {
				want.result = resultNotSatisfied
			}
		}
		wants = append(wants, want)
	}
	positiveReads := []uint32{numbers[valueID]}
	wants = append(wants,
		wantCase{"positive 2.5", resultSatisfied, reasonNone, statusOK, positiveReads},
		wantCase{"positive 0", resultNotSatisfied, reasonNone, statusOK, positiveReads},
		wantCase{"positive -0", resultNotSatisfied, reasonNone, statusOK, positiveReads},
		wantCase{"positive -1", resultNotSatisfied, reasonNone, statusOK, positiveReads},
		wantCase{"positive null", resultUndecided, reasonNone, statusOK, positiveReads},
		wantCase{"positive not-fetched", resultUndecided, reasonNone, statusOK, positiveReads},
		wantCase{"positive 300", resultSatisfied, reasonNone, statusOK, positiveReads},
		wantCase{"largest exact value", resultSatisfied, reasonNone, statusOK, positiveReads},
		wantCase{"one beyond the 96-bit range", 0, 0, statusDecimalOverflow, nil},
		wantCase{"more fraction digits than the scale", 0, 0, statusDecimalInexact, nil},
		wantCase{"within with both bounds at zero", resultSatisfied, reasonNone, statusOK, []uint32{numbers[valueID], numbers[highID]}},
		wantCase{"within at the smallest representable step", resultSatisfied, reasonNone, statusOK, []uint32{numbers[valueID], numbers[highID]}},
		wantCase{"within one step above the bound", resultNotSatisfied, reasonNone, statusOK, []uint32{numbers[valueID], numbers[highID]}},
	)

	work := t.TempDir()
	write := func(name string, content []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(work, name), content, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, file := range out.Files {
		write(file.Path, file.Content)
	}
	write("adapter.h", constrainedadapter.Header)
	write("adapter.c", constrainedadapter.Source)
	for _, name := range []string{"cortex_m_driver.c", "cortex_m.ld", "run_on_cortex_m.py"} {
		raw, err := os.ReadFile(filepath.Join("testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		write(name, raw)
	}

	// Compile the rules and the adapter for the target; the emulator script
	// links them with the driver.
	gcc := filepath.Join(armBin, "arm-none-eabi-gcc")
	if runtime.GOOS == "windows" {
		gcc += ".exe"
	}
	for _, source := range []string{"tei_rules.c", "adapter.c"} {
		object := source[:len(source)-2] + ".o"
		compile := exec.CommandContext(t.Context(), gcc,
			"-std=c99", "-Os", "-mcpu=cortex-m0plus", "-mthumb", "-ffreestanding",
			"-Wall", "-Wextra", "-Werror", "-ffunction-sections", "-fdata-sections",
			"-c", source, "-o", object)
		compile.Dir = work
		if raw, err := compile.CombinedOutput(); err != nil {
			t.Fatalf("%s compile failed: %v\n%s", source, err, raw)
		}
	}
	script := filepath.Join(work, "run_on_cortex_m.py")
	run := exec.CommandContext(t.Context(), python, script,
		"--toolchain", armBin, "--object", filepath.Join(work, "tei_rules.o"),
		"--adapter", filepath.Join(work, "adapter.o"),
		"--driver", filepath.Join(work, "cortex_m_driver.c"),
		"--linker", filepath.Join(work, "cortex_m.ld"),
		"--work", filepath.Join(work, "emu"), "--slots", fmt.Sprint(len(wants)))
	raw, err := run.CombinedOutput()
	if err != nil {
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() == 77 {
			t.Skipf("the emulated run needs unicorn: %s", raw)
		}
		t.Fatalf("emulated run failed: %v\n%s", err, raw)
	}
	var got []emulatorStatus
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("decode emulator output: %v\n%s", err, raw)
	}
	if len(got) != len(wants) {
		t.Fatalf("the emulator returned %d answers for %d cases", len(got), len(wants))
	}
	for index, want := range wants {
		slot := got[index]
		t.Logf("%s => result=%d reason=%d status=%d reads=%v", want.name, slot.Result, slot.Reason, slot.Status, slot.Reads)
		if slot.Status != want.status {
			t.Errorf("%s: status %d, want %d", want.name, slot.Status, want.status)
			continue
		}
		if slot.Status != statusOK {
			continue
		}
		if slot.Result != want.result || slot.Reason != want.reason {
			t.Errorf("%s: result=%d reason=%d, want %d and %d", want.name, slot.Result, slot.Reason, want.result, want.reason)
		}
		if slot.ReadCount != uint32(len(want.reads)) {
			t.Errorf("%s: the rule read %d attributes, want %d", want.name, slot.ReadCount, len(want.reads))
		}
		if len(slot.Reads) != len(want.reads) {
			t.Errorf("%s: %d reads reported, want %d", want.name, len(slot.Reads), len(want.reads))
			continue
		}
		for i := range want.reads {
			if slot.Reads[i] != want.reads[i] {
				t.Errorf("%s: read %d is attribute %d, want %d", want.name, i, slot.Reads[i], want.reads[i])
			}
		}
	}

	// The receipt names the image that was executed, so the answers above are
	// tied to the bytes they came from.
	for _, file := range out.Files {
		t.Logf("sha256 %s %x", file.Path, sha256.Sum256(file.Content))
	}
	version, _ := exec.CommandContext(t.Context(), gcc, "--version").Output()
	t.Logf("compiler:\n%s", version)
}
