package legacy;

/**
 * コマンドライン引数の各数量に対し "<quantity> <answer>" を一行ずつ出す。
 * 数値でない引数があれば stderr に出して終了コード 2。
 */
public final class Main {
    private Main() {
    }

    public static void main(String[] args) {
        for (String arg : args) {
            int quantity;
            try {
                quantity = Integer.parseInt(arg);
            } catch (NumberFormatException e) {
                System.err.println("not a number: " + arg);
                System.exit(2);
                return;
            }
            System.out.println(quantity + " " + QuantityCheck.decide(quantity));
        }
    }
}
