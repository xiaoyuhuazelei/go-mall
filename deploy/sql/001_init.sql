-- 容器首次启动（数据卷为空）时自动执行
CREATE DATABASE IF NOT EXISTS `mall`
  DEFAULT CHARACTER SET utf8mb4
  COLLATE utf8mb4_unicode_ci;

USE `mall`;

CREATE TABLE IF NOT EXISTS `users` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `username`   VARCHAR(32)     NOT NULL                COMMENT '用户名',
  `password`   VARCHAR(100)    NOT NULL                COMMENT 'bcrypt 密文',
  `nickname`   VARCHAR(32)     NOT NULL DEFAULT ''     COMMENT '昵称',
  `email`      VARCHAR(64)              DEFAULT NULL   COMMENT '邮箱',
  `status`     TINYINT         NOT NULL DEFAULT 1      COMMENT '1 正常 0 禁用',
  `role`       TINYINT         NOT NULL DEFAULT 0      COMMENT '0 普通用户 1 管理员',
  `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` DATETIME                 DEFAULT NULL   COMMENT '软删除时间',
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_username` (`username`),
  UNIQUE KEY `uk_email` (`email`),
  KEY `idx_deleted_at` (`deleted_at`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4
  COLLATE = utf8mb4_unicode_ci
  COMMENT = '用户表';
