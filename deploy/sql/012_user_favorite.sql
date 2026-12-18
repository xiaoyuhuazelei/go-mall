-- 用户收藏：一个用户对同一个商品最多一条记录；取消收藏直接删除记录。
-- 唯一键兜底并发重复收藏；收藏列表读取当前商品信息，不保存商品快照。
USE `mall`;

CREATE TABLE IF NOT EXISTS `user_favorites` (
  `id`         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT COMMENT '主键',
  `user_id`    BIGINT UNSIGNED NOT NULL                COMMENT '收藏用户',
  `product_id` BIGINT UNSIGNED NOT NULL                COMMENT '收藏商品',
  `created_at` DATETIME        NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_product` (`user_id`, `product_id`),
  KEY `idx_product` (`product_id`)
) ENGINE = InnoDB DEFAULT CHARSET = utf8mb4 COLLATE = utf8mb4_unicode_ci COMMENT = '用户商品收藏';
