-- User supplied tags on public videos. Filtering uses the array directly and
-- the GIN index keeps the small tag cloud query cheap.
ALTER TABLE videos ADD COLUMN tags TEXT[] NOT NULL DEFAULT '{}';

CREATE INDEX videos_tags_idx ON videos USING GIN (tags);
