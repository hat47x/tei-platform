package schematosemantic

import (
	"fmt"
	"strings"

	"tei/internal/core"
	"tei/internal/semantic"
)

// RenderSource writes a projected namespace as TEI source text that a
// Workspace can load.
//
// The projection alone answers a machine-readable model: its relation keys name
// attributes by their canonical ID (`public_child_parent_id`), because that is
// how the model addresses them. A source states them by the symbol the
// declaration gives them, and a relation's target by the target Data's symbol,
// because a source is written in one namespace and a reader sees local names.
//
// I measured the mismatch: writing the projection into `semantic/*.tei` as the
// IDs came out produced
//
//	UNKNOWN_SEMANTIC_RELATION_KEY_SOURCE_ATTRIBUTE  relation … refers to unknown source attribute public_child_parent_id
//	UNKNOWN_SEMANTIC_RELATION_TARGET               relation … targets unknown semantic data public_parent
//
// so the model described a namespace that could not be written back. This
// renderer states the symbols, resolves each ID back to the symbol its
// declaration carries, and keeps the rest of the projection (nullability,
// candidate keys, the Owner-acceptance mark) as it stands.
//
// A Data or attribute whose ID has no symbol is rendered by its ID, so nothing
// is silently dropped: the source then fails to load with a message naming the
// unknown subject, which is the honest outcome for a projection that could not
// name what it saw.
func RenderSource(result ProjectionResult) string {
	namespace := result.Namespace

	// A source states a subject by its symbol, and names its Data by the symbol
	// of a sibling namespace when the relation crosses one. Build the lookup the
	// renderer needs: ID -> symbol, and Data ID -> the name a relation targets.
	attributeSymbols := map[core.CanonicalID]string{}
	dataNames := map[core.CanonicalID]string{}
	for _, data := range namespace.Data {
		name := dataName(data, namespace.ID)
		dataNames[data.ID] = name
		for _, attribute := range data.Attributes {
			attributeSymbols[attribute.ID] = attribute.Symbol
		}
	}

	var out strings.Builder
	fmt.Fprintf(&out, "namespace %s\n", string(namespace.ID))
	// The comment states where the observation came from, and it follows the
	// provenance: a projection of a saved schema snapshot is not a live
	// introspection, and calling it one would be a false claim in the text a
	// reader reads. The live wording is unchanged.
	fmt.Fprintf(&out, "\n// Generated from %s: %s at %s\n",
		observationPhrase(result.Provenance.Source), result.Provenance.Source, result.Provenance.CapturedAt)

	for _, data := range namespace.Data {
		fmt.Fprintf(&out, "\ndata %s {\n", dataName(data, namespace.ID))
		for _, attribute := range data.Attributes {
			// The parser defaults an attribute to nullable and reads the word
			// `required` to tighten it, so only that word is written.
			must := ""
			if attribute.Required {
				must = " required"
			}
			fmt.Fprintf(&out, "    attribute %s type %s%s\n", attribute.Symbol, attribute.TypeRef, must)
		}
		for _, relation := range data.Relations {
			// The target is a Data of this namespace or of a sibling one; a source
			// writes it the way its own declaration names it.
			target := relationTargetName(namespace.ID, dataNames, relation.Target)
			fmt.Fprintf(&out, "    relation %s to %s %s\n", relation.Symbol, target, cardinalityOf(relation))
			for _, key := range relation.Keys {
				from := attributeSymbols[key.SourceAttribute]
				if from == "" {
					from = string(key.SourceAttribute)
				}
				to := attributeSymbols[key.TargetAttribute]
				if to == "" {
					to = string(key.TargetAttribute)
				}
				fmt.Fprintf(&out, "        key %s.%s.%s -> %s.%s.%s\n",
					string(namespace.ID), dataName(data, namespace.ID), from,
					string(namespace.ID), relationTargetLeaf(namespace, relation.Target), to)
			}
		}
		out.WriteString("}\n")
	}

	// Candidate keys are stated as a comment: a source has no declaration for
	// them, and the projection marks a physical key as a candidate the Owner has
	// not accepted. Writing them as a comment keeps the information where a
	// reader of the source can see it without claiming a declaration the DSL does
	// not have.
	if len(namespace.Data) > 0 {
		out.WriteString("\n// Candidate keys the projection derived from physical constraints.\n")
		out.WriteString("// The Owner has not accepted any of them as a business key.\n")
		for _, data := range namespace.Data {
			for _, key := range data.CandidateKeys {
				fmt.Fprintf(&out, "//   %s on %s: %s\n", key.Symbol, dataName(data, namespace.ID), joinSymbols(attributeSymbols, key.Attributes))
			}
		}
	}
	return out.String()
}

// observationPhrase states, in prose, where the observation the projection
// describes came from. The live wording is the one the renderer has always
// used; a saved snapshot says so, because it is not a live introspection.
func observationPhrase(source string) string {
	switch source {
	case liveIntrospectionSource:
		return "live introspection"
	case savedSnapshotSource:
		return "a saved schema snapshot"
	default:
		return source
	}
}

// dataName returns the symbol a Data is declared by. An empty symbol falls back
// to the ID's own symbol so a declaration still names something.
func dataName(data semantic.Data, namespace core.CanonicalID) string {
	if data.Symbol != "" {
		return data.Symbol
	}
	return string(data.ID)
}

// targetData finds the projected Data a relation points at, so its attributes
// can be named in the target's own terms.
func targetData(namespace semantic.Namespace, id core.CanonicalID) *semantic.Data {
	for i := range namespace.Data {
		if namespace.Data[i].ID == id {
			return &namespace.Data[i]
		}
	}
	return nil
}

// relationTargetName states a relation's target the way a source writes it:
// `<namespace>.<data>`, which is what the loader resolves. The projection
// addresses the target by canonical ID, so the symbol is looked up and prefixed
// with the namespace the source declares.
func relationTargetName(namespace core.CanonicalID, dataNames map[core.CanonicalID]string, target core.CanonicalID) string {
	leaf := dataNames[target]
	if leaf == "" {
		leaf = relationTargetLeafByID(target)
	}
	if string(namespace) == "" {
		return leaf
	}
	return string(namespace) + "." + leaf
}

// relationTargetLeaf is the target Data's own name, without the namespace.
func relationTargetLeaf(namespace semantic.Namespace, target core.CanonicalID) string {
	for _, data := range namespace.Data {
		if data.ID == target {
			return dataName(data, namespace.ID)
		}
	}
	return relationTargetLeafByID(target)
}

// relationTargetLeafByID falls back to the ID's last segment, which is the Data
// name the projection derived, so an unresolved target still states something
// the diagnostic can name.
func relationTargetLeafByID(target core.CanonicalID) string {
	text := string(target)
	if dot := strings.LastIndex(text, "."); dot >= 0 {
		return text[dot+1:]
	}
	return text
}

// cardinalityOf states the cardinality a relation carries. The projection leaves
// it empty because a foreign key alone does not say whether the target may
// repeat, so the source states the one the constraint proves: many child rows
// may point at one parent row.
func cardinalityOf(relation semantic.Relation) string {
	if string(relation.Cardinality) != "" {
		return string(relation.Cardinality)
	}
	return "one"
}

// joinSymbols lists a candidate key's attributes by symbol, for the comment.
func joinSymbols(symbols map[core.CanonicalID]string, ids []core.CanonicalID) string {
	var parts []string
	for _, id := range ids {
		if symbol, ok := symbols[id]; ok {
			parts = append(parts, symbol)
			continue
		}
		parts = append(parts, string(id))
	}
	return strings.Join(parts, ", ")
}
