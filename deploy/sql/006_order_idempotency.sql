-- 下单幂等键：orders 增加 idempotency_key + 唯一索引 (user_id, idempotency_key)
-- 幂等：可重复执行（MySQL 8.0 不支持 ADD COLUMN IF NOT EXISTS，用 information_schema 判断）
--
-- 为什么加唯一索引而不是只靠 Redis：
-- Redis 只是快速去重，宕机/过期/被清库时它是不可信的；唯一索引是最后一道闸，
-- 保证同一用户 + 同一 key 在数据库层面也只可能有一笔订单。

USE `mall`;

-- ---------------------------------------------------------------- ① 加列
SET @exists := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'orders'
    AND COLUMN_NAME = 'idempotency_key');

SET @ddl := IF(@exists = 0,
  'ALTER TABLE `orders` ADD COLUMN `idempotency_key` VARCHAR(64) DEFAULT NULL COMMENT ''客户端幂等键，同一用户内唯一'' AFTER `user_id`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;

-- ---------------------------------------------------------------- ② 唯一索引
-- 历史上没带幂等键的订单该列为 NULL；MySQL 唯一索引允许多个 NULL，不会互相冲突。
SET @idx := (SELECT COUNT(*) FROM information_schema.STATISTICS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'orders'
    AND INDEX_NAME = 'uk_user_idem');

SET @ddl2 := IF(@idx = 0,
  'ALTER TABLE `orders` ADD UNIQUE KEY `uk_user_idem` (`user_id`, `idempotency_key`)',
  'SELECT 1');

PREPARE stmt2 FROM @ddl2;
EXECUTE stmt2;
DEALLOCATE PREPARE stmt2;
