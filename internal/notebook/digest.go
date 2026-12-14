package notebook

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// digestTable returns sha256 over a canonical text form of the table: the
// column names and kinds, then every cell in row order. Every field is
// length-prefixed, so a cell containing the separator cannot make two
// different rows canonicalise to the same text.
func digestTable(t *Table) string {
	if t == nil {
		return "sha256:" + digestString("nil")
	}
	var canonical strings.Builder
	canonical.WriteString("version:1\ncolumns\n")
	for _, column := range t.Columns {
		writeDigestField(&canonical, column.Name)
		writeDigestField(&canonical, string(column.Kind))
		canonical.WriteByte('\n')
	}
	canonical.WriteString("rows\n")
	for _, row := range t.Rows {
		for _, cell := range row {
			writeDigestField(&canonical, string(cell.Kind))
			writeDigestField(&canonical, digestCellText(cell))
		}
		canonical.WriteString("row-end\n")
	}
	return "sha256:" + digestString(canonical.String())
}

// writeDigestField writes one length-prefixed field: the count, a colon, the
// text, and a separator. The length is what makes "a\t\ntext\tb" one cell
// distinguishable from the two cells "a" and "b".
func writeDigestField(builder *strings.Builder, text string) {
	builder.WriteString(strconv.Itoa(len(text)))
	builder.WriteByte(':')
	builder.WriteString(text)
	builder.WriteByte(';')
}

func digestCellText(cell Value) string {
	switch cell.Kind {
	case KindNumber:
		return FormatNumber(cell.Number)
	case KindText:
		return cell.Text
	case KindTruth:
		return fmt.Sprintf("%t", cell.Truth)
	}
	return ""
}

func digestString(text string) string {
	sum := sha256.Sum256([]byte(text))
	return hex.EncodeToString(sum[:])
}

// digestReader hashes a byte stream. It is used for the promotion manifest
// where the bytes are already on disk and must not be re-rendered to hash.
func digestReader(r io.Reader) (string, error) {
	hash := sha256.New()
	if _, err := io.Copy(hash, r); err != nil {
		return "", err
	}
	return "sha256:" + hex.EncodeToString(hash.Sum(nil)), nil
}
