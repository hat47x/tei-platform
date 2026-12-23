package ddlentry

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"tei/internal/database/providers/postgres"
)

// oracle: PostgreSQL's own answer when the foreign key is added.
func TestR445ReferenceMatrix(t *testing.T) {
	for _, pt := range []string{"char(3)", "char(7)", "bpchar", "varchar(7)", "varchar", "text", "dchar", "dvar", "dd", "name", "citext", "text COLLATE nd", "varchar(7) COLLATE nd"} {
		t.Run("parent "+pt, func(t *testing.T) { t.Parallel(); r445Parent(t, pt) })
	}
}

func r445Parent(t *testing.T, pt string) {
	db := throwawayDB(t, realDSN(t))
	ctx := context.Background()
	exec := func(s string) error { _, err := db.ExecContext(ctx, s); return err }
	if err := exec(`CREATE EXTENSION citext; CREATE DOMAIN dchar AS char(5); CREATE DOMAIN dvar AS varchar(9); CREATE DOMAIN dd AS dchar;
	CREATE COLLATION nd (provider=icu, locale='und-u-ks-level2', deterministic=false)`); err != nil {
		t.Fatal(err)
	}
	types := []string{"char(3)", "char(7)", "bpchar", "varchar(7)", "varchar", "text", "dchar", "dvar", "dd", "name", "citext", "text COLLATE nd", "varchar(7) COLLATE nd"}
	values := []string{"AB", "AB ", "AB  ", "ab", "", " ", " AB", "AB\t", "あ ", "あ"}
	n, bad, skipped := 0, map[string][]string{}, 0
	{
		for _, ct := range types {
			if err := exec(fmt.Sprintf(`DROP TABLE IF EXISTS c,p; CREATE TABLE p(k %s PRIMARY KEY); CREATE TABLE c(r %s)`, pt, ct)); err != nil {
				t.Fatal(err)
			}
			if err := exec(`ALTER TABLE c ADD CONSTRAINT f FOREIGN KEY (r) REFERENCES p(k)`); err != nil {
				skipped++
				continue
			}
			_ = exec(`ALTER TABLE c DROP CONSTRAINT f`)
			for _, pv := range values {
				for _, cv := range values {
					if exec(fmt.Sprintf(`TRUNCATE c,p; INSERT INTO p VALUES('%s'); INSERT INTO c VALUES('%s')`, pv, cv)) != nil {
						continue
					}
					got, err := postgres.SQLCatalogReader{DB: db}.CountMissingReferences(ctx, postgres.RelationIdentity{Schema: "public", Name: "c"}, []string{"r"}, postgres.RelationIdentity{Schema: "public", Name: "p"}, []string{"k"}, false)
					fk := exec(`ALTER TABLE c ADD CONSTRAINT f FOREIGN KEY (r) REFERENCES p(k)`)
					if fk == nil {
						_ = exec(`ALTER TABLE c DROP CONSTRAINT f`)
					}
					n++
					if err != nil || (got > 0) != (fk != nil) {
						kind := "UNSAFE(0 but FK fails)"
						if fk == nil {
							kind = "over-report"
						}
						if err != nil {
							kind = "ERR " + err.Error()
						}
						key := kind + " parent=" + pt + " child=" + ct
						bad[key] = append(bad[key], fmt.Sprintf("%q/%q", pv, cv))
					}
				}
			}
		}
	}
	t.Logf("compared=%d type pairs PostgreSQL refuses=%d mismatching pairs=%d", n, skipped, len(bad))
	for k, v := range bad {
		t.Errorf("%s: %s", k, strings.Join(v[:min(3, len(v))], " "))
	}
}
