package workspace

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 空の Result は未ロード、各 owner 1 シートの Workspace は件数が合う。
func TestSettingsStartupInput(t *testing.T) {
	if (Result{}).SettingsStartupInput().Loaded {
		t.Fatal("空の Result が Loaded になった")
	}
	loaded, err := Load(operationSettingsWorkspace(t, operationSettingsDocument))
	if err != nil {
		t.Fatal(err)
	}
	in := loaded.SettingsStartupInput()
	if !in.Loaded || in.DesignSheets != 1 || in.OperationSheets != 1 ||
		len(in.EnvironmentSheets) != 1 || in.OperationError != nil {
		t.Fatalf("in=%+v", in)
	}
}

// A domain type reaches the runtime reader as the standard type it stands for,
// with the values it allows; the reader knows no Workspace type.
func TestEnvironmentSheetsFollowTypeAliases(t *testing.T) {
	root := operationSettingsWorkspace(t, "# 設定\n\n"+
		"<!-- tei: settings app.mode owner=environment refresh=restart -->\n"+
		"| setting | type | required | initial |\n| --- | --- | --- | --- |\n"+
		"| mode | sales.start_mode | yes | |\n")
	if err := os.WriteFile(filepath.Join(root, "semantic", "sales", "types.tei"),
		[]byte("namespace sales\ntype base_mode from std.text values { \"normal\" \"readonly\" }\ntype start_mode from sales.base_mode\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	loaded, err := Load(root)
	if err != nil {
		t.Fatal(err)
	}
	setting := loaded.EnvironmentSheets()[0].Settings[0]
	if setting.Type != "std.text" || strings.Join(setting.Values, ",") != "normal,readonly" {
		t.Fatalf("setting=%+v", setting)
	}
}
