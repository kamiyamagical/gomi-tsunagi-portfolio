CREATE TABLE IF NOT EXISTS accounts (
 id BIGINT PRIMARY KEY, login_name VARCHAR(100) NOT NULL UNIQUE,
 display_name VARCHAR(100) NOT NULL, role ENUM('desk','field','supporter') NOT NULL,
 active BOOLEAN NOT NULL DEFAULT FALSE, password_hash VARCHAR(255) NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS households (
 id BIGINT PRIMARY KEY, label VARCHAR(100) NOT NULL, district VARCHAR(100) NOT NULL,
 building_address VARCHAR(255) NOT NULL, address_verified BOOLEAN NOT NULL DEFAULT FALSE,
 room VARCHAR(100) NOT NULL, collection_point VARCHAR(255) NOT NULL, work_notes VARCHAR(1000) NOT NULL,
 contact_method VARCHAR(32) NOT NULL, private_contact VARCHAR(255) NOT NULL,
 no_waste_action ENUM('report_only','contact_desk') NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS support_plans (
 id BIGINT PRIMARY KEY, household_id BIGINT NOT NULL, waste_type VARCHAR(32) NOT NULL,
 weekdays JSON NOT NULL, valid_from DATE NOT NULL, valid_until DATE NOT NULL,
 assigned_to BIGINT NULL, confirmed_dataset_id BIGINT NOT NULL,
 FOREIGN KEY (household_id) REFERENCES households(id),
 FOREIGN KEY (assigned_to) REFERENCES accounts(id),
 FOREIGN KEY (confirmed_dataset_id) REFERENCES calendar_datasets(id),
 CHECK (valid_from < valid_until)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS visits (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, household_id BIGINT NOT NULL, plan_id BIGINT NOT NULL,
 waste_type VARCHAR(32) NOT NULL, visit_date DATE NOT NULL, assigned_to BIGINT NULL,
 schedule_status ENUM('scheduled','suspended') NOT NULL DEFAULT 'scheduled',
 result ENUM('collected','no_waste','unable_to_collect','not_visited') NULL,
 created_at DATETIME(6) NOT NULL,
 UNIQUE KEY uq_visit (household_id,waste_type,visit_date),
 FOREIGN KEY (household_id) REFERENCES households(id), FOREIGN KEY (plan_id) REFERENCES support_plans(id),
 FOREIGN KEY (assigned_to) REFERENCES accounts(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS household_access_grants (
 account_id BIGINT NOT NULL, household_id BIGINT NOT NULL, active BOOLEAN NOT NULL,
 approved_at DATETIME(6) NOT NULL, revoked_at DATETIME(6) NULL,
 PRIMARY KEY (account_id,household_id), FOREIGN KEY (account_id) REFERENCES accounts(id),
 FOREIGN KEY (household_id) REFERENCES households(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS job_runs (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, trigger_name ENUM('manual','scheduler','startup') NOT NULL,
 started_at DATETIME(6) NOT NULL, finished_at DATETIME(6) NULL,
 import_status ENUM('skipped','success','failed') NOT NULL DEFAULT 'skipped',
 generation_status ENUM('running','success','failed') NOT NULL DEFAULT 'running',
 generated_count INT NOT NULL DEFAULT 0, error_message VARCHAR(1000) NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
