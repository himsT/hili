-- Per-profile interest weights.
--
-- "Not interested" changes only the clicking profile's weights. The feed reads
-- these weights inside that profile's RLS scope; other profiles and anonymous
-- visitors never see them.

CREATE TABLE profile_interest_weights (
    profile_id UUID NOT NULL REFERENCES profiles(id) ON DELETE CASCADE,
    dimension  TEXT NOT NULL CHECK (dimension IN ('video', 'author', 'platform', 'content_type')),
    value      TEXT NOT NULL,
    weight     DOUBLE PRECISION NOT NULL DEFAULT 0,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (profile_id, dimension, value)
);

ALTER TABLE profile_interest_weights ENABLE ROW LEVEL SECURITY;
ALTER TABLE profile_interest_weights FORCE ROW LEVEL SECURITY;
CREATE POLICY profile_interest_weights_own ON profile_interest_weights
    FOR ALL TO hili_app
    USING (profile_id = app_current_profile())
    WITH CHECK (profile_id = app_current_profile());

GRANT SELECT, INSERT, UPDATE, DELETE ON profile_interest_weights TO hili_app;
