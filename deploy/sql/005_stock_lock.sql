-- 库存锁定：products 增加 locked_stock，并回填存量待支付订单的占用
-- 幂等：可重复执行（MySQL 8.0 的 ADD COLUMN 不支持 IF NOT EXISTS，用 information_schema 判断）

USE `mall`;

-- ---------------------------------------------------------------- ① 加列
SET @exists := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'products'
    AND COLUMN_NAME = 'locked_stock');

SET @ddl := IF(@exists = 0,
  'ALTER TABLE `products` ADD COLUMN `locked_stock` INT NOT NULL DEFAULT 0 COMMENT ''已锁定库存（待支付订单占用）'' AFTER `stock`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- ---------------------------------------------------------------- ② 回填存量
-- 历史订单下单时已经扣过 stock，但没有记录 locked_stock。
-- 这里把「待支付订单占用的数量」补记为锁定，保证这些订单还能正常支付/取消。
UPDATE `products` p
LEFT JOIN (
  SELECT oi.`product_id`, SUM(oi.`quantity`) AS qty
  FROM `order_items` oi
  JOIN `orders` o ON o.`id` = oi.`order_id`
  WHERE o.`status` = 0
  GROUP BY oi.`product_id`
) t ON t.`product_id` = p.`id`
SET p.`locked_stock` = IFNULL(t.qty, 0);

-- ---------------------------------------------------------------- ③ 超时扫描索引
-- 待支付订单按 created_at 扫描，user 维度索引不适合，这里补一个 status 维度索引。
SET @idx := (SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'orders'
    AND INDEX_NAME = 'idx_status_created');

SET @ddl2 := IF(@idx = 0,
  'ALTER TABLE `orders` ADD INDEX `idx_status_created` (`status`, `created_at`)',
  'SELECT 1');

PREPARE stmt2 FROM @ddl2;
EXECUTE stmt2;
DEALLOCATE PREPARE stmt2;
