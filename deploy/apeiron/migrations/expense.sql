CREATE TABLE IF NOT EXISTS oa_expense_payment (
    expense_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    cashier_id BIGINT UNSIGNED NOT NULL,
    payment_date DATE NOT NULL,
    voucher_no VARCHAR(100) NOT NULL,
    recorded_at DATETIME(3) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS oa_expense_submission (
    instance_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    expense_id BIGINT UNSIGNED NOT NULL,
    document JSON NOT NULL,
    KEY idx_expense_submission (expense_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
