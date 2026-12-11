//go:build !tei_order_only && !tei_repair_only

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The human walkthrough must display the Rule added in step 3. Reading the
// untouched reference Workspace in step 5 used to show the old answers even
// though both commands were individually valid. Keep the instructions aligned
// with the same edited Workspace and PostgreSQL-backed Web entry as the
// before/after HTTP + Chrome acceptance test.
func TestFirstChangeWalkthroughWebUsesEditedWorkspace(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "first-change.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	// A fresh Workspace must be created for each attempt: copying into an
	// existing fixed directory silently nests the source and can make a later
	// test read a previously edited Rule rather than the selected Source.
	for _, required := range []string{
		`TEI_FIRST_WORKSPACE="$(mktemp -d)"`,
		`cp -R reference/workspace/. "$TEI_FIRST_WORKSPACE/"`,
		`./tei view -workspace "$TEI_FIRST_WORKSPACE" -application order_entry`,
		`>> "$TEI_FIRST_WORKSPACE/tei.workspace.yaml"`,
		`"$TEI_FIRST_WORKSPACE/semantic/sales/"`,
		`"$TEI_FIRST_WORKSPACE/applications/order-entry/application.tei"`,
		`./tei validate -workspace "$TEI_FIRST_WORKSPACE"`,
	} {
		if !strings.Contains(doc, required) {
			t.Errorf("the walkthrough lost the same fresh Workspace at %q", required)
		}
	}
	if strings.Contains(doc, "/tmp/my-workspace") {
		t.Fatal("the walkthrough reused a fixed path that can contain a previous attempt")
	}
	// The guide builds ./tei, not an executable installed in the user's PATH.
	// A bare 'tei desired-schema' used to fail for a first-time reader even
	// when the Go integration test (which calls the binary by full path) passed.
	setup := strings.SplitN(doc, "## 1. 作業領域の写しを作る", 2)[0]
	if !strings.Contains(setup, "go build -o tei ./cmd/tei") ||
		!strings.Contains(setup, "リポジトリのルートディレクトリ") ||
		!strings.Contains(setup, "./tei desired-schema -workspace reference/workspace") ||
		strings.Contains(setup, "\ntei desired-schema ") {
		t.Fatal("step 0 did not use the locally built ./tei executable")
	}
	// psql normally continues after an error in a SQL file unless
	// ON_ERROR_STOP is set. Accept either a standalone fail-fast seed
	// invocation or the stricter single transaction that applies both the
	// generated schema and seed together. The latter also prevents a failed
	// generator from being hidden by the final process of a shell pipeline.
	separateSeed := strings.Contains(setup, `psql "$TEI_VIEW_PG_DSN" -v ON_ERROR_STOP=1 -f testdata/destination-order-change/seed.sql`)
	atomicSeed := strings.Contains(setup, `psql "$TEI_VIEW_PG_DSN" -v ON_ERROR_STOP=1 -1`) &&
		strings.Contains(setup, `-f "$schema_sql"`) &&
		strings.Contains(setup, `-f testdata/destination-order-change/seed-orders.sql`) &&
		strings.Contains(setup, `-f testdata/destination-order-change/seed.sql`)
	if !separateSeed && !atomicSeed {
		t.Fatal("step 0 can continue after a seed SQL failure instead of refusing the walkthrough")
	}
	parts := strings.SplitN(doc, "## 5. Webの画面で同じ答えを見る", 2)
	if len(parts) != 2 {
		t.Fatal("Web walkthrough step 5 was not found")
	}
	sections := strings.SplitN(parts[1], "## 補足　参照フォームで認証と一意性を確かめる", 2)
	if len(sections) != 2 || strings.Contains(sections[0], "tools/") {
		t.Fatal("step 5 must run independently of the reference form")
	}
	for _, required := range []string{
		`./tei target -workspace "$TEI_FIRST_WORKSPACE"`, "-build", "-reader sales_core/sales_core.order_line/find_by_order/sql/postgres",
		"-rule sales.order_line.quantity_positive", "-rule sales.order_line.unit_price_positive",
		`export TEI_TARGET_PG_DSN="$TEI_VIEW_PG_DSN"`, "TEI_TARGET_ADDR=127.0.0.1:8080", `"$work/app" -serve`,
	} {
		if !strings.Contains(sections[0], required) {
			t.Errorf("generated screen step omitted %q", required)
		}
	}
	webStep := strings.SplitN(sections[1], "## 6.", 2)[0]
	for _, required := range []string{
		"export TEI_WEB_READ_PG_DSN=",
		`-workspace "$TEI_FIRST_WORKSPACE" -application order_entry`,
		"-serve-read-from-db",
		"sales.order_line.unit_price_positive",
		"sales.order.lines.line_number_unique",
		"`not-satisfied`",
		"`satisfied`",
	} {
		if !strings.Contains(webStep, required) {
			t.Errorf("the Web walkthrough omitted %q", required)
		}
	}
	if strings.Contains(webStep, "-workspace reference/workspace") {
		t.Fatal("step 5 would read the unchanged Workspace instead of the added Rule")
	}
	if strings.Contains(webStep, "-read-pg-dsn") {
		t.Fatal("step 5 documents a removed DB connection flag")
	}
	for _, required := range []string{
		"`Login ID`", "`legacy-order-editor`",
		"`Credential`", "`editor-secret`",
		"`Browse from`", "`2026-09-01T00:00:00Z`",
		"`Selected row`", "`0`",
		"本番用の認証情報ではない",
	} {
		if !strings.Contains(webStep, required) {
			t.Errorf("the browser instructions omit %q", required)
		}
	}
}

// Execute the printed step in an ordinary shell without errexit. Stub cp so
// the failing mktemp case can never copy into the real root directory.
func TestFirstChangeWorkspaceCopyStopsOnSetupFailure(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the guide uses a POSIX shell")
	}
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "first-change.md"))
	if err != nil {
		t.Fatal(err)
	}
	parts := strings.SplitN(string(raw), "## 1. 作業領域の写しを作る", 2)
	if len(parts) != 2 {
		t.Fatal("step 1 not found")
	}
	step := strings.SplitN(parts[1], "## 2. 明細を読み、規則の答えを見る", 2)[0]
	blocks := strings.SplitN(step, "```bash\n", 2)
	if len(blocks) != 2 {
		t.Fatal("step 1 shell block not found")
	}
	block := strings.SplitN(blocks[1], "\n```", 2)[0]
	for _, tc := range []struct {
		name, mktemp, cp string
		wantCopy         bool
	}{
		{"mktemp fails", "exit 73\n", "exit 0\n", false},
		{"mktemp returns empty", "exit 0\n", "exit 0\n", false},
		{"copy fails", "printf '%s\\n' \"$TEST_ROOT\"\n", "exit 74\n", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			bin := filepath.Join(root, "bin")
			if err := os.Mkdir(bin, 0o755); err != nil {
				t.Fatal(err)
			}
			for name, script := range map[string]string{
				"mktemp": tc.mktemp,
				"cp":     "printf '%s\\n' \"$@\" > \"$TEST_COPY\"\n" + tc.cp,
			} {
				if err := os.WriteFile(filepath.Join(bin, name), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			copied := filepath.Join(root, "copy-arguments")
			// The appended check preserves the block's exit status and also
			// rejects an exported stale or partially created workspace.
			script := block + "\nstatus=$?\n[ -z \"${TEI_FIRST_WORKSPACE+x}\" ] || exit 99\nexit \"$status\"\n"
			cmd := exec.Command("sh", "-c", script)
			cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "TEST_ROOT="+root, "TEST_COPY="+copied, "TEI_FIRST_WORKSPACE="+filepath.Join(root, "stale"))
			output, err := cmd.CombinedOutput()
			if err == nil || !strings.Contains(string(output), "作業領域の作成に失敗しました") {
				t.Fatalf("expected setup refusal: %v: %s", err, output)
			}
			if exitErr, ok := err.(*exec.ExitError); !ok || exitErr.ExitCode() != 1 {
				t.Fatalf("expected failure with workspace unset: %v", err)
			}
			_, statErr := os.Stat(copied)
			if tc.wantCopy && statErr != nil {
				t.Fatalf("copy failure was not exercised: %v", statErr)
			}
			if !tc.wantCopy && !os.IsNotExist(statErr) {
				t.Fatalf("copy ran after mktemp failure: %v", statErr)
			}
		})
	}
}
