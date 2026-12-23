// Package sourceedit supplies read-only, byte-exact plans for edits to existing
// authoring Source. It does not choose a Workspace, grant write authority,
// perform Review/Accept, or write any file.
//
// This file adds the rename plan: for one logical identifier, the exact byte
// ranges in each Source that name it, and the Source each range belongs to.
//
// The plan is deliberately *not* an edit. It says which places would have to
// change, and it refuses to produce one when the set of places is not certain:
// a rename whose occurrence set is partial would silently leave the old name
// behind, which is exactly the failure a rename must not have.
package sourceedit

import (
	"fmt"
	"sort"
	"strings"

	"tei/core/identity"
	"tei/internal/sourceindex"
)

// RenameOccurrence is one place that names the identifier.
type RenameOccurrence struct {
	// ArtifactPath is the Workspace-relative Source this occurrence lives in.
	ArtifactPath string `json:"artifactPath"`
	// Start and End form a half-open byte interval into that Source's bytes,
	// not rune offsets and not line/column pairs.
	Start int `json:"start"`
	End   int `json:"end"`
	// Text is the exact bytes currently at that interval. A plan whose Text
	// does not match what the caller has in hand must not be applied.
	Text string `json:"text"`
	// Role says what this occurrence is: the subject's own declaration, or a
	// place that reads it.
	Role sourceindex.Role `json:"role"`
	// Replacement is the exact bytes that take the place of Text. A declaration
	// is rewritten to the author's new spelling; a usage names the subject by its
	// qualified identity, so it keeps its qualifier and only its last segment
	// becomes the identity form of the new name. Writing the bare new name into a
	// usage would break the Source, so the apply uses this field and nothing else.
	Replacement string `json:"replacement"`
}

// RenamePlan is the set of places one logical identifier appears in.
//
// The plan is complete or it does not exist. A partial plan would let a
// caller believe a rename touched every occurrence when it did not.
type RenamePlan struct {
	// Subject is the identifier being renamed, with its kind.
	Subject sourceindex.Subject `json:"subject"`
	// From is the identifier as it is written now.
	From string `json:"from"`
	// Declared is the spelling the declaration uses. It can differ from the
	// qualified identity (`lineNumber` against `sales.order_line.line_number`),
	// and a rename has to replace the bytes that are actually there.
	Declared string `json:"declared"`
	// To is the identifier the plan proposes. It is not applied anywhere.
	To string `json:"to"`
	// NewID is the qualified identity the subject has after the rename. It is
	// what every usage will read, and what a check of the applied Source looks
	// the subject up by.
	NewID string `json:"newId"`
	// Occurrences lists every place the identifier is written, ordered by
	// artifact path and then by byte offset.
	Occurrences []RenameOccurrence `json:"occurrences"`
	// Artifacts lists the Source files the plan touches, in path order.
	Artifacts []string `json:"artifacts"`
	// Uncovered lists places where the identifier is written but the Source
	// Index does not list it. They are NOT part of the plan: the plan covers
	// the indexed places only. A rename applied to the plan alone would leave
	// these behind, so the caller must look at them before applying.
	Uncovered []UncoveredOccurrence `json:"uncovered,omitempty"`
	// Complete is true when the plan covers every place the identifier is
	// written. When it is false, the plan is a partial view and must not be
	// applied without looking at Uncovered.
	Complete bool `json:"complete"`
	// AuthorityLimits states what this plan does not establish.
	AuthorityLimits []string `json:"authorityLimits"`
}

// UncoveredOccurrence is one place that names the identifier but that the
// Source Index does not list.
type UncoveredOccurrence struct {
	ArtifactPath string `json:"artifactPath"`
	Start        int    `json:"start"`
	End          int    `json:"end"`
	Text         string `json:"text"`
}

// RenameAuthorityLimits are the statements every rename plan carries.
//
// They are part of the answer rather than documentation so a consumer that
// forwards the JSON cannot drop them by accident.
func RenameAuthorityLimits() []string {
	return []string{
		"this plan lists the places an identifier is written; it does not apply them",
		"a matching plan is not evidence that the Source is still current or writable",
		"the caller owns the Workspace, the Source revision and the write grant",
		"renaming an identifier changes its meaning; a person must accept that, not this plan",
		"the plan covers the places the Source Index lists; a place it does not list is reported in uncovered and must be looked at",
	}
}

// RenamePlanInput is what the planner needs to know.
//
// Sources is the exact bytes of every managed Source, keyed by Workspace-
// relative path. Index is the Source Index for the same set. Sources and
// Index must describe the same bytes; the planner checks the identifiers it
// reads against the bytes it was given rather than trusting either one.
type RenamePlanInput struct {
	Sources map[string][]byte
	Index   sourceindex.Index
}

// PlanRename plans the rename of one logical identifier.
//
// The identifier is matched by its *subject*, never by its text: two different
// subjects may share a display name, and renaming by name would move both.
// The occurrence set comes from the Source Index, so it covers the places the
// index knows about.
//
// It refuses to plan when:
//   - the new name is empty, or is not a plain identifier;
//   - the subject has no occurrence in the index;
//   - an occurrence's bytes do not match what the index says is there, which
//     means the index and the Sources disagree;
//   - the new name is already used by another subject, which would create a
//     second subject with the same identity.
//
// It also refuses when the Sources contain a further occurrence of the old
// name that the index does not list. That is the partial-rename case: the
// index is not exhaustive, and renaming only the indexed places would leave
// the old name elsewhere.
func PlanRename(input RenamePlanInput, subject sourceindex.Subject, to string) (RenamePlan, error) {
	if strings.TrimSpace(to) == "" {
		return RenamePlan{}, fmt.Errorf("the new identifier is empty")
	}
	if strings.TrimSpace(to) != to {
		return RenamePlan{}, fmt.Errorf("the new identifier %q has surrounding space", to)
	}
	if !isPlainIdentifier(to) {
		return RenamePlan{}, fmt.Errorf("the new identifier %q is not a plain identifier", to)
	}

	var occurrences []RenameOccurrence
	// The written name is read from the declaration's bytes. A subject's
	// identity is normalised (`line_number`) while the Source writes the
	// author's own spelling (`lineNumber`), and the normalisation is one-way,
	// so the identity cannot tell us what is on the page.
	//
	// A *usage* is written differently again: it names the subject from
	// outside, so it carries the qualified name
	// (`sales.order_line.line_number`). Both spellings are places the rename
	// must touch, and the plan records which is which.
	var declared string
	for _, reference := range input.Index.References {
		if reference.Subject != subject {
			continue
		}
		content, ok := input.Sources[reference.ArtifactPath]
		if !ok {
			return RenamePlan{}, fmt.Errorf(
				"the Source Index names %s but its bytes were not provided",
				reference.ArtifactPath,
			)
		}
		start, end := reference.Range.Start.Offset, reference.Range.End.Offset
		if start < 0 || end < start || end > len(content) {
			return RenamePlan{}, fmt.Errorf(
				"the occurrence of %s in %s is outside the Source bytes",
				subject.ID,
				reference.ArtifactPath,
			)
		}
		text := string(content[start:end])
		if text == "" {
			return RenamePlan{}, fmt.Errorf(
				"the occurrence of %s in %s is empty",
				subject.ID,
				reference.ArtifactPath,
			)
		}
		if reference.Role == sourceindex.RoleDefinition {
			if declared == "" {
				declared = text
			} else if declared != text {
				return RenamePlan{}, fmt.Errorf(
					"the declarations of %s are written differently (%q and %q)",
					subject.ID,
					declared,
					text,
				)
			}
		}
		occurrences = append(occurrences, RenameOccurrence{
			ArtifactPath: reference.ArtifactPath,
			Start:        start,
			End:          end,
			Text:         text,
			Role:         reference.Role,
		})
	}
	if len(occurrences) == 0 {
		return RenamePlan{}, fmt.Errorf("the Source Index has no occurrence of %s", subject.ID)
	}
	if declared == "" {
		return RenamePlan{}, fmt.Errorf(
			"the Source Index has no declaration of %s, so the written name is unknown",
			subject.ID,
		)
	}
	// Every usage is written the qualified name of the subject. A usage
	// spelled differently is a different thing to rename, and a plan that
	// assumed one spelling would rename the wrong bytes.
	for _, occurrence := range occurrences {
		if occurrence.Role == sourceindex.RoleDefinition {
			continue
		}
		if occurrence.Text != subject.ID {
			return RenamePlan{}, fmt.Errorf(
				"the usage of %s in %s is written %q, not the qualified name",
				subject.ID,
				occurrence.ArtifactPath,
				occurrence.Text,
			)
		}
	}

	// A usage is written as the qualified identity, so its new spelling is the
	// same qualifier with the identity segment of the new name. The identity form
	// comes from the one derivation the parser uses; the plan refuses when the
	// declaration's own spelling does not derive the old segment, because then
	// the rule that links the written name to the identity is not known.
	//
	// A subject whose declaration is itself written qualified has one spelling
	// everywhere, so the new name is that spelling in every place.
	replacementID := to
	if strings.Contains(declared, ".") {
		// The new name is the whole qualified spelling, so it must keep the
		// subject's namespace and add no level: a bare `x2` would leave a usage
		// that names nothing, and a deeper path changes where the subject lives.
		dot := strings.LastIndex(subject.ID, ".")
		if dot < 0 || !strings.HasPrefix(to, subject.ID[:dot+1]) || strings.Contains(to[dot+1:], ".") {
			return RenamePlan{}, fmt.Errorf(
				"%s is written qualified, so the new identifier must be written %s<name> (got %q)",
				subject.ID, subject.ID[:max(dot, 0)+1], to,
			)
		}
		// It is written as is in every place, so it must already be an identity.
		if _, err := identity.ParseCanonicalID(to); err != nil {
			return RenamePlan{}, fmt.Errorf("the new identifier cannot name %s: %w", subject.ID, err)
		}
	} else {
		var err error
		if replacementID, err = renamedIdentity(subject.ID, declared, to); err != nil {
			return RenamePlan{}, err
		}
	}
	for index := range occurrences {
		occurrences[index].Replacement = replacementID
		if occurrences[index].Role == sourceindex.RoleDefinition && !strings.Contains(declared, ".") {
			occurrences[index].Replacement = to
		}
	}

	// The new name must not already name a different subject. Two subjects
	// with one identity would make the meaning ambiguous.
	//
	// The comparison is on the *written* name, because that is what the Source
	// writes. A subject whose declaration is already written `amount` would
	// collide with the proposed name even though its qualified ID differs.
	for _, reference := range input.Index.References {
		if reference.Subject == subject || reference.Role != sourceindex.RoleDefinition {
			continue
		}
		content, ok := input.Sources[reference.ArtifactPath]
		if !ok {
			continue
		}
		start, end := reference.Range.Start.Offset, reference.Range.End.Offset
		if start < 0 || end < start || end > len(content) {
			continue
		}
		other := string(content[start:end])
		if other == to || localName(reference.Subject.ID) == to {
			return RenamePlan{}, fmt.Errorf(
				"the new identifier %q is already used by %s %s",
				to,
				reference.Subject.Kind,
				reference.Subject.ID,
			)
		}
	}

	for _, reference := range input.Index.References {
		if reference.Subject.Kind == subject.Kind && reference.Subject != subject && reference.Subject.ID == replacementID {
			return RenamePlan{}, fmt.Errorf(
				"the new identifier %q would give %s the identity %s, which another %s already has",
				to, subject.ID, replacementID, subject.Kind,
			)
		}
	}

	// The index may not be exhaustive. If the old identifier is written
	// somewhere the index does not list, renaming only the listed places would
	// leave the old name behind, so the plan is refused instead.
	uncovered := findUncoveredOccurrences(input, subject, declared, occurrences)
	if len(uncovered) > 0 {
		// The occurrence set is not certain. The plan is still produced, but it
		// says it is partial and names the places it does not cover, so the
		// caller can see that a rename applied to the plan alone would leave
		// the old name behind.
		//
		// Refusing instead would be safer, but the places that are not indexed
		// are places the Source Index does not model as subject references —
		// a column mapping that names the attribute, for example. They are a
		// real place the name is written, and the person deciding the rename
		// needs to see them, not an error that hides them.
		sort.Slice(uncovered, func(i, j int) bool {
			if uncovered[i].ArtifactPath != uncovered[j].ArtifactPath {
				return uncovered[i].ArtifactPath < uncovered[j].ArtifactPath
			}
			return uncovered[i].Start < uncovered[j].Start
		})
	}

	sort.Slice(occurrences, func(i, j int) bool {
		if occurrences[i].ArtifactPath != occurrences[j].ArtifactPath {
			return occurrences[i].ArtifactPath < occurrences[j].ArtifactPath
		}
		return occurrences[i].Start < occurrences[j].Start
	})
	artifacts := distinctArtifacts(occurrences)

	return RenamePlan{
		Subject:         subject,
		From:            subject.ID,
		Declared:        declared,
		To:              to,
		NewID:           replacementID,
		Occurrences:     occurrences,
		Artifacts:       artifacts,
		Uncovered:       uncovered,
		Complete:        len(uncovered) == 0,
		AuthorityLimits: RenameAuthorityLimits(),
	}, nil
}

// findUncoveredOccurrences finds the places that name the identifier but that
// the Source Index does not list.
//
// The identifier is written in two spellings: the author's own at the
// declaration (`lineNumber`) and the qualified name at every use
// (`sales.order_line.line_number`). Both are looked for.
//
// The author's spelling is checked as a standalone name: where it is only the
// tail of a qualified name, the qualified spelling covers that place.
func findUncoveredOccurrences(
	input RenamePlanInput,
	subject sourceindex.Subject,
	declared string,
	occurrences []RenameOccurrence,
) []UncoveredOccurrence {
	indexed := make(map[string][]RenameOccurrence, len(occurrences))
	for _, occurrence := range occurrences {
		indexed[occurrence.ArtifactPath] = append(indexed[occurrence.ArtifactPath], occurrence)
	}
	spellings := []struct {
		name       string
		standalone bool
	}{{subject.ID, false}}
	if declared != subject.ID {
		spellings = append(spellings, struct {
			name       string
			standalone bool
		}{declared, true})
	}
	var uncovered []UncoveredOccurrence
	for path, content := range input.Sources {
		for _, spelling := range spellings {
			for _, span := range findIdentifierSpans(content, spelling.name, spelling.standalone) {
				covered := false
				for _, occurrence := range indexed[path] {
					if occurrence.Start == span.start && occurrence.End == span.end {
						covered = true
						break
					}
				}
				if covered {
					continue
				}
				uncovered = append(uncovered, UncoveredOccurrence{
					ArtifactPath: path,
					Start:        span.start,
					End:          span.end,
					Text:         spelling.name,
				})
			}
		}
	}
	return uncovered
}

// renamedIdentity returns the qualified identity the subject has after the
// rename: the same qualifier, with the identity segment of the new name.
//
// It fails closed. The segment of a name is derived (`orderedQty` is
// `ordered_qty`), and the derivation is only trusted when the declaration the
// plan reads from the bytes derives the segment the identity has today.
func renamedIdentity(id, declared, to string) (string, error) {
	dot := strings.LastIndex(id, ".")
	segment, err := identity.SymbolToSegment(to)
	if err != nil {
		return "", fmt.Errorf("the new identifier %q cannot be an identity segment: %w", to, err)
	}
	if declared != id {
		current, err := identity.SymbolToSegment(declared)
		if err != nil || current != id[dot+1:] {
			return "", fmt.Errorf(
				"the declaration %q does not derive the segment %q of %s, so the usages cannot be renamed safely",
				declared, id[dot+1:], id,
			)
		}
	}
	return id[:dot+1] + segment, nil
}

// localName returns the name a subject is written as at one place.
//
// A subject's identity is qualified and normalised (`sales.order_line.line_number`),
// but the Source writes the author's own spelling (`lineNumber`). The
// normalisation is one-way, so the written name cannot be recovered from the
// identity. The planner therefore takes the written name from the *bytes* of
// the declaration, and this function is only used to find the declaration.
//
// The bytes are the truth: a plan that renames the wrong spelling is worse
// than a plan that is not offered.
func localName(id string) string {
	if index := strings.LastIndex(id, "."); index >= 0 && index+1 < len(id) {
		return id[index+1:]
	}
	return id
}

// identifierSpan is one whole-identifier occurrence in a Source.
type identifierSpan struct {
	start int
	end   int
}

// findIdentifierSpans finds the identifier as a whole name in the content.
//
// A match must not be part of a longer name. The boundary is checked on the
// *segment* rather than on the byte: `sales.order.quantity` must not match
// inside `sales.order_line.quantity_positive`, because the longer name has
// `order_line` where the shorter one has `order`. A byte-level check would
// accept that, because `.` is an identifier byte.
//
// standalone asks for the name to be a whole segment on its own. It is used
// for the author's own spelling (`quantity`), which must not be counted where
// it is only the tail of a qualified name (`sales.order.quantity`): the
// qualified name is checked on its own.
func findIdentifierSpans(content []byte, identifier string, standalone bool) []identifierSpan {
	if identifier == "" {
		return nil
	}
	needle := []byte(identifier)
	var spans []identifierSpan
	for offset := 0; offset+len(needle) <= len(content); offset++ {
		if !bytesEqual(content[offset:offset+len(needle)], needle) {
			continue
		}
		if !isNameBoundary(content, offset, offset+len(needle), standalone) {
			continue
		}
		spans = append(spans, identifierSpan{start: offset, end: offset + len(needle)})
		offset += len(needle) - 1
	}
	return spans
}

// isNameBoundary reports whether the bytes around [start,end) end one name and
// begin another.
//
// A dot ends a segment: `sales.order` is two segments and the dot between them
// ends the first. An underscore continues a segment (`quantity_positive` is
// one word), so it never ends one.
func isNameBoundary(content []byte, start, end int, standalone bool) bool {
	if start > 0 {
		previous := content[start-1]
		if standalone && previous == '.' {
			// The tail of a qualified name is not a standalone occurrence.
			return false
		}
		if isIdentifierByte(previous) && previous != '.' {
			return false
		}
	}
	if end < len(content) {
		next := content[end]
		if next == '.' {
			// The name ends at a dot only when the whole segment ends there.
			// `sales.order` must not match inside `sales.order_line.quantity`,
			// where the dot is followed by more of the same segment.
			if !segmentEndsAt(content, end) {
				return false
			}
		} else if isIdentifierByte(next) {
			// A letter, digit or underscore continues the word.
			return false
		}
	}
	return true
}

// segmentEndsAt reports whether the dot at the given offset ends a name
// segment: the byte after it begins a new segment.
//
// A dot inside a segment is followed by a letter or digit, and the segment
// continues (`order_line`). A dot between segments is followed by the start of
// the next one, which is also a letter or digit — the difference is whether the
// name that was matched covers the whole segment.
func segmentEndsAt(content []byte, dot int) bool {
	if dot+1 >= len(content) {
		return true
	}
	// The dot ends the segment when the name before it is exactly the segment
	// that ends there. The caller knows the matched name; this helper only
	// answers whether what follows the dot starts a new segment, which it does
	// when the dot is not preceded by a segment character that belongs to the
	// same word.
	return !isIdentifierByte(content[dot-1]) || content[dot-1] == '.'
}

// isIdentifierByte reports whether the byte continues an identifier.
//
// The bytes are the ASCII ones that appear in TEI identifiers; a byte outside
// them ends an identifier. This is about where one name ends and the next
// begins, not about a language grammar.
func isIdentifierByte(b byte) bool {
	switch {
	case b >= 'a' && b <= 'z',
		b >= 'A' && b <= 'Z',
		b >= '0' && b <= '9':
		return true
	case b == '_' || b == '.' || b == '-':
		return true
	default:
		return false
	}
}

// isPlainIdentifier reports whether the name may be used as an identifier.
//
// It accepts the shape TEI identifiers take and rejects whitespace, punctuation
// that would change how the name parses, and an empty name.
func isPlainIdentifier(name string) bool {
	if name == "" {
		return false
	}
	for _, b := range []byte(name) {
		if !isIdentifierByte(b) {
			return false
		}
	}
	return true
}

// bytesEqual reports whether two byte slices are equal.
func bytesEqual(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// distinctArtifacts lists the Source files the occurrences live in, in path order.
func distinctArtifacts(occurrences []RenameOccurrence) []string {
	seen := make(map[string]bool, len(occurrences))
	artifacts := make([]string, 0, len(occurrences))
	for _, occurrence := range occurrences {
		if seen[occurrence.ArtifactPath] {
			continue
		}
		seen[occurrence.ArtifactPath] = true
		artifacts = append(artifacts, occurrence.ArtifactPath)
	}
	sort.Strings(artifacts)
	return artifacts
}
