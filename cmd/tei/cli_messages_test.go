package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// messagesResponse is the envelope the CLI emits for messages.
type messagesResponse struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Result        *struct {
		Tables []struct {
			Sheet     string `json:"sheet"`
			Delegated bool   `json:"delegated"`
			Refresh   string `json:"refresh"`
			File      string `json:"file"`
			Languages []struct {
				Tag      string `json:"tag"`
				Editable bool   `json:"editable"`
			} `json:"languages"`
			Messages []struct {
				ID    string            `json:"id"`
				Kind  string            `json:"kind"`
				Texts map[string]string `json:"texts"`
			} `json:"messages"`
		} `json:"tables"`
		Workspace *struct {
			Name string `json:"name"`
		} `json:"workspace"`
		AuthorityLimits []string `json:"authorityLimits"`
	} `json:"result"`
	Error *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// messagesWorkspaceWithTables writes a Workspace whose message document is the
// argument. The CLI tests deliberately do not use reference/workspace: that
// Workspace's Model Revision is pinned by historical fixtures, so adding a
// document there would move their baselines for a reason unrelated to them.
func messagesWorkspaceWithTables(t *testing.T, document string) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"tei.workspace.yaml": "workspace: messages_cli\nformatVersion: 1\nsources:\n  - semantic\nlanguages:\n  - tei.authoring/v1\n",
	}
	if document != "" {
		files["semantic/sales/messages.tei.md"] = document
	}
	for name, content := range files {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

const messagesCLIDocument = "# メッセージ\n\n" +
	"<!-- tei: messages sales.design_messages -->\n" +
	"| id | kind | text@ja | text@en |\n" +
	"| --- | --- | --- | --- |\n" +
	"| sales.out_of_stock | rejected | 在庫が{shortage}個足りません | {shortage} item(s) short |\n" +
	"\n" +
	"<!-- tei: messages sales.oper_messages editable=text@ja refresh=1m -->\n" +
	"| id | kind | text@ja | text@en |\n" +
	"| --- | --- | --- | --- |\n" +
	"| sales.conflict | conflict | 他の人が先に更新しました | Someone else updated this first |\n"

func runMessages(t *testing.T, workspace string) (int, messagesResponse) {
	t.Helper()
	var out bytes.Buffer
	code, err := messagesJSON(&out, workspace, "", 0)
	if err != nil {
		t.Fatalf("messagesJSON returned an error: %v", err)
	}
	var decoded messagesResponse
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("messages did not emit JSON: %v\n%s", err, out.String())
	}
	return code, decoded
}

// The message tables are projected with the delegation each mark declared.
func TestMessagesProjectsMessageTables(t *testing.T) {
	code, response := runMessages(t, messagesWorkspaceWithTables(t, messagesCLIDocument))
	if code != 0 {
		t.Fatalf("exit=%d, want 0: %+v", code, response.Error)
	}
	if !response.OK || response.Result == nil {
		t.Fatalf("response=%+v", response)
	}
	if response.SchemaVersion != "tei.cli.messages/v0" {
		t.Fatalf("schemaVersion=%q", response.SchemaVersion)
	}
	if len(response.Result.Tables) != 2 {
		t.Fatalf("tables=%d, want 2: %+v", len(response.Result.Tables), response.Result.Tables)
	}
	bySheet := map[string]struct {
		delegated bool
		refresh   string
	}{}
	for _, table := range response.Result.Tables {
		bySheet[table.Sheet] = struct {
			delegated bool
			refresh   string
		}{table.Delegated, table.Refresh}
	}
	design, ok := bySheet["sales.design_messages"]
	if !ok {
		t.Fatalf("sales.design_messages is missing: %+v", bySheet)
	}
	if design.delegated || design.refresh != "" {
		t.Errorf("design messages delegated=%v refresh=%q", design.delegated, design.refresh)
	}
	oper, ok := bySheet["sales.oper_messages"]
	if !ok {
		t.Fatalf("sales.oper_messages is missing: %+v", bySheet)
	}
	if !oper.delegated || oper.refresh != "1m" {
		t.Errorf("oper delegated=%v refresh=%q", oper.delegated, oper.refresh)
	}
}

// A delegated message keeps its identity and kind as design definitions; only
// the text column named in the mark is editable.
func TestMessagesReportsOnlyTheDelegatedColumn(t *testing.T) {
	_, response := runMessages(t, messagesWorkspaceWithTables(t, messagesCLIDocument))
	if response.Result == nil {
		t.Fatalf("no result: %+v", response.Error)
	}
	var found bool
	for _, table := range response.Result.Tables {
		if table.Sheet != "sales.oper_messages" {
			continue
		}
		found = true
		if len(table.Languages) != 2 {
			t.Fatalf("languages=%+v", table.Languages)
		}
		if table.Languages[0].Tag != "ja" || !table.Languages[0].Editable {
			t.Errorf("text@ja is not the delegated column: %+v", table.Languages[0])
		}
		if table.Languages[1].Tag != "en" || table.Languages[1].Editable {
			t.Errorf("text@en should be design-owned: %+v", table.Languages[1])
		}
		if len(table.Messages) != 1 {
			t.Fatalf("messages=%+v", table.Messages)
		}
		message := table.Messages[0]
		if message.ID != "sales.conflict" || message.Kind != "conflict" {
			t.Errorf("message=%+v", message)
		}
		if message.Texts["ja"] == "" || message.Texts["en"] == "" {
			t.Errorf("texts=%+v", message.Texts)
		}
	}
	if !found {
		t.Fatal("sales.oper_messages was not projected")
	}
}

// The projection states what it is not, every time.
func TestMessagesStatesItsAuthorityLimits(t *testing.T) {
	_, response := runMessages(t, messagesWorkspaceWithTables(t, messagesCLIDocument))
	if response.Result == nil {
		t.Fatalf("no result: %+v", response.Error)
	}
	if len(response.Result.AuthorityLimits) == 0 {
		t.Fatal("no authorityLimits were reported")
	}
	joined := strings.Join(response.Result.AuthorityLimits, "\n")
	for _, want := range []string{"no current translated text", "display resource", "read-only", "authoring candidate"} {
		if !strings.Contains(joined, want) {
			t.Errorf("authorityLimits does not state %q:\n%s", want, joined)
		}
	}
}

// A Workspace with no message table projects an empty list, not a failure.
func TestMessagesWithNoTablesIsEmpty(t *testing.T) {
	code, response := runMessages(t, messagesWorkspaceWithTables(t, ""))
	if code != 0 {
		t.Fatalf("exit=%d, want 0: %+v", code, response.Error)
	}
	if response.Result == nil {
		t.Fatalf("no result: %+v", response.Error)
	}
	if len(response.Result.Tables) != 0 {
		t.Fatalf("tables=%+v, want none", response.Result.Tables)
	}
}

// A malformed placeholder stops the Load, and the command reports a load
// failure rather than an empty result.
func TestMessagesReportsABadPlaceholderAsALoadFailure(t *testing.T) {
	broken := strings.Replace(messagesCLIDocument, "在庫が{shortage}個足りません", "在庫が{shortage個足りません", 1)
	var out bytes.Buffer
	code, err := messagesJSON(&out, messagesWorkspaceWithTables(t, broken), "", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	var decoded messagesResponse
	if err := json.Unmarshal(out.Bytes(), &decoded); err != nil {
		t.Fatalf("the failure was not JSON: %v\n%s", err, out.String())
	}
	if decoded.Error == nil || decoded.Error.Code != "WORKSPACE_LOAD_FAILED" {
		t.Fatalf("error=%+v, want WORKSPACE_LOAD_FAILED", decoded.Error)
	}
}

// messages requires -workspace and refuses -world.
func TestMessagesRequiresWorkspace(t *testing.T) {
	var out bytes.Buffer
	code, err := messagesJSON(&out, "", "", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if !strings.Contains(out.String(), "requires -workspace") {
		t.Fatalf("the failure did not name the flag: %s", out.String())
	}

	out.Reset()
	code, err = messagesJSON(&out, "somewhere", "world.json", 0)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2 for -world", code)
	}
}

// messages takes no positional arguments.
func TestMessagesRefusesPositionalArguments(t *testing.T) {
	var out bytes.Buffer
	code, err := messagesJSON(&out, messagesWorkspaceWithTables(t, messagesCLIDocument), "", 1)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != 2 {
		t.Fatalf("exit=%d, want 2", code)
	}
	if !strings.Contains(out.String(), "does not accept positional arguments") {
		t.Fatalf("the failure did not name the cause: %s", out.String())
	}
}
