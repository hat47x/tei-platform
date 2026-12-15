package postgres

import (
	"context"
	"reflect"
	"sort"
	"testing"
)

// oldLinkSchemaSQL and oldPersonSchemaSQL are the statements the two tables were
// declared with before they were merged, copied verbatim from origin/main
// (internal/security/identitylink/postgres and personlink/postgres SchemaSQL).
func oldLinkSchemaSQL(table string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS ` + table + ` (
			id              bigserial PRIMARY KEY,
			provider_id     text NOT NULL,
			issuer          text NOT NULL,
			subject         text NOT NULL,
			principal_id    text NOT NULL,
			scope           text NOT NULL,
			business_subject text NOT NULL DEFAULT '',
			not_after       timestamptz,
			revoked         boolean NOT NULL DEFAULT false,
			recorded_by     text NOT NULL,
			recorded_basis  text NOT NULL,
			recorded_at     timestamptz NOT NULL,
			revoked_by      text NOT NULL DEFAULT '',
			revoked_basis   text NOT NULL DEFAULT '',
			revoked_at      timestamptz,
			CONSTRAINT identity_link_scope_shape CHECK (
				(scope = 'principal-only'   AND business_subject = '') OR
				(scope = 'business-subject' AND business_subject <> '')
			),
			CONSTRAINT identity_link_actor_shape CHECK (
				recorded_by <> '' AND recorded_basis <> '' AND recorded_by <> principal_id
			)
		)`,
		// 取り消されていない行だけを対象にする。期限切れの行は残すが、
		// 期限の判定はここへ持ち込まない（time と timestamptz の境界は解決側が持つ）。
		`CREATE UNIQUE INDEX IF NOT EXISTS identity_link_current_external
			ON ` + table + ` (provider_id, issuer, subject)
			WHERE revoked = false`,
		`CREATE INDEX IF NOT EXISTS identity_link_by_principal
			ON ` + table + ` (principal_id)`,
	}
}

func oldPersonSchemaSQL(table string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS ` + table + ` (
			id              bigserial PRIMARY KEY,
			subject_kind    text NOT NULL,
			subject_id      text NOT NULL,
			person_id       text NOT NULL,
			not_after       timestamptz,
			revoked         boolean NOT NULL DEFAULT false,
			recorded_by     text NOT NULL,
			recorded_basis  text NOT NULL,
			recorded_at     timestamptz NOT NULL,
			revoked_by      text NOT NULL DEFAULT '',
			revoked_basis   text NOT NULL DEFAULT '',
			revoked_at      timestamptz,
			CONSTRAINT person_link_subject_kind CHECK (subject_kind = 'authorization-subject'),
			CONSTRAINT person_link_identity_shape CHECK (
				subject_id <> '' AND person_id <> '' AND recorded_by <> '' AND
				recorded_basis <> '' AND recorded_by <> subject_id
			)
		)`,
		// 取り消されていない行だけを対象にする。期限切れの行は残すが、
		// 期限の判定はここへ持ち込まない（time と timestamptz の境界は解決側が持つ）。
		`CREATE UNIQUE INDEX IF NOT EXISTS person_link_current_subject
			ON ` + table + ` (subject_kind, subject_id)
			WHERE revoked = false`,
		// 逆引き（この人物に結び付いた複数のアカウント）のための索引。
		// 多対一は許すが、現在有効で一意なのはSubject側だけである。
		`CREATE INDEX IF NOT EXISTS person_link_by_person
			ON ` + table + ` (person_id)`,
	}
}

// applyOldSchema declares both tables the way deployments already have them.
func applyOldSchema(t *testing.T, provider Provider) {
	t.Helper()
	statements := append(oldLinkSchemaSQL(provider.LinkTableName()), oldPersonSchemaSQL(provider.PersonTableName())...)
	for _, statement := range statements {
		if _, err := provider.Pool.Exec(context.Background(), statement); err != nil {
			t.Fatalf("old schema statement failed: %v", err)
		}
	}
}

func indexNames(t *testing.T, provider Provider) []string {
	t.Helper()
	rows, err := provider.Pool.Query(context.Background(),
		`SELECT indexname FROM pg_indexes WHERE schemaname = $1`, provider.Schema)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var names []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// Applying the merged declaration over tables made by the old one must not add
// an index: a renamed index would be created beside the old one.
func TestSchemaSQLOverTheOldDeclarationAddsNoIndex(t *testing.T) {
	provider := openEmptyProvider(t)
	applyOldSchema(t, provider)
	// Written out by hand from the old declarations, not derived from SchemaSQL.
	want := []string{
		"identity_link_by_principal", "identity_link_current_external", "identity_link_pkey",
		"person_link_by_person", "person_link_current_subject", "person_link_pkey",
	}
	if got := indexNames(t, provider); !reflect.DeepEqual(got, want) {
		t.Fatalf("old declaration made %v", got)
	}
	for _, statement := range provider.SchemaSQL() {
		if _, err := provider.Pool.Exec(context.Background(), statement); err != nil {
			t.Fatal(err)
		}
	}
	if got := indexNames(t, provider); !reflect.DeepEqual(got, want) {
		t.Fatalf("SchemaSQL over the old declaration changed the indexes: %v", got)
	}
}
