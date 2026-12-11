// C#側の検収（§5.4）：TeiFailure相当の失敗契約で、業務拒否と技術障害が別の軸で
// 出ること、そして二つの不変条件が効くことを確かめる。Java側の
// TeiFailure.java.tmpl と同じ四軸・同じwire名で比較する。
//
// 実行：dotnet run --project examples/legacy-java-adoption/csharp
// 出力：各caseごとに "case <n>: <expected>=<actual>" を一行ずつ出し、すべての
// caseが期待どおりなら最後に "ALL-CASES-OK" を出す。

using legacy_verify;

var cases = new (string name, TeiFailure failure, bool expectedValid)[]
{
    // 業務拒否は再試行不可能で、効果不明を持たない：正当な形。
    ("business-rejection-valid",
        new TeiFailure("CHECK_REFUSED", "business_rejection", "not_retryable", false, "refused before changing anything"),
        true),
    // 業務拒否に効果不明を持たせるのは不正な形：何も変える前に拒まれたので、
    // 効果の有無は不明ではなく「ない」。
    ("business-rejection-effect-unknown-invalid",
        new TeiFailure("CHECK_REFUSED", "business_rejection", "not_retryable", true, "refused"),
        false),
    // 効果が適用されたかもしれない技術障害は、照会してから（lookup_first）：
    // 盲目的な再試行は書き込みを複製する。
    ("technical-failure-lookup-first-valid",
        new TeiFailure("STORE_LOST", "technical_failure", "lookup_first", true, "commit outcome unknown"),
        true),
    // 効果不明の技術障害に盲目的再試行を許すのは不正な形。
    ("technical-failure-blind-retry-invalid",
        new TeiFailure("STORE_LOST", "technical_failure", "retryable", true, "commit outcome unknown"),
        false),
    // 効果が確定した技術障害（効果は適用されていない）：再試行可能でよい。
    ("technical-failure-no-effect-valid",
        new TeiFailure("VALIDATION_CRASH", "technical_failure", "retryable", false, "failed before any write"),
        true),
};

var allOk = true;
for (var i = 0; i < cases.Length; i++)
{
    var c = cases[i];
    var actual = TeiFailure.IsValid(c.failure);
    Console.WriteLine($"case {i + 1} ({c.name}): expected={c.expectedValid} actual={actual}");
    if (actual != c.expectedValid)
    {
        allOk = false;
    }
}

// wire名がJava側と同じであること（境界の両側が一つの名前の集合で分岐できる）。
var wire = new TeiFailure("CHECK_REFUSED", "business_rejection", "not_retryable", false, "refused").ToJson();
var wireOk = wire.Contains("\"kind\":\"business_rejection\"") &&
             wire.Contains("\"retryable\":\"not_retryable\"") &&
             wire.Contains("\"effectUnknown\":\"false\"");
Console.WriteLine($"wire-names: expected=true actual={wireOk} ({wire})");
if (!wireOk)
{
    allOk = false;
}

Console.WriteLine(allOk ? "ALL-CASES-OK" : "SOME-CASES-FAILED");
return allOk ? 0 : 1;
