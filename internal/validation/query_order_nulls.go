package validation

import (
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"tei/internal/database/persistence"
	"tei/internal/environment"
	"tei/internal/ir"
	"tei/internal/query/standard"
	"tei/internal/subject"
)

var (
	sqlCommentOrString = regexp.MustCompile(`(?s)--[^\n]*|/\*.*?\*/|'[^']*'`)
	sqlOrderBy         = regexp.MustCompile(`(?i)\border\s+by\b`)
)

// validateQueryOrderNullsは、QueryのSQLで並びのキーがNULLになり得るのに
// NULLS FIRST / NULLS LASTがない箇所を、ORDER_NULLS_UNSPECIFIEDとして報告する(#5800)。
// 対象はPostgreSQLとSQLiteのSQLだけである。MySQLやSQL ServerはNULLS指定を構文として持たない。
//
// 列がNULLにならないと言えるのは、FROMの表を持つPersistence Mappingがその列を required と
// 宣言し、かつ外部結合でNULLを補う側にないときだけである。並びの名前は出力列名を先に解決する。
// 式・解決できない列(副問合せ・CTE・Mappingの無い表が出どころになり得る列)と、
// ROLLUP / CUBE で集計した問合せの列は、NULLになり得るものとして扱う。ORDER BYを持つのに構文を読み切れないSQLは、
// 検査していないことを ORDER_NULLS_UNVERIFIED の警告で知らせる。
func validateQueryOrderNulls(w ir.World) []Diagnostic {
	var out []Diagnostic
	for _, q := range w.Queries {
		if q.Dialect != environment.ProviderPostgres && q.Dialect != environment.ProviderSQLite {
			continue
		}
		if strings.TrimSpace(q.Source) == "" {
			continue
		}
		s := subject.Subject{Kind: "query", ID: string(q.ID)}
		parsed, diags := standard.ParseSQLToStandard(q.Source, string(q.Dialect))
		if failed := parseError(diags); failed != nil {
			if sqlOrderBy.MatchString(sqlCommentOrString.ReplaceAllString(q.Source, " ")) {
				line, col := lineColumn(q.Source, failed.Span.Start)
				out = append(out, warnFor(s, "ORDER_NULLS_UNVERIFIED",
					"query %s line %d column %d: the SQL could not be parsed, so NULLS FIRST / NULLS LAST on its ORDER BY keys was not checked: %s",
					q.ID, line, col, failed.Message))
			}
			continue
		}
		defaultSchema := "public"
		if q.Dialect == environment.ProviderSQLite {
			defaultSchema = "main"
		}
		ctes := standard.CTENames(parsed)
		notNull := func(sub *standard.StandardQuery, c standard.Column) bool {
			return columnRequired(w.Persistence, defaultSchema, ctes, sub, c)
		}
		for _, d := range standard.CheckOrderNulls(parsed, notNull) {
			line, col := lineColumn(q.Source, d.Span.Start)
			out = append(out, errFor(s, d.Code, "query %s line %d column %d: %s", q.ID, line, col, d.Message))
		}
	}
	return out
}

func parseError(diags []standard.Diagnostic) *standard.Diagnostic {
	for i := range diags {
		if diags[i].Severity == standard.SeverityError {
			return &diags[i]
		}
	}
	return nil
}

// nullExtendedScans returns the FROM entries an outer join can fill with NULL.
func nullExtendedScans(q *standard.StandardQuery) ([]*standard.Scan, map[*standard.Scan]bool) {
	var scans []*standard.Scan
	extended := map[*standard.Scan]bool{}
	for _, n := range q.Nodes {
		switch v := n.(type) {
		case *standard.Scan:
			scans = append(scans, v)
		case *standard.Join:
			for _, s := range scans {
				right := s.ID == v.Right
				if (right && (v.Kind == "left" || v.Kind == "full")) || (!right && (v.Kind == "right" || v.Kind == "full")) {
					extended[s] = true
				}
			}
		}
	}
	return scans, extended
}

// columnRequired reports whether every source the column can come from is a
// mapped table, none of them on the NULL-filled side of an outer join, and every
// mapping of the column declares it required.
func columnRequired(mappings []persistence.Mapping, defaultSchema string, ctes []string, q *standard.StandardQuery, c standard.Column) bool {
	scans, extended := nullExtendedScans(q)
	found := false
	for _, s := range scans {
		name := s.Alias
		if name == "" {
			name = s.Source[strings.LastIndex(s.Source, ".")+1:]
		}
		if c.Qualifier != "" && !strings.EqualFold(c.Qualifier, name) {
			continue
		}
		table := mappedTable(mappings, s.Source, defaultSchema)
		if s.SourceKind != "table" || table == "" || slices.ContainsFunc(ctes, func(n string) bool { return strings.EqualFold(n, s.Source) }) {
			return false
		}
		for _, m := range mappings {
			if !strings.EqualFold(m.Table, table) {
				continue
			}
			for _, col := range m.Columns {
				if !strings.EqualFold(col.Column, c.Name) {
					continue
				}
				if col.Nullability != persistence.Required || extended[s] {
					return false
				}
				found = true
			}
		}
	}
	return found
}

// mappedTable returns the mapped table name that source refers to, or "" when
// none does or more than one could. A schema may be written on one side only:
// an unqualified source matches the only mapped table of that name, and a source
// in the default schema matches an unqualified mapping.
func mappedTable(mappings []persistence.Mapping, source, defaultSchema string) string {
	found := ""
	for _, m := range mappings {
		if strings.EqualFold(m.Table, source) {
			return m.Table
		}
		if strings.Contains(source, ".") {
			if strings.EqualFold(defaultSchema+"."+m.Table, source) {
				found = m.Table
			}
		} else if strings.EqualFold(m.Table[strings.LastIndex(m.Table, ".")+1:], source) {
			if found != "" && !strings.EqualFold(found, m.Table) {
				return ""
			}
			found = m.Table
		}
	}
	return found
}

func lineColumn(src string, offset int) (line, col int) {
	if offset > len(src) {
		offset = len(src)
	}
	before := src[:offset]
	line = strings.Count(before, "\n") + 1
	col = utf8.RuneCountInString(before[strings.LastIndex(before, "\n")+1:]) + 1
	return line, col
}
