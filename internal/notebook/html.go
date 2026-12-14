package notebook

// The HTML rendering is the promoted form of a notebook: prose, the cell that
// produced each result, and the result itself. It is a small renderer for the
// subset of Markdown a notebook needs, not a general Markdown engine; anything
// it does not understand is shown escaped rather than interpreted.

import (
	"fmt"
	"html"
	"regexp"
	"strings"
)

// RenderedCell is one cell after execution. Error is set when the cell failed;
// the observations made before the failure stay in Observations.
type RenderedCell struct {
	Cell         Cell
	Observations []Observation
	Error        string
}

// HTMLDocument is everything RenderHTML needs. Assertions are printed as a
// summary because a promoted notebook has to say which checks passed, not
// only that the run finished.
type HTMLDocument struct {
	Title      string
	Cells      []RenderedCell
	Assertions []Assertion
}

// RenderHTML writes one standalone document. The stylesheet is inline so the
// file opens without a network request, and figures are inline SVG so it does
// not depend on a separate image directory.
func RenderHTML(document HTMLDocument) string {
	title := document.Title
	if strings.TrimSpace(title) == "" {
		title = "notebook"
	}
	var out strings.Builder
	out.WriteString("<!DOCTYPE html>\n<html lang=\"ja\">\n<head>\n<meta charset=\"utf-8\">\n")
	out.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	out.WriteString("<title>" + html.EscapeString(title) + "</title>\n")
	out.WriteString("<style>" + notebookCSS + "</style>\n</head>\n<body>\n")
	out.WriteString("<main>\n<h1>" + html.EscapeString(title) + "</h1>\n")
	for _, cell := range document.Cells {
		if cell.Cell.Kind == CellMarkdown {
			out.WriteString(renderMarkdown(cell.Cell.Text))
			continue
		}
		out.WriteString("<section class=\"cell\">\n")
		out.WriteString("<pre class=\"source\"><code>" + html.EscapeString(cell.Cell.Text) + "</code></pre>\n")
		if cell.Error != "" {
			out.WriteString("<p class=\"error\">" + html.EscapeString(cell.Error) + "</p>\n")
		}
		for _, observation := range cell.Observations {
			if observation.Assignment {
				out.WriteString("<p class=\"binding\">" + html.EscapeString(observation.Name) + " = " + html.EscapeString(observation.Value.String()) + "</p>\n")
				continue
			}
			out.WriteString(renderValue(observation.Value))
		}
		out.WriteString("</section>\n")
	}
	if len(document.Assertions) > 0 {
		out.WriteString("<section class=\"assertions\"><h2>assertions</h2><table><thead><tr><th>check</th><th>result</th><th>actual</th><th>expected</th></tr></thead><tbody>\n")
		for _, assertion := range document.Assertions {
			result := "pass"
			if !assertion.Pass {
				result = "FAIL"
			}
			fmt.Fprintf(&out, "<tr class=\"%s\"><td>%s</td><td>%s</td><td>%s</td><td>%s</td></tr>\n",
				html.EscapeString(result), html.EscapeString(assertion.Label), result,
				html.EscapeString(assertion.Actual.String()), html.EscapeString(assertion.Expected.String()))
		}
		out.WriteString("</tbody></table></section>\n")
	}
	out.WriteString("</main>\n</body>\n</html>\n")
	return out.String()
}

// renderValue draws one result. A table becomes a real table (not a picture of
// one), a figure keeps its SVG, and a scalar is shown in a result block.
func renderValue(value Value) string {
	switch value.Kind {
	case KindTable:
		return renderTableHTML(value.Table)
	case KindFigure:
		return "<div class=\"figure\">" + value.Figure + "</div>\n"
	}
	return "<pre class=\"result\">" + html.EscapeString(value.String()) + "</pre>\n"
}

func renderTableHTML(table *Table) string {
	if table == nil {
		return "<p class=\"result\">(null table)</p>\n"
	}
	var out strings.Builder
	out.WriteString("<table class=\"data\"><thead><tr>")
	for _, column := range table.Columns {
		out.WriteString("<th>" + html.EscapeString(column.Name) + "</th>")
	}
	out.WriteString("</tr></thead><tbody>\n")
	for _, row := range table.Rows {
		out.WriteString("<tr>")
		for _, value := range row {
			out.WriteString("<td>" + html.EscapeString(value.String()) + "</td>")
		}
		out.WriteString("</tr>\n")
	}
	out.WriteString("</tbody></table>\n")
	return out.String()
}

var (
	inlineCode   = regexp.MustCompile("`([^`]+)`")
	inlineBold   = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	inlineItalic = regexp.MustCompile(`\*([^*]+)\*`)
	inlineLink   = regexp.MustCompile(`\[([^\]]+)\]\((https?://[^)\s]+)\)`)
)

// renderMarkdown renders the prose subset: headings, paragraphs, bullet and
// numbered lists, pipe tables, fenced examples, and inline code/bold/italic
// links. The source is escaped first, so a tag in the notebook is text here.
func renderMarkdown(source string) string {
	lines := strings.Split(source, "\n")
	var out strings.Builder
	paragraph := make([]string, 0, 8)
	inList := ""
	flushParagraph := func() {
		if len(paragraph) == 0 {
			return
		}
		out.WriteString("<p>" + renderInline(strings.Join(paragraph, " ")) + "</p>\n")
		paragraph = paragraph[:0]
	}
	closeList := func() {
		if inList != "" {
			out.WriteString("</" + inList + ">\n")
			inList = ""
		}
	}
	flush := func() {
		flushParagraph()
		closeList()
	}
	for index := 0; index < len(lines); index++ {
		line := lines[index]
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			flush()
			continue
		}
		if level, text, ok := heading(trimmed); ok {
			flush()
			levelText := fmt.Sprintf("%d", level)
			out.WriteString("<h" + levelText + ">" + renderInline(text) + "</h" + levelText + ">\n")
			continue
		}
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			flush()
			marker := trimmed[:3]
			var code strings.Builder
			for index++; index < len(lines); index++ {
				if strings.HasPrefix(strings.TrimSpace(lines[index]), marker) {
					break
				}
				code.WriteString(lines[index])
				code.WriteByte('\n')
			}
			out.WriteString("<pre><code>" + html.EscapeString(strings.TrimRight(code.String(), "\n")) + "</code></pre>\n")
			continue
		}
		if strings.HasPrefix(trimmed, "|") && isPipeRow(trimmed) {
			flush()
			var header []string
			var rows [][]string
			for ; index < len(lines); index++ {
				current := strings.TrimSpace(lines[index])
				if !isPipeRow(current) {
					index--
					break
				}
				if isMarkdownSeparator(current) {
					continue
				}
				cells := splitPipeRow(current)
				if header == nil {
					header = cells
					continue
				}
				rows = append(rows, cells)
			}
			out.WriteString("<table class=\"data\"><thead><tr>")
			for _, cell := range header {
				out.WriteString("<th>" + renderInline(cell) + "</th>")
			}
			out.WriteString("</tr></thead><tbody>\n")
			for _, row := range rows {
				out.WriteString("<tr>")
				for _, cell := range row {
					out.WriteString("<td>" + renderInline(cell) + "</td>")
				}
				out.WriteString("</tr>\n")
			}
			out.WriteString("</tbody></table>\n")
			continue
		}
		if strings.HasPrefix(trimmed, "- ") || strings.HasPrefix(trimmed, "* ") {
			flushParagraph()
			if inList != "ul" {
				closeList()
				out.WriteString("<ul>\n")
				inList = "ul"
			}
			out.WriteString("<li>" + renderInline(strings.TrimSpace(trimmed[2:])) + "</li>\n")
			continue
		}
		if matched, _ := regexp.MatchString(`^\d+\.\s+`, trimmed); matched {
			flushParagraph()
			if inList != "ol" {
				closeList()
				out.WriteString("<ol>\n")
				inList = "ol"
			}
			text := regexp.MustCompile(`^\d+\.\s+`).ReplaceAllString(trimmed, "")
			out.WriteString("<li>" + renderInline(text) + "</li>\n")
			continue
		}
		closeList()
		paragraph = append(paragraph, trimmed)
	}
	flush()
	return out.String()
}

func heading(trimmed string) (int, string, bool) {
	level := 0
	for level < len(trimmed) && trimmed[level] == '#' {
		level++
	}
	if level == 0 || level > 6 || level >= len(trimmed) || trimmed[level] != ' ' {
		return 0, "", false
	}
	return level, strings.TrimSpace(trimmed[level+1:]), true
}

// renderInline applies the inline subset to already-escaped text.
func renderInline(text string) string {
	escaped := html.EscapeString(text)
	escaped = inlineCode.ReplaceAllString(escaped, "<code>$1</code>")
	escaped = inlineBold.ReplaceAllString(escaped, "<strong>$1</strong>")
	escaped = inlineItalic.ReplaceAllString(escaped, "<em>$1</em>")
	escaped = inlineLink.ReplaceAllString(escaped, `<a href="$2">$1</a>`)
	return escaped
}

const notebookCSS = `:root{color-scheme:light dark}body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;line-height:1.6;margin:0;background:#faf9f7;color:#1f2328}
main{max-width:960px;margin:0 auto;padding:2rem}
h1{border-bottom:2px solid #d0d7de;padding-bottom:.3em}h2,h3{margin-top:1.6em}
pre{overflow-x:auto;padding:.8em;border-radius:6px;background:#f0f1f3;border:1px solid #d0d7de}
pre.source{background:#eef3f8}pre.result{background:#f5f5f5;margin:.3em 0}
table.data{border-collapse:collapse;margin:.8em 0;font-size:.92em}table.data th,table.data td{border:1px solid #c9d1d9;padding:.35em .6em;text-align:left}
table.data thead{background:#eaeef2}tr.FAIL{background:#ffe8e8}tr.pass{background:#eefaf0}
.cell{border-left:3px solid #9db4c8;padding-left:1rem;margin:1.6em 0}.error{color:#b42318;font-weight:600}
.figure svg{max-width:100%;height:auto}
.assertions table{border-collapse:collapse}.assertions td,.assertions th{border:1px solid #c9d1d9;padding:.3em .6em}
@media print{body{background:#fff}main{max-width:none}.cell{break-inside:avoid}}`
