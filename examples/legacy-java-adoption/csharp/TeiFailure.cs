// Code generated from the design doc §5.4.1 (EDITOR_IDE_LANGUAGE_SERVICE_AND_LEGACY
// _PROJECT_ADOPTION_2026-12.md): TeiFailure 相当の失敗契約をC#へ写したもの。Java側の
// TeiFailure.java.tmpl と同じ四軸・同じwire名・同じ二つの不変条件を持つ。
//
//   - 業務拒否は再試行不可能で、効果不明を持たない（何も変える前に拒まれたため、
//     結果を照会しても見つかるものが無い）。
//   - 効果が適用されたかもしれない技術障害は、盲目的には再試行不可能である。
//     同じidentityで照会してからにする。書き直すと書き込みが複製され、新しい
//     identityでは記録が複製されるためである。
//
// Java側との違いは継承の有無だけである（§5.4.1）：Javaはcatchの型で区別するため
// 業務拒否と技術障害を別の例外クラスに分け、C#は一つのレコードに四軸を持ち、
// 分岐はswitchで書く。軸の意味はJavaと同じである。

namespace legacy_verify;

public sealed record TeiFailure(
    string Code,
    string Kind,
    string RetryPolicy,
    bool EffectUnknown,
    string Message)
{
    // Java側がtoJson()で {"code","kind","retryable","effectUnknown"} を出すのと
    // 同じwire名である。境界の両側が一つの名前の集合で分岐できる。
    public string ToJson() =>
        "{\"code\":\"" + Code + "\",\"kind\":\"" + Kind +
        "\",\"retryable\":\"" + RetryPolicy + "\",\"effectUnknown\":\"" +
        (EffectUnknown ? "true" : "false") + "\"}";

    // Java側の二つの不変条件を同じ意味で守る:
    //  - 業務拒否は再試行不可能で、効果不明を持たない（何も変える前に拒まれた）
    //  - 効果が適用されたかもしれない技術障害は、盲目的には再試行不可能
    //    （同じidentityで照会してから）
    public static bool IsValid(TeiFailure failure) => failure switch
    {
        { Kind: "business_rejection" } => failure.RetryPolicy == "not_retryable" && !failure.EffectUnknown,
        { Kind: "technical_failure", EffectUnknown: true } => failure.RetryPolicy == "lookup_first",
        _ => true,
    };
}
