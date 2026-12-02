package legacy;

/** 既存（レガシー）プロジェクトの受注クラス。TEI側からは手で書き写す対象。 */
public class Order {
    private final String orderId;
    private final int quantity;
    private final long unitPrice; // minor units

    public Order(String orderId, int quantity, long unitPrice) {
        this.orderId = orderId;
        this.quantity = quantity;
        this.unitPrice = unitPrice;
    }

    public String getOrderId() {
        return orderId;
    }

    public int getQuantity() {
        return quantity;
    }

    public long getUnitPrice() {
        return unitPrice;
    }
}
