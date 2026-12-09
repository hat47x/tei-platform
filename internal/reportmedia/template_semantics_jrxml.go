package reportmedia

import (
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"
)

// readTemplateJRXML reads the fields printed by expressions and the groups a
// JRXML layout declares. Only the top-level detail band repeats per record.
func readTemplateJRXML(content []byte) (fields, repeats, groups []string, err error) {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	declared := map[string]bool{}
	depth, detail, expression := 0, 0, 0
	root := false
	var text strings.Builder
	for {
		token, tokenErr := decoder.Token()
		if tokenErr == io.EOF {
			break
		}
		if tokenErr != nil {
			return nil, nil, nil, tokenErr
		}
		switch t := token.(type) {
		case xml.StartElement:
			depth++
			if depth == 1 {
				if root || t.Name.Local != "jasperReport" {
					return nil, nil, nil, fmt.Errorf("root is not jasperReport")
				}
				root = true
			}
			if depth == 2 && t.Name.Local == "detail" {
				detail = depth
			}
			if t.Name.Local == "field" || (depth == 2 && t.Name.Local == "group") {
				for _, attr := range t.Attr {
					if attr.Name.Local == "name" {
						if t.Name.Local == "field" {
							declared[attr.Value] = true
						} else {
							groups = append(groups, attr.Value)
						}
					}
				}
			}
			if t.Name.Local == "textFieldExpression" && expression == 0 {
				expression = depth
				text.Reset()
			}
		case xml.CharData:
			if expression != 0 {
				text.Write(t)
			}
		case xml.EndElement:
			if expression == depth {
				remaining := text.String()
				for {
					start := strings.Index(remaining, "$F{")
					if start < 0 {
						break
					}
					remaining = remaining[start+3:]
					end := strings.IndexByte(remaining, '}')
					if end < 0 {
						break
					}
					name := remaining[:end]
					if !containsStringItem(fields, name) {
						fields = append(fields, name)
					}
					if detail != 0 && !containsStringItem(repeats, name) {
						repeats = append(repeats, name)
					}
					remaining = remaining[end+1:]
				}
				expression = 0
			}
			if detail == depth {
				detail = 0
			}
			depth--
		}
	}
	if !root {
		return nil, nil, nil, fmt.Errorf("no jasperReport root")
	}
	for _, name := range fields {
		if !declared[name] {
			return nil, nil, nil, fmt.Errorf("field %q is not declared", name)
		}
	}
	return fields, repeats, groups, nil
}
