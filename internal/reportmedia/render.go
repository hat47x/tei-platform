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
			return Rendered{Bytes: bytes, MediaType: MediaTypeXLSX, Format: FormatXLSX}, nil
		}, nil
	case FormatPDF:
		return func(ctx context.Context, document Document) (Rendered, error) {
			if err := ctx.Err(); err != nil {
				return Rendered{}, err
			}
			bytes, err := PDF(document)
			if err != nil {
				return Rendered{}, err
			}
			return Rendered{Bytes: bytes, MediaType: MediaTypePDF, Format: FormatPDF}, nil
		}, nil
	default:
		return nil, fmt.Errorf("unsupported report medium %q", format)
	}
}

// Render renders one document into one medium. A nil context is refused rather
// than treated as "no cancellation", so a caller cannot accidentally render an
// unbounded document.
func Render(ctx context.Context, document Document, format string, maxBytes int) (Rendered, error) {
	if ctx == nil {
		return Rendered{}, fmt.Errorf("render context is required")
	}
	if maxBytes <= 0 {
		return Rendered{}, fmt.Errorf("a positive byte budget is required")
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
