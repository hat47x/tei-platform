package targetgen

import (
	"strings"
	"testing"

	"tei/internal/application"
	"tei/internal/core"
	"tei/internal/database"
	"tei/internal/ir"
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
			Initial: &application.FilterInitial{
				DateSetting:         "businessDate",
				SubtractDaysSetting: "fromOffsetDays",
			},
		}},
	}
}

func initialFilterWorkspace() workspace.Result {
	w := initialSettingsFixture()
	w.World = ir.World{Databases: []database.Database{{
		ID: "sales_core",
		Contracts: []database.Contract{{
			ID: "sales_core.order",
			Queries: []database.QueryContract{{
				Name:   "find_open",
				Inputs: []database.QueryInput{{Name: "from", Type: "std.date"}},
			}},
		}},
	}}, Applications: []application.Application{{
		ID: "order_entry",
		Patterns: []application.Pattern{{
			ID:   "order_entry.find_open",
			Kind: application.PatternBrowse,
			Filters: []application.Filter{{
				Attribute: "sales.order.ordered_on",
				Operators: []string{"ge"},
				Parameter: "from",
				Initial: &application.FilterInitial{
					DateSetting:         "businessDate",
					SubtractDaysSetting: "fromOffsetDays",
				},
			}},
		}},
	}}}
	return w
}

// The Filter owns the initial value; the Query input name is the binding key,
// even when its physical SQL parameter has another spelling.
func TestBindReaderInputInitialsBindsAScreenInputByQueryInputName(t *testing.T) {
	reader := &Reader{
		ID:       "reader/screen",
		Database: "sales_core",
		Contract: "sales_core.order",
		Query:    "find_open",
		Inputs:   []ReaderInput{{Input: "from", Parameter: "p_from"}},
	}
	if err := bindReaderInputInitials(initialFilterWorkspace(), Resources{}.rootType, reader, "order_entry.find_open"); err != nil {
		t.Fatalf("the explicit screen binding was refused: %v", err)
	}
	if reader.Inputs[0].Initial == nil || reader.Inputs[0].Initial.DateSetting != "businessDate" {
		t.Fatalf("the Filter initial was not bound to the reader input: %#v", reader.Inputs[0])
	}
}

func TestBindReaderInputInitialsLeavesTheQueryUnboundWithoutTheScreenOption(t *testing.T) {
	reader := &Reader{ID: "reader/screen", Inputs: []ReaderInput{{Input: "from", Parameter: "p_from"}}}
	if err := bindReaderInputInitials(initialFilterWorkspace(), Resources{}.rootType, reader, ""); err != nil {
		t.Fatalf("an omitted screen binding was refused: %v", err)
	}
	if reader.Inputs[0].Initial != nil {
		t.Fatalf("a Filter initial reached the reader without an explicit screen binding: %#v", reader.Inputs[0])
	}
}

func TestBindReaderInputInitialsRefusesAmbiguousOrMissingScreenBindings(t *testing.T) {
	for _, tc := range []struct {
		name     string
		pattern  string
		reader   *Reader
		wantText string
	}{
		{"unknown pattern", "order_entry.missing", initialReaderFixture(), "not a declared application pattern"},
		{"pattern is not browse", "order_entry.find_open", initialReaderFixture(), "not browse"},
		{"reader does not take parameter", "order_entry.find_open", &Reader{Inputs: []ReaderInput{{Input: "other", Parameter: "other"}}}, "does not take as an input"},
		{"input type the Contract Query does not declare", "order_entry.find_open", &Reader{Inputs: []ReaderInput{{Input: "from", Parameter: "from"}}}, "does not resolve"},
		{"same input more than once", "order_entry.find_open", &Reader{Inputs: []ReaderInput{{Input: "from", Parameter: "from"}, {Input: "from", Parameter: "from_again"}}}, "needs one input"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := initialFilterWorkspace()
			if tc.name == "pattern is not browse" {
				got.World.Applications[0].Patterns[0].Kind = application.PatternRecord
			}
			if err := bindReaderInputInitials(got, Resources{}.rootType, tc.reader, tc.pattern); err == nil || !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("bad screen binding was accepted: %v", err)
			}
		})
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
