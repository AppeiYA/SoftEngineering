DROP TABLE IF EXISTS content_blocks;
DROP TABLE IF EXISTS lesson_sections;
DROP TABLE IF EXISTS learning_objectives;
ALTER TABLE IF EXISTS lessons DROP CONSTRAINT IF EXISTS lessons_current_published_version_fk;
DROP TABLE IF EXISTS lesson_versions;
DROP TABLE IF EXISTS lessons;
