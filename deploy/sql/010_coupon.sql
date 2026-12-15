-- 优惠券：模板表 + 用户领取表，并为 orders 增加优惠字段
-- 幂等：可重复执行（MySQL 8.0 不支持 ADD COLUMN IF NOT EXISTS，用 information_schema 判断）
--
-- 口径：
--   * coupons.status 只控制「是否还能领取」；已领取的券在有效期内仍可使用；
--   * user_coupons 唯一键 (user_id, coupon_id) 保证每人每券只能领一次；
--   * orders.total_amount 仍是实付金额，支付回调只核对它；original_amount/discount_amount 用于展示。

USE `mall`;

-- ---------------------------------------------------------------- ① 优惠券模板
CREATE TABLE IF NOT EXISTS `coupons` (
  `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `title`            VARCHAR(64)     NOT NULL                COMMENT '券名称',
  `amount`           BIGINT UNSIGNED NOT NULL                COMMENT '优惠金额，单位：分',
  `min_order_amount` BIGINT UNSIGNED NOT NULL                COMMENT '使用门槛，单位：分',
  `total_stock`      INT UNSIGNED    NOT NULL                COMMENT '发放总量',
  `issued_count`     INT UNSIGNED    NOT NULL DEFAULT 0      COMMENT '已领取数量',
  `start_at`         DATETIME        NOT NULL                COMMENT '领取/使用开始时间',
  `end_at`           DATETIME        NOT NULL                COMMENT '领取/使用结束时间',
  `status`           TINYINT         NOT NULL DEFAULT 1      COMMENT '1 发放中 0 停发',
  `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_claim_window` (`status`, `start_at`, `end_at`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '优惠券模板';

-- ---------------------------------------------------------------- ② 用户持有的券
CREATE TABLE IF NOT EXISTS `user_coupons` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `user_id`    BIGINT UNSIGNED NOT NULL                COMMENT '领取用户',
  `coupon_id`  BIGINT UNSIGNED NOT NULL                COMMENT '优惠券模板',
  `status`     TINYINT         NOT NULL DEFAULT 0      COMMENT '0 未使用 1 已使用',
  `order_id`   BIGINT UNSIGNED          DEFAULT NULL   COMMENT '当前占用该券的订单',
  `claimed_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `used_at`    DATETIME                 DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_coupon` (`user_id`, `coupon_id`),
  KEY `idx_user_status` (`user_id`, `status`),
  KEY `idx_coupon` (`coupon_id`),
  KEY `idx_order` (`order_id`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '用户优惠券';

-- ---------------------------------------------------------------- ③ orders 增加优惠字段
SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'orders'
    AND COLUMN_NAME = 'original_amount');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `orders` ADD COLUMN `original_amount` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT ''优惠前金额，单位：分'' AFTER `total_amount`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'orders'
    AND COLUMN_NAME = 'discount_amount');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `orders` ADD COLUMN `discount_amount` BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT ''优惠金额，单位：分'' AFTER `original_amount`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'orders'
    AND COLUMN_NAME = 'user_coupon_id');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `orders` ADD COLUMN `user_coupon_id` BIGINT UNSIGNED DEFAULT NULL COMMENT ''使用的用户优惠券'' AFTER `discount_amount`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'orders'
    AND COLUMN_NAME = 'coupon_title');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `orders` ADD COLUMN `coupon_title` VARCHAR(64) NOT NULL DEFAULT '''' COMMENT ''优惠券名称快照'' AFTER `user_coupon_id`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- ---------------------------------------------------------------- ④ 旧订单回填
-- 老订单没有优惠：原价 = 实付，优惠 = 0。重复执行对该条件不匹配的新订单无影响。
UPDATE `orders`
SET `original_amount` = `total_amount`
WHERE `original_amount` = 0
  AND `discount_amount` = 0
  AND `total_amount` > 0;
