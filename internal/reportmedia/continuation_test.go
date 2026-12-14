package reportmedia_test

import (
	"testing"

	"tei/internal/reportmedia"
)

// continuationDocument is one volume whose sections continue a series.
func continuationDocument() reportmedia.Document {
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "volume 2",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections: []reportmedia.Section{
			{Heading: "Detail"},
			{Heading: "Notes"},
		},
	}
}

// The next volume's chapters continue from where the previous one ended, so a
// reader who has both volumes sees one chapter sequence across them.
func TestContinuationCarriesTheChapterSequence(t *testing.T) {
	prior := reportmedia.BookContinuation{Series: "sales.manual", PreviousChapter: 5, PreviousPages: 40}
	numbering := reportmedia.ContinueFrom(continuationDocument(),
		map[string]int{"Detail": 1, "Notes": 2}, 2, prior)
	if len(numbering.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(numbering.Chapters))
	}
	if numbering.Chapters[0].Number != 6 || numbering.Chapters[1].Number != 7 {
		t.Fatalf("chapters = %d, %d; want 6, 7",
			numbering.Chapters[0].Number, numbering.Chapters[1].Number)
	}
	// The volume's own pages still start at 1.
	if numbering.Chapters[0].Page != 1 {
		t.Fatalf("the first chapter starts on page %d, want 1", numbering.Chapters[0].Page)
	}
}

// A volume with no chapters does not advance the sequence: the next volume
// continues from the same number the empty one was handed.
func TestAnEmptyVolumeDoesNotAdvanceTheSequence(t *testing.T) {
	prior := reportmedia.BookContinuation{Series: "sales.manual", PreviousChapter: 5}
	empty := reportmedia.BookNumberingOf(reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "empty",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections:      []reportmedia.Section{{Heading: ""}},
	}, nil, 1)
	if empty.LastChapter() != 0 {
		t.Fatalf("an empty volume ends at chapter %d", empty.LastChapter())
	}
	numbering := reportmedia.ContinueFrom(emptyDocument(), nil, 1, prior)
	if len(numbering.Chapters) != 0 {
		t.Fatalf("chapters = %d, want 0", len(numbering.Chapters))
	}
}

// The last chapter of a volume is what the next volume continues from.
func TestLastChapterIsWhatTheNextVolumeContinuesFrom(t *testing.T) {
	numbering := reportmedia.BookNumberingOf(continuationDocument(),
		map[string]int{"Detail": 1, "Notes": 2}, 2)
	// The volume numbers its own chapters from 1 when it starts a series.
	if numbering.LastChapter() != 2 {
		t.Fatalf("last chapter = %d, want 2", numbering.LastChapter())
	}
	prior := reportmedia.BookContinuation{Series: "sales.manual", PreviousChapter: numbering.LastChapter()}
	next := reportmedia.ContinueFrom(continuationDocument(),
		map[string]int{"Detail": 1, "Notes": 2}, 2, prior)
	if next.LastChapter() != 4 {
		t.Fatalf("next volume ends at chapter %d, want 4", next.LastChapter())
	}
}

func emptyDocument() reportmedia.Document {
	return reportmedia.Document{
		SchemaVersion: reportmedia.DocumentSchema,
		Title:         "empty",
		Source:        reportmedia.Source{Pattern: "p"},
		Sections:      []reportmedia.Section{{Heading: ""}},
	}
}
