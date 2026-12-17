-- 为收款账户补充独立的所属银行列，历史数据默认为空字符串，展示时自动兼容。
SET @bank_name_ddl = IF(EXISTS(
    SELECT 1 FROM information_schema.columns WHERE table_schema=DATABASE()
    AND table_name='oa_receiving_account' AND column_name='bank_name'
), 'SELECT 1', 'ALTER TABLE oa_receiving_account ADD COLUMN bank_name VARCHAR(100) NOT NULL DEFAULT '''' AFTER account_name');
PREPARE bank_name_stmt FROM @bank_name_ddl;
EXECUTE bank_name_stmt;
DEALLOCATE PREPARE bank_name_stmt;
