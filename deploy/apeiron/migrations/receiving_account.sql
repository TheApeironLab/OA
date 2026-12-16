-- PROFILE 对应用户 ID，EXPENSE 对应报销单 ID。送审时复制到 oa_expense_submission。
CREATE TABLE IF NOT EXISTS oa_receiving_account (
    scope_type VARCHAR(16) NOT NULL,
    subject_id BIGINT UNSIGNED NOT NULL,
    account_name VARCHAR(100) NOT NULL,
    bank VARCHAR(200) NOT NULL,
    account_no VARCHAR(32) NOT NULL,
    PRIMARY KEY (scope_type, subject_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
