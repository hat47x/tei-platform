package notebook

import (
	"errors"
	"strings"
	"testing"
)

func TestSQLPostgresDriverDiagnosticsDoNotEchoSecrets(t *testing.T) {
	for _, stage := range []string{"open database", "connect to database", "begin read-only transaction", "query", "query columns", "query column types", "scan row 0", "read rows"} {
		t.Run(stage, func(t *testing.T) {
			raw := errors.New("postgres://user:USERINFO_TEST@localhost/db?password=QUERY_TEST&sslkey=KEY_TEST; decoded: DECODED_TEST")
			got := sqlDriverFailure(true, stage, raw)
			want := stage + ": PostgreSQL driver error (connection details redacted)"
			if got.Error() != want {
				t.Fatalf("unexpected diagnostic: %q", got.Error())
			}
			if errors.Is(got, raw) {
				t.Fatal("raw PostgreSQL driver error is still reachable")
			}
			sqlite := sqlDriverFailure(false, stage, raw)
			if !errors.Is(sqlite, raw) {
				t.Fatal("SQLite diagnostic no longer wraps its driver error")
			}
		})
	}
}

func TestSQLPostgresMalformedConnectionDiagnostics(t *testing.T) {
	for _, tc := range []struct {
		name string
		dsn  string
	}{
		{"query password", "postgres://user@localhost:invalid/db?password=QUERY_TEST"},
		{"malformed URL", "postgres://user:USERINFO_TEST@localhost/db%ZZ?password=QUERY_TEST"},
		{"invalid option", "postgres://user@localhost/db?password=QUERY_TEST&connect_timeout=INVALID_TEST"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := NewSession(SessionOptions{DBPath: tc.dsn})
			defer session.Close()
			_, err := session.Execute(`sql("SELECT 1")`)
			if err == nil {
				t.Fatal("invalid connection was accepted")
			}
			for _, secret := range []string{"USERINFO_TEST", "QUERY_TEST", "INVALID_TEST", tc.dsn} {
				if strings.Contains(err.Error(), secret) {
					t.Fatalf("diagnostic contains dummy secret %q", secret)
				}
			}
			if !strings.Contains(err.Error(), "connection details redacted") {
				t.Fatal("expected fixed PostgreSQL driver diagnostic")
			}
		})
	}
}
