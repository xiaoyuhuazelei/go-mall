-- 购物车、订单、订单明细
USE `mall`;

CREATE TABLE IF NOT EXISTS `cart_items` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `user_id`    BIGINT UNSIGNED NOT NULL                COMMENT '用户 ID',
  `product_id` BIGINT UNSIGNED NOT NULL                COMMENT '商品 ID',
  `quantity`   INT             NOT NULL DEFAULT 1      COMMENT '数量',
  `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_product` (`user_id`, `product_id`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '购物车';

CREATE TABLE IF NOT EXISTS `orders` (
  `id`               BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `order_no`         VARCHAR(32)     NOT NULL                COMMENT '订单号',
  `user_id`          BIGINT UNSIGNED NOT NULL                COMMENT '下单用户',
  `idempotency_key`  VARCHAR(64)              DEFAULT NULL   COMMENT '客户端幂等键，同一用户内唯一',
  `total_amount`     BIGINT UNSIGNED NOT NULL DEFAULT 0      COMMENT '总金额，单位：分',
  `status`           TINYINT         NOT NULL DEFAULT 0      COMMENT '0 待支付 1 已支付 2 已取消 3 已发货 4 已完成',
  `receiver_name`    VARCHAR(32)     NOT NULL                COMMENT '收货人',
  `receiver_phone`   VARCHAR(20)     NOT NULL                COMMENT '联系电话',
  `receiver_address` VARCHAR(200)    NOT NULL                COMMENT '收货地址',
  `remark`           VARCHAR(200)    NOT NULL DEFAULT ''     COMMENT '备注',
  `paid_at`          DATETIME                 DEFAULT NULL   COMMENT '支付时间',
  `created_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`       DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_order_no` (`order_no`),
  UNIQUE KEY `uk_user_idem` (`user_id`, `idempotency_key`),
  KEY `idx_user_status_created` (`user_id`, `status`, `created_at`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '订单';

CREATE TABLE IF NOT EXISTS `order_items` (
  `id`           BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `order_id`     BIGINT UNSIGNED NOT NULL                COMMENT '订单 ID',
  `product_id`   BIGINT UNSIGNED NOT NULL                COMMENT '商品 ID',
  `product_name` VARCHAR(64)     NOT NULL                COMMENT '下单时的商品名快照',
  `price`        BIGINT UNSIGNED NOT NULL                COMMENT '下单时单价，单位：分',
  `quantity`     INT             NOT NULL                COMMENT '数量',
  `amount`       BIGINT UNSIGNED NOT NULL                COMMENT '金额 = price * quantity',
  `created_at`   DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_order_id` (`order_id`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '订单明细';
