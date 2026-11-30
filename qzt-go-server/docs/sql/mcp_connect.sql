-- =====================================================================
-- mcp_connect.sql — MCP 连接授权码表(sys_connect_code)
-- 用途:个人中心「WorkBuddy 接入」IDP 一键签 Key。已登录用户生成一次性
--      授权码(xjc_<32hex>,DB 存 SHA256),客户端激活脚本调公开端点
--      POST /system/api-keys/connect-codes/redeem 以属主身份兑换全量 API Key。
-- 生命周期:10 分钟有效;一次性兑换(redeemed_at 回填);过期码兑换时顺带硬删。
-- 执行方式:DBX MCP 或 mysql 客户端手动执行(幂等,可重复执行)。
-- =====================================================================

CREATE TABLE IF NOT EXISTS `sys_connect_code` (
  `id` bigint unsigned NOT NULL AUTO_INCREMENT,
  `user_id` bigint unsigned NOT NULL COMMENT '属主用户ID',
  `code_hash` varchar(64) NOT NULL COMMENT '授权码SHA256',
  `expires_at` datetime(3) NOT NULL COMMENT '过期时间',
  `redeemed_at` datetime(3) DEFAULT NULL COMMENT '兑换时间(空=未兑换)',
  `key_id` bigint unsigned DEFAULT '0' COMMENT '兑换出的API Key ID',
  `redeemed_ip` varchar(45) DEFAULT '' COMMENT '兑换方IP',
  `created_at` datetime(3) DEFAULT NULL,
  `updated_at` datetime(3) DEFAULT NULL,
  `deleted_at` datetime(3) DEFAULT NULL,
  PRIMARY KEY (`id`),
  UNIQUE KEY `uk_connect_code_hash` (`code_hash`),
  KEY `idx_sys_connect_code_user_id` (`user_id`),
  KEY `idx_sys_connect_code_deleted_at` (`deleted_at`)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_general_ci COMMENT='MCP连接授权码(WorkBuddy等客户端IDP一键接入)';
