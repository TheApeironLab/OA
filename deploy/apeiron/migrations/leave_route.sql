-- 旧实例没有快照，继续使用原流程版本。
SET @route_ddl = IF(EXISTS(
    SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE()
    AND table_name='approval_instance' AND column_name='route_snapshot'
), 'SELECT 1', 'ALTER TABLE approval_instance ADD COLUMN route_snapshot JSON NULL');
PREPARE route_stmt FROM @route_ddl;
EXECUTE route_stmt;
DEALLOCATE PREPARE route_stmt;
