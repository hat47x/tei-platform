package sharedacceptance

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"tei/internal/sourceedit"
)

// set-attribute-max-length changes one existing Data attribute's max-length
// cell. It is the sibling of set-attribute-required: a typed candidate, not a
// file-write endpoint. The number counts Unicode code points (#6939).
const opSetAttributeMaxLength = "set-attribute-max-length"

func normalizeSetAttributeMaxLength(op Operation) (Operation, error) {
	if err := onlyFields(op, "id", "maxLength"); err != nil {
		return op, err
	}
	if op.Placement != "" {
		return op, fmt.Errorf("%s does not accept placement; the Source Index selects the declaration", op.Op)
	}
	id, err := canonical("id", op.ID)
	if err != nil {
		return op, err
	}
	if op.MaxLength == nil || *op.MaxLength < 1 {
		return op, fmt.Errorf("%s requires maxLength as a positive whole number", op.Op)
	}
	n := *op.MaxLength
	return Operation{Op: opSetAttributeMaxLength, ID: string(id), MaxLength: &n}, nil
}

func resolveSetAttributeMaxLength(s snapshot, op Operation) []Diagnostic {
	key := operationKey(op)
	fail := func(code, format string, args ...any) []Diagnostic {
		return []Diagnostic{{Code: code, Message: fmt.Sprintf(format, args...), Subject: key}}
	}
	attr, owner, ok := attributeOf(s, op.ID)
	if !ok {
		return fail("ATTRIBUTE_NOT_FOUND", "attribute %s is absent from the current Canonical World", op.ID)
	}
	current := ""
	if attr.MaxLength != nil {
		current = strconv.Itoa(*attr.MaxLength)
	}
	if attr.MaxLength != nil && *attr.MaxLength == *op.MaxLength {
		return fail("ATTRIBUTE_MAX_LENGTH_UNCHANGED", "attribute %s already has max-length %s", op.ID, current)
	}
	location, ok := s.loaded.Sources["semantic-data:"+owner]
	if !ok {
		return fail("ATTRIBUTE_SOURCE_NOT_FOUND", "Data %s has no exact Source Index declaration", owner)
	}
	if !strings.HasSuffix(location.File, ".tei.md") {
		return fail("ATTRIBUTE_SOURCE_FORMAT_UNSUPPORTED", "attribute %s must be authored as a tei.authoring/v1 Data table", op.ID)
	}
	original, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(location.File)))
	if err != nil {
		return fail("ATTRIBUTE_SOURCE_UNREADABLE", "read %s: %v", location.File, err)
	}
	cell, err := sourceedit.MaxLengthMarkdownCell(original, owner, op.ID)
	if err != nil {
		return fail("ATTRIBUTE_MAX_LENGTH_ANCHOR_UNRESOLVED", "%v", err)
	}
	// The parser accepts "03" for 3, so compare values rather than spellings.
	written := ""
	if cell.Text != "" {
		n, err := strconv.Atoi(cell.Text)
		if err != nil {
			return fail("ATTRIBUTE_MAX_LENGTH_SOURCE_MISMATCH", "attribute %s Source max-length is not a number", op.ID)
		}
		written = strconv.Itoa(n)
	}
	if written != current {
		return fail("ATTRIBUTE_MAX_LENGTH_SOURCE_MISMATCH", "attribute %s Source and Canonical max-length differ", op.ID)
	}
	return nil
}

// replaceAttributeMaxLengthCell modifies only the parsed cell's source bytes.
func replaceAttributeMaxLengthCell(content []byte, owner string, op Operation) ([]byte, string, error) {
	if op.MaxLength == nil {
		return nil, "", fmt.Errorf("maxLength is absent")
	}
	plan, err := sourceedit.PlanMaxLengthCell(content, owner, op.ID, *op.MaxLength)
	if err != nil {
		return nil, "", err
	}
	return plan.ResultBytes(), plan.Before, nil
}
