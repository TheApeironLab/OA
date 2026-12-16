-- 保留现有费用类型、管理员自定义配置和停用状态。
INSERT INTO sys_dict_item (dict_id, label, value, sort, status, created_at, updated_at)
SELECT d.id, c.label, c.code, c.seq, 1, NOW(), NOW()
FROM sys_dict d CROSS JOIN (
    SELECT '餐饮费' label, 'MEAL' code, 7 seq
    UNION ALL SELECT '培训费', 'TRAINING', 8
    UNION ALL SELECT '快递费', 'COURIER', 9
    UNION ALL SELECT '停车及通行费', 'PARKING_TOLL', 10
) c
WHERE d.code = 'EXPENSE_TYPE' AND d.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM sys_dict_item i
      WHERE i.dict_id = d.id AND i.deleted_at IS NULL AND (i.value = c.code OR i.label = c.label)
  );
