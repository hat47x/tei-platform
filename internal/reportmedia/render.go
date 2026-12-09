package reportmedia

import (
	"context"
	"errors"
	"fmt"
)

// Renderer turns one neutral document into bytes of one medium.
type Renderer func(context.Context, Document) (Rendered, error)

// Rendered is the bytes of one medium plus the media type a caller stores them
// under. It is not an issued report: nothing here records that the bytes were
// delivered, and a caller that needs issuance has to keep its own record.
type Rendered struct {
	Bytes     []byte
	MediaType string
	// Format is the name the caller selected, so a response can say what it
	// produced without sniffing the bytes.
	Format string
	// Face names the text face: Helvetica for built-in PDF faces, the embedded
	// PostScript name for supplied PDF fonts, or Calibri for XLSX cells.
	Face string
}

// ErrRenderBudget reports a document whose rendered size exceeds the caller's
// budget. It is a resource refusal, not a statement about the document.
var ErrRenderBudget = errors.New("report exceeds the render budget")

// FormatXLSX and FormatPDF are the medium names the CLI accepts. They are the
// closed set this package renders; Formats lists them in report order.
const (
	FormatXLSX = "xlsx"
	FormatPDF  = "pdf"
)

// Formats lists every medium this package renders, in report order.
var Formats = []string{FormatXLSX, FormatPDF}

// IsFormat reports whether name is a medium this package renders.
func IsFormat(name string) bool { return name == FormatXLSX || name == FormatPDF }

// DefaultMaxBytes is the render budget `tei view` applies. It is a resource
// policy of the command, not a statement about any document.
const DefaultMaxBytes = 32 << 20

// Select returns the renderer for one format.
func Select(format string) (Renderer, error) {
	switch format {
	case "xlsx":
		return func(ctx context.Context, document Document) (Rendered, error) {
			if err := ctx.Err(); err != nil {
				return Rendered{}, err
			}
			bytes, err := XLSX(document)
			if err != nil {
				return Rendered{}, err
			}
			return Rendered{Bytes: bytes, MediaType: MediaTypeXLSX, Format: FormatXLSX, Face: xlsxSheetFont}, nil
		}, nil
	case FormatPDF:
		return func(ctx context.Context, document Document) (Rendered, error) {
			if err := ctx.Err(); err != nil {
				return Rendered{}, err
			}
			bytes, face, err := pdfWithOptionsFace(document, PDFOptions{})
			if err != nil {
				return Rendered{}, err
			}
			return Rendered{Bytes: bytes, MediaType: MediaTypePDF, Format: FormatPDF, Face: face}, nil
		}, nil
	default:
		return nil, fmt.Errorf("unsupported report medium %q", format)
	}
}

// Render renders one document into one medium with the default layout. A nil
// context is refused rather than treated as "no cancellation", so a caller
// cannot accidentally render an unbounded document.
func Render(ctx context.Context, document Document, format string, maxBytes int) (Rendered, error) {
	return RenderWithOptions(ctx, document, format, LayoutOptions{}, maxBytes)
}

// LayoutOptions carries the layout choices that do not change the document.
// They are choices about how one medium is arranged, so the document the
// renderer receives is the same whichever options are passed.
type LayoutOptions struct {
	// Book adds a title page and a table of contents to a PDF. It is ignored by
	// a medium that has no page sequence.
	Book bool
	// Landscape widens a PDF page for a wide table.
	Landscape bool
	// Font is a TrueType font program the caller supplies for text the built-in
	// faces cannot encode. TEI bundles no font and reads none from the operating
	// system on its own: the caller chooses the face and answers for its licence.
	// An empty value keeps the built-in Latin faces.
	Font []byte
}

// RenderWithOptions renders one document into one medium with explicit layout
// options.
func RenderWithOptions(ctx context.Context, document Document, format string, options LayoutOptions, maxBytes int) (Rendered, error) {
	if ctx == nil {
		return Rendered{}, fmt.Errorf("render context is required")
	}
	if maxBytes <= 0 {
		return Rendered{}, fmt.Errorf("a positive byte budget is required")
	}
	if format == FormatPDF {
		bytes, face, err := pdfWithOptionsFace(document, PDFOptions{Book: options.Book, Landscape: options.Landscape, Font: options.Font})
		if err != nil {
			return Rendered{}, err
		}
		if len(bytes) > maxBytes {
			return Rendered{}, ErrRenderBudget
		}
		return Rendered{Bytes: bytes, MediaType: MediaTypePDF, Format: FormatPDF, Face: face}, nil
	}
	renderer, err := Select(format)
	if err != nil {
		return Rendered{}, err
	}
	rendered, err := renderer(ctx, document)
	if err != nil {
		return Rendered{}, err
	}
	if len(rendered.Bytes) > maxBytes {
		return Rendered{}, ErrRenderBudget
	}
	return rendered, nil
}
