START TRANSACTION;

SELECT id, parent_id INTO @seal_menu, @old_parent
FROM sys_menu WHERE path = '/oa/seal' AND deleted_at IS NULL LIMIT 1;
SELECT parent_id, sort INTO @approvals, @payment_sort
FROM sys_menu WHERE path = '/oa/payments' AND deleted_at IS NULL LIMIT 1;

-- Make room directly after the payment entry, preserving the other items' order.
UPDATE sys_menu SET sort = sort + 1
WHERE parent_id = @approvals AND deleted_at IS NULL AND sort > @payment_sort
  AND @old_parent <> @approvals;
UPDATE sys_menu SET parent_id = @approvals, name = '用章申请', sort = @payment_sort + 1
WHERE id = @seal_menu AND @approvals IS NOT NULL;

-- Give existing seal users the folders needed to reach the same page.
INSERT IGNORE INTO sys_role_menu (sys_role_id, sys_menu_id)
SELECT rm.sys_role_id, folder.id FROM sys_role_menu rm
JOIN sys_menu approvals ON approvals.id = @approvals
JOIN sys_menu folder ON folder.id IN (approvals.id, approvals.parent_id) AND folder.type = 0
WHERE rm.sys_menu_id = @seal_menu;
COMMIT;
