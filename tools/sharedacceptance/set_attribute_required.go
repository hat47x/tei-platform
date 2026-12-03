package sharedacceptance

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"tei/internal/sourceedit"
	"tei/internal/syntax"
)

// set-attribute-required changes one existing Data attribute's required cell.
// This is a typed change candidate evaluated by Shared Acceptance, NOT an
// unrestricted Studio file-write endpoint. Its implementation consumes the
// same tei.authoring/v1 parser and byte coordinates as the Workspace Loader.
const opSetAttributeRequired = "set-attribute-required"

func normalizeSetAttributeRequired(op Operation) (Operation, error) {
	if err := onlyFields(op, "id", "required"); err != nil {
		return op, err
	}
	if op.Placement != "" {
		return op, fmt.Errorf("%s does not accept placement; the Source Index selects the declaration", op.Op)
	}
	id, err := canonical("id", op.ID)
	if err != nil {
		return op, err
	}
	if op.Required == nil {
		return op, fmt.Errorf("%s requires an explicit true or false", op.Op)
	}
	required := *op.Required
	return Operation{Op: opSetAttributeRequired, ID: string(id), Required: &required}, nil
}

// requiredMarkdownCell delegates the exact authoring byte coordinates to the
// shared read-only planner. The acceptance and write checks stay here.
func requiredMarkdownCell(content []byte, dataID, attributeID string) (syntax.MarkdownCell, error) {
	return sourceedit.RequiredMarkdownCell(content, dataID, attributeID)
}

func resolveSetAttributeRequired(s snapshot, op Operation) []Diagnostic {
	key := operationKey(op)
	fail := func(code, format string, args ...any) []Diagnostic {
		return []Diagnostic{{Code: code, Message: fmt.Sprintf(format, args...), Subject: key}}
	}
	attr, owner, ok := attributeOf(s, op.ID)
	if !ok {
		return fail("ATTRIBUTE_NOT_FOUND", "attribute %s is absent from the current Canonical World", op.ID)
	}
	if op.Required == nil {
		return fail("REQUIRED_CHOICE_ABSENT", "attribute %s requires an explicit boolean", op.ID)
	}
	if attr.Required == *op.Required {
		return fail("ATTRIBUTE_REQUIRED_UNCHANGED", "attribute %s already has required=%t", op.ID, attr.Required)
	}
	location, ok := s.loaded.Sources["semantic-data:"+owner]
	if !ok {
		return fail("ATTRIBUTE_SOURCE_NOT_FOUND", "Data %s has no exact Source Index declaration", owner)
	}
	// Native .tei syntax has different source coordinates. It must not be
	// modified by treating its text as a Markdown table.
	if !strings.HasSuffix(location.File, ".tei.md") {
		return fail("ATTRIBUTE_SOURCE_FORMAT_UNSUPPORTED", "attribute %s must be authored as a tei.authoring/v1 Data table", op.ID)
	}
	original, err := os.ReadFile(filepath.Join(s.root, filepath.FromSlash(location.File)))
	if err != nil {
		return fail("ATTRIBUTE_SOURCE_UNREADABLE", "read %s: %v", location.File, err)
	}
	cell, err := requiredMarkdownCell(original, owner, op.ID)
	if err != nil {
		return fail("ATTRIBUTE_REQUIRED_ANCHOR_UNRESOLVED", "%v", err)
	}
	if (cell.Text == "yes") != attr.Required {
		return fail("ATTRIBUTE_REQUIRED_SOURCE_MISMATCH", "attribute %s Source and Canonical required value differ", op.ID)
	}
	return nil
}

// replaceAttributeRequiredCell modifies only the parsed cell's exact source
// byte interval. All whitespace, prose, tables, newlines and sugar survive.
func replaceAttributeRequiredCell(content []byte, owner string, op Operation) ([]byte, string, error) {
	if op.Required == nil {
		return nil, "", fmt.Errorf("required choice is absent")
	}
	plan, err := sourceedit.PlanRequiredCell(content, owner, op.ID, *op.Required)
	if err != nil {
		return nil, "", err
	}
	return plan.ResultBytes(), plan.Before, nil
}
