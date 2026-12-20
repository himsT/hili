-- ILIKE substring search on description and author name needs trigram indexes
-- to avoid sequential scans once the catalog grows. Titles already have one.
CREATE INDEX videos_description_trgm_idx ON videos USING GIN (description gin_trgm_ops);
CREATE INDEX videos_author_trgm_idx ON videos USING GIN (author_name gin_trgm_ops);
