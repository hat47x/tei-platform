package mysqlquery

import (
	"context"
	"database/sql"
	"os"
	"strings"
	"testing"

	_ "github.com/go-sql-driver/mysql"
)

func TestRunnerRefusesAMissingConnection(t *testing.T) {
	_, err := Runner{}.ExecuteSQL(context.Background(), "SELECT 1", nil)
	if err == nil {
		t.Fatal("a Runner with no connection accepted the query")
	}
}

func TestRunnerRefusesEmptySQL(t *testing.T) {
	_, err := Runner{DB: nil}.ExecuteSQL(context.Background(), "   ", nil)
	if err == nil {
		t.Fatal("an empty native SQL was accepted")
	}
}

// TestRunnerHandsTheBoundaryTheTextTheDriverMeant pins the value normalization
// against the fixture: measured on 8.4.11 with go-sql-driver/mysql v1.9.3,
// DECIMAL(12,3) arrives as []byte "2.500" and DATE as []byte "2026-04-01", and
// an integer and a NULL arrive as int64 and nil. The Runner hands over the text
// so the same answer reads the same way here as on the other providers.
func TestRunnerHandsTheBoundaryTheTextTheDriverMeant(t *testing.T) {
	dsn := os.Getenv("TEI_MYSQL_DSN")
	if dsn == "" {
		t.Skip("MySQL runner value-shape evidence NOT RUN: TEI_MYSQL_DSN unset")
	}
	if os.Getenv("TEI_MYSQL_CONFIRM_ISOLATED") != "tei_mysql_e2e" {
		t.Fatal("refusing to create the probe table without the explicit disposable database confirmation (want TEI_MYSQL_CONFIRM_ISOLATED=tei_mysql_e2e)")
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.Exec("DROP TABLE IF EXISTS `tei_mysql_e2e`.`runner_shape_probe`"); err != nil {
		t.Fatalf("drop: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.Exec("DROP TABLE IF EXISTS `tei_mysql_e2e`.`runner_shape_probe`")
	})
	if _, err := db.Exec("CREATE TABLE `tei_mysql_e2e`.`runner_shape_probe` (id BIGINT NOT NULL PRIMARY KEY, qty DECIMAL(12,3) NOT NULL, day DATE, name VARCHAR(20) NOT NULL)"); err != nil {
		t.Fatalf("create: %v", err)
	}
	if _, err := db.Exec("INSERT INTO `tei_mysql_e2e`.`runner_shape_probe` VALUES (11, 2.5, '2026-04-01', 'ITEM-A')"); err != nil {
		t.Fatalf("seed: %v", err)
	}

	execution, err := Runner{DB: db}.ExecuteSQL(
		context.Background(),
		"SELECT id, qty, day, name FROM `tei_mysql_e2e`.`runner_shape_probe` WHERE id = :id",
		map[string]any{"id": int64(11)},
	)
	if err != nil {
		t.Fatalf("execute: %v", err)
	}
	if len(execution.Result.Rows) != 1 {
		t.Fatalf("rows=%#v", execution.Result.Rows)
	}
	row := execution.Result.Rows[0]
	if got, want := row[0], any(int64(11)); got != want {
		t.Fatalf("id = %#v, want %#v", got, want)
	}
	if got, want := row[1], any("2.500"); got != want {
		t.Fatalf("qty = %#v, want the declared-scale text %#v", got, want)
	}
	if got, want := row[2], any("2026-04-01"); got != want {
		t.Fatalf("day = %#v, want the calendar-day text %#v", got, want)
	}
	if got, want := row[3], any("ITEM-A"); got != want {
		t.Fatalf("name = %#v, want %#v", got, want)
	}
	if names := execution.Payload.(Result).ParameterNames; len(names) != 1 || names[0] != "id" {
		t.Fatalf("ParameterNames = %#v", names)
	}
	if strings.TrimSpace(execution.Result.Columns[0]) != "id" {
		t.Fatalf("Columns = %#v", execution.Result.Columns)
	}
}
