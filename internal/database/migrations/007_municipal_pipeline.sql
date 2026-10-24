ALTER TABLE municipal_sources ADD COLUMN last_parse_status VARCHAR(32) NOT NULL DEFAULT 'pending';
ALTER TABLE municipal_sources ADD COLUMN last_parse_error VARCHAR(2000) NOT NULL DEFAULT '';
ALTER TABLE municipal_sources ADD COLUMN last_rule_count INT NOT NULL DEFAULT 0;
ALTER TABLE municipal_sources ADD COLUMN last_source_rows INT NOT NULL DEFAULT 0;
