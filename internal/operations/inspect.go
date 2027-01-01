package operations

import (
	"encoding/json"
	"fmt"
	"strings"

	apprelease "tei/internal/application/release"
	"tei/internal/database/release"
	"tei/internal/ir"
	"tei/internal/releaseplan"
	"tei/internal/sourceindex"
	"tei/internal/workspace"
)

// Inspection codes distinguish invalid input, a missing or ambiguous canonical
// declaration, and kinds that this initial read-only surface does not support.
const (
	InspectionInvalidSubject  = "INVALID_SUBJECT"
	InspectionUnsupportedKind = "UNSUPPORTED_SUBJECT_KIND"
	InspectionNotFound        = "SUBJECT_NOT_FOUND"
	InspectionAmbiguous       = "SUBJECT_AMBIGUOUS"
	// InspectionStaleSnapshot is the code for a caller-supplied snapshot
	// fingerprint that this read does not reproduce. It is the same code trace
	// uses, so a caller that holds either token reads one value for "the
	// Workspace changed under me".
	InspectionStaleSnapshot = "STALE_SNAPSHOT"
	// InspectionSnapshotUnsupported means a selected read-only Provider has no
	// supported operation that re-reads the current Source before comparing
	// an expected snapshot. It is not a Writer or Review capability.
	InspectionSnapshotUnsupported = "SNAPSHOT_UNSUPPORTED"
)

type InspectionError struct {
	Code    string
	Message string
}

func (e *InspectionError) Error() string { return e.Message }

// SubjectInspection is a transport-neutral projection of one exact Canonical
// Subject from the normalized World, with Source Index evidence. Its World
// fingerprint is descriptive, not a revision token or an acceptance grant.
type SubjectInspection struct {
	SchemaVersion string              `json:"schemaVersion"`
	Effect        string              `json:"effect"`
	Subject       sourceindex.Subject `json:"subject"`
	Canonical     json.RawMessage     `json:"canonical"`
	// SnapshotFingerprint binds WorldFingerprint and SourceIndexFingerprint to
	// one value a caller can hand back through InspectOptions.ExpectedFingerprint.
	// The two halves answer different questions, so a caller comparing only one
	// of them cannot tell a source move from an edit; this token covers both.
	SnapshotFingerprint    string `json:"snapshotFingerprint"`
	WorldFingerprint       string `json:"worldFingerprint"`
	SourceIndexFingerprint string `json:"sourceIndexFingerprint"`
	SourceStatus           string `json:"sourceStatus"`
	// Workspace names the Workspace this inspection was read from (#3181). The
	// same Canonical ID may exist in several Workspaces with different meaning,
	// and worldFingerprint identifies content, not the Workspace.
	Workspace *workspace.WorkspaceIdentity `json:"workspace,omitempty"`
	Sources   SubjectSources               `json:"sources"`
	// AuthorityLimits states what this answer does not grant. The inspection
	// carries Source paths and reference counts, so a reader must not read the
	// presence of a location as editability, acceptance, or an exposure
	// permission (#1178). trace and catalog carry the same kind of statement.
	AuthorityLimits []string `json:"authorityLimits"`
}

// InspectionAuthorityLimits is the fixed set of statements this read-only answer
// makes about its own authority. It is a constant list, not a per-caller
// decision: naming a Source location never grants write or acceptance authority,
// and a local read is not permission to disclose the answer to another party
// (#1178). An Authorization decision that narrows disclosure is a separate
// question and is not claimed here.
func InspectionAuthorityLimits() []string {
	return []string{
		"inspection-is-a-derived-read-only-projection",
		"source-location-is-not-semantic-acceptance",
		"source-location-is-not-write-authority",
		"local-read-is-not-disclosure-permission",
	}
}

// InspectOptions carries the caller's preconditions for one inspection.
type InspectOptions struct {
	// ExpectedFingerprint is a snapshot fingerprint an earlier inspection of
	// this subject returned. A nonempty value that this read does not reproduce
	// fails with STALE_SNAPSHOT instead of answering: the caller cannot
	// otherwise tell whether two reads of one subject saw the same Workspace.
	// An empty value performs no check.
	ExpectedFingerprint string
}

// InspectSubject reads one Workspace, then projects its already-normalized World
// and Source Index. It must not infer a subject from a source path or synthesize
// canonical meaning from a Source Index reference.
func InspectSubject(root string, subject sourceindex.Subject) (SubjectInspection, error) {
	return InspectSubjectWithOptions(root, subject, InspectOptions{})
}

// InspectSubjectWithOptions is InspectSubject with the caller's preconditions
// applied. The subject is resolved before any precondition is judged, so a
// missing subject stays SUBJECT_NOT_FOUND rather than being reported as a stale
// snapshot, and the fingerprints the comparison needs exist by then.
func InspectSubjectWithOptions(root string, subject sourceindex.Subject, options InspectOptions) (SubjectInspection, error) {
	inspection, err := inspectSubject(root, subject)
	if err != nil {
		return SubjectInspection{}, err
	}
	if err := CheckInspectionSnapshot(
		inspection.WorldFingerprint, inspection.SourceIndexFingerprint, options.ExpectedFingerprint,
	); err != nil {
		return SubjectInspection{}, err
	}
	return inspection, nil
}

func inspectSubject(root string, subject sourceindex.Subject) (SubjectInspection, error) {
	if subject.Kind == "" || subject.ID == "" ||
		subject.Kind != strings.TrimSpace(subject.Kind) ||
		subject.ID != strings.TrimSpace(subject.ID) {
		return SubjectInspection{}, &InspectionError{
			Code: InspectionInvalidSubject, Message: "subject kind and id must be nonempty exact identities",
		}
	}
	if !SupportedInspectionKind(subject.Kind) {
		return SubjectInspection{}, &InspectionError{
			Code: InspectionUnsupportedKind, Message: unsupportedInspectionKindMessage(subject.Kind),
		}
	}
	loaded, err := workspace.Load(root)
	if err != nil {
		return SubjectInspection{}, &ValidationFailure{Stage: StageLoad, Err: err}
	}
	// Resolve the Canonical Subject before deriving provenance. A source
	// reference alone is never proof of a canonical declaration.
	canonical, err := inspectCanonical(loaded.World, subject)
	if err != nil {
		return SubjectInspection{}, err
	}
	idx, err := workspace.BuildSourceIndex(root, loaded)
	if err != nil {
		return SubjectInspection{}, &ValidationFailure{Stage: StageSourceIndex, Err: err}
	}
	// The tail is shared with the one-load read in
	// workspace_subject_read.go, so the two cannot drift apart.
	return inspectionFromResolved(loaded, idx, subject, canonical)
}

// InspectionSubjectKinds is the closed set of subject kinds this read-only
// surface resolves. It is exported so the CLI can advertise the same values it
// accepts, instead of leaving callers to guess or read prose (#3242).
var InspectionSubjectKinds = []string{
	"semantic", "semantic-type", "semantic-data", "semantic-attribute", "semantic-relation",
	"semantic-candidate-key", "semantic-functional-dependency", "semantic-capability", "semantic-validation",
	// An operator contract names the inputs a rule may bind after `is`. It is
	// declared in a semantic namespace and selected by the manifest; without
	// the kind it is only readable through the Source Index, which refuses a
	// canonical answer for its inputs.
	"semantic-operator",
	// A period, calendar, effect rule and run plan are declared semantic elements
	// the Workspace parses, anchors and validates. Without them a designer could
	// declare a closed period, a fiscal calendar, an effect rule or a run plan
	// and then read none of them back: inspect answered UNSUPPORTED_SUBJECT_KIND
	// for a declaration validation had just accepted (#1130).
	"semantic-period", "semantic-calendar", "semantic-effect-rule", "semantic-run-plan",
	"application", "application-pattern", "query",
	// The delivery layer. Without these a designer could validate a migration or
	// a release plan and then have no way to read it back (#4128). A release
	// subject is its owner (the database or the plan), and the projection lists
	// every declared version of that owner.
	"migration", "application-release", "database-release", "solution-release",
	// The binding layer. Without these a designer can declare a database or
	// stand up an environment, then read neither back: model overview names
	// both kinds as NOT covered, and inspect answered UNSUPPORTED_SUBJECT_KIND
	// for each (#4128). A database instance stays out: it is not a World-level
	// declaration, so its identity is scoped to its environment.
	"database", "environment",
	// The persistence layer: a designer can declare that a semantic data type
	// lives in a database table, and model overview already names the kind as
	// not covered. Without this the mapping is only visible through `world`
	// (#4128).
	"persistence-mapping",
}

// SupportedInspectionKind reports whether kind is one of the kinds this
// read-only surface resolves. The CLI advertises the same set through
// InspectionSubjectKinds and validates against it here, so the advertised
// values and the accepted ones cannot drift.
func SupportedInspectionKind(kind string) bool {
	for _, supported := range InspectionSubjectKinds {
		if kind == supported {
			return true
		}
	}
	return false
}

// unsupportedInspectionKindMessage names the kind the caller used and the
// kinds this surface resolves. `inspect`, `model search` and `trace` all accept
// closed kind sets that the catalogue publishes; answering "does not support
// subject kind X" without the list tells the caller the value is wrong and
// nothing about what to write instead (#3242).
//
// The list is read from InspectionSubjectKinds, so it cannot drift from what
// SupportedInspectionKind accepts.
func unsupportedInspectionKindMessage(kind string) string {
	return fmt.Sprintf("inspect does not support subject kind %q; supported kinds: %s",
		kind, strings.Join(InspectionSubjectKinds, ", "))
}

// applicationReleaseSet is the Canonical object for an application-release
// subject. Its top-level id is the application, matching the requested id.
type applicationReleaseSet struct {
	ID       string                  `json:"id"`
	Releases []apprelease.Definition `json:"releases"`
}

// releaseSet is the Canonical object for a database-release subject. Its
// top-level id is the database, matching the requested id, so the projection
// check in ValidateInspectionProjection still holds.
type releaseSet struct {
	ID       string               `json:"id"`
	Releases []release.Definition `json:"releases"`
}

// solutionReleaseSet is the Canonical object for a solution-release subject.
type solutionReleaseSet struct {
	ID       string                   `json:"id"`
	Releases []releaseplan.Definition `json:"releases"`
}

// inspectCanonical works only with normalized IR objects; every candidate is
// selected by kind AND exact canonical ID. Duplicate declarations are rejected
// rather than resolving to whichever item happens to appear first.
func inspectCanonical(world ir.World, subject sourceindex.Subject) (json.RawMessage, error) {
	var matches []any
	switch subject.Kind {
	case "semantic":
		for _, item := range world.Semantics {
			if string(item.ID) == subject.ID {
				matches = append(matches, item)
			}
		}
	case "semantic-type":
		for _, namespace := range world.Semantics {
			for _, item := range namespace.Types {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-capability":
		for _, namespace := range world.Semantics {
			for _, item := range namespace.Capabilities {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-operator":
		// An operator contract is declared, selected by the manifest and
		// implemented; without this kind a designer could declare an operator,
		// read the Source Index reference for it, and then have no canonical way
		// to answer what the operator says its inputs are — the same
		// `UNSUPPORTED_SUBJECT_KIND` dead end every other kind here closed.
		// The Source Index already carries semantic-operator references for a
		// Markdown operator authoring source, so the kind was indexed while the
		// observation path refused it.
		for _, namespace := range world.Semantics {
			for _, item := range namespace.Operators {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-validation":
		for _, namespace := range world.Semantics {
			for _, item := range namespace.Validations {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-period":
		for _, namespace := range world.Semantics {
			for _, item := range namespace.Periods {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-calendar":
		for _, namespace := range world.Semantics {
			for _, item := range namespace.Calendars {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-effect-rule":
		for _, namespace := range world.Semantics {
			for _, item := range namespace.EffectRules {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-run-plan":
		for _, namespace := range world.Semantics {
			for _, item := range namespace.RunPlans {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-candidate-key":
		for _, namespace := range world.Semantics {
			for _, data := range namespace.Data {
				for _, item := range data.CandidateKeys {
					if string(item.ID) == subject.ID {
						matches = append(matches, item)
					}
				}
			}
		}
	case "semantic-functional-dependency":
		for _, namespace := range world.Semantics {
			for _, data := range namespace.Data {
				for _, item := range data.FunctionalDependencies {
					if string(item.ID) == subject.ID {
						matches = append(matches, item)
					}
				}
			}
		}

	case "semantic-data":
		for _, namespace := range world.Semantics {
			for _, item := range namespace.Data {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "semantic-attribute":
		for _, namespace := range world.Semantics {
			for _, data := range namespace.Data {
				for _, item := range data.Attributes {
					if string(item.ID) == subject.ID {
						matches = append(matches, item)
					}
				}
			}
		}
	case "semantic-relation":
		for _, namespace := range world.Semantics {
			for _, data := range namespace.Data {
				for _, item := range data.Relations {
					if string(item.ID) == subject.ID {
						matches = append(matches, item)
					}
				}
			}
		}
	case "application":
		for _, item := range world.Applications {
			if string(item.ID) == subject.ID {
				matches = append(matches, item)
			}
		}
	case "application-pattern":
		for _, app := range world.Applications {
			for _, item := range app.Patterns {
				if string(item.ID) == subject.ID {
					matches = append(matches, item)
				}
			}
		}
	case "persistence-mapping":
		for _, item := range world.Persistence {
			if string(item.ID) == subject.ID {
				matches = append(matches, item)
			}
		}
	case "database":
		for _, item := range world.Databases {
			if string(item.ID) == subject.ID {
				matches = append(matches, item)
			}
		}
	case "environment":
		for _, item := range world.Environments {
			if string(item.ID) == subject.ID {
				matches = append(matches, item)
			}
		}
	case "migration":
		for _, item := range world.Migrations {
			// A migration ID is unique per database only, so "database/ID",
			// the form its source references use, also names it (#4128).
			if qualified := string(item.Database) + "/" + item.ID; subject.ID == qualified {
				item.ID = qualified
			}
			if item.ID == subject.ID {
				matches = append(matches, item)
			}
		}
	case "application-release":
		var versions []apprelease.Definition
		for _, item := range world.ApplicationReleases {
			if string(item.Application) == subject.ID {
				versions = append(versions, item)
			}
		}
		if len(versions) > 0 {
			matches = append(matches, applicationReleaseSet{ID: subject.ID, Releases: versions})
		}
	case "database-release":
		// A database holds several versions, so the subject is the owner and the
		// projection is the set of its releases. Returning one release per
		// declaration would be ambiguous, and inventing a compound id such as
		// "sales_core@4.2.0" would break the rule that the Canonical object's own
		// top-level id equals the requested id.
		var versions []release.Definition
		for _, item := range world.DatabaseReleases {
			if string(item.Database) == subject.ID {
				versions = append(versions, item)
			}
		}
		if len(versions) > 0 {
			matches = append(matches, releaseSet{ID: subject.ID, Releases: versions})
		}
	case "solution-release":
		var versions []releaseplan.Definition
		for _, item := range world.SolutionReleases {
			if string(item.ID) == subject.ID {
				versions = append(versions, item)
			}
		}
		if len(versions) > 0 {
			matches = append(matches, solutionReleaseSet{ID: subject.ID, Releases: versions})
		}
	case "query":
		for _, item := range world.Queries {
			if string(item.ID) == subject.ID {
				matches = append(matches, item)
			}
		}
	default:
		return nil, &InspectionError{
			Code: InspectionUnsupportedKind, Message: unsupportedInspectionKindMessage(subject.Kind),
		}
	}
	if len(matches) == 0 {
		return nil, &InspectionError{
			Code: InspectionNotFound, Message: fmt.Sprintf("canonical subject %s:%s not found", subject.Kind, subject.ID),
		}
	}
	if len(matches) > 1 {
		return nil, &InspectionError{
			Code: InspectionAmbiguous, Message: fmt.Sprintf("canonical subject %s:%s is ambiguous (%d declarations)", subject.Kind, subject.ID, len(matches)),
		}
	}
	raw, err := json.Marshal(matches[0])
	if err != nil {
		return nil, fmt.Errorf("serialize canonical subject: %w", err)
	}
	return raw, nil
}
