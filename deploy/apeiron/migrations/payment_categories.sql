START TRANSACTION;
-- 仅首次创建时写入默认选项，重复执行保留管理员的调整。
INSERT INTO sys_dict (name, code, sort, status, created_at, updated_at)
SELECT '请款类别', 'OA_PAYMENT_CATEGORY', 0, 1, NOW(), NOW()
WHERE NOT EXISTS (SELECT 1 FROM sys_dict WHERE code='OA_PAYMENT_CATEGORY');
SET @payment_category_created = ROW_COUNT();

INSERT INTO sys_dict_item (dict_id, label, value, sort, status, created_at, updated_at)
SELECT d.id, c.label, c.code, c.seq, 1, NOW(), NOW()
FROM sys_dict d CROSS JOIN (
    SELECT '商品采购' label, 'GOODS' code, 1 seq
    UNION ALL SELECT '技术服务', 'TECH_SERVICE', 2
    UNION ALL SELECT '软件订阅', 'SOFTWARE', 3
    UNION ALL SELECT '市场推广', 'MARKETING', 4
    UNION ALL SELECT '办公费用', 'OFFICE', 5
    UNION ALL SELECT '商务费用', 'BUSINESS', 6
    UNION ALL SELECT '合同付款', 'CONTRACT', 7
    UNION ALL SELECT '工资', 'SALARY', 8
    UNION ALL SELECT '其他费用', 'OTHER', 9
) c
WHERE d.code='OA_PAYMENT_CATEGORY' AND @payment_category_created=1;

-- 已有环境幂等补充「工资」类别，保留管理员对其他选项的调整。
INSERT INTO sys_dict_item (dict_id, label, value, sort, status, created_at, updated_at)
SELECT d.id, '工资', 'SALARY', 8, 1, NOW(), NOW()
FROM sys_dict d
WHERE d.code='OA_PAYMENT_CATEGORY' AND d.deleted_at IS NULL
  AND NOT EXISTS (
      SELECT 1 FROM sys_dict_item i
      WHERE i.dict_id = d.id AND i.deleted_at IS NULL AND (i.value = 'SALARY' OR i.label = '工资')
  );
COMMIT;
