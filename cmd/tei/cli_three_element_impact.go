package main

import (
	"errors"
	"flag"
	"io"
	"strings"

	"tei/internal/threeelement"
)

// runThreeElementImpact exposes the package's existing AnalyzeImpact as a
// read-only projection. AnalyzeImpact had no caller at all before this (#6113,
// method contract §35.3), so the answer a developer needs before an edit was
// available only from Go code.
//
// The subcommand does not grow the answer: it resolves the subject, refuses a
// kind or an ID the model does not declare, and returns the declared edges that
// name the subject together with what the projection does not judge. An empty
// impact list carries emptyMeans, so "nothing references it" is not read as
// "nothing depends on it".
//
// The grammar comes from threeElementImpactFlagSet, the same builder the help
// listing and the discovery table are checked against, so this command cannot
// accept a flag its advertisement omits.
func runThreeElementImpact(args []string, out io.Writer) (int, error) {
	var parsed threeElementImpactArgs
	fs := threeElementImpactFlagSet("three-element impact", &parsed)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "three-element impact")
			return 0, nil
		}
		return failThreeElement(resultCodeInvalidArgument, err.Error(), 2, out)
	}
	if strings.TrimSpace(parsed.model) == "" || strings.TrimSpace(parsed.subjectID) == "" ||
		strings.TrimSpace(parsed.subjectKind) == "" {
		return failThreeElement(resultCodeInvalidArgument,
			"three-element impact requires -model, -subject-id and -subject-kind", 2, out)
	}
	model, err := loadThreeElementModel(parsed.model)
	if err != nil {
		return failThreeElement(threeElementCodeModelLoadFailed, err.Error(), 2, out)
	}
	analysis, err := threeelement.AnalyzeChangeImpact(model, parsed.subjectID, parsed.subjectKind)
	if err != nil {
		switch {
		case errors.Is(err, threeelement.ErrImpactSubjectKindUnsupported):
			return failThreeElement(threeElementCodeImpactSubjectKindUnsupported, err.Error(), 2, out)
		default:
			return failThreeElement(threeElementCodeImpactSubjectNotFound, err.Error(), 2, out)
		}
	}
	report := threeelement.ValidateModel(model)
	return writeThreeElementResponse(out, threeElementResponse{
		SchemaVersion: "tei.cli.three-element.impact/v0",
		// The projection was produced. It does not say the model is sound, that
		// the edges are complete, or that anyone accepted a change.
		OK:      true,
		OKScope: threeelement.OKScopeProjectionProducedOnly,
		Result: struct {
			threeelement.ImpactAnalysis
			// StructuralOK is the same ValidateModel verdict the other projection
			// commands carry, computed from the same loaded model.
			StructuralOK bool `json:"structuralOk"`
		}{
			ImpactAnalysis: analysis,
			StructuralOK:   report.OK,
		},
	}, 0)
}
