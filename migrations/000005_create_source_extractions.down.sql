DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS source_extraction_segments;
DROP TABLE IF EXISTS source_extractions;
ALTER TABLE IF EXISTS reference_source_assets
    DROP CONSTRAINT IF EXISTS reference_source_assets_source_id_id_uniq;
