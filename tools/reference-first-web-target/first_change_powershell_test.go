//go:build !tei_order_only && !tei_repair_only

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Retain the historical Windows encoding diagnosis while distinguishing the
// PowerShell example from the POSIX guide as a whole.
func TestTheGuideStatesHowToRunItsStepsFromPowerShell(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "first-change.md"))
	if err != nil {
		t.Fatal(err)
	}
	guide := string(raw)

	// The statement is there, and it names the thing that breaks and the form that
	// works. A bare "PowerShell is supported" would not help a reader who hits the
	// encoding error.
	for _, required := range []string{
		"Windows PowerShell 5.1",
		"PowerShell用の完全な手順ではない",
		"POSIXシェル",
		"UTF-16",
		// The concrete symptom a reader sees.
		"invalid byte sequence for encoding",
		// The working form: capture the output, write UTF-8 without a BOM.
		"System.Text.UTF8Encoding",
		"GetTempFileName()",
		"IsNullOrWhiteSpace($env:TEI_VIEW_PG_DSN)",
		"IsNullOrWhiteSpace($sql -join '')",
		"psql -X -d $env:TEI_VIEW_PG_DSN -v ON_ERROR_STOP=1 -1",
		"Remove-Item -LiteralPath $schema",
	} {
		if !strings.Contains(guide, required) {
			t.Errorf("the guide's PowerShell section does not state %q; "+
				"a reader on Windows cannot get past step 0 without it", required)
		}
	}

	// Keep the guide connected to the numbered steps.
	if strings.Count(guide, "if ($LASTEXITCODE -ne 0") < 2 {
		t.Error("check both schema generation and psql before continuing")
	}
	if !strings.Contains(guide, "手順2") && !strings.Contains(guide, "step 2") {
		t.Error("the guide does not identify step 2")
	}
}
