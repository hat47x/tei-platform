package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"tei/internal/core"
	"tei/internal/database/persistence"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/typemapping"
	"tei/internal/validation"
	"tei/internal/workspace"
)

// storageProposalSchemaVersion is the response shape of `tei type-storage`.
const storageProposalSchemaVersion = "tei.cli.type-storage/v0"

// storageProposal is the whole answer: the correspondence table, and what this
// program would propose for the attributes of the loaded Workspace.
//
// The proposal is the one place a proposal and a declaration meet, and they are
// kept apart: a proposal names the storage this program would choose, and a
// column of the Workspace is what an author wrote. Neither is changed here.
type storageProposal struct {
	SchemaVersion   string                    `json:"schemaVersion"`
	Correspondence  typemapping.Table         `json:"correspondence"`
	Workspace       *storageWorkspaceProposal `json:"workspace,omitempty"`
	AuthorityLimits []string                  `json:"authorityLimits"`
}

// storageWorkspaceProposal is the per-attribute answer for one Workspace.
type storageWorkspaceProposal struct {
	Attributes []storageAttributeProposal `json:"attributes"`
	// Unproposed names the attributes the table has no storage for, so a reader
	// sees the gap instead of finding a proposal for everything.
	Unproposed []string `json:"unproposed"`
	// Findings are the validation diagnostics that concern a storage type, so
	// the proposal and the refusal are read in one answer.
	Findings []validation.Diagnostic `json:"findings"`
	// StoredButNotProposed names the declared columns whose storage is not the
	// one this program would propose, and says what the table calls the pair.
	// It is a question for the database owner, not a verdict: a lossy pair may
	// be exactly what the business needs, and this program does not know.
	StoredButNotProposed []storageDrift `json:"storedButNotProposed"`
}

// storageAttributeProposal is one attribute: what it is declared as, what this
// program would propose, and, when the attribute is stored, what it is stored as.
type storageAttributeProposal struct {
	Attribute core.CanonicalID `json:"attribute"`
	TypeRef   core.CanonicalID `json:"typeRef"`
	// StdType is the standard primitive the TypeRef resolves to. It is empty
	// when the type does not resolve to one, which is reported rather than
	// guessed.
	StdType  typemapping.StdType     `json:"stdType,omitempty"`
	Storage  persistence.StorageType `json:"proposedStorage,omitempty"`
	Proposed bool                    `json:"proposed"`
	// Reason says why no storage is proposed, when none is.
	Reason string `json:"reason,omitempty"`
	// Stored is the storage the Workspace's persistence mapping declares, when
	// exactly one mapping stores this attribute.
	Stored *storedStorage `json:"stored,omitempty"`
}

// storedStorage is one declared column's storage and the table's answer about it.
type storedStorage struct {
	Mapping core.CanonicalID              `json:"mapping"`
	Column  string                        `json:"column"`
	Storage persistence.StorageType       `json:"storage"`
	Meaning typemapping.Meaning           `json:"meaning"`
	Verdict typemapping.ValidationVerdict `json:"validation"`
	Note    string                        `json:"note,omitempty"`
}

// storageDrift is one declared pair that is not the proposal.
type storageDrift struct {
	Attribute core.CanonicalID        `json:"attribute"`
	Stored    persistence.StorageType `json:"stored"`
	Proposed  persistence.StorageType `json:"proposed"`
	Meaning   typemapping.Meaning     `json:"meaning"`
	Note      string                  `json:"note,omitempty"`
}

// runTypeStorageCommand answers the correspondence, and, when a Workspace is
// given, proposes one storage per attribute and compares it with what is
// declared. It is read-only: it loads a Workspace and writes a report.
func runTypeStorageCommand(workspacePath, stdTypeArg, outPath string) error {
	var workspaceAnswer *storageWorkspaceProposal
	if workspacePath != "" {
		loaded, err := workspace.Load(workspacePath)
		if err != nil {
			return err
		}
		answer := proposeStorageForWorkspace(loaded.World)
		workspaceAnswer = &answer
	}
	// A named standard type narrows the table: the whole matrix is 84 rows and a
	// reader asking about one type should not have to find it.
	table := typemapping.Correspondence()
	if stdTypeArg != "" {
		std := typemapping.StdType(stdTypeArg)
		if !std.Known() {
			return fmt.Errorf("-std-type %q is not a standard type; values are %s",
				stdTypeArg, strings.Join(stdTypeNames(), ", "))
		}
		if workspacePath != "" {
			return fmt.Errorf("-std-type narrows the correspondence table and cannot be combined with -workspace, which proposes for every attribute")
		}
		filtered := make([]typemapping.Pair, 0, len(table.Pairs))
		for _, pair := range table.Pairs {
			if pair.StdType == std {
				filtered = append(filtered, pair)
			}
		}
		table.Pairs = filtered
	}
	answer := storageProposal{
		SchemaVersion:  storageProposalSchemaVersion,
		Correspondence: table,
		Workspace:      workspaceAnswer,
		AuthorityLimits: []string{
			"the-answer-is-read-only-it-writes-no-source-and-no-database",
			"a-proposal-is-a-suggestion-for-the-database-owner-not-an-applied-column",
			"a-declared-storage-is-what-an-author-wrote-not-evidence-that-it-was-created",
			"stored-but-not-proposed-is-a-question-not-a-verdict",
		},
	}
	if outPath == "" {
		writeJSON(answer)
		return nil
	}
	encoded, err := json.MarshalIndent(answer, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(outPath, append(encoded, byte(10)), 0o644)
}

func stdTypeNames() []string {
	names := make([]string, len(typemapping.StdTypes))
	for i, std := range typemapping.StdTypes {
		names[i] = string(std)
	}
	return names
}

// proposeStorageForWorkspace derives one answer per declared attribute and
// compares it with the declared persistence columns.
func proposeStorageForWorkspace(world ir.World) storageWorkspaceProposal {
	types := typemapping.TypesOf(world.Semantics)
	stored := map[core.CanonicalID]storedStorage{}
	// A second mapping of the same attribute is ambiguity, not a second answer.
	ambiguous := map[core.CanonicalID]bool{}
	for _, mapping := range world.Persistence {
		for _, column := range mapping.Columns {
			if _, exists := stored[column.Attribute]; exists {
				ambiguous[column.Attribute] = true
				continue
			}
			entry := storedStorage{
				Mapping: mapping.ID,
				Column:  column.Column,
				Storage: column.Storage,
			}
			stored[column.Attribute] = entry
		}
	}
	var attributes []semantic.Attribute
	for _, namespace := range world.Semantics {
		for _, data := range namespace.Data {
			attributes = append(attributes, data.Attributes...)
		}
	}
	sort.Slice(attributes, func(i, j int) bool { return attributes[i].ID < attributes[j].ID })
	out := storageWorkspaceProposal{
		Attributes:           []storageAttributeProposal{},
		Unproposed:           []string{},
		Findings:             validation.Validate(world),
		StoredButNotProposed: []storageDrift{},
	}
	for _, attribute := range attributes {
		item := storageAttributeProposal{
			Attribute: attribute.ID,
			TypeRef:   attribute.TypeRef,
		}
		if std, ok := typemapping.ResolveStdType(types, attribute.TypeRef); ok {
			item.StdType = std
			if proposal, has := typemapping.Preferred(std); has {
				item.Storage = proposal
				item.Proposed = true
			} else {
				item.Reason = fmt.Sprintf("%s has no storage in this vocabulary that carries its meaning", std)
				out.Unproposed = append(out.Unproposed, string(attribute.ID))
			}
		} else {
			item.Reason = fmt.Sprintf("%s does not resolve to a standard type; this program proposes a storage only for the standard types", attribute.TypeRef)
			out.Unproposed = append(out.Unproposed, string(attribute.ID))
		}
		if declared, ok := stored[attribute.ID]; ok {
			answer, known := typemapping.PairFor(item.StdType, declared.Storage)
			if item.StdType != "" && known {
				declared.Meaning = answer.Meaning
				declared.Verdict = answer.Verdict
				declared.Note = answer.Note
			}
			item.Stored = &declared
			if item.Proposed && declared.Storage != item.Storage {
				out.StoredButNotProposed = append(out.StoredButNotProposed, storageDrift{
					Attribute: attribute.ID,
					Stored:    declared.Storage,
					Proposed:  item.Storage,
					Meaning:   declared.Meaning,
					Note:      declared.Note,
				})
			}
			if ambiguous[attribute.ID] {
				// The mapping is not one answer; say so on the item rather than
				// reporting the first mapping as if it were the whole story.
				item.Reason = strings.TrimSpace(item.Reason + " the attribute is stored by more than one mapping, so the stored storage shown is the first")
			}
		}
		out.Attributes = append(out.Attributes, item)
	}
	return out
}
