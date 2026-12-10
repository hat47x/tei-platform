package main

import (
	"fmt"
	"os"

	"tei/internal/operations"
	"tei/internal/screenhtml"
)

// writeApplicationScreenHTML prints the generated document.
func writeApplicationScreenHTML(markup operations.ScreenMarkup) error {
	rendered, err := screenhtml.Render(markup)
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(rendered)
	return err
}

// writeApplicationScreenHTMLFile writes the generated document to a file.
func writeApplicationScreenHTMLFile(markup operations.ScreenMarkup, outPath string) error {
	if outPath == "" {
		return fmt.Errorf("the output path is empty")
	}
	rendered, err := screenhtml.Render(markup)
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, rendered, 0o644)
}
