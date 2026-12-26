package syntax

import (
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// legacyParseSemanticFileAnchored is the pre-#4364 implementation: parse, then
// re-lex the source for anchors. It is the independent expectation.
func legacyParseSemanticFileAnchored(src string) (SemanticAnchored, error) {
	value, err := NewParser(src).ParseSemanticFile()
	if err != nil {
		return SemanticAnchored{}, err
	}
	anchors, err := semanticSubjectAnchors(src, value.ID)
	if err != nil {
		return SemanticAnchored{}, err
	}
	return SemanticAnchored{Value: value, Anchors: anchors}, nil
}

// allKindsSource uses every declaration and every anchored token once, with
// CRLF, tabs, a BOM-free non-ASCII comment and dotted identities.
const allKindsSource = "formatVersion 2\r\n// 日本語コメント\r\nnamespace sales\r\n" +
	"type Code from string values { \"a\" \"b\" }\r\n" +
	"type Plain from sales.code\r\n" +
	"data Order {\r\n\tattribute Id type sales.code required role identifier max-length 8 description \"d\" display \"D\" value \"v\" immutable\r\n" +
	"\tattribute Total type sales.code\r\n" +
	"\trelation Customer to sales.customer one on-delete restrict key sales.order.id -> sales.customer.id key sales.order.total -> sales.customer.total\r\n" +
	"\trelation Peer to sales.customer many\r\n" +
	"\tcandidate-key Business { field sales.order.id field sales.order.total }\r\n" +
	"\tfunctional-dependency Dep { determinant sales.order.id dependent sales.order.total }\r\n}\r\n" +
	"data Customer { attribute Id type sales.code }\r\n" +
	"capability Place {\r\n\tinput amount sales.code\r\n\toutput sales.order\r\n\toutcome ok sales.order\r\n\teffect create sales.order\r\n\treceipt required\r\n\tdetailGuard digest\r\n}\r\n" +
	"capability sales.dotted { output sales.order }\r\n" +
	"validation Pos positive { attribute sales.order.total }\r\n" +
	"validation sales.uniq relation-unique { attribute sales.order.id relation sales.order.customer }\r\n" +
	"calendar cal { fiscal-year starts month 4 week starts monday }\r\n" +
	"period month { data sales.order business-date sales.order.id states open closed closes on day 5 }\r\n" +
	"effect-rule er { on capability sales.place stage after effect create sales.order via capability sales.dotted on-failure rollback }\r\n" +
	"run-plan rp { operation sales.place key sales.order.id output sales.order concurrency serial resume restart autonomy manual }\r\n"

func TestSemanticAnchoredSinglePassMatchesLegacy(t *testing.T) {
	check := func(t *testing.T, name, src string) {
		t.Helper()
		want, wantErr := legacyParseSemanticFileAnchored(src)
		if wantErr != nil {
			// Where the old two-pass reader rejected the file, the single
			// parse may only be at least as permissive; it must not invent
			// anchors, so only the success path is compared.
			return
		}
		got, err := ParseSemanticFileAnchored(src)
		if err != nil {
			t.Fatalf("%s: single parse failed where legacy succeeded: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: anchors differ\n got %#v\nwant %#v", name, got.Anchors, want.Anchors)
		}
	}
	t.Run("all kinds", func(t *testing.T) {
		want, err := legacyParseSemanticFileAnchored(allKindsSource)
		if err != nil {
			t.Fatalf("fixture must be accepted by the legacy reader: %v", err)
		}
		kinds := map[string]bool{}
		usages := 0
		for _, a := range want.Anchors {
			kinds[a.Kind] = true
			if a.Usage {
				usages++
			}
		}
		if len(kinds) < 18 || usages < 10 {
			t.Fatalf("fixture too thin to prove equivalence: %d kinds, %d usages", len(kinds), usages)
		}
		check(t, "all kinds", allKindsSource)
	})
	t.Run("repository corpus", func(t *testing.T) {
		root, err := filepath.Abs("../..")
		if err != nil {
			t.Fatal(err)
		}
		compared := 0
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			if d.IsDir() {
				if n := d.Name(); n == ".git" || n == "node_modules" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".tei") {
				return nil
			}
			b, err := os.ReadFile(path)
			if err != nil {
				return nil
			}
			if _, err := legacyParseSemanticFileAnchored(string(b)); err == nil {
				compared++
			}
			check(t, path, string(b))
			return nil
		})
		if compared == 0 {
			t.Skip("no semantic .tei file in the repository corpus")
		}
		t.Logf("compared %d semantic files", compared)
	})
}

// mutateSemanticSource returns deterministic variants of src that stress the
// places a re-lexing anchor pass could reject but a value parser could accept:
// a line duplicated, removed or swapped with its neighbour, and a body line
// whose attribute is repeated or moved.
func mutateSemanticSource(src string) []string {
	lines := strings.SplitAfter(src, "\n")
	var out []string
	for i := range lines {
		if strings.TrimSpace(lines[i]) == "" {
			continue
		}
		dup := append(append(append([]string{}, lines[:i+1]...), lines[i]), lines[i+1:]...)
		out = append(out, strings.Join(dup, ""))
		del := append(append([]string{}, lines[:i]...), lines[i+1:]...)
		out = append(out, strings.Join(del, ""))
		if i+1 < len(lines) {
			sw := append([]string{}, lines...)
			sw[i], sw[i+1] = sw[i+1], sw[i]
			out = append(out, strings.Join(sw, ""))
		}
		// determinant <-> dependent, and a field line repeated as the other member.
		for _, p := range [][2]string{{"determinant", "dependent"}, {"dependent", "determinant"}, {"field", "determinant"}, {"field", "dependent"}, {"determinant", "field"}} {
			if strings.Contains(lines[i], p[0]+" ") {
				c := append([]string{}, lines...)
				c[i] = strings.Replace(lines[i], p[0]+" ", p[1]+" ", 1)
				out = append(out, strings.Join(c, ""))
				d := append(append(append([]string{}, lines[:i+1]...), strings.Replace(lines[i], p[0]+" ", p[1]+" ", 1)), lines[i+1:]...)
				out = append(out, strings.Join(d, ""))
			}
		}
	}
	return out
}

// TestSemanticAnchoredRejectionsMatchLegacy pins that the single parse rejects
// every input the old two-pass reader rejected (acceptance is unchanged), not
// only that it agrees where both accept. Rejections are compared by message.
func TestSemanticAnchoredRejectionsMatchLegacy(t *testing.T) {
	sources := append([]string{allKindsSource}, ruleBodyEdgeSources...)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if n := d.Name(); n == ".git" || n == "node_modules" {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".tei") {
			if b, err := os.ReadFile(path); err == nil && strings.Contains(string(b), "namespace") {
				sources = append(sources, string(b))
			}
		}
		return nil
	})
	rejected, bad := 0, 0
	for _, base := range sources {
		for _, src := range mutateSemanticSource(base) {
			_, wantErr := legacyParseSemanticFileAnchored(src)
			got, err := ParseSemanticFileAnchored(src)
			if wantErr != nil {
				rejected++
			}
			if (wantErr == nil) != (err == nil) {
				bad++
				if bad <= 5 {
					t.Errorf("acceptance differs: legacy=%v single=%v\n%s", wantErr, err, src)
				}
				continue
			}
			if wantErr != nil && wantErr.Error() != err.Error() {
				bad++
				if bad <= 5 {
					t.Errorf("diagnostic differs: legacy=%q single=%q", wantErr, err)
				}
				continue
			}
			if wantErr == nil {
				want, _ := legacyParseSemanticFileAnchored(src)
				if !reflect.DeepEqual(got, want) {
					bad++
					if bad <= 5 {
						t.Errorf("anchors differ for accepted mutant:\n%s", src)
					}
				}
			}
		}
	}
	if rejected == 0 {
		t.Fatal("no mutant was rejected; the fuzz proves nothing")
	}
	t.Logf("%d sources, %d rejected mutants, %d differences", len(sources), rejected, bad)
}

// ruleBodyEdgeSources are business-rule bodies whose acceptance the anchor
// reader and the value parser could disagree on.
var ruleBodyEdgeSources = func() []string {
	body := func(rules string) string {
		return "namespace sales\n\ndata Order {\n\tattribute Id type std.identifier\n\tattribute Total type std.decimal\n" + rules + "}\n"
	}
	return []string{
		body("\tfunctional-dependency D {\n\t\tdeterminant sales.order.id\n\t\tdependent sales.order.id\n\t}\n"),
		body("\tfunctional-dependency D {\n\t\tdeterminant sales.order.id\n\t\tdependent sales.order.total\n\t\tdependent sales.order.id\n\t}\n"),
		body("\tfunctional-dependency D {\n\t\tdependent sales.order.total\n\t\tdeterminant sales.order.id\n\t}\n"),
		body("\tfunctional-dependency D {\n\t}\n"),
		body("\tcandidate-key K {\n\t}\n"),
		body("\tcandidate-key K {\n\t\tfield sales.order.id\n\t\tfield sales.order.id\n\t}\n"),
		body("\tcandidate-key K {\n\t\tfield sales.order.id\n\t}\n\tcandidate-key K {\n\t\tfield sales.order.id\n\t}\n"),
	}
}()

// An attribute that is both a determinant and a dependent was rejected at
// Source Index time ("duplicate rule attribute ...") because the old anchor
// reader kept one seen set; the plain value parse has always accepted it. The
// single parse keeps exactly that split.
func TestSemanticFunctionalDependencySharedAttributeRejectedOnlyWhenAnchored(t *testing.T) {
	src := ruleBodyEdgeSources[0]
	if _, err := NewParser(src).ParseSemanticFile(); err != nil {
		t.Fatalf("the plain parse must keep accepting it: %v", err)
	}
	_, err := ParseSemanticFileAnchored(src)
	if err == nil || err.Error() != "duplicate rule attribute sales.order.id" {
		t.Fatalf("anchored read: got %v, want the legacy diagnostic", err)
	}
}
