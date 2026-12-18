-- 收货地址默认地址唯一约束
--
-- 背景：默认地址只靠应用层事务切换，并发新建/切换时可能出现同一用户多个 is_default=1。
-- 方案：增加生成列 default_user_id（默认地址取 user_id，非默认取 NULL），
--       在该列上建唯一索引；MySQL 唯一索引允许多个 NULL，因此每个用户最多一个默认地址。
--
-- 幂等：可重复执行；如果历史数据存在多个默认地址，先保留 id 最大的一条再建约束。

USE `mall`;

-- ---------------------------------------------------------------- ① 修复历史数据
-- 同一用户存在多个默认地址时，只保留最近的一条（按 id 最大）；其余取消默认。
UPDATE `user_addresses` a
JOIN (
  SELECT `user_id`, MAX(`id`) AS keep_id
  FROM `user_addresses`
  WHERE `is_default` = 1
  GROUP BY `user_id`
  HAVING COUNT(*) > 1
) d ON d.`user_id` = a.`user_id` AND d.`keep_id` <> a.`id`
SET a.`is_default` = 0
WHERE a.`is_default` = 1;

-- ---------------------------------------------------------------- ② 生成列
SET @col := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'user_addresses'
    AND COLUMN_NAME = 'default_user_id');

SET @ddl := IF(@col = 0,
  'ALTER TABLE `user_addresses` ADD COLUMN `default_user_id` BIGINT UNSIGNED GENERATED ALWAYS AS (CASE WHEN `is_default` = 1 THEN `user_id` ELSE NULL END) STORED COMMENT ''默认地址归属用户，用于唯一约束'' AFTER `is_default`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- ---------------------------------------------------------------- ③ 唯一索引
SET @idx := (SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'user_addresses'
    AND INDEX_NAME = 'uk_user_default_active');

SET @ddl2 := IF(@idx = 0,
  'ALTER TABLE `user_addresses` ADD UNIQUE KEY `uk_user_default_active` (`default_user_id`)',
  'SELECT 1');

PREPARE stmt2 FROM @ddl2;
EXECUTE stmt2;
DEALLOCATE PREPARE stmt2;
