-- 商品分类与商品表
USE `mall`;

CREATE TABLE IF NOT EXISTS `categories` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `parent_id`  BIGINT UNSIGNED NOT NULL DEFAULT 0  COMMENT '0 表示顶级分类',
  `name`       VARCHAR(32)     NOT NULL            COMMENT '分类名',
  `sort`       INT             NOT NULL DEFAULT 0  COMMENT '排序，越小越靠前',
  `status`     TINYINT         NOT NULL DEFAULT 1  COMMENT '1 启用 0 停用',
  `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at` DATETIME                 DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_parent_id` (`parent_id`),
  KEY `idx_deleted_at` (`deleted_at`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '商品分类';

CREATE TABLE IF NOT EXISTS `products` (
  `id`          BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `category_id` BIGINT UNSIGNED NOT NULL                COMMENT '分类 ID',
  `name`        VARCHAR(64)     NOT NULL                COMMENT '商品名',
  `description` VARCHAR(500)    NOT NULL DEFAULT ''     COMMENT '描述',
  `price`       BIGINT UNSIGNED NOT NULL DEFAULT 0      COMMENT '单价，单位：分',
  `stock`       INT             NOT NULL DEFAULT 0      COMMENT '可售库存',
  `locked_stock` INT            NOT NULL DEFAULT 0      COMMENT '已锁定库存（待支付订单占用）',
  `sales`       INT             NOT NULL DEFAULT 0      COMMENT '销量（支付成功才累加）',
  `cover_url`   VARCHAR(255)    NOT NULL DEFAULT ''     COMMENT '封面图',
  `status`      TINYINT         NOT NULL DEFAULT 0      COMMENT '1 上架 0 下架',
  `created_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`  DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  `deleted_at`  DATETIME                 DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_category_id` (`category_id`),
  KEY `idx_status` (`status`),
  KEY `idx_deleted_at` (`deleted_at`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '商品';
