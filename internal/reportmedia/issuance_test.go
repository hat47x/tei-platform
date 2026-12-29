package reportmedia_test

import (
	"errors"
	"strings"
	"testing"

	"tei/internal/reportmedia"
)

// The bytes below stand for an issued report. Their content is irrelevant to
// the contract; what matters is that two acts with the same bytes are two acts
// and that the record tells them apart.
var issuedBytes = []byte("issued report content")
var correctedBytes = []byte("corrected report content")

// An initial issuance names nobody and carries the content it issued.
func TestInitialIssuanceNamesNoPrior(t *testing.T) {
	issuance, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	if issuance.Kind != reportmedia.IssuanceInitial || issuance.Replaces != "" {
		t.Fatalf("issuance = %+v", issuance)
	}
	if !strings.HasPrefix(issuance.ContentDigest, "sha256:") {
		t.Fatalf("content digest = %q", issuance.ContentDigest)
	}
	if err := issuance.Verify(); err != nil {
		t.Fatal(err)
	}
}

// Handing the same issued file over again is a redelivery: it names the
// issuance it hands over and carries the same bytes.
func TestRedeliveryNamesTheIssuanceItHandsOver(t *testing.T) {
	initial, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	again, err := reportmedia.NewIssuance(
		reportmedia.IssuanceRedelivery, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T15:00:00Z", &initial)
	if err != nil {
		t.Fatal(err)
	}
	if again.Replaces != initial.ID {
		t.Fatalf("redelivery replaces %q, want %q", again.Replaces, initial.ID)
	}
	if again.ID == initial.ID {
		t.Fatal("a redelivery has the same identity as the issuance it hands over")
	}
	if again.ContentDigest != initial.ContentDigest {
		t.Fatal("a redelivery changed the content digest")
	}
}

// Issuing the corrected report again is a revision: it names what it replaces
// and its content differs.
func TestRevisionNamesWhatItReplaces(t *testing.T) {
	initial, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := reportmedia.NewIssuance(
		reportmedia.IssuanceRevision, "sales.monthly-invoice", "xlsx", correctedBytes, "2026-12-06T16:00:00Z", &initial)
	if err != nil {
		t.Fatal(err)
	}
	if revision.Replaces != initial.ID {
		t.Fatalf("revision replaces %q, want %q", revision.Replaces, initial.ID)
	}
	if revision.ContentDigest == initial.ContentDigest {
		t.Fatal("a revision kept the content digest it replaces")
	}
}

// A revision that changes nothing is not a revision, and a redelivery that
// changes the content is not a redelivery. Both would make the record say
// something the act did not do.
func TestIssuanceKindsRefuseWhatTheyAreNot(t *testing.T) {
	initial, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reportmedia.NewIssuance(
		reportmedia.IssuanceRevision, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T16:00:00Z", &initial); !errors.Is(err, reportmedia.ErrInvalidIssuance) {
		t.Fatalf("a revision with unchanged content was accepted: %v", err)
	}
	if _, err := reportmedia.NewIssuance(
		reportmedia.IssuanceRedelivery, "sales.monthly-invoice", "xlsx", correctedBytes, "2026-12-06T15:00:00Z", &initial); !errors.Is(err, reportmedia.ErrInvalidIssuance) {
		t.Fatalf("a redelivery with changed content was accepted: %v", err)
	}
	if _, err := reportmedia.NewIssuance(
		reportmedia.IssuanceRedelivery, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T15:00:00Z", nil); !errors.Is(err, reportmedia.ErrInvalidIssuance) {
		t.Fatalf("a redelivery naming no issuance was accepted: %v", err)
	}
	if _, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", &initial); !errors.Is(err, reportmedia.ErrInvalidIssuance) {
		t.Fatalf("an initial issuance naming a prior was accepted: %v", err)
	}
}

// The same report issued as two media is two issuances of one report. A chain
// answers for each medium separately, because "the current issue" of an invoice
// is not one thing when one reader has the workbook and another has the PDF.
func TestChainKeepsMediaApart(t *testing.T) {
	var chain reportmedia.IssuanceChain
	xlsxIssue, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	pdfIssue, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "pdf", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(xlsxIssue); err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(pdfIssue); err != nil {
		t.Fatal(err)
	}
	if len(chain.Issues) != 2 {
		t.Fatalf("issues = %d, want 2", len(chain.Issues))
	}
	latest, ok := chain.Latest("pdf")
	if !ok || latest.Media != "pdf" {
		t.Fatalf("latest pdf = %+v ok=%v", latest, ok)
	}
	if _, ok := chain.Latest("docx"); ok {
		t.Fatal("a medium nobody issued was answered")
	}
}

// The same act recorded twice is one act. A record that grew a second entry
// for one issuance would report two issues where there was one.
func TestChainRecordsTheSameActOnce(t *testing.T) {
	var chain reportmedia.IssuanceChain
	issuance, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(issuance); err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(issuance); err != nil {
		t.Fatal(err)
	}
	if len(chain.Issues) != 1 {
		t.Fatalf("issues = %d, want 1", len(chain.Issues))
	}
}

// A chain holds one report. An issuance of another report does not belong in
// it, and saying so is better than a chain that answers for two reports.
func TestChainRefusesAnotherReport(t *testing.T) {
	var chain reportmedia.IssuanceChain
	issuance, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(issuance); err != nil {
		t.Fatal(err)
	}
	other, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.daily-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := chain.Append(other); !errors.Is(err, reportmedia.ErrInvalidIssuance) {
		t.Fatalf("an issuance of another report was accepted: %v", err)
	}
}

// An issuance whose identity was changed after the fact is refused when it is
// read back, so a record cannot be rewritten to look like a different act.
func TestIssuanceVerifyRejectsATamperedRecord(t *testing.T) {
	issuance, err := reportmedia.NewIssuance(
		reportmedia.IssuanceInitial, "sales.monthly-invoice", "xlsx", issuedBytes, "2026-12-06T09:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	tampered := issuance
	tampered.IssuedAt = "2026-12-06T10:00:00Z"
	if err := tampered.Verify(); err == nil {
		t.Fatal("a tampered issuance verified")
	}
}

// Handing an old issue over again does not put it back in force, and the moment
// of issue is compared as an instant, not as the text of a time.
func TestLatestIgnoresRedeliveryAndReadsTheOffset(t *testing.T) {
	var chain reportmedia.IssuanceChain
	add := func(kind reportmedia.IssuanceKind, content, at string, prior *reportmedia.Issuance) reportmedia.Issuance {
		t.Helper()
		issuance, err := reportmedia.NewIssuance(kind, "sales.monthly-invoice", "pdf", []byte(content), at, prior)
		if err != nil {
			t.Fatal(err)
		}
		if err := chain.Append(issuance); err != nil {
			t.Fatal(err)
		}
		return issuance
	}
	inForce := func(want reportmedia.Issuance) {
		t.Helper()
		if latest, ok := chain.Latest("pdf"); !ok || latest.ID != want.ID {
			t.Fatalf("in force = %s at %s, want %s at %s", latest.Kind, latest.IssuedAt, want.Kind, want.IssuedAt)
		}
	}
	// 10:30+09:00 is 01:30Z, half an hour before the revision.
	first := add(reportmedia.IssuanceInitial, "a", "2026-12-06T10:30:00+09:00", nil)
	revised := add(reportmedia.IssuanceRevision, "b", "2026-12-06T02:00:00Z", &first)
	inForce(revised)
	add(reportmedia.IssuanceRedelivery, "a", "2026-12-06T03:00:00Z", &first)
	inForce(revised)
}

// One moment that is not RFC 3339 cannot be placed among instants, so the chain
// does not pick a winner that would depend on the order of its records.
func TestLatestDoesNotOrderMixedMoments(t *testing.T) {
	var issuances []reportmedia.Issuance
	for _, at := range []string{"2026-12-06T10:30:00+09:00", "2026-12-06T02:00:00Z", "2026-12-06T06:00:00"} {
		issuance, err := reportmedia.NewIssuance(reportmedia.IssuanceInitial, "sales.monthly-invoice", "pdf", []byte("a"), at, nil)
		if err != nil {
			t.Fatal(err)
		}
		issuances = append(issuances, issuance)
	}
	a, b, c := issuances[0], issuances[1], issuances[2]
	for _, order := range [][]reportmedia.Issuance{{a, b, c}, {a, c, b}, {b, a, c}, {b, c, a}, {c, a, b}, {c, b, a}} {
		chain := reportmedia.IssuanceChain{Report: "sales.monthly-invoice", Issues: order}
		if latest, ok := chain.Latest("pdf"); ok {
			t.Fatalf("mixed moments were ordered: %s", latest.IssuedAt)
		}
		if got, ok := chain.ByID(c.ID); !ok || got != c {
			t.Fatalf("by id = %+v ok=%v", got, ok)
		}
	}
	// Records that are all in the older form keep being ordered as text.
	older := reportmedia.IssuanceChain{Issues: []reportmedia.Issuance{c}}
	if latest, ok := older.Latest("pdf"); !ok || latest.ID != c.ID {
		t.Fatalf("older form = %+v ok=%v", latest, ok)
	}
}

// Two issues at one instant: the one recorded later is in force.
func TestLatestTakesTheLaterRecordAtOneInstant(t *testing.T) {
	first, err := reportmedia.NewIssuance(reportmedia.IssuanceInitial, "sales.monthly-invoice", "pdf", []byte("a"), "2026-12-06T02:00:00Z", nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := reportmedia.NewIssuance(reportmedia.IssuanceRevision, "sales.monthly-invoice", "pdf", []byte("b"), "2026-12-06T11:00:00+09:00", &first)
	if err != nil {
		t.Fatal(err)
	}
	chain := reportmedia.IssuanceChain{Issues: []reportmedia.Issuance{first, second}}
	if latest, ok := chain.Latest("pdf"); !ok || latest.ID != second.ID {
		t.Fatalf("latest = %+v ok=%v", latest, ok)
	}
}

// Only an initial issue and a revision can be in force. A record of another
// medium, a redelivery or an unknown kind neither wins nor blocks the answer,
// whatever form its moment has.
func TestLatestLooksOnlyAtIssuesAndRevisions(t *testing.T) {
	record := func(kind reportmedia.IssuanceKind, media, id, at string) reportmedia.Issuance {
		return reportmedia.Issuance{Kind: kind, Media: media, ID: id, IssuedAt: at}
	}
	chain := reportmedia.IssuanceChain{Issues: []reportmedia.Issuance{
		record(reportmedia.IssuanceInitial, "pdf", "first", "2026-12-06T09:00:00Z"),
		record(reportmedia.IssuanceRedelivery, "pdf", "handed", "2026-12-06 10:00"),
		record(reportmedia.IssuanceInitial, "xlsx", "sheet", "2026-12-06 11:00"),
		record("reissue", "pdf", "other", "2026-12-06T12:00:00Z"),
	}}
	if latest, ok := chain.Latest("pdf"); !ok || latest.ID != "first" {
		t.Fatalf("latest = %+v ok=%v", latest, ok)
	}
}
