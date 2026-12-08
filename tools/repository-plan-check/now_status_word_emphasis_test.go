package plancheck

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// plan/NOW.md's rule 4 writes the state in three words: 動く (checked on a real
// database or screen), 試験だけ (checked with synthetic input or a stand-in), and
// 未実装. Each status assertion is emphasised (`**動く（実DB）：**`) so a reader finds
// the state without reading the whole dense paragraph.
//
// The paired-marker checks cannot see the failure this one is about. When a
// session appends text and drops the opening `**` before a status word, the
// document still holds an even number of markers: the previous emphasis closes
// where the status word's emphasis should have opened, so every marker pairs.
// The paragraph then renders as one long bold run and 動く（実DB）： stops reading
// as a boundary. That is the `である動く（実DB）：**` shape #6692 repaired.
//
// So this check reads the status words themselves: a word that carries a
// parenthetical and a colon states a status, and a stated status opens its own
// emphasis instead of continuing the previous one.
// nowDocumentPath is the path the line-limit check already reads.
var nowDocumentForStatus = nowDocumentPath

// statedStatusRe finds a status assertion: one of the three words, a short
// parenthetical naming how it was checked, and the colon that introduces the
// evidence that follows.
var statedStatusRe = regexp.MustCompile(`(動く|試験だけ|未実装)（[^）]{1,40}）：`)

// unopenedStatusWords returns the status assertions that do not open their own
// emphasis. A qualified status (`**一部動く（署名・意味・評価）：**`) opens right
// after 一部, which is a different word, so the qualifier is accepted;
// everything else must follow the opening pair directly.
func unopenedStatusWords(body string) []string {
	var out []string
	for _, match := range statedStatusRe.FindAllStringIndex(body, -1) {
		start := match[0]
		// The qualifier sits between the opening pair and the status word
		// (`**一部動く（…）：**`), so read enough bytes to see the pair itself.
		before := body[max(0, start-12):start]
		if strings.HasSuffix(before, "**") || strings.HasSuffix(before, "**一部") {
			continue
		}
		out = append(out, body[start:match[1]])
	}
	return out
}

// TestNowOpensAnEmphasisBeforeEveryStatedStatus keeps the boundary a reader
// navigates by. It fails when a status word inherits the previous emphasis, a
// shape the paired-marker checks cannot tell apart from a healthy paragraph.
func TestNowOpensAnEmphasisBeforeEveryStatedStatus(t *testing.T) {
	raw, err := os.ReadFile(nowDocumentForStatus)
	if err != nil {
		t.Fatalf("read %s: %v", nowDocumentForStatus, err)
	}
	body := nowLF(raw)
	if !strings.Contains(body, "動く（") {
		t.Fatalf("%s states no emphasised status at all, so this test proves nothing about its boundaries", nowDocumentForStatus)
	}
	for _, word := range unopenedStatusWords(body) {
		line, column := lineAndColumn(body, strings.Index(body, word))
		t.Errorf("%s:%d:%d states a status without opening its own emphasis: %q; "+
			"the paragraph renders as one bold run and the status stops reading as a boundary",
			nowDocumentForStatus, line, column, word)
	}
}

// TestUnopenedStatusWordFindsTheShapeThatBrokeNow is the negative case: the
// check has to fail on the exact text that was committed, and pass on the
// repaired text, a qualified status, and ordinary prose.
func TestUnopenedStatusWordFindsTheShapeThatBrokeNow(t *testing.T) {
	// The committed shape: the previous emphasis closes after a sentence, then
	// the status word follows with no opening pair of its own.
	const broken = "を判定すること**である動く（実DB）：** #6553 の型付き述語・例・試験移行は main で通る。"
	if got := unopenedStatusWords(broken); len(got) != 1 {
		t.Fatalf("the committed shape was not detected: got %q", got)
	}

	// The repaired shape: the sentence ends and the status opens its own pair.
	const repaired = "を判定すること**である。**動く（実DB）：** #6553 の型付き述語・例・試験移行は main で通る。"
	if got := unopenedStatusWords(repaired); len(got) != 0 {
		t.Fatalf("the repaired sentence was reported as broken: got %q", got)
	}

	// A qualified status word opens after its qualifier, which is legitimate.
	const qualified = "| 5 | **一部動く（署名・意味・評価）：** 複数の入力を持つ。"
	if got := unopenedStatusWords(qualified); len(got) != 0 {
		t.Fatalf("a qualified status word was reported as broken: got %q", got)
	}

	// Prose that merely contains the words is not a status assertion: it has no
	// parenthetical and no colon.
	const prose = "実DBの明細読取りは動くが、受注確定はこの構成では未実装である。"
	if got := unopenedStatusWords(prose); len(got) != 0 {
		t.Fatalf("prose was read as a status assertion: got %q", got)
	}

	// The check must not pass on a document that states no status at all.
	if got := unopenedStatusWords("road 5: nothing is claimed here.\n"); len(got) != 0 {
		t.Fatalf("a document without status words reported a failure: got %q", got)
	}
}
