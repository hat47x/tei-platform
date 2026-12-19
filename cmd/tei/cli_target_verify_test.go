package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// referenceWorkspaceForVerification returns the shipped reference Workspace, or
// skips a test when it is unavailable.
func referenceWorkspaceForVerification(t *testing.T) string {
	t.Helper()
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	return root
}

// writeVerificationCases writes the caller's case file. The expectations are
// written here, not read back from the generated application: the whole point
// of the check is that a separate author states what the executable must print.
func writeVerificationCases(t *testing.T, raw string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "verification.json")
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatalf("write the verification cases: %v", err)
	}
	return path
}

// The command asks the executable it built with the caller's records and
// publishes the generation only when every case answered as the caller said.
func TestTargetVerificationPublishesWhenTheBuiltApplicationAgrees(t *testing.T) {
	workspaceRoot := referenceWorkspaceForVerification(t)
	casesPath := writeVerificationCases(t, `{
	  "schemaVersion": "tei.cli.target-verification/v0",
	  "cases": [
	    {"name": "both present and positive",
	     "record": {"sales.order_line.quantity": "5", "sales.order_line.line_number": "3"},
	     "expect": {"sales.order_line.quantity_positive": "satisfied",
	                "sales.order_line.line_number_positive": "satisfied"}},
	    {"name": "zero quantity is not satisfied",
	     "record": {"sales.order_line.quantity": "0", "sales.order_line.line_number": "3"},
	     "expect": {"sales.order_line.quantity_positive": "not-satisfied",
	                "sales.order_line.line_number_positive": "satisfied"}},
	    {"name": "no fetched value is undecided",
	     "record": {},
	     "expect": {"sales.order_line.quantity_positive": "undecided",
	                "sales.order_line.line_number_positive": "undecided"}}
	  ]
	}`)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTarget(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/verified",
		"-build", "-no-checkout",
		"-verify", casesPath,
	)
	if code != 0 || !envelope.OK {
		t.Fatalf("the command did not succeed: code=%d error=%+v\n", code, envelope.Error)
	}
	if envelope.Result.Verification == nil {
		t.Fatal("the result carries no verification report")
	}
	report := envelope.Result.Verification
	if report.Agreeing != 3 || report.NotAgreeing != 0 {
		t.Fatalf("verification counted agreeing=%d notAgreeing=%d, want 3/0", report.Agreeing, report.NotAgreeing)
	}
	for _, one := range report.Cases {
		if !one.Agrees || one.Failure != "" {
			t.Fatalf("case %q did not agree: %+v", one.Name, one)
		}
	}
	// The empty record answers undecided rather than satisfied: a value that
	// was not fetched is not a value the Rule passed.
	if report.Cases[2].Answers[0].Actual != "undecided" {
		t.Fatalf("the record with no fetched value answered %q", report.Cases[2].Answers[0].Actual)
	}
	if report.Boundary != targetVerificationBoundary {
		t.Fatalf("boundary=%q", report.Boundary)
	}
	// The generation was published with the executable the cases were asked
	// of, so a caller can run the same file the verification ran.
	if _, err := os.Stat(filepath.Join(outDir, "target-app")); err != nil {
		t.Fatalf("the verified generation published no executable: %v", err)
	}
}

// A case that the executable answers differently withholds the generation: the
// caller could not confirm the artifact, so it is not placed.
func TestTargetVerificationWithholdsTheGenerationWhenACaseDisagrees(t *testing.T) {
	workspaceRoot := referenceWorkspaceForVerification(t)
	casesPath := writeVerificationCases(t, `{
	  "schemaVersion": "tei.cli.target-verification/v0",
	  "cases": [
	    {"name": "zero quantity expected satisfied",
	     "record": {"sales.order_line.quantity": "0"},
	     "expect": {"sales.order_line.quantity_positive": "satisfied"}}
	  ]
	}`)
	outDir := filepath.Join(t.TempDir(), "app")
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/verified",
		"-build", "-no-checkout",
		"-verify", casesPath,
	)
	if code != 1 {
		t.Fatalf("exit code=%d, want 1", code)
	}
	if envelope.OK || envelope.Error == nil || envelope.Error.Code != resultCodeTargetVerificationFailed {
		t.Fatalf("the refusal did not name %s: %+v", resultCodeTargetVerificationFailed, envelope.Error)
	}
	report := envelope.Result.Verification
	if report == nil || report.NotAgreeing != 1 {
		t.Fatalf("verification report=%+v", report)
	}
	if report.Cases[0].Answers[0].Expected != "satisfied" || report.Cases[0].Answers[0].Actual != "not-satisfied" {
		t.Fatalf("the mismatch does not name both answers: %+v", report.Cases[0].Answers[0])
	}
	// A consumer reading just the nested report must not see a success
	// claim when the case answers disagree and no application was published.
	if report.Boundary != targetVerificationFailedBoundary {
		t.Fatalf("verification boundary=%q", report.Boundary)
	}
	if envelope.Result.Boundary != targetVerificationFailedBoundary {
		t.Fatalf("boundary=%q", envelope.Result.Boundary)
	}
	// Nothing was written: an executable the caller could not confirm is not a
	// generation that a later reader should find in the output directory.
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("a failed verification published a generation: %v", err)
	}
}

func TestTargetVerificationRequiresABuildAndAGoTarget(t *testing.T) {
	workspaceRoot := referenceWorkspaceForVerification(t)
	casesPath := writeVerificationCases(t, `{
	  "schemaVersion": "tei.cli.target-verification/v0",
	  "cases": [{"name": "a", "expect": {"sales.order_line.quantity_positive": "satisfied"}}]
	}`)
	for _, one := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "no build",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "app"), "-verify", casesPath},
			want: "-verify requires -build",
		},
		{
			name: "c target",
			args: []string{"-workspace", workspaceRoot, "-out", filepath.Join(t.TempDir(), "bundle"), "-target", "c", "-build", "-module", "example.com/c", "-verify", casesPath},
			want: "-verify is available for -target go only",
		},
	} {
		t.Run(one.name, func(t *testing.T) {
			code, envelope := runTargetFailure(t, one.args...)
			if code != 2 {
				t.Fatalf("exit code=%d, want 2", code)
			}
			if envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument {
				t.Fatalf("error=%+v, want %s", envelope.Error, resultCodeInvalidArgument)
			}
			if !strings.Contains(envelope.Error.Message, one.want) {
				t.Fatalf("message=%q, want %q", envelope.Error.Message, one.want)
			}
		})
	}
}

// A repeated JSON member must not change either the record or the caller's
// expectation, and the invalid case file must be refused before build output.
func TestTargetVerificationRefusesRepeatedJSONMembersBeforeBuild(t *testing.T) {
	workspaceRoot := referenceWorkspaceForVerification(t)
	const prefix = `{"schemaVersion":"tei.cli.target-verification/v0","cases":[{"name":"a",`
	const quantity = "sales.order_line.quantity"
	const rule = "sales.order_line.quantity_positive"
	for _, one := range []struct {
		name string
		raw  string
	}{
		{"record", prefix + `"record":{"` + quantity + `":"0","` + quantity + `":"5"},"expect":{"` + rule + `":"satisfied"}}]}`},
		{"expect", prefix + `"record":{"` + quantity + `":"5"},"expect":{"` + rule + `":"not-satisfied","` + rule + `":"satisfied"}}]}`},
		{"expect alias", prefix + `"record":{"` + quantity + `":"5"},"expect":{"` + rule + `":"not-satisfied"},"EXPECT":{"` + rule + `":"satisfied"}}]}`},
		{"escaped record member", prefix + `"record":{"` + quantity + `":"0","sales.order_line.\u0071uantity":"5"},"expect":{"` + rule + `":"satisfied"}}]}`},
	} {
		t.Run(one.name, func(t *testing.T) {
			casesPath := writeVerificationCases(t, one.raw)
			outParent := filepath.Join(t.TempDir(), "not-created")
			outDir := filepath.Join(outParent, "app")
			code, envelope := runTargetFailure(t,
				"-workspace", workspaceRoot,
				"-out", outDir,
				"-module", "example.com/verified",
				"-build", "-no-checkout",
				"-rule", rule,
				"-verify", casesPath,
			)
			if code != 2 || envelope.OK || envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument {
				t.Fatalf("code=%d error=%+v, want invalid argument", code, envelope.Error)
			}
			if !strings.Contains(envelope.Error.Message, "declared more than once") {
				t.Fatalf("unexpected refusal: %q", envelope.Error.Message)
			}
			if envelope.Result.Verification != nil {
				t.Fatal("a refused case file produced a verification report")
			}
			if _, err := os.Stat(outParent); !os.IsNotExist(err) {
				t.Fatalf("a refused case file created the output parent: %v", err)
			}
		})
	}
}

// A case that expects an answer of a Rule this run did not lower is the caller's
// wrong subject, and is refused before the build.
func TestTargetVerificationRefusesAnExpectationThisRunDidNotLower(t *testing.T) {
	workspaceRoot := referenceWorkspaceForVerification(t)
	casesPath := writeVerificationCases(t, `{
	  "schemaVersion": "tei.cli.target-verification/v0",
	  "cases": [{"name": "other rule", "record": {},
	            "expect": {"sales.order_line.quantity_positive": "undecided"}}]
	}`)
	// Build prepares a sibling temporary directory under the output parent.
	// Leaving that parent absent also observes whether build preparation began.
	outParent := filepath.Join(t.TempDir(), "not-created")
	outDir := filepath.Join(outParent, "app")
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/verified",
		"-build", "-no-checkout",
		"-rule", "sales.order_line.line_number_positive",
		"-verify", casesPath,
	)
	if code != 2 {
		t.Fatalf("exit code=%d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument {
		t.Fatalf("error=%+v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "does not lower") {
		t.Fatalf("message=%q", envelope.Error.Message)
	}
	if envelope.Result.Verification != nil {
		t.Fatal("a case refused before the build produced a verification report")
	}
	if _, err := os.Stat(outParent); !os.IsNotExist(err) {
		t.Fatalf("a case refused before the build created the output parent: %v", err)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("a case refused before the build wrote the output: %v", err)
	}
}

// A rule that answers from the relation as a whole cannot be asked one record.
// The refusal happens before the build, with the subject named, so a caller does
// not read a run that asked nothing as agreement.
func TestTargetVerificationRefusesARelationWideRule(t *testing.T) {
	workspaceRoot := referenceWorkspaceForVerification(t)
	casesPath := writeVerificationCases(t, `{
	  "schemaVersion": "tei.cli.target-verification/v0",
	  "cases": [{"name": "relation answer", "record": {},
	            "expect": {"sales.order.lines.line_number_unique": "satisfied"}}]
	}`)
	// Build prepares a sibling temporary directory under the output parent.
	// Leaving that parent absent also observes whether build preparation began.
	outParent := filepath.Join(t.TempDir(), "not-created")
	outDir := filepath.Join(outParent, "app")
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", outDir,
		"-module", "example.com/verified",
		"-build", "-no-checkout",
		"-reader", "sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-rule", "sales.order.lines.line_number_unique",
		"-verify", casesPath,
	)
	if code != 2 {
		t.Fatalf("exit code=%d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument {
		t.Fatalf("error=%+v", envelope.Error)
	}
	if !strings.Contains(envelope.Error.Message, "answers from the relation as a whole") {
		t.Fatalf("message=%q", envelope.Error.Message)
	}
	if envelope.Result.Verification != nil {
		t.Fatal("a case refused before the build produced a verification report")
	}
	if _, err := os.Stat(outParent); !os.IsNotExist(err) {
		t.Fatalf("a case refused before the build created the output parent: %v", err)
	}
	if _, err := os.Stat(outDir); !os.IsNotExist(err) {
		t.Fatalf("a relation-wide case refused before the build wrote the output: %v", err)
	}
}

func TestTargetVerificationRefusesAFileItCannotRead(t *testing.T) {
	workspaceRoot := referenceWorkspaceForVerification(t)
	missing := filepath.Join(t.TempDir(), "absent.json")
	code, envelope := runTargetFailure(t,
		"-workspace", workspaceRoot,
		"-out", filepath.Join(t.TempDir(), "app"),
		"-module", "example.com/verified",
		"-build", "-no-checkout",
		"-verify", missing,
	)
	if code != 2 {
		t.Fatalf("exit code=%d, want 2", code)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeInputLoadFailed {
		t.Fatalf("error=%+v, want %s", envelope.Error, resultCodeInputLoadFailed)
	}
}

// The help names the flag the same way it names the others, so a caller that
// reads `tei target -h` can find the verification without reading the source.
func TestTargetHelpNamesTheVerificationFlag(t *testing.T) {
	var out strings.Builder
	if code, err := runTargetCommand([]string{"-h"}, &out); code != 0 || err != nil {
		t.Fatalf("-h did not answer: code=%d err=%v", code, err)
	}
	if !strings.Contains(out.String(), "-verify") {
		t.Fatalf("the help does not name -verify:\n%s", out.String())
	}
}
