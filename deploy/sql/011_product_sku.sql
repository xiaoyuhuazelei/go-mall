-- 商品 SKU：规格、独立库存与订单快照
-- 幂等：可重复执行（MySQL 8.0 不支持 ADD COLUMN IF NOT EXISTS，用 information_schema 判断）
--
-- 口径：
--   * products.price/stock/locked_stock/sales 保留为 SKU 聚合值，列表、筛选、旧客户端继续使用；
--   * product_skus 是新的库存与价格权威，sku_code/spec 在同一个商品内唯一；
--   * SKU 只启停、不物理删除；status=0 只阻止新的加购和下单，历史订单仍可支付/取消；
--   * cart_items.sku_id 与 order_items.sku_id 均保留，旧数据回填到该商品的默认 SKU。

USE `mall`;

-- ---------------------------------------------------------------- ① SKU 表
CREATE TABLE IF NOT EXISTS `product_skus` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `product_id`   BIGINT UNSIGNED NOT NULL                COMMENT '商品 ID',
  `sku_code`     VARCHAR(64)     NOT NULL                COMMENT '规格编码，商品内唯一',
  `spec`         VARCHAR(100)    NOT NULL                COMMENT '规格文本，如 颜色:黑;尺码:XL',
  `price`        BIGINT UNSIGNED NOT NULL DEFAULT 0      COMMENT '售价，单位：分',
  `stock`        INT             NOT NULL DEFAULT 0      COMMENT '可售库存',
  `locked_stock` INT             NOT NULL DEFAULT 0      COMMENT '待支付订单占用库存',
  `sales`        INT             NOT NULL DEFAULT 0      COMMENT '累计销量',
  `status`       TINYINT         NOT NULL DEFAULT 1      COMMENT '1 启用 0 停用',
  `is_default`   TINYINT         NOT NULL DEFAULT 0      COMMENT '1 默认 SKU；每个商品至多一个',
  `created_at`   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_product_sku_code` (`product_id`, `sku_code`),
  UNIQUE KEY `uk_product_sku_spec` (`product_id`, `spec`),
  KEY `idx_product_status` (`product_id`, `status`),
  KEY `idx_product_default` (`product_id`, `is_default`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '商品 SKU';

-- ---------------------------------------------------------------- ② 旧商品补默认 SKU
-- 默认 SKU 沿用商品原来的价格、库存、锁定库存和销量，迁移后聚合值不变。
INSERT INTO `product_skus`
  (`product_id`, `sku_code`, `spec`, `price`, `stock`, `locked_stock`, `sales`, `status`, `is_default`)
SELECT p.`id`, 'DEFAULT', '默认', p.`price`, p.`stock`, p.`locked_stock`, p.`sales`, 1, 1
FROM `products` p
WHERE NOT EXISTS (
  SELECT 1 FROM `product_skus` s WHERE s.`product_id` = p.`id`
);

-- ---------------------------------------------------------------- ③ cart_items 增加 sku_id
SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'cart_items'
    AND COLUMN_NAME = 'sku_id');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `cart_items` ADD COLUMN `sku_id` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT ''SKU ID'' AFTER `product_id`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- 旧购物车项指向该商品当前启用的默认 SKU（迁移时为每个旧商品补的 DEFAULT SKU）。
UPDATE `cart_items` c
JOIN `product_skus` s ON s.`product_id` = c.`product_id`
  AND s.`is_default` = 1
  AND s.`status` = 1
SET c.`sku_id` = s.`id`
WHERE c.`sku_id` = 0;

-- 连一个启用默认 SKU 都找不到的购物车项无法换算成 SKU，直接清理，避免下单时反复报错。
DELETE FROM `cart_items` WHERE `sku_id` = 0;

-- 唯一键从 (user_id, product_id) 切换为 (user_id, sku_id)。
SET @idx := (SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'cart_items'
    AND INDEX_NAME = 'uk_user_product');

SET @ddl := IF(@idx > 0,
  'ALTER TABLE `cart_items` DROP INDEX `uk_user_product`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @idx := (SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'cart_items'
    AND INDEX_NAME = 'uk_user_sku');

SET @ddl := IF(@idx = 0,
  'ALTER TABLE `cart_items` ADD UNIQUE KEY `uk_user_sku` (`user_id`, `sku_id`)',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- ---------------------------------------------------------------- ④ order_items 增加 SKU 快照
SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'order_items'
    AND COLUMN_NAME = 'sku_id');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `order_items` ADD COLUMN `sku_id` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT ''下单 SKU ID'' AFTER `product_id`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'order_items'
    AND COLUMN_NAME = 'sku_code');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `order_items` ADD COLUMN `sku_code` VARCHAR(64) NOT NULL DEFAULT '''' COMMENT ''SKU 编码快照'' AFTER `sku_id`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'order_items'
    AND COLUMN_NAME = 'sku_spec');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `order_items` ADD COLUMN `sku_spec` VARCHAR(100) NOT NULL DEFAULT '''' COMMENT ''SKU 规格快照'' AFTER `sku_code`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- 旧订单明细回填到当前默认 SKU，并保留编码/规格快照。
UPDATE `order_items` oi
JOIN `product_skus` s ON s.`product_id` = oi.`product_id`
  AND s.`is_default` = 1
  AND s.`status` = 1
SET oi.`sku_id` = s.`id`,
    oi.`sku_code` = s.`sku_code`,
    oi.`sku_spec` = s.`spec`
WHERE oi.`sku_id` = 0;

-- ---------------------------------------------------------------- ⑤ 用 SKU 重算商品聚合字段
-- 商品价格沿用「最低启用 SKU 价」，库存只汇总启用 SKU，锁定库存/销量汇总全部 SKU。
UPDATE `products` p
LEFT JOIN (
  SELECT
    s.`product_id`,
    COALESCE(MIN(CASE WHEN s.`status` = 1 THEN s.`price` END), 0) AS `min_price`,
    COALESCE(SUM(CASE WHEN s.`status` = 1 THEN s.`stock` ELSE 0 END), 0) AS `stock`,
    COALESCE(SUM(s.`locked_stock`), 0) AS `locked_stock`,
    COALESCE(SUM(s.`sales`), 0) AS `sales`
  FROM `product_skus` s
  GROUP BY s.`product_id`
) a ON a.`product_id` = p.`id`
SET
  p.`price` = COALESCE(a.`min_price`, 0),
  p.`stock` = COALESCE(a.`stock`, 0),
  p.`locked_stock` = COALESCE(a.`locked_stock`, 0),
  p.`sales` = COALESCE(a.`sales`, 0);
