package adoption

import (
	"context"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tei/internal/command"
	"tei/internal/core"
	"tei/internal/execution"
	"tei/internal/executionobservation"
	"tei/internal/runlog"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// declaredOutcomeOf は、既存コードの答えの綴りを、宣言した outcome の語彙へ写す。
// 宣言側の語彙は local name の規則上 hyphen を持てないため、既存の "not-satisfied" は
// "not_satisfied" として宣言される。写しは全射であり、既存の語彙の一つ一つに、
// 宣言した語彙が一つ対応する。対応しない綴りは委譲 adapter の契約違反である。
func declaredOutcomeOf(legacyAnswer string) (string, bool) {
	switch legacyAnswer {
	case "satisfied":
		return "satisfied", true
	case "not-satisfied":
		return "not_satisfied", true
	}
	return "", false
}

// delegatingJavaExecutor は、TEIの境界から受けた操作を、既存コード（コンパイル済みの
// legacy Java）への呼出しとして実行する委譲 adapter である。判定の中身は既存のまま
// 残り（設計書 §5.5 の第2手順）、変わるのは呼出しの経路だけである。
//
// 既存の語彙（satisfied / not-satisfied）は、宣言した語彙（satisfied / not_satisfied）
// へ adapter が写す。写しは declaredOutcomeOf であり、全射である。
type delegatingJavaExecutor struct {
	javaPath   string
	classesDir string
}

func (e delegatingJavaExecutor) Execute(_ context.Context, request command.Request) (command.Result, error) {
	quantity, ok := request.Inputs["quantity"]
	if !ok {
		return command.Result{}, exec.Command("false").Run()
	}
	run := exec.Command(e.javaPath, "-cp", e.classesDir, "legacy.Main", quantity)
	var stdout, stderr strings.Builder
	run.Stdout = &stdout
	run.Stderr = &stderr
	if err := run.Run(); err != nil {
		return command.Result{}, err
	}
	lines := strings.Split(strings.TrimRight(stdout.String(), "\r\n"), "\n")
	if len(lines) != 1 {
		return command.Result{}, errLegacyAnswer("expected one answer line for quantity " + quantity + ", got " + strconv.Itoa(len(lines)))
	}
	fields := strings.Fields(lines[0])
	if len(fields) != 2 || fields[0] != quantity {
		return command.Result{}, errLegacyAnswer("malformed answer line " + lines[0])
	}
	name, ok := declaredOutcomeOf(fields[1])
	if !ok {
		return command.Result{}, errLegacyAnswer("the legacy answer " + fields[1] + " has no declared outcome")
	}
	return command.Result{
		Outcome: &semantic.Outcome{Name: core.LocalName(name), Payload: "legacy.order"},
	}, nil
}

// errLegacyAnswer は、委譲 adapter が既存コードの答えを読めなかったことの error である。
// 実行そのものの失敗（java が落ちた）と区別するための、例の中での単純な型である。
type errLegacyAnswer string

func (e errLegacyAnswer) Error() string { return string(e) }

// TestDelegatedCheckAnswersThroughTheTeiBoundary は、設計書 §5.5 の委譲方式を確かめる。
// 呼出しは TEI のコマンド境界（RunPlanThroughCommands）を通り、境界は既存コードへの
// 委譲として実行する。判定の中身は既存のままであり、比較期間の記録（第3手順）は
// 実行記録（internal/runlog）へ書かれ、観測（D0）が読める。
//
// 一致の確認（第4手順の根拠）: 記録された答えが、(1) 直接既存コードを呼んだ答えと、
// (2) 明記された業務規則から独立に計算した期待値の、両方と一致すること。
func TestDelegatedCheckAnswersThroughTheTeiBoundary(t *testing.T) {
	javac, java := findJava(t)

	// 既存 Java ソースは読み取り専用であり、コンパイル出力は一時ディレクトリへ出す。
	orderSrc := javaSource(t, "Order.java")
	checkSrc := javaSource(t, "QuantityCheck.java")
	mainSrc := javaSource(t, "Main.java")
	recordDigest(t, orderSrc)
	recordDigest(t, checkSrc)
	recordDigest(t, mainSrc)
	classes := t.TempDir()
	compile := exec.Command(javac, "-encoding", "UTF-8", "-d", classes, orderSrc, checkSrc, mainSrc)
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("javac failed: %v\n%s", err, out)
	}

	// 直接既存コードを呼んだ答え（比較期間のもう一方の答え）。各行 "<quantity> <answer>"。
	directAnswers := runLegacyMain(t, java, classes, quantities)

	// 例の Workspace を読み、宣言された計画を探す。
	root := filepath.Join(findModuleRoot(t), "examples", "legacy-java-adoption", "tei")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}
	plan, err := execution.FindRunPlan(loaded.World, "legacy.check.plan")
	if err != nil {
		t.Fatalf("the delegation plan is not declared: %v", err)
	}

	// 比較期間の記録は実行記録へ書く（§5.5 の第3手順）。観測が読む同じ形である。
	journalPath := filepath.Join(t.TempDir(), "delegation-runs.jsonl")
	journal := runlog.File{Path: journalPath}

	// 委譲 adapter: 境界から受けた操作を、既存コードへの呼出しとして実行する。
	delegate := delegatingJavaExecutor{javaPath: java, classesDir: classes}
	commands := execution.NewPlanCommands(loaded.World, "legacy_check")
	invoker := command.Invoker{
		World:      loaded.World,
		Executor:   delegate,
		Authorizer: command.ReferenceAuthorizer{},
	}

	for _, quantity := range quantities {
		value := strconv.Itoa(quantity)
		decision, results, err := execution.RunPlanThroughCommands(execution.PlanRunRequest{
			Plan:      plan,
			KeyValues: []string{value},
			Journal:   journal,
			Commands:  commands,
			Invoker:   invoker,
			Values:    map[string]string{"quantity": value},
		})
		if err != nil {
			t.Fatalf("quantity %d: the delegated run failed: %v", quantity, err)
		}
		if decision.Action != runlog.Start {
			t.Fatalf("quantity %d: the run did not start: %+v", quantity, decision)
		}
		if len(results) != 1 || results[0].Status != "resolved" {
			t.Fatalf("quantity %d: the delegated step did not resolve: %+v", quantity, results)
		}
		// 委譲 adapter が既存コードの答えを宣言した語彙へ写したこと。境界が記録した
		// outcome は宣言した語彙であり、既存の綴りは directAnswers と比較する。
		want, _ := declaredOutcomeOf(directAnswers[quantity])
		if results[0].Detail != "outcome "+want {
			t.Fatalf("quantity %d: the recorded outcome is %q, want the declared outcome %q",
				quantity, results[0].Detail, want)
		}
		// 読んだ入力は、型付きで記録されている（#7937 の reads）。
		reads := results[0].Reads
		if len(reads) != 1 || reads[0].Name != "quantity" || reads[0].Value != value || reads[0].Unread {
			t.Fatalf("quantity %d: the recorded read is wrong: %+v", quantity, reads)
		}
		if reads[0].Type != "std.integer" {
			t.Fatalf("quantity %d: the recorded read does not carry the declared type: %+v", quantity, reads)
		}
		// 読み取り専用の検査であり、効果は無い。決定の中身は無く、それは
		// 「決定なし」であり「決定不明」ではない。
		if results[0].Decision != nil {
			t.Fatalf("quantity %d: a read-only check must not carry decision contents: %+v", quantity, results[0].Decision)
		}
	}

	// 観測（D0）が比較期間の記録を読み、一致を返すこと（§5.5 の第4手順の根拠）。
	observation, err := executionobservation.Observe(journalPath)
	if err != nil {
		t.Fatalf("observe: %v", err)
	}
	if !observation.Complete {
		t.Fatal("the observation says the journal was read incompletely")
	}
	if len(observation.Runs) != len(quantities) {
		t.Fatalf("the observation carries %d runs, want %d", len(observation.Runs), len(quantities))
	}
	for _, run := range observation.Runs {
		if run.Status != "completed" {
			t.Fatalf("run %s: the delegated run must complete: %+v", run.RunKey, run)
		}
		if len(run.StepResults) != 1 {
			t.Fatalf("run %s: the run carries %d answers, want 1", run.RunKey, len(run.StepResults))
		}
		// 観測の Outcome は runner の三値（resolved）であり、宣言した語彙は
		// Detail が運ぶ（"outcome <name>"）。両者は別の語彙である（#7333）。
		detail := run.StepResults[0].Detail
		if !strings.HasPrefix(detail, "outcome ") {
			t.Fatalf("run %s: the recorded detail does not carry the declared outcome: %q", run.RunKey, detail)
		}
		answer := strings.TrimPrefix(detail, "outcome ")
		// 記録された答えは、宣言した語彙である。
		if answer != "satisfied" && answer != "not_satisfied" {
			t.Fatalf("run %s: the recorded outcome %q is not in the declared vocabulary", run.RunKey, answer)
		}
		// 一致の確認: 記録された答えを既存の綴りへ戻すと、直接既存コードを呼んだ
		// 答えと一致し、明記された業務規則とも一致する。
		key := run.Key[len(run.Key)-1]
		quantity, err := strconv.Atoi(key)
		if err != nil {
			t.Fatalf("run %s: the run key is not a quantity: %q", run.RunKey, key)
		}
		legacy := directAnswers[quantity]
		mapped, ok := declaredOutcomeOf(legacy)
		if !ok || mapped != answer {
			t.Fatalf("run %s: the recorded outcome %q disagrees with the direct legacy answer %q",
				run.RunKey, answer, legacy)
		}
		if legacy != expectedAnswer(quantity) {
			t.Fatalf("run %s: the delegated answer %q disagrees with the stated rule %q",
				run.RunKey, legacy, expectedAnswer(quantity))
		}
	}
}

// runLegacyMain は、既存コードを直接呼び、数量ごとの答えを返す。委譲経路の答えと
// 比較するための、もう一方の答えである（併存の手順5の繰返し）。
func runLegacyMain(t *testing.T, java, classes string, quantities []int) map[int]string {
	t.Helper()
	args := make([]string, 0, len(quantities)+3)
	args = append(args, "-cp", classes, "legacy.Main")
	for _, quantity := range quantities {
		args = append(args, strconv.Itoa(quantity))
	}
	run := exec.Command(java, args...)
	var stdout, stderr strings.Builder
	run.Stdout = &stdout
	run.Stderr = &stderr
	if err := run.Run(); err != nil {
		t.Fatalf("java run failed: %v\nstdout:\n%s\nstderr:\n%s", err, stdout.String(), stderr.String())
	}
	lines := strings.Split(strings.TrimRight(stdout.String(), "\r\n"), "\n")
	if len(lines) != len(quantities) {
		t.Fatalf("expected %d answer lines, got %d:\n%s", len(quantities), len(lines), stdout.String())
	}
	answers := map[int]string{}
	for i, line := range lines {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			t.Fatalf("malformed line %q", line)
		}
		quantity, err := strconv.Atoi(fields[0])
		if err != nil || quantity != quantities[i] {
			t.Fatalf("line %d: quantity mismatch: got %q, want %d", i+1, fields[0], quantities[i])
		}
		answers[quantity] = fields[1]
	}
	return answers
}
