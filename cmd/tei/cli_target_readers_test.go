package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// targetReadersEnvelope is the command's result, read back from its JSON.
type targetReadersEnvelope struct {
	SchemaVersion string `json:"schemaVersion"`
	OK            bool   `json:"ok"`
	Mode          string `json:"mode"`
	Error         *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Result struct {
		Workspace string `json:"workspace"`
		Readers   []struct {
			ID       string `json:"id"`
			Database string `json:"database"`
			Contract string `json:"contract"`
			Query    string `json:"query"`
			Provider string `json:"provider"`
			Inputs   []struct {
				Input     string `json:"input"`
				Parameter string `json:"parameter"`
				Nullable  bool   `json:"nullable"`
			} `json:"inputs"`
			Attributes []string `json:"attributes"`
			SQL        string   `json:"sql"`
		} `json:"readers"`
		Boundary string `json:"boundary"`
	} `json:"result"`
}

// runTargetReaders runs the command in process and reads its envelope.
func runTargetReaders(t *testing.T, args ...string) (int, targetReadersEnvelope) {
	t.Helper()
	var out bytes.Buffer
	code, err := runTargetReadersCommand(args, &out)
	if err != nil {
		t.Fatalf("the command reported an error instead of an envelope: %v (%s)", err, out.String())
	}
	var envelope targetReadersEnvelope
	if err := json.Unmarshal(out.Bytes(), &envelope); err != nil {
		t.Fatalf("the command did not write one JSON envelope: %v\n%s", err, out.String())
	}
	return code, envelope
}

// The command lists the readers the shipped Workspace declares. The expected
// values come from the declaration files, not from what the command returned.
func TestTargetReadersListsTheDeclaredReaders(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	code, envelope := runTargetReaders(t, "-workspace", root)
	if code != 0 || !envelope.OK {
		t.Fatalf("the listing failed: code=%d envelope=%+v", code, envelope)
	}
	if envelope.SchemaVersion != "tei.cli.target-readers/v0" || envelope.Mode != "declared" {
		t.Fatalf("unexpected envelope shape: %+v", envelope)
	}
	// The declaration files name the queries; reading them here is what makes
	// the expectation independent of the resolver.
	declarations, err := os.ReadDir(filepath.Join(root, "databases", "sales-core", "query-realizations"))
	if err != nil {
		t.Fatalf("read the query realizations: %v", err)
	}
	declared := map[string]bool{}
	for _, entry := range declarations {
		if !strings.HasSuffix(entry.Name(), ".tei") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(root, "databases", "sales-core",
			"query-realizations", entry.Name()))
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		const marker = "query "
		index := strings.Index(text, marker)
		if index < 0 {
			continue
		}
		rest := text[index+len(marker):]
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		declared[fields[0]] = true
	}
	if len(declared) == 0 {
		t.Fatal("the shipped Workspace declares no query realization the test can read")
	}
	if len(envelope.Result.Readers) != len(declared) {
		t.Fatalf("the listing has %d readers, the Workspace declares %d: %+v",
			len(envelope.Result.Readers), len(declared), envelope.Result.Readers)
	}
	for _, reader := range envelope.Result.Readers {
		if !declared[reader.Query] {
			t.Fatalf("the listing names query %q, which no declaration names: %v", reader.Query, declared)
		}
		// Every listed reader carries what a caller needs to pick one.
		if reader.ID == "" || reader.Database != "sales_core" ||
			reader.Contract != "sales_core.order_line" || reader.Provider != "postgres" {
			t.Fatalf("the listing does not identify the reader: %+v", reader)
		}
		if len(reader.Inputs) == 0 || len(reader.Attributes) == 0 || reader.SQL == "" {
			t.Fatalf("the listing omits what the reader takes or fills: %+v", reader)
		}
		if !strings.Contains(reader.SQL, "FROM public.order_lines") {
			t.Fatalf("the listed SQL does not read the declared table:\n%s", reader.SQL)
		}
	}
	// The result states its limit, so a listing is not read as a choice.
	if !strings.Contains(envelope.Result.Boundary, "does not choose one") {
		t.Fatalf("the result does not state its boundary: %q", envelope.Result.Boundary)
	}
}

// The IDs the listing reports are the ones `tei target -reader` accepts.
func TestTargetReadersNamesAcceptableReaderIDs(t *testing.T) {
	root := filepath.Join("..", "..", "reference", "workspace")
	if _, err := os.Stat(filepath.Join(root, "tei.workspace.yaml")); err != nil {
		t.Skipf("the reference Workspace is unavailable: %v", err)
	}
	code, envelope := runTargetReaders(t, "-workspace", root)
	if code != 0 {
		t.Fatalf("the listing failed: code=%d error=%v", code, envelope.Error)
	}
	if len(envelope.Result.Readers) == 0 {
		t.Fatal("the listing names no reader")
	}
	// Feeding the listed ID to a generation must be accepted: the two
	// commands have to agree about which names exist.
	listing := envelope.Result.Readers[0]
	outDir := filepath.Join(t.TempDir(), "app")
	code, generated := runTarget(t,
		"-workspace", root,
		"-out", outDir,
		"-rule", "sales.order_line.quantity_positive",
		"-rule", "sales.order_line.line_number_positive",
		"-reader", listing.ID,
	)
	if code != 0 || !generated.OK {
		t.Fatalf("a generation with the listed reader ID %q failed: code=%d error=%v",
			listing.ID, code, generated.Error)
	}
	if generated.Result.Reader != listing.ID {
		t.Fatalf("the generation used reader %q, the listing named %q",
			generated.Result.Reader, listing.ID)
	}
	for _, file := range generated.Result.Files {
		if file.Path == "reader.go" {
			return
		}
	}
	t.Fatal("a generation with a named reader wrote no reader.go")
}

// A missing -workspace is an argument problem, and an unknown Workspace is a
// load failure; the two are not the same answer.
func TestTargetReadersRejectsBadArguments(t *testing.T) {
	for _, trial := range []struct {
		why  string
		args []string
	}{
		{"no workspace", []string{}},
		{"positional", []string{"-workspace", "reference/workspace", "extra"}},
		{"unknown flag", []string{"-workspace", "reference/workspace", "-no-such-option", "x"}},
	} {
		t.Run(trial.why, func(t *testing.T) {
			code, envelope := runTargetReaders(t, trial.args...)
			if code != 2 || envelope.OK {
				t.Fatalf("%s: code=%d envelope=%+v", trial.why, code, envelope)
			}
			if envelope.Error == nil || envelope.Error.Code != resultCodeInvalidArgument {
				t.Fatalf("%s: the refusal did not name the argument problem: %+v", trial.why, envelope.Error)
			}
		})
	}
	// A path that is not a Workspace is a load failure, not an argument one.
	code, envelope := runTargetReaders(t, "-workspace", filepath.Join(t.TempDir(), "absent"))
	if code == 0 || envelope.OK {
		t.Fatalf("an absent Workspace was listed: %+v", envelope)
	}
	if envelope.Error == nil || envelope.Error.Code != resultCodeWorkspaceLoadFailed {
		t.Fatalf("an absent Workspace did not report a load failure: %+v", envelope.Error)
	}
}

// The two shipped readers return the same Attributes. The date-filtered reader
// is only partial, but it still has a declared header-detail Relation. Removing
// the other reader's binding must not remove it from the listing or select it.
func TestTargetReadersReportHeaderDetailRelationWithoutQualifyingTheRead(t *testing.T) {
	const firstID = "sales_core/sales_core.order_line/find_by_order/sql/postgres"
	const filteredID = "sales_core/sales_core.order_line/find_by_order_from_day/sql/postgres"
	const relation = "sales.order.lines"
	const rule = "sales.order.lines.line_number_unique"
	const relationKey = "headerDetailRelation"
	const applications = "applications/order-entry"
	const binding = "realizations/header-detail/order-lines.tei"
	const pattern = "patterns/order-lines.tei"
	source := filepath.Join("..", "..", "reference", "workspace")
	binary := sharedCLIBinary(t)

	list := func(t *testing.T, root string) []map[string]json.RawMessage {
		t.Helper()
		got := runCLIProcessWithStreams(t, binary, "target-readers", "-workspace", root)
		var envelope struct {
			SchemaVersion string `json:"schemaVersion"`
			OK            bool
			Mode          string
			Result        struct {
				Readers  []map[string]json.RawMessage
				Boundary string
			}
		}
		if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil || got.code != 0 ||
			!envelope.OK || envelope.Mode != "declared" || envelope.SchemaVersion != "tei.cli.target-readers/v0" {
			t.Fatalf("expected a successful declaration listing: %d %s %v", got.code, got.stdout, err)
		}
		if !strings.Contains(envelope.Result.Boundary, "does not choose one") ||
			!strings.Contains(envelope.Result.Boundary, "does not prove the SQL runs") {
			t.Fatalf("listing must not claim selection or runtime authority: %q", envelope.Result.Boundary)
		}
		return envelope.Result.Readers
	}
	plan := func(t *testing.T, root, reader string, wantExit int) {
		t.Helper()
		dest := filepath.Join(t.TempDir(), "app")
		got := runCLIProcessWithStreams(t, binary, "target", "-workspace", root, "-out", dest,
			"-no-checkout", "-plan", "-reader", reader, "-rule", rule)
		var envelope targetEnvelope
		if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil || got.code != wantExit {
			t.Fatalf("unexpected target plan: %d %s %v", got.code, got.stdout, err)
		}
		if wantExit == 0 {
			if !envelope.OK || envelope.Result.Reader != reader || envelope.Result.Plan == nil ||
				!envelope.Result.Plan.ReadOnly || len(envelope.Result.Rules) != 1 || envelope.Result.Rules[0].ID != rule {
				t.Fatalf("expected a read-only plan for the rule with the named reader: %s", got.stdout)
			}
		} else if envelope.OK || envelope.Error == nil ||
			envelope.Error.Code != resultCodeTargetRuleNotLowerable || !strings.Contains(envelope.Error.Message, "covering "+relation+" ") {
			t.Fatalf("expected the reader-specific plan refusal: %s", got.stdout)
		}
		if _, err := os.Lstat(dest); !os.IsNotExist(err) {
			t.Fatalf("a plan must not create the destination: %v", err)
		}
	}
	quoted := func(value string) string { return strconv.Quote(value) }
	initial := list(t, source)
	if len(initial) != 2 || string(initial[0]["id"]) != quoted(firstID) ||
		string(initial[1]["id"]) != quoted(filteredID) ||
		!bytes.Equal(initial[0]["attributes"], initial[1]["attributes"]) {
		t.Fatalf("expected two different readers with the same Attributes in ID order: %+v", initial)
	}
	for i, id := range []string{firstID, filteredID} {
		if string(initial[i][relationKey]) != quoted(relation) {
			t.Fatalf("reader %s did not report its declared header-detail Relation: %s", id, initial[i][relationKey])
		}
		plan(t, source, id, 0)
	}
	for _, mode := range []string{"missing binding", "ambiguous binding", "unknown relation"} {
		t.Run(mode, func(t *testing.T) {
			root := t.TempDir()
			copyTreeForDestination(t, source, root)
			app := filepath.Join(root, applications)
			switch mode {
			case "missing binding":
				if err := os.Remove(filepath.Join(app, binding)); err != nil {
					t.Fatal(err)
				}
			case "ambiguous binding":
				// Identity is the application and Pattern. A second Pattern can
				// legitimately name the same query, which makes the Reader's
				// target alone insufficient to select its binding.
				for _, path := range []string{binding, pattern} {
					p := filepath.Join(app, path)
					raw, err := os.ReadFile(p)
					if err != nil {
						t.Fatal(err)
					}
					duplicate := bytes.ReplaceAll(raw, []byte("order_entry.order_lines"), []byte("order_entry.order_lines_alternate"))
					if err := os.WriteFile(filepath.Join(filepath.Dir(p), "order-lines-alternate.tei"), duplicate, 0o600); err != nil {
						t.Fatal(err)
					}
				}
			case "unknown relation":
				p := filepath.Join(app, pattern)
				raw, err := os.ReadFile(p)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, bytes.ReplaceAll(raw, []byte(relation), []byte("sales.order.missing")), 0o600); err != nil {
					t.Fatal(err)
				}
				got := runCLIProcessWithStreams(t, binary, "target-readers", "-workspace", root)
				var envelope targetReadersEnvelope
				if err := json.Unmarshal([]byte(got.stdout), &envelope); err != nil || got.code != 1 ||
					envelope.OK || envelope.Error == nil || envelope.Error.Code != resultCodeValidationFailed ||
					!strings.Contains(envelope.Error.Message, "UNKNOWN_APPLICATION_PATTERN_RELATION") || len(envelope.Result.Readers) != 0 {
					t.Fatalf("the undeclared relation must be refused before listing readers: %d %s %v", got.code, got.stdout, err)
				}
				return
			}
			want := []map[string]json.RawMessage{maps.Clone(initial[0]), initial[1]}
			delete(want[0], relationKey)
			if got := list(t, root); !reflect.DeepEqual(got, want) {
				t.Fatalf("only the unresolved reader's Relation should disappear; the IDs, order and all other fields must stay the same: %+v", got)
			}
			plan(t, root, firstID, 2)
			plan(t, root, filteredID, 0)
		})
	}
}
