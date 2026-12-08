//go:build !tei_order_only && !tei_repair_only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The guide states that running its steps from PowerShell is unverified:
//
//	以下のコマンドは`awk`を使うPOSIXシェル向けで、WindowsではWSLなどの環境で
//	実行する。PowerShell上での実行は未確認である。
//
// I ran the guide's steps 0–5 from PowerShell on Windows and measured what
// happens. The POSIX blocks do not run as written, and the reason is not the CLI:
// PowerShell's `>` redirection writes UTF-16LE, so
//
//	./tei desired-schema … -format sql > schema.sql
//	psql … -f schema.sql
//
// fails with `psql: schema.sql:1: ERROR: invalid byte sequence for encoding "UTF8": 0xff`
// — the SQL file starts with a UTF-16 byte-order mark that PostgreSQL refuses.
// Capturing the command's output and writing it as UTF-8 without a BOM works, and
// the rest of the guide's commands then run as they are.
//
// The guide has to say that, because a first-time reader on Windows follows it
// and stops at step 0 with an encoding error that names neither PowerShell nor
// the encoding. This test keeps the statement in the guide and keeps it specific:
// the PowerShell form is named, the failure is named, and the working form is
// given.
func TestTheGuideStatesHowToRunItsStepsFromPowerShell(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "first-change.md"))
	if err != nil {
		t.Fatal(err)
	}
	guide := string(raw)

	// The unqualified "unverified" claim is gone: it has been replaced by what I
	// measured, so a reader is not told the steps are unverified on Windows.
	if strings.Contains(guide, "PowerShell上での実行は未確認である") {
		t.Fatal("the guide still says running its steps from PowerShell is unverified, " +
			"but the steps have been run from PowerShell on Windows and the result is stated")
	}

	// The statement is there, and it names the thing that breaks and the form that
	// works. A bare "PowerShell is supported" would not help a reader who hits the
	// encoding error.
	for _, required := range []string{
		"PowerShell",
		"UTF-16",
		// The concrete symptom a reader sees.
		"invalid byte sequence for encoding",
		// The working form: capture the output, write UTF-8 without a BOM.
		"System.Text.UTF8Encoding",
	} {
		if !strings.Contains(guide, required) {
			t.Errorf("the guide's PowerShell section does not state %q; "+
				"a reader on Windows cannot get past step 0 without it", required)
		}
	}

	// The steps that do run as written are named, so the reader knows which
	// blocks to keep and which to translate.
	if !strings.Contains(guide, "手順2") && !strings.Contains(guide, "step 2") {
		t.Error("the guide does not say which of its steps run unchanged from PowerShell")
	}
}
