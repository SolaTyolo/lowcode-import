-- 示例：订单 + 商品表，用于配合「订单商品列表」类 Excel 导入
CREATE TABLE IF NOT EXISTS orders (
  id         SERIAL PRIMARY KEY,
  order_no   TEXT,
  amount     NUMERIC(12,2),
  created_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS products (
  id     SERIAL PRIMARY KEY,
  sku    TEXT UNIQUE,
  name   TEXT,
  price  NUMERIC(12,2)
);

-- 若 Excel 中是一张「订单商品明细」表，可配置为：
-- 表1 -> orders: 订单号、金额 等列
-- 表2 -> products: sku、name、price 等列
