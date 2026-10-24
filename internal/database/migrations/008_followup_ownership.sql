ALTER TABLE followup_cases ADD COLUMN owner_id BIGINT NULL;
ALTER TABLE followup_cases ADD COLUMN owner_since DATETIME(6) NULL;
ALTER TABLE followup_cases ADD COLUMN next_action VARCHAR(300) NOT NULL DEFAULT '';
ALTER TABLE followup_cases ADD COLUMN due_at DATETIME(6) NULL;
ALTER TABLE followup_cases ADD COLUMN handover_to BIGINT NULL;
ALTER TABLE followup_cases ADD COLUMN handover_requested_by BIGINT NULL;
ALTER TABLE followup_cases ADD COLUMN handover_requested_at DATETIME(6) NULL;
ALTER TABLE followup_cases ADD COLUMN handover_reason VARCHAR(1000) NOT NULL DEFAULT '';
ALTER TABLE followup_cases ADD COLUMN updated_at DATETIME(6) NULL;
ALTER TABLE followup_cases ADD CONSTRAINT fk_case_owner FOREIGN KEY (owner_id) REFERENCES accounts(id);
ALTER TABLE followup_cases ADD CONSTRAINT fk_case_handover FOREIGN KEY (handover_to) REFERENCES accounts(id);
ALTER TABLE followup_cases ADD CONSTRAINT fk_case_requester FOREIGN KEY (handover_requested_by) REFERENCES accounts(id);
ALTER TABLE followup_cases ADD INDEX idx_case_owner (status,owner_id,created_at,id);
ALTER TABLE followup_cases ADD INDEX idx_case_handover (status,handover_to);
ALTER TABLE followup_cases ADD INDEX idx_case_due (status,due_at);
CREATE TABLE IF NOT EXISTS followup_case_events (
 id BIGINT PRIMARY KEY AUTO_INCREMENT,
 case_id BIGINT NOT NULL,
 case_version INT NOT NULL,
 event_type VARCHAR(40) NOT NULL,
 actor_id BIGINT NOT NULL,
 actor_name VARCHAR(255) NOT NULL,
 recorded_at DATETIME(6) NOT NULL,
 note TEXT NOT NULL,
 before_json JSON NOT NULL,
 after_json JSON NOT NULL,
 UNIQUE KEY uq_case_event_version (case_id,case_version),
 FOREIGN KEY (case_id) REFERENCES followup_cases(id),
 FOREIGN KEY (actor_id) REFERENCES accounts(id)
) ENGINE=InnoDB;
