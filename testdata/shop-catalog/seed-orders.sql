-- 注文と明細の Seed。
--
-- 注文501は2明細（P-101×2、P-103×1）。注文502は1明細（P-106×3）。
-- 注文503は明細なし（空の明細を照合できる）。
INSERT INTO public.orders (order_id, ordered_at) VALUES
  (501, '2026-12-01T09:30:00Z'),
  (502, '2026-12-01T10:15:00Z'),
  (503, '2026-12-01T11:00:00Z');

INSERT INTO public.order_lines (order_line_id, order_id, product_code, quantity, unit_price) VALUES
  (9001, 501, 'P-101', 2, 1200),
  (9002, 501, 'P-103', 1, 150),
  (9003, 502, 'P-106', 3, 800);
