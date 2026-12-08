package workspace

import (
	"tei/internal/settingstartup"
	"tei/internal/syntax"
)

// SettingsStartupInput は settingstartup.Run に渡す宣言の写しを Result から作る。
func (r Result) SettingsStartupInput() settingstartup.Input {
	// 空の Result は frozen World と区別できないので未ロード扱い (従来どおり)。
	in := settingstartup.Input{Loaded: len(r.ManagedFiles) > 0 || r.Identity().Name != ""}
	if !in.Loaded {
		return in
	}
	for _, sheet := range r.SettingsSheets {
		if sheet.Owner == syntax.SettingOwnerDesign {
			in.DesignSheets++
		}
	}
	operations, err := r.OperationSheets()
	in.OperationSheets, in.OperationError = len(operations), err
	in.OperationDeclarations = operations
	in.EnvironmentSheets = r.EnvironmentSheets()
	in.MessageDeclarations = r.ProjectMessageTables()
	return in
}
