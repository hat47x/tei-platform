package reportmedia

import (
	"fmt"
	"unicode/utf8"
)

// EscapeText silently substitutes invalid XML characters. Refuse text that
// this renderer cannot represent rather than change a business value.
func validateXLSXText(text string) error {
	if !utf8.ValidString(text) {
		return fmt.Errorf("%w: invalid UTF-8", ErrUnsupportedCharacter)
	}
	for _, r := range text {
		if r == '\t' || r == '\n' || r == '\r' || (r >= 0x20 && r <= 0xD7FF) || (r >= 0xE000 && r <= 0xFFFD) || (r >= 0x10000 && r <= 0x10FFFF) {
			continue
		}
		return fmt.Errorf("%w: XML character U+%04X", ErrUnsupportedCharacter, r)
	}
	return nil
}

// Check the text this renderer writes, including headings and source labels.
// Do not restrict the neutral document or other media to the XML repertoire.
func validateXLSXDocumentText(document Document) error {
	source := document.Source
	texts := []string{document.Title, source.Application, source.Pattern, source.Kind, source.SemanticFingerprint}
	if source.Template != nil {
		texts = append(texts, source.Template.Name, source.Template.Path, source.Template.Fingerprint)
	}
	for _, text := range texts {
		if err := validateXLSXText(text); err != nil {
			return err
		}
	}
	for _, section := range document.Sections {
		if err := validateXLSXText(section.Heading); err != nil {
			return err
		}
		for _, field := range section.Fields {
			if err := validateXLSXText(field.Label); err != nil {
				return err
			}
			if err := validateXLSXText(field.Value.Display()); err != nil {
				return err
			}
		}
		if table := section.Table; table != nil {
			for _, column := range table.Columns {
				if err := validateXLSXText(column); err != nil {
					return err
				}
			}
			for _, row := range table.Rows {
				for _, cell := range row {
					if err := validateXLSXText(cell.Display()); err != nil {
						return err
					}
				}
			}
		}
		for _, note := range section.Notes {
			if err := validateXLSXText(note); err != nil {
				return err
			}
		}
	}
	for _, line := range document.Footer {
		if err := validateXLSXText(line); err != nil {
			return err
		}
	}
	return nil
}
