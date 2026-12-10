package adoption

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"tei/internal/core"
	"tei/internal/ir"
	"tei/internal/semantic"
	"tei/internal/workspace"
)

// generatedClassName は、生成ターゲットのクラス名である。生成物は DO NOT EDIT であり、
// 生成器が所有する（§5.6 の第3手順）。
const generatedClassName = "GeneratedQuantityCheck"

// findDeclaredValidation は、Workspaceが宣言する検査を探す。TEIの宣言こそが意味の
// 正本であり、既存コードからは生成しない（§5.6 の第1手順）。
func findDeclaredValidation(t *testing.T, world ir.World, id core.CanonicalID) semantic.Validation {
	t.Helper()
	for _, ns := range world.Semantics {
		for _, validation := range ns.Validations {
			if validation.ID == id {
				return validation
			}
		}
	}
	t.Fatalf("the validation %s is not declared in the workspace", id)
	return semantic.Validation{}
}

// attributeTypeOf は、宣言された属性の型を探す。
func attributeTypeOf(t *testing.T, world ir.World, attributeID core.CanonicalID) core.CanonicalID {
	t.Helper()
	for _, ns := range world.Semantics {
		for _, data := range ns.Data {
			for _, attribute := range data.Attributes {
				if attribute.ID == attributeID {
					return attribute.TypeRef
				}
			}
		}
	}
	t.Fatalf("the attribute %s is not declared in the workspace", attributeID)
	return ""
}

// generateQuantityCheck は、宣言された検査からJavaのターゲットを生成する。
//
// 生成器が解釈するのはTEIの宣言だけである：検査の種別（positive）と、属性の型
// （std.integer）。既存コードは読まない。positive over std.integer の意味は
// 「0より大きい」であり、生成器はそれをJavaの比較へ写す。種別や型が生成器の
// 宣言した範囲外なら、生成は拒否される（黙って別の意味を生成しないため）。
func generateQuantityCheck(t *testing.T, world ir.World) string {
	t.Helper()
	validation := findDeclaredValidation(t, world, "legacy.order.quantity_positive")
	if validation.Kind != semantic.ValidationPositive {
		t.Fatalf("the declared rule kind is %q; this generator only generates positive rules", validation.Kind)
	}
	attributeType := attributeTypeOf(t, world, validation.Attribute)
	if attributeType != "std.integer" {
		t.Fatalf("the attribute type is %q; this generator only generates std.integer checks", attributeType)
	}
	// The generated file is DO NOT EDIT and owned by the generator (§5.6 step
	// 3). A person edits the TEI meaning and regenerates, never this file.
	return "package legacy;\n\n" +
		"// Code generated from the declared validation " + string(validation.ID) + " (TEI).\n" +
		"// DO NOT EDIT: edit the TEI Source and regenerate. The generator owns this file.\n" +
		"public final class " + generatedClassName + " {\n" +
		"    private " + generatedClassName + "() {\n" +
		"    }\n\n" +
		"    // positive over std.integer: the declared meaning of this rule.\n" +
		"    public static String decide(long quantity) {\n" +
		"        if (quantity > 0) {\n" +
		"            return \"satisfied\";\n" +
		"        }\n" +
		"        return \"not-satisfied\";\n" +
		"    }\n\n" +
		"    public static void main(String[] args) {\n" +
		"        System.out.println(decide(Long.parseLong(args[0])));\n" +
		"    }\n" +
		"}\n"
}

// TestGeneratedTargetAgreesWithStatedRuleAndLegacy は、設計書 §5.6 の生成方式を
// 確かめる。TEIの宣言からJavaターゲットを生成し、既存の検査と同じfixtureで一致を
// 確かめる：生成ターゲットの答えが、(1) 明記された業務規則と、(2) 直接既存コードを
// 呼んだ答えの、両方と一致する。一致が続いたことが、置き換えの根拠である
// （委譲の比較期間の継続、§5.6 の第4手順）。
func TestGeneratedTargetAgreesWithStatedRuleAndLegacy(t *testing.T) {
	javac, java := findJava(t)

	// 例のWorkspaceを読み、宣言を取る。
	root := filepath.Join(findModuleRoot(t), "examples", "legacy-java-adoption", "tei")
	loaded, err := workspace.Load(root)
	if err != nil {
		t.Fatalf("load workspace: %v", err)
	}

	// 生成：宣言からJavaターゲットのソースを作る。生成物は一時ディレクトリへ出し、
	// リポジトリは書かない（§5.6 の第3手順）。
	generated := generateQuantityCheck(t, loaded.World)
	generatedDir := t.TempDir()
	generatedPath := filepath.Join(generatedDir, "legacy", generatedClassName+".java")
	if err := os.MkdirAll(filepath.Dir(generatedPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(generatedPath, []byte(generated), 0o644); err != nil {
		t.Fatal(err)
	}

	// 既存ソースは読み取り専用であり、コンパイルは一時ディレクトリへ出す。生成物と
	// 既存ソースを同じクラスパスでコンパイルする。
	orderSrc := javaSource(t, "Order.java")
	checkSrc := javaSource(t, "QuantityCheck.java")
	mainSrc := javaSource(t, "Main.java")
	classes := t.TempDir()
	compile := exec.Command(javac, "-encoding", "UTF-8", "-d", classes,
		orderSrc, checkSrc, mainSrc, generatedPath)
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("javac failed: %v\n%s", err, out)
	}

	// 生成ターゲットを、既存の検査と同じfixtureで動かす。 Main.java は既存の
	// QuantityCheck を呼ぶので、生成ターゲットは直接 reflective に呼ぶ。
	answers := map[int]string{}
	for _, quantity := range quantities {
		run := exec.Command(java, "-cp", classes,
			"legacy."+generatedClassName, strconv.Itoa(quantity))
		var stdout, stderr strings.Builder
		run.Stdout = &stdout
		run.Stderr = &stderr
		if err := run.Run(); err != nil {
			t.Fatalf("quantity %d: the generated target failed: %v\nstdout:\n%s\nstderr:\n%s\ngenerated source:\n%s",
				quantity, err, stdout.String(), stderr.String(), generated)
		}
		answer := strings.TrimSpace(stdout.String())
		if answer != expectedAnswer(quantity) {
			t.Fatalf("quantity %d: the generated target answered %q, the stated rule expects %q",
				quantity, answer, expectedAnswer(quantity))
		}
		answers[quantity] = answer
	}

	// 比較期間の継続（§5.6 の第4手順）: 生成ターゲットの答えが、直接既存コードを
	// 呼んだ答えとも一致する。一致しなければ生成は取り消し、委譲へ戻す。
	directAnswers := runLegacyMain(t, java, classes, quantities)
	for _, quantity := range quantities {
		if answers[quantity] != directAnswers[quantity] {
			t.Fatalf("quantity %d: the generated target answered %q, the legacy code answered %q; "+
				"the generation must be withdrawn and the delegation restored",
				quantity, answers[quantity], directAnswers[quantity])
		}
	}
}
