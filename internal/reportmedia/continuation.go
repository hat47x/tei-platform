package reportmedia

// The continuation contract answers the question a book series asks: where does
// the next volume's numbering start?
//
// A report that spans several volumes — a monthly statement issued every month,
// a manual split across parts — keeps one chapter sequence per volume, but the
// volumes themselves are ordered. A reader who has volume 3 needs to know it
// follows volume 2, and a contents page that says "chapter 1" in every volume
// would make the volumes interchangeable.
//
// So a continuation carries the numbering of the volume before it, and the next
// volume's chapters continue from there. The continuation is a fact about the
// series, not about any one volume: one volume can be issued on its own, and
// the record of what came before stays with the series.

// BookContinuation is the numbering a previous volume ended with, carried into
// the next.
type BookContinuation struct {
	// Series is the identity of the series the volumes belong to. It is the
	// business identity of what the volumes are parts of, not a file name.
	Series string `json:"series"`
	// PreviousChapter is the number the previous volume's last chapter carried.
	PreviousChapter int `json:"previousChapter"`
	// PreviousPages is the number of pages the previous volume occupied. The
	// next volume's page numbers do not continue from it — each volume numbers
	// its own pages from its own cover — but the series records it, so a
	// complete set can be counted.
	PreviousPages int `json:"previousPages"`
	// PreviousVolume names the volume that ended there, when the series names
	// its volumes.
	PreviousVolume string `json:"previousVolume,omitempty"`
}

// ContinueFrom computes the numbering of the next volume from where the
// previous one ended.
//
// The next volume's chapters start after the previous volume's last chapter, so
// a reader who has both volumes sees one chapter sequence across them. The
// volume's own pages still start at 1: page numbers are per volume, because a
// reader holding one volume cannot turn to a page in another.
func ContinueFrom(document Document, sectionPages map[string]int, pages int, prior BookContinuation) BookNumbering {
	numbering := BookNumberingOf(document, sectionPages, pages)
	number := prior.PreviousChapter
	for i := range numbering.Chapters {
		number++
		numbering.Chapters[i].Number = number
	}
	return numbering
}

// LastChapter returns the number the volume's last chapter carried, so the next
// volume can continue from it. A volume with no chapters continues at the
// number it was handed: an empty volume does not advance the sequence.
func (n BookNumbering) LastChapter() int {
	if len(n.Chapters) == 0 {
		return 0
	}
	return n.Chapters[len(n.Chapters)-1].Number
}
