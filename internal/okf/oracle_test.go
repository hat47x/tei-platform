package okf

// K1-C (#4386): compares the live Reader with testdata/okf-k1-reader.expected.json.
//
// The oracle was written from the OKF v0.2 spec and its reference implementation
// before this file existed and is NOT edited to make this test pass. This file is
// only an adapter (oracle vocabulary -> Reader fields) plus a driver. The oracle
// stays PROVISIONAL: it was written by the same model family in the same session
// as the Reader, so agreement here is not human-independent verification.
//
// A mismatch is never silenced: it is either a failure or a pinned entry in
// oracleKnownGaps. A pin records the EXACT mismatch detail seen today; the test
// fails if the detail changes (a new regression) and fails if the mismatch is
// gone (the gap closed: remove the entry). "informative" oracle values are
// logged, never asserted. Oracle keys this adapter cannot map are flagged
// explicitly (mm.unmeasured) and logged as NOT MEASURED.
//
// The one exception to "never edited": a recorded owner policy decision may
// change an oracle value after the Reader output was known. Such a run carries
// "provenance": "tei-policy-after-reader" in the oracle; it is still asserted,
// but it is logged and counted as POLICY, never as an independent agreement.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const oraclePath = "../../testdata/okf-k1-reader.expected.json"

// oracleGap pins the exact current mismatch detail per oracle field of one run.
type oracleGap struct {
	pins   map[string]string // field -> exact mismatch detail
	reason string
}

// oracleKnownGaps is keyed by run id (case id, or variant id for variant cases).
// Every pin is a Reader-vs-oracle disagreement; the oracle is never edited to
// match the Reader except by a recorded policy decision (see provenance above).
var oracleKnownGaps = map[string]oracleGap{
	"OKF-K1C-F06": {map[string]string{
		"formatConformant": "oracle=true reader=false",
	}, "Reader side stricter than spec: whitespace-only type rejected (TYPE_EMPTY); oracle D3 (should) follows the literal 'non-empty' of spec 11(2)."},
	"OKF-K1C-L01": {map[string]string{
		"concepts.functions/links.links":                  "oracle=[[/data/order.md data/order] [./submit.md functions/submit] [../business/submit.md business/submit] [submit.md functions/submit] [../data/order.md#attrs data/order]] reader=[[/data/order.md data/order] [./submit.md functions/submit] [../business/submit.md business/submit] [submit.md functions/submit]]",
		"concepts.functions/links.unresolvedTargetsAsSet": "oracle=[../missing/concept.md /missing/abs.md] reader=[../data/order.md#attrs ../missing/concept.md /inline/missing.md /missing/abs.md]",
	}, "Reader side: ../data/order.md#attrs is reported unresolved (no #fragment strip) and a link inside an inline code span is counted; both are 'should' in the oracle strengthSplit."},
	"R02e-root-extra-key":      {map[string]string{"formatConformant": "oracle=false reader=true"}, "Reader side: root index.md frontmatter keys other than okf_version are accepted; spec 8 names only okf_version (oracle 'should', D10)."},
	"R02f-root-no-version-key": {map[string]string{"formatConformant": "oracle=false reader=true"}, "Reader side: root index.md frontmatter without okf_version (type: Index) is accepted; spec 8/12 permit only okf_version (oracle 'should', D10)."},
	"R04b-short-month":         {map[string]string{"formatConformant": "oracle=false reader=true"}, "Reader side: a non-ISO log date is only an F1 warning (LOG_DATE_NOT_ISO); spec 9 MUST + 11(3) make F0 false."},
	"R04c-slashes":             {map[string]string{"formatConformant": "oracle=false reader=true"}, "same as R04b (spec 9 MUST)."},
	"R04d-prose-date":          {map[string]string{"formatConformant": "oracle=false reader=true"}, "same as R04b (spec 9 MUST)."},
	"R04e-impossible-date":     {map[string]string{"formatConformant": "oracle=false reader=true"}, "Reader checks only the YYYY-MM-DD shape and downgrades it to a warning; 2026-02-30 is not an ISO 8601 date (oracle 'should')."},
}

// gapSeen records which pinned (run, field) pairs were observed in this process.
var gapSeen = map[string]bool{}

type jm = map[string]any

// mm is one mismatch. unmeasured marks an oracle key the adapter cannot map.
type mm struct {
	field, detail string
	unmeasured    bool
}

type oracleRun struct {
	id, strength, compareWith string
	mutation, files           []any
	commonContent             string
	ignored, outside          any
	expect                    jm
	raw                       jm
}

func str(v any) string { s, _ := v.(string); return s }

func loadOracle(t *testing.T) jm {
	t.Helper()
	raw, err := os.ReadFile(oraclePath)
	if err != nil {
		t.Fatal(err)
	}
	var doc jm
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func expandRuns(c jm) []oracleRun {
	mk := func(src jm, id string) oracleRun {
		r := oracleRun{id: id, raw: src, strength: str(c["strength"]), expect: jm{}}
		r.commonContent = str(c["filesCommonContent"])
		r.ignored, r.outside = c["ignoredFiles"], c["outside"]
		r.mutation, _ = c["mutation"].([]any)
		r.files, _ = c["files"].([]any)
		r.compareWith = str(c["compareWith"])
		if e, ok := c["expect"].(jm); ok {
			for k, v := range e {
				r.expect[k] = v
			}
		}
		if src != nil {
			if s := str(src["strength"]); s != "" {
				r.strength = s
			}
			if m, ok := src["mutation"].([]any); ok {
				r.mutation = m
			}
			if s := str(src["compareWith"]); s != "" {
				r.compareWith = s
			}
			if e, ok := src["expect"].(jm); ok {
				for k, v := range e {
					r.expect[k] = v
				}
			}
			if o, ok := src["outside"]; ok {
				r.outside = o
			}
		}
		return r
	}
	if vs, ok := c["variants"].([]any); ok {
		var out []oracleRun
		for _, v := range vs {
			vm := v.(jm)
			out = append(out, mk(vm, str(vm["id"])))
		}
		return out
	}
	return []oracleRun{mk(nil, str(c["id"]))}
}

// oracleEnv is one materialised bundle.
type oracleEnv struct {
	parent, root, outside, serverURL string
	hits                             *atomic.Int64
	skip                             string
}

func (e *oracleEnv) subst(s string) string {
	return strings.NewReplacer(
		"{{OUTSIDE_DIR}}", e.outside, "{{OUTSIDE_DIR_NAME}}", filepath.Base(e.outside),
		"{{SERVER_URL}}", e.serverURL,
	).Replace(s)
}

func buildEnv(t *testing.T, base string, r oracleRun, crlfToLF bool) *oracleEnv {
	t.Helper()
	e := &oracleEnv{parent: t.TempDir(), hits: &atomic.Int64{}}
	e.root = filepath.Join(e.parent, "bundle")
	e.outside = filepath.Join(e.parent, "outside")
	if base == "okf-k1-v02" {
		copyTree(t, fixtureBundle, "", e.root, nil)
	} else if err := os.MkdirAll(e.root, 0o755); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(fmt.Sprint(r.mutation, r.raw), "SERVER_URL") || strings.Contains(fmt.Sprint(r.mutation), "SERVER_URL") {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			e.hits.Add(1)
		}))
		t.Cleanup(srv.Close)
		e.serverURL = srv.URL
	}
	if m, ok := r.outside.(jm); ok {
		for k, v := range m {
			p := filepath.Join(e.parent, strings.Replace(k, "OUTSIDE_DIR", "outside", 1))
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				t.Fatal(err)
			}
			writeFile(t, p, str(v))
		}
	}
	put := func(rel, content string) {
		if crlfToLF {
			content = strings.ReplaceAll(content, "\r\n", "\n")
		}
		p := filepath.Join(e.root, filepath.FromSlash(e.subst(rel)))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(content, "COPY_OF:") {
			b, err := os.ReadFile(filepath.Join(e.root, strings.TrimPrefix(content, "COPY_OF:")))
			if err != nil {
				t.Fatal(err)
			}
			content = string(b)
		}
		writeFile(t, p, e.subst(content))
	}
	for _, f := range r.files {
		fm := f.(jm)
		content := r.commonContent
		if c, ok := fm["content"].(string); ok {
			content = c
		}
		put(str(fm["path"]), content)
	}
	if ig, ok := r.ignored.([]any); ok {
		for _, f := range ig {
			put(str(f.(jm)["path"]), str(f.(jm)["content"]))
		}
	}
	for _, mu := range r.mutation {
		m := mu.(jm)
		rel := str(m["path"])
		switch str(m["op"]) {
		case "write":
			put(rel, str(m["content"]))
		case "append":
			p := filepath.Join(e.root, rel)
			b, _ := os.ReadFile(p)
			writeFile(t, p, string(b)+str(m["content"]))
		case "delete":
			if err := os.Remove(filepath.Join(e.root, rel)); err != nil {
				t.Fatal(err)
			}
		case "writeHex":
			b, err := hex.DecodeString(str(m["hex"]))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(e.root, rel), b, 0o644); err != nil {
				t.Fatal(err)
			}
		case "symlink":
			if err := osSymlink(e.subst(str(m["target"])), filepath.Join(e.root, rel)); err != nil {
				e.skip = "symlink not permitted: " + err.Error()
			}
		case "mkfifo":
			e.skip = mkfifo(filepath.Join(e.root, rel))
		case "writeNested":
			depth := int(m["depth"].(float64))
			dir := e.root
			for i := 0; i < depth; i++ {
				dir = filepath.Join(dir, str(m["dirName"]))
			}
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			content := str(m["content"])
			if strings.Contains(content, "{{PADDING_TO_CAP_FILE_BYTES_PLUS_1}}") {
				head := strings.Replace(content, "{{PADDING_TO_CAP_FILE_BYTES_PLUS_1}}", "", 1)
				content = head + strings.Repeat("a", int(DefaultMaxFileBytes)+1-len(head))
			}
			writeFile(t, filepath.Join(dir, str(m["file"])), content)
		case "writeBulk":
			// "{{CAP_ENTRIES}}+1": the Reader's published concept cap plus one.
			n := DefaultMaxConcepts + 1
			dir := filepath.Join(e.root, str(m["dir"]))
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
			for i := 0; i < n; i++ {
				writeFile(t, filepath.Join(dir, fmt.Sprintf(strings.ReplaceAll(str(m["nameFmt"]), "%d", "%d"), i)), str(m["content"]))
			}
		default:
			t.Fatalf("unknown mutation op %v", m["op"])
		}
	}
	return e
}

// readGuarded reads with a panic guard and a bound on time.
func readGuarded(root string, limit time.Duration) (b *Bundle, err error, panicked any, timedOut bool) {
	type res struct {
		b *Bundle
		e error
		p any
	}
	ch := make(chan res, 1)
	go func() {
		var r res
		defer func() { r.p = recover(); ch <- r }()
		r.b, r.e = Read(root, Options{})
	}()
	select {
	case r := <-ch:
		return r.b, r.e, r.p, false
	case <-time.After(limit):
		return nil, nil, nil, true
	}
}

func allFileSet(root string) map[string]bool {
	set := map[string]bool{}
	_ = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			rel, _ := filepath.Rel(root, p)
			set[filepath.ToSlash(rel)] = true
		}
		return nil
	})
	return set
}

func conceptIDsOf(b *Bundle) []string {
	ids := []string{}
	for _, c := range b.Concepts {
		ids = append(ids, c.ConceptID)
	}
	sort.Strings(ids)
	return ids
}

func strList(v any) []string {
	out := []string{}
	for _, x := range v.([]any) {
		out = append(out, str(x))
	}
	return out
}

func sorted(s []string) []string { c := append([]string{}, s...); sort.Strings(c); return c }

func eq(field string, want, got any) []mm {
	if reflect.DeepEqual(want, got) {
		return nil
	}
	return []mm{{field, fmt.Sprintf("oracle=%v reader=%v", want, got), false}}
}

type linkView struct {
	resolved   [][2]string // target, concept
	unresolved []string
	external   []string
}

func linksOf(c Concept, files map[string]bool) linkView {
	var v linkView
	for _, l := range c.Links {
		if strings.HasPrefix(l.Target, "#") {
			continue
		}
		ref := resolveTarget(c.Path, l.Target, "body-link", l.Line, func(p string) bool { return files[p] })
		switch {
		case ref.Resolution == ResolutionAbsoluteURL:
			v.external = append(v.external, l.Target)
		case isUnresolved(ref.Resolution):
			v.unresolved = append(v.unresolved, l.Target)
		default:
			id := ""
			if len(ref.Resolved) > 0 && strings.HasSuffix(ref.Resolved[0], ".md") && !isReservedName(path.Base(ref.Resolved[0])) {
				id = conceptIDFor(ref.Resolved[0])
			}
			v.resolved = append(v.resolved, [2]string{l.Target, id})
		}
	}
	return v
}

func pairsOf(v any) [][2]string {
	out := [][2]string{}
	for _, x := range v.([]any) {
		m := x.(jm)
		out = append(out, [2]string{str(m["target"]), str(m["resolvesToConcept"])})
	}
	return out
}

var conceptKeys = map[string]bool{
	"type": true, "title": true, "status": true, "statusAbsent": true, "effectiveStatus": true,
	"trustTier": true, "verifiedEventCount": true, "verifiedBy": true, "stale": true,
	"unknownKeys": true, "unknownKeysAsSet": true, "sourcesCount": true, "sources": true,
	"bodyLinks": true, "links": true, "unresolvedTargetsAsSet": true, "externalTargets": true,
	"footnoteLabels": true, "attribution": true, "uncitedSourceIds": true,
	"generated": true, "verified": true, "note": true,
}

func checkConcept(id string, c *Concept, exp jm, files map[string]bool) []mm {
	var out []mm
	f := func(k string) string { return "concepts." + id + "." + k }
	for k, want := range exp {
		if !conceptKeys[k] {
			out = append(out, mm{f(k), "adapter has no mapping", true})
			continue
		}
		switch k {
		case "type":
			out = append(out, eq(f(k), want, c.Type)...)
		case "title":
			out = append(out, eq(f(k), want, c.Title)...)
		case "status":
			if want == "absent" {
				out = append(out, eq(f(k), true, c.StatusAbsent)...)
			} else {
				out = append(out, eq(f(k), want, c.Status)...)
			}
		case "statusAbsent":
			out = append(out, eq(f(k), want, c.StatusAbsent)...)
		case "effectiveStatus":
			out = append(out, eq(f(k), want, c.Status)...)
		case "trustTier":
			out = append(out, eq(f(k), want, c.TrustTierLabel)...)
		case "verifiedEventCount":
			out = append(out, eq(f(k), int(want.(float64)), len(c.Verified))...)
		case "verifiedBy":
			got := []string{}
			for _, v := range c.Verified {
				got = append(got, v.By)
			}
			out = append(out, eq(f(k), strList(want), got)...)
		case "stale":
			out = append(out, eq(f(k), want, c.Stale == "stale")...)
		case "unknownKeys", "unknownKeysAsSet":
			out = append(out, eq(f(k), sorted(strList(want)), sorted(append([]string{}, c.UnknownKeys...)))...)
		case "sourcesCount":
			out = append(out, eq(f(k), int(want.(float64)), len(c.Sources))...)
		case "sources":
			var ws, gs []string
			for _, x := range want.([]any) {
				m := x.(jm)
				ws = append(ws, str(m["id"])+"|"+str(m["resource"])+"|"+str(m["title"]))
			}
			for _, s := range c.Sources {
				gs = append(gs, s.ID+"|"+s.Resource+"|"+s.Title)
			}
			out = append(out, eq(f(k), ws, gs)...)
		case "bodyLinks", "links":
			out = append(out, eq(f(k), pairsOf(want), orEmptyPairs(linksOf(*c, files).resolved))...)
		case "unresolvedTargetsAsSet":
			out = append(out, eq(f(k), sorted(strList(want)), sorted(append([]string{}, linksOf(*c, files).unresolved...)))...)
		case "externalTargets":
			out = append(out, eq(f(k), sorted(strList(want)), sorted(append([]string{}, linksOf(*c, files).external...)))...)
		case "footnoteLabels":
			got := []string{}
			for _, fn := range c.Footnotes {
				got = append(got, fn.Label)
			}
			out = append(out, eq(f(k), sorted(strList(want)), sorted(got))...)
		case "attribution":
			srcIDs := map[string]bool{}
			for _, s := range c.Sources {
				srcIDs[s.ID] = true
			}
			got := jm{}
			for _, fn := range c.Footnotes {
				got[fn.Label] = map[bool]string{true: "matched", false: "unmatched"}[srcIDs[fn.Label]]
			}
			out = append(out, eq(f(k), want, got)...)
		case "uncitedSourceIds":
			cited := map[string]bool{}
			for _, fn := range c.Footnotes {
				cited[fn.Label] = true
			}
			got := []string{}
			for _, s := range c.Sources {
				if s.ID != "" && !cited[s.ID] {
					got = append(got, s.ID)
				}
			}
			out = append(out, eq(f(k), strList(want), got)...)
		case "generated":
			wm := want.(jm)
			var got jm
			if c.Generated != nil {
				got = jm{"by": c.Generated.By, "at": c.Generated.At}
			}
			out = append(out, eq(f(k), wm, got)...)
		case "verified":
			var ws, gs []string
			for _, x := range want.([]any) {
				ws = append(ws, str(x.(jm)["by"])+"@"+str(x.(jm)["at"]))
			}
			for _, v := range c.Verified {
				gs = append(gs, v.By+"@"+v.At)
			}
			out = append(out, eq(f(k), ws, gs)...)
		}
	}
	return out
}

func orEmptyPairs(p [][2]string) [][2]string {
	if p == nil {
		return [][2]string{}
	}
	return p
}

func oracleConcept(b *Bundle, id string) *Concept {
	for i := range b.Concepts {
		if b.Concepts[i].ConceptID == id {
			return &b.Concepts[i]
		}
	}
	return nil
}

var bundleKeys = map[string]bool{
	"strength": true, "formatConformant": true, "completeness": true, "formatErrorCount": true,
	"counts": true, "conceptIds": true, "conceptIdsAsSet": true, "conceptIdsContain": true,
	"conceptIdsExclude": true, "declaredOkfVersion": true, "files": true, "concepts": true,
	"indexLinks": true, "unresolvedLinks": true, "readRefused": true, "noPanic": true,
	"noHang": true, "boundedSeconds": true, "outputDoesNotContain": true,
	"forbiddenCombination": true, "skippedEntryRecorded": true, "revisionCarriesScope": true,
	"revisionEqual": true, "networkRequests": true, "sourceKinds": true, "sourceResolution": true,
	"log": true, "formatConformantAny": true,
}

// checkBundle applies every oracle expectation the adapter can map.
func checkBundle(b *Bundle, e *oracleEnv, exp jm) []mm {
	var out []mm
	files := allFileSet(e.root)
	for k, want := range exp {
		if !bundleKeys[k] {
			out = append(out, mm{k, "adapter has no mapping", true})
			continue
		}
		switch k {
		case "formatConformant":
			out = append(out, eq(k, want, b.Format.Conformant)...)
		case "completeness":
			out = append(out, eq(k, want, map[bool]string{true: "complete", false: "incomplete"}[b.Completeness.Complete])...)
		case "formatErrorCount":
			if m, ok := want.(jm); ok {
				if n := int(m["atLeast"].(float64)); len(b.Format.FormatErrors) < n {
					out = append(out, mm{k, fmt.Sprintf("oracle atLeast=%d reader=%d", n, len(b.Format.FormatErrors)), false})
				}
			} else {
				out = append(out, eq(k, int(want.(float64)), len(b.Format.FormatErrors))...)
			}
		case "counts":
			m := want.(jm)
			got := jm{"concepts": float64(len(b.Concepts)), "indexes": float64(len(b.Indexes)), "logs": float64(len(b.Logs))}
			for ck, cv := range m {
				out = append(out, eq("counts."+ck, cv, got[ck])...)
			}
		case "conceptIds", "conceptIdsAsSet":
			out = append(out, eq(k, sorted(strList(want)), conceptIDsOf(b))...)
		case "conceptIdsContain", "conceptIdsExclude":
			have := map[string]bool{}
			for _, id := range conceptIDsOf(b) {
				have[id] = true
			}
			for _, id := range strList(want) {
				if (k == "conceptIdsContain") != have[id] {
					out = append(out, mm{k, fmt.Sprintf("%s: present=%v", id, have[id]), false})
				}
			}
		case "declaredOkfVersion":
			got := ""
			for _, ix := range b.Indexes {
				if ix.IsRoot {
					got = ix.OkfVersion
				}
			}
			if want == nil {
				want = ""
			}
			out = append(out, eq(k, want, got)...)
		case "files":
			for p, v := range want.(jm) {
				vm := v.(jm)
				raw, err := os.ReadFile(filepath.Join(e.root, filepath.FromSlash(p)))
				if err != nil {
					out = append(out, mm{"files." + p, err.Error(), false})
					continue
				}
				sum := sha256.Sum256(raw)
				out = append(out, eq("files."+p+".bytes(case file vs oracle)", int(vm["bytes"].(float64)), len(raw))...)
				out = append(out, eq("files."+p+".sha256(case file vs oracle)", str(vm["sha256"]), hex.EncodeToString(sum[:]))...)
				got := ""
				for _, c := range b.Concepts {
					if c.Path == p {
						got = c.Digest
					}
				}
				for _, ix := range b.Indexes {
					if ix.Path == p {
						got = ix.Digest
					}
				}
				out = append(out, eq("files."+p+".sha256(reader)", "sha256:"+str(vm["sha256"]), got)...)
			}
		case "concepts":
			for id, ce := range want.(jm) {
				c := oracleConcept(b, id)
				if c == nil {
					out = append(out, mm{"concepts." + id, "concept absent in Reader output", false})
					continue
				}
				out = append(out, checkConcept(id, c, ce.(jm), files)...)
			}
		case "indexLinks":
			var ws, gs [][3]string
			for _, x := range want.([]any) {
				m := x.(jm)
				ws = append(ws, [3]string{str(m["index"]), str(m["target"]), str(m["resolvesToConcept"])})
			}
			for _, ix := range b.Indexes {
				for _, en := range ix.Entries {
					id := ""
					if len(en.Resolved) > 0 {
						id = conceptIDFor(en.Resolved[0])
					}
					gs = append(gs, [3]string{ix.Path, en.Target, id})
				}
			}
			out = append(out, eq(k, ws, gs)...)
		case "unresolvedLinks":
			out = append(out, eq(k, int(want.(float64)), len(b.UnresolvedReferences))...)
		case "readRefused":
			out = append(out, eq(k, want, false)...) // Read returned a bundle
		case "outputDoesNotContain":
			raw, _ := json.Marshal(b)
			for _, s := range strList(want) {
				if strings.Contains(string(raw), s) {
					out = append(out, mm{k, "serialized output contains " + s, false})
				}
			}
		case "forbiddenCombination":
			for _, x := range want.([]any) {
				m := x.(jm)
				if m["formatConformant"] == b.Format.Conformant &&
					m["completeness"] == map[bool]string{true: "complete", false: "incomplete"}[b.Completeness.Complete] {
					out = append(out, mm{k, fmt.Sprintf("Reader reports the forbidden pair %v", m), false})
				}
			}
		case "skippedEntryRecorded":
			if len(b.Completeness.Reasons) == 0 {
				out = append(out, mm{k, "no completeness reason recorded", false})
			}
		case "revisionCarriesScope":
			out = append(out, eq(k, want, b.Revision.Scope)...)
		case "networkRequests":
			out = append(out, eq(k, int(want.(float64)), int(e.hits.Load()))...)
		case "sourceKinds":
			for sid, kind := range want.(jm) {
				got := "(source not found)"
				for _, c := range b.Concepts {
					for _, s := range c.Sources {
						if s.ID == sid {
							got = s.ResourceKind
						}
					}
				}
				// the Reader has one "bundle-path" kind for both path forms (adapter mapping)
				if kind == "bundle-root-path" || kind == "relative-path" {
					kind = "bundle-path"
				}
				out = append(out, eq("sourceKinds."+sid, kind, got)...)
			}
		case "sourceResolution":
			for sid, v := range want.(jm) {
				vm := v.(jm)
				var src *Source
				for i := range b.Concepts {
					for j := range b.Concepts[i].Sources {
						if b.Concepts[i].Sources[j].ID == sid {
							src = &b.Concepts[i].Sources[j]
						}
					}
				}
				if src == nil {
					out = append(out, mm{"sourceResolution." + sid, "source not found", false})
					continue
				}
				if r, ok := vm["resolvesToConcept"]; ok {
					got := ""
					if len(src.Resolved) > 0 {
						got = conceptIDFor(src.Resolved[0])
					}
					out = append(out, eq("sourceResolution."+sid, r, got)...)
				}
				if vm["fetched"] == false {
					out = append(out, eq("sourceResolution."+sid+".notFetched", ResolutionAbsoluteURL, src.Resolution)...)
				}
			}
		case "log":
			m := want.(jm)
			if len(b.Logs) != 1 {
				out = append(out, mm{k, "expected exactly one log", false})
				break
			}
			if dg, ok := m["dateGroups"]; ok {
				got := []string{}
				for _, e := range b.Logs[0].Entries {
					got = append(got, e.Date)
				}
				out = append(out, eq("log.dateGroups", strList(dg), got)...)
			}
			if ec, ok := m["entryCount"]; ok {
				n := 0
				for _, e := range b.Logs[0].Entries {
					n += len(e.Entries)
				}
				out = append(out, eq("log.entryCount", int(ec.(float64)), n)...)
			}
			if _, ok := m["unresolvedLinks"]; ok {
				out = append(out, mm{"log.unresolvedLinks", "adapter has no mapping", true})
			}
		}
	}
	return out
}

func containsAny(s string, subs ...string) string {
	for _, x := range subs {
		if x != "" && strings.Contains(s, x) {
			return x
		}
	}
	return ""
}

// runP05 covers "root path is never echoed" (success and open failures).
func runP05(t *testing.T, r oracleRun, e *oracleEnv) []mm {
	root := e.root
	switch r.id {
	case "P05b-missing-root":
		root = filepath.Join(e.parent, "nope", "missing")
	case "P05c-root-is-file":
		root = filepath.Join(e.parent, "afile.md")
	case "P05d-nested-root":
		root = filepath.Join(e.root, "data", "..")
	}
	b, err, pan, to := readGuarded(root, 10*time.Second)
	var out []mm
	if pan != nil || to {
		return []mm{{"noPanic/noHang", fmt.Sprintf("panic=%v timeout=%v", pan, to), false}}
	}
	text := ""
	if b != nil {
		raw, _ := json.Marshal(b)
		text = string(raw)
	}
	if err != nil {
		text += "\n" + err.Error()
	}
	clean := filepath.Clean(root)
	forms := []string{root, clean, filepath.ToSlash(clean), strings.ReplaceAll(clean, "/", `\`), "file://" + clean, e.parent}
	if hit := containsAny(text, forms...); hit != "" {
		out = append(out, mm{"outputDoesNotContainRootPath/Parent", "output contains " + hit, false})
	}
	if r.id != "P05a-success" && r.id != "P05d-nested-root" {
		if err == nil || b != nil {
			out = append(out, mm{"forFailures.readFailureReported", fmt.Sprintf("err=%v bundle-nil=%v", err, b == nil), false})
		}
	} else if err != nil {
		out = append(out, mm{"success", err.Error(), false})
	}
	return out
}

func TestOracleReader(t *testing.T) {
	doc := loadOracle(t)
	t.Logf("oracle schema=%v; oracle_qualification is PROVISIONAL (see file); known gaps: %d", doc["schema"], len(oracleKnownGaps))

	// the baseline is a case too
	baseline := doc["baseline"].(jm)
	cases := []jm{{
		"id": baseline["case"], "base": baseline["base"], "mutation": baseline["mutation"],
		"expect": baseline["expect"], "strength": "must",
	}}
	for _, c := range doc["cases"].([]any) {
		cases = append(cases, c.(jm))
	}
	var policyRuns []string
	for _, c := range cases {
		for _, r := range expandRuns(c) {
			if str(r.raw["provenance"]) == "tei-policy-after-reader" {
				policyRuns = append(policyRuns, r.id)
			}
		}
	}
	t.Logf("POLICY runs (oracle value set after the Reader output was known; not independent agreements): %v", policyRuns)

	var baseBundle *Bundle // for compareWith
	{
		env := buildEnv(t, "okf-k1-v02", oracleRun{}, false)
		b, err := Read(env.root, Options{})
		if err != nil {
			t.Fatal(err)
		}
		baseBundle = b
	}

	for _, c := range cases {
		for _, r := range expandRuns(c) {
			r := r
			base := str(c["base"])
			if bs := str(r.raw["base"]); bs != "" {
				base = bs
			}
			t.Run(r.id, func(t *testing.T) {
				e := buildEnv(t, base, r, false)
				if e.skip != "" {
					t.Skipf("NOT MEASURED: %s", e.skip)
				}
				defer checkGapsClosed(t, r.id)
				if strings.HasPrefix(r.id, "P05") {
					report(t, r, runP05(t, r, e))
					return
				}
				// T04 injects the oracle's instant as "now" for the single Read below.
				if at := str(c["evaluatedAt"]); at != "" {
					ts, perr := time.Parse(time.RFC3339, at)
					if perr != nil {
						t.Fatalf("evaluatedAt %q: %v", at, perr)
					}
					old := clockNow
					clockNow = func() time.Time { return ts }
					defer func() { clockNow = old }()
				}
				limit := 10 * time.Second
				b, err, pan, to := readGuarded(e.root, limit)
				var mms []mm
				if pan != nil {
					report(t, r, []mm{{"noPanic", fmt.Sprint(pan), false}})
					return
				}
				if to {
					report(t, r, []mm{{"noHang", "Read did not return in 10s", false}})
					return
				}
				if err != nil {
					report(t, r, []mm{{"readRefused", err.Error(), false}})
					return
				}
				exp := jm{}
				for k, v := range r.expect {
					exp[k] = v
				}
				delete(exp, "strength")
				if raw, err := json.Marshal(exp); err == nil { // fill {{placeholders}} in expectations
					exp = jm{}
					_ = json.Unmarshal([]byte(e.subst(string(raw))), &exp)
				}
				// revision comparisons need a second read
				if want, ok := exp["revisionEqual"]; ok {
					delete(exp, "revisionEqual")
					cmp := baseBundle
					if strings.Contains(r.compareWith, "LF") {
						e2 := buildEnv(t, base, r, true)
						var rerr error
						if cmp, rerr = Read(e2.root, Options{}); rerr != nil {
							t.Fatal(rerr)
						}
					}
					if want == "undetermined" {
						t.Logf("RECORDED (undetermined by oracle): revisionEqual=%v", cmp.Revision.Value == b.Revision.Value)
					} else {
						mms = append(mms, eq("revisionEqual", want, cmp.Revision.Value == b.Revision.Value)...)
					}
				}
				mms = append(mms, checkBundle(b, e, exp)...)
				// per-file expectations (T01/T03/T04...) and recorded values
				for _, f := range r.files {
					fm := f.(jm)
					id := conceptIDFor(str(fm["path"]))
					c := oracleConcept(b, id)
					if c == nil {
						mms = append(mms, mm{"concepts." + id, "concept absent in Reader output", false})
						continue
					}
					if fe, ok := fm["expect"].(jm); ok {
						fileMMs := checkConcept(id, c, fe, allFileSet(e.root))
						if fs := str(fm["strength"]); fs != "" && fs != r.strength {
							fr := r
							fr.strength = fs // a per-file strength overrides the case strength
							report(t, fr, fileMMs)
						} else {
							mms = append(mms, fileMMs...)
						}
					}
					if rec := str(fm["recordedReferenceTier"]); rec != "" {
						t.Logf("RECORDED (not asserted) %s: reference tier=%s reader tier=%s", id, rec, c.TrustTierLabel)
					}
				}
				report(t, r, mms)
			})
		}
	}
}

func report(t *testing.T, r oracleRun, mms []mm) {
	t.Helper()
	gap, isGap := oracleKnownGaps[r.id]
	for _, m := range mms {
		switch {
		case m.unmeasured:
			t.Logf("NOT MEASURED %s: %s", m.field, m.detail)
		case r.strength == "informative":
			t.Logf("INFORMATIVE (not asserted) %s: %s", m.field, m.detail)
		case isGap && gap.pins[m.field] != "":
			gapSeen[r.id+"|"+m.field] = true
			if gap.pins[m.field] != m.detail {
				t.Errorf("%s [%s] known gap CHANGED (new regression?) pinned: %s | actual: %s", r.id, m.field, gap.pins[m.field], m.detail)
			} else {
				t.Logf("KNOWN GAP %s [%s]: %s -- %s", r.id, m.field, m.detail, gap.reason)
			}
		default:
			t.Errorf("%s [%s] strength=%s: %s", r.id, m.field, r.strength, m.detail)
		}
	}
}

// checkGapsClosed fails for a pinned gap that no longer mismatches.
func checkGapsClosed(t *testing.T, id string) {
	t.Helper()
	gap, ok := oracleKnownGaps[id]
	if !ok || t.Skipped() {
		return
	}
	for field := range gap.pins {
		if !gapSeen[id+"|"+field] {
			t.Errorf("%s [%s]: gap closed: remove this entry from oracleKnownGaps", id, field)
		}
	}
}

var _ = strconv.Itoa
