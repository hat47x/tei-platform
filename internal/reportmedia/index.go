package reportmedia

import (
	"sort"
	"strings"
)

// The index contract answers the question a reader of a printed book asks last:
// where does this word appear?
//
// The index is computed from the document, not from the rendered bytes, so it
// can be printed even by a renderer that cannot search its own output. A
// renderer that can search its output still uses this contract: two renderers
// that compute their own indexes would disagree about which page a term is on,
// and a reader comparing two media would have no way to tell which is right.

// BookIndexEntry is one term and the pages it appears on.
type BookIndexEntry struct {
	// Term is the indexed word, as it appears in the text.
	Term string `json:"term"`
	// Pages lists every page the term appears on, ascending. A term that
	// appears twice on one page is listed once.
	Pages []int `json:"pages"`
}

// BookIndexOf computes the index of a document from its text.
//
// A term is any word the document's own text carries: section headings, field
// labels and values, table cells and notes. The index is case-sensitive only in
// the sense that the document's own text is: a term is matched as it appears.
//
// The same term is listed once with every page it appears on, ascending, so a
// reader who is told "see page 7" can check the index and know the term is
// there.
func BookIndexOf(document Document, pages [][]string) []BookIndexEntry {
	type occurrence struct {
		pages map[int]bool
	}
	occurrences := map[string]*occurrence{}
	for pageNumber, page := range pages {
		seen := map[string]bool{}
		for _, text := range page {
			for _, term := range terms(text) {
				if seen[term] {
					continue
				}
				seen[term] = true
				o, ok := occurrences[term]
				if !ok {
					o = &occurrence{pages: map[int]bool{}}
					occurrences[term] = o
				}
				o.pages[pageNumber+1] = true
			}
		}
	}
	var entries []BookIndexEntry
	for term, o := range occurrences {
		entry := BookIndexEntry{Term: term}
		for page := range o.pages {
			entry.Pages = append(entry.Pages, page)
		}
		sort.Ints(entry.Pages)
		entries = append(entries, entry)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Term < entries[j].Term })
	return entries
}

// terms splits text into the words an index carries. Punctuation at a word's
// edge is dropped, because "Header." and "Header" are the same word to a reader
// looking one up.
func terms(text string) []string {
	fields := strings.Fields(text)
	terms := make([]string, 0, len(fields))
	for _, field := range fields {
		term := strings.Trim(field, ".,:;()[]")
		if term == "" {
			continue
		}
		terms = append(terms, term)
	}
	return terms
}

// PageTexts returns the text of each page of a document, in page order, as the
// index and any other page-level contract needs it. It is the one place that
// knows how a document turns into pages, so the index cannot disagree with the
// renderer about where a page starts.
//
// The book's own pages are included: the cover is the first page the layout
// holds, and the pages the contents reserves are held apart from the page
// list, so they are inserted where the reader will see them — after the cover,
// before the body.
func PageTexts(document Document, options PDFOptions) ([][]string, error) {
	all, _, _, err := pageTextsBreakdown(document, options)
	return all, err
}

func (l *pdfLayout) bodyTexts() [][]string { return pageTexts(l.pages[1:]) }

// pageTextsBreakdown lays the document out once and answers the pages the file
// holds, the body's own pages, and the number of pages the contents reserves.
// The body's pages and the reserved count turn a body-relative page into the
// reader position the file prints.
func pageTextsBreakdown(document Document, options PDFOptions) ([][]string, [][]string, int, error) {
	layout := newPDFFlattener()
	if err := layout.flatten(document, options); err != nil {
		return nil, nil, 0, err
	}
	return pageTexts(layout.pages()), layout.bodyTexts, layout.tocPages(), nil
}

func pageTexts(pages []*pdfPage) [][]string {
	texts := make([][]string, 0, len(pages))
	for _, page := range pages {
		var pageTexts []string
		for _, text := range page.texts {
			pageTexts = append(pageTexts, text.text)
		}
		texts = append(texts, pageTexts)
	}
	return texts
}
