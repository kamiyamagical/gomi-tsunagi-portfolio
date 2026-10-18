CREATE TABLE IF NOT EXISTS calendar_datasets (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    content_hash CHAR(64) NOT NULL UNIQUE,
    source_url VARCHAR(512) NOT NULL,
    original_csv MEDIUMBLOB NOT NULL,
    fetched_at DATETIME(6) NOT NULL,
    record_count INT NOT NULL,
    active_slot TINYINT NULL UNIQUE,
    CONSTRAINT chk_active_slot CHECK (active_slot IS NULL OR active_slot = 1)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS collection_rules (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    dataset_id BIGINT NOT NULL,
    source_row INT NOT NULL,
    district VARCHAR(100) NOT NULL,
    chome VARCHAR(100) NOT NULL,
    waste_type VARCHAR(32) NOT NULL,
    weekdays JSON NOT NULL,
    original_row JSON NOT NULL,
    UNIQUE KEY uq_rule_row (dataset_id, source_row),
    FOREIGN KEY (dataset_id) REFERENCES calendar_datasets(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS import_runs (
    id BIGINT NOT NULL AUTO_INCREMENT PRIMARY KEY,
    dataset_id BIGINT NULL,
    source_url VARCHAR(512) NOT NULL,
    started_at DATETIME(6) NOT NULL,
    finished_at DATETIME(6) NOT NULL,
    status ENUM('success', 'failed') NOT NULL,
    error_message VARCHAR(1000) NULL,
    FOREIGN KEY (dataset_id) REFERENCES calendar_datasets(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
