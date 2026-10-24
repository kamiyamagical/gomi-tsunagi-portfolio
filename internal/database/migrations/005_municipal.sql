CREATE TABLE IF NOT EXISTS municipalities (
 code CHAR(5) PRIMARY KEY, name VARCHAR(32) NOT NULL,
 desk_contact VARCHAR(500) NOT NULL DEFAULT '事前に案内された窓口へご連絡ください。',
 support_url VARCHAR(1000) NOT NULL DEFAULT '', no_waste_actions JSON NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT IGNORE INTO municipalities (code,name,no_waste_actions) VALUES
('13101','千代田区',JSON_ARRAY('report_only','contact_desk')),('13102','中央区',JSON_ARRAY('report_only','contact_desk')),
('13103','港区',JSON_ARRAY('report_only','contact_desk')),('13104','新宿区',JSON_ARRAY('report_only')),
('13105','文京区',JSON_ARRAY('report_only','contact_desk')),('13106','台東区',JSON_ARRAY('report_only','contact_desk')),
('13107','墨田区',JSON_ARRAY('report_only','contact_desk')),('13108','江東区',JSON_ARRAY('report_only','contact_desk')),
('13109','品川区',JSON_ARRAY('report_only','contact_desk')),('13110','目黒区',JSON_ARRAY('report_only','contact_desk')),
('13111','大田区',JSON_ARRAY('report_only','contact_desk')),('13112','世田谷区',JSON_ARRAY('report_only','contact_desk')),
('13113','渋谷区',JSON_ARRAY('report_only','contact_desk')),('13114','中野区',JSON_ARRAY('report_only','contact_desk')),
('13115','杉並区',JSON_ARRAY('report_only','contact_desk')),('13116','豊島区',JSON_ARRAY('report_only','contact_desk')),
('13117','北区',JSON_ARRAY('report_only','contact_desk')),('13118','荒川区',JSON_ARRAY('report_only','contact_desk')),
('13119','板橋区',JSON_ARRAY('report_only','contact_desk')),('13120','練馬区',JSON_ARRAY('report_only','contact_desk')),
('13121','足立区',JSON_ARRAY('report_only','contact_desk')),('13122','葛飾区',JSON_ARRAY('report_only','contact_desk')),
('13123','江戸川区',JSON_ARRAY('report_only','contact_desk'));
ALTER TABLE households ADD COLUMN municipality_code CHAR(5) NOT NULL DEFAULT '13102';
ALTER TABLE households ADD COLUMN version INT NOT NULL DEFAULT 1;

CREATE TABLE IF NOT EXISTS account_municipalities (
 account_id BIGINT NOT NULL, municipality_code CHAR(5) NOT NULL, active BOOLEAN NOT NULL DEFAULT TRUE,
 PRIMARY KEY(account_id,municipality_code), FOREIGN KEY(account_id) REFERENCES accounts(id),
 FOREIGN KEY(municipality_code) REFERENCES municipalities(code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
INSERT IGNORE INTO account_municipalities(account_id,municipality_code) SELECT id,'13102' FROM accounts WHERE role IN ('desk','field');
CREATE TABLE IF NOT EXISTS municipal_sources (
 id VARCHAR(100) PRIMARY KEY, municipality_code CHAR(5) NOT NULL, kind VARCHAR(32) NOT NULL,
 source_url VARCHAR(1000) NOT NULL, fetch_url VARCHAR(1000) NOT NULL, adapter VARCHAR(50) NOT NULL,
 active_dataset_id BIGINT NULL, last_fetched_at DATETIME(6) NULL, last_fetch_status VARCHAR(32) NOT NULL DEFAULT 'pending',
 last_hash CHAR(64) NULL, last_error VARCHAR(500) NOT NULL DEFAULT '',
 FOREIGN KEY(municipality_code) REFERENCES municipalities(code)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS municipal_datasets (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, source_id VARCHAR(100) NOT NULL,
 content_hash CHAR(64) NOT NULL, parser_version VARCHAR(100) NOT NULL, semantic_hash CHAR(64) NOT NULL,
 original LONGBLOB NOT NULL, document JSON NOT NULL,
 status ENUM('pending','approved','rejected') NOT NULL DEFAULT 'pending',
 fetched_at DATETIME(6) NOT NULL, checked_at DATETIME(6) NULL, reviewer VARCHAR(100) NOT NULL DEFAULT '',
 UNIQUE KEY uq_municipal_version(source_id,content_hash,parser_version,semantic_hash),
 FOREIGN KEY(source_id) REFERENCES municipal_sources(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
CREATE TABLE IF NOT EXISTS municipal_fetch_runs (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, source_id VARCHAR(100) NOT NULL,
 fetched_at DATETIME(6) NOT NULL, status VARCHAR(32) NOT NULL, content_hash CHAR(64) NULL,
 error_message VARCHAR(500) NOT NULL DEFAULT '', original LONGBLOB NULL, FOREIGN KEY(source_id) REFERENCES municipal_sources(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

ALTER TABLE support_plans MODIFY confirmed_dataset_id BIGINT NULL;
ALTER TABLE support_plans ADD COLUMN recurrence JSON NULL;
ALTER TABLE support_plans ADD COLUMN municipal_dataset_id BIGINT NULL;
ALTER TABLE support_plans ADD COLUMN area_key VARCHAR(200) NOT NULL DEFAULT '';
ALTER TABLE support_plans ADD COLUMN category_label VARCHAR(100) NOT NULL DEFAULT '燃やすごみ';
ALTER TABLE support_plans ADD COLUMN agreement_note VARCHAR(1000) NOT NULL DEFAULT '';
ALTER TABLE support_plans ADD COLUMN version INT NOT NULL DEFAULT 1;
ALTER TABLE support_plans ADD COLUMN area_evidence VARCHAR(1000) NOT NULL DEFAULT '';
ALTER TABLE support_plans ADD COLUMN area_checked_on DATE NULL;
ALTER TABLE visits MODIFY schedule_status ENUM('scheduled','suspended','cancelled') NOT NULL DEFAULT 'scheduled';
CREATE TABLE IF NOT EXISTS plan_revisions (
 id BIGINT AUTO_INCREMENT PRIMARY KEY, plan_id BIGINT NOT NULL, actor_id BIGINT NOT NULL,
 effective_from DATE NOT NULL, before_json JSON NULL, after_json JSON NOT NULL, recorded_at DATETIME(6) NOT NULL,
 FOREIGN KEY(plan_id) REFERENCES support_plans(id), FOREIGN KEY(actor_id) REFERENCES accounts(id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS entity_sequences(name VARCHAR(50) PRIMARY KEY, next_id BIGINT NOT NULL) ENGINE=InnoDB;
INSERT IGNORE INTO entity_sequences(name,next_id) VALUES('households',1),('support_plans',1);
