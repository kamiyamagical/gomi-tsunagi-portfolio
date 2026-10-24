-- Keep content review state separate from the result of the latest HTTP request.
ALTER TABLE municipal_sources ADD COLUMN review_required BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE municipal_sources SET review_required=TRUE WHERE last_fetch_status='changed';
