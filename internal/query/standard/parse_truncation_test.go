package standard

import "testing"

var truncationSeeds = []string{
	"WITH a AS (SELECT id FROM t), b AS (SELECT id FROM a) SELECT DISTINCT id AS x FROM b ORDER BY x DESC NULLS LAST LIMIT 10 OFFSET 2;",
	"SELECT t.*, lower(u.name) n, count(DISTINCT u.id), count(*) FROM s.t AS t LEFT OUTER JOIN u ON t.id = u.id RIGHT JOIN v USING (id, k) CROSS JOIN w WHERE t.a IS NOT NULL AND t.b BETWEEN 1 AND 2 OR NOT t.c IN (1, 2) GROUP BY t.id HAVING count(*) > 1 ORDER BY 1",
	"SELECT CASE WHEN a = 1 THEN 'x' WHEN a != 2 THEN 'y' ELSE 'z' END FROM (SELECT a FROM t) AS s WHERE EXISTS (SELECT 1 FROM t) AND NOT EXISTS (SELECT 1 FROM t)",
	"SELECT (SELECT max(id) FROM t), -a + +b * (c - 1) / 2 FROM t WHERE a NOT IN (SELECT a FROM t) AND b NOT LIKE ? AND c LIKE :p AND d IN (SELECT d FROM t)",
	"SELECT a FROM t WHERE a NOT EXISTS (SELECT 1 FROM t) AND b NOT IN (1, 2)",
	"SELECT a FROM t UNION ALL SELECT a FROM u INTERSECT SELECT a FROM v EXCEPT SELECT a FROM w ORDER BY a",
}

// Every prefix of every seed is a seed, so plain go test covers truncated SQL:
// the parser must report it, never panic.
func FuzzParseSQLToStandard(f *testing.F) {
	for _, sql := range truncationSeeds {
		for i := 0; i <= len(sql); i++ {
			f.Add(sql[:i])
		}
	}
	f.Fuzz(func(t *testing.T, sql string) {
		ParseSQLToStandard(sql, "sqlite")
	})
}

func TestParseSQLToStandardReportsIncompleteSQL(t *testing.T) {
	for _, sql := range []string{
		"SELECT count(a FROM t",
		"SELECT a FROM (SELECT a FROM t",
		"SELECT a FROM t JOIN u",
		"SELECT a FROM t JOIN u ON (a = 1",
		"SELECT a FROM t JOIN u USING (",
		"SELECT a FROM t WHERE a IN (1",
	} {
		if _, diags := ParseSQLToStandard(sql, ""); len(diags) == 0 {
			t.Errorf("%q: no diagnostic", sql)
		}
	}
}
