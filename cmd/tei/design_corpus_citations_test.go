package main

import (
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// The design doc's §33-35 cites the PR that returned each finding to the
// implementation. Four citations had drifted to unrelated PR numbers: a NOW.md check,
// a dsh-evidence change, a real-DB test refactor, and a closed NOW.md fix. A reader
// who followed them landed on a change that had nothing to do with the claim.
//
// The citations are checked against the registry below, which was filled by reading
// each PR's title. The registry needs no network, so CI can check identity. A new
// citation must be added here with its subject; a changed citation must change the
// entry too.

const corpusSectionStart = "### 33."

// corpusCitedPRs maps each PR cited in §33-35 to what it actually returned. The
// subject is the part of the PR title after the conventional-commit prefix, trimmed.
var corpusCitedPRs = map[int]string{
	6246: "診断コードの到達性表と閉集合をValidateが出す件数に合わせる",
	6263: "三要素図がDataRelationを辺として投影し由来を区別する",
	6268: "残る3つの語彙（属性型・業務ロール・CRUD source）を閉じる",
	6273: "自己記述のREA関数が実際にはしないmodel読取りを宣言していた",
	6282: "自己記述が実装がしない主張をする3点を直し属性の型を実装に合わせる",
	6286: "自己記述に3つの投影サブコマンドの出力型を記述する",
	6291: "自己記述にCLIが投影型の周りに足す欄を記述する",
	6317: "自己記述の属性をGo型のJSON欄と機械的に突き合わせる",
	6328: "利用者向け文書にthree-element CLIの使い方を足す",
	6333: "自己記述にdiffとvalidateの応答に入れ子で現れる型3つを足す",
	6352: "crud-snapshotの応答が投影型の外に持つ欄を自己記述に足す",
	6371: "diffが検証で無効な入力を名指しokScopeで意味を限定する",
	6400: "okScopeの4値をpackage定数として公開し全値の実発行を検査する",
	6434: "自己記述のread-onlyにreaの-output書込みという範囲を足す",
	6456: "自己記述のRead宣言を各サブコマンドが実際に出す要素型へ揃える",
	6495: "図とcross-referenceが同じモデルから別の辺集合を出すことを固定する",
	6505: "投影に出ない宣言済み相互参照をDECLARED_CROSS_REF_NOT_PROJECTEDで名指す",
	6548: "矛盾する内容で宣言されたcross-referenceを警告で並記する",
	6533: "発見面が広告するoutput版と各サブコマンドが実際に書く版を突き合わせる",
	6616: "validateが返す欄のうち契約表が名指していない5欄を書き機械で照合する",
}

// citedPRNumbersInCorpus returns the PR numbers cited after §33 begins.
func citedPRNumbersInCorpus(t *testing.T, doc string) []int {
	t.Helper()
	start := strings.Index(doc, corpusSectionStart)
	if start < 0 {
		t.Fatalf("the design doc has no %q section", corpusSectionStart)
	}
	matches := regexp.MustCompile(`PR #([0-9]+)`).FindAllStringSubmatch(doc[start:], -1)
	seen := map[int]bool{}
	var numbers []int
	for _, match := range matches {
		number, err := strconv.Atoi(match[1])
		if err != nil {
			t.Fatalf("PR number %q is not a number", match[1])
		}
		if seen[number] {
			continue
		}
		seen[number] = true
		numbers = append(numbers, number)
	}
	if len(numbers) == 0 {
		t.Fatalf("the corpus sections cite no PR")
	}
	return numbers
}

// Every citation is registered with its actual subject, and the registry has no
// entry the doc no longer cites: the two lists are the same set.
func TestDesignCorpusCitationsAreRegistered(t *testing.T) {
	raw, err := os.ReadFile(designDocPath)
	if err != nil {
		t.Fatalf("read design doc: %v", err)
	}
	doc := string(raw)

	cited := citedPRNumbersInCorpus(t, doc)
	citedSet := map[int]bool{}
	for _, number := range cited {
		citedSet[number] = true
		if _, ok := corpusCitedPRs[number]; !ok {
			t.Errorf("PR #%d is cited in §33-35 but has no registry entry; add its subject after reading the PR", number)
		}
	}

	var stale []int
	for number := range corpusCitedPRs {
		if !citedSet[number] {
			stale = append(stale, number)
		}
	}
	sort.Ints(stale)
	if len(stale) > 0 {
		t.Errorf("these registry entries are no longer cited by the doc: %v", stale)
	}
}

// Each registered subject is distinctive enough to tell the citations apart: a subject
// that repeats another entry's subject would not catch a swapped number.
func TestDesignCorpusCitationSubjectsAreDistinct(t *testing.T) {
	seen := map[string]int{}
	for number, subject := range corpusCitedPRs {
		normalised := strings.TrimSpace(subject)
		if normalised == "" {
			t.Errorf("PR #%d has an empty subject", number)
		}
		if previous, ok := seen[normalised]; ok {
			t.Errorf("PR #%d and PR #%d share the subject %q; a swap between them would not be caught", previous, number, normalised)
		}
		seen[normalised] = number
	}
}
