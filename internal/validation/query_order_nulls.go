package validation

import (
	"strings"

	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/query/standard"
	"tei/internal/subject"
)

// validateQueryOrderNullsは、QueryのSQLで並びのキーがNULLになり得るのに
// NULLS FIRST / NULLS LASTがない箇所を、ORDER_NULLS_UNSPECIFIEDとして報告する(#5800)。
//
// 列がNULLにならないと言えるのは、FROMの表を持つPersistence Mappingがその列を required と
// 宣言しているときだけである。別名の列・式・解決できない列はNULLになり得るものとして扱う。
// 構文を読めないSQLは、この検査では何も言わない(parse failureは別の経路の責務)。
func validateQueryOrderNulls(w ir.World) []Diagnostic {
	var out []Diagnostic
	for _, q := range w.Queries {
		if strings.TrimSpace(q.Source) == "" {
			continue
		}
		parsed, _ := standard.ParseSQLToStandard(q.Source, string(q.Dialect))
		if parsed == nil {
			continue
		}
		scans := tableScans(parsed)
		notNull := func(c standard.Column) bool { return columnRequired(w.Persistence, scans, c) }
		for _, d := range standard.CheckOrderNulls(parsed, notNull) {
			line, col := lineColumn(q.Source, d.Span.Start)
			out = append(out, errFor(subject.Subject{Kind: "query", ID: string(q.ID)},
				d.Code, "query %s line %d column %d: %s", q.ID, line, col, d.Message))
		}
	}
	return out
}

func tableScans(q *standard.StandardQuery) []*standard.Scan {
	var scans []*standard.Scan
	for _, n := range q.Nodes {
		if s, ok := n.(*standard.Scan); ok && s.SourceKind == "table" {
			scans = append(scans, s)
		}
	}
	return scans
}

// columnRequired reports whether every table the column can come from stores it as required.
func columnRequired(mappings []persistence.Mapping, scans []*standard.Scan, c standard.Column) bool {
	found := false
	for _, s := range scans {
		if c.Qualifier != "" && !strings.EqualFold(c.Qualifier, s.Alias) && !(s.Alias == "" && strings.EqualFold(c.Qualifier, s.Source)) {
			continue
		}
		for _, m := range mappings {
			if !strings.EqualFold(m.Table, s.Source) {
				continue
			}
			for _, col := range m.Columns {
				if !strings.EqualFold(col.Column, c.Name) {
					continue
				}
				if col.Nullability != persistence.Required {
					return false
				}
				found = true
			}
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
	col = offset - (strings.LastIndex(before, "\n") + 1) + 1
	return line, col
}
