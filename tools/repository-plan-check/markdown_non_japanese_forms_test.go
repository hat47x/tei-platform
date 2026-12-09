package plancheck

import (
	"fmt"
	"strings"
	"testing"
)

// A Japanese document can be written through a tool that mixes in Chinese
// simplified forms or Hangul: the sentence still reads, so nothing notices.
// Measured on 2026-12-08: ten Markdown files carried such a character each,
// including the heading of plan/design/PLUGIN_CAPABILITY_SELECTION_RULE...
// ("実装しない理由と顺序", where 顺 U+987A is Chinese; Japanese is 順 U+9806).
//
// The set below holds only forms Japanese does not use, paired with the
// Japanese form. Characters shared by both scripts (学, 国, 数, 会) and those
// Japanese uses in another sense (机 = desk) are deliberately excluded, so this
// does not fire on legitimate text.
//
// A line may legitimately discuss these characters; like the U+FFFD guard, a
// line that names the phenomenon is allowed.
var nonJapaneseForms = map[rune]rune{
	'\u987A': '\u9806', // 顺 -> 順
	'\u7535': '\u96FB', // 电 -> 電
	'\u8BF4': '\u8AAC', // 说 -> 説
	'\u5E94': '\u5FDC', // 应 -> 応
	'\u7ED3': '\u7D50', // 结 -> 結
	'\u5B9E': '\u5B9F', // 实 -> 実
	'\u8D28': '\u8CEA', // 质 -> 質
	'\u5904': '\u51E6', // 处 -> 処
	'\u4E3A': '\u70BA', // 为 -> 為
	'\u8FD9': '\u9019', // 这 -> 這
	'\u65F6': '\u6642', // 时 -> 時
	'\u8FC7': '\u904E', // 过 -> 過
	'\u8FD8': '\u9084', // 还 -> 還
	'\u4ECE': '\u5F93', // 从 -> 従
	'\u5BF9': '\u5BFE', // 对 -> 対
	'\u5F00': '\u958B', // 开 -> 開
	'\u5173': '\u95A2', // 关 -> 関
	'\u786E': '\u78BA', // 确 -> 確
	'\u89C1': '\u898B', // 见 -> 見
	'\u53D1': '\u767A', // 发 -> 発
}

// TestNoJapaneseMarkdownCarriesNonJapaneseForms requires that no tracked
// Markdown file contains one of those forms. A line that spells the phenomenon
// out by name is allowed to discuss it.
func TestNoJapaneseMarkdownCarriesNonJapaneseForms(t *testing.T) {
	mentions := func(line string) bool {
		return strings.Contains(line, "simplified") || strings.Contains(line, "Hangul")
	}

	var problems []string
	err := walkMarkdown(repositoryRoot(t), func(rel, text string) {
		for number, line := range strings.Split(text, "\n") {
			if mentions(line) {
				continue
			}
			for bad, good := range nonJapaneseForms {
				if !strings.ContainsRune(line, bad) {
					continue
				}
				problems = append(problems, fmt.Sprintf(
					"%s:%d carries U+%04X (%c) where Japanese uses U+%04X (%c)",
					rel, number+1, bad, bad, good, good))
			}
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) > 0 {
		t.Errorf("Japanese Markdown carries forms Japanese does not use:\n%s",
			strings.Join(problems, "\n"))
	}
}
