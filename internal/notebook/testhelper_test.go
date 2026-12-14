package notebook

import (
	"database/sql"
	"os"
	"path/filepath"
	"testing"
)

// openSQLiteForTest opens a real SQLite file. The reader package already
// registers the driver; this helper exists so a test builds its expected rows
// with the same driver the notebook reads through, and does not need a server.
func openSQLiteForTest(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// testdataPath names a fixture by an absolute path with forward slashes, so a
// notebook expression string does not have to escape Windows backslashes and
// a session with a temporary BaseDir can still read the fixture.
func testdataPath(t *testing.T, name string) string {
	t.Helper()
	absolute, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return filepath.ToSlash(absolute)
}

// copyFixture puts a testdata file inside dir and returns the name the cell
// should use. A session is confined to its root, so a fixture outside that
// root is refused on purpose; tests that need data in the root copy it there.
func copyFixture(t *testing.T, dir, name string) string {
	t.Helper()
	bytes, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), bytes, 0o600); err != nil {
		t.Fatal(err)
	}
	return name
}
