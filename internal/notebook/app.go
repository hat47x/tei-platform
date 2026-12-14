package notebook

// RenderApp produces a standalone, read-only analysis application from the
// tables a notebook bound. It is the promoted form a person can hand to a
// colleague who has no Go toolchain: the data travels inside the file, the
// page filters and sorts it, and a CSV of the current view can be downloaded.
//
// This is an Excel replacement view, not a TEI application declaration. It
// reads data and never writes beside itself, so it cannot become a second
// source of meaning. The manifest's nextSteps still names the TEI Workspace
// and target path for a formal application.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"strings"
)

// appTable is one table in the embedded application data.
type appTable struct {
	Name    string      `json:"name"`
	Columns []appColumn `json:"columns"`
	Rows    [][]any     `json:"rows"`
}

type appColumn struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

// appDocument is the JSON payload embedded in the page.
type appDocument struct {
	Title   string     `json:"title"`
	Tables  []appTable `json:"tables"`
	Figures []string   `json:"figures,omitempty"`
}

// RenderApp renders one HTML page. It refuses no tables because an app with no
// data has nothing to show; the caller decides whether a notebook without a
// bound table should still be promoted as a report.
func RenderApp(title string, tables []NamedTable, figures []string) ([]byte, error) {
	if strings.TrimSpace(title) == "" {
		title = "notebook"
	}
	if len(tables) == 0 {
		return nil, fmt.Errorf("app needs at least one bound table")
	}
	document := appDocument{Title: title, Figures: figures}
	names := map[string]bool{}
	for _, named := range tables {
		if named.Table == nil {
			return nil, fmt.Errorf("app table is nil")
		}
		if strings.TrimSpace(named.Name) == "" {
			return nil, fmt.Errorf("app table name is empty")
		}
		if names[named.Name] {
			return nil, fmt.Errorf("app table name %q appears twice", named.Name)
		}
		names[named.Name] = true
		if err := named.Table.Validate(); err != nil {
			return nil, fmt.Errorf("app table %q: %w", named.Name, err)
		}
		table := appTable{Name: named.Name}
		for _, column := range named.Table.Columns {
			table.Columns = append(table.Columns, appColumn{Name: column.Name, Kind: string(column.Kind)})
		}
		for _, row := range named.Table.Rows {
			cells := make([]any, len(row))
			for i, cell := range row {
				cells[i] = appCell(cell)
			}
			table.Rows = append(table.Rows, cells)
		}
		document.Tables = append(document.Tables, table)
	}
	payload, err := json.Marshal(document)
	if err != nil {
		return nil, fmt.Errorf("app data: %w", err)
	}
	// A table value may contain "</script>". Encoding it as \u003c keeps the
	// JSON inert inside the script element without changing the decoded text.
	payload = bytes.ReplaceAll(payload, []byte("<"), []byte(`\u003c`))
	payload = bytes.ReplaceAll(payload, []byte(">"), []byte(`\u003e`))
	payload = bytes.ReplaceAll(payload, []byte("&"), []byte(`\u0026`))

	var page strings.Builder
	page.WriteString("<!DOCTYPE html>\n<html lang=\"ja\">\n<head>\n<meta charset=\"utf-8\">\n")
	page.WriteString("<meta name=\"viewport\" content=\"width=device-width, initial-scale=1\">\n")
	page.WriteString("<title>" + html.EscapeString(title) + "</title>\n")
	page.WriteString("<style>" + appCSS + "</style>\n</head>\n<body>\n")
	page.WriteString("<main>\n<h1>" + html.EscapeString(title) + "</h1>\n")
	page.WriteString("<p class=\"lead\">A read-only snapshot produced by <code>tei notebook</code>. " +
		"Filtering and sorting happen in this browser; the data stays in this file.</p>\n")
	page.WriteString("<div class=\"controls\"><label>table <select id=\"table-select\"></select></label>" +
		"<label>filter <input id=\"filter\" type=\"search\" placeholder=\"substring in any cell\"></label>" +
		"<span id=\"count\" class=\"count\"></span><button id=\"download\" type=\"button\">CSV of this view</button></div>\n")
	page.WriteString("<div class=\"table-wrap\"><table id=\"data\"><thead></thead><tbody></tbody></table></div>\n")
	page.WriteString("<section id=\"figures\"></section>\n")
	page.WriteString("<script id=\"tei-notebook-data\" type=\"application/json\">" + string(payload) + "</script>\n")
	page.WriteString("<script>" + appScript + "</script>\n")
	page.WriteString("</main>\n</body>\n</html>\n")
	return []byte(page.String()), nil
}

// appCell maps a typed cell to a JSON scalar. A null stays null so the browser
// can show it distinctly; a number stays a number so sorting is numeric.
func appCell(value Value) any {
	switch value.Kind {
	case KindNumber:
		return value.Number
	case KindTruth:
		return value.Truth
	case KindText:
		return value.Text
	}
	return nil
}

const appCSS = `:root{color-scheme:light dark}body{font-family:system-ui,-apple-system,"Segoe UI",sans-serif;margin:0;background:#faf9f7;color:#1f2328}
main{max-width:1100px;margin:0 auto;padding:1.5rem}
h1{border-bottom:2px solid #d0d7de;padding-bottom:.3em}
.lead{color:#57606a}.controls{display:flex;gap:1rem;flex-wrap:wrap;align-items:center;margin:1em 0}
.controls label{display:flex;gap:.4em;align-items:center}.controls select,.controls input{padding:.35em;border:1px solid #c9d1d9;border-radius:4px;background:#fff}
button{padding:.4em .8em;border:1px solid #c9d1d9;border-radius:4px;background:#f6f8fa;cursor:pointer}
.count{color:#57606a;font-size:.9em}
.table-wrap{overflow:auto;max-height:70vh;border:1px solid #d0d7de;border-radius:6px}
table{border-collapse:collapse;width:100%;font-size:.9em}thead th{position:sticky;top:0;background:#eaeef2;cursor:pointer;user-select:none;padding:.4em .6em;border-bottom:1px solid #c9d1d9;text-align:left}
tbody td{padding:.35em .6em;border-bottom:1px solid #eaeef2;vertical-align:top}tbody tr:nth-child(even){background:#f6f8fa}
td.null{color:#8c959f;font-style:italic}section#figures{display:flex;gap:1rem;flex-wrap:wrap;margin-top:2rem}section#figures svg{max-width:100%;height:auto;border:1px solid #d0d7de;border-radius:6px;background:#fff}
@media print{.controls{display:none}.table-wrap{max-height:none;overflow:visible}}`

const appScript = `(function(){
  const data = JSON.parse(document.getElementById('tei-notebook-data').textContent);
  const select = document.getElementById('table-select');
  const filter = document.getElementById('filter');
  const table = document.getElementById('data');
  const head = table.querySelector('thead');
  const body = table.querySelector('tbody');
  const count = document.getElementById('count');
  const download = document.getElementById('download');
  let sortColumn = -1, sortDirection = 1;

  data.tables.forEach(function(t, i){ const option = document.createElement('option'); option.value = String(i); option.textContent = t.name; select.appendChild(option); });
  if (data.figures && data.figures.length) {
    const section = document.getElementById('figures');
    data.figures.forEach(function(svg){ const div = document.createElement('div'); div.innerHTML = svg; section.appendChild(div); });
  }

  function current(){ return data.tables[Number(select.value)]; }
  function valueText(v){ return v === null ? '' : String(v); }
  function render(){
    const t = current();
    const needle = filter.value.trim().toLowerCase();
    const rows = t.rows.filter(function(row){ return !needle || row.some(function(v){ return valueText(v).toLowerCase().indexOf(needle) >= 0; }); });
    if (sortColumn >= 0) {
      rows.sort(function(a, b){
        const left = a[sortColumn], right = b[sortColumn];
        if (left === null) return 1; if (right === null) return -1;
        if (typeof left === 'number' && typeof right === 'number') return (left - right) * sortDirection;
        return valueText(left).localeCompare(valueText(right)) * sortDirection;
      });
    }
    head.innerHTML = '';
    const headerRow = document.createElement('tr');
    t.columns.forEach(function(column, index){
      const th = document.createElement('th');
      th.textContent = column.name + (index === sortColumn ? (sortDirection === 1 ? ' ▲' : ' ▼') : '');
      th.addEventListener('click', function(){
        if (sortColumn === index) { sortDirection = -sortDirection; } else { sortColumn = index; sortDirection = 1; }
        render();
      });
      headerRow.appendChild(th);
    });
    head.appendChild(headerRow);
    body.innerHTML = '';
    const visible = rows.slice(0, 5000);
    visible.forEach(function(row){
      const tr = document.createElement('tr');
      t.columns.forEach(function(_, index){
        const td = document.createElement('td');
        const v = row[index];
        if (v === null) { td.textContent = '(null)'; td.className = 'null'; }
        else { td.textContent = String(v); }
        tr.appendChild(td);
      });
      body.appendChild(tr);
    });
    count.textContent = rows.length + ' row(s)' + (rows.length > visible.length ? ' (showing first ' + visible.length + ')' : '');
    download.onclick = function(){
      const lines = [t.columns.map(function(c){ return c.name; }).join(',')];
      rows.forEach(function(row){ lines.push(row.map(function(v){ const s = valueText(v); return /[",\n]/.test(s) ? '"' + s.replace(/"/g, '""') + '"' : s; }).join(',')); });
      const blob = new Blob([lines.join('\n') + '\n'], {type: 'text/csv;charset=utf-8'});
      const link = document.createElement('a'); link.href = URL.createObjectURL(blob); link.download = t.name + '.csv'; link.click();
      setTimeout(function(){ URL.revokeObjectURL(link.href); }, 1000);
    };
  }
  select.addEventListener('change', function(){ sortColumn = -1; render(); });
  filter.addEventListener('input', render);
  render();
})();`
