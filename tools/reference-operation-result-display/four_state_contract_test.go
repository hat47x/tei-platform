// Synthetic display-boundary test: no HTTP, no browser, no DB. It reads only
// Classify(DeclaredUpdateAnswerEvidence(...)); the store below is an in-test
// fake. Expected values come by hand from the fixed decision table (S1..S4,
// D2, D3), not from the implementation.
package operationresultdisplay_test

import (
	"strings"
	"testing"

	d "tei/tools/reference-operation-result-display"
)

var (
	notRead    = d.ReadOutcome{}
	readOK     = d.ReadOutcome{Attempted: true}
	readFailed = d.ReadOutcome{Attempted: true, Failed: true}
)

func screen(t *testing.T, status, code, conflict string, r d.ReadOutcome) d.View {
	t.Helper()
	v, err := d.Classify(d.DeclaredUpdateAnswerEvidence(status, code, conflict, r))
	if err != nil {
		t.Fatal(err)
	}
	return v
}

// expect checks the state, the permitted next action and the wording.
func expect(t *testing.T, v d.View, c d.Category, w d.WriteState, a d.ActionKind, r d.Resend, must, mustNot []string) {
	t.Helper()
	if v.Category != c || v.Write != w || v.Action != a || v.Resend != r || v.ResendAllowed {
		t.Errorf("view=%+v\nwant category=%s write=%s action=%s resend=%s resendAllowed=false", v, c, w, a, r)
	}
	text := v.Display + "\n" + v.NextAction
	for _, s := range must {
		if !strings.Contains(text, s) {
			t.Errorf("screen text lacks %q: %q", s, text)
		}
	}
	for _, s := range mustNot {
		if strings.Contains(text, s) {
			t.Errorf("screen over-claims %q: %q", s, text)
		}
	}
}

// Wording that claims success or failure; an unknown screen may use none.
var claims = []string{"確定:", "確定済み", "操作は確定しました", "保存済み", "書込みは行われていません", "失敗:", "再試行できます"}

func TestFourStates(t *testing.T) {
	unwritten := []string{"書込みは行われていません"}
	for _, tc := range []struct {
		name, status, code, conflict string
		read                         d.ReadOutcome
		category                     d.Category
		write                        d.WriteState
		action                       d.ActionKind
		resend                       d.Resend
		must, mustNot                []string
	}{
		{"S1 confirmed and reread", "applied", "", "", readOK,
			d.CategoryConfirmed, d.WriteAppliedConfirmed, d.ActionNone, d.ResendNever,
			[]string{"確定", "再送しないでください"}, []string{"失敗", "結果不明", "未決"}},
		{"S2 conflict by value", "rejected", "", "row-version", notRead,
			d.CategoryKnownConflict, d.WriteNotAppliedConfirmed, d.ActionRereadTargetThenNewOperation, d.ResendAfterReread,
			append([]string{"再読", "改めて明示的に操作"}, unwritten...), []string{"確定済み", "操作は確定しました"}},
		{"S2 conflict by code", "rejected", "COMMAND_RESOURCE_CONFLICT", "", readOK,
			d.CategoryKnownConflict, d.WriteNotAppliedConfirmed, d.ActionRereadTargetThenNewOperation, d.ResendAfterReread,
			append([]string{"再読", "改めて明示的に操作"}, unwritten...), []string{"確定済み", "操作は確定しました"}},
		{"S3 lost response", "unknown", "HOST_OUTCOME_UNKNOWN", "", notRead,
			d.CategoryOutcomeUnknown, d.WriteUnknown, d.ActionLookupUnavailable, d.ResendNever,
			[]string{"結果不明", "再送しないでください"}, claims},
		{"S3 uninterpretable answer", "something-new", "", "", readOK,
			d.CategoryOutcomeUnknown, d.WriteUnknown, d.ActionLookupUnavailable, d.ResendNever,
			[]string{"結果不明", "再送しないでください"}, claims},
		{"S4 confirmed and reread failed", "applied", "", "", readFailed,
			d.CategoryConfirmedRereadFailed, d.WriteAppliedConfirmed, d.ActionRereadList, d.ResendNever,
			[]string{"確定済み", "確認できていません", "読み取りだけ", "再送しないでください"}, append([]string{"結果不明"}, unwritten...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := screen(t, tc.status, tc.code, tc.conflict, tc.read)
			expect(t, v, tc.category, tc.write, tc.action, tc.resend, tc.must, tc.mustNot)
			if v.RereadFailed != tc.read.Failed {
				t.Errorf("rereadFailed=%t, want %t", v.RereadFailed, tc.read.Failed)
			}
		})
	}
}

// fakeStore loses every write response; only it knows whether it committed.
type fakeStore struct {
	commits             bool
	value               string
	posts, writes, gets int
}

func (s *fakeStore) post() (status, code string) {
	s.posts++
	if s.commits {
		s.writes, s.value = s.writes+1, "new"
	}
	return "unknown", "HOST_OUTCOME_UNKNOWN"
}

func (s *fakeStore) reread(fail bool) d.ReadOutcome {
	s.gets++
	return d.ReadOutcome{Attempted: true, Failed: fail}
}

func TestS3CommittedAndUnwrittenLookTheSame(t *testing.T) {
	var seen [2][3]d.View
	for i, commits := range []bool{true, false} {
		s := &fakeStore{commits: commits, value: "old"}
		status, code := s.post()
		writes := s.writes
		seen[i][0] = screen(t, status, code, "", notRead)
		for j, fail := range []bool{true, false} {
			seen[i][j+1] = screen(t, status, code, "", s.reread(fail))
		}
		for _, v := range seen[i] {
			expect(t, v, d.CategoryOutcomeUnknown, d.WriteUnknown, d.ActionLookupUnavailable, d.ResendNever, nil, claims)
			if v.ResendAllowed { // a client that obeys the screen
				s.post()
			}
		}
		if s.posts != 1 || s.writes != writes || s.gets != 2 {
			t.Errorf("commits=%t posts=%d writes=%d gets=%d, want 1, %d, 2", commits, s.posts, s.writes, s.gets, writes)
		}
		// A reread value, expected or not, leaves the state unknown.
		base, failed := seen[i][0], seen[i][1]
		failed.RereadFailed = false
		if failed != base || seen[i][2] != base {
			t.Errorf("commits=%t reread changed the screen: %+v", commits, seen[i])
		}
	}
	if seen[0] != seen[1] {
		t.Errorf("committed and unwritten screens differ:\n%+v\n%+v", seen[0], seen[1])
	}
}

func TestS4KeepsTheConfirmedWriteAndOnlyRereads(t *testing.T) {
	s := &fakeStore{commits: true}
	s.post() // the write; this time the applied answer arrives
	for _, fail := range []bool{true, true, false} {
		v := screen(t, "applied", "", "", s.reread(fail))
		if v.Write != d.WriteAppliedConfirmed || v.ResendAllowed || v.Resend != d.ResendNever {
			t.Errorf("reread failed=%t lost the confirmed write: %+v", fail, v)
		}
		if fail && (v.Action != d.ActionRereadList || !v.RereadRequired) {
			t.Errorf("want only a reread: %+v", v)
		}
	}
	if s.posts != 1 || s.writes != 1 || s.gets != 3 {
		t.Errorf("posts=%d writes=%d gets=%d, want 1, 1, 3", s.posts, s.writes, s.gets)
	}
}

func TestD2PostExecutionCodesAreNotProofOfNoWrite(t *testing.T) {
	for code, category := range map[string]d.Category{
		"COMMAND_EXECUTION_FAILED": d.CategoryFailed, "TIMEOUT": d.CategoryFailed,
		"COMMAND_EFFECT_UNKNOWN": d.CategoryOutcomeUnknown, "COMMAND_PARTIAL_SUCCESS": d.CategoryOutcomeUnknown,
		"COMMAND_RECORD_FAILED": d.CategoryOutcomeUnknown, "PROVIDER_PARTIAL": d.CategoryOutcomeUnknown,
	} {
		write := d.WriteNotEstablished
		if category == d.CategoryOutcomeUnknown {
			write = d.WriteUnknown
		}
		for name, conflict := range map[string]string{"plain": "", "with conflict value": "row-version"} {
			t.Run(code+" "+name, func(t *testing.T) {
				v := screen(t, "rejected", code, conflict, notRead)
				expect(t, v, category, write, d.ActionLookupUnavailable, d.ResendNever, nil, []string{"書込みは行われていません", "書込み無し"})
			})
		}
	}
}

func TestD3UnknownWithoutLookupCautionsAboutRereadValues(t *testing.T) {
	for name, a := range map[string][2]string{
		"lost response":    {"unknown", "HOST_OUTCOME_UNKNOWN"},
		"effect unknown":   {"unknown", "COMMAND_EFFECT_UNKNOWN"},
		"uninterpretable":  {"something-new", ""},
		"applied and code": {"applied", "COMMAND_EFFECT_UNKNOWN"},
	} {
		for read, r := range map[string]d.ReadOutcome{"not read": notRead, "read ok": readOK, "read failed": readFailed} {
			t.Run(name+" "+read, func(t *testing.T) {
				v := screen(t, a[0], a[1], "", r)
				expect(t, v, d.CategoryOutcomeUnknown, d.WriteUnknown, d.ActionLookupUnavailable, d.ResendNever, []string{
					"照会入口が使えないため結果を確認できません。同じ操作を再送しないでください。",
					"読み直して期待した値になっていても、この操作が書いた証拠にはなりません。",
				}, claims)
			})
		}
	}
}
