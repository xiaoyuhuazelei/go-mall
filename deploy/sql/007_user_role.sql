-- 用户角色：users 增加 role 字段（0 普通用户，1 管理员）
-- 幂等：可重复执行（MySQL 8.0 不支持 ADD COLUMN IF NOT EXISTS，用 information_schema 判断）
--
-- 说明：
-- 1. 注册接口永远只产生普通用户（role=0），不存在「注册成管理员」的路径；
-- 2. 第一个管理员由运维手动授予：
--      UPDATE users SET role = 1 WHERE username = 'admin';
-- 3. 角色不放进 JWT：RequireAdmin 每次查库确认，降权/禁用立即生效。

USE `mall`;

SET @exists := (SELECT COUNT(*) FROM information_schema.COLUMNS
  WHERE TABLE_SCHEMA = DATABASE()
    AND TABLE_NAME = 'users'
    AND COLUMN_NAME = 'role');

SET @ddl := IF(@exists = 0,
  'ALTER TABLE `users` ADD COLUMN `role` TINYINT NOT NULL DEFAULT 0 COMMENT ''0 普通用户 1 管理员'' AFTER `status`',
  'SELECT 1');

PREPARE stmt FROM @ddl;
EXECUTE stmt;
DEALLOCATE PREPARE stmt;
