#!/bin/sh
(
set -e

# Only the empty-volume initializer executes this file. Remove upstream demo users before import.
printf '%s\n' "${QZT_ADMIN_HASH:?missing bcrypt hash}" | grep -Eq '^\$2[aby]\$1[2-6]\$[./a-zA-Z0-9]{53}$'
docker_process_sql <<SQL
USE qztgo;
SET NAMES utf8mb4;
START TRANSACTION;
INSERT INTO sys_user (id, username, password, nickname, status, token_version, created_at, updated_at)
VALUES (1, 'admin', '$QZT_ADMIN_HASH', '办公管理员', 1, 0, NOW(3), NOW(3));
INSERT INTO sys_user_role (sys_user_id, sys_role_id) VALUES (1, 1);
UPDATE sys_config SET value = '0' WHERE \`key\` = 'demo.mode';
UPDATE sys_job SET status = 0;
UPDATE approval_flow SET enable = 0;
UPDATE sys_site_config SET site_name = '行简 OA', mcp_url = NULL, logo_url = NULL,
  favicon_url = NULL, analytics_code = NULL, contact_phone = NULL, contact_email = NULL,
  contact_address = NULL, icp_beian = NULL, public_security_beian = NULL, public_security_beian_url = NULL;
COMMIT;
SQL
: > /var/lib/mysql/.qzt-apeiron-ready
)
