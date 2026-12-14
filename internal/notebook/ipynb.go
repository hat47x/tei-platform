package notebook

// Jupyter interoperability. A notebook is useful only if a trial can be taken
// out of it, so the native Markdown form and nbformat 4.5 are two renderings of
// the same cells. The parser reads the code cells as `tei` cells: a Jupyter
// code cell is exactly where a reader would put one of this grammar's
// statements. The renderer preserves prose, code, tables, figures and errors so
// a consumer sees the run, not only a transcript of names.

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ipynbDocument is the subset of nbformat 4.5 this package reads. A field the
// format defines but this reader does not need stays unread; the source is
// decoded separately because the format allows a string or an array of lines.
type ipynbDocument struct {
	NBFormat      int            `json:"nbformat"`
	NBFormatMinor int            `json:"nbformat_minor"`
	Metadata      map[string]any `json:"metadata"`
	Cells         []ipynbCell    `json:"cells"`
}

type ipynbCell struct {
	CellType string          `json:"cell_type"`
	Source   json.RawMessage `json:"source"`
	Metadata map[string]any  `json:"metadata"`
	Outputs  []ipynbOutput   `json:"outputs"`
}

type ipynbOutput struct {
	OutputType string          `json:"output_type"`
	Name       string          `json:"name,omitempty"`
	Text       json.RawMessage `json:"text,omitempty"`
	Data       map[string]any  `json:"data,omitempty"`
	Ename      string          `json:"ename,omitempty"`
	Evalue     string          `json:"evalue,omitempty"`
	Traceback  []string        `json:"traceback,omitempty"`
}

// ParseIPynb reads nbformat 4.x into a Notebook. Only `code` cells become
// executable cells; a markdown cell is prose, and an unknown cell type is kept
// as prose rather than silently executed. The title follows the first level-1
// heading in prose, the same rule as the Markdown reader.
func ParseIPynb(source []byte) (*Notebook, error) {
	var document ipynbDocument
	if err := json.Unmarshal(source, &document); err != nil {
		return nil, fmt.Errorf("parse ipynb: %w", err)
	}
	if document.NBFormat != 4 {
		return nil, fmt.Errorf("parse ipynb: nbformat %d is not 4", document.NBFormat)
	}
	if len(document.Cells) == 0 {
		return nil, fmt.Errorf("parse ipynb: no cells")
	}
	notebook := &Notebook{}
	for index, cell := range document.Cells {
		text, err := ipynbSourceText(cell.Source)
		if err != nil {
			return nil, fmt.Errorf("parse ipynb: cell %d: %w", index+1, err)
		}
		switch cell.CellType {
		case "code":
			notebook.Cells = append(notebook.Cells, Cell{Kind: CellCode, Text: text, Info: "ipynb", StartLine: index + 1})
		case "markdown":
			notebook.Cells = append(notebook.Cells, Cell{Kind: CellMarkdown, Text: text, StartLine: index + 1})
			if notebook.Title == "" {
				if title := firstHeading(text); title != "" {
					notebook.Title = title
				}
			}
		default:
			notebook.Cells = append(notebook.Cells, Cell{Kind: CellMarkdown, Text: text, StartLine: index + 1})
		}
	}
	return notebook, nil
}

// ipynbSourceText decodes the source field. nbformat permits both a string and
// an array of lines; anything else is a malformed file, not an empty cell.
func ipynbSourceText(source json.RawMessage) (string, error) {
	if len(source) == 0 {
		return "", nil
	}
	var text string
	if err := json.Unmarshal(source, &text); err == nil {
		return text, nil
	}
	var lines []string
	if err := json.Unmarshal(source, &lines); err != nil {
		return "", fmt.Errorf("source is neither a string nor an array of lines")
	}
	return strings.Join(lines, ""), nil
}

// firstHeading returns the text of the first "# " line in a Markdown cell.
func firstHeading(markdown string) string {
	for _, line := range strings.Split(markdown, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
	}
	return ""
}

// RenderIPynb writes the executed cells as nbformat 4.5. Assignment
// observations become text so a reader sees what the cell bound; tables become
// text/markdown, figures become image/svg+xml, and a failed cell becomes an
// error output. No execution count is invented for prose cells.
func RenderIPynb(document HTMLDocument) ([]byte, error) {
	ipynb := map[string]any{
		"nbformat":       4,
		"nbformat_minor": 5,
		"metadata": map[string]any{
			"kernelspec":    map[string]any{"name": "tei-notebook", "display_name": "TEI Notebook", "language": "tei"},
			"language_info": map[string]any{"name": "tei"},
		},
		"cells": []any{},
	}
	cells := make([]any, 0, len(document.Cells))
	count := 0
	for index, cell := range document.Cells {
		cellID := fmt.Sprintf("tei-%d", index+1)
		if cell.Cell.Kind == CellMarkdown {
			cells = append(cells, map[string]any{
				"cell_type": "markdown",
				"id":        cellID,
				"metadata":  map[string]any{},
				"source":    splitLines(cell.Cell.Text),
			})
			continue
		}
		count++
		outputs := make([]any, 0, len(cell.Observations)+1)
		if cell.Error != "" {
			outputs = append(outputs, map[string]any{
				"output_type": "error",
				"ename":       "NotebookError",
				"evalue":      cell.Error,
				"traceback":   []string{cell.Error},
			})
		}
		for _, observation := range cell.Observations {
			outputs = append(outputs, ipynbOutputs(observation, count)...)
		}
		cells = append(cells, map[string]any{
			"cell_type":       "code",
			"id":              cellID,
			"execution_count": count,
			"metadata":        map[string]any{"tei": map[string]any{}},
			"source":          splitLines(cell.Cell.Text),
			"outputs":         outputs,
		})
	}
	ipynb["cells"] = cells
	bytes, err := json.MarshalIndent(ipynb, "", " ")
	if err != nil {
		return nil, fmt.Errorf("render ipynb: %w", err)
	}
	return append(bytes, '\n'), nil
}

// ipynbOutputs renders one observation. A table is markdown text so a Jupyter
// reader shows it as a table; a figure keeps its SVG instead of being rastered.
func ipynbOutputs(observation Observation, executionCount int) []any {
	text := ""
	if observation.Assignment {
		text = observation.Name + " = " + observation.Value.String()
	}
	media := "text/plain"
	switch observation.Value.Kind {
	case KindTable:
		text = renderTableMarkdown(observation.Value.Table)
		media = "text/markdown"
	case KindFigure:
		return []any{map[string]any{
			"output_type": "display_data",
			"data":        map[string]any{"image/svg+xml": observation.Value.Figure},
			"metadata":    map[string]any{},
		}}
	}
	if text == "" {
		text = observation.Value.String()
	}
	return []any{map[string]any{
		"output_type":     "execute_result",
		"data":            map[string]any{media: text + "\n"},
		"metadata":        map[string]any{},
		"execution_count": executionCount,
	}}
}

// splitLines splits a cell into the line array nbformat writes, keeping the
// newline at the end of each line. A consumer that joins the array gets the
// cell text back exactly.
func splitLines(text string) []string {
	if text == "" {
		return []string{}
	}
	lines := strings.SplitAfter(text, "\n")
	if len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines
}
