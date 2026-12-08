package okf

import (
	"slices"
	"testing"
)

func TestLogAndBodyUseSameMarkdownFenceBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name, opening, interior, closing string
	}{
		{"shorter closing marker", "~~~~text", "~~~", "~~~~"},
		{"text after marker", "~~~text", "~~~markdown", "~~~"},
		{"different marker", "~~~text", "```", "~~~"},
		{"longer closing marker with trailing whitespace", "  ~~~text", "~~", "   ~~~~\t"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := "## 2024-02-29\n- Before\n" + tc.opening + "\n" + tc.interior +
				"\n## 22/05/2026\n[Hidden](hidden.md)\n- Hidden\n" + tc.closing +
				"\n- After [Visible](visible.md)\n"
			var diags []Diagnostic
			entries := logEntries("log.md", body, 1, &diags)
			if len(diags) != 0 || len(entries) != 1 || entries[0].Date != "2024-02-29" ||
				!slices.Equal(entries[0].Entries, []string{"Before", "After [Visible](visible.md)"}) {
				t.Fatalf("log entries = %+v, diagnostics = %+v", entries, diags)
			}
			scan := scanBody(body, 1)
			if !slices.Equal(scan.FencedLanguages, []string{"text"}) ||
				len(scan.Links) != 1 || scan.Links[0].Target != "visible.md" || scan.Links[0].Line != 9 {
				t.Fatalf("body scan = %+v", scan)
			}
		})
	}
}
