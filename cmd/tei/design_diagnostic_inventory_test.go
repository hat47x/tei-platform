package main

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// `validate`'s `diagnostics[]` is a field a Consumer branches on, but nothing listed
// the codes it can return: the docs carried a few examples in prose. §34.6 is the
// inventory; this file makes it agree with the source.

// emittedDiagnostics returns every code with its severity, read from the package.
func emittedDiagnostics(t *testing.T) map[string]string {
	t.Helper()
	dir := "../../internal/threeelement"
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read %s: %v", dir, err)
	}
	at := regexp.MustCompile(`Code:\s*"([A-Z][A-Z_0-9]*)"[^}]*?Severity:\s*(Severity[A-Za-z]+)`)
	out := map[string]string{}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		for _, match := range at.FindAllStringSubmatch(string(raw), -1) {
			if _, seen := out[match[1]]; !seen {
				out[match[1]] = match[2]
			}
		}
	}
	return out
}

// inventorySection returns §34.6.
func inventorySection(t *testing.T) string {
	t.Helper()
	text := readFileOrFail(t, designDocPath)
	start := strings.Index(text, "### 34.6 ")
	if start < 0 {
		t.Fatalf("the design doc has no §34.6")
	}
	end := strings.Index(text[start:], "### 35.1 ")
	if end < 0 {
		t.Fatalf("§34.6 has no end marker")
	}
	return text[start : start+end]
}

// Every emitted code appears in the inventory, and no extra code does.
func TestValidateDiagnosticInventoryMatchesTheSource(t *testing.T) {
	section := inventorySection(t)
	emitted := emittedDiagnostics(t)

	if len(emitted) == 0 {
		t.Fatalf("found no diagnostic codes in the package; the scan is broken")
	}

	listed := map[string]bool{}
	for _, match := range regexp.MustCompile("`([A-Z][A-Z_0-9]*)`（").FindAllStringSubmatch(section, -1) {
		listed[match[1]] = true
	}

	var missing, extra []string
	for code := range emitted {
		if !listed[code] {
			missing = append(missing, code)
		}
	}
	for code := range listed {
		if _, ok := emitted[code]; !ok {
			extra = append(extra, code)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	if len(missing) > 0 {
		t.Errorf("§34.6 does not list %d emitted code(s): %v", len(missing), missing)
	}
	if len(extra) > 0 {
		t.Errorf("§34.6 lists %d code(s) the package does not emit: %v", len(extra), extra)
	}
}

// The stated count and the severity split agree with the source.
func TestValidateDiagnosticInventoryStatesTheRightNumbers(t *testing.T) {
	section := inventorySection(t)
	emitted := emittedDiagnostics(t)

	count := regexp.MustCompile(`診断コードの全一覧（(\d+)件）`).FindStringSubmatch(section)
	if count == nil {
		t.Fatalf("§34.6 does not state the code count")
	}
	if count[1] != strconv.Itoa(len(emitted)) {
		t.Fatalf("§34.6 says %s codes; the package emits %d", count[1], len(emitted))
	}

	var errors, warnings int
	for _, severity := range emitted {
		switch severity {
		case "SeverityError":
			errors++
		case "SeverityWarning":
			warnings++
		}
	}

	split := regexp.MustCompile(`error (\d+)件・warning (\d+)件`).FindStringSubmatch(section)
	if split == nil {
		t.Fatalf("§34.6 does not state the severity split")
	}
	if split[1] != strconv.Itoa(errors) {
		t.Fatalf("§34.6 says %s errors; the package has %d", split[1], errors)
	}
	if split[2] != strconv.Itoa(warnings) {
		t.Fatalf("§34.6 says %s warnings; the package has %d", split[2], warnings)
	}
}
