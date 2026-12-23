//go:build !tei_order_only && !tei_repair_only

package main

import (
	"bufio"
	"encoding/json"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	webcomposition "tei/reference/web-composition/go-host"
)

const (
	cancelScreenReader = "sales_core/sales_core.shelf_label/list_from_label/sql/postgres"
	cancelScreenRule   = "sales.shelf_label.not_recalled"
	// cancelScreenFirstLabel is the reader's one search input. Every seeded
	// label sorts at or after it, so a cancelled row stays on the screen.
	cancelScreenFirstLabel = "SL-1"
)

// cancelScreenDeclareReader adds, to the temporary workspace only, a list query
// whose rows are shelf labels: the complete key, the row version and the
// attribute the cancel guard reads. Without the guard's attribute no Rule of
// the Workspace could be served by this reader and generation would stop.
func cancelScreenDeclareReader(t *testing.T, root string) {
	t.Helper()
	const read = "    read sales.shelf_label\n"
	guardedShelfEdit(t, root, "databases/sales-core/contracts/shelf-label.tei", read,
		read+"    query list_from_label {\n        input first_label_code type sales.label_code\n        result sales.shelf_label many\n    }\n")
	for name, content := range map[string]string{
		"shelf-label-list.tei": `contract-query-sql-realization {
    database sales_core
    contract sales_core.shelf_label
    query list_from_label
    sql postgres file "shelf-label-list.sql"
    input first_label_code -> first_label_code
    result {
        column label_code -> sales.shelf_label.label_code
        column status -> sales.shelf_label.status
        column row_version -> sales.shelf_label.version
        column recall_code -> sales.shelf_label.recall_code
    }
}
`,
		"shelf-label-list.sql": `SELECT
    label_code,
    status,
    row_version,
    recall_code
FROM public.shelf_labels
WHERE label_code >= :first_label_code
ORDER BY label_code;
`,
	} {
		full := filepath.Join(root, "databases", "sales-core", "query-realizations", name)
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// cancelScreenState is one answer of the browser adapter: what the page showed
// and which POSTs left the browser.
type cancelScreenState struct {
	OK             bool
	Failure        string
	PageErrors     []string
	OperationForms int
	OperationID    string
	ButtonVisible  bool
	ButtonEnabled  bool
	Body           map[string]string
	Selected       map[string]string
	RuleAnswer     string
	PostStatus     int
	Answer         struct{ Status, Code, Conflict string }
	Category       string
	Write          string
	Action         string
	Resend         string
	ResendAllowed  string
	RereadFailed   string
	RereadApplied  string
	Text           string
	// Posts are the POST paths of the current browser context; TotalPosts
	// counts every POST of the whole run.
	Posts      []string
	TotalPosts int
}

type cancelScreenBrowser struct {
	command  *exec.Cmd
	input    io.WriteCloser
	lines    chan string
	logPath  string
	finished bool
}

func cancelScreenStartBrowser(t *testing.T, node string) *cancelScreenBrowser {
	t.Helper()
	logPath := filepath.Join(t.TempDir(), "browser-stderr.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(node, filepath.Join("testdata", "declared_update_screen_cancel_browser.mjs"))
	command.Stderr = logFile
	input, err := command.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := command.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := command.Start(); err != nil {
		t.Fatal(err)
	}
	b := &cancelScreenBrowser{command: command, input: input, lines: make(chan string, 16), logPath: logPath}
	go func() {
		defer close(b.lines)
		scanner := bufio.NewScanner(output)
		scanner.Buffer(make([]byte, 64<<10), 1<<20)
		for scanner.Scan() {
			b.lines <- scanner.Text()
		}
	}()
	t.Cleanup(func() {
		defer func() { _ = logFile.Close() }()
		if b.finished {
			return
		}
		// A closed input makes the adapter close Chrome and exit.
		_ = input.Close()
		timer := time.AfterFunc(10*time.Second, func() { _ = command.Process.Kill() })
		defer timer.Stop()
		for range b.lines {
		}
		_ = command.Wait()
	})
	return b
}

func (b *cancelScreenBrowser) log() string {
	raw, _ := os.ReadFile(b.logPath)
	return string(raw)
}

// call sends one command and waits for its one answer. The command is never
// printed: it carries the session and CSRF credentials.
func (b *cancelScreenBrowser) call(t *testing.T, message map[string]any) cancelScreenState {
	t.Helper()
	raw, err := json.Marshal(message)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := b.input.Write(append(raw, '\n')); err != nil {
		t.Fatalf("send %v to the browser adapter: %v\n%s", message["op"], err, b.log())
	}
	select {
	case line, open := <-b.lines:
		if !open {
			t.Fatalf("the browser adapter ended during %v\n%s", message["op"], b.log())
		}
		var state cancelScreenState
		if err := json.Unmarshal([]byte(line), &state); err != nil {
			t.Fatalf("the browser adapter returned invalid JSON during %v: %v\n%s", message["op"], err, line)
		}
		if !state.OK || state.Failure != "" || len(state.PageErrors) != 0 {
			t.Fatalf("the browser adapter failed during %v: %s %v\n%s", message["op"], state.Failure, state.PageErrors, b.log())
		}
		return state
	case <-time.After(90 * time.Second):
		t.Fatalf("the browser adapter did not answer %v\n%s", message["op"], b.log())
	}
	return cancelScreenState{}
}

// finish closes Chrome and requires the adapter to exit successfully.
func (b *cancelScreenBrowser) finish(t *testing.T) cancelScreenState {
	t.Helper()
	state := b.call(t, map[string]any{"op": "quit"})
	_ = b.input.Close()
	timer := time.AfterFunc(10*time.Second, func() { _ = b.command.Process.Kill() })
	defer timer.Stop()
	for line := range b.lines {
		t.Errorf("unexpected browser adapter output: %s", line)
	}
	b.finished = true
	if err := b.command.Wait(); err != nil {
		t.Fatalf("browser adapter: %v\n%s", err, b.log())
	}
	return state
}

// The application is generated and built by the normal `tei target` command,
// the reference Host is its normally built separate binary, and a real Chrome
// presses the visible submit button of the generated screen. The cancel
// transition requires a stored value to be absent. Every row is compared on
// the test's own connection before and after each click.
func TestGuardedShelfCancelFromTheGeneratedScreenInARealBrowser(t *testing.T) {
	if os.Getenv("TEI_TEST_POSTGRES_DSN") == "" {
		t.Skip("TEI_TEST_POSTGRES_DSN is unset; the generated screen's cancel was not observed")
	}
	// With a database, a missing browser is a broken run, not a skip.
	playwrightRoot := os.Getenv("TEI_GUIDE_PLAYWRIGHT_ROOT")
	if playwrightRoot == "" {
		t.Fatal("TEI_GUIDE_PLAYWRIGHT_ROOT is unset")
	}
	playwrightRoot, err := filepath.Abs(playwrightRoot)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(playwrightRoot, "node_modules", "playwright-core", "index.mjs")); err != nil {
		t.Fatalf("playwright-core: %v", err)
	}
	browserName := os.Getenv("TEI_VIEW_BROWSER_BINARY")
	if browserName == "" {
		t.Fatal("TEI_VIEW_BROWSER_BINARY is unset")
	}
	browserPath, err := exec.LookPath(browserName)
	if err != nil {
		t.Fatalf("TEI_VIEW_BROWSER_BINARY: %v", err)
	}
	browserPath, err = filepath.Abs(browserPath)
	if err != nil {
		t.Fatal(err)
	}
	node, err := exec.LookPath("node")
	if err != nil {
		t.Fatalf("node: %v", err)
	}

	// Seeded rows are guardedShelfRows; the workspace is a temporary copy.
	f := guardedShelfSetup(t, false)
	cancelScreenDeclareReader(t, f.root)
	hostBinary := guardedShelfBuild(t, "first-web-target", "./tools/reference-first-web-target")
	cli := guardedShelfBuild(t, "tei", "./cmd/tei")

	hostAddress := freeLoopbackAddress(t)
	dest := filepath.Join(t.TempDir(), "app")
	out, err := exec.Command(cli, "target",
		"-workspace", f.root, "-out", dest, "-module", "example.com/shelf-cancel-screen",
		"-reader", cancelScreenReader,
		"-operation", guardedShelfOperation, "-build", "-no-checkout",
	).CombinedOutput()
	if err != nil {
		t.Fatalf("normal tei target -operation: %v\n%s", err, out)
	}
	var envelope struct {
		Result struct {
			BinaryPath string
			Reader     string
			Rules      []struct{ ID string }
		}
	}
	if err := json.Unmarshal(out, &envelope); err != nil || envelope.Result.BinaryPath == "" {
		t.Fatalf("normal tei target answer: %v\n%s", err, out)
	}
	if envelope.Result.Reader != cancelScreenReader || len(envelope.Result.Rules) != 1 || envelope.Result.Rules[0].ID != cancelScreenRule {
		t.Fatalf("normal tei target chose an unexpected reader or Rules: %s", out)
	}
	generated, err := os.ReadFile(filepath.Join(dest, envelope.Result.BinaryPath))
	if err != nil {
		t.Fatal(err)
	}
	appBinary := filepath.Join(t.TempDir(), "app.exe")
	if err := os.WriteFile(appBinary, generated, 0o700); err != nil {
		t.Fatal(err)
	}
	appAddress := freeLoopbackAddress(t)
	app := exec.Command(appBinary, "-serve")
	app.Env = append(os.Environ(),
		"TEI_TARGET_ADDR="+appAddress,
		"TEI_TARGET_PG_DSN="+os.Getenv("TEI_TEST_POSTGRES_DSN"),
		"TEI_TARGET_HOST_URL=http://"+hostAddress,
	)
	guardedShelfStart(t, appAddress, app)
	host := exec.Command(hostBinary, f.hostArgs(t, f.root, hostAddress)...)
	host.Env = append(os.Environ(), "TEI_WEB_READ_PG_DSN="+guardedShelfHostDSN())
	guardedShelfStart(t, hostAddress, host)

	page := cancelScreenStartBrowser(t, node)
	page.call(t, map[string]any{
		"op": "start", "base": "http://" + appAddress,
		"browser": browserPath, "playwrightRoot": playwrightRoot,
	})

	// The expectations below are written by hand from the declaration and from
	// the classification in internal/targetgen/screen.go.
	moved := strings.Replace(guardedShelfRows, "(SL-2,approved,1,)", "(SL-2,approved,2,)", 1)
	cancelled := strings.Replace(moved, "(SL-1,approved,1,)", "(SL-1,cancelled,2,)", 1)
	if moved == guardedShelfRows || cancelled == moved {
		t.Fatalf("the expected rows do not differ from the seed: %s", guardedShelfRows)
	}
	// A refusal that depends on the stored row or on current permission does
	// not prove that an earlier resend of the same POST wrote nothing, so the
	// screen states not-established.
	const (
		rejected = "拒否: この応答の処理では書き込んでいません。"
		conflict = "既知の競合: この応答の処理では書き込んでいません。"
		applied  = "確定: 操作は確定しました。"
	)
	cases := []struct {
		name, subject, label   string
		recall, ruleAnswer     string
		versionMoves           bool
		status                 int
		answerStatus, code     string
		answerConflict         string
		category, write        string
		action, resend, text   string
		rowsBefore, rowsResult string
	}{
		{name: "subject without permission", subject: "viewer", label: "SL-1", recall: "NULL", ruleAnswer: "satisfied",
			status: 403, answerStatus: "rejected", code: "COMMAND_UNAUTHORIZED",
			category: "known-rejection", write: "not-established", action: "check-input", resend: "never", text: rejected,
			rowsBefore: guardedShelfRows, rowsResult: guardedShelfRows},
		{name: "target without permission", subject: "editor", label: "SL-7", recall: "NULL", ruleAnswer: "satisfied",
			status: 403, answerStatus: "rejected", code: "COMMAND_UNAUTHORIZED",
			category: "known-rejection", write: "not-established", action: "check-input", resend: "never", text: rejected,
			rowsBefore: guardedShelfRows, rowsResult: guardedShelfRows},
		{name: "precondition does not hold", subject: "editor", label: "SL-3", recall: "R-1", ruleAnswer: "not-satisfied",
			status: 422, answerStatus: "rejected", code: "TRANSITION_GUARD_NOT_SATISFIED",
			category: "known-rejection", write: "not-established", action: "check-input", resend: "never", text: rejected,
			rowsBefore: guardedShelfRows, rowsResult: guardedShelfRows},
		{name: "stale version", subject: "editor", label: "SL-2", recall: "NULL", ruleAnswer: "satisfied", versionMoves: true,
			status: 409, answerStatus: "rejected", code: "SAVE_EXPECTED_STATE_CONFLICT", answerConflict: "row-version",
			category: "known-conflict", write: "not-established", action: "reread-target-then-new-operation",
			resend: "after-reread-and-new-operation", text: conflict,
			rowsBefore: guardedShelfRows, rowsResult: moved},
		// Last: it shows that the same screen, Host and button do write.
		{name: "precondition holds", subject: "editor", label: "SL-1", recall: "NULL", ruleAnswer: "satisfied",
			status: 200, answerStatus: "applied",
			category: "confirmed", write: "applied-confirmed", action: "none", resend: "never", text: applied,
			rowsBefore: moved, rowsResult: cancelled},
	}

	shown := func(label, status, version, recall string) map[string]string {
		return map[string]string{
			"sales.shelf_label.label_code":  label,
			"sales.shelf_label.status":      status,
			"sales.shelf_label.version":     version,
			"sales.shelf_label.recall_code": recall,
		}
	}
	submits := 0
	for _, c := range cases {
		issued, err := f.csrf.Issue(webcomposition.Principal{
			ProviderID: normalStartHostProvider, Issuer: normalStartHostIssuer,
			Subject: c.subject, PrincipalID: "principal-" + c.subject,
		})
		if err != nil {
			t.Fatal(err)
		}
		f.unchanged(t, c.name+": before the page", c.rowsBefore)
		opened := page.call(t, map[string]any{
			"op": "open", "first": cancelScreenFirstLabel, "label": c.label,
			"headers": map[string]string{
				normalStartHostHeader: normalStartToken(t, f.key, c.subject),
				"X-CSRF-Token":        issued.Token,
			},
			"cookie": map[string]string{"name": issued.Cookie.Name, "value": issued.Cookie.Value},
		})
		if opened.OperationForms != 1 || opened.OperationID != guardedShelfOperation || !opened.ButtonVisible || !opened.ButtonEnabled {
			t.Fatalf("%s: the screen does not offer the cancel: %+v", c.name, opened)
		}
		if want := map[string]string{"label_code": c.label, "expectedVersion": "1"}; !maps.Equal(opened.Body, want) {
			t.Fatalf("%s: request material = %v, want %v", c.name, opened.Body, want)
		}
		if want := shown(c.label, "approved", "1", c.recall); !maps.Equal(opened.Selected, want) || opened.RuleAnswer != c.ruleAnswer {
			t.Fatalf("%s: selected row = %v answer %q, want %v %q", c.name, opened.Selected, opened.RuleAnswer, want, c.ruleAnswer)
		}
		if len(opened.Posts) != 0 || opened.TotalPosts != submits {
			t.Fatalf("%s: opening the screen posted: %v total=%d", c.name, opened.Posts, opened.TotalPosts)
		}
		if c.versionMoves {
			result, err := f.other.Exec(`update public.shelf_labels set row_version = 2 where label_code = $1`, c.label)
			if err != nil {
				t.Fatal(err)
			}
			if n, err := result.RowsAffected(); err != nil || n != 1 {
				t.Fatalf("%s: moved %d rows: %v", c.name, n, err)
			}
			f.unchanged(t, c.name+": before the click", c.rowsResult)
		} else {
			f.unchanged(t, c.name+": before the click", c.rowsBefore)
		}

		got := page.call(t, map[string]any{"op": "submit"})
		submits++
		f.unchanged(t, c.name+": after the click", c.rowsResult)
		if got.PostStatus != c.status || got.Answer.Status != c.answerStatus || got.Answer.Code != c.code || got.Answer.Conflict != c.answerConflict {
			t.Fatalf("%s: answer = %d %+v, want %d %s %s %s", c.name, got.PostStatus, got.Answer, c.status, c.answerStatus, c.code, c.answerConflict)
		}
		if got.Category != c.category || got.Write != c.write || got.Action != c.action || got.Resend != c.resend ||
			got.ResendAllowed != "false" || got.RereadFailed != "false" || got.ButtonEnabled {
			t.Fatalf("%s: screen result = %+v, want category=%s write=%s action=%s resend=%s", c.name, got, c.category, c.write, c.action, c.resend)
		}
		if !strings.HasPrefix(got.Text, c.text) {
			t.Fatalf("%s: screen text = %q, want it to start with %q", c.name, got.Text, c.text)
		}
		if !slices.Equal(got.Posts, []string{guardedShelfRoute}) || got.TotalPosts != submits {
			t.Fatalf("%s: POSTs = %v total=%d, want one to %s, total %d", c.name, got.Posts, got.TotalPosts, guardedShelfRoute, submits)
		}
		if c.category != "confirmed" {
			if got.RereadApplied != "false" {
				t.Fatalf("%s: a refused operation refreshed the row: %+v", c.name, got)
			}
			continue
		}
		after := shown(c.label, "cancelled", "2", c.recall)
		if got.RereadApplied != "true" || !maps.Equal(got.Selected, after) {
			t.Fatalf("%s: reread row = %v applied=%s, want %v", c.name, got.Selected, got.RereadApplied, after)
		}
		reloaded := page.call(t, map[string]any{"op": "reload"})
		if !maps.Equal(reloaded.Selected, after) {
			t.Fatalf("%s: reloaded row = %v, want %v", c.name, reloaded.Selected, after)
		}
		if !slices.Equal(reloaded.Posts, []string{guardedShelfRoute}) || reloaded.TotalPosts != submits {
			t.Fatalf("%s: reload posted again: %v total=%d", c.name, reloaded.Posts, reloaded.TotalPosts)
		}
		f.unchanged(t, c.name+": after the reload", c.rowsResult)
	}
	if last := page.finish(t); submits != len(cases) || last.TotalPosts != submits {
		t.Fatalf("POSTs = %d after %d clicks in %d cases", last.TotalPosts, submits, len(cases))
	}
	f.unchanged(t, "after the browser closed", cancelled)
}
