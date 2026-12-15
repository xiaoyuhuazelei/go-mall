-- 管理后台演示管理员（仅用于本地联调 / 作品展示）
-- 用户名：admin
-- 密码：Admin@123456
--
-- 安全提示：生产环境请删除本文件，或首次登录后立即修改密码。
-- 已存在同名用户时只确保其角色/状态，不覆盖密码，避免重复导入重置线上密码。

USE `mall`;

INSERT INTO `users` (`username`, `password`, `nickname`, `status`, `role`)
VALUES ('admin', '$2a$10$x45SK7JLl.m32/bQHpSlAORX9GqvjxHkqgKuxcePB/fS/IrF/KvSW', '平台管理员', 1, 1)
ON DUPLICATE KEY UPDATE
  `role` = 1,
  `status` = 1,
  `deleted_at` = NULL;
