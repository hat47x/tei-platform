-- 在庫台帳の独立 Seed。値は受入の期待（testdata/stock-ledger/expected.json）
-- と一対一に手で決めた。製品の出力から書き写さない。
INSERT INTO public.stock_warehouses (warehouse_id, warehouse_code, warehouse_name) VALUES
  (1, 'WH-TOKYO', '東京倉庫'),
  (2, 'WH-OSAKA', '大阪倉庫');

INSERT INTO public.stock_items (stock_item_id, sku, on_hand, reserved, warehouse_id) VALUES
  (11, 'SKU-A', 120,  20, 1),
  (12, 'SKU-B',   0,   0, 1),
  (13, 'SKU-C', -15,   0, 1),
  (21, 'SKU-A',  40,  10, 2),
  (22, 'SKU-D',  75,   0, 2);

INSERT INTO public.stock_movements (movement_id, warehouse_id, sku, quantity, direction, moved_on, counted_on) VALUES
  (101, 1, 'SKU-A', 30, 'in',   DATE '2026-11-01', DATE '2026-11-30'),
  (102, 1, 'SKU-B',  0, 'in',   DATE '2026-11-05', DATE '2026-11-30'),
  (103, 1, 'SKU-C', 12, 'out',  DATE '2026-12-01', DATE '2026-11-30'),
  (104, 1, 'SKU-A', 15, 'in',   DATE '2026-11-30', DATE '2026-11-30'),
  (105, 2, 'SKU-D',  5, 'in',   DATE '2026-11-10', NULL);

INSERT INTO public.stock_counts (stock_count_id, warehouse_id, sku, counted_quantity, counted_on) VALUES
  (201, 1, 'SKU-A', 135, DATE '2026-11-30'),
  (202, 1, 'SKU-B',   0, DATE '2026-11-30'),
  (203, 2, 'SKU-D',  75, DATE '2026-11-30'),
  (204, 1, 'SKU-A',  -3, DATE '2026-11-30');
