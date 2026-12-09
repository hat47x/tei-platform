package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestIssuedPDFNamesTheFaceItWasPrintedIn(t *testing.T) {
	stdout, code, stderr := runViewMedium(t, "-application", "order_entry", "-pattern", "order_entry.order_lines", "-format", "pdf", "-report-issued-at", "2026-12-06T09:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if face := issuanceField(string(stdout), "face="); face != "Helvetica" {
		t.Fatalf("face = %q, want Helvetica", face)
	}
}

func TestIssuedXLSXNamesTheWorkbookFace(t *testing.T) {
	stdout, code, stderr := runViewMedium(t, "-application", "order_entry", "-pattern", "order_entry.order_lines", "-format", "xlsx", "-report-issued-at", "2026-12-06T09:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if face := issuanceField(string(stdout), "face="); face != "Calibri" {
		t.Fatalf("face = %q, want Calibri", face)
	}
}

// An issued medium carries the issuance identity in a header comment, so a
// reader who is handed the file again can tell a re-delivery from a new issue.
// The bytes after the header are the file itself: the header is a comment, not
// a wrapper, so the file still opens.
func TestViewMediumCarriesTheIssuanceIdentityWhenIssued(t *testing.T) {
	stdout, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-format", "xlsx", "-report-issued-at", "2026-12-06T09:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	text := string(stdout)
	if !strings.HasPrefix(text, "%TEI-REPORT-ISSUANCE/1\n") {
		t.Fatalf("the issued bytes do not carry the issuance header: %q", headOf(text))
	}
	for _, want := range []string{
		"kind=initial\n",
		"report=order_entry.order_lines\n",
		"media=xlsx\n",
		"id=sha256:",
		"contentDigest=sha256:",
		"issuedAt=2026-12-06T09:00:00Z\n",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("the issuance header does not carry %q:\n%s", want, headOf(text))
		}
	}
	// The file itself follows the header and is still a workbook.
	if !bytes.Contains(stdout, []byte("PK")) {
		t.Fatal("the issued bytes do not carry the workbook after the header")
	}
}

// Without the flag the medium is exactly the file, with no header. A reader who
// did not ask for an issued file must not receive one.
func TestViewMediumHasNoIssuanceHeaderWithoutTheFlag(t *testing.T) {
	stdout, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-format", "xlsx")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	if bytes.HasPrefix(stdout, []byte("%TEI-REPORT-ISSUANCE/1")) {
		t.Fatal("the medium carries an issuance header nobody asked for")
	}
	if !bytes.HasPrefix(stdout, []byte("PK")) {
		t.Fatal("the medium is not a workbook")
	}
}

// Two issuances of the same bytes are two acts. The identity covers the moment
// of issue, so the two files differ in the identity they carry even though the
// report content is the same.
func TestTwoIssuancesOfTheSameBytesHaveDifferentIdentities(t *testing.T) {
	first, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-format", "xlsx", "-report-issued-at", "2026-12-06T09:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	second, code, stderr := runViewMedium(t,
		"-application", "order_entry", "-pattern", "order_entry.order_lines",
		"-format", "xlsx", "-report-issued-at", "2026-12-06T15:00:00Z")
	if code != 0 || stderr != "" {
		t.Fatalf("exit=%d stderr=%q", code, stderr)
	}
	firstID := issuanceField(string(first), "id=")
	secondID := issuanceField(string(second), "id=")
	if firstID == "" || secondID == "" {
		t.Fatal("one of the issued files carries no identity")
	}
	if firstID == secondID {
		t.Fatal("two issuances of the same bytes share one identity")
	}
	// The content digest is the same, because the report did not change.
	if issuanceField(string(first), "contentDigest=") != issuanceField(string(second), "contentDigest=") {
		t.Fatal("the content digest changed although the report did not")
	}
}

// issuanceField reads one field of the issuance header.
func issuanceField(text, prefix string) string {
	for _, line := range strings.Split(text, "\n") {
		if strings.HasPrefix(line, prefix) {
			return strings.TrimPrefix(line, prefix)
		}
	}
	return ""
}
