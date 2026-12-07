-- Older installations granted employees, departments and positions to HR
-- without granting the Organization folder introduced by a later menu layout.
INSERT IGNORE INTO sys_role_menu (sys_role_id, sys_menu_id)
SELECT DISTINCT grant_row.sys_role_id, folder.id
FROM sys_role_menu grant_row
JOIN sys_menu page ON page.id = grant_row.sys_menu_id
JOIN sys_menu parent ON parent.id = page.parent_id
JOIN sys_menu folder ON folder.id IN (parent.id, parent.parent_id)
WHERE page.path IN ('/hrm/employee', '/hrm/department', '/hrm/position')
  AND page.deleted_at IS NULL AND parent.deleted_at IS NULL
  AND folder.type = 0 AND folder.deleted_at IS NULL;
