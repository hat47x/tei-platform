package targetgen_test

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/saveunit"
	"tei/internal/semantic"
	"tei/internal/targetgen"
)

type blankPaddedNoWorld struct{}

func (blankPaddedNoWorld) Semantics() []semantic.Namespace { return nil }

func blankPaddedPtr(p *string) string {
	if p == nil {
		return "NULL"
	}
	return fmt.Sprintf("%q", *p)
}

// One row is read by the generated reader, PostgresStore.ReadSnapshot and
// `tei view`; all three must give the expected text.
func blankPaddedThreeReadPaths(t *testing.T) {
	dsn := os.Getenv("TEI_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL evidence unavailable: TEI_TEST_POSTGRES_DSN unset")
	}
	if os.Getenv("TEI_TEST_POSTGRES_CONFIRM_ISOLATED") != "tei_fixture" {
		t.Fatal("refusing to create fixture tables without the explicit disposable database confirmation")
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	dbName := strings.TrimPrefix(u.Path, "/")
	exe := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}

	root := filepath.Join(repositoryRoot(t), "reference", "workspace")
	app, err := targetgen.Generate(targetgen.Options{Root: root,
		Rules:    []string{"sales.order_line.quantity_positive", "sales.order_line.line_number_positive"},
		ReaderID: "sales_core/sales_core.order_line/find_by_order/sql/postgres"})
	if err != nil {
		t.Fatal(err)
	}
	built, err := targetgen.Build(targetgen.BuildOptions{Generation: app, Dir: filepath.Join(t.TempDir(), "build"), ModulePath: "example.com/kid-reader"})
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(t.TempDir(), "app")
	if err := os.WriteFile(binary, built.Binary, 0o700); err != nil {
		t.Fatal(err)
	}
	addr := freeAddress(t)
	cmd := exec.Command(binary, "-serve")
	cmd.Env = append(os.Environ(), "TEI_TARGET_ADDR="+addr, "TEI_TARGET_PG_DSN="+dsn)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _, _ = cmd.Process.Wait() })
	if err := waitForServer(addr, 20*time.Second); err != nil {
		t.Fatalf("%v\n%s", err, stderr.String())
	}
	cli := buildCLI(t)

	m := persistence.Mapping{ID: "kid.ol", SemanticData: "kid.ol", Table: "public.order_lines",
		PrimaryKey: []core.CanonicalID{"kid.ol.order_line_id"},
		Columns: []persistence.ColumnMapping{
			{Attribute: "kid.ol.order_line_id", Column: "order_line_id", Storage: persistence.StorageInt64},
			{Attribute: "kid.ol.item_code", Column: "item_code", Storage: persistence.StorageVarchar},
		}}
	mappings := []saveunit.PostgresStoreMapping{{Mapping: m,
		Key: []saveunit.KeyPart{{Label: "id", Attribute: "kid.ol.order_line_id"}}}}

	stored := []string{"AB", "", "AB\u3000", "AB\t", " AB", "AB "}
	trimmed := []string{"AB", "", "AB\u3000", "AB\t", " AB", "AB"}
	names := []string{"AB", "blank", "ideographic", "tab", "leading", "trailing_space"}
	t.Cleanup(func() {
		_, _ = db.Exec(`drop table if exists public.order_lines`)
		_, _ = db.Exec(`drop domain if exists public.bp_tg_code`)
	})
	for _, kind := range []struct {
		name, typ string
		want      []string
	}{
		{"char", "char(7)", trimmed},
		{"domain", "public.bp_tg_code", trimmed},
		{"control_varchar", "varchar(7)", stored},
		{"control_text", "text", stored},
	} {
		exe(`drop table if exists public.order_lines`)
		exe(`drop domain if exists public.bp_tg_code`)
		exe(`create domain public.bp_tg_code as char(7)`)
		exe(`create table public.order_lines (order_line_id bigint primary key, line_number bigint not null, item_code ` + kind.typ + `,
			quantity numeric not null, unit_price numeric not null, shipped_on date, order_id bigint not null)`)
		for i, v := range stored {
			exe(`insert into public.order_lines values ($1,$1,$2::text,1.50,10,'2026-03-31',1001)`, i+1, v)
		}
		// a fresh pool per table shape: a cached plan must not survive the recreate
		storeDB, err := sql.Open("pgx", dsn)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { storeDB.Close() })
		store, err := saveunit.NewPostgresStore(storeDB, blankPaddedNoWorld{}, mappings)
		if err != nil {
			t.Fatal(err)
		}

		// generated reader
		response, err := http.Get("http://" + addr + "/identity?order_id=1001")
		if err != nil {
			t.Fatal(err)
		}
		var identity struct {
			Rows []struct {
				Key    []struct{ Value *string }
				Values []struct {
					Attribute string
					Value     *string
				}
			}
		}
		err = json.NewDecoder(response.Body).Decode(&identity)
		response.Body.Close()
		if err != nil || response.StatusCode != 200 {
			t.Fatalf("identity: status %d %v", response.StatusCode, err)
		}
		generated, genDay := map[string]*string{}, map[string]*string{}
		for _, row := range identity.Rows {
			for _, v := range row.Values {
				if strings.HasSuffix(v.Attribute, "item_code") {
					generated[*row.Key[0].Value] = v.Value
				}
				if strings.HasSuffix(v.Attribute, "shipped_on") {
					genDay[*row.Key[0].Value] = v.Value
				}
			}
		}

		// tei view
		view := exec.Command(cli, "view", "-workspace", root, "-application", "order_entry", "-pattern", "order_entry.order_lines",
			"-environment", "development", "-input", "order_id=1001", "-format", "json")
		view.Env = append(os.Environ(), "TEI_VIEW_PG_DSN="+dsn, "TEI_VIEW_PG_CONFIRM_ISOLATED="+dbName)
		out, err := view.Output()
		if err != nil {
			t.Fatalf("tei view: %v\n%s", err, out)
		}
		var envelope struct {
			OK     bool
			Result struct {
				Rows []struct {
					Key    string
					Fields map[string]struct {
						State string
						Value any
					}
				}
			}
		}
		if err := json.Unmarshal(out, &envelope); err != nil || !envelope.OK {
			t.Fatalf("tei view: %v\n%s", err, out)
		}
		viewed, viewDay := map[string]*string{}, map[string]any{}
		for _, row := range envelope.Result.Rows {
			for name, f := range row.Fields {
				if strings.HasSuffix(name, "item_code") {
					if s, ok := f.Value.(string); ok {
						viewed[row.Key] = &s
					} else {
						t.Logf("view row %s item_code state=%q value=%v", row.Key, f.State, f.Value)
					}
				}
				if strings.HasSuffix(name, "shipped_on") {
					viewDay[row.Key] = f.Value
				}
			}
		}

		for i, want := range kind.want {
			id := fmt.Sprint(i + 1)
			key := saveunit.EntityKey{Data: "kid.ol", Key: saveunit.EncodeKey(saveunit.KeyValue{Attribute: "kid.ol.order_line_id", Value: id})}
			snap, err := store.ReadSnapshot([]saveunit.EntityKey{key})
			if err != nil {
				t.Fatal(err)
			}
			for _, path := range []struct {
				name string
				got  *string
			}{{"generated_reader", generated[id]}, {"ReadSnapshot", snap[key]["kid.ol.item_code"]}, {"tei_view", viewed[id]}} {
				t.Run(kind.name+"/"+names[i]+"/"+path.name, func(t *testing.T) {
					if path.got == nil || *path.got != want {
						t.Errorf("got %s, want %q", blankPaddedPtr(path.got), want)
					}
				})
			}
		}
		t.Run(kind.name+"/control_view_date", func(t *testing.T) {
			if viewDay["1"] != "2026-03-31" {
				t.Errorf("view shipped_on = %v", viewDay["1"])
			}
		})
		t.Run(kind.name+"/control_generated_date", func(t *testing.T) {
			if genDay["1"] == nil || !strings.HasPrefix(*genDay["1"], "2026-03-31") {
				t.Errorf("generated shipped_on = %s", blankPaddedPtr(genDay["1"]))
			}
			t.Logf("RESULT generated shipped_on = %s", blankPaddedPtr(genDay["1"]))
		})
	}

	// NULL through the generated reader.
	t.Run("control_generated_null", func(t *testing.T) {
		exe(`delete from public.order_lines`)
		exe(`alter table public.order_lines alter column item_code type char(7)`)
		exe(`insert into public.order_lines values (1,1,null,1,10,null,1001)`)
		response, err := http.Get("http://" + addr + "/identity?order_id=1001")
		if err != nil {
			t.Fatal(err)
		}
		defer response.Body.Close()
		var body map[string]any
		if err := json.NewDecoder(response.Body).Decode(&body); err != nil {
			t.Fatal(err)
		}
		text, _ := json.Marshal(body["rows"])
		if !strings.Contains(string(text), `{"attribute":"sales.order_line.item_code","value":null}`) {
			t.Errorf("rows = %s", text)
		}
	})
}

// TestABlankPaddedColumnReadsTheSameThroughEveryPath covers #9324: a char(n) result column loses its
// padding when it is read, and varchar and text keep their trailing blanks.
func TestABlankPaddedColumnReadsTheSameThroughEveryPath(t *testing.T) {
	t.Run("ThreeReadPaths", blankPaddedThreeReadPaths)
}
