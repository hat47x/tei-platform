package legacy;

/**
 * 既存（レガシー）プロジェクトの数量検査。
 * 業務規則: 数量は 0 より大きいこと（quantity must be greater than zero）。
 * 判定語彙は satisfied / not-satisfied / undecided の三値。この規則は undecided を使わない。
 */
public final class QuantityCheck {
    private QuantityCheck() {
    }

    public static String decide(int quantity) {
        if (quantity > 0) {
            return "satisfied";
        }
        return "not-satisfied";
    }
}
