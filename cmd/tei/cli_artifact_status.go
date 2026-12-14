package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"tei/internal/artifact"
)

// artifactStatusArgs is the grammar of artifact-status. The Workspace, the
// application and the published directory are all named, never inferred: the
// comparison needs the declaration that produces the artifacts and the
// directory a previous publication wrote, and neither can stand in for the
// other.
type artifactStatusArgs struct {
	workspace   string
	application string
	published   string
}

// artifactStatusFlagSet builds the grammar once, so the parser and the help
// listing read the same set.
func artifactStatusFlagSet(args *artifactStatusArgs) *flag.FlagSet {
	fs := flag.NewFlagSet("artifact-status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.StringVar(&args.workspace, "workspace", "", "TEI workspace directory the current artifacts are derived from")
	fs.StringVar(&args.application, "application", "", "application whose derived artifacts are compared")
	fs.StringVar(&args.published, "published", "", "directory a previous artifacts -out publication wrote, read only")
	return fs
}

// artifactStatusReport is the command's result. The comparison states the
// differences; the remediation states what the read could and could not propose.
type artifactStatusReport struct {
	Comparison  artifact.PublicationComparison        `json:"comparison"`
	Remediation artifact.PublicationRemediationReport `json:"remediation"`
}

// runArtifactStatusCommand compares the artifacts a previous publication wrote
// with the artifacts the current declaration derives.
func runArtifactStatusCommand(argv []string, out io.Writer) (int, error) {
	var args artifactStatusArgs
	fs := artifactStatusFlagSet(&args)
	if err := fs.Parse(argv); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			printHelp(out, fs, "artifact-status")
			return 0, nil
		}
		return resultInvalidArgument(out, "artifact-status", err.Error())
	}
	return artifactStatusJSON(out, args, fs.NArg())
}

// artifactStatusJSON is the command body, separate from argument parsing so a
// test can exercise it without building a process.
func artifactStatusJSON(out io.Writer, args artifactStatusArgs, extraArgs int) (int, error) {
	if extraArgs != 0 {
		return resultInvalidArgument(out, "artifact-status",
			"artifact-status does not accept positional arguments")
	}
	if args.workspace == "" {
		return resultInvalidArgument(out, "artifact-status",
			"artifact-status requires -workspace: the declaration is not inferred")
	}
	if args.application == "" {
		return resultInvalidArgument(out, "artifact-status",
			"artifact-status requires -application: which artifacts to compare is not inferred")
	}
	if args.published == "" {
		return resultInvalidArgument(out, "artifact-status",
			"artifact-status requires -published: a publication that was not named was not observed")
	}
	set, loaded, _, err := artifact.RenderWorkspaceWithIndex(args.workspace, args.application)
	if err != nil {
		return emitResult(out, resultFailure("artifact-status", resultCodeWorkspaceLoadFailed, err), 2)
	}
	publishedManifest, publishedFindings, err := artifact.ReadPublishedManifest(args.published)
	if err != nil {
		return resultInvalidArgument(out, "artifact-status",
			fmt.Sprintf("read -published: %v", err))
	}
	comparison, err := artifact.ComparePublication(args.published, publishedManifest, publishedFindings, args.application, set)
	if err != nil {
		// An unverifiable published manifest or a current set with no artifacts
		// is an input problem: comparing against it would report differences
		// against a set that was never established.
		return resultInvalidArgument(out, "artifact-status", err.Error())
	}
	identity := loaded.Identity()
	report := artifactStatusReport{
		Comparison:  comparison,
		Remediation: artifact.SuggestPublicationRemediation(comparison, set),
	}
	return emitResult(out, resultEnvelopeWithWorkspace("artifact-status", "", report, &identity), 0)
}
