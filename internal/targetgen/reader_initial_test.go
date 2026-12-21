package targetgen

import (
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/realization"
	"tei/internal/syntax"
	"tei/internal/workspace"
)

func initialSettingsFixture() workspace.Result {
	return workspace.Result{SettingsSheets: []workspace.SettingsSheet{{
		Sheet:   "sales.order_list",
		Owner:   syntax.SettingOwnerEnvironment,
		Refresh: syntax.SettingRefreshRestart,
		Settings: []workspace.SettingDefinition{
			{Name: "businessDate", TypeName: core.CanonicalID("std.date"), Required: true},
			{Name: "fromOffsetDays", TypeName: core.CanonicalID("std.integer"), Required: true},
		},
	}}}
}

func initialReaderFixture() *Reader {
	return &Reader{
		ID: "sales_core/sales_core.order/find_open/sql/postgres",
		Inputs: []ReaderInput{{
			Input:     "from",
			Parameter: "from",
			Initial: &realization.ContractQueryInputInitial{
				DateSetting:         "businessDate",
				SubtractDaysSetting: "fromOffsetDays",
			},
		}},
	}
}

func TestValidateReaderInputInitialsAcceptsTheRequiredEnvironmentSettings(t *testing.T) {
	if err := validateReaderInputInitials(initialSettingsFixture(), initialReaderFixture()); err != nil {
		t.Fatalf("the explicit environment settings were refused: %v", err)
	}
}

func TestValidateReaderInputInitialsRefusesDeclarationsThatCannotSeedAScreen(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*workspace.Result)
	}{
		{"missing setting", func(w *workspace.Result) {
			w.SettingsSheets[0].Settings = w.SettingsSheets[0].Settings[1:]
		}},
		{"duplicate setting", func(w *workspace.Result) {
			w.SettingsSheets = append(w.SettingsSheets, w.SettingsSheets[0])
		}},
		{"design owner", func(w *workspace.Result) {
			w.SettingsSheets[0].Owner = syntax.SettingOwnerDesign
		}},
		{"operation refresh", func(w *workspace.Result) {
			w.SettingsSheets[0].Refresh = "5m"
		}},
		{"optional setting", func(w *workspace.Result) {
			w.SettingsSheets[0].Settings[0].Required = false
		}},
		{"secret setting", func(w *workspace.Result) {
			w.SettingsSheets[0].Settings[0].Secret = true
		}},
		{"wrong date type", func(w *workspace.Result) {
			w.SettingsSheets[0].Settings[0].TypeName = "std.text"
		}},
		{"wrong offset type", func(w *workspace.Result) {
			w.SettingsSheets[0].Settings[1].TypeName = "std.decimal"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := initialSettingsFixture()
			tc.mutate(&w)
			if err := validateReaderInputInitials(w, initialReaderFixture()); err == nil {
				t.Fatal("a declaration that cannot safely supply the screen initial was accepted")
			}
		})
	}
}

func TestValidateReaderInputInitialsNeedsBothSettingNames(t *testing.T) {
	reader := initialReaderFixture()
	reader.Inputs[0].Initial.SubtractDaysSetting = ""
	if err := validateReaderInputInitials(initialSettingsFixture(), reader); err == nil || !strings.Contains(err.Error(), "without both setting names") {
		t.Fatalf("an incomplete setting reference was accepted: %v", err)
	}
}
