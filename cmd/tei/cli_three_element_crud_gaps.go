package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementCRUDGaps exposes the package's existing GenerateCRUDGaps as a
// read-only projection.
//
// GenerateCRUDGaps had a test caller and no product caller, so the one check
// that compares "a function-to-data reference is declared" against "a CRUD cell
// covers it" could only be run from Go code. `tei three-element crud` lists the
// cells that exist; it cannot show the cell that is missing, because a missing
// cell is not a row.
//
// The subcommand does not grow the answer. It loads the model, reports each gap
// with the reference that implies it, and states what an empty list does and
// does not establish: no gap means every declared function-to-data reference has
// a CRUD cell with the operations this layer can judge, not that the model is
// complete or that the data access is implemented.
func runThreeElementCRUDGaps(args []string, out io.Writer) (int, error) {
	var modelPath string
	fs := threeElementModelFlagSet("three-element crud-gaps", &modelPath)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element crud-gaps")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(modelPath) == "" {
		return failThreeElement(resultCodeInvalidArgument, "three-element crud-gaps requires -model", 2, out)
	}
	if err := validateRepeatableArguments("three-element crud-gaps", args); err != nil {
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	model, err := loadThreeElementModel(modelPath)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}

	gaps := threeelement.GenerateCRUDGaps(model)
	report := threeelement.ValidateModel(model)
	projection := threeelement.CRUDGapProjection{
		SchemaVersion:    "tei.three-element.crud-gaps/v0",
		ModelFingerprint: threeelement.ModelFingerprint(model),
		Gaps:             gaps,
		EmptyMeans:       "",
		// The vocabularies come from the package accessors rather than being
		// re-spelled here, so the published list and the test that pins it
		// cannot drift from what this projection actually emits.
		NotCovered:      threeelement.CRUDGapProjectionNotCovered(),
		AuthorityLimits: threeelement.CRUDGapProjectionAuthorityLimits(),
	}
	if len(gaps) == 0 {
		// An empty answer is easy to read as "nothing is wrong". Say what it
		// actually established: every declared reference has a cell, and
		// nothing beyond that.
		projection.EmptyMeans = "every declared function-to-data reference has a CRUD definition with a read; it does not mean the model is complete or the access is implemented"
	}
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.crud-gaps/v0",
		OK:            true,
		OKScope:       threeelement.OKScopeProjectionProducedOnly,
		Result: struct {
			threeelement.CRUDGapProjection
			// StructuralOK is the same ValidateModel verdict the other
			// projection commands carry, from the same loaded model.
			StructuralOK bool `json:"structuralOk"`
		}{
			CRUDGapProjection: projection,
			StructuralOK:      report.OK,
		},
	}, 0)
}
