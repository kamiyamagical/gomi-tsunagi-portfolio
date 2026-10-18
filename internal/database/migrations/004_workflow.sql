CREATE TABLE IF NOT EXISTS suspensions (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, visit_id BIGINT NOT NULL,
 requester_type ENUM('resident','proxy') NOT NULL, requester_name VARCHAR(100) NOT NULL,
 received_method ENUM('phone','in_person','paper') NOT NULL, received_at DATETIME(6) NOT NULL,
 received_by BIGINT NOT NULL, created_at DATETIME(6) NOT NULL,
 status ENUM('pending','applied','rejected') NOT NULL DEFAULT 'pending',
 evidence_type VARCHAR(32) NOT NULL DEFAULT '', evidence_note VARCHAR(1000) NOT NULL DEFAULT '',
 rejection_reason VARCHAR(1000) NOT NULL DEFAULT '', decided_at DATETIME(6) NULL, decided_by BIGINT NULL,
 version INT NOT NULL DEFAULT 1,
 FOREIGN KEY (visit_id) REFERENCES visits(id), FOREIGN KEY (received_by) REFERENCES accounts(id),
 FOREIGN KEY (decided_by) REFERENCES accounts(id), INDEX ix_suspension_visit(visit_id,status)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS notice_records (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, suspension_id BIGINT NOT NULL,
 recipient VARCHAR(100) NOT NULL, method ENUM('phone','in_person','paper') NOT NULL,
 outcome ENUM('delivered','undelivered') NOT NULL, delivery_confirmed BOOLEAN NOT NULL,
 contacted_at DATETIME(6) NOT NULL, recorded_at DATETIME(6) NOT NULL, recorded_by BIGINT NOT NULL,
 FOREIGN KEY (suspension_id) REFERENCES suspensions(id), FOREIGN KEY (recorded_by) REFERENCES accounts(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS visit_reports (
 visit_id BIGINT PRIMARY KEY, input_hash CHAR(64) NOT NULL, result VARCHAR(32) NOT NULL,
 performed_at DATETIME(6) NULL, reason VARCHAR(32) NOT NULL, note VARCHAR(1000) NOT NULL,
 request_followup BOOLEAN NOT NULL, reported_by BIGINT NOT NULL, reported_at DATETIME(6) NOT NULL,
 FOREIGN KEY (visit_id) REFERENCES visits(id), FOREIGN KEY (reported_by) REFERENCES accounts(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS followup_cases (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, visit_id BIGINT NOT NULL UNIQUE,
 requested BOOLEAN NOT NULL, schedule_report_mismatch BOOLEAN NOT NULL,
 status ENUM('open','closed') NOT NULL DEFAULT 'open', created_at DATETIME(6) NOT NULL,
 resolution VARCHAR(1000) NOT NULL DEFAULT '', closed_at DATETIME(6) NULL, closed_by BIGINT NULL,
 version INT NOT NULL DEFAULT 1, FOREIGN KEY (visit_id) REFERENCES visits(id),
 FOREIGN KEY (closed_by) REFERENCES accounts(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS idempotency_records (
 account_id BIGINT NOT NULL, operation_name VARCHAR(64) NOT NULL, request_key VARCHAR(100) COLLATE utf8mb4_bin NOT NULL,
 input_hash CHAR(64) NOT NULL, response_json JSON NOT NULL, created_at DATETIME(6) NOT NULL,
 PRIMARY KEY (account_id,operation_name,request_key), FOREIGN KEY (account_id) REFERENCES accounts(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
