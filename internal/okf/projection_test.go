package okf

import (
	"encoding/json"
	"strings"
	"testing"
)

// These tests derive their expectations by hand from the text of
// testdata/okf-k1-v02 and from OKF v0.2 (e.g. section 5.3: a verifier that is not
// "human:" gives "machine-confirmed"). They do not read any expected-output file and
// are not an independent oracle for the Reader; they check the Projection rules.

func lossesOf(p Projection, conceptID string) []string {
	var out []string
	for _, l := range p.Losses {
		if l.ConceptID == conceptID {
			out = append(out, l.Information)
		}
	}
	return out
}

func hasLoss(p Projection, conceptID, fragment string) bool {
	for _, info := range lossesOf(p, conceptID) {
		if strings.Contains(info, fragment) {
			return true
		}
	}
	return false
}

// Fixture, by hand: 3 concepts -> 3 subjects; data/order has one source
// (id synthetic-order-population) -> 1 source; functions/submit and business/submit
// each link ../data/order.md -> 2 relations; no runtime/executor/attester -> 0
// computation. Total 6.
func TestProjectFixtureCandidates(t *testing.T) {
	p := Project(readFixture(t))
	want := []string{
		"candidate:business/submit->data/order",
		"candidate:business/submit",
		"candidate:data/order",
		"candidate:data/order#synthetic-order-population",
		"candidate:functions/submit->data/order",
		"candidate:functions/submit",
	}
	var got []string
	for _, c := range p.Candidates {
		got = append(got, c.ProposedID)
		if len(p.RequiresReviewByKind[c.Kind]) == 0 || c.Basis == "" || c.Source.Digest == "" {
			t.Errorf("candidate %s is not a fully qualified proposal: %+v", c.ProposedID, c)
		}
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("candidates:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if p.Admission != "candidate" || p.Profile != ProjectionProfile || len(p.NotProposed) == 0 {
		t.Fatalf("projection head = %+v", p)
	}
	if !p.Completeness.Complete || !p.CandidateSetComplete || p.Revision.Scope != "complete" {
		t.Fatalf("fixture projection must be complete: %+v", p.Completeness)
	}
}

// Losses by hand: prose x3; status draft x3; source metadata (title) on data/order;
// verified event + machine-confirmed tier on functions/submit; unknown key
// x-tei-experiment on business/submit; one bundle-level index loss. 3+3+1+2+1+1 = 11.
// (The old PR counted 10: it had no source-metadata loss.)
func TestProjectFixtureLosses(t *testing.T) {
	p := Project(readFixture(t))
	if len(p.Losses) != 21 {
		t.Fatalf("losses = %d, want 21: %+v", len(p.Losses), p.Losses)
	}
	for _, id := range []string{"business/submit", "data/order", "functions/submit"} {
		if !hasLoss(p, id, "body prose") || !hasLoss(p, id, "lifecycle status draft") {
			t.Errorf("%s lacks prose or status loss: %v", id, lossesOf(p, id))
		}
	}
	checks := map[string]string{
		"data/order":       "source metadata",
		"functions/submit": "OKF trust tier machine-confirmed",
		"business/submit":  "x-tei-experiment",
	}
	for id, fragment := range checks {
		if !hasLoss(p, id, fragment) {
			t.Errorf("%s lacks loss %q: %v", id, fragment, lossesOf(p, id))
		}
	}
	if !hasLoss(p, "functions/submit", "verification events (1)") || !hasLoss(p, "", "index structure") {
		t.Fatal("missing verification or bundle-level loss")
	}
	for _, l := range p.Losses {
		if l.Reason == "" || l.ReturnTo == "" {
			t.Errorf("loss %q lacks reason or return path", l.Information)
		}
	}
}

// A partial read (big.md exceeds MaxFileBytes) must stay visibly partial in
// the projection and explain, in the Loss manifest, what was not reached.
func TestProjectPartialReadStaysPartial(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"a.md":   "---\ntype: Note\n---\n\nbody\n",
		"big.md": "---\ntype: Note\n---\n\n" + strings.Repeat("x", 400),
	})
	bundle, err := Read(dir, Options{MaxFileBytes: 100})
	if err != nil {
		t.Fatal(err)
	}
	if bundle.Completeness.Complete {
		t.Fatal("setup: read must be incomplete")
	}
	p := Project(bundle)
	if p.Completeness.Complete || p.CandidateSetComplete || p.Revision.Scope != "partial" {
		t.Fatalf("projection must be partial: %+v scope=%s", p.Completeness, p.Revision.Scope)
	}
	if !hasCode(p.Completeness.Reasons, CodeFileTooLarge) {
		t.Fatalf("reasons = %v", codes(p.Completeness.Reasons))
	}
	if !strings.Contains(p.Note, "incomplete") {
		t.Fatalf("note = %q", p.Note)
	}
	if len(p.Candidates) != 1 || p.Candidates[0].ProposedID != "candidate:a" {
		t.Fatalf("candidates = %+v, want only the file that was read", p.Candidates)
	}
	found := false
	for _, l := range p.Losses {
		if strings.Contains(l.Information, CodeFileTooLarge) && strings.Contains(l.Reason, "incomplete") {
			found = true
		}
	}
	if !found {
		t.Fatalf("losses must name the unread file: %+v", p.Losses)
	}
}

// The root path the caller typed must not appear anywhere in the serialized
// projection (relative or absolute), and the type has no root field.
func TestProjectNeverCarriesTheRootPath(t *testing.T) {
	dir := t.TempDir()
	// A document-declared absolute path is the document's own text and is copied
	// verbatim into Target; it is not the read root and must not be mistaken for a leak.
	writeTree(t, dir, map[string]string{"a.md": "---\ntype: Note\nsources:\n  - resource: /etc/passwd\n---\n\nbody\n"})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	projected := Project(bundle)
	foundTarget := false
	for _, c := range projected.Candidates {
		if c.Kind == CandidateSourceKind && c.Source.Target == "/etc/passwd" {
			foundTarget = true
		}
	}
	if !foundTarget {
		t.Fatalf("declared absolute resource must be copied verbatim: %+v", projected.Candidates)
	}
	raw, err := json.Marshal(projected)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, needle := range []string{dir, strings.ReplaceAll(dir, "\\", "/"), strings.ReplaceAll(dir, "\\", "\\\\")} {
		if strings.Contains(text, needle) {
			t.Fatalf("projection contains the root path %q", needle)
		}
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	if _, present := fields["root"]; present {
		t.Fatal("projection must not have a root field")
	}
}

// A link becomes a relation only when it resolves to a concept; the rest are counted
// in the Loss manifest instead of being dropped silently.
func TestProjectUnresolvedAndExternalLinksAreLosses(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"a.md": "---\ntype: Note\n---\n\n[b](b.md) [gone](missing.md) [web](https://example.invalid/x)\n",
		"b.md": "---\ntype: Note\n---\n\nbody\n",
	})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := Project(bundle)
	relations := 0
	for _, c := range p.Candidates {
		if c.Kind == CandidateRelation {
			relations++
			if c.Source.Target != "b.md" {
				t.Fatalf("unexpected relation target %q", c.Source.Target)
			}
		}
	}
	if relations != 1 {
		t.Fatalf("relations = %d, want 1", relations)
	}
	if !hasLoss(p, "a", "body links not projected (2)") {
		t.Fatalf("losses = %v", lossesOf(p, "a"))
	}
}

// Computation: only the declared runtime is proposed; executor/attester/computation
// declarations are reported as not opened. Nothing executes (Project takes no root).
func TestProjectAttestedComputationKeepsDeclarationsUnopened(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"c.md": "---\ntype: Attested Computation\ntitle: Revenue\nruntime: python\n" +
			"parameters:\n  - { name: year, type: integer, required: true }\n" +
			"executor:\n  resource: run.md\n  receipt: [job_id]\n" +
			"attester:\n  resource: att.md\n---\n\n# Computation\n\n    SELECT 1\n",
		"run.md": "---\ntype: Skill\n---\n\nrun\n",
		"att.md": "---\ntype: Attester\n---\n\ncheck\n",
	})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	p := Project(bundle)
	n := 0
	for _, c := range p.Candidates {
		if c.Kind == CandidateComputation {
			n++
			if c.Source.ConceptID != "c" || !strings.Contains(c.Basis, `type "Attested Computation"`) || !strings.Contains(c.Basis, `runtime field with value "python"`) {
				t.Fatalf("computation candidate = %+v", c)
			}
		}
	}
	if n != 1 {
		t.Fatalf("computation candidates = %d, want 1 (only c declares one)", n)
	}
	if !hasLoss(p, "c", "computation parameters and computation/executor/attester declarations") {
		t.Fatalf("losses = %v", lossesOf(p, "c"))
	}
}

// Trust, staleness and status are document labels and belong in Loss, not in a
// candidate basis.
func TestProjectLabelsAreLossesNotBasis(t *testing.T) {
	dir := mutateFixture(t, map[string]string{
		"data/order.md": replaceInFile(t, "data/order.md", "status: draft",
			"status: deprecated\nverified: { by: human:someone, at: 2026-06-25T09:00:00Z }\nstale_after: 2026-01-01T00:00:00Z"),
	})
	p := Project(readFixture(t, dir))
	for _, c := range p.Candidates {
		for _, label := range []string{"human-reviewed", "deprecated", "stale"} {
			if strings.Contains(c.Basis, label) {
				t.Fatalf("label %q leaked into basis %q", label, c.Basis)
			}
		}
	}
	for _, fragment := range []string{"OKF trust tier human-reviewed", "staleness", "lifecycle status deprecated"} {
		if !hasLoss(p, "data/order", fragment) {
			t.Errorf("missing loss %q: %v", fragment, lossesOf(p, "data/order"))
		}
	}
}

func TestProjectIsDeterministicAndEmptyBundleHasNonNilSlices(t *testing.T) {
	a, _ := json.Marshal(Project(readFixture(t)))
	b, _ := json.Marshal(Project(readFixture(t)))
	if string(a) != string(b) {
		t.Fatal("projection of the same bytes must be identical")
	}
	dir := t.TempDir()
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(Project(bundle))
	for _, key := range []string{`"candidates":[]`, `"reasons":[]`} {
		if !strings.Contains(string(raw), key) {
			t.Errorf("empty bundle projection lacks %s: %s", key, raw)
		}
	}
}

// Review of #7754: sources with IDs same, same and same~2 must not yield two
// candidate:nested/a#same~2; every proposed ID in the output is unique.
func TestProjectCandidateIDsStayUniqueAfterSuffixing(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"nested/a.md": "---\ntype: Note\nsources:\n  - id: same\n    resource: one\n  - id: same\n    resource: two\n  - id: same~2\n    resource: three\n---\n\nbody\n",
	})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	first := Project(bundle)
	seen := map[string]bool{}
	for _, c := range first.Candidates {
		if seen[c.ProposedID] {
			t.Fatalf("duplicate proposed ID %s in %+v", c.ProposedID, first.Candidates)
		}
		seen[c.ProposedID] = true
	}
	for _, id := range []string{"candidate:nested/a#same", "candidate:nested/a#same~2", "candidate:nested/a#same~3"} {
		if !seen[id] {
			t.Fatalf("missing %s; got %v", id, seen)
		}
	}
	a, _ := json.Marshal(first)
	b, _ := json.Marshal(Project(bundle))
	if string(a) != string(b) {
		t.Fatal("projection is not deterministic")
	}
}

// Review of #7754: with t.md at the root and in nested/, the link from
// nested/a.md to t.md is ambiguous for the Reader. A partial read that drops one
// of them must not turn it into a relation candidate; it stays unresolved and is
// counted as a loss.
func TestProjectAmbiguousLinkIsNotARelationInAPartialRead(t *testing.T) {
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"t.md":        "---\ntype: Note\n---\n\nroot\n",
		"nested/t.md": "---\ntype: Note\n---\n\nnested\n",
		"nested/a.md": "---\ntype: Note\n---\n\nsee [t](t.md)\n",
	})
	for _, max := range []int{0, 2} {
		bundle, err := Read(dir, Options{MaxConcepts: max})
		if err != nil {
			t.Fatal(err)
		}
		ambiguous := false
		for _, ref := range bundle.UnresolvedReferences {
			if ref.Kind == "body-link" && ref.Raw == "t.md" && ref.Resolution == ResolutionAmbiguous {
				ambiguous = true
			}
		}
		if !ambiguous {
			t.Fatalf("max=%d: setup: the Reader must report t.md as ambiguous: %+v", max, bundle.UnresolvedReferences)
		}
		p := Project(bundle)
		for _, c := range p.Candidates {
			if c.Kind == CandidateRelation {
				t.Fatalf("max=%d: ambiguous link became a relation candidate: %+v", max, c)
			}
		}
		if findConcept(bundle, "nested/a") != nil && !hasLoss(p, "nested/a", "body links not projected (1)") {
			t.Fatalf("max=%d: losses = %v", max, lossesOf(p, "nested/a"))
		}
	}
}

// #7755 item 3: Reader and K3 decide from the same type classification. Every
// case keeps the source and relation candidates; only the subject depends on type.
func TestTypeClassDrivesReaderAndProjection(t *testing.T) {
	const fullWidthSpace = "\u3000" // written as an escape so this file stays ASCII
	cases := []struct {
		name, typeLine string
		class          string
		conformant     bool
		code           string
		severity       Severity
		subject        bool
		raw            string
	}{
		{"half-width blank", `type: "   "`, "blank", true, CodeTypeBlank, SeverityWarning, false, "   "},
		{"full-width blank", `type: "` + fullWidthSpace + `"`, "blank", true, CodeTypeBlank, SeverityWarning, false, fullWidthSpace},
		{"empty string", `type: ""`, "empty", false, CodeTypeEmpty, SeverityError, false, ""},
		{"missing key", ``, "missing", false, CodeTypeMissing, SeverityError, false, ""},
		{"null", `type: ~`, "empty", false, CodeTypeEmpty, SeverityError, false, ""},
		{"non-string", `type: 7`, "not-string", false, CodeTypeNotString, SeverityError, false, "7"},
		{"unknown non-empty type", `type: Something Unheard Of`, "string", true, "", "", true, "Something Unheard Of"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeTree(t, dir, map[string]string{
				"a.md": "---\n" + tc.typeLine + "\nsources:\n  - id: s\n    resource: b.md\n---\n\nsee [b](b.md)\n",
				"b.md": "---\ntype: Note\n---\n\nb\n",
			})
			bundle, err := Read(dir, Options{})
			if err != nil {
				t.Fatal(err)
			}
			a := findConcept(bundle, "a")
			if a == nil {
				t.Fatal("missing a")
			}
			if a.TypeClass != tc.class || a.Type != tc.raw {
				t.Fatalf("type = %q class = %q, want %q %q", a.Type, a.TypeClass, tc.raw, tc.class)
			}
			if bundle.Format.Conformant != tc.conformant {
				t.Fatalf("conformant = %v, want %v; %+v", bundle.Format.Conformant, tc.conformant, bundle.Format.FormatErrors)
			}
			for _, code := range []string{CodeTypeBlank, CodeTypeEmpty, CodeTypeMissing, CodeTypeNotString} {
				for _, d := range a.Diagnostics {
					if d.Code != code {
						continue
					}
					if code != tc.code || d.Severity != tc.severity {
						t.Fatalf("diagnostic %s/%s, want %q/%q", d.Code, d.Severity, tc.code, tc.severity)
					}
				}
			}
			if tc.code != "" && !hasCode(a.Diagnostics, tc.code) {
				t.Fatalf("codes = %v, want %s", codes(a.Diagnostics), tc.code)
			}
			p := Project(bundle)
			kinds := map[CandidateKind]bool{}
			for _, c := range p.Candidates {
				if strings.HasPrefix(c.ProposedID, "candidate:a") {
					kinds[c.Kind] = true
				}
			}
			if kinds[CandidateSubject] != tc.subject {
				t.Fatalf("subject candidate = %v, want %v; %+v", kinds[CandidateSubject], tc.subject, p.Candidates)
			}
			if !kinds[CandidateSourceKind] || !kinds[CandidateRelation] {
				t.Fatalf("source and relation candidates must stay: %v", kinds)
			}
			if hasLoss(p, "a", "no subject candidate") == tc.subject {
				t.Fatalf("subject loss present = %v, want %v; %v", !tc.subject, !tc.subject, lossesOf(p, "a"))
			}
			if tc.class == "blank" && !hasLoss(p, "a", "type class \"blank\"") {
				t.Fatalf("losses = %v", lossesOf(p, "a"))
			}
		})
	}
}

// #7755 item 5: the Reader classifies and resolves body links once; K3 uses that
// result. One document carries every case from the decision.
func TestBodyLinkCasesReaderAndProjection(t *testing.T) {
	body := strings.Join([]string{
		"[self](#top) and [ext](https://x.example/a.md#f)",
		"[missing](missing.md) [amb](t.md) [reserved](index.md) [query](b.md?x=1)",
		"[frag](b.md#heading) [again](b.md)",
		`\[escaped](b.md) ` + "``[double](b.md)`` and `` ` ``",
		"`unclosed [open](c.md)",
		"",
		"a span `that starts here",
		"[inside](missing2.md) and ends` here",
	}, "\n")
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"t.md":            "---\ntype: Note\n---\n\nroot\n",
		"nested/t.md":     "---\ntype: Note\n---\n\nnested\n",
		"nested/b.md":     "---\ntype: Note\n---\n\nb\n",
		"nested/c.md":     "---\ntype: Note\n---\n\nc\n",
		"nested/index.md": "# Nested\n\n* [B](b.md) - b\n",
		"nested/a.md":     "---\ntype: Note\n---\n\n" + body + "\n",
	})
	bundle, err := Read(dir, Options{})
	if err != nil {
		t.Fatal(err)
	}
	a := findConcept(bundle, "nested/a")
	if a == nil {
		t.Fatal("missing nested/a")
	}
	got := map[string]Resolution{}
	var targets []string
	for _, l := range a.Links {
		got[l.Target] = l.ref.Resolution
		targets = append(targets, l.Target)
	}
	wantTargets := []string{"#top", "https://x.example/a.md#f", "missing.md", "t.md", "index.md", "b.md?x=1", "b.md#heading", "b.md", "c.md"}
	if strings.Join(targets, " ") != strings.Join(wantTargets, " ") {
		t.Fatalf("links = %v, want %v (escaped, code-span and cross-line code-span links excluded)", targets, wantTargets)
	}
	want := map[string]Resolution{
		"#top": ResolutionSameDocument, "https://x.example/a.md#f": ResolutionAbsoluteURL,
		"missing.md": ResolutionUnresolved, "t.md": ResolutionAmbiguous, "index.md": ResolutionDocumentRelative,
		"b.md?x=1": ResolutionUnresolved, "b.md#heading": ResolutionDocumentRelative, "b.md": ResolutionDocumentRelative,
		"c.md": ResolutionDocumentRelative,
	}
	for target, resolution := range want {
		if got[target] != resolution {
			t.Fatalf("%s resolved %q, want %q", target, got[target], resolution)
		}
	}
	var unresolved []string
	for _, ref := range bundle.UnresolvedReferences {
		if ref.Kind == "body-link" {
			unresolved = append(unresolved, ref.Raw)
		}
	}
	if strings.Join(unresolved, " ") != "b.md?x=1 missing.md t.md" { // the Reader sorts this list
		t.Fatalf("unresolved = %v", unresolved)
	}
	for _, l := range a.Links {
		if l.Target == "b.md#heading" && l.ref.Fragment != "heading" {
			t.Fatalf("fragment = %q", l.ref.Fragment)
		}
	}

	p := Project(bundle)
	relations := map[string]int{}
	for _, c := range p.Candidates {
		if c.Kind == CandidateRelation && c.Source.ConceptID == "nested/a" {
			relations[c.ProposedID] = c.LinkCount
		}
	}
	wantRelations := map[string]int{"candidate:nested/a->nested/b": 2, "candidate:nested/a->nested/c": 1}
	if len(relations) != len(wantRelations) {
		t.Fatalf("relations = %v, want %v", relations, wantRelations)
	}
	for id, n := range wantRelations {
		if relations[id] != n {
			t.Fatalf("relations = %v, want %v", relations, wantRelations)
		}
	}
	// 9 links, 3 of them projected (b.md#heading, b.md, c.md).
	if !hasLoss(p, "nested/a", "body links not projected (6)") {
		t.Fatalf("losses = %v", lossesOf(p, "nested/a"))
	}
	// The shared extractor still reads index entries.
	for _, index := range bundle.Indexes {
		if index.Path == "nested/index.md" && (len(index.Entries) != 1 || index.Entries[0].Target != "b.md") {
			t.Fatalf("index entries = %+v", index.Entries)
		}
	}
}
