-- ============================================================
-- mall.sql —— 商城模块建表 + 种子(垂直商城:商品复用 crm_product)
--
-- 用途:
--   1. mall_order / mall_order_item 商城订单表(P-M1 状态语义重定义,见下)
--   2. sys_api(520-523,915-917)/ sys_menu(1000-1005 商城管理目录+订单页+按钮,
--      2404-2406 P-M1 新按钮)/ sys_menu_api / sys_role_menu
--   3. sys_config 增加 mall_url 公开配置(App 端商城入口地址,is_public=1 免鉴权可读)
--   4. [P-M1 2026-11-27 地基批] 存量 6 表 DDL 固化 + mall_order 加列(买家/支付/
--      物流/轨迹锚) + 新增 4 表(地址簿/购物车/支付单/轨迹) + sys_job(33-34)
--      超时关单与自动确认收货
--
-- 订单状态语义(P-M1 重定义,2026-11-27;当时 mall_order 为空表无历史迁移):
--   旧: 1待处理 2已确认 3已完成 4已取消
--   新: 1待支付 2已支付 3已发货 4已完成 5已取消 6已关闭(超时)
--
-- ID 分配区间:sys_menu 1000-1005 / 2404-2406;sys_api 520-523 / 915-917;
--             sys_job 33-34(须固化进 demo_baseline.sql,sys_job 在基线内)
-- 执行方式:通过 DBX MCP 或 mysql 客户端逐段执行(多语句须拆单条);
--          ALTER ADD COLUMN 重复执行报 Duplicate column,忽略即可。
-- ============================================================

-- ============================================================
-- 1. 商城订单表
-- ============================================================
CREATE TABLE IF NOT EXISTS `mall_order` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `order_no` varchar(64) NOT NULL COMMENT '订单号(MO+日期+序号)',
  `customer_id` bigint unsigned DEFAULT NULL COMMENT '关联客户ID(下单时按手机号复用历史客户,无则自动创建公海客户)',
  `contact_name` varchar(64) NOT NULL COMMENT '收货人姓名',
  `contact_phone` varchar(30) NOT NULL COMMENT '联系电话',
  `address` varchar(255) NOT NULL COMMENT '收货地址',
  `remark` varchar(500) DEFAULT NULL COMMENT '备注',
  `total_quantity` decimal(14,3) NOT NULL DEFAULT '0.000' COMMENT '总数量',
  `total_amount` decimal(14,2) NOT NULL DEFAULT '0.00' COMMENT '总金额',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '1待处理 2已确认 3已完成 4已取消',
  `psi_order_id` bigint unsigned DEFAULT NULL COMMENT '关联PSI销售单ID(无默认仓库时为空,后台可手动补生成)',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_order_no` (`order_no`),
  KEY `idx_mall_order_customer` (`customer_id`),
  KEY `idx_mall_order_phone` (`contact_phone`),
  KEY `idx_mall_order_status` (`status`),
  KEY `idx_mall_order_deleted` (`deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商城订单';

CREATE TABLE IF NOT EXISTS `mall_order_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `order_id` bigint unsigned NOT NULL COMMENT '订单ID',
  `product_id` bigint unsigned NOT NULL COMMENT '商品ID(crm_product)',
  `product_name` varchar(255) NOT NULL COMMENT '商品名称快照',
  `quantity` decimal(14,3) NOT NULL COMMENT '数量',
  `unit_price` decimal(14,2) NOT NULL COMMENT '单价快照(下单时 standard_price)',
  `amount` decimal(14,2) NOT NULL COMMENT '金额',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_mall_item_order` (`order_id`),
  KEY `idx_mall_item_deleted` (`deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商城订单明细';

-- ============================================================
-- 2. sys_api —— 商城管理接口(公开接口 /mall/public/* 不走 RBAC,不登记)
-- ============================================================
DELETE FROM `sys_menu_api` WHERE `sys_menu_id` BETWEEN 1000 AND 1005;
DELETE FROM `sys_role_menu` WHERE `sys_menu_id` BETWEEN 1000 AND 1005;
DELETE FROM `sys_menu` WHERE `id` BETWEEN 1000 AND 1005;
DELETE FROM `sys_api` WHERE `id` BETWEEN 520 AND 523;

INSERT INTO `sys_api` (`id`, `path`, `method`, `group`, `description`, `created_at`, `updated_at`) VALUES
  (520, '/mall/orders',                              'GET',  '商城-订单', '商城订单列表', NOW(3), NOW(3)),
  (521, '/mall/orders/:id',                          'GET',  '商城-订单', '商城订单详情', NOW(3), NOW(3)),
  (522, '/mall/orders/:id/status',                   'PUT',  '商城-订单', '商城订单状态流转', NOW(3), NOW(3)),
  (523, '/mall/orders/:id/generate-sales-order',     'POST', '商城-订单', '商城订单手动生成销售单', NOW(3), NOW(3));

-- ============================================================
-- 3. sys_menu —— 顶级「商城管理」+ 商城订单页
--    component 与 admin 前端 src/pages 路径对应:
--    mall/order/index → src/pages/mall/order/index.tsx
--    商品的上下架/价格维护继续用现有 CRM 产品管理页,不建商城商品页
-- ============================================================
INSERT INTO `sys_menu`
  (`id`, `parent_id`, `name`, `path`, `component`, `icon`, `sort`, `type`, `permission`, `visible`, `status`, `created_at`, `updated_at`)
VALUES
  (1000, 0,    '商城管理', '', '', NULL, 'ShoppingCartOutlined', 6, 0, '', 1, 1, NOW(3), NOW(3)),
  (1001, 1000, '商城订单', '/mall/order', 'mall/order/index', 'ShoppingCartOutlined', 1, 1, 'mall:order:list', 1, 1, NOW(3), NOW(3)),
  (1002, 1001, '确认订单', NULL, NULL, NULL, 1, 2, 'mall:order:confirm',   1, 1, NOW(3), NOW(3)),
  (1003, 1001, '完成订单', NULL, NULL, NULL, 2, 2, 'mall:order:finish',    1, 1, NOW(3), NOW(3)),
  (1004, 1001, '取消订单', NULL, NULL, NULL, 3, 2, 'mall:order:cancel',    1, 1, NOW(3), NOW(3)),
  (1005, 1001, '生成销售单', NULL, NULL, NULL, 4, 2, 'mall:order:generate', 1, 1, NOW(3), NOW(3));

-- ============================================================
-- 4. sys_menu_api —— 菜单(含按钮)与 API 关联
-- ============================================================
INSERT INTO `sys_menu_api` (`sys_menu_id`, `sys_api_id`) VALUES
  (1001, 520),  -- 订单列表/详情菜单 → GET /mall/orders(+ :id 详情同菜单)
  (1001, 521),
  (1002, 522),  -- 确认/完成/取消共用状态流转接口(按目标状态校验)
  (1003, 522),
  (1004, 522),
  (1005, 523);  -- 生成销售单 → POST /mall/orders/:id/generate-sales-order

-- ============================================================
-- 5. sys_role_menu —— 默认授权超管角色(id=1)
-- ============================================================
INSERT INTO `sys_role_menu` (`sys_role_id`, `sys_menu_id`)
SELECT 1, m.id FROM `sys_menu` m WHERE m.id BETWEEN 1000 AND 1005
ON DUPLICATE KEY UPDATE `sys_role_id` = VALUES(`sys_role_id`);

-- ============================================================
-- 6. sys_config —— mall_url 公开配置(App 端商城入口;正式商城域名部署后生效,
--    私有化部署客户在后台「系统设置」改成自己的商城地址)
-- ============================================================
INSERT INTO `sys_config` (`group`, `key`, `name`, `value`, `type`, `is_public`, `editable`, `sort`, `remark`, `created_at`, `updated_at`)
SELECT 'site', 'mall_url', '商城站点地址', 'https://mall.devlovecode.com', 'text', 1, 1, 60, 'App 端商城入口;私有化部署改为客户专属域名', NOW(3), NOW(3)
FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM `sys_config` WHERE `key` = 'mall_url');

-- ═══════════════════════════════════════════════════════════════════════════
-- [P-M1 2026-11-27] 商城垂直化升级地基批增量
-- 存量 6 表 DDL 固化 + mall_order 加列 + 新增 4 表 + sys_job + 新按钮
-- ═══════════════════════════════════════════════════════════════════════════

-- ─────────────── A. 存量表 DDL 固化（IF NOT EXISTS;生产已有表不受影响） ───────────────

CREATE TABLE IF NOT EXISTS `mall_user` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `phone` varchar(16) NOT NULL COMMENT '手机号(登录账号)',
  `password` varchar(100) NOT NULL COMMENT '密码(bcrypt)',
  `nickname` varchar(64) NOT NULL DEFAULT '' COMMENT '昵称',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '1正常 2禁用',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_phone` (`phone`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商城买家账户';

CREATE TABLE IF NOT EXISTS `mall_coupon` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(64) NOT NULL COMMENT '券名',
  `threshold` decimal(14,2) NOT NULL DEFAULT '0.00' COMMENT '满X可用(0=无门槛)',
  `discount` decimal(14,2) NOT NULL COMMENT '抵扣金额',
  `total_count` int NOT NULL DEFAULT '0' COMMENT '发放总量',
  `claimed` int NOT NULL DEFAULT '0' COMMENT '已领取数',
  `per_user_limit` int NOT NULL DEFAULT '1' COMMENT '每人限领(含已用)',
  `start_at` datetime(3) DEFAULT NULL COMMENT '生效开始(NULL=立即)',
  `end_at` datetime(3) DEFAULT NULL COMMENT '生效结束(NULL=长期)',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '1启用 2停用',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商城优惠券模板';

CREATE TABLE IF NOT EXISTS `mall_user_coupon` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint unsigned NOT NULL COMMENT '买家ID(mall_user)',
  `coupon_id` bigint unsigned NOT NULL COMMENT '券模板ID(mall_coupon)',
  `coupon_no` varchar(32) NOT NULL COMMENT '唯一券码(C+yyyyMMdd+6位随机大写字母数字)',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '1未使用 2已使用 3已过期',
  `used_order_no` varchar(40) NOT NULL DEFAULT '' COMMENT '核销订单号',
  `used_at` datetime(3) DEFAULT NULL COMMENT '核销时间',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_coupon_no` (`coupon_no`),
  KEY `idx_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='买家持券';

CREATE TABLE IF NOT EXISTS `mall_promotion` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `name` varchar(64) NOT NULL COMMENT '活动名',
  `product_id` bigint unsigned NOT NULL COMMENT '商品ID(crm_product)',
  `promo_price` decimal(14,2) NOT NULL COMMENT '活动价',
  `start_at` datetime(3) NOT NULL COMMENT '开始时间',
  `end_at` datetime(3) NOT NULL COMMENT '结束时间',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '1启用 2停用',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_product` (`product_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='限时特价活动';

CREATE TABLE IF NOT EXISTS `mall_order_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `order_id` bigint unsigned NOT NULL COMMENT '订单ID',
  `product_id` bigint unsigned NOT NULL COMMENT '商品ID(crm_product)',
  `sku_id` bigint unsigned NOT NULL DEFAULT '0' COMMENT '规格SKU ID(crm_product_sku;0=历史数据未指定)',
  `product_name` varchar(255) NOT NULL COMMENT '商品名称快照',
  `spec` varchar(128) NOT NULL DEFAULT '' COMMENT '规格描述快照',
  `quantity` decimal(14,3) NOT NULL COMMENT '数量',
  `unit_price` decimal(14,2) NOT NULL COMMENT '单价快照',
  `amount` decimal(14,2) NOT NULL COMMENT '金额',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_order` (`order_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商城订单明细';

-- mall_order 的 IF NOT EXISTS 固化版(含新列)放在段 D,先加列再建表保持顺序无关。

-- ─────────────── B. mall_order 加列（重复执行报 Duplicate column,忽略即可） ───────────────

ALTER TABLE `mall_order`
  ADD COLUMN `user_id` bigint unsigned NOT NULL DEFAULT '0' COMMENT '买家ID(mall_user;0=匿名)' AFTER `order_no`,
  ADD COLUMN `pay_channel` tinyint NOT NULL DEFAULT '0' COMMENT '支付通道 0未支付 1模拟 2微信JSAPI 3余额' AFTER `coupon_no`,
  ADD COLUMN `pay_at` datetime(3) DEFAULT NULL COMMENT '支付时间' AFTER `pay_channel`,
  ADD COLUMN `shipping_company` varchar(64) NOT NULL DEFAULT '' COMMENT '物流公司' AFTER `status`,
  ADD COLUMN `tracking_no` varchar(64) NOT NULL DEFAULT '' COMMENT '物流单号' AFTER `shipping_company`,
  ADD COLUMN `ship_at` datetime(3) DEFAULT NULL COMMENT '发货时间' AFTER `tracking_no`,
  ADD COLUMN `complete_at` datetime(3) DEFAULT NULL COMMENT '完成时间' AFTER `ship_at`,
  ADD COLUMN `close_reason` varchar(255) NOT NULL DEFAULT '' COMMENT '取消/关闭原因' AFTER `complete_at`,
  ADD COLUMN `expire_at` datetime(3) DEFAULT NULL COMMENT '支付截止(超时关单锚点)' AFTER `close_reason`,
  ADD INDEX `idx_user` (`user_id`),
  ADD INDEX `idx_status_expire` (`status`, `expire_at`);

-- ─────────────── C. 新增 4 表 ───────────────

CREATE TABLE IF NOT EXISTS `mall_address` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint unsigned NOT NULL COMMENT '买家ID(mall_user)',
  `contact_name` varchar(64) NOT NULL COMMENT '收货人姓名',
  `contact_phone` varchar(30) NOT NULL COMMENT '联系电话',
  `region` varchar(128) NOT NULL DEFAULT '' COMMENT '所在地区(省市区文本)',
  `detail` varchar(255) NOT NULL COMMENT '详细地址',
  `is_default` tinyint NOT NULL DEFAULT '0' COMMENT '1默认地址(每买家至多一条)',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_user` (`user_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='买家收货地址簿';

CREATE TABLE IF NOT EXISTS `mall_cart_item` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint unsigned NOT NULL COMMENT '买家ID(mall_user)',
  `product_id` bigint unsigned NOT NULL COMMENT '商品ID(crm_product)',
  `sku_id` bigint unsigned NOT NULL DEFAULT '0' COMMENT '规格SKU ID(0=单规格默认)',
  `quantity` decimal(14,3) NOT NULL COMMENT '数量',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_user_sku` (`user_id`, `sku_id`),
  KEY `idx_user_product` (`user_id`, `product_id`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='服务端购物车(登录买家)';

CREATE TABLE IF NOT EXISTS `mall_payment` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `payment_no` varchar(64) NOT NULL COMMENT '支付单号(MP+日期+序号)',
  `order_no` varchar(64) NOT NULL COMMENT '商城订单号(mall_order)',
  `channel` tinyint NOT NULL COMMENT '通道 1模拟 2微信JSAPI 3余额',
  `amount` decimal(14,2) NOT NULL COMMENT '支付金额',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '1待支付 2成功 3失败 4已退款',
  `trade_no` varchar(128) NOT NULL DEFAULT '' COMMENT '渠道流水号(模拟通道 MOCK 前缀)',
  `paid_at` datetime(3) DEFAULT NULL COMMENT '支付成功时间',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_payment_no` (`payment_no`),
  KEY `idx_order_no` (`order_no`),
  KEY `idx_status_created` (`status`, `created_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商城支付单(统一落账)';

CREATE TABLE IF NOT EXISTS `mall_order_track` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `order_no` varchar(64) NOT NULL COMMENT '商城订单号',
  `content` varchar(255) NOT NULL COMMENT '轨迹内容(追加写)',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  KEY `idx_order_no` (`order_no`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商城订单轨迹';

-- ─────────────── D. mall_order 固化版 DDL（新装环境直接建全新结构;
--                    已有表走段 B 加列,IF NOT EXISTS 下本段对生产无操作） ───────────────

CREATE TABLE IF NOT EXISTS `mall_order` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `order_no` varchar(64) NOT NULL COMMENT '订单号(MO+日期+序号)',
  `user_id` bigint unsigned NOT NULL DEFAULT '0' COMMENT '买家ID(mall_user;0=匿名)',
  `customer_id` bigint unsigned DEFAULT NULL COMMENT '关联客户ID(下单时按手机号复用历史客户,无则自动创建公海客户)',
  `contact_name` varchar(64) NOT NULL COMMENT '收货人姓名',
  `contact_phone` varchar(30) NOT NULL COMMENT '联系电话',
  `address` varchar(255) NOT NULL COMMENT '收货地址',
  `remark` varchar(500) DEFAULT NULL COMMENT '备注',
  `total_quantity` decimal(14,3) NOT NULL DEFAULT '0.000' COMMENT '总数量',
  `total_amount` decimal(14,2) NOT NULL DEFAULT '0.00' COMMENT '应付总额(已扣券)',
  `discount_amount` decimal(14,2) NOT NULL DEFAULT '0.00' COMMENT '优惠券抵扣金额',
  `coupon_no` varchar(32) NOT NULL DEFAULT '' COMMENT '使用的优惠券码',
  `pay_channel` tinyint NOT NULL DEFAULT '0' COMMENT '支付通道 0未支付 1模拟 2微信JSAPI 3余额',
  `pay_at` datetime(3) DEFAULT NULL COMMENT '支付时间',
  `status` tinyint NOT NULL DEFAULT '1' COMMENT '1待支付 2已支付 3已发货 4已完成 5已取消 6已关闭(超时)',
  `shipping_company` varchar(64) NOT NULL DEFAULT '' COMMENT '物流公司',
  `tracking_no` varchar(64) NOT NULL DEFAULT '' COMMENT '物流单号',
  `ship_at` datetime(3) DEFAULT NULL COMMENT '发货时间',
  `complete_at` datetime(3) DEFAULT NULL COMMENT '完成时间',
  `close_reason` varchar(255) NOT NULL DEFAULT '' COMMENT '取消/关闭原因',
  `expire_at` datetime(3) DEFAULT NULL COMMENT '支付截止(超时关单锚点)',
  `psi_order_id` bigint unsigned DEFAULT NULL COMMENT '关联PSI销售单ID(支付成功后生成,后台可手动补生成)',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_order_no` (`order_no`),
  KEY `idx_user` (`user_id`),
  KEY `idx_mall_order_customer` (`customer_id`),
  KEY `idx_mall_order_phone` (`contact_phone`),
  KEY `idx_mall_order_status` (`status`),
  KEY `idx_status_expire` (`status`, `expire_at`),
  KEY `idx_mall_order_deleted` (`deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci COMMENT='商城订单';

-- ─────────────── E. sys_job 种子(33-34;须固化进 demo_baseline.sql) ───────────────

INSERT INTO `sys_job` (`id`,`job_name`,`job_group`,`cron_expression`,`bean_class`,`status`,`remark`)
VALUES
(33,'商城超时关单','商城','0 */5 * * * *','mall.order.close_expired',1,'关闭超30分钟未支付订单,回补优惠券(P-M1)'),
(34,'商城自动确认收货','商城','0 0 * * * *','mall.order.auto_confirm',1,'已发货超7天自动确认收货(P-M1)')
ON DUPLICATE KEY UPDATE `job_name`=VALUES(`job_name`),`cron_expression`=VALUES(`cron_expression`),`bean_class`=VALUES(`bean_class`),`status`=VALUES(`status`);

-- ─────────────── F. 新接口 sys_api(915-917) + 按钮(2404-2406,挂 1001) + 绑定 + 授权 ───────────────

INSERT INTO `sys_api` (`id`,`path`,`method`,`group`,`description`,`created_at`,`updated_at`) VALUES
  (915,'/mall/orders/:id/ship','PUT','商城-订单','商城订单发货(录物流公司+单号)',NOW(3),NOW(3)),
  (916,'/mall/orders/:id/mark-paid','PUT','商城-订单','商城订单确认收款(线下收款登记,待支付→已支付)',NOW(3),NOW(3)),
  (917,'/mall/orders/:id/tracks','GET','商城-订单','商城订单轨迹列表',NOW(3),NOW(3))
ON DUPLICATE KEY UPDATE `path`=VALUES(`path`),`method`=VALUES(`method`),`description`=VALUES(`description`);

INSERT INTO `sys_menu` (`id`,`parent_id`,`name`,`path`,`component`,`icon`,`sort`,`type`,`permission`,`visible`,`status`,`created_at`,`updated_at`)
VALUES
  (2404,1001,'订单发货',NULL,NULL,NULL,5,2,'mall:order:ship',1,1,NOW(3),NOW(3)),
  (2405,1001,'确认收款',NULL,NULL,NULL,6,2,'mall:order:mark-paid',1,1,NOW(3),NOW(3)),
  (2406,1001,'订单轨迹',NULL,NULL,NULL,7,2,'mall:order:tracks',1,1,NOW(3),NOW(3))
ON DUPLICATE KEY UPDATE `name`=VALUES(`name`),`parent_id`=VALUES(`parent_id`),`type`=VALUES(`type`),`permission`=VALUES(`permission`);

INSERT INTO `sys_menu_api` (`sys_menu_id`,`sys_api_id`)
VALUES (2404,915),(2405,916),(2406,917)
ON DUPLICATE KEY UPDATE `sys_menu_id`=VALUES(`sys_menu_id`);

INSERT INTO `sys_role_menu` (`sys_role_id`,`sys_menu_id`)
VALUES (1,2404),(4,2404),(9,2404),(14,2404),
       (1,2405),(4,2405),(9,2405),(14,2405),
       (1,2406),(4,2406),(9,2406),(14,2406)
ON DUPLICATE KEY UPDATE `sys_role_id`=VALUES(`sys_role_id`);

-- ─────────────── G. casbin_rule 物化策略直插(R70 教训:重启仅 LoadPolicy 不物化
--                    菜单变更,新 API 策略必须直插;幂等:先删后插同键) ───────────────

DELETE FROM `casbin_rule`
WHERE `ptype`='p' AND `v1` IN ('/mall/orders/:id/ship','/mall/orders/:id/mark-paid','/mall/orders/:id/cancel','/mall/orders/:id/tracks');

INSERT INTO `casbin_rule` (`ptype`,`v0`,`v1`,`v2`) VALUES
('p','super_admin','/mall/orders/:id/ship','PUT'),
('p','super_admin','/mall/orders/:id/mark-paid','PUT'),
('p','super_admin','/mall/orders/:id/cancel','PUT'),
('p','super_admin','/mall/orders/:id/tracks','GET'),
('p','sales_manager','/mall/orders/:id/ship','PUT'),
('p','sales_manager','/mall/orders/:id/mark-paid','PUT'),
('p','sales_manager','/mall/orders/:id/cancel','PUT'),
('p','sales_manager','/mall/orders/:id/tracks','GET'),
('p','sales_director','/mall/orders/:id/ship','PUT'),
('p','sales_director','/mall/orders/:id/mark-paid','PUT'),
('p','sales_director','/mall/orders/:id/cancel','PUT'),
('p','sales_director','/mall/orders/:id/tracks','GET'),
('p','demo','/mall/orders/:id/ship','PUT'),
('p','demo','/mall/orders/:id/mark-paid','PUT'),
('p','demo','/mall/orders/:id/cancel','PUT'),
('p','demo','/mall/orders/:id/tracks','GET');
