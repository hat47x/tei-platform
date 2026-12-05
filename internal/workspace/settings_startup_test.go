package workspace

import "testing"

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
