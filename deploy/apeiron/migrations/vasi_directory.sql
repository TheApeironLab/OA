CREATE TABLE IF NOT EXISTS oa_vasi_directory_member (
    user_id BIGINT UNSIGNED NOT NULL PRIMARY KEY,
    username TEXT NOT NULL,
    display_name TEXT NOT NULL,
    scope_hash CHAR(64) CHARACTER SET ascii NOT NULL,
    KEY idx_directory_scope (scope_hash)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
