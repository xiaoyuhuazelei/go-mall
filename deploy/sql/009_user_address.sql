-- 用户收货地址：下单时作为快照写入 orders.receiver_*，删除地址不影响历史订单。
USE `mall`;

CREATE TABLE IF NOT EXISTS `user_addresses` (
  `id`             BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `user_id`        BIGINT UNSIGNED NOT NULL                COMMENT '所属用户',
  `receiver_name`  VARCHAR(32)     NOT NULL                COMMENT '收货人',
  `receiver_phone` VARCHAR(20)     NOT NULL                COMMENT '联系电话',
  `province`       VARCHAR(32)     NOT NULL DEFAULT ''     COMMENT '省',
  `city`           VARCHAR(32)     NOT NULL DEFAULT ''     COMMENT '市',
  `district`       VARCHAR(32)     NOT NULL DEFAULT ''     COMMENT '区/县',
  `detail`         VARCHAR(200)    NOT NULL                COMMENT '详细地址',
  `is_default`     TINYINT(1)      NOT NULL DEFAULT 0      COMMENT '是否默认 1 是 0 否',
  `created_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at`     DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP ON UPDATE CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  KEY `idx_user_id` (`user_id`),
  KEY `idx_user_default` (`user_id`, `is_default`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '用户收货地址';
