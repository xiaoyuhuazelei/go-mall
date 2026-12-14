-- 演示 / 测试用种子数据（幂等，可重复导入）
-- 注意：会按固定 ID 覆盖 id=1~12 的商品和 id=1~4 的分类（包括把软删除的记录恢复）

-- 显式声明连接字符集：避免客户端默认 latin1 时中文被二次编码
SET NAMES utf8mb4;

USE `mall`;

-- ---------------------------------------------------------------- 分类
INSERT INTO `categories` (`id`, `parent_id`, `name`, `sort`, `status`)
VALUES
  (1, 0, '手机数码', 1, 1),
  (2, 0, '电脑办公', 2, 1),
  (3, 0, '家用电器', 3, 1),
  (4, 0, '图书音像', 4, 1)
ON DUPLICATE KEY UPDATE
  `parent_id` = VALUES(`parent_id`),
  `name`      = VALUES(`name`),
  `sort`      = VALUES(`sort`),
  `status`    = VALUES(`status`),
  `deleted_at` = NULL;

-- ---------------------------------------------------------------- 商品
-- price 单位：分（5999.00 元 => 599900）
INSERT INTO `products`
  (`id`, `category_id`, `name`, `description`, `price`, `stock`, `sales`, `cover_url`, `status`)
VALUES
  (1,  1, 'iPhone 15 128G',        'A16 芯片，4800 万像素主摄',        599900, 100, 0, '', 1),
  (2,  1, '小米 14',               '骁龙 8 Gen3，徕卡光学',            399900, 200, 0, '', 1),
  (3,  1, '华为 Mate 60 Pro',      '卫星通话，昆仑玻璃',               699900,  50, 0, '', 1),
  (4,  2, 'MacBook Air M3',        '13 英寸，8G + 256G',               899900,  30, 0, '', 1),
  (5,  2, 'ThinkPad X1 Carbon',    '14 英寸，i7 + 32G',               1299900,  20, 0, '', 1),
  (6,  2, '机械键盘 87 键',        '热插拔，RGB 背光',                  39900, 500, 0, '', 1),
  (7,  3, '戴森吹风机 HD15',       '负离子护发，多风嘴',               299900,  80, 0, '', 1),
  (8,  3, '电饭煲 4L',             'IH 电磁加热，24 小时预约',           39900, 300, 0, '', 1),
  (9,  4, '三体全集（3 册）',      '刘慈欣，雨果奖获奖作品',              9900, 999, 0, '', 1),
  (10, 4, '深入理解计算机系统',    'CSAPP 原书第 3 版',                 13900, 150, 0, '', 1),
  (11, 1, '缺货测试商品',          '库存为 0，用于验证下单返回 40004',    19900,   0, 0, '', 1),
  (12, 1, '下架测试商品',          'status = 0，用于验证下单返回 40005',   29900,  10, 0, '', 0)
ON DUPLICATE KEY UPDATE
  `category_id` = VALUES(`category_id`),
  `name`        = VALUES(`name`),
  `description` = VALUES(`description`),
  `price`       = VALUES(`price`),
  `stock`       = VALUES(`stock`),
  `cover_url`   = VALUES(`cover_url`),
  `status`      = VALUES(`status`),
  `deleted_at`  = NULL;

-- ---------------------------------------------------------------- 自增起点
-- 让后续通过接口新建的数据从 101 开始，避免和上面的固定 ID 打架
ALTER TABLE `products` AUTO_INCREMENT = 101;
ALTER TABLE `categories` AUTO_INCREMENT = 101;
