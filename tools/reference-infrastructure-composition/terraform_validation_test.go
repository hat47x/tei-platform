package main

import (
	"regexp"
	"sort"
	"strings"
	"testing"
)

// terraformVariableRef finds every var.NAME reference in a generated
// configuration. It is a synthetic approximation of what terraform validate
// checks: the real tool is not available in CI, so the test pins the generator
// property that made validate pass — every referenced variable is declared.
var terraformVariableRef = regexp.MustCompile(`var\.([a-z0-9_]+)`)

func terraformVariableReferences(mainTF string) []string {
	seen := map[string]bool{}
	for _, match := range terraformVariableRef.FindAllStringSubmatch(mainTF, -1) {
		seen[match[1]] = true
	}
	names := make([]string, 0, len(seen))
	for name := range seen {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func TestTerraformVariablesCoverEveryReference(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	for _, target := range []string{"aws", "gcp"} {
		files := mustFiles(t, plan, target, "terraform")
		main := string(fileWithPath(t, files, "terraform/main.tf").Content)
		vars := string(fileWithPath(t, files, "terraform/variables.tf").Content)
		references := terraformVariableReferences(main)
		if len(references) == 0 {
			t.Fatalf("%s configuration references no variable", target)
		}
		for _, name := range references {
			if !strings.Contains(vars, `variable "`+name+`"`) {
				t.Fatalf("%s configuration references var.%s but variables.tf does not declare it", target, name)
			}
		}
	}
}

// The real terraform validate run on 2026-12-09 rejected dotted and
// underscored names in provider name arguments; the generator must emit the
// accepted form itself.
func TestTerraformProviderNamesAreValidIdentifiers(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	files := mustFiles(t, plan, "aws", "terraform")
	main := string(fileWithPath(t, files, "terraform/main.tf").Content)
	for _, want := range []string{
		`bucket = "order-entry-attachments"`,
		`identifier     = "order-entry-sales"`,
	} {
		if !strings.Contains(main, want) {
			t.Fatalf("aws configuration does not contain %q:\n%s", want, main)
		}
	}
}

// The generator emits the alignment terraform fmt would. The real fmt -check
// run passed on 2026-12-09; this test pins the shape that made it pass.
func TestTerraformAttributeAlignmentIsCanonical(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	files := mustFiles(t, plan, "aws", "terraform")
	main := string(fileWithPath(t, files, "terraform/main.tf").Content)
	// The RDS block has identifier/engine/instance_class/multi_az, so the
	// longest key is instance_class; terraform fmt aligns the equals sign one
	// column after it.
	const want = "  identifier     = \"order-entry-sales\"\n"
	if !strings.Contains(main, want) {
		t.Fatalf("the RDS block is not aligned as terraform fmt aligns it; wanted %q:\n%s", want, main)
	}
	if strings.Contains(main, "identifier       =") {
		t.Fatal("the RDS block still carries hand-written alignment that fmt would change")
	}
}

// The generation record must not claim a ceiling the external run disproved.
func TestTerraformRecordDoesNotClaimValidationIsMissing(t *testing.T) {
	plan := composeFixture(t, "order-entry.sheet.json")
	record, _ := generate(t, plan, "aws", "terraform")
	for _, item := range record.NotEstablished {
		if strings.Contains(item, "not-terraform-validated") {
			t.Fatalf("record still claims terraform validation is missing: %q", item)
		}
	}
	if !strings.Contains(strings.Join(record.NotEstablished, ","), "state-backend-and-plan-are-not-verified") {
		t.Fatalf("record lost the remaining ceiling: %v", record.NotEstablished)
	}
}
